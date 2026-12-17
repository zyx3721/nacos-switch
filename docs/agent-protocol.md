# Agent 协议

## 1. 认证

| 请求 | 凭据 | 位置 |
| --- | --- | --- |
| 心跳 / WebSocket / 下载 | Agent 注册令牌（Agent 管理 → Agent 令牌） | `X-Agent-Token` 请求头（也支持 `?token=`） |
| Agent 标识 | 主机名（hostname，作为 Agent 唯一标识） | 心跳请求体 `uuid`；WebSocket 查询参数 `uuid` |

- 认证流程：Agent 不再通过注册接口换取独立令牌；首次心跳即按 `uuid`（主机名）新增 Agent，后续全部请求使用同一个注册令牌直连
- 令牌管理：令牌可在「Agent 管理 → Agent 令牌」创建、停用或删除；绑定主机名时，心跳/WS 的 `hostname` 必须一致
- 多实例：同一台主机部署多个 Agent 实例时必须配置不同的 `hostname`，否则会被服务端识别为同一 Agent 并互相踢掉长连接
- 双角色：同时需要 nginx 与日志检查能力时，使用一个 Agent 配置 `roles: ["nginx","service"]` 即可，无需部署两个实例

## 2. HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/agent/heartbeat` | 心跳、机器标识与版本上报 |
| GET | `/api/agent/ws` | WebSocket 长连接（`uuid`、`hostname`、`token`） |
| GET | `/api/agent/download` | 下载指定平台/架构/版本二进制 |
| POST | `/api/agent/tasks/{key}/result` | HTTP 兜底回执 |
| GET | `/download/nacos-agent` | 首次部署公开下载（仅二进制） |

心跳请求：

```json
{
  "uuid": "机器标识（Agent 上报的 hostname）",
  "hostname": "nginx-01",
  "platform": "linux",
  "arch": "amd64",
  "version": "1.2.7",
  "role": "nginx",
  "roles": ["nginx", "service"],
  "serviceLogs": {
    "demo-web": "/data/apps/demo-web/logs/*.log"
  },
  "logPaths": ["/data/apps/demo-web/logs/*.log"],
  "ips": ["192.0.2.10", "198.51.100.10"]
}
```

- `roles`：完整角色集合，新服务端按是否包含 `nginx` / `service` 判断能力；同一 Agent 可同时承担两种角色。
- `role`：兼容旧服务端的主角色，包含 `nginx` 时为 `nginx`，否则为 `service`；新服务端在 `roles` 非空时忽略该字段。
- `serviceLogs`：服务名到单一日志路径的对象，仅在角色包含 `service` 时有效；服务名必须与实例服务名完全一致。
- `logPaths`：兼容字段，新 Agent 由 `serviceLogs` 的值展开生成，供旧服务端与旧 Agent 使用。
- `ips`：Agent 本机非回环 IP 列表，服务端按实例 IP 匹配具备 `service` 能力的 Agent。

兼容规则：

- 旧 Agent 只发送 `role`，新服务端回退为单角色集合；
- 新 Agent 同时发送 `role` 与 `roles`，旧服务端只读取 `role`，双角色实例在旧服务端表现为 nginx；
- 新 Agent 的 `role` 不发送数组，避免旧服务端 JSON 解码失败。

心跳响应：

```json
{"code":0,"message":"ok","data":{"agentId":1,"serverTime":"...","heartbeatSec":30}}
```

WebSocket 握手前必须先成功发送一次心跳。

## 3. WebSocket 消息

服务端下发任务：

```json
{
  "type": "task",
  "taskId": "任务键",
  "taskType": "disable",
  "payload": {},
  "timeoutSec": 30
}
```

Agent 回执：

```json
{
  "type": "task_result",
  "taskId": "任务键",
  "ok": true,
  "result": {},
  "error": ""
}
```

更新任务使用 `taskType: "update"`，回执类型仍为 `task_result`。

## 4. 任务类型

