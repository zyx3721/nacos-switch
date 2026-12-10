# nacos-switch Agent agent-v1.2.0 版本更新日志

**发布日期**: 2026-12-10  
**提交数量**: 3 次提交  
**版本类型**: 功能新增版本（Agent 改名，协议向后兼容）

---

## 📋 版本概述

本版本将 nginx 专用 Agent 改造为通用 `nacos-agent`：新增 `nginx` / `service` 角色，`service` 角色按实例服务名检查日志文件，配合服务端完成上下线后的日志静默与恢复写入验证。`nginx` 角色保持原有 nginx 探测、注释、恢复、test/reload 行为不变。Agent 二进制、服务名、显示名、默认配置目录与版本标记同步改名，并兼容旧 `nacos-nginx-agent` 服务迁移。

---

## ✨ 新增特性

- Agent 改名为 `nacos-agent`：命令目录、二进制、systemd 服务名、显示名、默认配置目录 `/etc/nacos-agent` 与版本标记同步调整
- 新增 `-role nginx|service`（默认 `nginx`），控制台角色列将 `service` 显示为 `server`
- 新增 `-log-path`，可重复传入，支持逗号或换行分隔；配置文件 `logPath` 同时支持字符串与字符串数组
- 日志路径支持 `*` 跨级匹配与 `**` 显式多级，Agent 按实例服务名筛选路径中包含服务名的文件
- 新增服务名归属规则：L3 路径段完全等于服务名、L2 服务名加版本号、L1 服务名前缀、L0 任意包含；同文件按等级最高、服务名最长归属，解决 `sunerp-wecom` 与 `sunerp-wecom-gateway` 前缀重叠
- 心跳新增 `role`、`logPaths`、`ips`，服务端按实例 IP 查找在线的 `service` Agent
- 新增 `log_check` 任务，批量检查多个服务并返回实际路径、文件状态、mtime 与活跃标记
- 日志检查只对文件执行 `stat` 与可读性检查，不读取日志内容
- `-install` 检测到旧 `nacos-nginx-agent` 服务时，自动停止、禁用并移除旧单元后安装新服务
- 配置路径兼容旧 `/etc/nacos-nginx-agent/config.json`，新路径不存在时自动回退
- `nginx` 角色不执行 `log_check`，`service` 角色不执行 nginx 任务；`update` 两种角色都支持

---

## 🐛 Bug 修复

- 配合服务端修复 Windows 盘符日志路径被判定为非绝对路径的问题
- 配合服务端修复日志文件不存在时被归类为检查失败的问题，统一返回 `missing`
- 修复旧服务名与新服务名并存时的迁移问题，`-install` 会主动清理旧单元

---

## 🔧 重构优化

- `agent/cmd/nacos-nginx-agent/` 迁移为 `agent/cmd/nacos-agent/`
- 新增 `agent/internal/logcheck/`，承载日志路径展开、服务名归属、文件状态与活跃判定
- `config.Config` 新增 `role` 与 `logPath`，新增 `LogPaths` 自定义 JSON 解析，兼容字符串与数组
- 任务分发增加角色过滤，避免 nginx 与 service 角色执行不支持的任务
- 版本号调整为 `1.2.0`，内嵌版本标记同步为 `nacos-agent-version:1.2.0`
- 服务端兼容旧 `nacos-nginx-agent-version:` 标记与旧下载路由

---

## 🔄 升级说明

- 本版本必须升级才能使用实例服务日志检查；仅执行 nginx 任务的主机可继续使用旧版本，但建议同步升级
- nginx 主机保持默认 `nginx` 角色，原有配置与任务行为不变，不需要配置 `-log-path`
- 实例服务主机使用 `service` 角色：

  ```bash
  ./nacos-agent -install -role service -log-path '/data/erp-service/*/logs/default.log'
  ```

- 配置文件示例：

  ```json
  {
    "serverUrl": "http://10.0.0.10:8080",
    "token": "<AGENT_TOKEN>",
    "hostname": "app-01-service",
    "role": "service",
    "logPath": ["/data/erp-service/*/logs/default.log", "/opt/apps/*/logs/default.log"]
  }
  ```

- 旧 `nacos-nginx-agent` 主机执行新 `nacos-agent -install` 即可完成服务名迁移；旧配置路径继续兼容
- 新 Agent 使用严格 JSON 解析，旧配置中如仍有 `agentId`、`agentToken`、`agentUuid`、`allowedConfDirs`、`nginxBin` 等已废弃字段，需要删除后再启动
- 自定义服务名（`-name`）不会自动迁移，需要先卸载旧服务再安装新服务
- 同一台主机同时需要 nginx 与日志检查时，部署两个 Agent 实例并配置不同 `hostname`
- 回滚方式：保留旧二进制与配置，执行 `nacos-agent -uninstall` 后使用旧二进制重新 `-install`
- 发布产物更名为 `nacos-agent_<version>_linux_amd64.tar.gz` 与 `nacos-agent_<version>_linux_arm64.tar.gz`
- 服务端兼容旧 Agent 心跳：缺少 `role` 时按 `nginx` 处理；旧 Agent 不支持 `log_check`

---

## 👥 贡献者

- Jerion

---

**完整提交记录**: 3 次提交  
**开发周期**: 2026-12-10 至 2026-12-10 (1 天)