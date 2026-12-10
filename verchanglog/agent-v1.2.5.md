# nacos-switch Agent agent-v1.2.5 版本更新日志

**发布日期**: 2026-12-10  
**提交数量**: 2 次提交  
**版本类型**: 功能增强版本（配置不兼容，心跳协议向下兼容）

---

## 📋 版本概述

本版本把 service Agent 的日志配置从「路径模板列表 + 服务名匹配」改为「服务名 → 单一日志路径」映射：配置即绑定，服务名必须与 Nacos 实例服务名完全一致，彻底消除同前缀服务误匹配。日志检查器同步重写为按服务名查表，删除候选归属与评分逻辑；心跳新增 `serviceLogs` 字段并保留 `logPaths` 兼容字段，版本号与内嵌标记更新为 `1.2.5`。

---

## ✨ 新增特性

- 新增 `serviceLogs` 配置对象，键为服务名、值为单一日志路径，仅 `service` 角色生效
- 新增命令行参数 `-service-logs` 与环境变量 `NS_SERVICE_LOGS`，取值均为 JSON 对象
- 服务名精确查表：未配置的服务直接返回 `未配置该服务的日志文件`，不再进行前缀、包含或最长匹配推断
- 单路径模板支持 `*` 跨级与 `**` 显式多级；命中多个文件时按 mtime 最新选择，并通过 `matched` 返回全部候选
- 心跳新增 `serviceLogs` 字段，同时保留 `logPaths` 兼容字段（由 `serviceLogs` 的值排序展开）
- `log_check` 任务不再依赖 `knownServices`，每个服务严格使用本机绑定路径；旧服务端下发的该字段被忽略

---

## 🐛 Bug 修复

- 修复同一父目录下前缀服务（如 `demo` 与 `demo-service`）互相抢占日志文件的问题
- 修复 Windows 盘符路径（如 `C:\logs\app.log`）被判定为非绝对路径的问题
- 修复同一路径模板在批次内被重复展开、重复扫描目录的问题

---

## 🔧 重构优化

- `config.Config` 的 `LogPath LogPaths` 改为 `ServiceLogs map[string]string`，删除 `LogPaths` 类型、`SplitLogPathText` 与 `multiStringFlag`
- 新增 `ParseServiceLogs`，统一解析命令行与环境变量中的 JSON 对象，错误信息使用中文
- 配置校验新增：服务名非空且不超过 128 字符、路径非空且不超过 1024 字符、拒绝重复服务名；`service` 角色至少配置一项，`nginx` 角色自动清空 `serviceLogs`
- 重写 `logcheck`：`Checker` 改为按服务名查表，删除 `assignCandidates`、`matchScore`、`uniqueCandidateForService` 与 `CheckWithKnown`
- 批次内按路径模板缓存展开结果，同一模板只扫描一次
- 版本号更新为 `1.2.5`，内嵌版本标记同步为 `nacos-agent-version:1.2.5`

---

## 🔄 升级说明

- 本版本**必须升级**才能使用新的服务名绑定配置；旧 `logPath`、`-log-path` 与 `NS_LOG_PATH` 不再解析
- 升级方式：管理端推送更新，或手工替换二进制后重启 `nacos-agent` 服务
- `service` 角色主机需把配置从 `logPath` 改为 `serviceLogs`，示例：

  ```json
  {
    "role": "service",
    "serviceLogs": {
      "demo-web": "/data/apps/demo-web/logs/*.log",
      "demo-api": "/data/apps/demo-api/logs/default.log"
    }
  }
  ```

- 服务名必须与 Nacos 实例服务名逐字一致；未配置时返回 `missing`，提示 `未配置该服务的日志文件`；路径无匹配时提示 `未匹配到日志文件: 路径模板`
- 新 Agent 心跳同时发送 `serviceLogs` 与兼容 `logPaths`，旧服务端仍可展示与下发 `log_check` 任务；建议服务端同步升级到 v1.2.5，以使用服务名映射展示与精确校验
- `nginx` 角色行为不变，无需配置 `serviceLogs`；同一主机同时承担 nginx 与日志检查时仍部署两个 Agent 实例
- 回滚：保留旧二进制与旧 `logPath` 配置，执行 `nacos-agent -uninstall` 后用旧二进制重新 `-install`，并恢复旧配置文件
- 本次仅发布 Agent 版本线，应用侧配套版本为 v1.2.5

---

## 👥 贡献者

- Jerion

---

**完整提交记录**: 2 次提交  
**开发周期**: 2026-12-10 至 2026-12-10 (1 天)