# nacos-switch Agent agent-v1.0.2 版本更新日志

**发布日期**: 2026-12-04  
**提交数量**: 2 次提交  
**版本类型**: 缺陷修复版本（向下兼容）

---

## 📋 版本概述

本版本修复同一台主机部署多个 Agent 实例时，Agent 长连接互相踢断、按指数退避无限重连的问题。Agent 主机标识由系统 `machine-id` 改为 `hostname`，同机多实例配置不同 `hostname` 即可稳定共存；启动日志会打印实际使用的主机标识，便于排查。

---

## ✨ 新增特性

- 启动日志打印实际使用的机器标识，便于确认服务端识别的主机名

---

## 🐛 Bug 修复

- 修复同一主机部署多个 Agent 实例时，因共享系统 `machine-id` 被服务端识别为同一 Agent，导致 WebSocket 长连接互踢、无限重连的问题
- 主机标识改为 `hostname` 优先，`machine-id` 与本地持久化 UUID 仅在主机名为空时兜底

---

## 🔧 重构优化

- `agent/internal/identity` 的 `Get` 改为接收 `hostname` 参数，明确「主机名即主机身份」的语义
- 新增 `identity` 单元测试，覆盖主机名优先与 trim 行为

---

## 🔄 升级说明

- 与服务端 v1.0.2 配合使用；心跳与 WebSocket 的 `uuid` 字段名不变，值改为 Agent 上报的 `hostname`，旧服务端同样兼容
- 升级后 Agent 按 `hostname` 重新注册，此前以 `machine-id` 注册的 Agent 记录会显示离线，可在管理端手动删除
- 同一台主机部署多个 Agent 实例时，必须为每个实例配置不同 `hostname`（`config.json` 或 `-hostname`）
- 多台主机默认主机名重复时（例如均为 `localhost`），需显式配置唯一 `hostname`
- 升级方式：管理端「Agent 管理 → Agent 更新」上传对应架构二进制后推送，或停止服务后用新二进制覆盖并重启

---

## 👥 贡献者

- Jerion

---

**完整提交记录**: 2 次提交  
**开发周期**: 2026-12-04 至 2026-12-04 (1 天)
