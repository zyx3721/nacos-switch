# 实例分批计划状态与上下线、Spug 发布联动关系说明

本文说明环境配置「实例分批计划」后，批次状态如何随正常下线、正常上线、Spug 发布联动和外部恢复变化，以及提示、审计、状态等待与常见场景示例。

相关文档：

- [Spug 发布申请创建场景说明](spug-release-scenarios.md)
- [nginx 注释恢复场景说明](nginx-restore-scenarios.md)
- [完整使用手册](manual.md)

## 一、核心数据

| 数据 | 存储位置 | 说明 |
| --- | --- | --- |
| 分批计划 | `nacos_env.batch_plan_json` | 服务名 → 批次分组 → 实例地址列表 |
| 批次进度 | `nacos_env.batch_plan_state_json` | 服务名 → `currentGroup`、`phase` |
| 发布监控 | `spug_release_monitor` | 发布状态、nginx 恢复状态、服务名、实例地址、nginx 目标 |
| 批次操作 | `operation` / `operation_item` | 批次运行状态与逐实例成功、跳过、失败结果 |

`phase` 只有两个取值：

- `idle`：当前批次可操作，允许执行下线
- `offlined`：当前批次已下线，等待上线

`currentGroup` 表示当前批次序号，初始为第 1 批。未配置分批计划的环境不产生批次状态、校验、提示与审计。

### 1.1 状态与界面徽标

| 条件 | 界面徽标 | 含义 |
| --- | --- | --- |
| 分组序号 < `currentGroup` | 已完成（绿色） | 本轮中该批次已完成 |
| 分组序号 = `currentGroup` 且 `phase=idle` | 可操作（蓝色） | 当前批次可执行下线 |
| 分组序号 = `currentGroup` 且 `phase=offlined` | 待上线（黄色） | 当前批次已下线，等待上线 |
| 分组序号 > `currentGroup` | 已锁定（紫色） | 需先完成当前批次 |

### 1.2 批次操作校验

同一服务一次只能选择一个完整分组，并且只能操作当前批次：

- 下线：要求 `phase=idle`；若 `phase=offlined` 会提示先完成上线
- 上线：要求 `phase=offlined`；若 `phase=idle` 会提示该批尚未下线，不能直接上线
- 选择多个分组、只选部分组、选中计划外地址都会被拒绝
- 多服务环境按服务分别校验，互不影响

## 二、状态流转总览

```mermaid
flowchart TD
  S0["初始：第 1 批可操作<br/>{currentGroup:1, phase:idle}"]
  S1["第 1 批待上线<br/>{currentGroup:1, phase:offlined}"]
  S2["第 1 批已完成，第 2 批可操作<br/>{currentGroup:2, phase:idle}"]
  S3["第 2 批待上线<br/>{currentGroup:2, phase:offlined}"]
  C1["自动校准：第 1 批恢复可操作<br/>{currentGroup:1, phase:idle}，写提示与审计"]
  C2["自动校准：第 2 批恢复可操作<br/>{currentGroup:2, phase:idle}，不回到第 1 批"]
  S0 -->|"正常下线第 1 批（整组）"| S1
  S1 -->|"正常上线第 1 批（整组）"| S2
  S2 -->|"正常下线第 2 批（整组）"| S3
  S3 -->|"正常上线第 2 批（整组）"| S0
  S1 -->|"平台内 Spug 发布成功并确认整组在线"| S2
  S3 -->|"平台内 Spug 发布成功并确认整组在线"| S0
  S1 -->|"平台外部恢复整组在线后刷新或创建下线批次"| C1
  S3 -->|"平台外部恢复整组在线后刷新或创建下线批次"| C2
  C1 --> S1
  C2 --> S3
```

说明：图中以两个分组、每轮按第 1 批 → 第 2 批推进为例；存在更多分组时按同样规则依次推进，最后一批完成后回绕到第 1 批。

## 三、各类流程的状态变化

### 3.1 正常下线

