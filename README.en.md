<div align="center">

<h1>nacos-switch</h1>

<p><b>Nacos instance batch switching with nginx orchestration</b> — environments · instances · batch actions · nginx agent · audit trail</p>

<p><a href="README.md">简体中文</a> · <b>English</b></p>

The three shell scripts that used to run only on the nginx host are now one **browser-operated, no-login** self-hosted system.

- Components: nginx + TanStack Start console + Go API + nginx agent + single-file SQLite
- Data: environments and nginx targets live in SQLite and can be switched at any time
- Channels: Nacos is reached over its OpenAPI; nginx files are changed by an agent deployed on the target host

<p>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white&labelColor=1f2937" alt="Go 1.25+"></a>
  <a href="https://react.dev/"><img src="https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=white&labelColor=1f2937" alt="React 19"></a>
  <a href="https://www.sqlite.org/"><img src="https://img.shields.io/badge/SQLite-single%20file-003B57?logo=sqlite&logoColor=white&labelColor=1f2937" alt="SQLite"></a>
  <img src="https://img.shields.io/badge/Agent-Linux-0ea5e9?labelColor=1f2937" alt="Agent Linux">
  <img src="https://img.shields.io/badge/auth-none-059669?labelColor=1f2937" alt="No login">
</p>

<p>
  <b><a href="#project-preview">Preview</a></b> ·
  <a href="#what-it-does">What it does</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#stack">Stack</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#deployment">Deployment</a> ·
  <a href="#security-boundary">Security</a> ·
  <a href="#api-summary">API</a> ·
  <a href="#faq">FAQ</a> ·
  <a href="#repository-layout">Layout</a> ·
  <a href="#documentation">Docs</a>
</p>

</div>

---

The server uses a pure-Go SQLite driver — **no CGO, no GCC, no external database**. The console is React 19 + TanStack Start, built by Nitro into `.output` and reverse-proxied by nginx. The agent is an independent Go module shipped as a single binary to nginx hosts.

## Project preview

### Overview

Six key metrics for environments, agents, nginx targets, 24-hour batches, success rate and unrecovered comments, plus a 14-day operation trend, batch status distribution, recent operations and recent audit entries.

![Overview page](.github/images/ns-home.png)

### Instances

Load every service and instance for an environment; search, filter, select, select the current page, and run batch online/offline. Progress is streamed with SSE and failed items can be retried.

![Instance Management Page](.github/images/ns-instances.png)

### Environments and nginx targets

Environments store the Nacos version, address, namespace, group, cluster, credentials, concurrency and one or more default nginx targets. nginx targets store the agent, configuration paths, enabled state and remark; the agent handles the nginx binary and backup location automatically, with probe, scan, comment/restore and backup restore support.

![Environment Configuration Page](.github/images/ns-environments.png)

![Nginx Configuration Page](.github/images/ns-nginx.png)

## What it does

### Core capabilities

| Area | Highlights |
| --- | --- |
| Environments | Nacos 1.x / 2.x / 3.x add, edit, copy, delete, enable/disable and connectivity test |
| Instance loading | Concurrent service and instance loading, empty services skipped, pagination, health/state/weight/metadata; 30-second auto-refresh with a persisted toggle, paused while action/export dialogs are open or the tab is hidden |
| Batch actions | Multi-select across services, select the current page, attribute preservation per Nacos version, skip already-targeted instances, environment-level log checks after batches; offline buffers then confirms log silence for N consecutive rounds, retry failures; different instances in one environment can run concurrently, while a conflicting instance is skipped with an explanation |
| Instance batch plan | Available when the environment server URL is non-empty; clicking Configure Batches runs a silent connection check, opens the grouping dialog on success and only shows an error on failure; drag groups to change batch order, hold an address card to drag it to another batch (except the right-side dropdown) and clear/remove batch plans; clicking an instance selects its whole group, each service handles one complete group at a time, and batches advance from group 1 to the next in order; hovering a batch badge shows available, pending online, completed or locked state; when the current batch has come back online externally, loading instances or creating a batch automatically restores progress and writes an audit entry (skipped while a batch operation or Spug release monitor is active); an Adjust batches button between the environment selector and auto-refresh control is enabled only when the environment has a batch plan, lists every planned service and supports restoring one, selected, or all services to batch 1 available or manually setting a chosen target batch available; adjustments only change batch progress and write a separate audit entry, and are rejected while a batch operation or Spug release monitor is active; when a batch plan exists, a batch linkage groups section below it bundles planned services; an instance linkage group toggle to the right of Adjust batches is enabled by default when both a plan and linkage groups exist and can switch back to the original selection behavior immediately; when enabled, selecting an instance also selects the current batch of bundled services at the same batch and state, skipping mismatched services with a yellow warning; search and filter changes keep existing selections, and when both a batch plan and linkage groups are configured the table shows only selected rows after checking, temporarily showing matching rows when search or filters change to allow further selection |
| Spug release linkage | Bind an environment to a Spug application and map Nacos services to Spug deploy configurations; selected batches match Spug hosts by instance IP and create a release request containing only that batch's hosts; the default request title appends the last IP octets of instances under the same application configuration, with an independent title per configuration, and commit records show their Spug commit time; multiple releases can be created in one batch across Spug applications, with an independent branch/commit or tag selection per deploy configuration; version lists use an independent 30-second short cache, the dialog provides a refresh-versions action, and creating a release invalidates the involved deploy version caches; releases execute automatically by default (full first, compensation on retry), status and logs are polled, with ANSI colors, normalized progress lines and independently scrolling multi-host log cards; after success the server polls Nacos until this batch's instances are online, then restores and reloads nginx comments; with an instance batch plan the next batch advances automatically; instances still processing an offline operation are blocked with a prompt until it finishes; 3.x/4.x endpoints and capabilities are detected automatically, and configuration, binding, request creation, execution and restore are audited |
| Background tasks | A persistent header entry refreshes running batches every second and shows a count badge; the panel has Batch operations and Release linkage tabs, with release linkage showing the latest 30 records with finished tasks ordered newest first and supporting clearing finished ones; success/skipped/failed summary cards filter the result table |
| Online visitors | A header entry shows the IPs online in the last 60 seconds with their latest page, client and last interaction time; activity time reflects real user interaction while the visible page keeps itself online; the panel refreshes automatically, badges the online count and marks the current visitor as Me |
| nginx orchestration | Offline: comment every nginx target bound to the batch, reload, then call Nacos; if any target fails, roll back and skip Nacos, and if Nacos fails, restore the targets commented in this run; online: call Nacos, immediately restore all bound targets, and instances restored successfully skip log checks |
| Config safety | Backup before change, atomic replacement, `nginx -t`, reload and automatic rollback with verification; the backup is removed after a successful reload and kept only for failed changes |
| Agent management | Registration tokens, heartbeat, online state, version, task records, Linux binary hosting and update push |
| Batch execution | Batches, instance results, nginx changes, source IP, duration, errors and CSV export |
| Audit trail | Instance, environment, nginx, agent and audit management activity with module/result/time filters, details, export and clear; batch details can expand per-instance results, and exports and clears are audited as well |
| UI | Light/dark themes with a consistent sidebar, cards, tables, dialogs, pagination and selects |

