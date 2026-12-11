<div align="center">

<h1>Nacos Switch Agent</h1>

<p><b>Standalone nginx operations agent</b> — executes fixed server tasks, comments/restores nginx configuration, runs test/reload and supports self-update</p>

<p><a href="README.md">简体中文</a> · <b>English</b></p>

A standalone Go agent deployed on nginx hosts. It connects to the server over heartbeat and WebSocket, executes only fixed nginx configuration tasks and never runs arbitrary shell commands. The protocol is defined in [`docs/agent-protocol.md`](../docs/agent-protocol.md).

See section 4.3 of the [full manual](../docs/manual.md) for deployment; this document covers building, configuring and operating the agent itself.

<p>
  <a href="../LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue?labelColor=1f2937" alt="MIT License"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white&labelColor=1f2937" alt="Go 1.22+"></a>
  <img src="https://img.shields.io/badge/Agent-Linux-0ea5e9?labelColor=1f2937" alt="Agent Linux">
</p>

<p>
  <b><a href="#repository-layout">Layout</a></b> ·
  <b><a href="#requirements">Requirements</a></b> ·
  <b><a href="#build">Build</a></b> ·
  <b><a href="#configuration">Configuration</a></b> ·
  <b><a href="#run">Run</a></b> ·
  <b><a href="#install-as-a-service">Service</a></b> ·
  <b><a href="#tasks-and-protocol">Tasks</a></b> ·
  <b><a href="#upgrade-and-rollback">Upgrade</a></b> ·
  <b><a href="#troubleshooting">Troubleshooting</a></b>
</p>

</div>

---

**Agent boundaries:**

- **Fixed tasks only** — `probe`, `scan`, `disable`, `enable`, `list_changes`, `restore_backup`, `test`, `reload`, `update`
- **No arbitrary shell** — structured payloads only, never command strings
- **Backup before change** — backups are removed after a successful `nginx -t` and reload, retained on failure for investigation and rollback
- **No external runtime dependencies** — one static binary, only `github.com/gorilla/websocket`

## Repository layout

```text
agent/
├── config.example.json             Example configuration (secrets empty)
├── go.mod                          Go module; version follows go.mod
├── README.md                       Chinese README
├── README.en.md                    English README
├── cmd/nacos-agent/
│   ├── main.go                     CLI entry, heartbeat and task dispatch
│   └── version_marker.go           Version marker scanned by the server on upload
└── internal/
    ├── api/                        Server HTTP client
    ├── config/                     Local config, defaults and version
    ├── identity/                   machine-id and local UUID fallback
    ├── logging/                    Size-based rotating file logger
    ├── nginx/                      Parse, comment, restore, test/reload
    ├── service/                    systemd install and uninstall
    ├── update/                     Download, verify, replace and restart
    └── wshb/                       WebSocket connection, reconnect and replies
```

## Requirements

| Item | Requirement |
|:--|:--|
| OS | Linux (amd64 / arm64); service installation uses systemd |
| Build environment | Go 1.22 or newer, per the `go` directive in `agent/go.mod` |
| nginx | `nginx` installed, or discoverable in PATH and common locations |
| Permissions | Read/write access to target configuration files; `nginx -t` and `nginx -s reload` must work |

The agent does not access a database or Nacos; it only talks to the server over WebSocket/HTTP.

## Build

Go 1.22 or newer is required. These three commands are the verification baseline for this directory:

```bash
cd agent
go build ./...
go vet ./...
go test ./...
```

Cross-compilation:

```bash
# Linux amd64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/nacos-agent-linux-amd64 ./cmd/nacos-agent

# Linux arm64
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/nacos-agent-linux-arm64 ./cmd/nacos-agent
```

`-trimpath` removes build-host paths; `-ldflags "-s -w"` removes symbols and debug information, usually shrinking the binary by another 20-30%. The trade-off is that dlv and gdb cannot debug it directly; build an unstripped copy when production debugging is needed.