1. 校验要求：`phase=idle`，且选中当前批次的完整分组
2. 执行：先注释 nginx 目标中对应地址，再调用 Nacos 下线
3. 操作收尾：任务运行期间仍为 `running`，此时实例页刷新不会触发自动校准
4. 状态等待：10 秒内每 1 秒查询 Nacos，等待当前分组实例全部离线
5. 写回结果：
   - 10 秒内确认整组离线：写入 `{currentGroup: 当前批次, phase: offlined}`，界面显示待上线
   - 10 秒后仍无法确认整组离线：不修改批次状态，记录英文日志，操作按自身结果结束

下线日志检查可能增加额外耗时，但批次状态写入统一以最终 Nacos 状态确认为准。

### 3.2 正常上线

1. 校验要求：`phase=offlined`，且选中当前批次的完整分组
2. 执行：先调用 Nacos 上线，再恢复 nginx 目标中对应地址
3. 操作收尾：任务保持 `running`，此时实例页刷新不会触发自动校准
4. 状态等待：10 秒内每 1 秒查询 Nacos，等待当前分组实例全部在线
5. 写回结果：
   - 10 秒内确认整组在线：推进到下一批 `{nextGroup, phase: idle}`；当前是最后一批时 `nextGroup` 回绕为第 1 批
   - 10 秒后仍无法确认整组在线：保持 `offlined`（待上线），记录英文日志，不推进批次

上线批次完成前都会先写回批次进度，再把操作标记为完成，避免出现“操作已完成但批次状态未推进”的中间状态。

### 3.3 Spug 发布联动

Spug 发布联动用于替代“上线操作前在外部平台手工发版”的流程，与分批次的关系如下：

| 阶段 | 状态变化 |
| --- | --- |
| 前置条件 | 已执行正常下线，当前批次 `phase=offlined` |
| 创建发布申请 | 按 Spug 发布配置分组创建申请，每个申请生成发布监控任务，`releaseStatus=monitoring` |
| 自动执行与轮询 | 监控任务轮询 Spug 申请状态 |
| 发布成功 | `releaseStatus=success`，`restoreStatus=waiting_online`；等待本批实例在 Nacos 全部在线 |
| 等待上线超时 | `restoreStatus=online_timeout`，不恢复 nginx、不推进批次；可在实例页「调整批次」手动指定后续批次可操作 |
| 实例全部在线 | 恢复本批实例地址对应的 nginx 注释并重载 |
| nginx 恢复成功、未找到注释或未配置 nginx | `restoreStatus=restored`、`not_found` 或 `no_target`（历史 `skipped` 兼容）；若配置了分批计划、当前批次为待上线且发布地址完整覆盖当前批次，自动推进到下一批 |
| nginx 恢复失败 | `restoreStatus=failed`，不推进批次，保留待上线 |
| 监控期间刷新实例页 | 存在活跃发布监控（`monitoring` 或 `success + waiting_online`），跳过自动校准，不弹提示、不写校准审计 |

补充规则：

- 仅发布状态成功后才进入等待上线；发布失败不恢复 nginx、不推进批次
- 等待上线至少保留发布成功后 5 分钟的窗口，整体仍受环境配置 `spugPollMaxMinutes` 约束
- 查询 Nacos 失败不会直接判定超时，会保持等待并在后续轮询继续
- 发布监控使用与正常操作相同的、解密后的 Nacos 环境凭据
- 未配置分批计划时，Spug 发布成功仍会等待实例上线并恢复 nginx，但不会推进批次

### 3.4 分批进度自动校准

自动校准用于处理**平台外部恢复在线**导致的状态不一致，只做单向恢复：`offlined → idle`。

必须同时满足：

- 服务配置了分批计划
- 当前状态 `phase=offlined`
- 当前批次分组内全部地址都在实时 Nacos 中存在且 `enabled=true`
- 环境不存在运行中批次
- 环境不存在活跃 Spug 发布监控（`monitoring` 或 `success + waiting_online`）

触发入口：

1. 加载实例（`GET /api/environments/{id}/instances`）：打开实例页、手动刷新、30 秒自动刷新、操作后刷新
2. 创建下线批次前（`POST /api/operations` 且 `action=offline`）：实时拉取待上线服务实例判断