### Pages

- **Overview**: six key metrics, a 14-day trend, batch status distribution, recent operations and recent audit entries.
- **Instances**: environment switch with drag-to-reorder, instance table, batch-plan group selection, batch actions and live progress; a closed progress dialog can be reopened from the header background tasks; with Spug linkage configured, a batch can create and auto-execute a release, view its logs and restore state.
- **Environments**: multiple Nacos environments, connectivity tests, instance batch plans, Spug connection, release linkage binding and release monitor polling settings.
- **nginx**: target maintenance, probe, scan, change history, restore by address/backup, test/reload.
- **Agents**: agent list, registration token management, Linux amd64/arm64 binary hosting and batch update push; re-uploading the same architecture replaces its slot, and push selects the matching package per host architecture.
- **Audit trail**: instance, environment, nginx, agent and audit management activity with filters, details, export and clear; exports and clears are audited as well.

## How it works

```mermaid
flowchart LR
  subgraph Browser["Browser"]
    UI["React console"]
  end

  subgraph Server["nacos-switch server"]
    NGINX["nginx<br/>TanStack Start console + reverse proxy"]
    API["Go chi API"]
    ORCH["Batch orchestrator"]
    NACOS["Nacos adapter"]
    AGM["Agent manager"]
    DB[("SQLite")]
  end

  subgraph NginxHost["business nginx host"]
    AGENT["nacos-agent"]
    CONF["nginx config"]
  end

  subgraph NacosCluster["Nacos"]
    NS["OpenAPI"]
  end

  UI -->|"UI / REST / SSE"| NGINX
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

1. The server loads services and instances concurrently for the selected environment and returns them for multi-select.
2. For offline, the server first asks the agents to comment every nginx target bound to the batch and reload; only after all targets succeed does it call Nacos. If any target fails, the already-commented targets are rolled back and the Nacos change is skipped.
3. After an offline batch completes, it enters the offline buffer (10 seconds by default), then checks instance server logs using the environment's interval and maximum attempts:
   - Silent confirmation: every round up to the maximum must have no new writes
   - Reset: any write resets the consecutive count and polling continues
   - Round budget: polling continues until N consecutive silent rounds appear or the total check rounds (maximum attempts multiplied by the configured multiplier, 3 by default) are exhausted
   - Early stop: instances whose log file is missing or whose service agent cannot be found stop immediately and keep that result
   - Result: the result is stored in the batch and streamed to the UI
4. For online, the server calls Nacos and then immediately restores nginx; restored instances complete and skip log checks, and only instances without detected nginx configuration enter log polling. New writes in the current window confirm recovery.
5. Every instance result is stored in the batch record; SSE streams progress and failed items can be retried.
6. An environment can store a fixed instance batch plan: clicking an instance selects its whole group, one service handles one complete group at a time, and batch 1 must be fully online before the next batch; after the last batch, progress returns to batch 1. After a Spug release brings the current batch online, the next batch advances automatically.
   - After batch linkage groups are configured, a linkage group toggle to the right of Adjust batches switches between linked selection and the original selection behavior
   - When enabled, selecting an instance also selects the current batch of bundled services at the same batch and state, skipping mismatched services with a yellow warning
7. A running batch can continue in the background after its progress dialog is closed; the header background tasks refresh every second and report completion. Different instances in the same environment can run concurrently, while an instance already held by another batch is skipped with an explanation in its result.
8. When Spug release linkage is configured:
   - Host matching: selected instances are matched to Spug hosts by IP, and a release request is created with only this batch's `host_ids`
   - Version capabilities: Spug 3.x/4.x endpoints and capabilities are detected automatically
   - Multi-application release: services from multiple Spug applications can be selected together; a menu bar at the top of the dialog switches between application configurations, each selects its own branch/commit or tag and creates a release request
   - Version refresh: version lists use an independent 30-second short cache, the dialog provides a refresh-versions button, and creating a release invalidates the involved deploy version caches
   - Offline guard: selected instances still processing an offline operation cannot open release linkage and show a wait prompt
   - Auto execution: the release executes automatically by default (full first, compensation on retry), and the server polls status and logs
   - Restore and advance: after a successful release the server waits for this batch's instances to come online in Nacos, then restores this batch's nginx comments without bringing Nacos instances online; a successful restore advances a covered batch plan to the next batch
9. The agent stays online through heartbeat and WebSocket; the server can push binary updates.

### Agent protocol at a glance

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/agent/heartbeat` | Direct token auth with machine identity, heartbeat and version |
| `GET` | `/api/agent/ws` | WebSocket for tasks and updates |
| `GET` | `/api/agent/download` | Download an agent binary |
| `GET` | `/download/nacos-agent` | Public download for first deployment |

