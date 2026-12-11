<div align="center">

<h1>Nacos Switch Agent</h1>

<p><b>独立 nginx 操作 Agent</b> — 接收服务端固定任务，注释/恢复 nginx 配置并执行 test/reload，支持自更新</p>

<p><b>简体中文</b> · <a href="README.en.md">English</a></p>

Go 实现的独立 Agent：部署在 nginx 服务器，通过心跳与 WebSocket 连接服务端，只执行固定的 nginx 配置任务，不执行任意 Shell。协议以 [`docs/agent-protocol.md`](../docs/agent-protocol.md) 为准。

部署与生产环境的完整步骤见[《完整手册》4.3](../docs/manual.md)，本文只讲 Agent 自身的构建、配置与运维。

<p>
  <a href="../LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue?labelColor=1f2937" alt="MIT License"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white&labelColor=1f2937" alt="Go 1.22+"></a>
  <img src="https://img.shields.io/badge/Agent-Linux-0ea5e9?labelColor=1f2937" alt="Agent Linux">
</p>

<p>
  <b><a href="#目录结构">目录结构</a></b> ·
  <b><a href="#系统要求">系统要求</a></b> ·
  <b><a href="#构建">构建</a></b> ·
  <b><a href="#配置">配置</a></b> ·
  <b><a href="#运行">运行</a></b> ·
  <b><a href="#安装为服务">安装为服务</a></b> ·
  <b><a href="#任务与协议">任务与协议</a></b> ·
  <b><a href="#升级与回滚">升级与回滚</a></b> ·
  <b><a href="#排障">排障</a></b>
</p>

</div>

---

**Agent 的边界：**

- **只执行固定任务** — `probe`、`scan`、`disable`、`enable`、`list_changes`、`restore_backup`、`test`、`reload`、`update`
- **不执行任意 Shell** — 不接收命令字符串，只接受结构化参数
- **修改前备份** — `nginx -t` 与 reload 成功后清理本次备份，失败保留用于排查与回滚
- **无外部运行时依赖** — 单个静态二进制，仅依赖 `github.com/gorilla/websocket`

## 目录结构

```text
agent/
├── config.example.json             配置示例（敏感项留空）
├── go.mod                          Go module，版本以 go.mod 为准
├── README.md                       中文说明
├── README.en.md                    English README
├── cmd/nacos-agent/
│   ├── main.go                     命令行入口、心跳与任务分发
│   └── version_marker.go           版本标记，服务端上传时据此识别版本
└── internal/
    ├── api/                        服务端 HTTP 客户端
    ├── config/                     本地配置结构、默认值与版本号
    ├── identity/                   machine-id 与本地 UUID 回退
    ├── logging/                    按大小轮转的文件日志
    ├── nginx/                      nginx 解析、注释、恢复、test/reload
    ├── service/                    systemd 服务安装与卸载
    ├── update/                     下载校验、替换与重启
    └── wshb/                       WebSocket 连接、重连与任务回执
```

## 系统要求

| 项目 | 要求 |
|:--|:--|
| 操作系统 | Linux（amd64 / arm64）；服务安装依赖 systemd |
| 构建环境 | Go 1.22 或更高版本，以 `agent/go.mod` 的 `go` 指令为准 |
| nginx | 已安装 `nginx`，或在 PATH 与常见路径中可探测 |
| 权限 | 目标配置文件可读写；可执行 `nginx -t` 与 `nginx -s reload` |

Agent 不读写数据库，不访问 Nacos，只通过 WebSocket/HTTP 与服务端通信。

## 构建

需要 Go 1.22 或更高版本。以下三条也是本目录的验证基线：

```bash
cd agent
go build ./...
go vet ./...
go test ./...
```

交叉编译：

```bash
# Linux amd64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/nacos-agent-linux-amd64 ./cmd/nacos-agent

# Linux arm64
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/nacos-agent-linux-arm64 ./cmd/nacos-agent
```

`-trimpath` 去掉构建机路径，`-ldflags "-s -w"` 去掉符号表与调试信息，通常能再瘦 20%~30%，代价是无法用 dlv、gdb 直接调试；需要线上排查时另编一份不裁剪的版本。

注入版本号：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -X nacos-switch-agent/internal/config.Version=1.0.0" \
  -o dist/nacos-agent-linux-amd64 ./cmd/nacos-agent