| taskType | payload | result |
| --- | --- | --- |
| `probe` | `confPath` | 文件与 nginx 可用性、`nginx -t` 输出 |
| `scan` | `confPath` | `locations`、`servers`、`markers` |
| `disable` | `confPath`、`address`、`backupKeep` | `changed`、`matched`、`message`（成功后 `backupFile` 为空） |
| `enable` | 同上 | 同上 |
| `test` | - | `output` |
| `reload` | - | `output` |
| `list_changes` | `confPath` | 标记列表 |
| `restore_backup` | `confPath`、`backupFile` | `changed`、`message`（成功后安全备份已清理） |
| `update` | `version`、`sha256`、`downloadUrl` | `version`、`sha256`、`message` |
| `log_check` | `items[]{serviceName,windowSec}`（旧 Agent 兼容字段 `knownServices`） | `items[]{serviceName,path,exists,readable,size,mtimeUnix,nowUnix,active,matched,error}` |

- `log_check`：仅由具备 `service` 能力的 Agent 执行；只有 `nginx` 角色的 Agent 收到该任务返回「当前 Agent 角色不支持日志检查」
- nginx 任务：只有 `service` 角色的 Agent 收到时返回「当前 Agent 角色不支持 nginx 任务」
- 双角色：同时具备两种角色的 Agent 可以执行两类任务
- `update`：不受角色限制

`log_check` 返回示例：

```json
{
  "items": [
    {
      "serviceName": "demo-api",
      "path": "/data/apps/boot/demo-api-1.0-SNAPSHOT/logs/default.log",
      "exists": true,
      "readable": true,
      "size": 12345,
      "mtimeUnix": 1765000000,
      "nowUnix": 1765000003,
      "active": true,
      "matched": ["/data/apps/boot/demo-api-1.0-SNAPSHOT/logs/default.log"],
      "error": ""
    }
  ]
}
```

- 活跃判定：`active = now - mtime <= windowSec`，由 Agent 用本机时钟计算
- 日志定位：新 Agent 按 `serviceLogs` 精确查表定位日志，不再做服务名推断；旧 Agent 仍按 `knownServices` 兼容匹配
- 下线静默：服务端要求连续 N 轮 `active=false` 才确认静默，任一轮 `active=true` 会重置连续计数并继续轮询
- 下线轮数上限：总检查轮数 = N × 环境配置的总轮数倍数（默认 3，至少 2），用尽仍未连续静默时标记「静默不足」
- 提前结束：日志文件不存在或未找到对应 service Agent 的实例会立即结束后续轮次，分别保留 `missing`、`no_agent` 结果
- 上线恢复：任一轮 `active=true` 即确认恢复，最多轮询 N 次

`disable` / `enable` 结果：

```json
{
  "changed": true,
  "alreadyDisabled": false,
  "alreadyEnabled": false,
  "notFound": false,
  "backupFile": "",
  "matched": [{"address":"10.0.0.11:8080","kind":"location","lineStart":7,"lineEnd":9}],
  "message": "nginx 配置已注释并 reload"
}
```

`backupFile` 仅在成功 reload 前表示本次临时备份路径；成功 reload 后 Agent 删除该备份并将字段置空，失败时保留备份供排查与回滚。

## 5. 更新流程

1. 服务端比较 Agent 上报版本与平台/架构最新托管版本。
2. 手动推送或自动更新开关触发 `update` 任务。
3. Agent 下载到 `<exe>.new`，校验 SHA-256。
4. Linux：当前二进制改名为 `.bak`，新文件 rename 为正式路径，启动新进程并退出旧进程。
5. Windows：写辅助批处理，退出后替换并启动新进程。
6. 新进程重新心跳，服务端展示新版本。

## 6. 安全约束

- Agent 只接受固定任务类型，不执行任意 Shell。
- 具备 `service` 角色的 Agent，其 `serviceLogs` 由 Agent 本地配置，服务端任务不能指定任意路径；Agent 只对绑定路径展开后的文件执行 `stat`，不读取日志内容。
- 日志路径必须是绝对路径，拒绝 `..`；`*` 支持跨级匹配，`**` 保留显式多级，最大遍历目录 20000、最大匹配文件 200。
- `confPath` 为多行绝对路径列表，支持 `*` 等通配符；Agent 展开后只处理普通文件。
- `backupFile` 必须符合 `<conf>.nacos-switch.bak.*` 命名，默认与配置文件同目录。
- nginx 可执行文件由 Agent 自动从 PATH 与常见路径探测，不再由服务端下发。
- 同一配置文件通过进程内互斥与锁文件串行修改。
- 修改前备份，`nginx -t` 或 reload 失败自动回滚；回滚后执行 `nginx -t` 校验，不自动 reload。
- 成功 reload 后删除本次任务创建的备份；失败或回滚场景保留备份，便于人工排查。