Authentication header: `X-Agent-Token`; the agent identity is passed as `uuid` in the heartbeat body and WebSocket query parameters. See [docs/agent-protocol.md](docs/agent-protocol.md).

## Stack

| Layer | Choice |
| --- | --- |
| Backend | Go 1.25, chi v5, modernc.org/sqlite, gorilla/websocket |
| Frontend | React 19, TypeScript 5, Vite 7, TanStack Start + Nitro, TanStack Router / Query, Tailwind CSS 4, Radix UI |
| Agent | Go 1.22+, single binary, Linux |
| Storage | Single-file SQLite (WAL, `MaxOpenConns(1)`) |
| Deployment | nginx + TanStack Start (Node 5173) + Go API; optional Docker Compose / systemd |

## Quick start

### 1. Start the server

```bash
cd backend
cp .env.example .env
go run ./cmd/server
```

Defaults: `127.0.0.1:8080`, database `./data/nacos_switch.db`.

- Config file: pass `-env` to select one; otherwise the server loads `.env` from the current directory, `backend/.env` or the executable directory, with existing environment variables taking precedence
- General settings: task timeout, nginx backup retention, audit log retention, CIDR allowlist and agent auto-update accept environment variables, `.env` entries and command-line flags
- Log checks: configured per environment with independent offline and online settings; offline has buffer, interval, maximum attempts and a total-rounds multiplier, while online has interval and maximum attempts
- Consecutive silence: the offline maximum also defines how many consecutive silent rounds are required, and total offline check rounds equal the maximum attempts multiplied by the multiplier (3 by default, at least 2)
- Where to set: configure them when adding or editing an environment under **Environments**; see section 2.3 of [docs/manual.md](docs/manual.md)

### 2. Start the console

```bash
cd frontend
npm install
npm run dev
```

Default `http://127.0.0.1:5173`; `/api`, `/swagger` and `/download` are proxied to the server. Production builds use `npm run build`, which emits `.output` through Nitro; in development, point `VITE_API_BASE_URL` at the backend.

### 3. Deploy the agent

If a hosted binary is already uploaded, the target host can download it without a token:

```bash
curl -fLo nacos-agent "http://<server>/download/nacos-agent?platform=linux&arch=amd64"
chmod +x nacos-agent
```

Or build from source:

```bash
cd agent
go build -trimpath -ldflags "-s -w" -o nacos-agent ./cmd/nacos-agent
```

On Linux:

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

Instance service hosts use the `service` role with log path templates:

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

When one host needs both nginx and log checks, run a single agent with an array role:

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

`role` accepts either a single string or an array of strings; a single-element array is equivalent to a string. `serviceLogs` takes effect only when the role set contains `service`; with nginx-only roles the setting is ignored even if present.

```bash
sudo ./nacos-agent -install
```

`-install` only writes the systemd unit and passes `-config`; the `-role` / `-service-logs` flags on the install command are not persisted. Edit the config file first, then install.

`serviceLogs` maps each service name to one log path; the service name must exactly match the Nacos instance service name. The path supports `*` across directory levels and `**` for explicit multi-level matching, and the latest file wins when several match. The legacy `logPath` setting is replaced by `serviceLogs`.

- Required: `serverUrl` and `token` (`token` is created under **Agents → Agent tokens**)
- nginx binary: auto-detected by the agent from PATH and common paths
- Config files: managed per nginx target in the console
- Machine identity: the agent uses `hostname` (falls back to the system hostname); when running multiple agents on one host, give each instance a distinct `hostname`

### 4. Onboard and verify

1. Open the console and add a Nacos environment under **Environments**, then test it.
2. Confirm the agent is online under **Agents**.
3. Add an nginx target under **nginx** and run **Probe** and **Scan**.
4. Select instances under **Instances** and run online/offline; inspect **Audit trail** for the batch result.

## Deployment

Only two options are supported: **Docker deployment** (recommended) and **Release binary deployment**. See chapter 4 of [docs/manual.md](docs/manual.md) for source builds, systemd and the full nginx setup.

### Option 1: Docker deployment

The image contains the Go backend, nginx and the Nitro SSR frontend, supervised as multiple processes and exposing only port 80. No repository checkout is required:

```bash
docker run -d \
  --name nacos-switch \
  --privileged \
  --restart unless-stopped \
  -p 80:80 \
  -v "$(pwd)/data:/app/data" \
  registry.cn-shenzhen.aliyuncs.com/zyx3721/nacos-switch:latest
```

On startup a `data/` directory is created in the current directory and mounted at `/app/data`:

```bash
data/
├── nacos_switch.db     # SQLite database (created on first start)
├── agents/             # hosted agent binaries (created after upload)
└── logs/               # runtime logs
```

Available environment variables:

| Variable | Default | Description |
| --- | --- | --- |
| `ADDR` | `127.0.0.1:8080` | Backend listen address; keep the default behind the in-container nginx |
| `PORT` | `8080` | Used when `ADDR` is unset |
| `DB_PATH` | `./data/nacos_switch.db` | SQLite path relative to `/app` inside the container |
| `AGENT_TOKEN` | empty | Initial agent registration token; generated and stored in SQLite when empty |
| `TASK_TIMEOUT_SEC` | `60` | Agent task timeout in seconds, range 5-600 |
| `NGINX_BACKUP_KEEP` | `20` | Maximum retained nginx backups for failed/rolled-back changes, range 1-200 |
| `AUDIT_LOG_DAYS` | `180` | Audit log retention in days, range 1-3650 |
| `ACCESS_ALLOWLIST` | empty | Comma-separated CIDR or IP allowlist; empty means unrestricted |
| `AUTO_UPDATE` | `false` | Agent auto-update switch, `true` / `false` |

The credential encryption key is generated on first start and stored in the `app_secret` table; no environment variable is required.

A Compose file is also included for source checkouts:

```bash
cd deploy
cp .env.example .env
docker compose up -d
```

To use a locally built image, `deploy/Dockerfile` requires the repository source:

