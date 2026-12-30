<div align="center">

<h1>nacos-switch</h1>

<p><b>Nacos 实例批量上下线与 nginx 联动平台</b> — 环境 · 实例 · 批量上下线 · nginx Agent · 审计日志</p>

<p><b>简体中文</b> · <a href="README.en.md">English</a></p>

把原来只能在 nginx 服务器终端执行的三个 Shell 脚本，收进一套**浏览器直接操作、无登录**的自托管系统。

- 组成：nginx + TanStack Start 前端 + Go API + nginx Agent + 单文件 SQLite
- 数据：环境与 nginx 目标保存到 SQLite，随时切换
- 通道：Nacos 走 OpenAPI，nginx 操作由部署在目标服务器的 Agent 执行

<p>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white&labelColor=1f2937" alt="Go 1.25+"></a>
  <a href="https://react.dev/"><img src="https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=white&labelColor=1f2937" alt="React 19"></a>
  <a href="https://www.sqlite.org/"><img src="https://img.shields.io/badge/SQLite-single%20file-003B57?logo=sqlite&logoColor=white&labelColor=1f2937" alt="SQLite"></a>
  <img src="https://img.shields.io/badge/Agent-Linux-0ea5e9?labelColor=1f2937" alt="Agent Linux">
  <img src="https://img.shields.io/badge/%E7%99%BB%E5%BD%95-%E6%97%A0%E9%9C%80%E7%99%BB%E5%BD%95-059669?labelColor=1f2937" alt="无登录">
</p>

<p>
  <b><a href="#项目预览">项目预览</a></b> ·
  <a href="#它做什么">它做什么</a> ·
  <a href="#怎么工作">怎么工作</a> ·
  <a href="#技术栈">技术栈</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#部署">部署</a> ·
  <a href="#安全边界">安全</a> ·
  <a href="#api-摘要">API</a> ·
  <a href="#常见问题">常见问题</a> ·
  <a href="#项目结构">项目结构</a> ·
  <a href="#文档">文档</a>
</p>

</div>

---

服务端使用纯 Go 的 SQLite 驱动，**不需要 CGO、不需要 GCC、不需要外部数据库**；前端是 React 19 + TanStack Start，由 Nitro 构建为 `.output` 并由 nginx 反向代理；Agent 是独立 Go module，编译为单文件二进制部署在 nginx 服务器。

## 项目预览

### 概览

展示环境、Agent、Nginx 目标、24 小时批次、成功率与未恢复注释六项指标，并提供近 14 天操作趋势、批次状态分布、最近操作与最近审计。

![概览页](.github/images/ns-home.png)

### 实例管理

按环境加载全部服务与实例，支持搜索、状态筛选、多选、全选本页、批量上线/下线；执行过程通过 SSE 实时展示进度与失败项重试。

![实例管理页](.github/images/ns-instances.png)

### 环境与 Nginx 配置

环境保存 Nacos 版本、地址、命名空间、分组、集群、凭据、并发数与可多选的默认 nginx 目标；nginx 目标保存 Agent、配置文件路径、启用状态与备注，nginx 可执行文件与备份位置由 Agent 自动处理，支持在线探测、配置解析、注释恢复与备份恢复。

![环境配置页](.github/images/ns-environments.png)

![Nginx配置页](.github/images/ns-nginx.png)

## 它做什么

### 核心能力

| 能力 | 说明 |
| --- | --- |
| 环境管理 | Nacos 1.x / 2.x / 3.x 环境的添加、编辑、复制、删除、启停与连通性测试 |
| 实例加载 | 并发拉取服务与实例，空服务跳过，自动分页；展示健康、上下线、临时实例、权重与元数据；支持 30 秒自动刷新，可关闭并持久化，操作/导出弹窗与后台页签暂停 |
| 批量上下线 | 跨服务多选/全选，按版本回传原属性；已达标实例跳过；上下线后按环境配置执行日志检查：下线先缓冲再连续 N 轮确认日志静默，上线仅对无 nginx 配置的实例轮询日志写入；支持失败项重试；同一环境不同实例可并行，实例被其他批次占用时自动跳过并说明原因 |
| 实例分批计划 | 环境配置中服务地址非空时可配置；点击「配置分批」时内置静默测连，成功直接进入分组窗口，失败仅提示；支持拖动分组调整批次顺序、按住地址卡片拖到其他批次（右侧下拉框除外）与清除/移除分批配置；实例页点击实例自动选中同组地址，每台服务一次只操作一个完整分组，并按第 1 批、第 2 批顺序推进；批次徽标悬浮显示可操作、待上线、已完成、已锁定状态；当前批次已在外部恢复在线时，加载实例或创建批次会自动恢复进度并写审计（本平台运行中批次与 Spug 发布监控期间不触发）；实例页环境选择器与自动刷新控件之间提供「调整批次」按钮，仅环境配置分批计划时启用，可查看全部计划内服务并单选、多选或全选恢复为第 1 批可操作，也可选择目标批次手动设为可操作；调整只修改批次进度并写入独立审计，运行中批次或活跃 Spug 发布监控期间拒绝调整；环境配置分批计划后可在其下方配置「分批联动组」，将已分批的服务捆绑为组，实例页「调整批次」右侧提供联动组开关，计划与联动组均配置后默认启用并可立即切换回原选择方式；启用时勾选实例联动选中同组当前批次，批次或状态不一致的服务自动跳过并给出黄色警告提示；搜索或筛选变化不会清除已选实例，同时配置分批计划与联动组时勾选后主列表仅显示已选行，修改搜索或筛选后临时显示匹配项供继续勾选 |
| Spug 发布联动 | 环境可绑定 Spug 应用并按服务映射发布配置；实例页选中批次后按实例 IP 自动匹配 Spug 主机，创建只包含本批主机的发布申请，申请标题默认按「时间-同应用配置下服务的实例 IP 末位」生成，每个应用配置独立维护标题，提交记录展示 Spug 提交时间；支持跨多个 Spug 应用批量创建多个发布申请，每个发布配置独立选择分支与提交或标签；版本列表采用 30 秒独立短缓存，弹窗支持刷新版本，创建发布成功后失效对应版本缓存；默认自动执行发布（首次全量、失败补偿），轮询状态与日志，发布日志支持 ANSI 颜色、进度行归一化与多主机分块滚动；发布成功后先轮询 Nacos 等待本批实例全部在线，再恢复本批 nginx 注释并重载；配置了分批计划时自动推进到下一批；所选实例仍在处理下线操作时拦截并提示等待完成；自动识别 Spug 3.x/4.x 接口能力，配置、绑定、建单、执行与恢复写入审计 |
| 后台任务 | 顶栏常驻后台任务入口，秒级刷新运行中批次并在角标提示；面板分「执行批次」与「发布联动」两个页签，发布联动最多展示最近 30 条并支持清空已结束记录，已结束任务按最新优先排列；成功/跳过/失败摘要卡片可点击筛选结果表 |
| 在线访客 | 顶栏入口实时展示最近 60 秒内在线的控制台访客 IP、最近页面、客户端与最近操作时间；活跃时间按真人交互统计，页面可见时自动保活；面板自动刷新并在角标显示在线人数，当前访问以「我」标识 |
| nginx 联动 | 下线先注释本次批次绑定的全部 nginx 目标，再下线 Nacos；任一台失败回滚且不下线，Nacos 下线失败自动恢复已注释目标；上线先上线 Nacos，再立即恢复全部目标配置，恢复成功的实例跳过日志检查 |
| 配置保护 | 修改前备份、临时文件原子替换、`nginx -t` 通过后 reload、失败自动回滚并校验；成功 reload 后删除本次备份，失败保留备份用于排查 |
| Agent 管理 | 注册令牌、心跳、在线状态、版本、任务记录、Linux 二进制托管与推送更新 |
| 批量执行 | 批次、实例明细、nginx 变更、来源 IP、耗时、错误与 CSV 导出 |
| 审计日志 | 实例、环境、nginx、Agent 与审计管理操作留痕，支持模块/结果/时间筛选、详情、导出与清空；上下线详情可展开实例执行结果，各模块导出与清空操作同样留痕 |
| 界面 | 浅色/深色主题，侧边栏、卡片、表格、弹窗、分页与下拉控件统一风格 |