命中后的效果：

- 批次状态写回数据库：`{currentGroup: 当前批次, phase: idle}`，**不改变 `currentGroup`**
- 加载实例场景返回页面提示：`检测到服务 xxx 第 N/M 批已恢复在线，批次进度已自动恢复`
- 写入审计：`分批进度自动校准`
- 没有后台定时器；只在上述请求发生时判断

## 四、10 秒状态等待与自动校准的区别

| 项目 | 10 秒状态等待 | 自动校准 |
| --- | --- | --- |
| 所属流程 | 平台内批次操作收尾 | 外部恢复后的状态修复 |
| 触发方式 | 下线/上线操作完成后自动执行 | 加载实例或创建下线批次时实时判断 |
| 行为 | 10 秒内每 1 秒查询 Nacos，达到目标状态后写回或推进 | 一次性实时查询，满足条件立即写回 |
| 状态变化 | 下线写 `offlined`；上线推进下一批 | 仅把 `offlined` 恢复为同一批 `idle` |
| 页面提示 | 不提示 | 加载实例时返回 `batchWarnings` 提示 |
| 审计 | 不写校准审计 | 写入 `分批进度自动校准` |
| 超时结果 | 10 秒后停止等待，不修改状态，写英文日志 | 不适用 |

需要特别注意：

- 10 秒超时后**不会自动触发校准**；是否校准取决于之后下一次加载实例或创建下线批次时实例是否已全部在线
- 如果 10 秒后实例仍离线且之后一直离线：不校准、不提示、不写审计，状态保持待上线
- 如果 10 秒后实例才在 Nacos 显示在线：下一次实例页刷新会触发校准，恢复为**当前批可操作**，而不是推进到下一批

## 五、场景示例

以下示例使用两个分组的计划：

```text
demo-web：
  第 1/2 批：172.31.0.11:80、172.31.0.12:80
  第 2/2 批：172.31.0.13:80
```

### 5.1 平台内正常完成一轮

| 步骤 | 状态 | 界面表现 | 提示/审计 |
| --- | --- | --- | --- |
| 初始 | `{1, idle}` | 第 1 批可操作，第 2 批锁定 | 无 |
| 正常下线第 1 批 | `{1, offlined}` | 第 1 批待上线，第 2 批锁定 | 只写批量下线审计 |
| 正常上线第 1 批 | `{2, idle}` | 第 1 批已完成，第 2 批可操作 | 只写批量上线审计 |
| 正常下线第 2 批 | `{2, offlined}` | 第 1 批已完成，第 2 批待上线 | 只写批量下线审计 |
| 正常上线第 2 批 | `{1, idle}` | 回到第 1 批可操作，第 2 批锁定 | 只写批量上线审计 |

整个正常流程中不会出现「分批进度自动校准」提示或审计。

### 5.2 平台内通过 Spug 发布联动

| 步骤 | 状态 | 说明 |
| --- | --- | --- |
| 第 1 批下线完成 | `{1, offlined}` | 实例离线，可发起发布联动 |
| 创建发布申请并自动执行 | `{1, offlined}` | 生成发布监控，`releaseStatus=monitoring` |
| Spug 发布成功，等待实例上线 | `{1, offlined}` | `restoreStatus=waiting_online`；刷新实例页跳过校准 |
| 实例全部在线，恢复 nginx | `{2, idle}` | `restoreStatus=restored`、`not_found` 或 `no_target` 后推进第 2 批 |
| 发布监控结束 | `{2, idle}` | 后续刷新不再满足校准条件，无校准提示/审计 |

如果 Spug 发布成功但等待上线超时，或 nginx 恢复失败，批次保持 `{1, offlined}`，不推进；若发布监控结束后实例实际已全部在线，下一次实例页刷新会按外部恢复触发一次校准，状态回到 `{1, idle}` 并写提示与审计。

### 5.3 平台外部恢复第 1 批在线

