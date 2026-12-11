# nacos-switch Agent agent-v1.2.7 版本更新日志

**发布日期**: 2026-12-11  
**提交数量**: 1 次提交  
**版本类型**: 功能增强版本（配置向后兼容，心跳协议向下兼容）

---

## 📋 版本概述

本版本让 Agent 的 `role` 支持字符串与字符串数组两种写法，同一台主机只需部署一个 Agent，即可同时承担 nginx 配置操作与实例服务日志检查。心跳新增 `roles` 完整角色集合，原 `role` 保留为主角色兼容字段；任务过滤改为按角色集合判断。版本号与内嵌标记同步更新为 `1.2.7`。

---

## ✨ 新增特性

- `role` 支持单个字符串或字符串数组，例如 `"nginx"`、`"service"`、`["nginx","service"]`；单角色旧配置无需修改
- `-role` 与 `NS_ROLE` 支持逗号分隔（如 `nginx,service`）与 JSON 数组（如 `["nginx","service"]`）
- 角色集合自动去空格、转小写、去重，并固定为 `nginx`、`service` 顺序
- 同一台主机可使用一个 Agent 同时承担两种角色，不再强制部署两个实例
- 心跳同时发送 `role` 主角色与 `roles` 完整角色集合；旧服务端继续读取 `role`
- 同时具备两种角色时，nginx 任务与 `log_check` 均可执行
- 启动日志输出当前角色与服务日志绑定数量，便于迁移核对
- `serviceLogs` 仅在角色包含 `service` 时生效；仅配置 `nginx` 时该参数被忽略，不报错

---

## 🐛 Bug 修复

- 无

---

## 🔧 重构优化

- `config.Config` 的 `Role string` 改为 `RoleSet []string`，新增 `ParseRoles`、`Has`、`Primary`、`String` 与统一规范化逻辑
- 任务过滤从 `role == "nginx"` / `role == "service"` 改为角色集合包含判断
- 心跳改为主角色 + 完整集合双字段上报，兼容旧服务端
- 版本号与内嵌标记更新为 `1.2.7`
- `docs/agent-protocol.md`、`docs/manual.md` 心跳示例版本同步为 `1.2.7`

---

## 🔄 升级说明

- 本版本建议升级；使用角色数组配置时必须升级，旧 Agent 无法解析数组形式的 `role`
- 仅使用单角色字符串的旧配置可直接运行，无需修改
- 建议先升级服务端到 v1.2.7，再替换 Agent 二进制，最后把配置改为角色数组
- 升级方式：管理端推送更新，或手工替换二进制后重启 `nacos-agent` 服务
- 同机合并示例：

  ```json
  {
    "hostname": "web-01-nginx",
    "role": ["nginx", "service"],
    "serviceLogs": {
      "demo-web": "/data/apps/demo-web/logs/*.log"
    }
  }
  ```

- 同一主机合并时建议保留原 nginx 实例的 `hostname`，避免已有 nginx 目标需要重新绑定；合并后停止并卸载原 service 实例
- `-install` 不会把命令行中的 `-role` / `-service-logs` 写入配置文件或 systemd 单元，请先编辑配置文件再安装
- 新 Agent 双角色 + 旧服务端：旧服务端只读取 `role=nginx`，nginx 任务正常，日志检查在该主机不可用；服务端升级后自动恢复
- 回滚：恢复单角色配置与旧二进制并重启服务；旧服务端会忽略 `roles` 字段
- 本次仅发布 Agent 版本线，应用侧配套版本为 v1.2.7

---

## 👥 贡献者

- Jerion

---

**完整提交记录**: 1 次提交  
**开发周期**: 2026-12-11 至 2026-12-11 (1 天)