```

**必须使用包目录 `./cmd/nacos-agent`**：该目录下的 `version_marker.go` 会把 `nacos-agent-version:X.Y.Z` 标记写进产物，服务端上传时据此自动识别版本。只编译 `main.go` 时程序仍能运行，但产物没有该标记，上传时只能手工填写版本号。

发布新版本时同步更新三处版本：

| 位置 | 变量 |
|:--|:--|
| `internal/config/config.go` | `Version`（运行期 `-version` 与心跳上报） |
| `cmd/nacos-agent/version_marker.go` | `embeddedVersion`（服务端上传识别） |
| 构建命令 | `-ldflags -X nacos-switch-agent/internal/config.Version=...` |

## 配置

加载顺序为 **命令行参数 > 环境变量 > JSON 配置文件 > 默认值**。

配置文件查找顺序：

1. `-config` 指定的路径（必须存在）
2. 环境变量 `NS_CONFIG_FILE` 指定的路径（必须存在）
3. 可执行文件同目录 `config.json`
4. `/etc/nacos-agent/config.json`

配置文件按严格 JSON 解析：出现未知字段或多余内容会启动失败。

### 环境变量

| 字段 | 等价环境变量 | 说明 |
|:--|:--|:--|
| `serverUrl` | `NS_SERVER_URL` | 服务端地址，必须是 http/https 绝对地址 |
| `token` | `NS_AGENT_TOKEN` | Agent 注册令牌，对应请求头 `X-Agent-Token` |
| `hostname` | `NS_HOSTNAME` | 上报主机名，留空使用系统主机名 |
| `role` | `NS_ROLE` | Agent 角色：`nginx`（默认）、`service`，或字符串数组 `["nginx","service"]` |
| `serviceLogs` | `NS_SERVICE_LOGS` | 服务名到单一日志路径的 JSON 对象；仅角色包含 `service` 时生效 |
| `heartbeatSec` | 无 | 心跳间隔（秒）；0 使用默认值 30，负数启动失败 |
| `logFile` | `NS_LOG_FILE` | 日志文件路径，留空写入二进制同目录 `agent.log` |
| `logMaxMb` | `NS_LOG_MAX_MB` | 单个日志文件上限（MB）；0 使用默认值 10，负数启动失败 |
| `logBackups` | `NS_LOG_BACKUPS` | 保留的历史日志文件个数；0 表示不保留历史，负数启动失败 |

服务名相关：`-name` / `NS_SERVICE_NAME`（默认 `nacos-agent`）、`-displayname` / `NS_DISPLAY_NAME`（默认 `Nacos Switch Agent`）。

### 示例配置

```json
{
  "serverUrl": "http://10.0.0.10:8080",
  "token": "<AGENT_TOKEN>",
  "hostname": "",
  "role": "nginx",
  "serviceLogs": {},
  "heartbeatSec": 30,
  "logFile": "",
  "logMaxMb": 10,
  "logBackups": 2
}
```

实例服务主机示例：

```json
{
  "serverUrl": "http://10.0.0.10:8080",
  "token": "<AGENT_TOKEN>",
  "hostname": "app-01-service",
  "role": "service",
  "serviceLogs": {
    "demo-web": "/data/apps/demo-web/logs/*.log",
    "demo-service": "/data/apps/demo/demo-service-boot-2.3.4/logs/default.log"
  }
}
```

同机同时需要 nginx 与日志检查示例：

```json
{
  "serverUrl": "http://10.0.0.10:8080",
  "token": "<AGENT_TOKEN>",
  "hostname": "web-01-nginx",
  "role": ["nginx", "service"],
  "serviceLogs": {
    "demo-web": "/data/apps/demo-web/logs/*.log"
  }
}
```

`role` 可写单个字符串或字符串数组，单元素数组与字符串等价。`serviceLogs` 是「服务名 → 单一日志路径」对象，服务名必须与 Nacos 实例服务名完全一致；路径支持 `*` 跨级与 `**` 多级，命中多个文件时取最新修改时间。旧 `logPath` 配置已由 `serviceLogs` 取代；仅配置 `nginx` 时即使保留 `serviceLogs` 也会被忽略。

必须填写 `serverUrl` 与 `token`（在「Agent 管理 → Agent 令牌」中创建）。机器标识自动读取 `/etc/machine-id`；缺失时在二进制同目录生成 `.agent-id`。

### 命令行参数

| 参数 | 等价环境变量 | 说明 |
|:--|:--|:--|
| `-config` | `NS_CONFIG_FILE` | 配置文件路径 |
| `-server` | `NS_SERVER_URL` | 服务端地址 |
| `-token` | `NS_AGENT_TOKEN` | 注册令牌 |
| `-hostname` | `NS_HOSTNAME` | 上报主机名 |
| `-role` | `NS_ROLE` | Agent 角色：单角色、逗号分隔或 JSON 数组，如 `nginx,service` |
| `-service-logs` | `NS_SERVICE_LOGS` | 服务名到日志路径的 JSON 对象 |
| `-log` | `NS_LOG_FILE` | 日志文件路径 |
| `-log-max-mb` | `NS_LOG_MAX_MB` | 单个日志文件上限（MB） |
| `-log-backups` | `NS_LOG_BACKUPS` | 历史日志保留个数 |
| `-name` | `NS_SERVICE_NAME` | systemd 服务名 |
| `-displayname` | `NS_DISPLAY_NAME` | 服务显示名 |
| `-install` | 无 | 安装并启动 systemd 服务 |
| `-uninstall` | 无 | 停止并卸载 systemd 服务 |
| `-service` | 无 | 服务方式运行，日志不写 stdout |
| `-v`、`-version` | 无 | 显示版本信息并退出 |

## 运行

```bash
# 本地开发：显式指定当前目录的配置文件
./nacos-agent -config ./config.json