| 步骤 | 状态 | 说明 |
| --- | --- | --- |
| 第 1 批在平台内下线 | `{1, offlined}` | 实例离线 |
| 在 Nacos 控制台或外部平台把实例恢复在线 | `{1, offlined}` | 平台状态尚未更新 |
| 打开/刷新实例页，或直接点下线 | `{1, idle}` | 触发自动校准，弹提示、写审计 |
| 后续操作 | `{1, idle}` | 第 2 批仍锁定；需按当前第 1 批继续执行下线/上线流程后才会推进到第 2 批 |

如果此时不是刷新页面，而是直接点平台内「上线」：创建批次前校准不执行，上线校验通过后正常执行并推进到第 2 批，不产生校准提示/审计。

### 5.4 平台外部恢复第 2 批在线

第 2 批为最后一批，当前状态 `{2, offlined}`；外部把第 2 批实例全部恢复在线后，下一次刷新触发校准，结果是：

- `{CurrentGroup: 2, Phase: idle}`：第 2 批恢复可操作，第 1 批仍为已完成
- 不会自动回到第 1 批，也不会自动推进本轮结束
- 若需开始新一轮，可正常执行第 2 批下线后再上线（完成最后一批自动回绕第 1 批），或调用重置接口 `POST /api/environments/{id}/batch-plan/reset`、实例页「调整批次」恢复为第 1 批，或手动指定目标批次可操作

### 5.5 上线失败或 10 秒等待超时

- 实例在 Nacos 上线失败或一直保持离线：上线操作结束后等待 10 秒超时，记录英文日志；批次保持 `{1, offlined}`，不弹校准提示、不写校准审计。操作明细会显示失败原因，之后可重试上线。
- 实例实际已上线但 Nacos 状态延迟超过 10 秒：操作结束后批次仍为 `{1, offlined}`；后续刷新若 Nacos 已显示全部在线，会触发自动校准，状态变为 `{1, idle}` 并产生提示与审计（当前批可操作，不推进第 2 批）。

### 5.6 未配置分批计划的环境

- 不显示批次徽标，不做分组校验，不执行自动校准
- 正常上下线行为与未配置批次前一致
- 实例页「调整批次」按钮保持禁用
- 如配置了 Spug 发布联动：发布成功后仍会等待实例上线并恢复 nginx，但不涉及批次推进

### 5.7 手动调整分批进度

- 实例页环境选择器与自动刷新控件之间的「调整批次」按钮，仅在选择的环境配置了分批计划时可用
- 弹窗列出全部计划内服务，包括当前处于初始状态的服务，支持单选、多选与全选
- 恢复第 1 批：将所选服务写为 `{currentGroup: 1, phase: idle}`，写入「重置分批进度」审计
- 手动调整：勾选服务后选择目标批次并设为可操作，写入 `{currentGroup: 目标批次, phase: idle}` 与「手动调整分批进度」审计
- 调整后目标批次之前的分组显示为已完成，目标批次显示为可操作，后续分组保持锁定
- 目标批次可选 1 至所选服务分组总数的最小值；已是目标批次可操作的服务不会提交
- 手动调整只修改平台保存的批次进度，不改变 Nacos 实例状态、nginx 注释、Spug 发布监控或运行中的批次
- 环境存在运行中批次或活跃 Spug 发布监控时，调整接口返回 409 并提示等待结束后再调整
- `online_timeout` 等已结束的发布监控不属于活跃监控，不影响手动调整
- 手动调整写入的 `idle` 状态不会被自动校准回退；自动校准只处理 `offlined` 状态

## 六、审计与提示对照

| 场景 | 页面提示 | 审计动作 | 操作记录 |
| --- | --- | --- | --- |
| 正常下线/上线 | 无批次校准提示 | 批量下线 / 批量上线 | 生成批次操作记录 |
| Spug 发布联动 | 无批次校准提示 | Spug 发布、nginx 恢复相关审计 | 发布监控记录 |
| 外部恢复触发校准（实例页） | `检测到服务 ... 已恢复在线，批次进度已自动恢复` | 分批进度自动校准 | 无 |
| 外部恢复触发校准（创建下线批次前） | 无独立页面提示 | 分批进度自动校准 | 随后生成下线批次 |
| 手动重置分批进度 | 弹窗列表刷新成功提示 | 重置分批进度（按服务时详情含服务名） | 无 |
| 手动调整分批进度 | 弹窗列表刷新成功提示 | 手动调整分批进度（详情含服务、调整前后批次） | 无 |