### 页面

- **概览**：六项核心指标、近 14 天趋势与批次状态分布、最近操作与最近审计。
- **实例管理**：环境切换（支持拖动排序）、实例表格、分批计划自动选组、批量上下线与实时进度；关闭进度窗口后可从顶栏「后台任务」继续查看；配置 Spug 联动后可按批次创建并自动执行发布，查看发布日志与恢复状态。
- **环境配置**：多套 Nacos 环境维护、连接测试、实例分批计划、Spug 连接、发布联动绑定与发布监控轮询参数。
- **Nginx 配置**：目标维护、探测、解析、变更查看、按地址/备份恢复、test/reload。
- **Agent 管理**：Agent 列表、注册令牌管理、Linux amd64/arm64 二进制托管与批量推送更新；同一架构重复上传直接覆盖槽位，推送时逐台按主机架构自动选包。
- **审计日志**：实例、环境、nginx、Agent 与审计管理操作留痕，支持筛选、详情、导出与清空，导出与清空操作同样写入审计。

## 怎么工作

```mermaid
flowchart LR
  subgraph Browser["浏览器"]
    UI["React 控制台"]
  end

  subgraph Server["nacos-switch 服务端"]
    NGINX["nginx<br/>TanStack Start 前端 + 反向代理"]
    API["Go chi API"]
    ORCH["批量编排器"]
    NACOS["Nacos 适配层"]
    AGM["Agent 管理"]
    DB[("SQLite")]
  end

  subgraph NginxHost["业务 nginx 服务器"]
    AGENT["nacos-agent"]
    CONF["nginx 配置"]
  end

  subgraph NacosCluster["Nacos"]
    NS["OpenAPI"]
  end

  UI -->|"页面 / REST / SSE"| NGINX
  NGINX -->|"/api /swagger /download"| API
  API --> DB
  API --> NACOS
  API --> ORCH
  ORCH --> NACOS
  ORCH --> AGM
  NACOS --> NS
  AGM <-->|"WebSocket / HTTP"| AGENT
  AGENT --> CONF
```

1. 服务端按环境并发加载服务与实例，返回浏览器多选。
2. 批量下线时，服务端先让 Agent 注释本次批次绑定的全部 nginx 目标并 reload，全部成功后才调用 Nacos 下线；任一目标失败则回滚已注释目标并停止下线。
3. 下线批次执行完成后进入下线缓冲，默认 10 秒，随后按环境配置的每轮间隔与最大轮数检查实例服务器日志：
   - 静默确认：必须连续最大轮数每轮都无新写入才确认静默
   - 计数归零：中途任一轮有写入则连续计数归零并继续轮询
   - 轮数上限：直到出现连续 N 轮静默或总检查轮数（最大轮数 × 总轮数倍数，默认 3）用尽
   - 提前结束：日志文件未找到或未找到 service Agent 的实例立即结束后续轮次并保留结果，不再无效空转
   - 结果回写：结果写入批次并推送前端
4. 批量上线时，服务端先调用 Nacos 上线，随后立即恢复 nginx；恢复成功的实例直接完成并跳过日志检查，只有未识别到 nginx 配置的实例才进入日志轮询，本轮有新写入即确认恢复。
5. 每个实例结果写入批次记录；SSE 实时推送进度，结束后可重试失败项。
6. 环境可配置固定分批计划：点击实例自动选中同组地址，同一服务一次只操作一个完整分组；第 1 批未全部上线前不能操作后续批次，最后一批上线后回到第 1 批开始下一轮。
   - 配置分批联动组后，可在实例页「调整批次」右侧切换是否启用联动组
   - 启用时勾选实例会同时选中同组服务当前批次，批次或状态不一致的服务跳过并给出黄色提示；关闭后恢复原选择方式
7. 批次执行期间可关闭进度弹窗继续后台运行；顶栏「后台任务」秒级刷新运行中批次，完成后自动提示。同一环境允许不同实例并行操作，同一实例被其他批次占用时直接跳过并在结果中说明。
8. 配置了 Spug 发布联动时，按以下流程处理：
   - 主机匹配：选中实例按 IP 匹配 Spug 主机，创建只包含本批 `host_ids` 的发布申请
   - 版本能力：自动识别 Spug 3.x/4.x 接口能力
   - 多应用批量发布：支持同时选择多个 Spug 应用下的服务，弹窗顶部菜单栏切换不同应用配置，每个应用配置分别选择分支与提交或标签并各自创建申请
   - 版本刷新：版本列表使用 30 秒独立短缓存，弹窗提供刷新版本按钮，创建发布成功后失效对应版本缓存
   - 下线拦截：所选实例仍在处理下线操作时不能打开发布联动，并提示等待完成
   - 自动执行：发布默认自动执行（首次全量，重试走补偿），服务端轮询状态与日志
   - 恢复与推进：成功后等待本批实例在 Nacos 上线，再恢复本批 nginx 注释，不自动上线 Nacos；恢复成功后，若本次发布覆盖当前批次，自动推进到下一批
