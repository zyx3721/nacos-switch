# nginx 注释恢复场景说明

本文说明正常 Nacos 上下线与 Spug 发布联动在恢复 nginx 注释时的判断方式、多个 nginx 目标下的实际效果，以及两者的差异和边界。

## 一、结论

两种流程的最终结果一致：

- nginx 配置中确实存在该地址注释的目标会恢复并 reload
- 没有该地址注释的目标不会改动，也不会 reload
- 某个目标恢复正常、另一个目标没有注释时，整体不会因此失败

区别在实现方式：

| 流程 | 判断方式 |
| --- | --- |
| 正常 Nacos 上线 | 对本次批次选择的全部 nginx 目标逐个调用 Agent `enable`，由 Agent 检查配置文件 |
| Spug 发布联动自动恢复 | 先查 `nginx_change` 中仍为 `disabled` 的地址，只对存在注释记录的目标/地址调用 Agent |

正常上线依赖 Agent 的 `not_found` 结果跳过目标；发布联动依赖数据库注释记录提前过滤目标。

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

发布成功后，按申请执行：

1. 读取本批实例地址
2. 按 nginx 目标查询 `nginx_change` 中 `state='disabled'` 的地址
3. 将本批地址与注释记录地址取交集
4. 只对交集内的目标/地址调用 Agent `enable`
5. Agent 取消注释、执行 `nginx -t`、reload
6. 恢复成功的地址将 `nginx_change` 更新为 `restored`
7. 没有任何交集时，恢复状态标记为 `skipped`，不调用 Agent

## 四、多目标场景对比

下文的 A、B 指环境配置中绑定的两个 nginx 目标，不是 Nacos 服务、实例或 Spug 主机。每个 nginx 目标由「Agent + 配置文件」组成，配置文件支持多行和通配符。

例如：

| 目标 | Agent | 配置文件 | 是否包含 `10.22.50.78:10101` |
| --- | --- | --- | --- |
| A | `10.0.0.5` | `/etc/nginx/conf.d/erp.conf` | 包含 |
| B | `10.0.0.6` | `/etc/nginx/conf.d/admin.conf` | 不包含 |

A、B 也可能位于同一台 Agent，只是配置文件不同。

假设本批实例地址为 `10.22.50.78:10101`，环境绑定 nginx 目标 A、B。

### 4.1 只有目标 A 存在注释

| 项目 | 正常 Nacos 上线 | Spug 发布联动 |
| --- | --- | --- |
| 目标 A | 调用 Agent，恢复并 reload | 查询到 `disabled` 记录，调用 Agent，恢复并 reload |
| 目标 B | 调用 Agent，返回 `notFound`，不修改、不 reload | 没有 `disabled` 记录，直接跳过，不调用 Agent |
| 最终 nginx | A 恢复 | A 恢复 |
| 最终状态 | 实例成功 | `restoreStatus=restored` |

这是用户提到的场景。两者最终效果一样，只是发布联动少了目标 B 的一次无效 Agent 调用。

### 4.2 目标 A、B 都存在注释

| 项目 | 正常 Nacos 上线 | Spug 发布联动 |
| --- | --- | --- |
| 目标 A | 恢复并 reload | 有记录，恢复并 reload |
| 目标 B | 恢复并 reload | 有记录，恢复并 reload |
| 最终 nginx | A、B 都恢复 | A、B 都恢复 |
| 最终状态 | 实例成功 | `restoreStatus=restored` |

### 4.3 目标 A、B 都没有注释

| 项目 | 正常 Nacos 上线 | Spug 发布联动 |
| --- | --- | --- |
| 目标 A | `notFound`，不修改 | 无记录，跳过 |
| 目标 B | `notFound`，不修改 | 无记录，跳过 |
| 最终 nginx | 不变 | 不变 |
| 最终状态 | 进入日志恢复检查 | `restoreStatus=skipped` |

### 4.4 目标 A 有注释但恢复失败

| 项目 | 正常 Nacos 上线 | Spug 发布联动 |
| --- | --- | --- |
| 目标 A | Agent 失败，实例失败 | 恢复失败，`restoreStatus=failed` |
| 目标 B | 继续按原逻辑处理 | 继续处理其他有记录的目标 |
| 最终 nginx | A 保持注释 | A 保持注释 |

发布联动会记录失败原因并写审计；需要人工到 nginx 配置页处理。

### 4.5 nginx 目标已停用

- 正常上下线：批次执行前校验目标，目标停用时无法开始执行
- 发布联动：仍有 `disabled` 记录时调用恢复，目标已停用会返回失败并标记 `restoreStatus=failed`

### 4.6 nginx Agent 离线

- 正常上下线：目标所属 Agent 不在线时无法开始执行；执行中掉线则该实例失败
- 发布联动：恢复调用失败，`restoreStatus=failed`，注释保持

## 五、状态说明

发布联动监控中的 nginx 恢复状态：

| 状态 | 含义 |
| --- | --- |
| `pending` | 发布尚未成功，等待恢复 |
| `restored` | 至少一个本批地址的注释已恢复并 reload |
| `skipped` | 没有需要恢复的注释记录，未调用 Agent |
| `failed` | 存在注释记录但恢复失败，需要人工处理 |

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

### 6.1 以 nginx_change 为准

发布联动恢复以 `nginx_change` 中仍为 `disabled` 的记录为准。

如果数据库记录被人工删除，但 nginx 配置里仍有注释，发布联动不会主动扫描并恢复该文件；需要通过 nginx 配置页手动恢复。

正常 Nacos 上线不依赖该记录，会直接让 Agent 扫描配置文件。

### 6.2 不按批次 ID 限定

发布联动恢复会查询该地址当前是否仍处于注释状态，不限定注释是哪一次批次写入。

只要地址仍为 `disabled`，且属于本次发布监控的实例地址，就会被恢复。

### 6.3 Agent 仍保留二次保护

即使发布联动发起了恢复请求，Agent 在文件中找不到注释标记时仍会返回 `notFound`，不会修改文件或 reload。

## 七、实现位置

- 正常下线恢复：`backend/internal/service/nginx_fanout.go`
- 正常上线恢复：`backend/internal/service/operations_online.go`
- 发布联动恢复：`backend/internal/service/spug_monitor.go`
- 单个目标恢复：`backend/internal/service/operations.go` 的 `RestoreNginxAddress`
- 注释记录查询：`backend/internal/repository/operations.go` 的 `ListActiveNginxChangeAddresses`
- Agent 恢复逻辑：`agent/internal/nginx/engine.go` 的 `Enable`
