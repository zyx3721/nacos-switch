# nacos-switch Agent agent-v1.0.0 版本更新日志

**发布日期**: 2026-12-04  
**提交数量**: 3 次提交  
**版本类型**: 首个正式版本（初始发布）

---

## 📋 版本概述

nacos-switch Agent 首个正式版本。Agent 是独立部署在 nginx 服务器上的单文件二进制，通过注册令牌、心跳与 WebSocket 连接服务端，只执行服务端下发的固定 nginx 任务，不执行任意 Shell。本版本完成连接与重连、nginx 配置解析与注释恢复、备份回滚、`nginx -t` 与 reload、自更新、systemd 服务安装、日志轮转与版本标记等基础能力。

---

## ✨ 新增特性

- 注册与心跳：使用 `X-Agent-Token` 认证，上报机器标识、主机名、版本与心跳；WebSocket 握手前先完成一次心跳
- WebSocket 长连接：接收任务与更新指令，断线自动重连，任务执行后回执
- 固定任务类型：`probe`、`scan`、`disable`、`enable`、`list_changes`、`restore_backup`、`test`、`reload`、`update`
- nginx 配置解析：定位 `location` / `upstream server`，支持多行配置与通配符路径，回环地址按 `127.0.0.1:端口` 兜底
- 配置注释与恢复：按目标地址注释或恢复配置，保留原文件结构与标记，记录 `nginx_change`
- 配置保护：修改前备份、临时文件原子替换、`nginx -t` 校验通过后 reload，失败自动回滚并校验；成功后清理本次备份，失败保留用于排查
- 并发控制：同一配置文件的任务使用进程内互斥与锁文件串行执行，避免并发改写
- 自更新：下载新二进制、校验、原子替换、重启并确认版本；失败保留原二进制用于回滚
- 服务安装：`-install` / `-uninstall` 安装与卸载 systemd 服务，支持自定义服务名与显示名
- 机器标识：优先读取系统 `machine-id`，不可用时生成本地 UUID 并持久化
- 日志：按大小轮转，支持文件路径、单文件上限与历史文件数量配置
- 版本标记：二进制内嵌 `nacos-nginx-agent-version:X.Y.Z`，服务端上传时自动识别版本
- 配置加载：命令行参数 > 环境变量 > JSON 配置文件 > 默认值；JSON 严格解析，未知字段启动失败
- 构建产物：Linux / Windows 的 amd64 与 arm64 共 4 个平台包

---

## 🐛 Bug 修复

- 首个正式版本，无历史版本缺陷修复记录

---

## 🔧 重构优化

- Agent 作为独立 Go module，拆分 `api`、`config`、`identity`、`logging`、`nginx`、`service`、`update`、`wshb`
- nginx 引擎拆分为 `document` 文件读写、`parser` 解析与注释、`engine` 操作入口
- 版本号集中在 `internal/config/config.go`，配合 `version_marker.go` 内嵌标记，保证运行版本、心跳上报与上传识别一致
- 只接受固定任务类型与结构化参数，不引入任意命令执行入口

---

## 🔄 升级说明

- 本版本为首次发布，无历史版本升级与数据迁移步骤
- 服务端需已部署支持 Agent 协议的应用版本（`/api/agent/heartbeat`、`/api/agent/ws`）
- Linux 部署：下载对应架构二进制，配置 `serverUrl` 与 `token`，执行 `-install` 安装为 systemd 服务
- 也可在管理端「Agent 管理」上传二进制，由服务端推送到各主机
- 后续升级：管理端推送更新，或停止服务后用新二进制覆盖原文件并重启
- 构建产物覆盖 Linux 与 Windows 的 amd64/arm64；服务安装能力面向 Linux systemd

---

## 👥 贡献者

- Jerion

---

**完整提交记录**: 3 次提交  
**开发周期**: 2026-12-04 至 2026-12-04 (1 天)