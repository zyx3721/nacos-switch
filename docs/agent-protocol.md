# Agent 协议

## 1. 认证

| 请求 | 凭据 | 位置 |
| --- | --- | --- |
| 心跳 / WebSocket / 下载 | Agent 注册令牌（Agent 管理 → Agent 令牌） | `X-Agent-Token` 请求头（也支持 `?token=`） |
| Agent 标识 | 主机名（hostname，作为 Agent 唯一标识） | 心跳请求体 `uuid`；WebSocket 查询参数 `uuid` |

Agent 不再通过注册接口换取独立令牌；首次心跳即按 `uuid`（主机名）新增 Agent，后续全部请求使用同一个注册令牌直连。令牌可在「Agent 管理 → Agent 令牌」创建、停用或删除；绑定主机名时，心跳/WS 的 `hostname` 必须一致。同一台主机部署多个 Agent 实例时必须配置不同的 `hostname`，否则会被服务端识别为同一 Agent 并互相踢掉长连接。

## 2. HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/agent/heartbeat` | 心跳、机器标识与版本上报 |
| GET | `/api/agent/ws` | WebSocket 长连接（`uuid`、`hostname`、`token`） |
| GET | `/api/agent/download` | 下载指定平台/架构/版本二进制 |
| POST | `/api/agent/tasks/{key}/result` | HTTP 兜底回执 |
| GET | `/download/nacos-nginx-agent` | 首次部署公开下载（仅二进制） |

心跳请求：

```json
{
  "uuid": "机器标识（Agent 上报的 hostname）",
  "hostname": "nginx-01",
  "platform": "linux",
  "arch": "amd64",
  "version": "0.1.0"
}
```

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
- `confPath` 为多行绝对路径列表，支持 `*` 等通配符；Agent 展开后只处理普通文件。
- `backupFile` 必须符合 `<conf>.nacos-switch.bak.*` 命名，默认与配置文件同目录。
- nginx 可执行文件由 Agent 自动从 PATH 与常见路径探测，不再由服务端下发。
- 同一配置文件通过进程内互斥与锁文件串行修改。
- 修改前备份，`nginx -t` 或 reload 失败自动回滚；回滚后执行 `nginx -t` 校验，不自动 reload。
- 成功 reload 后删除本次任务创建的备份；失败或回滚场景保留备份，便于人工排查。