9. Agent 通过心跳与 WebSocket 保持在线，服务端可推送二进制更新。

### Agent 协议摘要

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `POST` | `/api/agent/heartbeat` | 使用注册令牌直连，上报机器标识、心跳与版本 |
| `GET` | `/api/agent/ws` | WebSocket 长连接，接收任务与更新 |
| `GET` | `/api/agent/download` | 下载 Agent 二进制 |
| `GET` | `/download/nacos-agent` | 首次部署公开下载 |

认证头：`X-Agent-Token`；Agent 标识通过心跳请求体与 WebSocket 查询参数中的 `uuid` 传递。完整字段见 [docs/agent-protocol.md](docs/agent-protocol.md)。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 后端 | Go 1.25、chi v5、modernc.org/sqlite、gorilla/websocket |
| 前端 | React 19、TypeScript 5、Vite 7、TanStack Start + Nitro、TanStack Router / Query、Tailwind CSS 4、Radix UI |
| Agent | Go 1.22+，单文件二进制，Linux |
| 存储 | SQLite 单文件（WAL、`MaxOpenConns(1)`） |
| 部署 | nginx + TanStack Start（Node 5173）+ Go API；可选 Docker Compose / systemd |

## 快速开始

### 1. 启动服务端

```bash
cd backend
cp .env.example .env
go run ./cmd/server
```

默认监听 `127.0.0.1:8080`，数据库 `./data/nacos_switch.db`。

- 配置文件：后端可用 `-env` 指定；未指定时依次查找当前目录 `.env`、`backend/.env` 与可执行文件同目录 `.env`，已存在的环境变量优先
- 通用参数：任务超时、nginx 备份保留、审计日志保留、CIDR 白名单与 Agent 自动更新支持环境变量、`.env` 与命令行参数
- 日志检查：改为环境级配置且上下线独立，下线包含缓冲秒数、每轮等待、最大轮数与总轮数倍数，上线包含每轮等待与最大轮数
- 连续静默：下线最大轮数同时是连续静默轮数，下线总检查轮数 = 最大轮数 × 总轮数倍数（默认 3，至少 2）
- 设置位置：控制台「环境配置」中添加或编辑环境时设置，详见 [docs/manual.md](docs/manual.md) 的 2.3 节

### 2. 启动控制台

```bash
cd frontend
npm install
npm run dev
```

默认 `http://127.0.0.1:5173`，`/api`、`/swagger` 与 `/download` 代理到后端。生产构建 `npm run build`，由 Nitro 输出 `.output/`；开发态通过 `VITE_API_BASE_URL` 指向后端。

### 3. 部署 Agent

服务端已上传托管二进制时，可在目标主机直接拉取，无需令牌：

```bash
curl -fLo nacos-agent "http://<服务端地址>/download/nacos-agent?platform=linux&arch=amd64"
chmod +x nacos-agent
```

也可从源码编译：

```bash
cd agent
go build -trimpath -ldflags "-s -w" -o nacos-agent ./cmd/nacos-agent
```

Linux：

```bash
sudo mkdir -p /etc/nacos-agent
sudo tee /etc/nacos-agent/config.json >/dev/null <<'EOF'
{
  "serverUrl": "http://10.0.0.10:8080",
  "token": "<AGENT_TOKEN>",
  "hostname": "",
  "role": "nginx"
}
EOF
sudo ./nacos-agent -install
sudo systemctl status nacos-agent
```

实例服务主机使用 `service` 角色并配置日志路径模板：

```json
{
  "serverUrl": "http://10.0.0.10:8080",
  "token": "<AGENT_TOKEN>",
  "hostname": "app-01-service",
  "role": "service",
  "serviceLogs": {
    "demo-web": "/data/apps/demo-web/logs/*.log",
    "demo-api": "/data/apps/demo-api/logs/default.log"
  }
}
```

同一台主机同时需要 nginx 与日志检查时，只部署一个 Agent，把角色写成数组：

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

`role` 可写单个字符串或字符串数组；单元素数组与字符串等价。`serviceLogs` 只在角色包含 `service` 时生效，仅配置 `nginx` 时即使保留该参数也会被忽略。

```bash
sudo ./nacos-agent -install
```

`-install` 只写入 systemd 单元并通过 `-config` 指定配置文件，安装命令中的 `-role` / `-service-logs` 不会落盘；请先编辑配置文件，再执行安装。

`serviceLogs` 是「服务名 → 单一日志路径」对象，服务名必须与 Nacos 实例服务名完全一致；路径支持 `*` 跨级与 `**` 多级，命中多个文件时取最新修改时间。旧 `logPath` 配置已由 `serviceLogs` 取代。

- 必填项：`serverUrl` 与 `token`（「Agent 管理 → Agent 令牌」中创建）
- nginx 可执行文件：由 Agent 自动从 PATH 与常见路径探测
- 配置文件：在控制台「Nginx 配置」目标中按行填写
- 主机标识：Agent 以 `hostname` 作为机器标识（留空使用系统主机名）；同一台主机部署多个 Agent 时需为每个实例配置不同 `hostname`

### 4. 接入与验证

1. 打开控制台，在「环境配置」添加 Nacos 环境并测试。
2. 在「Agent 管理」确认 Agent 在线。
3. 在「Nginx 配置」新增目标，执行「探测」「解析」。
4. 在「实例管理」选择实例执行上线或下线，在「审计日志」查看批次结果。

## 部署

只保留两种方式：**Docker 部署**（推荐）与 **Release 二进制部署**。源码编译、systemd 直跑与 Nginx 的完整过程见[《完整手册》第四章](docs/manual.md)。

### 方式一：Docker 部署

镜像内置 Go 后端、Nginx 与前端 Nitro SSR，由 Supervisor 管理多进程，对外只暴露 80 端口。无需拉取仓库，一条命令即可拉起：

