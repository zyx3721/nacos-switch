# nginx 注释恢复场景说明

本文说明正常 Nacos 上下线与 Spug 发布联动在恢复 nginx 注释时的判断方式、多个 nginx 目标下的实际效果，以及两者的差异和边界。

## 一、结论

两种流程使用相同的查找原则：

- 对本批涉及的全部 nginx 目标逐个调用 Agent
- Agent 检查配置文件中是否存在本批地址的注释
- 存在注释：取消注释，执行 `nginx -t` 并 reload
- 不存在注释：返回 `not_found`，不修改文件、不 reload
- 一个目标没有注释，不影响其他目标恢复

因此正式环境有两个 nginx 目标且都需要修改时，两个目标都会被处理，不会因为数据库记录只存在一条就跳过另一个目标。

正常上下线与发布联动的区别主要在目标来源：

| 流程 | 目标来源 |
| --- | --- |
| 正常 Nacos 上线 | 本次批次选择并快照的 nginx 目标 |
| Spug 发布联动自动恢复 | 发布监控任务记录的环境 nginx 目标 |

两者都依赖 Agent 扫描文件，而不是只依赖 `nginx_change` 记录。

## 二、正常 Nacos 上下线

### 2.1 下线

1. 对本批次选择的全部 nginx 目标调用 Agent `disable`
2. 目标配置中存在该地址：注释并记录 `nginx_change`，状态为 `disabled`
3. 目标配置中不存在该地址：Agent 返回 `notFound`，不修改文件、不 reload
4. 所有目标处理完成后，只要没有硬失败，就继续执行 Nacos 下线

多个目标中只有一个存在该地址时，只有该目标会被修改；其他目标显示 `not_found`，不影响批次继续。

### 2.2 上线

1. 先执行 Nacos 上线
2. 对本批次选择的全部 nginx 目标调用 Agent `enable`
3. 目标中存在注释标记：取消注释并 reload
4. 目标中不存在注释标记：Agent 返回 `notFound`，不修改文件、不 reload
5. 只要有一个目标恢复成功，实例即视为已恢复 nginx，跳过日志检查
6. 如果所有目标都没有匹配到 nginx 配置，实例进入日志恢复检查

## 三、Spug 发布联动自动恢复

发布成功并确认本批实例在 Nacos 全部在线后，按申请执行：

1. 发布状态为成功时先进入 `waiting_online`，轮询 Nacos 等待本批发布地址全部在线
   - 等待超时标记 `restoreStatus=online_timeout`，不恢复 nginx、不推进批次
2. 全部在线后读取本批实例地址
3. 读取发布监控任务记录的环境 nginx 目标
4. 对每个目标、每个本批地址调用 Agent `enable`
5. Agent 在配置文件中查找注释：
   - 找到：取消注释、执行 `nginx -t`、reload，并将 `nginx_change` 更新为 `restored`
   - 未找到：返回 `notFound`，不修改文件、不 reload
6. 所有目标处理完成后：
   - 至少一个地址实际恢复：`restoreStatus=restored`
   - 没有可恢复地址，或没有任何地址实际恢复且没有失败：`restoreStatus=not_found`
   - 没有任何可用的 nginx 目标：`restoreStatus=no_target`
   - 存在恢复失败：`restoreStatus=failed`
7. 批次推进：
   - `restored`、`not_found` 或 `no_target`：若配置了分批计划、当前批次为待上线且发布地址完整覆盖当前批次，自动推进到下一批
   - `failed` 或 `online_timeout`：不推进批次，保留待上线状态

`not_found` 表示**没有可恢复的实例地址，或已经调用过 Agent 查找但没有任何目标存在本批地址的注释**，不是“未调用 Agent”；`no_target` 表示监控记录和环境都没有绑定可用的 nginx 目标。

Spug 发布失败、结果未知或监控轮询超时时不会进入恢复阶段，`restoreStatus` 记为 `not_run`。

## 四、多目标场景对比

下文的 A、B 指环境配置中绑定的两个 nginx 目标，不是 Nacos 服务、实例或 Spug 主机。每个 nginx 目标由「Agent + 配置文件」组成，配置文件支持多行和通配符。

例如：

| 目标 | Agent | 配置文件 | 是否包含 `10.22.50.78:10101` |
| --- | --- | --- | --- |
| A | `10.0.0.5` | `/etc/nginx/conf.d/erp.conf` | 包含 |
| B | `10.0.0.6` | `/etc/nginx/conf.d/admin.conf` | 包含或可能包含 |

A、B 也可能位于同一台 Agent，只是配置文件不同。

假设本批实例地址为 `10.22.50.78:10101`，环境绑定 nginx 目标 A、B。

### 4.1 只有目标 A 存在注释

| 项目 | 正常 Nacos 上线 | Spug 发布联动 |
| --- | --- | --- |
| 目标 A | 调用 Agent，恢复并 reload | 调用 Agent，恢复并 reload |
| 目标 B | 调用 Agent，返回 `notFound`，不修改、不 reload | 调用 Agent，返回 `notFound`，不修改、不 reload |
| 最终 nginx | A 恢复 | A 恢复 |
| 最终状态 | 实例成功 | `restoreStatus=restored` |

两者都会对 A、B 调用 Agent，最终效果一致。