Injecting the version:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -X nacos-switch-agent/internal/config.Version=1.0.0" \
  -o dist/nacos-agent-linux-amd64 ./cmd/nacos-agent
```

**Always build the package `./cmd/nacos-agent`**: `version_marker.go` in that directory embeds `nacos-agent-version:X.Y.Z`, which the server scans to identify uploaded versions. Building only `main.go` still runs, but the artifact has no marker, so the version must be entered manually on upload.

Keep three version locations in sync for a release:

| Location | Variable |
|:--|:--|
| `internal/config/config.go` | `Version` (runtime `-version` and heartbeat) |
| `cmd/nacos-agent/version_marker.go` | `embeddedVersion` (server upload detection) |
| Build command | `-ldflags -X nacos-switch-agent/internal/config.Version=...` |

## Configuration

Load order: **command-line flags > environment variables > JSON config file > defaults**.

Config file lookup order:

1. The path given by `-config` (must exist)
2. The path in `NS_CONFIG_FILE` (must exist)
3. `config.json` next to the executable
4. `/etc/nacos-agent/config.json`

The JSON file is parsed strictly: unknown fields or trailing content make startup fail.

### Environment variables

| Field | Environment variable | Description |
|:--|:--|:--|
| `serverUrl` | `NS_SERVER_URL` | Server URL; must be an absolute http/https URL |
| `token` | `NS_AGENT_TOKEN` | Agent registration token, sent as `X-Agent-Token` |
| `hostname` | `NS_HOSTNAME` | Reported hostname; empty uses the system hostname |
| `role` | `NS_ROLE` | Agent role: `nginx` (default), `service`, or an array such as `["nginx","service"]` |
| `serviceLogs` | `NS_SERVICE_LOGS` | JSON object mapping service names to one log path; only used when the role set contains `service` |
| `heartbeatSec` | none | Heartbeat interval in seconds; 0 uses 30, negative values fail startup |
| `logFile` | `NS_LOG_FILE` | Log path; empty writes `agent.log` next to the executable |
| `logMaxMb` | `NS_LOG_MAX_MB` | Max log file size in MB; 0 uses 10, negative values fail startup |
| `logBackups` | `NS_LOG_BACKUPS` | Retained history files; 0 keeps no history, negative values fail startup |

Service name: `-name` / `NS_SERVICE_NAME` (default `nacos-agent`), `-displayname` / `NS_DISPLAY_NAME` (default `Nacos Switch Agent`).

### Example configuration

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

Instance service host example:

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

Both nginx and log checks on one host:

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

`role` accepts a single string or an array of strings; a single-element array is equivalent to a string. `serviceLogs` maps each service name to one log path; the service name must exactly match the Nacos instance service name. The path supports `*` across directory levels and `**` for explicit multi-level matching, and the latest file wins when several match. The legacy `logPath` setting is replaced by `serviceLogs`; with nginx-only roles the setting is ignored even if present.

`serverUrl` and `token` are required (`token` is created under **Agents → Agent tokens**). The machine identity is read from `/etc/machine-id`; when missing, a `.agent-id` file is generated next to the executable.

### Command-line flags

| Flag | Environment variable | Description |
|:--|:--|:--|
| `-config` | `NS_CONFIG_FILE` | Config file path |
| `-server` | `NS_SERVER_URL` | Server URL |
| `-token` | `NS_AGENT_TOKEN` | Registration token |
| `-hostname` | `NS_HOSTNAME` | Reported hostname |
| `-role` | `NS_ROLE` | Agent role: one role, comma-separated values, or a JSON array such as `nginx,service` |
| `-service-logs` | `NS_SERVICE_LOGS` | JSON object mapping service names to log paths |
| `-log` | `NS_LOG_FILE` | Log file path |
| `-log-max-mb` | `NS_LOG_MAX_MB` | Max log file size (MB) |
| `-log-backups` | `NS_LOG_BACKUPS` | Retained history files |
| `-name` | `NS_SERVICE_NAME` | systemd service name |
| `-displayname` | `NS_DISPLAY_NAME` | Service display name |
| `-install` | none | Install and start the systemd service |
| `-uninstall` | none | Stop and remove the systemd service |
| `-service` | none | Service mode; do not write logs to stdout |
| `-v`, `-version` | none | Print version information and exit |

## Run

```bash
# Local development: point at the config file in the current directory
./nacos-agent -config ./config.json