```bash
docker run -d \
  --name nacos-switch \
  --privileged \
  --restart unless-stopped \
  -p 80:80 \
  -v "$(pwd)/data:/app/data" \
  registry.cn-shenzhen.aliyuncs.com/zyx3721/nacos-switch:latest
```

启动后会在当前目录自动创建 `data/` 并挂载到容器内 `/app/data`：

```bash
data/
├── nacos_switch.db     # SQLite 数据库（首次启动自动创建）
├── agents/             # 托管的 Agent 二进制（上传后生成）
└── logs/               # 运行日志
```

可用环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `ADDR` | `127.0.0.1:8080` | 后端监听地址，容器内由 Nginx 反代，保持默认即可 |
| `PORT` | `8080` | 未设置 `ADDR` 时生效 |
| `DB_PATH` | `./data/nacos_switch.db` | SQLite 数据库路径，相对容器内 `/app` 目录 |
| `AGENT_TOKEN` | 空 | Agent 注册令牌初始值；留空自动生成并保存到 SQLite |
| `TASK_TIMEOUT_SEC` | `60` | Agent 任务超时秒数，范围 5-600 |
| `NGINX_BACKUP_KEEP` | `20` | 失败或回滚时保留的 nginx 备份上限，范围 1-200 |
| `AUDIT_LOG_DAYS` | `180` | 审计日志保留天数，范围 1-3650 |
| `ACCESS_ALLOWLIST` | 空 | 访问白名单，逗号分隔的 CIDR 或 IP；留空不限制 |
| `AUTO_UPDATE` | `false` | Agent 自动更新开关，取值 `true` / `false` |

凭据加密密钥首次启动自动生成并保存在数据库 `app_secret` 表，无需在环境变量中配置。

仓库内另附 Compose 编排，适合已经 clone 源码的场景：

```bash
cd deploy
cp .env.example .env
docker compose up -d
```

想改用本地构建的镜像，`deploy/Dockerfile` 需要仓库源码：

```bash
git clone https://github.com/zyx3721/nacos-switch.git && cd nacos-switch/deploy
docker build -f Dockerfile -t nacos-switch:latest --build-arg ALPINE_MIRROR=mirrors.aliyun.com ..
```

然后把上面 `docker run` 末尾的镜像名换成 `nacos-switch:latest` 重新创建容器。

服务管理：

```bash
docker ps --filter name=nacos-switch      # 查看运行状态
docker logs -f nacos-switch               # 查看实时日志
docker restart nacos-switch               # 重启容器
docker stop nacos-switch                  # 停止
docker stop nacos-switch && docker rm nacos-switch   # 停止并删除容器（数据保留在当前目录 data/）

# 升级到新镜像：拉取后用开头那条 docker run 重新创建容器
docker pull registry.cn-shenzhen.aliyuncs.com/zyx3721/nacos-switch:latest
```

**访问**

- 控制台：`http://your-host/`
- 接口文档：`http://your-host/swagger/index.html`
- 健康检查：`http://your-host/api/health`

需要在宿主机上统一做域名、HTTPS 或多站点入口时，把端口映射改成非 80（即 `-p 80:80` 改为 `-p 8080:80`），再由宿主机 Nginx 反代到容器。完整示例见[《完整手册》3.7 节](docs/manual.md)。

### 方式二：Release 二进制部署

