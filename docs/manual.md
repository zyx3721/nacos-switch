# nacos-switch — 完整手册

> Nacos 实例批量上下线与 nginx 联动平台（Go + React + nginx Agent）。本手册面向部署、运维与二次开发者，覆盖本地开发、Docker 与生产部署、使用流程、接口清单、数据库、Agent 协议与排障。

## 目录

- [一、项目介绍](#一项目介绍)
- [二、本地开发快速启动](#二本地开发快速启动)
- [三、Docker Compose 快速部署（推荐）](#三docker-compose-快速部署推荐)
- [四、生产环境部署](#四生产环境部署)
- [五、使用说明](#五使用说明)
- [六、API 文档](#六api-文档)
- [七、数据库说明](#七数据库说明)
- [八、Agent 协议](#八agent-协议)
- [九、常见问题与排障](#九常见问题与排障)
- [十、安全建议](#十安全建议)
- [十一、开发与验证](#十一开发与验证)
- [十二、文档与版本](#十二文档与版本)

# 一、项目介绍

## 1.1 项目简介

nacos-switch 把原来只能在 nginx 服务器终端执行的 Nacos 实例批量上下线脚本，改造成一套自托管 Web 平台：

- 服务端：Go + chi + SQLite，提供 REST API 与 SSE
- 控制台：React 19 + TanStack Start（Nitro），由 nginx 反向代理，无登录，左侧菜单直接操作
- Agent：独立 Go module，部署在 nginx 服务器，负责配置解析、注释/恢复、`nginx -t` 与 reload
- 存储：SQLite 单文件，保存环境、nginx 目标、Agent、审计日志与运行配置

## 1.2 核心功能

| 能力 | 说明 |
| --- | --- |
| 多环境 | Nacos 1.x / 2.x / 3.x，地址、命名空间、分组、集群、凭据、并发数与日志检查参数保存到 SQLite |
| 实例加载 | 并发拉取服务与实例，空服务跳过，自动分页，展示健康、上下线、临时实例、权重与元数据 |
| 批量上下线 | 多选、全选本页、按版本保护原属性、已达标跳过、失败项重试 |
| nginx 联动 | location / upstream server 注释与恢复，`nginx -t`、reload、失败回滚、幂等 |
| Agent 管理 | 注册令牌、心跳、WebSocket、任务记录、Linux 二进制托管、单机/批量推送更新 |
| 审计日志 | 实例、环境、nginx、Agent 与审计管理操作留痕，支持模块/结果/时间筛选、详情、导出与清空；导出与清空操作同样留痕 |
| 运行配置 | 任务超时、备份保留、审计日志保留、CIDR 白名单与 Agent 自动更新通过环境变量配置 |
| 界面 | 浅色/深色主题、侧边栏、卡片、表格、弹窗、分页与自定义下拉控件 |

## 1.3 数据与安全边界

- SQLite 默认路径 `data/nacos_switch.db`，WAL 模式，连接固定 `MaxOpenConns(1)`。
- Nacos 密码与 AccessToken 使用 AES-256-GCM 加密，密钥首次启动时生成并保存在数据库 `app_secret` 表；重建数据库会生成新密钥，原 Nacos 凭据需要重新录入。
- 控制台**无登录**；默认监听 `127.0.0.1:8080`，生产环境必须通过反向代理、CIDR 白名单与内网边界控制。
- Agent 使用服务端注册令牌直连；只接受固定任务类型，配置文件路径由控制台 nginx 目标指定（支持多行与通配符）。
- 后端日志统一英文；前端与 API `message` 为用户可见中文。

## 1.4 技术栈

### 1.4.1 后端

| 项 | 选型 |
| --- | --- |
| 语言 | Go 1.25+ |
| HTTP 路由 | go-chi/chi v5 |
| 数据库 | modernc.org/sqlite（纯 Go，无 CGO） |
| 实时通信 | SSE（浏览器进度）、gorilla/websocket（Agent） |
| 安全 | AES-256-GCM、Agent 注册令牌独立管理 |

### 1.4.2 前端

| 项 | 选型 |
| --- | --- |
| 框架 | React 19 + TypeScript 5 |
| 构建 | Vite 7 + TanStack Start + Nitro |
| 路由与数据 | TanStack Router / Query（文件路由） |
| 样式与组件 | Tailwind CSS 4、Radix UI、lucide-react、sonner |
| 主题 | 浅色 / 深色，CSS 变量 `ns-*` |

### 1.4.3 Agent

| 项 | 选型 |
| --- | --- |
| 语言 | Go 1.22+ |
| 通信 | HTTP + gorilla/websocket |
| 依赖 | 标准库 + WebSocket |
| 平台 | Linux amd64/arm64、Windows amd64/arm64 |

## 1.5 项目结构

```text
nacos-switch/
├── .github/workflows/             GitHub Actions：应用与 Agent 发布
├── backend/                       Go 服务端
│   ├── cmd/server/                服务端入口
│   ├── config/                    环境变量与 .env 加载
│   ├── internal/
│   │   ├── buildinfo/             编译期版本信息
│   │   ├── domain/                数据模型
│   │   ├── repository/            schema.go、store.go 与各域查询
│   │   ├── nacos/                 1.x / 2.x / 3.x 适配
│   │   ├── spug/                  Spug 3.x / 4.x 客户端、认证与能力探测
│   │   ├── security/              AES-GCM
│   │   └── service/               实例加载、批量编排与多 nginx 目标 fan-out、Agent 通道、SSE、Spug 匹配
│   ├── data/                      SQLite 数据库与日志目录（运行时生成）
│   ├── docs/                      Swagger/OpenAPI 生成产物
│   ├── router/                    app.go、response.go、spug.go 与各域处理器
│   │   └── swagger/               OpenAPI 注解、文档模型与 Swagger UI
│   └── .env.example               环境变量模板
├── agent/                         部署在 nginx 或实例服务器的通用 Agent
│   ├── README.md                  Agent 中文说明
│   ├── README.en.md               Agent English README
│   ├── cmd/nacos-agent/           Agent 入口：参数解析、运行模式与版本标记
│   └── internal/
│       ├── api/                   服务端 HTTP 客户端
│       ├── config/                本地配置与版本
│       ├── identity/              机器标识与本地 UUID 回退
│       ├── logcheck/              实例服务日志路径解析与活跃检查
│       ├── logging/               日志轮转
│       ├── service/               systemd 服务安装与卸载
│       ├── nginx/                 解析、注释、恢复、test/reload
│       ├── update/                自更新
│       └── wshb/                  WebSocket 与重连
├── frontend/                      React 控制台
│   ├── src/
│   │   ├── routes/                文件路由与根文档
│   │   ├── pages/                 六个页面组件
│   │   ├── components/            布局、状态、弹窗、后台任务、在线访客、分批计划、Spug 设置与发布联动、Nginx 操作列、Agent 面板与基础 UI
│   │   ├── lib/                   API、SSE、分批选组、工具
│   │   ├── router.tsx             getRouter 入口
│   │   ├── routeTree.gen.ts       自动生成的路由树
│   │   ├── server.ts              TanStack Start 服务端入口
│   │   ├── start.ts               应用启动实例
│   │   └── styles.css             主题与组件样式
│   ├── .env.example               开发代理目标
│   └── package.json
├── deploy/                        Dockerfile、nginx、supervisor、compose
├── docs/                          本手册、Agent 协议
└── scripts/                       前后端运行脚本、升级脚本
```

# 二、本地开发快速启动

## 2.1 环境要求

- Go 1.25+（后端）
- Node.js 22+（前端）

> 后端使用纯 Go SQLite 驱动（`modernc.org/sqlite`），无需安装 GCC 或 CGO 环境。
>

## 2.2 克隆项目

```bash
git clone https://github.com/zyx3721/nacos-switch.git
cd nacos-switch
```

## 2.3 后端配置与启动

1. 进入后端目录下载依赖：

```bash
cd backend
go mod download
```

2. 配置环境变量：

```bash
# 步骤1：复制模板文件
cp .env.example .env

# 步骤2：编辑 .env，按实际环境修改监听地址、密钥等信息
vim .env
# 后端监听地址
ADDR=127.0.0.1:8080

# SQLite 数据库文件路径
DB_PATH=./data/nacos_switch.db

# Agent 注册令牌初始值；留空时自动生成并保存到 SQLite
AGENT_TOKEN=

# Agent 任务超时（秒），范围 5-600
TASK_TIMEOUT_SEC=60

# 失败或回滚时保留的 nginx 备份上限，范围 1-200；成功 reload 的备份会立即清理
NGINX_BACKUP_KEEP=20

# 上下线日志检查参数在控制台「环境配置」中按环境设置：
# 下线缓冲秒数、每轮等待秒数、最大检查轮数与总轮数倍数

# 审计日志保留天数，范围 1-3650；同时清理过期操作记录与 Agent 任务
AUDIT_LOG_DAYS=180

# 访问白名单；逗号分隔的 CIDR 或 IP，留空表示不限制
# 示例：10.0.0.0/8,192.168.1.0/24,192.168.1.10
# 格式不合法时服务端启动失败
ACCESS_ALLOWLIST=

# 是否在心跳发现新版本时自动更新 Agent；true / false
AUTO_UPDATE=false
```

后端启动时自动按自定义 `-env` 路径 → `.env` → `backend/.env` → 可执行文件同目录 `.env` 的顺序读取首个存在的文件（环境变量中已显式设置的项优先）。

后端同时支持命令行参数，显式传入的参数优先于环境变量与 `.env` 文件；`./nacos-switch -v` 可查看版本信息（版本、commit、构建时间），`./nacos-switch -h` 查看全部参数：

| 参数 | 等价环境变量 | 说明 |
| --- | --- | --- |
| `-env` | 无 | 指定 `.env` 配置文件路径，默认按 `./.env`、`backend/.env`、可执行文件同目录顺序查找 |
| `-addr` | `ADDR` | 后端监听地址 |
| `-port` | `PORT` | 后端监听端口，未设置 `-addr` 时生效 |
| `-db` | `DB_PATH` | SQLite 数据库路径 |
| `-agent-token` | `AGENT_TOKEN` | Agent 注册令牌初始值；留空自动生成 |
| `-task-timeout` | `TASK_TIMEOUT_SEC` | Agent 任务超时秒数，范围 5-600 |
| `-nginx-backup-keep` | `NGINX_BACKUP_KEEP` | 失败或回滚时保留的 nginx 备份上限，范围 1-200 |
| `-audit-log-days` | `AUDIT_LOG_DAYS` | 审计日志保留天数，范围 1-3650 |
| `-access-allowlist` | `ACCESS_ALLOWLIST` | 访问白名单，逗号分隔的 CIDR 或 IP |
| `-auto-update` | `AUTO_UPDATE` | Agent 自动更新开关，如 `-auto-update=true` |
| `-v`、`-version` | 无 | 显示版本信息并退出 |

凭据加密密钥不再通过参数或环境变量配置：首次启动自动生成 32 字节随机密钥并保存到数据库 `app_secret` 表，后续启动直接读取；删除数据库会生成新密钥，原 Nacos 凭据需要重新录入。

3. 运行后端服务：

```bash
# 方式1：前台运行（终端关闭则服务停止）
go run cmd/server/main.go

# 方式2：后台运行（日志输出到 app.log）
nohup go run cmd/server/main.go > app.log 2>&1 &
```

后端服务默认运行在 `http://localhost:8080` ，如需指定地址和端口，可修改环境变量文件内的 `ADDR` 参数，或直接使用 `-addr` 命令行参数（优先级高于环境变量）。

## 2.4 Agent 配置与启动

**注：这一步只在 Nginx 服务器上，并只需配置启动 Agent。**

1. 在 Nginx 服务器上进入 Agent 目录，下载相关依赖：

```bash
cd agent
go mod download
```

2. 创建 `config.json` 文件配置信息：

```bash
vim config.json
# Agent 配置
{
  "serverUrl": "",
  "token": "",
  "hostname": "",
  "role": "nginx",
  "serviceLogs": {},
  "heartbeatSec": 30,
  "logFile": "",
  "logMaxMb": 10,
  "logBackups": 2
}
```

**配置参数说明**：

| 字段 | 说明 | 默认值 | 等价环境变量 |
|:--|:--|:--|:--|
| `serverUrl` | 服务端地址，必须是 http/https 绝对地址 | 空 | `NS_SERVER_URL` |
| `token` | Agent 注册令牌，对应请求头 `X-Agent-Token` | 空 | `NS_AGENT_TOKEN` |
| `hostname` | 上报主机名，同时作为 Agent 机器标识；留空使用系统主机名。同一台主机部署多个 Agent 时必须为每个实例配置不同值 | 系统主机名 | `NS_HOSTNAME` |
| `role` | Agent 角色：`nginx`、`service`，或同时包含两者的字符串数组；`service` 用于实例服务日志检查 | `nginx` | `NS_ROLE` |
| `serviceLogs` | 服务名到单一日志路径的 JSON 对象；仅角色包含 `service` 时生效，路径支持 `*` 跨级与 `**` 多级 | 空 | `NS_SERVICE_LOGS` |
| `heartbeatSec` | 心跳间隔（秒）；0 使用默认值 30，负数启动失败 | `30` | 无 |
| `logFile` | 日志文件路径，留空写入二进制同目录 `agent.log` | 同目录 `agent.log` | `NS_LOG_FILE` |
| `logMaxMb` | 单个日志文件上限（MB）；0 使用默认值 10，负数启动失败 | `10` | `NS_LOG_MAX_MB` |
| `logBackups` | 保留的历史日志文件个数；0 表示不保留历史，负数启动失败 | `2`（共 3 个文件） | `NS_LOG_BACKUPS` |

- 优先级：**命令行参数 > 环境变量 > JSON 配置文件 > 默认值**
- 配置文件查找顺序：`-config` 指定路径 → 环境变量 `NS_CONFIG_FILE` → 可执行文件同目录 `config.json` → `/etc/nacos-agent/config.json` → 旧路径 `/etc/nacos-nginx-agent/config.json`

- 主机标识：Agent 以 `hostname` 作为服务端识别的主机标识
- 多实例：同一台主机部署多个 Agent 实例时，必须为每个实例配置不同的 `hostname`，否则服务端会视为同一 Agent 并互相踢掉长连接
- 双角色：同时需要 nginx 与日志检查能力时，使用一个 Agent 并把 `role` 配置为 `["nginx","service"]`，不需要部署两个实例

3. 运行 Agent 服务：

```bash
# 本地开发：显式指定当前目录的配置文件
go run ./cmd/nacos-agent --config config.json

# 编译出二进制后再运行
go build -o nacos-agent ./cmd/nacos-agent
./nacos-agent --config config.json
```

> **说明**：`go run` 编译出的临时可执行文件在系统临时目录下，因此「可执行文件同目录 `config.json`」这条默认查找**在 `go run` 下不生效**，本地开发必须用 `--config` 或环境变量 `NS_CONFIG_FILE` 指定配置；编译成二进制并放在配置文件同目录后，才可以省掉 `--config`。
>
> **注意**：`go run ./cmd/nacos-agent` 指向**包目录**，会编译该目录下全部源文件（含 `version_marker.go` 的版本标记）；`go run ./cmd/nacos-agent/main.go` 只编译单个文件，虽能启动，但产物不含版本标记，上传到管理端时无法自动识别版本。对外发布的二进制请始终使用包目录构建，详见 [4.3](#43-agent-构建与配置)。
>
> 日志默认写入二进制同目录的 `agent.log`，轮转上限与保留个数可调：`-log-max-mb`（默认 10 MB）、`-log-backups`（默认 2，即共 3 个文件），对应环境变量 `NS_LOG_MAX_MB`、`NS_LOG_BACKUPS`；日志路径可用 `-log` 或 `logFile` 覆盖。需要安装为系统服务时用 `-install`，见 [4.3](#43-agent-构建与配置)。

## 2.5 前端配置与启动

1. 进入前端目录下载相关依赖：

```bash
cd frontend
npm install
```

2. 配置 API 地址（可选）：

```bash
# 配置说明：
# - 后端端口 = 8080：无需创建 .env 文件（默认值为 http://127.0.0.1:8080）
# - 后端端口 ≠ 8080：需要创建 .env 文件（指定正确端口，例如后端端口改为 8090）
#   创建 .env 文件，例如：
echo "VITE_API_BASE_URL=http://localhost:8080" > .env
```

3. 启动前端服务：

```bash
# 方式1：前台运行（终端关闭则服务停止）
npm run dev
# 如果要指定外部访问和监听端口，可执行例如：
npm run dev -- --host --port 5173

# 方式2：后台运行（日志输出到 ns-frontend.log）
nohup npm run dev > ns-frontend.log 2>&1 &
```

前端服务默认运行在 `http://localhost:5173/` 。

## 2.6 访问系统

- **首页**：`http://localhost:5173`
- **API 文档**：`http://localhost:8080/swagger/index.html`
- **健康检查**：`http://localhost:8080/api/health`

# 三、Docker Compose 快速部署（推荐）

## 3.1 部署目录结构

Docker Compose 部署相关文件统一放在 `deploy/` 目录下。`nacos-switch` 单镜像内包含 Go 后端、Nginx 和前端 Nitro SSR 服务，并通过 Supervisor 管理多进程。

仓库内置文件结构：

```bash
deploy/
├── Dockerfile            # 多阶段镜像构建：前端构建、后端构建、运行时镜像
├── docker-compose.yml    # 服务编排配置
├── entrypoint.sh         # 容器启动入口，交给 Supervisor 拉起各进程
├── nginx.conf            # 容器内 Nginx 配置，负责静态资源、API 与页面反代
├── supervisord.conf      # 容器内多进程管理配置
└── .env.example          # 环境变量模板
```

首次部署时需要从 `.env.example` 复制生成 `.env`，运行后会在 `deploy/` 下生成持久化目录：

```bash
deploy/
├── .env                  # 实际环境变量文件
├── data/                 # 应用数据挂载目录
│   ├── nacos_switch.db   # SQLite 数据库（首次启动自动创建）
│   └── logs/             # 运行日志
```

镜像构建时会分别生成前端 `.output` 产物和后端二进制；运行时由 Supervisor 同时管理 Go 后端、Nginx 和前端 Nitro SSR 服务。

运行时只复制前端 `.output` 产物，并在 `/app/frontend` 执行 `node .output/server/index.mjs`。Nginx 直接托管 `.output/public/assets` 等静态资源，并将 `/api/`、`/download/` 和 `/swagger/` 反向代理到后端。

## 3.2 准备配置文件

进入 `deploy` 目录，创建 `.env` 环境变量文件：

```bash
cd deploy
vim .env
```

`.env` 文件内容参考：

```bash
# Agent 注册令牌初始值；留空则自动生成并保存到 SQLite
AGENT_TOKEN=

# Agent 任务超时（秒），范围 5-600
TASK_TIMEOUT_SEC=60

# 失败或回滚时保留的 nginx 备份上限，范围 1-200；成功 reload 的备份会立即清理
NGINX_BACKUP_KEEP=20

# 上下线日志检查参数在控制台「环境配置」中按环境设置：
# 下线缓冲秒数、每轮等待秒数、最大检查轮数与总轮数倍数

# 审计日志保留天数，范围 1-3650；同时清理过期操作记录与 Agent 任务
AUDIT_LOG_DAYS=180

# 访问白名单；逗号分隔的 CIDR 或 IP，留空表示不限制
# 示例：10.0.0.0/8,192.168.1.0/24,192.168.1.10
# 格式不合法时服务端启动失败
ACCESS_ALLOWLIST=

# 是否在心跳发现新版本时自动更新 Agent；true / false
AUTO_UPDATE=false
```

**配置参数说明详情见 [2.3](#23-后端配置与启动)。** 

## 3.3 构建镜像（可选）

如果不想使用阿里云镜像仓库的镜像，可直接在本地手动构建（默认使用阿里云镜像仓库地址）：

```bash
# 在 deploy/ 目录下构建（构建上下文为项目根目录）
cd deploy
docker build \
  -f Dockerfile \
  -t nacos-switch:latest \
  --build-arg ALPINE_MIRROR=mirrors.aliyun.com \
  ..
```

然后修改 `deploy/docker-compose.yml` 中 `nacos-switch` 服务的 `image` 字段为 `nacos-switch:latest`。

常用构建参数：

| 参数                                            | 默认值                           | 说明                                         |
| ----------------------------------------------- | -------------------------------- | -------------------------------------------- |
| `ALPINE_MIRROR`                                 | 空                               | Alpine apk 镜像源（如 `mirrors.aliyun.com`） |
| `NPM_REGISTRY`                                  | `https://registry.npmmirror.com` | 前端 npm 镜像源                              |
| `GOPROXY`                                       | `https://goproxy.cn,direct`      | Go 模块代理                                  |
| `APP_VERSION` / `APP_COMMIT` / `APP_BUILD_DATE` | `dev` / `unknown`                | 版本信息注入（CI 构建时传入）                |

## 3.4 启动服务

```bash
cd deploy
docker compose up -d
```

compose 文件默认将 `80` 端口映射到宿主机，并把 `./data` 挂载到容器内 `/app/data`；如需修改端口或数据目录，编辑 `docker-compose.yml` 后重新执行 `docker compose up -d`。

## 3.5 服务管理

```bash
# 查看服务状态
docker compose ps

# 查看实时日志
docker compose logs -f

# 重启服务
docker compose restart

# 停止所有服务
docker compose down

# 停止并删除数据卷（谨慎！数据会丢失）
docker compose down -v
```

## 3.6 访问系统

服务启动后，访问以下地址：

- **首页**：`http://your-domain.com`
- **API 文档**：`http://your-domain.com/swagger/index.html`
- **健康检查**：`https://your-domain.com/api/health`

## 3.7 宿主机 Nginx 反代（可选）

如需通过宿主机 Nginx 统一配置公网域名、HTTPS 证书或多站点入口，可将 `deploy/docker-compose.yml` 中的端口映射改为非 80 端口（如 `8080:80`），再由宿主机 Nginx 反向代理到容器内 Nginx。

此时请求链路为：

```text
浏览器 -> 宿主机 Nginx -> nacos-switch 容器内 Nginx -> Go 后端 / 前端 SSR 服务
```

### 3.7.1 HTTP 示例

```bash
server {
    listen 80;
    server_name your-domain.com;

    # 限制上传文件大小（可选）
    client_max_body_size 500m;

    # 日志配置
    access_log /usr/local/nginx/logs/nacos-switch-access.log;
    error_log /usr/local/nginx/logs/nacos-switch-error.log warn;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # 超时配置
        proxy_connect_timeout 60s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
    }
}
```

### 3.7.2 HTTPS 示例

> HTTPS 示例（含 80→443 跳转，请替换证书路径）：

```nginx
# HTTP 80端口配置，自动重定向到HTTPS
server {
    listen 80;
    server_name your-domain.com;   # 修改为你的域名/主机名，例如：nacos-switch.cn
    return 301 https://$host$request_uri;
}

# nacos-switch 站点 HTTPS 配置
server {
    # listen 443 ssl http2;  # Nginx 1.25 以下版本写法
    listen 443 ssl;
    http2 on;
    server_name your-domain.com;   # 修改为你的域名/主机名，例如：nacos-switch.cn

    # 证书路径（替换为实际证书文件）
    ssl_certificate     /usr/local/nginx/ssl/your-domain.com.pem;  # 例如：/usr/local/nginx/ssl/nacos-switch.cn.pem
    ssl_certificate_key /usr/local/nginx/ssl/your-domain.com.key;  # 例如：/usr/local/nginx/ssl/nacos-switch.cn.key

    # SSL安全优化
    ssl_protocols              TLSv1.2 TLSv1.3;
    ssl_prefer_server_ciphers  on;
    ssl_ciphers                ECDHE-RSA-AES256-GCM-SHA512:DHE-RSA-AES256-GCM-SHA512:ECDHE-RSA-AES256-GCM-SHA384:DHE-RSA-AES256-GCM-SHA384;
    ssl_session_timeout        10m;
    ssl_session_cache          shared:SSL:10m;

    # 限制上传文件大小（可选）
    client_max_body_size 500m;

    # 日志配置
    access_log /usr/local/nginx/logs/nacos-switch-access.log;
    error_log /usr/local/nginx/logs/nacos-switch-error.log warn;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # 超时配置
        proxy_connect_timeout 60s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
    }
}
```

# 四、生产环境部署

## 4.1 克隆项目

```bash
git clone https://github.com/zyx3721/nacos-switch.git /data/nacos-switch
cd /data/nacos-switch
```

## 4.2 后端构建与配置

1. 进入后端目录下载相关依赖：

```bash
cd backend
go mod download
```

2. 配置环境变量：

```bash
# 步骤1：复制模板文件
cp .env.example .env

# 步骤2：编辑 .env，按实际环境修改监听地址、密钥等信息
vim .env
# 后端监听地址
ADDR=127.0.0.1:8080

# SQLite 数据库文件路径
DB_PATH=./data/nacos_switch.db

# Agent 注册令牌初始值；留空时自动生成并保存到 SQLite
AGENT_TOKEN=

# Agent 任务超时（秒），范围 5-600
TASK_TIMEOUT_SEC=60

# 失败或回滚时保留的 nginx 备份上限，范围 1-200；成功 reload 的备份会立即清理
NGINX_BACKUP_KEEP=20

# 上下线日志检查参数在控制台「环境配置」中按环境设置：
# 下线缓冲秒数、每轮等待秒数、最大检查轮数与总轮数倍数

# 审计日志保留天数，范围 1-3650；同时清理过期操作记录与 Agent 任务
AUDIT_LOG_DAYS=180

# 访问白名单；逗号分隔的 CIDR 或 IP，留空表示不限制
# 示例：10.0.0.0/8,192.168.1.0/24,192.168.1.10
# 格式不合法时服务端启动失败
ACCESS_ALLOWLIST=

# 是否在心跳发现新版本时自动更新 Agent；true / false
AUTO_UPDATE=false
```

**配置参数说明详情见 [2.3](#23-后端配置与启动)。**

3. 构建后端可执行文件：

```bash
go build -o nacos-switch cmd/server/main.go
```

4. 运行后端服务： 

```bash
# 方式1：前台运行（终端关闭则服务停止）
./nacos-switch

# 方式2：后台运行（日志输出到 app.log）
nohup ./nacos-switch > app.log 2>&1 &
```

`./nacos-switch -v` 可查看版本信息（版本、commit、构建时间），`-h` 查看全部命令行参数，各参数优先级高于同名环境变量，详见 [2.3](#23-后端配置与启动) 的命令行参数表。

```bash
# 方法3：加入 systemd 管理启动运行
# 服务配置参考如下，请自行修改相应目录路径
cat > /etc/systemd/system/nacos-switch.service <<EOF
[Unit]
Description=Nacos Switch Golang Service
After=network.target network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=/data/nacos-switch/backend
ExecStart=/data/nacos-switch/backend/nacos-switch
Restart=on-failure
RestartSec=5
LimitNOFILE=65535
StandardOutput=journal
StandardError=journal
SyslogIdentifier=nacos-switch

[Install]
WantedBy=multi-user.target
EOF

# 重载服务配置并启动
systemctl daemon-reload
systemctl start nacos-switch

# 设置开机自启
systemctl enable --now nacos-switch
```

## 4.3 Agent 构建与配置

**注：这一步只在 Nginx 服务器上，并只需配置启动 Agent。**

1. 在 Nginx 服务器上进入 Agent 目录，下载相关依赖：

```bash
cd agent
go mod download
```

2. 创建 `config.json` 文件配置信息：

```bash
vim config.json
# Agent 配置
{
  "serverUrl": "",
  "token": "",
  "hostname": "",
  "role": "nginx",
  "serviceLogs": {},
  "heartbeatSec": 30,
  "logFile": "",
  "logMaxMb": 10,
  "logBackups": 2
}
```

**配置参数说明详情见 [2.4](#24-Agent 配置与启动)。**

3. 构建 Agent 可执行文件：

```bash
# Linux amd64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/nacos-agent ./cmd/nacos-agent

# Linux arm64
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/nacos-agent-arm64 ./cmd/nacos-agent
```

> **参数解释**：
>
> - `CGO_ENABLED`：是否启用 CGO，`0` 表示关闭。关掉后不链接系统 libc，产物是纯静态二进制，放到任何发行版（含 Alpine、精简镜像）都能直接跑，不依赖目标机的 glibc 版本
> - `GOOS`：目标操作系统，`linux` 或 `windows`。交叉编译时在这里指定，与当前构建机无关
> - `GOARCH`：目标 CPU 架构，`amd64` 对应 x86_64，`arm64` 对应 ARM 64 位（鲲鹏、飞腾、Apple 芯片等）
> - `-trimpath`：编译时抹掉源码绝对路径，产物里只留模块相对路径。既避免泄露构建机目录，也让同样源码多次构建的结果可复现
> - `-ldflags`：传给链接器的参数，这里用于裁剪体积
>   - `-s`：去掉符号表与调试符号表
>   - `-w`：去掉 DWARF 调试信息
>   - 两项合用通常能再缩小 20%~30% 体积，代价是产物无法用 dlv、gdb 直接调试；需要线上排查时请另编一份不带裁剪的版本
>
> **说明**：**必须使用包目录 `./cmd/nacos-agent`**：该目录下的 `version_marker.go` 会写入 `nacos-agent-version:X.Y.Z` 标记，管理端上传二进制时据此自动识别版本。若只编译 `cmd/nacos-agent/main.go`，程序仍能运行，但产物不含该标记，上传时只能手工填写版本号。
>
> 发布新版本时同步修改两处版本号：`internal/config/config.go` 的 `Version`（运行期上报）与 `cmd/nacos-agent/version_marker.go` 的 `embeddedVersion`（服务端识别）。

4. 运行 Agent 服务：

```bash
# nginx 主机（默认角色）
./nacos-agent -install
systemctl status nacos-agent

# 实例服务主机：先在第 2 步的配置文件中写入 role 与 serviceLogs，再执行安装
./nacos-agent -install
```

- 单元路径：自动写入 `/etc/systemd/system/nacos-agent.service`
- 单元字段：`ExecStart` 为安装时二进制的绝对路径并带 `-config`，`StandardOutput` 与 `StandardError` 为 `null`，`SyslogIdentifier=nacos-agent`
- 日志：由 Agent 自己写入二进制同目录的 `agent.log`
- 旧服务：安装时若检测到旧 `nacos-nginx-agent` 服务，会停止并移除旧单元后安装新服务

- 安装参数：`-install` 不会把命令行中的 `-role` / `-service-logs` 写入配置文件或 systemd 单元，请在安装前编辑配置文件
- 角色：`role` 支持单个字符串或字符串数组，例如 `"nginx"`、`"service"`、`["nginx","service"]`；角色包含 `service` 时必须配置至少一个 `serviceLogs`，仅配置 `nginx` 时该参数会被忽略
- 日志映射：`serviceLogs` 是服务名到单一日志路径的对象，服务名必须与 Nacos 实例服务名完全一致；路径支持 `*` 跨级与 `**` 多级，命中多个文件时取最新修改时间
- 旧配置：旧 `logPath` 配置已由 `serviceLogs` 取代
- 双角色：同一台主机同时需要 nginx 与日志检查时，使用一个 Agent 配置 `role: ["nginx","service"]`，不要部署两个实例

二进制放在哪个目录都可以（当前目录、`/opt/nacos-agent/`、`/usr/local/bin/` 均可），只要满足：

- **路径稳定**：不要放在 `/tmp`、解压即弃的目录或会被清理的位置
- **就位后再安装**：安装后再移动或改名二进制，需 `-uninstall` 重新安装

若希望手工接管单元文件，等价写法如下：

```bash
# 配置 systemd
cat > /etc/systemd/system/nacos-agent.service <<EOF
[Unit]
Description=Nacos Switch Agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
# 改成二进制的实际绝对路径
ExecStart=/data/nacos-switch/agent/nacos-agent -config /data/nacos-switch/agent/config.json
StandardOutput=null
StandardError=null
SyslogIdentifier=nacos-agent
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
EOF
# 重载服务配置并启动
systemctl daemon-reload
systemctl start nacos-agent
# 设置开机自启
systemctl enable --now nacos-agent
```

5. 升级与回滚：

升级通过管理端「Agent 管理 → Agent 更新」完成（Agent 仅以 Linux 服务方式部署）：

- 上传归档：先上传新版本二进制，服务端按文件架构自动归档到 `linux/amd64` 或 `linux/arm64` 槽位
- 手动推送：在 Agent 列表点击「更新」推送单机，或在「Agent 更新」中按全部主机 / 指定 IP / CIDR / IP 范围批量推送
- 自动更新：开启全局 `AUTO_UPDATE` 或单台 Agent 的自动更新后，Agent 心跳发现服务端存在更高版本时会自动下发更新
- 版本选择：服务端按 Agent 上报的架构选择对应最新二进制，版本不高于当前版本时跳过，未上传对应架构二进制的主机也会跳过并给出提示

- 下载校验：Agent 收到 `update` 任务后下载到 `<二进制>.new`，校验 SHA-256
- 替换：把当前二进制备份为 `<二进制>.bak` 并替换，随后启动新进程并退出旧进程
- 上报：新版本启动后会重新心跳并上报版本
- 回滚：升级失败或新版本无法启动时，把 `<二进制>.bak` 改回原文件名并执行 `systemctl restart nacos-agent`（安装时自定义的服务名以其为准）；回滚后服务端会在下一次心跳中恢复为旧版本号

## 4.4 前端构建与配置

1. 进入前端目录下载相关依赖：

```bash
cd frontend
npm install
```

2. 构建前端项目：

```bash
npm run build
```

构建产物在 `.output` 目录。当前前端使用 TanStack React Start + Nitro，构建后会生成可直接运行的 Node 服务端入口和静态资源目录：

- `.output/server/index.mjs`：生产环境 Node SSR 入口；
- `.output/public/`：浏览器静态资源，包含 JS、CSS、favicon 等文件；
- 生产环境浏览器侧的 `/api/` 请求统一通过 Nginx 将 `/api/` 反向代理到后端，前端无需单独配置 API 地址；但 SSR 进程启动时会主动访问后端拉取品牌配置，把站点名与图标直出进首帧 HTML。

因此生产部署时需要先启动 `.output/server/index.mjs`，再由 Nginx 将页面请求反向代理到该前端服务；不要只把 `.output/public` 配置为 Nginx 静态根目录，否则服务端渲染页面无法正常返回。

3. 启动前端 SSR 服务：

```bash
# 方式1：前台运行（终端关闭则服务停止）
HOST=127.0.0.1 PORT=5173 npm run start

# 方式2：后台运行（日志输出到 ns-frontend.log）
nohup env HOST=127.0.0.1 PORT=5173 npm run start > ns-frontend.log 2>&1 &
```

## 4.5 配置 Nginx 反向代理

在服务器上准备前端目录（例如 `/data/nacos-switch/frontend/.output`），**将本地 `.output` 目录中的所有文件和子目录整体上传到该目录**，保持 `public/` 与 `server/` 结构不变，例如：

```bash
/data/nacos-switch/frontend/.output/
├── public/
│   ├── assets/             # 前端浏览器端 JS/CSS 静态资源
│   └── favicon.svg         # 站点图标
└── server/
    └── index.mjs           # Nitro 生产 SSR 入口
```

上传完成后，在 `.output` 所属的前端项目目录执行 `HOST=127.0.0.1 PORT=5173 npm run start` 启动前端服务。

- `/`：反向代理到该服务，例如下方示例中的 `127.0.0.1:5173`
- `/api/` 与 `/swagger/`：仍反向代理到 Go 后端 `127.0.0.1:8080`

### 4.5.1 HTTP 示例

> 配置 Nginx （按需替换域名/路径/证书），`HTTP 示例` ：

```bash
server {
    listen 80;
    server_name your-domain.com;   # 修改为你的域名/主机名，例如：nacos-switch.cn
    
    # 限制上传文件大小（可选）
    client_max_body_size 500m;
    
    # 日志配置
    access_log /usr/local/nginx/logs/nacos-switch-access.log;
    error_log /usr/local/nginx/logs/nacos-switch-error.log warn;

    # 前端静态资源：直接读取 .output/public，避免 JS/CSS 经过 SSR 服务
    location ^~ /assets/ {
        root /data/nacos-switch/frontend/.output/public;
        try_files $uri =404;
        access_log off;
        expires 1y;
        add_header Cache-Control "public, immutable";
    }
    
    # 站点图标
    location = /favicon.svg {
        root /data/nacos-switch/frontend/.output/public;
        try_files $uri =404;
        access_log off;
        expires 7d;
        add_header Cache-Control "public";
    }

    # 后端 API 反向代理
    location /api/ {
        proxy_pass http://127.0.0.1:8080;  # 与后端 API 相同地址
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_connect_timeout 60s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
        proxy_buffering off;
    }
    
    # 后端 downlaod 反向代理
    location /download/ {
        proxy_pass http://127.0.0.1:8080;  # 与后端 API 相同地址
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_connect_timeout 60s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
    }

    # 后端 API 文档
    location /swagger/ {
        proxy_pass http://127.0.0.1:8080;  # 与后端 API 相同地址
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
    
    location = /swagger {
        return 302 /swagger/index.html;
    }

    # 前端 Nitro SSR 服务
    location / {
        proxy_pass http://127.0.0.1:5173;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # 健康检查
    location = /health {
        proxy_pass http://127.0.0.1:8080/api/health;
    }
}
```

### 4.5.2 HTTPS 示例

> HTTPS 示例（含 80→443 跳转，请替换证书路径）：

```bash
# HTTP 80端口配置，自动重定向到HTTPS
server {
    listen 80;
    server_name your-domain.com;   # 修改为你的域名/主机名，例如：nacos-switch.cn
    return 301 https://$host$request_uri;
}

# nacos-switch 站点 HTTPS 配置
server {
    # listen 443 ssl http2;  # Nginx 1.25 以下版本写法
    listen 443 ssl;
    http2 on;
    server_name your-domain.com;   # 修改为你的域名/主机名，例如：nacos-switch.cn
    
    # 证书路径（替换为实际证书文件）
    ssl_certificate     /usr/local/nginx/ssl/your-domain.com.pem;  # 例如：/usr/local/nginx/ssl/nacos-switch.cn.pem
    ssl_certificate_key /usr/local/nginx/ssl/your-domain.com.key;  # 例如：/usr/local/nginx/ssl/nacos-switch.cn.key
    
    # SSL安全优化
    ssl_protocols              TLSv1.2 TLSv1.3;
    ssl_prefer_server_ciphers  on;
    ssl_ciphers                ECDHE-RSA-AES256-GCM-SHA512:DHE-RSA-AES256-GCM-SHA512:ECDHE-RSA-AES256-GCM-SHA384:DHE-RSA-AES256-GCM-SHA384;
    ssl_session_timeout        10m;
    ssl_session_cache          shared:SSL:10m;
    
    # 限制上传文件大小（可选）
    client_max_body_size 500m;
    
    # 日志配置
    access_log /usr/local/nginx/logs/nacos-switch-access.log;
    error_log /usr/local/nginx/logs/nacos-switch-error.log warn;

    # 前端静态资源：直接读取 .output/public，避免 JS/CSS 经过 SSR 服务
    location ^~ /assets/ {
        root /data/nacos-switch/frontend/.output/public;
        try_files $uri =404;
        access_log off;
        expires 1y;
        add_header Cache-Control "public, immutable";
    }
    
    # 站点图标
    location = /favicon.svg {
        root /data/nacos-switch/frontend/.output/public;
        try_files $uri =404;
        access_log off;
        expires 7d;
        add_header Cache-Control "public";
    }

    # 后端 API 反向代理
    location /api/ {
        proxy_pass http://127.0.0.1:8080;  # 与后端 API 相同地址
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_connect_timeout 60s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
        proxy_buffering off;
    }
    
    # 后端 downlaod 反向代理
    location /download/ {
        proxy_pass http://127.0.0.1:8080;  # 与后端 API 相同地址
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_connect_timeout 60s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
    }

    # 后端 API 文档
    location /swagger/ {
        proxy_pass http://127.0.0.1:8080;  # 与后端 API 相同地址
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
    
    location = /swagger {
        return 302 /swagger/index.html;
    }

    # 前端 Nitro SSR 服务
    location / {
        proxy_pass http://127.0.0.1:5173;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # 健康检查
    location = /health {
        proxy_pass http://127.0.0.1:8080/api/health;
    }
}
```

## 4.6 访问系统

服务启动后，访问以下地址：

- **首页**：`http://your-domain.com`
- **API 文档**：`http://your-domain.com/swagger/index.html`
- **健康检查**：`http://your-domain.com/api/health`



# 五、使用说明

## 5.1 环境配置

字段：

| 字段 | 说明 |
| --- | --- |
| 名称 | 唯一，如 `UAT-ERP` |
| 版本 | 1.x / 2.x / 3.x |
| 地址 | Nacos 地址，不带尾部斜杠 |
| 命名空间 / 分组 / 集群 | 默认 `public` / `DEFAULT_GROUP` / `DEFAULT` |
| 用户名 / 密码 | 开启鉴权时填写；密码加密存储 |
| AccessToken | 可手工指定；为空自动登录获取 |
| 并发数 | 1-64 |
| 下线缓冲秒数 | 0-600，默认 10；下线动作完成后等待该时长再开始日志检查 |
| 下线每轮等待秒数 | 1-60，默认 5；下线每轮日志检查前的等待窗口 |
| 下线最大检查轮数 | 1-20，默认 4；下线要求连续静默的轮数 |
| 下线总轮数倍数 | 至少 2，默认 3；总检查轮数 = 最大检查轮数 × 该倍数，不设上限 |
| 上线每轮等待秒数 | 1-60，默认 5；上线每轮日志检查前的等待窗口 |
| 上线最大检查轮数 | 1-20，默认 4；上线最多轮询次数 |
| 默认 nginx 目标 | 可多选，执行时可覆盖；一个环境可绑定多台 nginx |
| 实例分批计划 | 服务地址非空时可配置（新增环境默认预填 `http://127.0.0.1:8848`）；点击「配置分批」时使用当前表单静默测试连接；支持拖动分组调整批次顺序、按住地址卡片拖到其他批次（右侧下拉框除外），未配置时保持原手动选择 |
| 分批联动组 | 仅配置了实例分批计划后显示；配置弹窗为左右分栏拖拽布局：左侧未分组服务、右侧联动组卡片，支持拖动服务加入组或新建组、组间拖动、拖回左侧移出、拖动组标题调整顺序（拖动时目标联动组高亮、靠近列表边缘自动滚动且可用鼠标滚轮滚动列表）；组名支持点击编辑自定义（最多 64 个字符，非空名称不能重复，留空按「联动组 N」展示）；每组至少 2 个服务且同一服务只能属于一个联动组，存在不足 2 个服务的组时禁用保存并提示；实例页「调整批次」右侧提供联动组开关，配置分批计划与联动组后默认启用并可立即切换回原选择方式；启用时勾选某服务实例会联动选中同组服务当前批次，批次或状态不一致的服务自动跳过并给出黄色警告提示 |
| 启用 | 停用后不出现在执行页 |

操作：添加、编辑、复制、启用/停用、删除、测试连通性。复制会打开表单预填副本；源环境配置了分批计划时会弹窗询问是否复制。删除前会检查是否有运行中的批次。

- 按钮可用条件：环境弹窗中服务地址非空时，「配置分批」按钮才可点击（新增环境默认预填 `http://127.0.0.1:8848`，清空地址后禁用）
- 点击行为：使用当前表单静默测试连接，成功直接进入分批配置窗口，失败仅弹出提示，不写入审计日志
- 参数修改：修改任意连接参数后仍可直接点击，不再单独提示重新测试
- 清除分批：已配置分批时，环境弹窗提供「清除分批」，分批窗口内也可按服务「移除分批」；清除后保存环境生效
- 直接保存：不需要分批计划的环境可以直接保存

分批窗口内可拖动分组左侧手柄调整批次顺序，也可按住地址卡片除右侧下拉框以外的区域拖到其他批次；拖动只修改草稿，点击「应用分组」并保存环境后生效。按服务「移除分批」直接从草稿移除，不单独弹出提示，同样在应用分组并保存环境后生效。

## 5.2 实例管理

1. 选择环境，页面自动加载服务与实例；环境下拉支持拖动排序，已停用环境固定在列表最下方。
2. 使用搜索与状态筛选；多选或「全选本页」。
3. 点击「上线」或「下线」，确认弹窗展示数量与本次联动的 nginx 目标（可多选）。
4. 执行中通过 SSE 查看进度；结束后可「重试失败项」，重试会强制同步 nginx，避免 Nacos 已达标时跳过未恢复的目标。
5. 下线批次执行完成后进入下线缓冲，默认 10 秒；进度弹窗显示倒计时，随后按环境配置的每轮间隔与最大轮数检查实例服务器日志：
   - 静默确认：必须连续最大轮数每轮都无新写入才确认静默
   - 计数归零：中途任一轮有写入则连续计数归零并继续轮询
   - 轮数上限：直到出现连续 N 轮静默或总检查轮数（最大轮数 × 总轮数倍数，默认 3）用尽，仍未达到时标记「静默不足」
   - 提前结束：未找到日志文件或 service Agent 的实例在当轮结束后即停止后续轮次，结果分别记为 `missing` 与 `no_agent`
6. 上线批次在 Nacos 上线后立即恢复 nginx；恢复成功的实例直接完成并跳过日志检查，只有未识别到 nginx 配置的实例进入日志轮询，本轮有新写入即确认恢复。
7. 执行窗口可随时关闭，批次继续在后台运行；顶栏「后台任务」每秒刷新运行中批次，以卡片展示环境、动作、发起 IP、进度与日志检查阶段，点击卡片重新打开执行窗口，批次完成后自动提示：
   - 页签：面板分为「执行批次」与「发布联动」，角标统计两类运行中任务
   - 发布联动列表：最多展示最近 30 条自动执行发布，活动任务在前，已结束任务按最新优先排列
   - 卡片操作：点击卡片可继续查看发布日志与 nginx 恢复状态
   - 清空：该页签最右侧可清空全部已结束记录，监控中的任务不受影响
8. 执行进度弹窗的实例总数、成功、跳过、失败四个摘要卡片可点击筛选下方结果表：点击成功/跳过/失败只显示对应实例，再次点击同一卡片取消筛选并恢复全部；点击实例总数始终显示全部。卡片悬浮显示手势、边框高亮并缓慢上移。
9. 环境配置了实例分批计划后，点击计划实例会自动选中同组全部地址；再次点击取消该组，点击同服务另一个可用分组会切换分组。全选本页对计划服务自动选择当前批次。批次徽标悬浮显示当前状态：可操作、待上线、已完成、已锁定。
   - 启用实例联动组后，勾选实例或取消勾选会同步选中/取消同组其他服务的当前批次；若同组服务当前批次序号或阶段不一致则跳过不选，并弹出黄色 `toast.warning` 提示具体服务与当前批次；同组服务地址缺失或未匹配到实例同样跳过并提示。
   - 已选保留：搜索或切换健康状态、上线状态、实例类型条件时不会裁剪已选实例；被条件隐藏的已选实例仍计入「共 X 个 · 已选 Y 个」的已选数量，并正常带入上线、下线与发布联动操作。
   - 仅显示已选：同时配置分批计划与分批联动组时，勾选后主列表会自动隐藏未勾选行，仅显示已选实例；修改搜索或筛选条件后临时显示匹配项以便继续勾选，勾选后再次只显示已选实例；操作成功提交后清空选择并恢复显示当前筛选结果。
10. 同一服务一次只能操作一个完整分组，下线与上线都必须在同一分组内执行；第 1 批未全部上线前不能选择第 2 批，最后一批上线后批次进度回到第 1 批。确认弹窗会显示本次批次与保留在线实例数。
11. 实例页在环境选择器与自动刷新控件之间提供「调整批次」按钮，环境配置分批计划后才可点击：
    - 服务列表：展示当前环境全部计划内服务，支持单选、多选与全选；未选择环境或未配置分批计划时按钮禁用
    - 恢复第 1 批：可单服务恢复、勾选服务恢复或全选恢复为第 1 批可操作，成功写入「重置分批进度」审计
    - 手动调整：勾选一个或多个服务后选择目标批次并设为可操作，成功写入「手动调整分批进度」审计
    - 调整范围：目标批次可选 1 至所选服务分组总数的最小值，已是目标批次可操作的服务不会提交
    - 作用边界：仅修改平台保存的批次进度，不改变 Nacos 实例状态、nginx 注释、Spug 发布监控或运行中的任务
    - 冲突保护：环境存在运行中批次或活跃 Spug 发布监控时后端返回 409 拒绝调整
12. 实例页在「调整批次」右侧提供实例联动组开关，用于在启用联动组与原有选择方式之间切换：
    - 可用条件：已选择环境且同时配置分批计划与分批联动组；否则按钮禁用
    - 禁用提示：未选择环境显示「请先选择环境」，未配置分批计划显示「当前环境未配置实例分批计划」，已配置分批计划但未配置联动组显示「当前环境未配置分批联动组」
    - 切换行为：配置完整时默认启用联动组，按钮显示「禁用联动组」；点击后立即切换为「启用联动组」并恢复原实例选择方式，无需弹窗，再次点击恢复联动
    - 生效范围：仅影响实例页后续点击或取消选择实例的联动行为，不自动清空已选实例；切换环境或刷新页面后恢复默认启用
13. 实例页支持自动刷新：默认开启，间隔 30 秒，可在环境选择器旁关闭并持久化；操作弹窗、导出弹窗与后台页签期间暂停，保留筛选、排序、分页与仍存在的已选实例。
14. 环境配置了 Spug 发布联动后，选中实例时会出现「发布联动」按钮，点击后按以下流程处理：
    - 匹配展示：按实例 IP 匹配 Spug 主机，展示每个服务的发布配置、主机匹配状态与版本选择，确认后创建只包含本批主机的 Spug 发布申请
    - 下线检查：点击「发布联动」前会检查所选实例或实例批次中是否存在仍在处理的下线操作，存在时不允许打开窗口并提示按顺序命中的第一个实例
    - 自动执行：创建后默认自动执行发布（首次全量），可在弹窗关闭自动执行
    - 恢复顺序：发布成功后先等待本批实例在 Nacos 上线，再恢复本批实例对应的 nginx 注释并重载，不自动上线 Nacos
    - 分批推进：配置了分批计划且发布覆盖当前批次时，恢复成功后自动推进到下一批
    - 创建限制：存在冲突、未匹配或不在发布配置主机池中的实例时，创建按钮不可用

同一环境允许不同实例的批次并行执行。服务端在批次开始时按环境与实例登记占用，同一实例已被其他批次处理时，本次直接跳过该实例：结果列显示「跳过」，nginx 列显示「未启用」，日志检查列显示「-」，说明列给出占用批次、来源 IP 与动作。占用持续到该批次日志检查结束或批次退出。

执行语义：

| 动作 | 顺序 | 失败处理 |
| --- | --- | --- |
| 下线 | 注释全部 nginx 目标 → 各目标 `nginx -t` → reload → Nacos 下线 → 下线缓冲 → 连续 N 轮日志静默 | 任一 nginx 目标失败：回滚已注释目标，不下线 Nacos；Nacos 失败：尝试恢复本次已注释目标，成功提示已恢复，失败提示立即人工检查；日志检查未通过：批次状态不变，单独标记日志检查结果 |
| 上线 | Nacos 上线 → 立即恢复全部 nginx 目标 → test → reload → 仅无 nginx 配置的实例轮询日志写入 | Nacos 失败：不处理 nginx；nginx 恢复失败：实例失败；日志检查未通过：实例失败 |

下线配置与上线配置在控制台「环境配置」中添加或编辑环境时分别设置：

- 下线字段：缓冲秒数、每轮等待、最大轮数与总轮数倍数，默认 10 / 5 / 4 / 3
- 上线字段：每轮等待与最大轮数，默认 5 / 4
- 连续静默：下线最大轮数同时是要求连续静默的轮数，必须连续 N 轮每轮窗口内都无新写入才算通过；中途任一轮有写入则连续计数归零并继续轮询
- 轮数上限：下线总检查轮数 = 最大轮数 × 总轮数倍数，倍数至少 2、不设上限；用尽仍未达到连续 N 轮时标记「静默不足」
- 上线确认：任一轮窗口内有新写入即确认恢复，最多轮询上线最大检查轮数次
- 提前结束：日志文件不存在或未找到对应 service Agent 的实例在当轮结束后立即停止轮询，分别记为 `missing`、`no_agent`，不再参与后续轮次；其余可恢复结果（`still_writing`、`silent_pending`、`no_write`、`error`）继续轮询
- 统计口径：日志检查只覆盖本次成功操作的实例；下线检查未通过不改变批次成功/失败统计，上线检查未通过会将实例标记失败
- 批次自动恢复：当前批次处于待上线时，如果实例已在外部（如 Spug 平台）恢复在线，加载实例（含 30 秒自动刷新）或创建新批次会自动把该服务当前批次恢复为可操作，并写审计与页面提示
- 校准范围：仅配置了分批计划的服务参与校准；未配置分批计划的环境不写状态、不写审计，行为完全不变
- 平台内不触发校准：环境存在运行中批次或运行中/等待上线的 Spug 发布监控时跳过自动校准，正常执行下线与上线不会弹出校准提示或写入「分批进度自动校准」审计
- 状态等待：批次完成后 10 秒内每 1 秒等待 Nacos 反映当前分组的目标上下线状态，再写回或推进批次进度，避免持久化实例状态延迟导致进度未推进

## 5.3 Nginx 配置

一个环境可以绑定多个 nginx 目标；批量上下线会对本次批次快照中的所有目标执行相同的 nginx 变更，并按目标分别记录结果。批次创建后修改环境绑定，不影响运行中的批次。

目标字段：Agent、配置文件（多行文本，一行一个绝对路径，支持 `*` 等通配符）、启用状态、备注。nginx 可执行文件由 Agent 自动探测，备份默认写在配置文件同目录；`nginx -t` 与 reload 成功后立即删除本次备份，失败或回滚时保留备份以便排查。

- **探测**：检查文件可读写、nginx 版本与 `nginx -t`。
- **解析**：列出 location 块、upstream server 行与当前标记。
- **变更**：查看注释/恢复记录；打开窗口或点击刷新时会扫描当前配置，人工恢复后遗留的 `disabled` 记录会自动校准为已恢复。
- **恢复**：按地址恢复或从备份文件整体恢复。
- **test / reload**：单独执行 `nginx -t` 或 reload。

## 5.4 Agent 管理

页面分为三个页签：

- **Agent 列表**：展示主机、平台/架构、版本、在线状态、最近心跳；可单独启用自动更新、推送单机更新与查看最近任务。
- **Agent 令牌**：维护多个注册令牌，支持名称、绑定主机、启用/停用、删除与复制；令牌表记录最后使用时间。Agent 全程使用该令牌直连，停用或删除后下一次心跳即失效。
- **Agent 更新**：仅托管 Linux amd64/arm64 二进制，记录 SHA-256；上传后按文件架构自动归档槽位，同一架构重复上传会直接覆盖旧包。推送按平台一次覆盖全部已登记主机，服务端逐台按主机架构选择对应包，无匹配包的主机会跳过并给出原因；也支持指定 IP/CIDR/IP 范围筛选。

## 5.5 审计日志

- 记录范围：实例管理、环境配置、Nginx 配置、Agent 管理与审计日志管理操作，包含时间、模块、操作、目标、来源 IP、结果与详情
- 留痕范围：各模块的导出操作与审计日志清空操作同样留痕
- 筛选与操作：支持关键字、时间范围、模块和结果筛选，可查看详情、导出或清空当前筛选结果
- 时间显示：时间列按浏览器本地时区显示，格式为 `YYYY/MM/DD HH:mm`，详情时间显示到秒
- 批次记录：批量上下线以批次汇总记录，执行过程可通过实例管理页或顶栏「后台任务」重新打开实时进度弹窗；批次详情中可继续展开每个实例的服务、地址与成功/跳过/失败结果

## 5.6 运行配置

以下配置通过后端环境变量或 `.env` 设置，修改后需重启服务端：

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `TASK_TIMEOUT_SEC` | 60 | Agent 任务超时秒数，范围 5-600 |
| `NGINX_BACKUP_KEEP` | 20 | 失败或回滚时保留的 nginx 备份上限，范围 1-200；成功 reload 的备份会被立即清理 |
| `AUDIT_LOG_DAYS` | 180 | 审计日志保留天数，范围 1-3650；同时清理过期批次记录与 Agent 任务 |
| `ACCESS_ALLOWLIST` | 空 | 逗号分隔的 CIDR 或 IP；留空不限制 |
| `AUTO_UPDATE` | false | 全局 Agent 自动更新开关 |

`ACCESS_ALLOWLIST` 示例：`10.0.0.0/8,192.168.1.0/24,192.168.1.10`。格式不合法、包含空项或数值超出范围时，后端启动会直接报错并退出。

## 5.7 Spug 发布联动

「环境配置」页右上角「Spug 设置」用于保存全局连接：

- Spug 地址、版本策略（自动 / 3.x / 4.x）、用户名与密码
- 请求超时为单次 Spug HTTP 请求的超时秒数，范围 5-300，默认 60，版本接口较慢时可适当调大
- Spug 地址、用户名、密码为必填项；已有密码时可留空沿用
- 密码使用 AES-256-GCM 加密存储，接口只返回是否已设置
- 使用用户名密码登录换取访问令牌，不接受 Spug 系统设置中的开放服务访问凭据
- 「测试连接」会登录并探测发布申请端点，返回实际识别的版本与能力
- 自动探测在登录后请求 `/api/deploy/request/`，返回 404 时回退 `/api/app/release/`；申请列表含 `deploy_status` 时按 4.x 处理，否则按 3.x 处理
- 手动指定 3.x 或 4.x 时会比对实际探测结果，版本不一致直接报错，需改为自动探测或正确版本
- 保存连接配置时按 Spug 地址、版本策略、用户名、密码、缓存时长、请求超时、启用的顺序记录变更；无任何变更不写审计

环境弹窗中的「Spug 发布联动」按 Spug 应用分组展示全部应用卡片，在卡片内按 Nacos 服务名绑定 Spug 发布配置：

- 服务名必须与 Nacos 服务名完全一致
- Spug 发布配置位于「应用发布 → 发布配置」中应用下的环境行，例如 erp-ad 下的 ERP-PRO、ERP-UAT
- 一个服务只能绑定一个发布配置，一个发布配置可被多个服务复用
- 拖动应用卡片左侧手柄可调整卡片顺序，常用应用可放在最前
- Spug 没有应用时显示空态提示，不展示绑定表单
- 实例页的发布联动只对配置了绑定的环境显示
- 发布联动默认要求所选实例全部处于离线状态；任一实例仍在线时点击「发布联动」会直接提示先下线
- 所选实例或实例批次中仍有正在处理的下线操作时，不允许进入发布联动窗口并提示等待下线完成；多个实例同时满足时只提示按顺序命中的第一个
- 可在环境配置的「发布联动校验」关闭该要求，关闭后允许在线实例创建发布申请；仍在处理下线操作的实例始终会被拦截
- 「发布监控」可配置轮询间隔（默认 3 秒，范围 1-60）与最长等待时间（默认 30 分钟，范围 1-1440）
- 清除绑定后保存环境生效，不会删除 Spug 侧数据

实例页创建发布申请时：

1. 服务端读取环境绑定与 Spug 配置，查询应用下的发布配置、主机与版本
2. 实例 IP 依次匹配 `Host.hostname`、`Host.name`、内网/公网 IP；可通过环境级 `spugHostAliases` 别名映射兜底，该字段当前仅支持 API 维护，控制台未提供编辑入口
3. 同一地址匹配多台主机时标记冲突，不自动选择
4. 匹配到的主机必须属于发布配置的 `host_ids` 主机池
5. 常规发布需要选择分支与提交或标签；涉及多个常规发布配置时每个配置分别选择版本；自定义发布不需要版本
6. 创建申请时只传本批匹配到的 `host_ids`，3.x 与 4.x 均支持
7. 创建结果记录到 `spug_release_link`，并写入「Spug 发布」审计
8. 自动执行开关默认开启；首次执行固定使用全量（`mode=all`），不提供灰度
9. 任一发布配置需审核时禁用自动执行，只创建申请，需在 Spug 审核通过后手动发布
10. 执行成功后写入 `spug_release_monitor`，按环境配置的间隔轮询 Spug 状态与日志
11. Spug 发布成功后继续轮询 Nacos，等待本批实例地址全部上线；等待期间不恢复 nginx，Spug 成功后至少保留 5 分钟上线等待窗口，超时标记「上线超时」并保留注释
12. 本批实例全部在线后，按申请恢复 nginx 注释并 reload，不执行 Nacos 上线；恢复时对本批 nginx 目标逐个调用 Agent 查找注释，实际存在注释的目标才修改并 reload，没有注释的目标返回 `not_found` 且不修改、不 reload；多申请部分成功时成功部分立即恢复，失败部分保留注释
13. 配置了实例分批计划且本次发布完整覆盖当前批次时，nginx 恢复成功（`restored`）、未找到注释（`not_found`）或未配置 nginx 目标（`no_target`）后自动推进到下一批；最后一批完成后回到第 1 批。发布失败、上线超时或 nginx 恢复失败不推进批次
14. 发布失败时保留 nginx 注释并展示失败日志，可在结果区域点击「补偿重试」，以 `mode=fail` 仅重试失败主机

- 默认标题：每个应用配置分别按「`YYYY-MM-DD HH:mm`-该应用配置下服务的实例 IP 第四段」生成，末位去重后按数值升序拼接，例如 `2026-12-17 16:06-1-2`；切换应用配置菜单时标题输入框同步切换并独立保存编辑内容
- 提交时间：提交下拉与选中框右侧显示 Spug 返回的提交时间（取到分钟）
- 版本加载：常规发布的分支与标签按发布配置并发加载，单个 Spug HTTP 请求超时默认 60 秒，可在 Spug 连接设置中调整
- 版本缓存：版本列表使用独立 30 秒短 TTL，其他 Spug 数据继续使用 `cacheMinutes`；创建发布申请成功后清理本次涉及发布配置的版本缓存
- 多应用批量发布：支持同时选中多个 Spug 应用下的服务，弹窗顶部菜单栏切换不同应用配置（菜单项展示 Spug 应用名，未完成版本选择时显示黄色「待选版本」徽章，选完后显示绿色「已选版本」徽章）；中间服务区固定高度并在超出时内部滚动，只展示当前应用配置的服务；下方版本选择与当前应用配置联动，每个发布配置分别选择分支与提交或标签，各自创建一个发布申请；同一发布配置下的多个服务仍合并为一个申请
- 刷新版本：弹窗底部「关闭」与「创建发布」之间提供浅绿色透明背景的「刷新版本」按钮，点击后强制重新拉取本次全部常规发布配置的分支与标签，并逐个发布配置校验已选分支与提交；刷新失败时保留当前列表并提示原因
- 失败提示：任一发布配置加载失败时，预览响应的 `versionErrors` 返回该配置的错误，窗口在当前应用配置下展示具体服务、原因与「重新加载」；Spug 未返回任何分支或标签时同样提示
- 结果展示：默认打开时外层内容区不出现滚动，服务区自适应剩余高度并在超出时内部滚动；创建完成后「发布申请已创建」卡片追加在弹窗内容区最下方（表单卡片之下），外层内容区才可整体滚动到底部查看，上方服务区高度保持不变
- 缓存失败处理：版本请求失败不写入缓存，重新加载或刷新版本会重新请求

Spug 创建申请接口不返回申请单号，服务端创建后按「发布配置 + 申请标题」查询确认；确认不到时不自动执行并返回告警，审计目标显示「待确认」，需要到 Spug 发布申请列表核对。

- 停止轮询：发布监控到达终态后停止轮询
- 上线等待：Spug 发布成功后先等待本批实例在 Nacos 上线，全部在线后才恢复 nginx
- 上线超时：Spug 成功后至少保留 5 分钟上线等待窗口，超时标记「上线超时」，保留 nginx 注释且不推进批次
- 结果未知：超过环境配置的最长等待时间仍无 Spug 终态时标记「结果未知」，保留 nginx 注释并提示到 Spug 查看
- 恢复失败：nginx 恢复失败时发布结果仍记为成功，但单独标记恢复失败并写入审计，需要人工到 nginx 配置页处理
- 恢复结果分类：无可恢复地址或未找到注释记为「未找到注释」（`not_found`）；未绑定 nginx 目标记为「未配置 nginx」（`no_target`）；发布失败、结果未知或监控超时未进入恢复记为「未执行恢复」（`not_run`）

- 布局：发布日志弹窗固定高度，构建日志与每台主机日志高度一致并各自使用独立滚动条
- 多主机日志：超过 2 块时保持半屏高度并由外层滚动，有新日志输出时自动滚动到当前日志底部
- 渲染：日志中的 ANSI 颜色码按主题渲染，下载进度等使用回车覆盖的行折叠为最新一行
- 数据来源：日志只从 Spug 实时读取，不写入 nacos-switch 数据库，依赖 Spug 约 2 周保留
- 截断与完整日志：超过单主机 512 KB 或单次 2 MB 时显示「已截断」，可点击「加载完整日志」一次性获取完整内容
- 完整模式：会暂停自动刷新，点击「返回实时日志」恢复轮询；截断只影响默认展示，不影响 Spug 侧原始日志
- 关闭行为：从创建窗口打开日志时，底部「返回」关闭日志窗口并回到创建窗口；「后台继续监控」或「完成」会同时关闭日志窗口和创建窗口，任务继续在顶栏「后台任务」查看
- 异常：Spug 连接未启用或接口不可用时，日志窗口显示错误信息并提供「重试」；已有上次日志时保留内容并提示刷新失败

- Spug 申请：多服务、多实例、多主机与不同发布配置组合下的申请数量、主机合并和异常处理，见 [Spug 发布申请创建场景说明](spug-release-scenarios.md)
- nginx 恢复：正常上下线与发布联动的注释恢复判断、多目标效果和边界，见 [nginx 注释恢复场景说明](nginx-restore-scenarios.md)

# 六、API 文档

## 6.1 在线文档与响应格式

服务启动后可访问：

- Swagger UI：`http://<服务端>/swagger/index.html`
- OpenAPI JSON：`http://<服务端>/swagger/doc.json`

本地直接运行时为 `http://127.0.0.1:8080/swagger/index.html`。接口变更后在 `backend/` 执行 `swag init -g cmd/server/main.go -o docs --parseInternal` 重新生成。

响应格式：

```json
{"code":0,"message":"ok","data":{}}
```

错误：HTTP 4xx/5xx，`code` 为状态码，`message` 为错误说明。SSE 使用 `event:` + `data:`。

## 6.2 控制台接口

以下分组与 Swagger UI 的分组（`@Tags`）一致。

### 6.2.1 健康检查

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查 |

### 6.2.2 概览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/dashboard` | 获取概览统计 |

### 6.2.3 环境

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/environments` | 获取环境列表 |
| PUT | `/api/environments/reorder` | 调整启用环境的展示顺序 |
| POST | `/api/environments` | 新增环境 |
| GET | `/api/environments/{id}` | 获取环境详情 |
| PUT | `/api/environments/{id}` | 更新环境 |
| DELETE | `/api/environments/{id}` | 删除环境 |
| POST | `/api/environments/test` | 使用当前表单测试连接，不保存环境，不写审计 |
| POST | `/api/environments/preview-instances` | 使用当前表单加载实例，不保存环境 |
| POST | `/api/environments/{id}/copy` | 复制环境；请求体 `{"copyBatchPlan": true}` 时同时复制分批计划与分批联动组 |
| POST | `/api/environments/{id}/test` | 测试已保存环境连通性，不写审计 |
| GET | `/api/environments/{id}/batch-plan` | 获取环境内已配置分批计划服务的进度摘要 |
| POST | `/api/environments/{id}/batch-plan/reset` | 将环境分批进度重置到第 1 批；请求体可选 `{"services":["服务名"]}`，省略时重置全部服务 |
| POST | `/api/environments/{id}/batch-plan/adjust` | 手动将指定服务调整到目标批次可操作；请求体 `{"items":[{"serviceName":"服务名","targetGroup":2}]}` |
| GET | `/api/environments/{id}/instances` | 加载环境实例，同时返回 `batchPlans`、`batchBundles` 与 `batchWarnings` |

环境新增/更新请求支持 `nginxTargetIds` 数组；旧的 `nginxTargetId` 单值继续兼容，列表为空时按单值处理。

- 结构：`batchPlan` 对象，格式为 `{"服务名": [["ip:port", ...], ["ip:port", ...]]}`
- 约束：同一服务至少 2 个分组，每个分组不能为空，同一服务地址不能跨组重复
- 返回：环境列表返回 `hasBatchPlan`，详情返回完整 `batchPlan`；分批进度由服务端单独保存
- 进度摘要：`services` 按服务名升序返回 `serviceName`、`totalGroups`、`currentGroup`、`phase`、`initial`；`currentGroup` 越界校正为 1，`phase` 非法值归一化为 `idle`
- 按服务重置：`services` 必须均属于当前分批计划，空数组、空白服务名或未配置服务返回 400；未列出的服务保留原进度，返回 `resetServices` 并写入「重置分批进度」审计
- 手动调整：`items` 非空且服务不重复，`targetGroup` 必须在 1 到该服务分组总数之间；`phase` 固定写为 `idle`，未列出的服务保留原进度
- 调整校验：未配置分批计划、空项、空白或未知服务、重复服务、目标批次越界与已是目标批次可操作均返回 400；环境存在运行中批次或活跃 Spug 发布监控返回 409
- 调整结果：返回 `updated` 列表，包含服务名、调整前批次与阶段、调整后批次与分组总数，并写入「手动调整分批进度」审计
- 分批联动组：`batchBundles` 为 `[{"name":"广告联动组","services":["服务A","服务B"]}]`，`name` 可省略且最多 64 个字符，非空名称不能重复；服务必须属于当前分批计划，每组至少 2 个服务，同一服务只能属于一个联动组；未配置分批计划时不能配置联动组，清空分批计划会同时清空联动组；修改分批计划删除服务时联动组自动剔除该服务并移除不足 2 个服务的组；显式传入非法联动组返回 400，更新环境时审计记录「分批联动组」变更项；实例加载接口返回归一化后的 `batchBundles`

- 下线字段：`offlineVerifyBufferSec`、`offlineVerifyIntervalSec`、`offlineVerifyMaxAttempts`、`offlineVerifyMultiplier`，默认 10 / 5 / 4 / 3
- 上线字段：`onlineVerifyIntervalSec`、`onlineVerifyMaxAttempts`，默认 5 / 4
- 兼容输入：旧的 `verifyBufferSec`、`verifyIntervalSec`、`verifyMaxAttempts` 继续作为下线配置兼容输入
- 轮数计算：下线最大轮数是连续静默轮数，总检查轮数 = 最大轮数 × `offlineVerifyMultiplier`，倍数至少 2

### 6.2.4 nginx 目标

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/nginx-targets` | 获取 nginx 目标列表 |
| POST | `/api/nginx-targets` | 新增 nginx 目标 |
| GET | `/api/nginx-targets/{id}` | 获取 nginx 目标详情 |
| PUT | `/api/nginx-targets/{id}` | 更新 nginx 目标 |
| DELETE | `/api/nginx-targets/{id}` | 删除 nginx 目标 |
| POST | `/api/nginx-targets/{id}/probe` | 探测 nginx 目标 |
| POST | `/api/nginx-targets/{id}/scan` | 解析 nginx 配置 |
| GET | `/api/nginx-targets/{id}/changes` | 获取 nginx 变更记录（`active=1` 只看未恢复） |
| POST | `/api/nginx-targets/{id}/changes/sync` | 调用 Agent 扫描配置并校准注释记录，清理已人工恢复的残留记录 |
| POST | `/api/nginx-targets/{id}/restore` | 按地址或备份恢复 |
| POST | `/api/nginx-targets/{id}/test` | 校验 nginx 配置 |
| POST | `/api/nginx-targets/{id}/reload` | 重载 nginx |

### 6.2.5 批次

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/operations` | 创建批量上下线批次 |
| GET | `/api/operations/active` | 获取全部运行中的批次（后台任务面板） |
| GET | `/api/operations/{id}` | 获取批次详情与实例执行明细 |
| GET | `/api/operations/{id}/events` | 订阅批次进度（SSE） |

创建批次请求支持 `nginxTargetIds` 数组；批次会快照目标列表，并在实例明细中返回每个目标的 `nginxResults`。

- 并行：同一环境允许并行创建多个批次；服务端按实例粒度登记占用
- 实例占用：若实例已被其他批次处理，本次批次仍会创建，该实例以 `skipped` 结果写入明细，`nginxResult` 为空（界面显示未启用），`verifyResult` 为空（界面显示 `-`），`message` 给出占用批次、动作与来源 IP
- 轮询：后台任务面板按秒轮询 `GET /api/operations/active`，`operation` 表使用 `status + id` 索引降低轮询查询成本

- 分组约束：配置了分批计划的服务，下线与上线都必须精确选择一个完整分组，且只能操作当前批次；前一批次未全部上线时拒绝后一批次
- 错误：多组、部分组、计划外地址都会返回明确错误
- 自动推进：Spug 发布联动成功后，若本次发布完整覆盖当前批次，服务端在实例重新上线且 nginx 恢复成功后自动推进到下一批，不再需要手工执行一次上线操作
- 单实例：单实例服务不进入分批配置，保持普通操作

### 6.2.6 Agent 管理

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/agents` | 获取 Agent 列表（含 `online` 实时连接状态） |
| GET | `/api/agents/binaries` | 获取 Agent 二进制列表 |
| POST | `/api/agents/binaries` | 上传 Agent 二进制（Linux 按文件架构自动归档，同架构覆盖） |
| DELETE | `/api/agents/binaries/{id}` | 删除 Agent 二进制 |
| POST | `/api/agents/push` | 按平台批量推送更新（逐台按主机架构选包，可通过 `arch` 进一步筛选） |
| GET | `/api/agents/{id}` | 获取 Agent 详情与任务 |
| PUT | `/api/agents/{id}` | 修改 Agent 自动更新开关 |
| DELETE | `/api/agents/{id}` | 删除 Agent 主机 |
| POST | `/api/agents/{id}/update` | 推送单个 Agent 更新 |

### 6.2.7 Agent 令牌

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/agent-tokens` | 获取 Agent 令牌列表 |
| POST | `/api/agent-tokens` | 创建 Agent 令牌 |
| PUT | `/api/agent-tokens/{id}` | 更新 Agent 令牌 |
| DELETE | `/api/agent-tokens/{id}` | 删除 Agent 令牌 |

### 6.2.8 审计

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/audit` | 获取审计日志（支持 `q`、`module`、`result`、`start`、`end`、`limit`、`offset`；模块支持 `instances`、`environments`、`nginx`、`agents`、`spug`、`audit`） |
| POST | `/api/audit` | 记录一条审计日志（供前端导出等客户端操作写入，模块限 `instances`、`environments`、`nginx`、`agents`、`spug`、`audit`） |
| POST | `/api/audit/clear` | 按 ID 清空审计日志，并自动写入一条清空留痕记录 |

### 6.2.9 Spug 发布联动

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/spug/config` | 读取 Spug 连接配置，凭据只返回是否已设置 |
| PUT | `/api/spug/config` | 保存地址、用户名、密码、版本策略、缓存时长、请求超时与启用状态 |
| POST | `/api/spug/test` | 登录并探测 Spug 版本与能力，返回 `family`、`endpoint`、`capabilities` |
| GET | `/api/spug/apps` | 获取 Spug 应用列表与版本信息 |
| GET | `/api/spug/deploys?appId=` | 获取指定应用的发布配置 |
| GET | `/api/spug/hosts` | 获取 Spug 主机列表 |
| GET | `/api/spug/deploy-versions?deployId=` | 获取常规发布的分支与标签 |
| POST | `/api/spug/release/preview` | 传 `envId` 与 `instances`，可选 `refreshVersions=true` 跳过版本缓存强制重拉；返回服务匹配、主机状态、告警、版本列表、`versionErrors`（按发布配置 ID 记录版本加载失败原因）与可复用申请；所选实例仍在处理下线操作时拒绝 |
| POST | `/api/spug/release` | 按匹配结果创建发布申请，支持 `name`、`desc`、`branch`、`commit`、`tag`、`execute` 与按发布配置的 `deployVersions`、`deployNames`；`execute=true` 时首次按 `mode=all` 自动执行；缺少任一常规发布配置版本时创建前拒绝 |
| GET | `/api/spug/release/{requestId}` | 查询 Spug 发布申请状态 |
| GET | `/api/spug/release/{requestId}/logs` | 读取发布日志与监控状态，默认单主机 512 KB、单次 2 MB 截断；传 `full=1` 返回完整日志并暂停前端自动刷新 |
| POST | `/api/spug/release/{requestId}/retry` | 发布失败后按 `mode=fail` 补偿重试，仅重试失败主机 |
| GET | `/api/spug/release/batch/{batchId}` | 查询一次创建产生的全部发布监控任务 |
| GET | `/api/spug/release/monitors?limit=` | 查询最近的发布监控任务（默认 30，最大 100），用于后台任务面板 |
| POST | `/api/spug/release/monitors/clear` | 清空全部已结束的发布监控任务，保留监控中的任务；不删除 Spug 侧日志 |

Spug 连接配置支持 `cacheMinutes` 与 `requestTimeoutSec`：

- 含义：Spug 客户端、登录 Token 以及应用、发布配置、主机、发布环境的缓存时长，单位为分钟；版本列表使用独立 30 秒短缓存
- 范围：`1-1440`，默认 `60`
- 请求超时：`requestTimeoutSec`，单次 Spug HTTP 请求的超时秒数，范围 `5-300`，默认 `60`；版本列表需实时执行 git 操作，仓库较慢时可适当调大
- 保存配置后缓存立即失效，下次请求重新登录并探测；未到期的请求复用缓存客户端与列表数据
- 版本列表：独立缓存 30 秒，创建发布申请成功后按本次涉及的发布配置清理版本缓存；刷新版本与重新加载会强制重新请求
- 版本列表加载失败不缓存，重新加载或刷新版本会重新请求
- 发布申请列表不缓存，保持实时查询，避免隐藏新申请

Spug 创建发布申请支持按发布配置选择版本：

- `deployVersions`：`{"101":{"branch":"V1.0.0","commit":"..."},"202":{"tag":"v2.1.0"}}`，key 为 Spug 发布配置 ID；未传时回退顶层 `branch`/`commit`/`tag`/`repositoryId` 保持兼容
- `deployNames`：`{"101":"2026-12-30 10:04-168-170","202":"2026-12-30 10:04-165-166"}`，key 为 Spug 发布配置 ID；未传时回退顶层 `name`
- 跨多个 Spug 应用或发布配置批量发布时，每个常规发布配置分别选择分支与提交或标签，每个 `deployId` 创建一个申请并使用各自标题
- 创建前统一校验全部常规发布配置版本，任一缺失返回 400，不创建任何申请

环境新增/更新请求支持可选字段：

- `spugBindings`：`[{"appId": 1, "serviceDeploys": {"服务名": 发布配置 ID}}]`，按 Spug 应用分组绑定服务与发布配置，数组顺序即应用卡片顺序；传 `[]` 表示清除绑定
- `spugRequireOffline`：是否要求所选实例全部离线后才能执行发布联动，默认 `true`；关闭后允许在线实例创建发布申请，但仍在处理下线操作的实例始终会被拒绝
- `spugPollIntervalSec`：自动执行后查询 Spug 状态与日志的间隔秒数，默认 `3`，范围 `1-60`
- `spugPollMaxMinutes`：单次发布监控的最长等待分钟数，默认 `30`，范围 `1-1440`；超时标记结果未知
- `spugHostAliases`：`{"实例 IP": "Spug 主机 IP"}`，用于实例 IP 与主机连接地址不一致的场景
- 兼容字段 `spugAppId` 与 `spugDeployMap`：未传 `spugBindings` 时按单应用绑定处理

- 主机传递：创建发布申请时，服务端会把本次匹配到的 `host_ids` 直接传给 Spug 的 `ext1`（常规发布）或 `ext2`（自定义发布）
- 版本能力：Spug 3.x 执行发布只支持 `all/fail`，4.x 额外支持 `gray`
- 执行模式：首次自动执行固定为 `all`，失败补偿固定为 `fail`，不支持灰度；含需审核发布配置时不自动执行

### 6.2.10 在线访客

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/visitors` | 获取最近 60 秒内在线的控制台访客，含 IP、最近页面、User-Agent、首次/最近在线时间、最近真人活跃时间与心跳次数，并返回当前请求方 IP |
| POST | `/api/visitors/heartbeat` | 上报当前页面路径与交互标记 `active`（可选，缺省视为交互），刷新在线状态，同时返回最新访客列表 |

- 判定窗口：服务端按最近 60 秒内是否收到心跳判定在线，超过窗口的访客会自动移除
- 去重方式：按来源 IP 合并，同一 IP 的多个标签页只保留一条记录，最近页面与客户端取最新一次上报
- 保活心跳：页面可见时每 20 秒发送一次 `active: false` 心跳维持在线，页面隐藏后停止，恢复可见时立即补发
- 交互心跳：点击、键盘、滚动与路由变化时上报 `active: true`，节流 5 秒；卡片时间展示最近交互时间
- 采集范围：不再按控制台任意接口请求统计活跃，自动轮询接口与访客列表查询不会刷新活跃时间
- 实时刷新：顶栏入口在面板关闭时每 20 秒刷新，打开后每 4 秒刷新，打开期间相对时间每秒更新，角标显示在线人数
- 身份标识：当前请求方 IP 在面板中标记为「我」，最近页面按路由映射为中文页面名
- 存储方式：在线状态保存在服务端内存，服务重启后清空，不写入 SQLite
- 代理部署：通过 nginx 反向代理时依赖 `X-Forwarded-For` / `X-Real-IP` 还原访客地址，部署样例已设置对应请求头

## 6.3 Agent 通道

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/agent/heartbeat` | 心跳 |
| GET | `/api/agent/ws` | WebSocket |
| GET | `/api/agent/download` | 下载二进制 |
| POST | `/api/agent/tasks/{key}/result` | HTTP 兜底回执 |
| GET | `/download/nacos-agent` | 公开首次下载 |

# 七、数据库说明

| 表 | 主要字段 |
| --- | --- |
| `nacos_env` | 名称、版本、地址、命名空间/分组/集群、加密账号密码、并发、下线缓冲、每轮等待、最大检查轮数、总轮数倍数、展示顺序、默认 nginx 目标（可多个）、分批计划 `batch_plan_json`、批次进度 `batch_plan_state_json`、分批联动组 `batch_bundles_json`、Spug 发布绑定 `spug_bindings_json`（兼容 `spug_app_id`、`spug_deploy_map_json`）、实例下线校验 `spug_require_offline`、轮询间隔 `spug_poll_interval_sec`、最长等待 `spug_poll_max_minutes` 与主机别名 `spug_host_alias_json` |
| `environment_nginx_target` | 环境与多个 nginx 目标的绑定关系 |
| `nginx_target` | 名称、Agent、配置文件、启用、备注 |
| `agent` | UUID、主机、平台/架构、版本、IP、主角色、角色集合、日志路径、本机 IP、状态、自动更新、心跳 |
| `agent_token` | 注册令牌、名称、绑定主机、启用状态、最后使用时间 |
| `agent_binary` | 平台、架构、版本、Go 版本、文件名、路径、SHA-256、大小；平台与架构唯一 |
| `agent_task` | 任务键、Agent、类型、参数、状态、结果、错误、来源 IP |
| `operation` | 环境、动作、nginx 目标、来源 IP、计数、状态、日志检查状态/阶段/轮次与时间；按 `status + id` 建立索引供后台任务秒级轮询 |
| `operation_nginx_target` | 批次创建时的 nginx 目标快照（ID、名称、顺序） |
| `operation_item` | 批次、服务、IP、端口、集群、原状态、结果、nginx 结果、每个目标的 nginx 结果、日志检查结果/轮次/路径、耗时 |
| `nginx_change` | 目标、批次、地址、类型、行号、备份文件、状态 |
| `audit_log` | 时间、模块、来源 IP、操作、目标、详情、结果、关联批次 ID |
| `app_secret` | 凭据加密密钥（首次启动生成并持久化） |
| `spug_config` | Spug 地址、用户名、加密密码、版本策略、缓存时长、请求超时、启用状态与最近测试时间 |
| `spug_release_link` | 环境、批次、Spug 应用/发布配置、申请单号、目标主机、版本、状态与来源 IP |
| `spug_release_monitor` | 发布批次、环境、申请单号、服务与实例地址、nginx 目标、发布/恢复状态、轮询次数与截止时间 |

所有时间使用 UTC RFC3339 字符串；SQLite 开启 WAL、`busy_timeout=5000`、`foreign_keys=ON`。

# 八、Agent 协议

## 8.1 认证

| 请求 | 凭据 | 位置 |
| --- | --- | --- |
| 心跳 / WebSocket / 下载 | Agent 注册令牌 | `X-Agent-Token` 请求头（也支持 `?token=`） |
| Agent 标识 | 机器标识 | 心跳请求体 `uuid`；WebSocket 查询参数 `uuid` |

## 8.2 心跳

心跳请求：

```json
{
  "uuid": "机器标识（Linux machine-id 或本地回退 UUID）",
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

- `roles`：完整角色集合，服务端按是否包含 `nginx` / `service` 判断能力；同一 Agent 可同时承担两种角色。
- `role`：兼容旧服务端的主角色，包含 `nginx` 时为 `nginx`，否则为 `service`；新服务端在 `roles` 非空时忽略该字段。
- `serviceLogs`：服务名到单一日志路径的对象，仅角色包含 `service` 时有效。
- `logPaths`：兼容字段，新 Agent 由 `serviceLogs` 的值展开生成，供旧服务端展示与旧 Agent 兼容。
- `ips`：Agent 本机非回环 IP 列表，服务端按实例 IP 匹配具备 `service` 能力的 Agent。

心跳响应：

```json
{"code":0,"message":"ok","data":{"agentId":1,"serverTime":"...","heartbeatSec":30}}
```

服务端按 `uuid` 新增或刷新 Agent 记录；WebSocket 握手前必须先成功发送一次心跳。

## 8.3 WebSocket 消息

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

## 8.4 任务类型

| taskType | payload | result |
| --- | --- | --- |
| `probe` | `confPath` | 文件与 nginx 可用性、`nginx -t` |
| `scan` | `confPath` | locations、servers、markers |
| `disable` | `confPath`、`address`、`backupKeep` | changed、matched、message（成功后 backupFile 为空） |
| `enable` | 同上 | 同上 |
| `test` | - | output |
| `reload` | - | output |
| `list_changes` | `confPath` | 标记列表 |
| `restore_backup` | `confPath`、`backupFile` | changed、message（成功后安全备份已清理） |
| `update` | `version`、`sha256`、`downloadUrl` | version、sha256 |
| `log_check` | `items[]{serviceName,windowSec}`（旧 Agent 兼容字段 `knownServices`） | items[]{serviceName,path,exists,readable,size,mtimeUnix,nowUnix,active,matched,error} |

`log_check` 只由 `service` 角色执行，返回 `active = now - mtime <= windowSec`；新 Agent 按 `serviceLogs` 精确查表定位日志，不再进行服务名推断；旧 Agent 仍使用 `knownServices` 做兼容匹配。

## 8.5 更新流程

1. 服务端比较 Agent 版本与平台/架构最新托管版本。
2. 手动推送或自动更新触发 `update`。
3. Agent 下载到 `<exe>.new` 并校验 SHA-256。
4. Linux：当前二进制改名为 `.bak`，新文件 rename，启动新进程并退出旧进程。
5. Windows：写辅助批处理，退出后替换并启动。
6. 失败保留 `.bak` 供回滚。

## 8.6 安全约束

- 只接受固定任务类型，不执行任意 Shell。
- `confPath` 支持多行绝对路径与 `*` 通配符；由控制台目标配置下发，Agent 只展开并处理匹配到的普通文件。
- `serviceLogs` 只来自 Agent 本地配置，服务端任务不能指定任意路径；Agent 只对绑定路径展开后的文件执行 `stat`，不读取日志内容。
- 日志路径必须是绝对路径并拒绝 `..`；`*` 跨级匹配，`**` 显式多级，最大遍历目录 20000、最大匹配文件 200。
- 备份文件必须符合 `<conf>.nacos-switch.bak.*` 命名，默认与配置文件同目录。
- 同一配置文件串行修改（进程内互斥 + 锁文件）。
- 修改前备份，`nginx -t` 或 reload 失败自动回滚；回滚后执行 `nginx -t` 校验，不自动 reload。
- 成功 reload 后删除本次任务创建的备份；失败或回滚场景保留备份，便于人工排查。

# 九、常见问题与排障

| 现象 | 排查 |
| --- | --- |
| 控制台打不开 | 检查 `ADDR`、防火墙、反向代理；`/api/health` 是否 200 |
| 环境测试失败 | 地址、鉴权、命名空间；查看返回的 HTTP/code/message |
| Agent 离线 | `serverUrl`、网络；查看 Agent 日志 |
| 注册失败 | 「Agent 令牌」中是否存在启用且主机名匹配的令牌；Agent 时间是否偏差过大 |
| 探测提示未匹配到配置文件 | 检查 nginx 目标中的多行路径与通配符是否能匹配实际文件 |
| `nginx -t` 失败 | 查看输出；确认目标文件被主配置 include |
| reload 失败 | Agent 是否有权限向 nginx master 发信号；pid 路径 |
| 下线后 nginx 未变化 | 解析确认地址命中；回环地址按 `127.0.0.1:端口` 兜底 |
| 临时实例恢复 | 客户端心跳维持，结合发布流程处理 |
| SSE 无进度 | 反向代理是否关闭缓冲；是否被中间层超时 |

# 十、安全建议

- 默认只监听回环；对外部署改 `0.0.0.0` 后必须配置白名单或反向代理。
- 不要直接暴露公网；必须时前置 VPN 或零信任网关。
- 凭据加密密钥保存在数据库 `app_secret` 表；升级或搬移时仅需备份数据库。
- 注册令牌按环境或用途分开发放，定期停用或删除；Agent 直连时立即失效。
- nginx 目标只填写确需操作的配置文件或窄范围通配符，避免扩大修改面。
- 备份 `data/nacos_switch.db`。

# 十一、开发与验证

```bash
# 后端
cd backend && go vet ./... && go test ./...

# 前端
cd frontend && npm run type-check && npm run build && npm run format

# Agent
cd agent && go vet ./... && go test ./...
```

测试覆盖：

- 后端：Nacos 响应解析、AES 加解密、版本比较。
- Agent：17 个 nginx 场景（location、upstream、回滚、CRLF、幂等、扫描）。
- 联调：桩 Nacos 1.x/2.x/3.x、真实 Agent、探测/扫描/注释/恢复、SSE、二进制上传下载。

# 十二、文档与版本

- [README](../README.md)
- [English README](../README.en.md)
- [Agent 协议](agent-protocol.md)
- [nginx 配置联动修改案例](nginx-config-cases.md)

版本历史维护在 README：

- 应用：`vX.Y.Z`
- Agent：`agent-vX.Y.Z`