# 查看版本
./nacos-agent -version
```

`go run` 编译出的临时可执行文件在系统临时目录下，因此「可执行文件同目录 `config.json`」这条默认查找在 `go run` 下不生效；本地开发请用 `-config` 或 `NS_CONFIG_FILE` 指定配置。

常驻运行建议安装为 systemd 服务。

## 安装为服务

```bash
sudo mkdir -p /etc/nacos-agent
sudo cp config.example.json /etc/nacos-agent/config.json
sudo vi /etc/nacos-agent/config.json

sudo ./nacos-agent -install -config /etc/nacos-agent/config.json
sudo systemctl status nacos-agent
```

`-install` 会写入 `/etc/systemd/system/nacos-agent.service`：

- `ExecStart` 为安装时二进制的绝对路径，并带上 `-config` 参数
- `StandardOutput` 与 `StandardError` 均为 `null`，日志由 Agent 自己写入 `agent.log`
- `SyslogIdentifier=nacos-agent`
- `Restart=always`、`RestartSec=10`

`-install` 不会把命令行中的 `-role` / `-service-logs` 写入配置文件或 systemd 单元，请在安装前完成配置文件编辑。

二进制路径需保持稳定；安装后移动或改名二进制，请先 `-uninstall` 再重新安装。自定义服务名使用 `-name`，卸载时需带同一个 `-name`：

```bash
sudo ./nacos-agent -install -name nacos-agent-test
sudo ./nacos-agent -uninstall -name nacos-agent-test
```

`-uninstall` 只停止服务并删除单元文件，配置与日志保留。

## 日志

- 默认写入二进制同目录 `agent.log`
- 可用 `logFile` / `NS_LOG_FILE` / `-log` 覆盖
- 单个文件超过 `logMaxMb`（默认 10 MB）时轮转，保留 `logBackups`（默认 2，即共 3 个文件）个历史文件
- 前台运行时同时输出到 stdout 与文件；`-service` 或 systemd 服务模式下不写 stdout

## 任务与协议

### 心跳

```http
POST /api/agent/heartbeat
X-Agent-Token: <token>
```

请求体包含 `uuid`、`hostname`、`platform`、`arch`、`version`、`role`、`roles`、`serviceLogs` 与兼容字段 `logPaths`。`roles` 是完整角色集合，`role` 是兼容旧服务端的主角色；服务端按 `uuid` 新增或刷新 Agent 记录，WebSocket 握手前必须先成功发送一次心跳。

### WebSocket

```text
GET /api/agent/ws?uuid=<uuid>&hostname=<hostname>
X-Agent-Token: <token>
```

服务端下发：

```json
{
  "type": "task",
  "taskId": "任务键",
  "taskType": "disable",
  "payload": {},
  "timeoutSec": 60
}
```

Agent 回执：

```json
{"type":"task_result","taskId":"任务键","ok":true,"result":{},"error":""}
```

断线后按指数退避重连，最长退避 30 秒。

### 任务类型

| taskType | payload | result |
|:--|:--|:--|
| `probe` | `confPath` | 文件可读写、nginx 版本、`nginx -t` 结果 |
| `scan` | `confPath` | locations、upstream servers、注释标记 |
| `disable` | `confPath`、`address`、`backupKeep` | `changed`、`matched`、`message`；成功后 `backupFile` 为空 |
| `enable` | 同上 | 同上 |
| `list_changes` | `confPath` | 当前注释标记列表 |
| `restore_backup` | `confPath`、`backupFile` | `changed`、`message` |
| `test` | 无 | `nginx -t` 输出 |
| `reload` | 无 | `nginx -s reload` 输出 |
| `update` | `version`、`sha256`、`downloadUrl` | `version`、`sha256`、`message` |
| `log_check` | `items[]{serviceName,windowSec}` | `items[]{serviceName,path,exists,readable,size,mtimeUnix,nowUnix,active,matched,error}` |

`confPath` 支持多行绝对路径与 `*` 等通配符，Agent 会解析符号链接并只处理普通文件；同一配置文件的任务通过进程内互斥与锁文件串行执行。

`disable` / `enable` 成功后删除本次任务创建的备份；失败或回滚时保留备份。`backupKeep` 控制失败场景下每个配置文件的备份上限。

## 自更新

服务端在心跳发现更高版本，或管理员在「Agent 管理」中推送更新时，通过 WebSocket 下发 `update` 任务：

1. Agent 下载新二进制到 `<二进制>.new`
2. 校验 SHA-256
3. 把当前二进制备份为 `<二进制>.bak`
4. 替换二进制并启动新进程
5. 新版本重新心跳并上报版本

任一步失败都会保留旧二进制；SHA-256 不匹配时会删除 `.new`。

## 升级与回滚

### 升级

1. 在「Agent 管理 → Agent 更新」按架构上传新版本二进制（`linux/amd64`、`linux/arm64`）
2. 在 Agent 列表点击「更新」推送单机，或按全部主机 / 指定 IP / CIDR / IP 范围批量推送
3. 开启全局 `AUTO_UPDATE` 或单台自动更新后，心跳发现更高版本会自动更新
4. 服务端按 Agent 上报的架构选择最新二进制，版本不高于当前时跳过

### 回滚

新版本无法启动或功能异常时：

```bash
sudo systemctl stop nacos-agent
sudo mv /path/to/nacos-agent.bak /path/to/nacos-agent
sudo systemctl start nacos-agent
sudo systemctl status nacos-agent
```

回滚后 Agent 在下一次心跳中上报旧版本号。

## 排障

| 现象 | 排查 |
|:--|:--|
| 启动提示未配置服务端地址 | 检查 `serverUrl`、`NS_SERVER_URL` 或 `-server` |
| 启动提示未配置注册令牌 | 检查 `token`、`NS_AGENT_TOKEN` 或 `-token`；令牌需在「Agent 令牌」中启用 |
| 心跳/WebSocket 401 | 令牌被停用或删除；主机名绑定不匹配 |
| Agent 一直离线 | 检查服务端地址、网络、防火墙与 `systemctl status nacos-agent` |
| 未找到 nginx 可执行文件 | 将 nginx 加入 PATH，或安装到 `/usr/sbin/nginx`、`/usr/local/nginx/sbin/nginx` 等常见路径 |
| 配置文件不可读写 | 检查目标文件权限与运行用户 |
| 未匹配到任何配置文件 | 检查 `confPath` 是否为绝对路径、通配符是否能匹配实际文件 |
| 配置文件正在被其他任务修改 | 同一文件已有任务在跑，或锁文件残留；确认无任务后可删除 `<文件>.nacos-switch.lock` |
| `nginx -t` 失败 | 查看 Agent 返回的输出；确认目标文件被主配置 include |
| reload 失败 | 确认 Agent 有权限向 nginx master 发送信号，pid 路径正确 |
| 更新失败 | 查看任务错误；确认服务端已上传对应平台/架构二进制、SHA-256 与版本 |
| 日志文件不可用 | 检查 `logFile` 目录权限；不可用时 Agent 回退到 stdout |

## 相关文档

- [完整手册](../docs/manual.md)：本地开发、Docker 与生产部署、使用说明、API、数据库与排障
- [Agent 协议](../docs/agent-protocol.md)：心跳、WebSocket 消息、任务类型与更新流程
- [项目 README](../README.md)：平台整体说明
- [English README](README.en.md)

## 已知限制与风险

- 仅支持 Linux 与 systemd 服务方式运行
- 只接受固定任务类型，不执行任意 Shell；需要在服务端新增任务时同步升级 Agent
- 多文件变更逐个备份，整体 `nginx -t`/reload 失败会回滚已修改文件，但无法保证跨文件事务
- 自更新依赖服务端在线、WebSocket 可用与 SHA-256 校验；回滚需人工恢复 `.bak`
- Agent 依赖本机 nginx 可执行文件与配置文件权限；容器化或非标准路径需自行确保可探测