### 4.2 目标 A、B 都存在注释

| 项目 | 正常 Nacos 上线 | Spug 发布联动 |
| --- | --- | --- |
| 目标 A | 恢复并 reload | 恢复并 reload |
| 目标 B | 恢复并 reload | 恢复并 reload |
| 最终 nginx | A、B 都恢复 | A、B 都恢复 |
| 最终状态 | 实例成功 | `restoreStatus=restored` |

正式环境两个 nginx 目标都需要修改时，两个目标都会被恢复。

### 4.3 目标 A、B 都没有注释

| 项目 | 正常 Nacos 上线 | Spug 发布联动 |
| --- | --- | --- |
| 目标 A | 调用 Agent，`notFound` | 调用 Agent，`notFound` |
| 目标 B | 调用 Agent，`notFound` | 调用 Agent，`notFound` |
| 最终 nginx | 不变 | 不变 |
| 最终状态 | 进入日志恢复检查 | `restoreStatus=not_found` |

### 4.4 目标 A 有注释但恢复失败

| 项目 | 正常 Nacos 上线 | Spug 发布联动 |
| --- | --- | --- |
| 目标 A | Agent 失败，实例失败 | 恢复失败，`restoreStatus=failed` |
| 目标 B | 继续按原逻辑处理 | 继续处理其他目标 |
| 最终 nginx | A 保持注释 | A 保持注释 |

发布联动会记录失败原因并写审计；需要人工到 nginx 配置页处理。

### 4.5 nginx 目标已停用

- 正常上下线：批次执行前校验目标，目标停用时无法开始执行
- 发布联动：对该目标调用恢复会返回失败，`restoreStatus=failed`，其他目标继续处理

### 4.6 nginx Agent 离线

- 正常上下线：目标所属 Agent 不在线时无法开始执行；执行中掉线则该实例失败
- 发布联动：该目标恢复调用失败，`restoreStatus=failed`，其他目标继续处理

## 五、状态说明

发布联动监控中的 nginx 恢复状态：

| 状态 | 含义 |
| --- | --- |
| `pending` | 发布尚未成功，等待恢复 |
| `waiting_online` | 发布已成功，等待本批实例在 Nacos 全部在线 |
| `restored` | 至少一个本批地址的注释已实际恢复并 reload |
| `not_found` | 没有可恢复地址，或已调用 Agent 查找但没有目标存在本批地址的注释 |
| `no_target` | 监控记录和环境都没有可用 nginx 目标 |
| `not_run` | Spug 发布失败、结果未知或监控超时，未进入恢复阶段 |
| `failed` | 存在恢复失败，需要人工处理 |
| `online_timeout` | 等待实例上线超时，未恢复 nginx、未推进批次 |

历史记录中的 `skipped` 兼容显示为「无需恢复」（发布成功）或「未执行恢复」（发布非成功）。

正常 Nacos 批次的单目标结果：

| 结果 | 含义 |
| --- | --- |
| `restored` | 取消注释并 reload |
| `disabled` | 注释并 reload |
| `not_found` | 配置中未找到该地址，未修改 |
| `skipped` | 已处于目标状态，无需修改 |
| `failed` | Agent 调用或配置处理失败 |
| `partial` | 多目标中一部分发生变更、一部分未找到 |

## 六、边界说明

### 6.1 不依赖 nginx_change 过滤目标

发布联动恢复不会因为 `nginx_change` 缺少记录而跳过某个 nginx 目标。

即使数据库记录缺失，只要 Agent 在配置文件中找到注释，仍会恢复并 reload。`nginx_change` 主要用于记录注释和恢复状态。

### 6.2 不按批次 ID 限定

发布联动恢复针对本批实例地址和本批 nginx 目标执行，但 Agent 查找的是配置文件中当前是否仍存在该地址的注释，不限定注释是哪一次批次写入。

### 6.3 Agent 二次保护

即使发布联动对某个目标发起了恢复请求，Agent 在文件中找不到注释标记时仍会返回 `notFound`，不会修改文件或 reload。

### 6.4 人工恢复后的记录校准

如果人工修改 nginx 配置取消了注释，`nginx_change` 仍可能保留 `disabled` 记录。打开「nginx 变更」窗口或点击「刷新」时，服务端会调用 Agent 扫描当前配置：

- 仍有注释标记的地址：保留记录
- 已不存在注释标记的地址：将 `disabled` 记录校准为 `restored`
- 清理数量写入「校准 nginx 变更」审计

这样人工恢复后不会长期残留失效记录。

## 七、实现位置

- 正常下线恢复：`backend/internal/service/nginx_fanout.go`
- 正常上线恢复：`backend/internal/service/operations_online.go`
- 发布联动等待上线、恢复与批次推进：`backend/internal/service/spug_monitor.go`
- 分支批次推进判断：`backend/internal/service/batch_plan.go`、`backend/internal/service/operations.go` 的 `advanceBatchPlanAfterRelease`
- 单个目标恢复：`backend/internal/service/operations.go` 的 `RestoreNginxAddress`
- Agent 恢复逻辑：`agent/internal/nginx/engine.go` 的 `Enable`
- 完整状态关系与示例见 [实例分批计划状态与上下线、Spug 发布联动关系说明](batch-plan-state-and-spug-flow.md)