# Print the version
./nacos-agent -version
```

`go run` places the temporary executable in the system temp directory, so the default “config.json next to the executable” lookup does not apply; use `-config` or `NS_CONFIG_FILE` during development.

For long-running deployments, install it as a systemd service.

## Install as a service

```bash
sudo mkdir -p /etc/nacos-agent
sudo cp config.example.json /etc/nacos-agent/config.json
sudo vi /etc/nacos-agent/config.json

sudo ./nacos-agent -install -config /etc/nacos-agent/config.json
sudo systemctl status nacos-agent
```

`-install` writes `/etc/systemd/system/nacos-agent.service`:

- `ExecStart` contains the absolute path of the installed binary plus `-config`
- `StandardOutput` and `StandardError` are `null`; the agent writes `agent.log` itself
- `SyslogIdentifier=nacos-agent`
- `Restart=always`, `RestartSec=10`

`-install` does not persist `-role` / `-service-logs` into the config file or the systemd unit; edit the config file before installing.

Keep the binary path stable. If you move or rename it after installation, run `-uninstall` and install again. For a custom service name use `-name`, and pass the same `-name` when uninstalling:

```bash
sudo ./nacos-agent -install -name nacos-agent-test
sudo ./nacos-agent -uninstall -name nacos-agent-test
```

`-uninstall` only stops the service and removes the unit; configuration and logs are kept.

## Logs

- Default path: `agent.log` next to the executable
- Override with `logFile` / `NS_LOG_FILE` / `-log`
- When a file exceeds `logMaxMb` (default 10 MB) it rotates and keeps `logBackups` history files (default 2, so 3 files total)
- Foreground mode writes to stdout and the file; `-service` or systemd service mode does not write stdout

## Tasks and protocol

### Heartbeat

```http
POST /api/agent/heartbeat
X-Agent-Token: <token>
```

The body carries `uuid`, `hostname`, `platform`, `arch`, `version`, `role`, `roles`, `serviceLogs` and the compatibility `logPaths` field. `roles` is the complete role set and `role` is the primary role kept for older servers. The server creates or refreshes the agent record by `uuid`; a successful heartbeat is required before the WebSocket handshake.

### WebSocket

```text
GET /api/agent/ws?uuid=<uuid>&hostname=<hostname>
X-Agent-Token: <token>
```

Server task:

```json
{
  "type": "task",
  "taskId": "task-key",
  "taskType": "disable",
  "payload": {},
  "timeoutSec": 60
}
```

Agent reply:

```json
{"type":"task_result","taskId":"task-key","ok":true,"result":{},"error":""}
```

After a disconnect the agent reconnects with exponential backoff, capped at 30 seconds.

### Task types

| taskType | Payload | Result |
|:--|:--|:--|
| `probe` | `confPath` | File read/write, nginx version, `nginx -t` result |
| `scan` | `confPath` | locations, upstream servers, comment markers |
| `disable` | `confPath`, `address`, `backupKeep` | `changed`, `matched`, `message`; `backupFile` is empty on success |
| `enable` | same as above | same as above |
| `list_changes` | `confPath` | Current comment markers |
| `restore_backup` | `confPath`, `backupFile` | `changed`, `message` |
| `test` | none | `nginx -t` output |
| `reload` | none | `nginx -s reload` output |
| `update` | `version`, `sha256`, `downloadUrl` | `version`, `sha256`, `message` |
| `log_check` | `items[]{serviceName,windowSec}` | `items[]{serviceName,path,exists,readable,size,mtimeUnix,nowUnix,active,matched,error}` |

`confPath` accepts multiple absolute paths and `*` wildcards; the agent resolves symlinks and processes regular files only. Tasks touching the same configuration file are serialized with an in-process mutex and a lock file.

After a successful `disable` / `enable`, the backup created by that task is deleted; failed or rolled-back changes retain it. `backupKeep` limits retained backups per configuration file for failure cases.

## Self-update

When a heartbeat detects a newer version, or an administrator pushes an update under **Agents**, the server sends an `update` task over WebSocket:

1. Download the new binary to `<binary>.new`
2. Verify SHA-256
3. Back up the current binary as `<binary>.bak`
4. Replace the binary and start the new process
5. The new version heartbeats again and reports its version

If any step fails, the old binary is retained; a SHA-256 mismatch removes `.new`.

## Upgrade and rollback

### Upgrade

1. Upload the new binary by architecture under **Agents → Agent update** (`linux/amd64`, `linux/arm64`)
2. Click **Update** for one agent, or push to all hosts / specified IPs / CIDR / IP ranges
3. With global `AUTO_UPDATE` or per-agent auto-update enabled, heartbeats trigger the update when a newer version exists
4. The server picks the latest binary for the reported architecture and skips agents already at that version

### Rollback

If the new version fails to start or behaves incorrectly:

```bash
sudo systemctl stop nacos-agent
sudo mv /path/to/nacos-agent.bak /path/to/nacos-agent
sudo systemctl start nacos-agent
sudo systemctl status nacos-agent
```

The agent reports the old version again on its next heartbeat.

## Troubleshooting

| Symptom | Check |
|:--|:--|
| Startup says the server URL is missing | Check `serverUrl`, `NS_SERVER_URL` or `-server` |
| Startup says the registration token is missing | Check `token`, `NS_AGENT_TOKEN` or `-token`; the token must be enabled under **Agent tokens** |
| Heartbeat/WebSocket 401 | Token disabled or deleted; hostname binding mismatch |
| Agent stays offline | Check server URL, network, firewall and `systemctl status nacos-agent` |
| nginx executable not found | Add nginx to PATH or install it in a common location such as `/usr/sbin/nginx` or `/usr/local/nginx/sbin/nginx` |
| Configuration file is not readable/writable | Check file permissions and the runtime user |
| No configuration files matched | Ensure `confPath` uses absolute paths and the wildcard matches real files |
| Configuration file is being modified by another task | Another task is running, or a stale lock remains; after confirming no task is active, remove `<file>.nacos-switch.lock` |
| `nginx -t` failed | Read the returned output; ensure the target file is included by the main config |
| reload failed | Ensure the agent may signal the nginx master and the pid path is correct |
| Update failed | Check the task error; ensure the server has a binary for the platform/architecture, the SHA-256 and the version |
| Log file unavailable | Check permissions on the `logFile` directory; the agent falls back to stdout |

## Related documents

- [Full manual](../docs/manual.md): local development, Docker and production deployment, usage, API, database and troubleshooting
- [Agent protocol](../docs/agent-protocol.md): heartbeat, WebSocket messages, task types and update flow
- [Project README](../README.md): platform overview
- [中文 README](README.md)

## Known limitations and risks

- Runs on Linux with systemd only
- Only fixed task types are accepted; adding a server-side task requires upgrading the agent
- Multi-file changes are backed up per file; a failed `nginx -t`/reload rolls back modified files, but there is no cross-file transaction
- Self-update requires the server to be online, WebSocket connectivity and SHA-256 verification; rollback is a manual `.bak` restore
- The agent depends on the local nginx binary and configuration file permissions; containers or non-standard paths must remain discoverable