```bash
git clone https://github.com/zyx3721/nacos-switch.git && cd nacos-switch/deploy
docker build -f Dockerfile -t nacos-switch:latest --build-arg ALPINE_MIRROR=mirrors.aliyun.com ..
```

Then replace the image name at the end of the `docker run` command above with `nacos-switch:latest` and recreate the container.

Service management:

```bash
docker ps --filter name=nacos-switch      # status
docker logs -f nacos-switch               # live logs
docker restart nacos-switch               # restart
docker stop nacos-switch                  # stop
docker stop nacos-switch && docker rm nacos-switch   # stop and remove (data stays in ./data)

# Upgrade: pull the new image and recreate the container with the original docker run command
docker pull registry.cn-shenzhen.aliyuncs.com/zyx3721/nacos-switch:latest
```

**Access**

- Console: `http://your-host/`
- API docs: `http://your-host/swagger/index.html`
- Health check: `http://your-host/api/health`

To terminate domains, HTTPS or multiple sites on the host, change the port mapping away from 80 (for example `-p 80:80` to `-p 8080:80`) and reverse-proxy to the container from the host nginx. See section 3.7 of [docs/manual.md](docs/manual.md) for a complete example.

### Option 2: Release binary deployment

Open [GitHub Releases](https://github.com/zyx3721/nacos-switch/releases), download the archive for your OS and CPU architecture, then verify, extract, configure and start it as follows.

**Which package do I need?**

| Your machine | Download |
| --- | --- |
| Linux x86_64 | `nacos-switch_<version>_linux_amd64.tar.gz` |
| Linux ARM64 (Kunpeng, Phytium, etc.) | `nacos-switch_<version>_linux_arm64.tar.gz` |
| macOS Intel | `nacos-switch_<version>_darwin_amd64.tar.gz` |
| macOS Apple silicon | `nacos-switch_<version>_darwin_arm64.tar.gz` |
| Windows x86_64 | `nacos-switch_<version>_windows_amd64.zip` |
| Windows ARM64 | `nacos-switch_<version>_windows_arm64.zip` |
| Frontend (required on every platform) | `nacos-switch-frontend_<version>.tar.gz` |
| Agent (Linux only, pick the nginx host architecture, from the Agent release) | `nacos-agent_<version>_linux_amd64.tar.gz`, `nacos-agent_<version>_linux_arm64.tar.gz` |
| Checksums | `SHA256SUMS` |

The backend package contains the `nacos-switch` executable, `.env.example` and `README.txt`; the frontend package contains the Nitro SSR `.output` artifacts. The backend binary has no external runtime dependencies; the frontend SSR process requires Node.js on the target host.

The agent binary is **not part of the application release**: it has its own version line and tags (`agent-vX.Y.Z`), and its version does not track the application. Look for the release titled `Agent vX.Y.Z`. You can also skip the download and upload it under **Agents** so the server distributes it to hosts.

**1. Verify the download**

```bash
VERSION=1.0.0
mkdir -p /data/nacos-switch && cd /data/nacos-switch
sha256sum -c SHA256SUMS
```

**2. Extract**

```bash
mkdir -p backend frontend/.output
tar -xzf nacos-switch_${VERSION}_linux_amd64.tar.gz -C backend --strip-components=1
tar -xzf nacos-switch-frontend_${VERSION}.tar.gz -C frontend/.output
```

The resulting layout:

```text
/data/nacos-switch/
├── backend/
│   ├── nacos-switch         # backend binary
│   ├── .env.example
│   └── data/                # created on first start: nacos_switch.db, agents/, logs/
└── frontend/
    └── .output/
        ├── public/          # browser static assets
        └── server/
            └── index.mjs    # Nitro SSR entry
```

**3. Configure and start the backend**

```bash
cd /data/nacos-switch/backend
cp .env.example .env
vim .env
./nacos-switch
```

The backend listens on `127.0.0.1:8080` by default and creates `data/nacos_switch.db` in the working directory.

The backend also accepts command-line flags, which take precedence over environment variables and `.env`; `./nacos-switch -v` prints version information (version, commit, build time) and `./nacos-switch -h` lists all flags:

| Flag | Equivalent environment variable | Description |
| --- | --- | --- |
| `-env` | none | Path to the `.env` config file |
| `-addr` | `ADDR` | Backend listen address |
| `-port` | `PORT` | Backend listen port, used when `-addr` is unset |
| `-db` | `DB_PATH` | SQLite database path |
| `-agent-token` | `AGENT_TOKEN` | Initial agent registration token; generated when empty |
| `-task-timeout` | `TASK_TIMEOUT_SEC` | Agent task timeout in seconds, range 5-600 |
| `-nginx-backup-keep` | `NGINX_BACKUP_KEEP` | Maximum retained nginx backups for failed/rolled-back changes, range 1-200 |
| `-audit-log-days` | `AUDIT_LOG_DAYS` | Audit log retention in days, range 1-3650 |
| `-access-allowlist` | `ACCESS_ALLOWLIST` | Comma-separated CIDR or IP allowlist |
| `-auto-update` | `AUTO_UPDATE` | Agent auto-update switch, e.g. `-auto-update=true` |
| `-v`, `-version` | none | Print version information and exit |

To keep it running, use systemd:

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

**4. Start the frontend SSR**

```bash
cd /data/nacos-switch/frontend
HOST=127.0.0.1 PORT=5173 node .output/server/index.mjs
```

**5. Put nginx in front**

```nginx
server {
    listen 80;
    server_name your-domain.com;
    
    client_max_body_size 500m;

    # static build artifacts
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

The frontend must be served by `node .output/server/index.mjs`; **configuring only `.output/public` as a static root breaks server-rendered pages**. See section 4.5 of [docs/manual.md](docs/manual.md) for HTTPS and 80→443 redirect examples.

**6. Access**

Same as Docker: console at `http://your-domain.com`, API docs at `/swagger/index.html`, health check at `/api/health`.

## Security boundary

The console has **no login**. Anyone who can reach the port can take instances offline and modify nginx configuration. At minimum:

- The Go API binds to `127.0.0.1:8080` by default; nginx serves the console and proxies it on port 80 for the internal network.
- Configure a CIDR allowlist in production with the `ACCESS_ALLOWLIST` environment variable.
- Do not expose it directly to the internet; use a VPN or zero-trust gateway if required.
- Nacos passwords and access tokens are encrypted with AES-256-GCM, with the key stored in the `app_secret` table; agents use registration tokens and a path allowlist.
- Logs never print plaintext credentials; backend logs are English.

## API summary

| Group | Paths |
| --- | --- |
| Health | `GET /api/health` |
| Dashboard | `GET /api/dashboard` |
| Environments | `GET/POST /api/environments`, `GET/PUT/DELETE /api/environments/{id}`, `PUT /api/environments/reorder`, `POST /api/environments/test`, `POST /api/environments/preview-instances`, `POST /{id}/test`, `POST /{id}/copy`, `GET /{id}/batch-plan`, `POST /{id}/batch-plan/reset` (optional `services` resets selected services), `POST /{id}/batch-plan/adjust` (manually adjust target batches), `GET /{id}/instances` |
| nginx targets | `GET/POST /api/nginx-targets`, `GET/PUT/DELETE /{id}`, `POST /{id}/probe`, `POST /{id}/scan`, `GET /{id}/changes`, `POST /{id}/changes/sync`, `POST /{id}/restore`, `POST /{id}/test`, `POST /{id}/reload` |
| Operations | `POST /api/operations`, `GET /api/operations/active`, `GET /api/operations/{id}`, `GET /api/operations/{id}/events` |
| Spug release linkage | `GET/PUT /api/spug/config`, `POST /api/spug/test`, `GET /api/spug/apps`, `GET /api/spug/deploys`, `GET /api/spug/hosts`, `GET /api/spug/deploy-versions`, `POST /api/spug/release/preview`, `POST /api/spug/release`, `GET /api/spug/release/{requestId}`, `GET /api/spug/release/{requestId}/logs`, `POST /api/spug/release/{requestId}/retry`, `GET /api/spug/release/batch/{batchId}`, `GET /api/spug/release/monitors`, `POST /api/spug/release/monitors/clear` |
| Audit | `GET /api/audit`, `POST /api/audit`, `POST /api/audit/clear` |
| Online visitors | `GET /api/visitors`, `POST /api/visitors/heartbeat` |
| Agents | `GET /api/agents` (with live `online` state), `GET/POST /api/agents/binaries`, `DELETE /api/agents/binaries/{id}`, `POST /api/agents/push`, `POST /api/agents/{id}/update` |
| Agent tokens | `GET/POST /api/agent-tokens`, `PUT/DELETE /api/agent-tokens/{id}` |
| Agent channel | `/api/agent/heartbeat`, `/api/agent/ws`, `/api/agent/download` |

Swagger UI: `/swagger/index.html` (OpenAPI JSON: `/swagger/doc.json`). The full interface list is in [docs/manual.md](docs/manual.md).

Spug release preview accepts optional `refreshVersions: true` to bypass the version cache and reload branches and commits; the version list uses an independent 30-second cache, and creating a release clears the version cache for the involved deploy IDs.

Spug release creation accepts optional `deployVersions` (keyed by `deployId`, with `branch`, `commit`, `tag` and `repositoryId`) and `deployNames` (keyed by `deployId` for the request title) so multiple Spug applications or deploy configurations can select versions and titles independently and create separate requests; when omitted, the top-level fields are used for compatibility, and creation is rejected before any request is made if a regular deploy configuration lacks a valid version.

Environment and batch requests accept a `nginxTargetIds` array while remaining compatible with the legacy single `nginxTargetId`; each batch snapshots its target list, so later environment changes do not affect a running batch.

Environment create/update requests accept optional `batchBundles` (for example `[{"name":"广告联动组","services":["ad-server","ad-web"]}]`) to configure batch linkage groups:

- Name: `name` is optional, limited to 64 characters, and non-empty names must be unique; when empty, the UI shows the fallback label `联动组 N`
- Services: only services in the batch plan can be added, each group needs at least 2 services, and a service can belong to only one group
- Response: the instance loading API also returns `batchBundles` for linked selection

An environment is no longer limited to one running batch. The server tracks instance-level claims within each environment; an instance already handled by another batch is skipped with the holding batch and source IP shown in the result message. The background-task entry refreshes every second so batches started by other users appear in the badge and panel promptly.

An environment can store a fixed instance batch plan: offline and online operations must select one complete group, and the server maintains batch progress so a later batch is rejected until the previous batch is fully online. Services without a plan keep the original manual selection. When copying an environment, the batch plan can be copied optionally.

The instances page provides an Adjust batches dialog:

- Availability: the button is enabled only when an environment with a batch plan is selected
- Service list: every planned service is listed and can be selected individually, in multiple selection or with select-all
- Restore batch 1: a single service or selected services can be restored to batch 1 available, writing a Reset batch progress audit entry
- Manual adjustment: selected services can be set to any target batch from 1 to their group count as available, writing a Manual batch progress adjustment audit entry
- Scope: only platform-saved batch progress changes; Nacos instance state, nginx comments, Spug release monitors and running tasks are not changed
- Active protection: the server returns 409 and rejects adjustment while a batch operation or active Spug release monitor exists in the environment

The instances page provides an instance linkage group toggle to the right of Adjust batches:

- Availability: enabled only when an environment is selected and both a batch plan and batch linkage groups are configured; otherwise disabled
- Disabled tooltips: no environment selected shows `请先选择环境`, no batch plan shows `当前环境未配置实例分批计划`, and a batch plan without linkage groups shows `当前环境未配置分批联动组`
- Behavior: when both are configured, linkage is enabled by default and the button reads Disable linkage; clicking immediately switches to Enable linkage and restores the original selection behavior without a dialog; switching environment or refreshing resets it to enabled

An environment can bind a Spug application and map Nacos services to Spug deploy configurations. After a batch is selected, the server applies these rules:

- Host scope: Spug hosts are matched by instance IP and the release request contains only this batch's `host_ids`, so hosts from other batches never appear in the Spug request
- Default title: each application configuration generates its own `<time>-<last IP octet>` title from the instances of its services, editable when switching configurations; octets are deduplicated and sorted, for example `2026-12-17 16:06-1-2`
- Version loading: branches and tags load concurrently per deploy configuration with a per-request timeout of 60 seconds by default (adjustable to 5-300 seconds in Spug connection settings); commit options and the selected field show the Spug commit time; version lists use an independent 30-second short TTL, and creating a release clears the version cache for the involved deploy IDs
- Refresh versions: a light-green transparent button between Close and Create in the dialog footer forces all regular deploy configurations in this preview to reload branches and tags; a failed refresh keeps the current list and reports the reason
- Multi-application versions: when selected services span multiple Spug applications or deploy configurations, a menu bar at the top switches the active application configuration; the middle service list has a fixed height and scrolls internally, while the version mode, branch and commit or tag selector below follows the active configuration; creation validates all configurations before creating any request
- Failure feedback: when loading fails or Spug returns no branches or tags, the dialog shows the service, reason and a reload action instead of leaving an empty dropdown; failed version requests are not cached
- Auto release: the release executes automatically by default; the first run is full and failures can be retried in compensation mode
- Polling and restore: the server polls status and logs at the environment's configured interval; after a successful release it polls Nacos until this batch's instances are online, then restores this batch's nginx comments and reloads, and never brings Nacos instances online by itself
- Batch advancement: when an instance batch plan exists and the release covers the current batch, the next batch advances automatically after a successful restore, when no nginx comment is found, or when no nginx target is configured
- Online wait window: a minimum five-minute window is kept after Spug success; a timeout is marked as an online timeout and nginx comments stay in place; a timeout does not advance batches, and the Adjust batches dialog can manually set a later batch available
- Multiple requests: partial success restores each request separately
- Version adapters: the adapter detects Spug 3.x/4.x automatically; 3.x only supports `all/fail` execution, while 4.x also exposes gray capability, and request fields and status differences are handled inside `backend/internal/spug/`

## Database

| Table | Purpose |
| --- | --- |
| `nacos_env` | Nacos environments, encrypted credentials, instance batch plans and batch progress, batch linkage groups `batch_bundles_json`, Spug release bindings with application grouping, service mappings, instance offline checks and polling settings |
| `environment_nginx_target` | Bindings between an environment and multiple nginx targets |
| `nginx_target` | nginx targets bound to agents |
| `agent` | Agent registration, heartbeat and version |
| `agent_token` | Registration tokens, bound hostname, enabled state and last use |
| `agent_binary` | Hosted agent binaries with Go version, one per platform and architecture |
| `agent_task` | Agent tasks and results |
| `operation` / `operation_item` | Batches, instance results and per-target nginx results |
| `operation_nginx_target` | nginx target snapshot captured when the batch is created |
| `nginx_change` | nginx comment/restore records |
| `audit_log` | Configuration and operation audit with module, action, target, detail, result and linked batch |
| `app_secret` | Credential encryption key generated and persisted on first start |
| `spug_config` | Spug URL, username, encrypted password, version policy and enabled state |
| `spug_release_link` | Links between Nacos environments/batches and Spug release requests, hosts, versions and status |
| `spug_release_monitor` | Auto-execution monitoring with instance addresses, nginx targets, release/restore state and polling deadline |

## FAQ

### Why must nginx operations go through an agent?

The nginx configuration lives on the target host, which the server cannot read or write. The agent only executes fixed tasks and owns backup, rollback, `nginx -t` and reload.

### nginx did not change after an offline action

Run **nginx → Scan** and confirm the address matches. If it does not, the result is `not_found` and nginx is skipped. Loopback addresses fall back to `127.0.0.1:<port>`.

### A temporary instance comes back after being offline

Temporary instances are kept alive by client heartbeats. Combine the action with your release process; the UI marks temporary instances.

## Repository layout

```text
nacos-switch/
├── .github/workflows/             GitHub Actions: application and agent releases
├── backend/                       Go server
│   ├── cmd/server/                Entry point
│   ├── config/                    Environment and .env loading
│   ├── internal/
│   │   ├── buildinfo/             Build-time version info
│   │   ├── domain/                Models
│   │   ├── repository/            schema.go, store.go and domain queries
│   │   ├── nacos/                 1.x / 2.x / 3.x adapter
│   │   ├── spug/                  Spug 3.x / 4.x client, authentication and capability detection
│   │   ├── security/              AES-GCM
│   │   └── service/               Instance loading, multi-target nginx fan-out, agent hub, SSE, Spug matching
│   ├── data/                      SQLite database and logs (runtime)
│   ├── docs/                      Generated Swagger/OpenAPI artifacts
│   ├── router/                    app.go, response.go, spug.go and domain handlers
│   │   └── swagger/               OpenAPI annotations, models and Swagger UI
│   └── .env.example               Environment template
├── agent/                          General agent for nginx or instance hosts
│   ├── README.md                   Chinese README
│   ├── README.en.md                English README
│   ├── cmd/nacos-agent/            Entry point: flags, run modes and version marker
│   └── internal/
│       ├── api/                    HTTP client
│       ├── config/                 Local config and version
│       ├── identity/               Machine identity and local UUID fallback
│       ├── logcheck/               Log path resolution and activity checks
│       ├── logging/                Log rotation
│       ├── service/                systemd service install/uninstall
│       ├── nginx/                  Parse, comment, restore, test/reload
│       ├── update/                 Self-update
│       └── wshb/                   WebSocket and reconnect
├── frontend/                      React console
│   ├── src/
│   │   ├── routes/                File routes and root document
│   │   ├── pages/                 Six page components
│   │   ├── components/            Layout, status, dialogs, background tasks, online visitors, batch plans and linkage groups, Spug settings and release linkage, nginx actions, agent panels and base UI
│   │   ├── lib/                   API, SSE, batch selection, instance list, utilities
│   │   ├── router.tsx             getRouter entry
│   │   ├── routeTree.gen.ts       Generated route tree
│   │   ├── server.ts              TanStack Start server entry
│   │   ├── start.ts               Application start instance
│   │   └── styles.css             Theme and component styles
│   ├── .env.example               Development proxy target
│   └── package.json
├── deploy/                        Dockerfile, nginx, supervisor, compose
├── docs/                          Full manual, agent protocol
└── scripts/                       Frontend and backend running scripts, upgrade scripts
```

## Local verification

```bash
# Backend
cd backend && go build ./... && go vet ./... && go test ./...

# Frontend
cd frontend && npm run type-check && npm run lint && npm run build

# Agent
cd agent && go build ./... && go vet ./... && go test ./...
```

## Documentation

| Document | Content |
| --- | --- |
| [docs/manual.md](docs/manual.md) | Full manual: local development, Docker and production deployment, usage, complete API list, database and agent protocol, troubleshooting |
| [docs/agent-protocol.md](docs/agent-protocol.md) | Agent registration, heartbeat, WebSocket messages, task types and update flow |
| [docs/nginx-config-cases.md](docs/nginx-config-cases.md) | nginx configuration linkage cases: how location and upstream structures are commented and restored |
| [agent/README.md](agent/README.md) ([English](agent/README.en.md)) | Agent build, configuration, run, service installation, task protocol, upgrade and rollback |
| [README.md](README.md) | Chinese README (aligned with this document) |

## Release history

The project has **two independent version lines**: the application (backend + frontend + image) uses `vX.Y.Z`, the agent uses `agent-vX.Y.Z`.

### Application

| Version | Date | Notes |
| --- | --- | --- |
| [v1.0.0](verchanglog/v1.0.0.md) | 2026-12-04 | First stable release: environment and instance management, batch online/offline, nginx coupling, agent hosting and audit logs |
| [v1.0.1](verchanglog/v1.0.1.md) | 2026-12-04 | Fixes: clipboard works over HTTP; agent binary upload auto-archives by detected architecture |
| [v1.0.2](verchanglog/v1.0.2.md) | 2026-12-04 | Fix: agent identity uses hostname, resolving connection flapping with multiple agents on one host |
| [v1.0.3](verchanglog/v1.0.3.md) | 2026-12-04 | Fix: repeated agent binary uploads for the same architecture replace one slot; duplicate hosted packages are merged on startup |
| [v1.0.4](verchanglog/v1.0.4.md) | 2026-12-04 | Improvement: agent update push is platform-level with per-host architecture package selection; hosts without a matching package are skipped individually |
| [v1.0.5](verchanglog/v1.0.5.md) | 2026-12-09 | Enhancement: offline batches wait a configurable delay and verify the instance state before finishing, with verification results shown in the progress dialog |
| [v1.0.6](verchanglog/v1.0.6.md) | 2026-12-09 | Enhancement: online batches wait and verify the instance state before nginx is restored, using a separate configurable delay |
| [v1.1.0](verchanglog/v1.1.0.md) | 2026-12-09 | Feature: an environment can bind multiple nginx targets; one batch updates all of them with per-target results and failure compensation |
| [v1.2.0](verchanglog/v1.2.0.md) | 2026-12-10 | Feature: online/offline now checks instance service logs with environment-level timing; the agent becomes generic nacos-agent with nginx / service roles and log checks |
| [v1.2.1](verchanglog/v1.2.1.md) | 2026-12-10 | Fix: agent role label unified to service, matching the configuration value |
| [v1.2.2](verchanglog/v1.2.2.md) | 2026-12-10 | Enhancement: offline uses a rolling consecutive-silence window; online/offline log-check settings are independent |
| [v1.2.3](verchanglog/v1.2.3.md) | 2026-12-10 | Enhancement: offline total-rounds multiplier setting; the environment dialog uses a two-row, two-column layout |
| [v1.2.4](verchanglog/v1.2.4.md) | 2026-12-10 | Fix: instances with a missing log file or service agent stop polling immediately |
| [v1.2.5](verchanglog/v1.2.5.md) | 2026-12-10 | Enhancement: agent log config binds service names to paths, with wildcard paths and heartbeat compatibility |
| [v1.2.6](verchanglog/v1.2.6.md) | 2026-12-10 | Enhancement: instance health wording unified as abnormal; nginx actions gain copy and enable/disable |
| [v1.2.7](verchanglog/v1.2.7.md) | 2026-12-11 | Feature: agent multi-role deployment lets one host serve nginx and service with a single instance; role-column log tooltip layout improved |
| [v1.2.8](verchanglog/v1.2.8.md) | 2026-12-11 | Enhancement: management tables support natural column sorting; the environment dropdown supports drag-to-reorder with persistence |
| [v1.2.9](verchanglog/v1.2.9.md) | 2026-12-11 | UI: the agent task dialog keeps a fixed layout with an internally scrolling task list; the type dropdown is height-limited with a visible scrollbar |
| [v1.2.10](verchanglog/v1.2.10.md) | 2026-12-14 | Enhancement: exports across four modules and audit-log clearing are recorded in the audit trail, with an audit-log module filter |
| [v1.3.0](verchanglog/v1.3.0.md) | 2026-12-14 | Feature: header background tasks and global progress dialog, instance-level concurrency with automatic conflict skipping, progress-card filtering and dialog layout improvements |
| [v1.4.0](verchanglog/v1.4.0.md) | 2026-12-15 | Feature: fixed batch plans and strict ordering for multiple instances of one service, drag groups and addresses, copy/clear batch plans; batch-plan audit, table truncation and unified tooltips |
| [v2.0.0](verchanglog/v2.0.0.md) | 2026-12-16 | Major feature: complete Spug release linkage loop (multi-app binding, host matching, automatic execution, status/log monitoring, automatic nginx restore, background tasks and clearing); nginx change scan reconciliation |
| [v2.1.0](verchanglog/v2.1.0.md) | 2026-12-16 | Enhancement: wait for Nacos online and auto-advance batches after Spug release; ANSI log colors and progress-line normalization; 30s instance auto-refresh; log and progress UI refinements |
| [v2.1.1](verchanglog/v2.1.1.md) | 2026-12-16 | Fixes: order finished release linkage tasks newest first; block release linkage while selected instances or batches are still processing an offline operation with a wait prompt |
| [v2.1.2](verchanglog/v2.1.2.md) | 2026-12-17 | UI: audit logs now use pink and Spug releases use cyan, giving all six audit modules distinct badge colors; dashboard module accents updated |
| [v2.2.0](verchanglog/v2.2.0.md) | 2026-12-17 | Enhancement: Spug commit options show commit time; release request titles append instance IP octets by default; version lists load concurrently with a request timeout of 60 seconds by default (configurable in Spug settings); failures show the reason with a reload action; fixed commit time overlapping selected text |
| [v2.2.1](verchanglog/v2.2.1.md) | 2026-12-20 | Feature: a header online-visitors entry shows IPs, pages and clients active in the last 60 seconds with an online-count badge and auto refresh; fixes tooltip whitespace on long paths, visitor-card positioning and dark-mode colors |
| [v2.2.2](verchanglog/v2.2.2.md) | 2026-12-21 | Behavior change: visitor activity time now tracks real user interaction while online state is kept by visible-page keepalive heartbeats, so automatic polling no longer refreshes it to "just now"; the panel clarifies online versus last-interaction time |
| [v2.2.3](verchanglog/v2.2.3.md) | 2026-12-21 | Fixes: automatically reconcile batch-plan pending-online state with audit and page notice; the online visitors panel updates relative time every second while open without extra polling |
| [v2.2.4](verchanglog/v2.2.4.md) | 2026-12-21 | Fixes: decrypt credentials for batch state write-back and Spug online-wait polling; stop normal in-platform offline/online flows from triggering auto-reconcile; wait for Nacos target state (10s polling) before advancing batches; add a batch plan and Spug state relationship guide |
| [v2.2.5](verchanglog/v2.2.5.md) | 2026-12-21 | Fixes: split Spug release linkage nginx restore states, replacing "comments kept" with "comment not found", "nginx not configured" and "restore not run", with legacy record compatibility |
| [v2.2.6](verchanglog/v2.2.6.md) | 2026-12-28 | Feature: the instances page lists non-initial services and restores one, selected, or all to initial batch progress; add batch plan progress summary API and per-service reset support |
| [v2.2.7](verchanglog/v2.2.7.md) | 2026-12-30 | Feature and enhancement: manually adjust instance batch progress (multiple services to a target batch, restore batch 1 and audit); Spug version lists use an independent 30-second short cache, the release linkage dialog adds Refresh commits / Refresh tags, and creating a release clears the deploy version cache |
| [v2.3.0](verchanglog/v2.3.0.md) | 2026-12-30 | Features: Spug multi-application batch release with independent versions and titles creating separate requests; batch linkage groups, custom group names and an instance linkage toggle; selections retained across searches, selected-only table view, action area and online/offline dialog interaction improvements; project preview screenshots updated |

### Agent

| Version | Date | Notes |
| --- | --- | --- |
| [agent-v1.0.0](verchanglog/agent-v1.0.0.md) | 2026-12-04 | First stable release: registration and heartbeat, WebSocket tasks, nginx parsing and restore, self-update and service installation |
| [agent-v1.0.1](verchanglog/agent-v1.0.1.md) | 2026-12-04 | Release artifact change: Linux amd64/arm64 only; runtime behavior unchanged from v1.0.0 |
| [agent-v1.0.2](verchanglog/agent-v1.0.2.md) | 2026-12-04 | Fix: identity uses hostname, resolving connection flapping with multiple agents on one host |
| [agent-v1.2.0](verchanglog/agent-v1.2.0.md) | 2026-12-10 | Feature: renamed to nacos-agent with nginx / service roles, log checks and legacy service migration |
| [agent-v1.2.5](verchanglog/agent-v1.2.5.md) | 2026-12-10 | Enhancement: service agent binds service names to log paths, with exact lookup and logPaths heartbeat compatibility |
| [agent-v1.2.7](verchanglog/agent-v1.2.7.md) | 2026-12-11 | Enhancement: agent `role` accepts a string or array; one instance can serve nginx and service; heartbeat adds `roles` |

Both artifact sets and release notes live under [GitHub Releases](https://github.com/zyx3721/nacos-switch/releases), distinguished by tag prefix.

## Acknowledgements

Thanks to these open-source projects and communities:

- [go-chi/chi](https://github.com/go-chi/chi) — lightweight, fast Go HTTP router
- [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) — pure-Go SQLite driver
- [gorilla/websocket](https://github.com/gorilla/websocket) — WebSocket client and server
- [swaggo/swag](https://github.com/swaggo/swag) — Swagger documentation generator
- [TanStack](https://tanstack.com/) — Router / Query / Start frontend suite
- [Tailwind CSS](https://tailwindcss.com/) — utility-first CSS framework
- [Radix UI](https://www.radix-ui.com/) — unstyled, accessible component primitives

## License

Released under the [MIT License](LICENSE). You may use, copy, modify, merge, publish, distribute, sublicense and sell copies, provided the copyright and permission notices are retained in all copies or substantial portions.

## Contact

- **Email**: 416685476@qq.com
- **GitHub Issues**: [zyx3721/nacos-switch/issues](https://github.com/zyx3721/nacos-switch/issues)
- **Project homepage**: [github.com/zyx3721/nacos-switch](https://github.com/zyx3721/nacos-switch)

---

**⭐ If this project helps you, please consider giving it a Star!**