前往 [GitHub Releases](https://github.com/zyx3721/nacos-switch/releases) 页面，按自己的操作系统与 CPU 架构下载对应压缩包，再按下面步骤校验、解压、配置、启动。

**下载哪个包？**

| 你的机器 | 下载文件 |
| --- | --- |
| Linux x86_64 | `nacos-switch_<版本>_linux_amd64.tar.gz` |
| Linux ARM64（鲲鹏、飞腾等） | `nacos-switch_<版本>_linux_arm64.tar.gz` |
| macOS Intel | `nacos-switch_<版本>_darwin_amd64.tar.gz` |
| macOS Apple 芯片 | `nacos-switch_<版本>_darwin_arm64.tar.gz` |
| Windows x86_64 | `nacos-switch_<版本>_windows_amd64.zip` |
| Windows ARM64 | `nacos-switch_<版本>_windows_arm64.zip` |
| 前端界面（以上任意平台都需要） | `nacos-switch-frontend_<版本>.tar.gz` |
| Agent（仅 Linux，按 Nginx 服务器架构选，在 Agent Release 中下载） | `nacos-agent_<版本>_linux_amd64.tar.gz`、`nacos-agent_<版本>_linux_arm64.tar.gz` |
| 校验和 | `SHA256SUMS` |

后端包内是 `nacos-switch` 可执行文件、`.env.example` 与 `README.txt`；前端包内是 Nitro SSR 的 `.output` 产物。后端二进制无外部运行时依赖，下载后可直接运行；前端 SSR 需要目标机器上安装 Node.js。

Agent 二进制**不在应用版本的 Release 里**：它有独立的版本线与标签（`agent-vX.Y.Z`），版本号与应用不同步，请在 Releases 页面找标题为 `Agent vX.Y.Z` 的那一条。也可以不下载，直接在管理端「Agent 管理」上传后由服务端分发给各主机。

**1. 校验下载**

```bash
VERSION=1.0.0
mkdir -p /data/nacos-switch && cd /data/nacos-switch
sha256sum -c SHA256SUMS
```

**2. 解压**

```bash
mkdir -p backend frontend/.output
tar -xzf nacos-switch_${VERSION}_linux_amd64.tar.gz -C backend --strip-components=1
tar -xzf nacos-switch-frontend_${VERSION}.tar.gz -C frontend/.output
```

得到的目录结构：

```text
/data/nacos-switch/
├── backend/
│   ├── nacos-switch         # 后端二进制
│   ├── .env.example
│   └── data/                # 首次启动后生成：nacos_switch.db、agents/、logs/
└── frontend/
    └── .output/
        ├── public/          # 浏览器静态资源
        └── server/
            └── index.mjs    # Nitro SSR 入口
```

**3. 配置并启动后端**

```bash
cd /data/nacos-switch/backend
cp .env.example .env
vim .env
./nacos-switch
```

后端默认监听 `127.0.0.1:8080`，并在当前目录下创建 `data/nacos_switch.db`。

后端同时支持命令行参数，显式传入的参数优先于环境变量与 `.env` 文件；`./nacos-switch -v` 可查看版本信息（版本、commit、构建时间），`./nacos-switch -h` 查看全部参数：

| 参数                 | 等价环境变量        | 说明                                          |
| -------------------- | ------------------- | --------------------------------------------- |
| `-env`               | 无                  | 指定 `.env` 配置文件路径                      |
| `-addr`              | `ADDR`              | 后端监听地址                                  |
| `-port`              | `PORT`              | 后端监听端口，未设置 `-addr` 时生效           |
| `-db`                | `DB_PATH`           | SQLite 数据库路径                             |
| `-agent-token`       | `AGENT_TOKEN`       | Agent 注册令牌初始值；留空自动生成            |
| `-task-timeout`      | `TASK_TIMEOUT_SEC`  | Agent 任务超时秒数，范围 5-600                |
| `-nginx-backup-keep` | `NGINX_BACKUP_KEEP` | 失败或回滚时保留的 nginx 备份上限，范围 1-200 |
| `-audit-log-days`    | `AUDIT_LOG_DAYS`    | 审计日志保留天数，范围 1-3650                 |
| `-access-allowlist`  | `ACCESS_ALLOWLIST`  | 访问白名单，逗号分隔的 CIDR 或 IP             |
| `-auto-update`       | `AUTO_UPDATE`       | Agent 自动更新开关，如 `-auto-update=true`    |
| `-v`、`-version`     | 无                  | 显示版本信息并退出                            |

需要常驻时交给 systemd：

```bash
# /etc/systemd/system/nacos-switch.service
[Unit]
Description=Nacos Switch Backend
After=network.target

[Service]
Type=simple
WorkingDirectory=/data/nacos-switch/backend
ExecStart=/data/nacos-switch/backend/nacos-switch
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
```

```bash
systemctl daemon-reload && systemctl enable --now nacos-switch
```

**4. 启动前端 SSR**

```bash
cd /data/nacos-switch/frontend
HOST=127.0.0.1 PORT=5173 node .output/server/index.mjs
```

**5. 用 Nginx 收口**

```nginx
server {
    listen 80;
    server_name your-domain.com;
    
    client_max_body_size 500m;

    # 静态构建产物
    location ^~ /assets/ {
        root /data/nacos-switch/frontend/.output/public;
        try_files $uri =404;
        expires 1y;
        add_header Cache-Control "public, immutable";
    }

    location /api/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
    
    location /download/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location /swagger/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }

    location = /api/health {
        proxy_pass http://127.0.0.1:8080/api/health;
    }

    location / {
        proxy_pass http://127.0.0.1:5173;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

前端必须经 `node .output/server/index.mjs` 提供 SSR；**只把 `.output/public` 配成静态根目录会导致服务端渲染页面无法返回**。含 HTTPS 与 80→443 跳转的完整示例见[《完整手册》4.5 节](docs/manual.md)。

**6. 访问**

同 Docker 方式：控制台 `http://your-domain.com`、接口文档 `/swagger/index.html`、健康检查 `/api/health`。

## 安全边界

控制台**没有登录**。任何能访问端口的人都能下线实例、修改 nginx 配置。请至少做到：

- Go API 默认只监听 `127.0.0.1:8080`，由 nginx 80 端口对内网提供页面与代理。
- 生产环境通过 `ACCESS_ALLOWLIST` 环境变量配置 CIDR 白名单。
- 不要直接暴露公网；如必须，前置 VPN 或零信任网关。
- Nacos 密码与 AccessToken 使用 AES-256-GCM 加密，密钥保存在数据库 `app_secret` 表；Agent 使用注册令牌与路径白名单。
- 日志不输出明文凭据；后端日志统一英文。

## API 摘要

| 分组 | 路径 |
| --- | --- |
| 健康检查 | `GET /api/health` |
| 概览 | `GET /api/dashboard` |
| 环境 | `GET/POST /api/environments`、`GET/PUT/DELETE /api/environments/{id}`、`PUT /api/environments/reorder`、`POST /api/environments/test`、`POST /api/environments/preview-instances`、`POST /{id}/test`、`POST /{id}/copy`、`GET /{id}/batch-plan`、`POST /{id}/batch-plan/reset`（可选 `services` 按服务重置）、`POST /{id}/batch-plan/adjust`（手动调整目标批次）、`GET /{id}/instances` |
| nginx 目标 | `GET/POST /api/nginx-targets`、`GET/PUT/DELETE /{id}`、`POST /{id}/probe`、`POST /{id}/scan`、`GET /{id}/changes`、`POST /{id}/changes/sync`、`POST /{id}/restore`、`POST /{id}/test`、`POST /{id}/reload` |
| 操作 | `POST /api/operations`、`GET /api/operations/active`、`GET /api/operations/{id}`、`GET /api/operations/{id}/events` |
| Spug 发布联动 | `GET/PUT /api/spug/config`、`POST /api/spug/test`、`GET /api/spug/apps`、`GET /api/spug/deploys`、`GET /api/spug/hosts`、`GET /api/spug/deploy-versions`、`POST /api/spug/release/preview`、`POST /api/spug/release`、`GET /api/spug/release/{requestId}`、`GET /api/spug/release/{requestId}/logs`、`POST /api/spug/release/{requestId}/retry`、`GET /api/spug/release/batch/{batchId}`、`GET /api/spug/release/monitors`、`POST /api/spug/release/monitors/clear` |
| 审计 | `GET /api/audit`、`POST /api/audit`、`POST /api/audit/clear` |
| 在线访客 | `GET /api/visitors`、`POST /api/visitors/heartbeat` |
| Agent | `GET /api/agents`（含 `online` 实时状态）、`GET/POST /api/agents/binaries`、`DELETE /api/agents/binaries/{id}`、`POST /api/agents/push`、`POST /api/agents/{id}/update` |
| Agent 令牌 | `GET/POST /api/agent-tokens`、`PUT/DELETE /api/agent-tokens/{id}` |
| Agent 通道 | `/api/agent/heartbeat`、`/api/agent/ws`、`/api/agent/download` |

在线接口文档：`/swagger/index.html`（OpenAPI JSON：`/swagger/doc.json`）。完整接口清单见 [docs/manual.md](docs/manual.md)。

Spug 发布预览支持可选 `refreshVersions: true`，跳过版本缓存强制重新拉取分支与提交；版本列表独立缓存 30 秒，创建发布申请成功后清理对应 `deployId` 的版本缓存。

Spug 创建发布申请支持可选 `deployVersions`（按 `deployId` 指定 `branch`、`commit`、`tag`、`repositoryId`）与 `deployNames`（按 `deployId` 指定申请标题），跨多个 Spug 应用或发布配置时分别选择版本与标题并各自创建申请；未传时均回退顶层全局字段保持兼容，缺少任一常规发布配置版本时在创建前拒绝。

环境与批次请求支持 `nginxTargetIds` 数组，同时兼容旧的 `nginxTargetId` 单值；批次创建时会快照本次使用的目标列表，运行中修改环境绑定不影响当前批次。

环境新增/更新请求支持可选 `batchBundles`（如 `[{"name":"广告联动组","services":["ad-server","ad-web"]}]`），用于配置分批联动组：

- 名称：`name` 可省略且最多 64 个字符，非空名称不能重复，留空时界面按「联动组 N」展示
- 服务：仅分批计划内服务可加入，每组至少 2 个服务且同一服务只能属于一个联动组
- 返回：实例加载接口同时返回 `batchBundles` 供联动选择

同一环境不再限制只能运行一个批次；服务端按环境内实例粒度登记占用，同一实例已被其他批次处理时自动跳过该实例，并在批次结果的说明列给出占用批次与来源 IP。后台任务入口按秒刷新，其他用户新发起的批次可在角标与任务面板中及时看到。

环境可保存实例分批计划：同一服务按固定分组执行，下线与上线都必须选择一个完整分组；服务端维护批次进度，前一批未全部上线时拒绝后一批。未配置分批计划的服务保持原有手动选择逻辑，复制环境时可选择是否复制计划。

实例页提供「调整批次」弹窗：

- 启用条件：已选择环境且环境配置了分批计划，否则按钮禁用
- 服务列表：展示当前环境全部计划内服务，支持单选、多选与全选
- 恢复第 1 批：可将单个服务或选中服务恢复为第 1 批可操作，写入「重置分批进度」审计
- 手动调整：可为选中服务选择 1 至其分组总数的目标批次并设为可操作，写入「手动调整分批进度」审计
- 作用边界：仅修改平台保存的批次进度，不改变 Nacos 实例状态、nginx 注释、Spug 发布监控或运行中的任务
- 活跃保护：环境存在运行中批次或活跃 Spug 发布监控时后端返回 409 拒绝调整

实例页在「调整批次」右侧提供实例联动组开关：

- 可用条件：已选择环境且同时配置分批计划与分批联动组，否则按钮禁用
- 禁用提示：未选择环境显示「请先选择环境」，未配置分批计划显示「当前环境未配置实例分批计划」，已配置分批计划但未配置联动组显示「当前环境未配置分批联动组」
- 切换行为：配置完整时默认启用联动组，按钮显示「禁用联动组」；点击后立即切换为「启用联动组」并恢复原实例选择方式，无需弹窗；切换环境或刷新页面后恢复默认启用

环境可绑定 Spug 应用并按 Nacos 服务名映射发布配置，实例页选中一批实例后按以下规则处理：

- 主机范围：服务端用实例 IP 匹配 Spug 主机，创建发布申请时只传入本批 `host_ids`，因此 Spug 发布单的目标主机不会包含其他批次
- 默认标题：每个应用配置按「时间-该应用配置下服务的实例 IP 第四段」分别生成申请标题并随菜单切换编辑，同配置实例按末位去重升序，例如 `2026-12-17 16:06-1-2`
- 版本加载：常规发布的分支与标签按发布配置并发加载，单个 Spug 请求超时默认 60 秒，可在 Spug 连接设置中调整为 5-300 秒；提交下拉与选中框右侧显示 Spug 提交时间
- 失败提示：加载失败或未返回分支/标签时，窗口显示具体服务、原因与「重新加载」入口，不再只留下空下拉
- 自动发布：创建后默认自动执行发布，首次使用全量，失败后可补偿重试
- 轮询与恢复：服务端按环境配置的间隔轮询状态与日志，发布成功后再轮询 Nacos，等待本批实例全部上线，随后恢复本批实例的 nginx 注释并 reload，不自动上线 Nacos
- 分批推进：配置了实例分批计划且本次发布覆盖当前批次时，恢复成功、未找到注释或未配置 nginx 后自动推进到下一批
- 上线等待窗口：Spug 成功后至少保留 5 分钟，超时标记「上线超时」并保留 nginx 注释；超时不会推进批次，可在实例页「调整批次」手动指定后续批次可操作
- 多申请：部分成功时按申请分别恢复
- 版本适配：适配层自动识别 Spug 3.x/4.x；3.x 执行发布只支持 `all/fail`，4.x 额外支持灰度；申请字段与状态差异在 `backend/internal/spug/` 内兼容

## 数据库

| 表 | 说明 |
| --- | --- |
| `nacos_env` | Nacos 环境、加密凭据、实例分批计划与批次进度、分批联动组 `batch_bundles_json`、Spug 发布绑定（应用分组、服务映射、实例下线校验与轮询参数） |
| `environment_nginx_target` | 环境与多个 nginx 目标的绑定关系 |
| `nginx_target` | nginx 目标与 Agent 绑定 |
| `agent` | Agent 注册、心跳与版本 |
| `agent_token` | Agent 首次注册令牌、绑定主机、启用状态与最后使用时间 |
| `agent_binary` | 托管的 Agent 二进制与 Go 版本，按平台与架构唯一 |
| `agent_task` | Agent 任务与回执 |
| `operation` / `operation_item` | 批次、实例结果与每个 nginx 目标的执行结果 |
| `operation_nginx_target` | 批次创建时的 nginx 目标快照 |
| `nginx_change` | nginx 注释/恢复记录 |
| `audit_log` | 配置与操作审计（含模块、操作、目标、详情、结果与关联批次） |
| `app_secret` | 凭据加密密钥（首次启动生成并持久化） |
| `spug_config` | Spug 地址、用户名、加密密码、版本策略与启用状态 |
| `spug_release_link` | Nacos 环境/批次与 Spug 发布申请、目标主机、版本与状态关联 |
| `spug_release_monitor` | 自动执行的发布监控、实例地址、nginx 目标、发布/恢复状态与轮询截止时间 |

## 常见问题

### 为什么 nginx 操作要通过 Agent？

nginx 配置文件在目标服务器，服务端无法直接读写；Agent 只执行固定任务，并负责备份、回滚、`nginx -t` 与 reload。

### 下线后 nginx 没有变化？

在「Nginx 配置 → 解析」确认地址命中；未命中时会记录 `not_found` 并跳过。回环地址会按 `127.0.0.1:端口` 兜底。

### 临时实例下线后又被拉起？

临时实例由客户端心跳维持，需结合发布流程处理；页面会标注临时实例。

## 项目结构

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
│   │   ├── components/            布局、状态、弹窗、后台任务、在线访客、分批计划与联动组、Spug 设置与发布联动、Nginx 操作列、Agent 面板与基础 UI
│   │   ├── lib/                   API、SSE、分批选组、实例列表、工具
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

## 本地验证

```bash
# 后端
cd backend && go build ./... && go vet ./... && go test ./...

# 前端
cd frontend && npm run type-check && npm run lint && npm run build

# Agent
cd agent && go build ./... && go vet ./... && go test ./...
```

## 文档

| 文档 | 内容 |
| --- | --- |
| [docs/manual.md](docs/manual.md) | 完整手册：本地开发、Docker 与生产部署、使用说明、全量接口清单、数据库与 Agent 协议、排障 |
| [docs/agent-protocol.md](docs/agent-protocol.md) | Agent 注册、心跳、WebSocket 消息、任务类型与更新流程 |
| [docs/nginx-config-cases.md](docs/nginx-config-cases.md) | nginx 配置联动修改案例：location、upstream 等不同结构下的注释与恢复示例 |
| [agent/README.md](agent/README.md)（[English](agent/README.en.md)） | Agent 构建、配置、运行、服务安装、任务协议、升级与回滚 |
| [README.en.md](README.en.md) | English README（与中文版章节对齐） |

## 版本历史

项目有**两条独立的版本线**，各自演进、分别记录：应用（后端 + 前端 + 镜像）用 `vX.Y.Z`，Agent 用 `agent-vX.Y.Z`。

### 应用

| 版本 | 发布日期 | 更新日志 |
| --- | --- | --- |
| [v1.0.0](verchanglog/v1.0.0.md) | 2026-12-04 | 首个正式版本：环境与实例管理、批量上下线、nginx 联动、Agent 托管与审计日志 |
| [v1.0.1](verchanglog/v1.0.1.md) | 2026-12-04 | 缺陷修复：HTTP 下复制可用、Agent 二进制上传自动按架构归档 |
| [v1.0.2](verchanglog/v1.0.2.md) | 2026-12-04 | 缺陷修复：Agent 主机标识改为 hostname，修复同机多实例连接互踢 |
| [v1.0.3](verchanglog/v1.0.3.md) | 2026-12-04 | 缺陷修复：Agent 二进制同架构重复上传改为覆盖槽位，启动自动收敛历史重复包 |
| [v1.0.4](verchanglog/v1.0.4.md) | 2026-12-04 | 功能优化：Agent 更新改为平台级推送，按主机架构自动选包，无匹配包主机单独跳过 |
| [v1.0.5](verchanglog/v1.0.5.md) | 2026-12-09 | 功能增强：下线批次增加可配置复核等待，确认实例离线状态并展示复核结果 |
| [v1.0.6](verchanglog/v1.0.6.md) | 2026-12-09 | 功能增强：上线批次增加独立复核等待，复核确认实例在线后再恢复 nginx |
| [v1.1.0](verchanglog/v1.1.0.md) | 2026-12-09 | 功能新增：环境可绑定多个 nginx 目标，一次批次同步摘除/恢复多台 nginx，支持按目标结果与失败补偿 |
| [v1.2.0](verchanglog/v1.2.0.md) | 2026-12-10 | 功能新增：上下线改为实例日志检查，等待策略下沉到环境配置；Agent 改造为通用 nacos-agent，支持 nginx / service 角色与日志检查 |
| [v1.2.1](verchanglog/v1.2.1.md) | 2026-12-10 | 缺陷修复：Agent 角色展示统一为 service，与配置参数保持一致 |
| [v1.2.2](verchanglog/v1.2.2.md) | 2026-12-10 | 功能增强：下线改为滚动连续静默窗口，上下线日志检查配置独立 |
| [v1.2.3](verchanglog/v1.2.3.md) | 2026-12-10 | 功能增强：下线新增总轮数倍数配置，环境弹窗改为两行两列 |
| [v1.2.4](verchanglog/v1.2.4.md) | 2026-12-10 | 缺陷修复：日志未找到或未找到 Agent 的实例提前终止轮询 |
| [v1.2.5](verchanglog/v1.2.5.md) | 2026-12-10 | 功能增强：Agent 日志配置改为服务名绑定，支持单路径通配与新旧心跳兼容 |
| [v1.2.6](verchanglog/v1.2.6.md) | 2026-12-10 | 功能增强：实例健康文案统一为异常，Nginx 操作列新增复制与启停用 |
| [v1.2.7](verchanglog/v1.2.7.md) | 2026-12-11 | 功能新增：Agent 支持多角色合并部署，同机单实例可同时承担 nginx 与 service；角色列日志提示布局优化 |
| [v1.2.8](verchanglog/v1.2.8.md) | 2026-12-11 | 功能增强：管理表格目标列支持自然排序，环境下拉支持拖动排序并持久化 |
| [v1.2.9](verchanglog/v1.2.9.md) | 2026-12-11 | 界面优化：Agent 任务弹窗固定布局，任务列表仅内部滚动；类型下拉框限高并显示滚动条 |
| [v1.2.10](verchanglog/v1.2.10.md) | 2026-12-14 | 功能增强：四个模块的导出操作与审计日志清空操作纳入审计留痕，审计日志模块支持筛选 |
| [v1.3.0](verchanglog/v1.3.0.md) | 2026-12-14 | 功能新增：顶栏后台任务与全局执行进度，同环境实例级并发与冲突自动跳过；进度卡片筛选与窗口布局优化 |
| [v1.4.0](verchanglog/v1.4.0.md) | 2026-12-15 | 功能新增：同服务多实例固定分批计划与顺序控制，支持拖动分组与地址、复制/清除分批；补充分批审计、表格截断与统一悬浮提示 |
| [v2.0.0](verchanglog/v2.0.0.md) | 2026-12-16 | 重大功能：Spug 发布联动完整闭环（多应用绑定、主机匹配、自动执行、日志/状态监控、nginx 自动恢复、后台任务与清空）；新增 nginx 变更扫描校准 |
| [v2.1.0](verchanglog/v2.1.0.md) | 2026-12-16 | 功能增强：Spug 发布后等待 Nacos 上线并自动推进批次，发布日志 ANSI 颜色与进度行归一化，实例管理 30 秒自动刷新；日志与进度界面交互优化 |
| [v2.1.1](verchanglog/v2.1.1.md) | 2026-12-16 | 缺陷修复：发布联动已结束任务按最新优先排序；拦截所选实例或批次仍在下线处理中的发布联动并提示等待完成 |
| [v2.1.2](verchanglog/v2.1.2.md) | 2026-12-17 | 界面优化：审计日志改为粉色、Spug 发布改为青色，六个审计模块徽标颜色互不相同，仪表盘模块强调色同步 |
| [v2.2.0](verchanglog/v2.2.0.md) | 2026-12-17 | 功能增强：Spug 提交记录展示提交时间；申请标题默认追加实例 IP 末位；版本列表并发加载，请求超时默认 60 秒并可在 Spug 设置中调整；失败时展示原因并支持重新加载；修复提交时间与选中文本重叠 |
| [v2.2.1](verchanglog/v2.2.1.md) | 2026-12-20 | 功能新增：顶栏在线访客入口实时展示最近 60 秒访问 IP、页面与客户端，支持在线人数角标与自动刷新；修复悬浮提示长路径留白、访客卡片定位与深色主题配色 |
| [v2.2.2](verchanglog/v2.2.2.md) | 2026-12-21 | 行为优化：在线访客活跃时间改为真人交互统计，在线由页面保活心跳维持，自动轮询不再刷新为「刚刚」；面板补充在线与最近操作时间说明 |
| [v2.2.3](verchanglog/v2.2.3.md) | 2026-12-21 | 问题修复：分批计划待上线状态自动校准并写审计提示；在线访客面板打开时相对时间每秒更新，不增加轮询请求 |
| [v2.2.4](verchanglog/v2.2.4.md) | 2026-12-21 | 问题修复：修复认证环境分批状态写回与 Spug 等待上线 403；正常下线上线不再误触发自动校准；上线后等待 Nacos 状态并正确推进下一批；新增分批与 Spug 状态关系文档 |
| [v2.2.5](verchanglog/v2.2.5.md) | 2026-12-21 | 问题修复：拆分 Spug 发布联动 nginx 恢复状态，原「保持注释」细分为「未找到注释」「未配置 nginx」「未执行恢复」，历史记录兼容显示 |
| [v2.2.6](verchanglog/v2.2.6.md) | 2026-12-28 | 功能新增：实例页支持查看非初始状态服务并按单服务/多选/全选恢复分批初始状态；新增分批进度摘要接口与按服务重置能力 |
| [v2.2.7](verchanglog/v2.2.7.md) | 2026-12-30 | 功能新增与增强：支持手动调整实例分批进度（多服务指定目标批次、恢复第 1 批与审计）；Spug 版本列表采用独立 30 秒短缓存，发布联动弹窗新增「刷新提交」/「刷新标签」，创建发布成功后按发布配置失效版本缓存 |
| [v2.3.0](verchanglog/v2.3.0.md) | 2026-12-30 | 功能新增：Spug 多应用配置批量发布（独立版本与标题、分别创建申请）；分批联动组捆绑、自定义组名与实例页联动组开关；实例选择跨搜索保留、仅显示已选、操作区与上下线弹窗交互优化；同步更新项目预览截图 |

### Agent

| 版本 | 发布日期 | 更新日志 |
| --- | --- | --- |
| [agent-v1.0.0](verchanglog/agent-v1.0.0.md) | 2026-12-04 | 首个正式版本：注册心跳、WebSocket 任务、nginx 解析与注释恢复、自更新与服务安装 |
| [agent-v1.0.1](verchanglog/agent-v1.0.1.md) | 2026-12-04 | 发布产物调整：仅构建 Linux amd64/arm64，运行时功能与 v1.0.0 一致 |
| [agent-v1.0.2](verchanglog/agent-v1.0.2.md) | 2026-12-04 | 缺陷修复：主机标识改为 hostname，修复同机多实例连接互踢 |
| [agent-v1.2.0](verchanglog/agent-v1.2.0.md) | 2026-12-10 | 功能新增：Agent 改名 nacos-agent，新增 nginx / service 角色、日志检查与旧服务迁移 |
| [agent-v1.2.5](verchanglog/agent-v1.2.5.md) | 2026-12-10 | 功能增强：Agent 日志配置改为服务名绑定，服务名精确查表，心跳兼容 logPaths |
| [agent-v1.2.7](verchanglog/agent-v1.2.7.md) | 2026-12-11 | 功能增强：Agent `role` 支持字符串或数组，单实例可同时承担 nginx 与 service，心跳新增 `roles` |

两类产物与发布说明都在 [GitHub Releases](https://github.com/zyx3721/nacos-switch/releases)，通过标签前缀区分。

## 致谢

感谢以下开源项目与技术社区：

- [go-chi/chi](https://github.com/go-chi/chi) — 轻量高效的 Go HTTP 路由框架
- [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) — 纯 Go 实现的 SQLite 驱动
- [gorilla/websocket](https://github.com/gorilla/websocket) — WebSocket 客户端与服务端
- [swaggo/swag](https://github.com/swaggo/swag) — Swagger 文档生成工具
- [TanStack](https://tanstack.com/) — Router / Query / Start 前端框架套件
- [Tailwind CSS](https://tailwindcss.com/) — 原子化 CSS 框架
- [Radix UI](https://www.radix-ui.com/) — 无样式、可访问的组件基础

## 许可证

本项目采用 [MIT License](LICENSE) 开源协议，可自由使用、复制、修改、合并、发布、分发、再许可与销售，只需在所有副本或重要部分中保留版权声明与许可声明。

## 联系方式

- **Email**：416685476@qq.com
- **GitHub Issues**：[zyx3721/nacos-switch/issues](https://github.com/zyx3721/nacos-switch/issues)
- **项目主页**：[github.com/zyx3721/nacos-switch](https://github.com/zyx3721/nacos-switch)

---

**⭐ 如果这个项目对您有帮助，欢迎 Star 支持！**