## 七、常见问题排查

| 现象 | 可能原因 | 处理 |
| --- | --- | --- |
| 上线成功后仍显示待上线 | 10 秒内 Nacos 未确认整组在线，或上线实例失败 | 查看批次明细；稍后刷新，确认在线后可重试；必要时执行一次下线后再上线 |
| 点第 2 批提示尚未解锁 | 状态仍为第 1 批 `idle` 或 `offlined` | 完成第 1 批正常下线并上线；或检查是否被外部恢复校准为第 1 批可操作 |
| 刷新实例页弹出校准提示 | 当前批次为待上线，但实例已全部在线，且无平台运行中批次/Spug 发布监控 | 多为外部恢复；确认实例是否确实已上线，决定继续发布或执行下线流程 |
| 第 2 批正确上线后没有回到第 1 批 | 第 2 批可能未走正常上线推进，而是被自动校准恢复为第 2 批可操作 | 正常执行第 2 批下线再上线，或调用重置接口、实例页「调整批次」 |
| Spug 发布成功但一直未恢复 nginx | 发布监控处于 `waiting_online`，实例尚未全部在线，或已 `online_timeout` | 查看发布监控与日志，确认 Nacos 实例是否在线；超时后需人工处理，可手动恢复 nginx 注释并通过「调整批次」指定后续批次可操作 |
| Spug 发布成功但批次未推进 | nginx 恢复失败，或发布地址未完整覆盖当前批次 | 检查发布监控 `restoreStatus` 与发布地址是否与当前批次完全一致 |
| 调整批次提示存在运行中批次或发布监控 | 环境存在运行中批次，或 `monitoring`、`success + waiting_online` 发布监控 | 等待批次或发布监控结束后再调整；已结束的 `online_timeout` 不阻塞 |

## 八、实现位置

| 能力 | 代码位置 |
| --- | --- |
| 分组校验与批次顺序校验 | `backend/internal/service/batch_plan.go` 的 `ValidateOperationSelection` |
| 批次状态视图与自动校准判定 | `backend/internal/service/batch_plan.go` 的 `ResolveBatchPlan`、`ReconcileBatchPlanState` |
| 正常操作完成后的状态等待与推进 | `backend/internal/service/operations.go` 的 `updateBatchPlanState`、`waitBatchGroupState` |
| 创建下线批次前的实时校准 | `backend/internal/service/operations.go` 的 `ReconcileBatchPlanLive` |
| Spug 发布等待上线、恢复 nginx 与推进批次 | `backend/internal/service/spug_monitor.go`、`backend/internal/service/operations.go` 的 `advanceBatchPlanAfterRelease` |
| 状态持久化 | `backend/internal/repository/environments.go` 的 `UpdateEnvironmentBatchGroupState`、`UpdateEnvironmentBatchPlanState` |
| 分批进度摘要与按服务重置 | `backend/internal/service/batch_plan.go` 的 `BatchPlanProgress`、`ResetBatchPlanServices` |
| 手动调整分批进度 | `backend/internal/service/batch_plan.go` 的 `AdjustBatchPlanServices` |
| 分批进度接口 | `backend/router/batch_plan.go` 的 `getEnvironmentBatchPlan`、`resetEnvironmentBatchPlan`、`adjustEnvironmentBatchPlan` |
| 实例页调整入口与弹窗 | `frontend/src/components/instances/batch-plan-adjust-action.tsx`、`frontend/src/components/dialogs/batch-plan-adjust-dialog.tsx` |
| 实例加载与创建批次入口 | `backend/router/environments.go`、`backend/router/operations.go` |
| 实例页自动选组与徽标 | `frontend/src/lib/use-batch-plan-selection.ts`、`frontend/src/pages/instances.tsx` |
