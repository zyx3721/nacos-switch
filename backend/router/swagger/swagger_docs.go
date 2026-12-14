package swagger

// swaggerHealth documents GET /api/health.
// @Summary 健康检查
// @Tags 健康检查
// @Produce json
// @Success 200 {object} swaggerHealthResponse
// @Description 返回服务进程状态
// @Router /api/health [get]
func swaggerHealth() {}

// swaggerPublicDownload documents GET /download/nacos-agent.
// @Summary 公开下载 Agent 二进制
// @Tags 下载
// @Produce application/octet-stream
// @Param platform query string false "平台，取值 linux 或 windows，默认 linux"
// @Param arch query string false "架构，取值 amd64 或 arm64，默认 amd64"
// @Param version query string false "版本号，省略时返回该平台架构最新版本"
// @Success 200 {file} file
// @Failure 404 {object} swaggerErrorResponse
// @Description 首次部署时公开下载 Agent 二进制，无需令牌
// @Router /download/nacos-agent [get]
func swaggerPublicDownload() {}

// swaggerDashboard documents GET /api/dashboard.
// @Summary 获取概览统计
// @Tags 概览
// @Produce json
// @Success 200 {object} swaggerDashboardResponse
// @Description 返回环境、Agent、nginx 目标、24 小时批次、近 14 天趋势、最近批次与最近审计
// @Router /api/dashboard [get]
func swaggerDashboard() {}

// swaggerListEnvironments documents GET /api/environments.
// @Summary 获取环境列表
// @Tags 环境
// @Produce json
// @Success 200 {object} swaggerEnvironmentListResponse
// @Router /api/environments [get]
func swaggerListEnvironments() {}

// swaggerCreateEnvironment documents POST /api/environments.
// @Summary 新增环境
// @Tags 环境
// @Accept json
// @Produce json
// @Param body body swaggerEnvironmentRequest true "环境参数"
// @Success 200 {object} swaggerEnvironmentResponse
// @Failure 400 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Router /api/environments [post]
func swaggerCreateEnvironment() {}

// swaggerReorderEnvironments documents PUT /api/environments/reorder.
// @Summary 调整环境展示顺序
// @Tags 环境
// @Accept json
// @Produce json
// @Param body body swaggerReorderEnvironmentsRequest true "启用环境 ID 顺序"
// @Success 200 {object} swaggerEnvironmentReorderResponse
// @Failure 400 {object} swaggerErrorResponse
// @Router /api/environments/reorder [put]
func swaggerReorderEnvironments() {}

// swaggerGetEnvironment documents GET /api/environments/{id}.
// @Summary 获取环境详情
// @Tags 环境
// @Produce json
// @Param id path int true "环境 ID"
// @Success 200 {object} swaggerEnvironmentResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/environments/{id} [get]
func swaggerGetEnvironment() {}

// swaggerUpdateEnvironment documents PUT /api/environments/{id}.
// @Summary 更新环境
// @Tags 环境
// @Accept json
// @Produce json
// @Param id path int true "环境 ID"
// @Param body body swaggerEnvironmentRequest true "环境参数"
// @Success 200 {object} swaggerEnvironmentResponse
// @Failure 400 {object} swaggerErrorResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Router /api/environments/{id} [put]
func swaggerUpdateEnvironment() {}

// swaggerDeleteEnvironment documents DELETE /api/environments/{id}.
// @Summary 删除环境
// @Tags 环境
// @Produce json
// @Param id path int true "环境 ID"
// @Success 200 {object} swaggerDeletedResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Router /api/environments/{id} [delete]
func swaggerDeleteEnvironment() {}

// swaggerCopyEnvironment documents POST /api/environments/{id}/copy.
// @Summary 复制环境
// @Tags 环境
// @Produce json
// @Param id path int true "环境 ID"
// @Success 200 {object} swaggerEnvironmentResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/environments/{id}/copy [post]
func swaggerCopyEnvironment() {}

// swaggerTestEnvironment documents POST /api/environments/{id}/test.
// @Summary 测试环境连通性
// @Tags 环境
// @Produce json
// @Param id path int true "环境 ID"
// @Success 200 {object} swaggerEnvironmentTestResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/environments/{id}/test [post]
func swaggerTestEnvironment() {}

// swaggerLoadInstances documents GET /api/environments/{id}/instances.
// @Summary 加载环境实例
// @Tags 环境
// @Produce json
// @Param id path int true "环境 ID"
// @Param q query string false "服务名、IP 或集群搜索关键字"
// @Param status query string false "状态筛选：enabled、disabled 或 unhealthy"
// @Success 200 {object} swaggerInstanceLoadResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 502 {object} swaggerErrorResponse
// @Router /api/environments/{id}/instances [get]
func swaggerLoadInstances() {}

// swaggerListNginxTargets documents GET /api/nginx-targets.
// @Summary 获取 nginx 目标列表
// @Tags nginx 目标
// @Produce json
// @Success 200 {object} swaggerNginxTargetListResponse
// @Router /api/nginx-targets [get]
func swaggerListNginxTargets() {}

// swaggerCreateNginxTarget documents POST /api/nginx-targets.
// @Summary 新增 nginx 目标
// @Tags nginx 目标
// @Accept json
// @Produce json
// @Param body body swaggerNginxTargetRequest true "nginx 目标参数"
// @Success 200 {object} swaggerNginxTargetResponse
// @Failure 400 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Router /api/nginx-targets [post]
func swaggerCreateNginxTarget() {}

// swaggerGetNginxTarget documents GET /api/nginx-targets/{id}.
// @Summary 获取 nginx 目标详情
// @Tags nginx 目标
// @Produce json
// @Param id path int true "nginx 目标 ID"
// @Success 200 {object} swaggerNginxTargetResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/nginx-targets/{id} [get]
func swaggerGetNginxTarget() {}

// swaggerUpdateNginxTarget documents PUT /api/nginx-targets/{id}.
// @Summary 更新 nginx 目标
// @Tags nginx 目标
// @Accept json
// @Produce json
// @Param id path int true "nginx 目标 ID"
// @Param body body swaggerNginxTargetRequest true "nginx 目标参数"
// @Success 200 {object} swaggerNginxTargetResponse
// @Failure 400 {object} swaggerErrorResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Router /api/nginx-targets/{id} [put]
func swaggerUpdateNginxTarget() {}

// swaggerDeleteNginxTarget documents DELETE /api/nginx-targets/{id}.
// @Summary 删除 nginx 目标
// @Tags nginx 目标
// @Produce json
// @Param id path int true "nginx 目标 ID"
// @Success 200 {object} swaggerDeletedResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/nginx-targets/{id} [delete]
func swaggerDeleteNginxTarget() {}

// swaggerProbeNginxTarget documents POST /api/nginx-targets/{id}/probe.
// @Summary 探测 nginx 目标
// @Tags nginx 目标
// @Produce json
// @Param id path int true "nginx 目标 ID"
// @Success 200 {object} swaggerNginxProbeResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Failure 502 {object} swaggerErrorResponse
// @Router /api/nginx-targets/{id}/probe [post]
func swaggerProbeNginxTarget() {}

// swaggerScanNginxTarget documents POST /api/nginx-targets/{id}/scan.
// @Summary 解析 nginx 配置
// @Tags nginx 目标
// @Produce json
// @Param id path int true "nginx 目标 ID"
// @Success 200 {object} swaggerNginxScanResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Failure 502 {object} swaggerErrorResponse
// @Router /api/nginx-targets/{id}/scan [post]
func swaggerScanNginxTarget() {}

// swaggerListNginxChanges documents GET /api/nginx-targets/{id}/changes.
// @Summary 获取 nginx 变更记录
// @Tags nginx 目标
// @Produce json
// @Param id path int true "nginx 目标 ID"
// @Param active query int false "传 1 时只返回未恢复的注释记录"
// @Success 200 {object} swaggerNginxChangesResponse
// @Router /api/nginx-targets/{id}/changes [get]
func swaggerListNginxChanges() {}

// swaggerRestoreNginx documents POST /api/nginx-targets/{id}/restore.
// @Summary 恢复 nginx 配置
// @Tags nginx 目标
// @Accept json
// @Produce json
// @Param id path int true "nginx 目标 ID"
// @Param body body swaggerNginxRestoreRequest true "按地址恢复或从备份文件恢复"
// @Success 200 {object} swaggerNginxTaskResponse
// @Failure 400 {object} swaggerErrorResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Failure 502 {object} swaggerErrorResponse
// @Description address 与 backupFile 至少填写一个；地址未命中注释标记时返回 409
// @Router /api/nginx-targets/{id}/restore [post]
func swaggerRestoreNginx() {}

// swaggerTestNginx documents POST /api/nginx-targets/{id}/test.
// @Summary 校验 nginx 配置
// @Tags nginx 目标
// @Produce json
// @Param id path int true "nginx 目标 ID"
// @Success 200 {object} swaggerNginxOutputResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Failure 502 {object} swaggerErrorResponse
// @Router /api/nginx-targets/{id}/test [post]
func swaggerTestNginx() {}

// swaggerReloadNginx documents POST /api/nginx-targets/{id}/reload.
// @Summary 重载 nginx
// @Tags nginx 目标
// @Produce json
// @Param id path int true "nginx 目标 ID"
// @Success 200 {object} swaggerNginxOutputResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Failure 502 {object} swaggerErrorResponse
// @Router /api/nginx-targets/{id}/reload [post]
func swaggerReloadNginx() {}

// swaggerCreateOperation documents POST /api/operations.
// @Summary 创建批量上下线批次
// @Tags 批次
// @Accept json
// @Produce json
// @Param body body swaggerCreateOperationRequest true "批次参数"
// @Success 200 {object} swaggerOperationCreateResponse
// @Failure 400 {object} swaggerErrorResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Router /api/operations [post]
func swaggerCreateOperation() {}

// swaggerGetOperation documents GET /api/operations/{id}.
// @Summary 获取批次详情
// @Tags 批次
// @Produce json
// @Param id path int true "批次 ID"
// @Success 200 {object} swaggerOperationDetailResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/operations/{id} [get]
func swaggerGetOperation() {}

// swaggerOperationEvents documents GET /api/operations/{id}/events.
// @Summary 订阅批次进度
// @Tags 批次
// @Produce text/event-stream
// @Param id path int true "批次 ID"
// @Success 200 {string} string "SSE 事件流：snapshot、operation_started、item_finished、operation_finished"
// @Failure 404 {object} swaggerErrorResponse
// @Description 订阅批次执行进度；批次已结束时返回 snapshot 后关闭连接
// @Router /api/operations/{id}/events [get]
func swaggerOperationEvents() {}

// swaggerListAgents documents GET /api/agents.
// @Summary 获取 Agent 列表
// @Tags Agent 管理
// @Produce json
// @Success 200 {object} swaggerAgentListResponse
// @Router /api/agents [get]
func swaggerListAgents() {}

// swaggerListAgentBinaries documents GET /api/agents/binaries.
// @Summary 获取 Agent 二进制列表
// @Tags Agent 管理
// @Produce json
// @Success 200 {object} swaggerAgentBinaryListResponse
// @Router /api/agents/binaries [get]
func swaggerListAgentBinaries() {}

// swaggerUploadAgentBinary documents POST /api/agents/binaries.
// @Summary 上传 Agent 二进制
// @Tags Agent 管理
// @Accept mpfd
// @Produce json
// @Param file formData file true "Agent 二进制文件"
// @Param platform formData string true "平台，取值 linux 或 windows"
// @Param arch formData string false "架构，取值 amd64 或 arm64；上传 linux 二进制时以文件实际架构为准"
// @Param version formData string false "版本号；二进制内嵌版本标记优先"
// @Success 200 {object} swaggerAgentBinaryResponse
// @Failure 400 {object} swaggerErrorResponse
// @Router /api/agents/binaries [post]
func swaggerUploadAgentBinary() {}

// swaggerDeleteAgentBinary documents DELETE /api/agents/binaries/{id}.
// @Summary 删除 Agent 二进制
// @Tags Agent 管理
// @Produce json
// @Param id path int true "二进制 ID"
// @Success 200 {object} swaggerDeletedResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/agents/binaries/{id} [delete]
func swaggerDeleteAgentBinary() {}

// swaggerPushAgentUpdates documents POST /api/agents/push.
// @Summary 按平台批量推送 Agent 更新（逐台按主机架构选包）
// @Tags Agent 管理
// @Accept json
// @Produce json
// @Param body body swaggerPushAgentUpdatesRequest true "推送范围"
// @Success 200 {object} swaggerAgentPushResponse
// @Failure 400 {object} swaggerErrorResponse
// @Router /api/agents/push [post]
func swaggerPushAgentUpdates() {}

// swaggerGetAgent documents GET /api/agents/{id}.
// @Summary 获取 Agent 详情
// @Tags Agent 管理
// @Produce json
// @Param id path int true "Agent ID"
// @Success 200 {object} swaggerAgentDetailResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/agents/{id} [get]
func swaggerGetAgent() {}

// swaggerUpdateAgent documents PUT /api/agents/{id}.
// @Summary 修改 Agent 自动更新开关
// @Tags Agent 管理
// @Accept json
// @Produce json
// @Param id path int true "Agent ID"
// @Param body body swaggerAgentUpdateRequest true "自动更新开关"
// @Success 200 {object} swaggerAgentResponse
// @Failure 400 {object} swaggerErrorResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/agents/{id} [put]
func swaggerUpdateAgent() {}

// swaggerDeleteAgent documents DELETE /api/agents/{id}.
// @Summary 删除 Agent 主机
// @Tags Agent 管理
// @Produce json
// @Param id path int true "Agent ID"
// @Success 200 {object} swaggerDeletedResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Description 删除 Agent 记录并断开当前连接；存在绑定的 nginx 目标时返回 409
// @Router /api/agents/{id} [delete]
func swaggerDeleteAgent() {}

// swaggerPushAgentUpdate documents POST /api/agents/{id}/update.
// @Summary 推送单个 Agent 更新
// @Tags Agent 管理
// @Produce json
// @Param id path int true "Agent ID"
// @Success 200 {object} swaggerAgentPushSingleResponse
// @Failure 404 {object} swaggerErrorResponse
// @Failure 502 {object} swaggerErrorResponse
// @Router /api/agents/{id}/update [post]
func swaggerPushAgentUpdate() {}

// swaggerListAgentTokens documents GET /api/agent-tokens.
// @Summary 获取 Agent 令牌列表
// @Tags Agent 令牌
// @Produce json
// @Success 200 {object} swaggerAgentTokenListResponse
// @Router /api/agent-tokens [get]
func swaggerListAgentTokens() {}

// swaggerCreateAgentToken documents POST /api/agent-tokens.
// @Summary 创建 Agent 令牌
// @Tags Agent 令牌
// @Accept json
// @Produce json
// @Param body body swaggerCreateAgentTokenRequest true "令牌参数"
// @Success 200 {object} swaggerAgentTokenResponse
// @Failure 400 {object} swaggerErrorResponse
// @Failure 409 {object} swaggerErrorResponse
// @Description token 留空时自动生成 48 位十六进制令牌
// @Router /api/agent-tokens [post]
func swaggerCreateAgentToken() {}

// swaggerUpdateAgentToken documents PUT /api/agent-tokens/{id}.
// @Summary 更新 Agent 令牌
// @Tags Agent 令牌
// @Accept json
// @Produce json
// @Param id path int true "令牌 ID"
// @Param body body swaggerUpdateAgentTokenRequest true "令牌参数"
// @Success 200 {object} swaggerAgentTokenResponse
// @Failure 400 {object} swaggerErrorResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/agent-tokens/{id} [put]
func swaggerUpdateAgentToken() {}

// swaggerDeleteAgentToken documents DELETE /api/agent-tokens/{id}.
// @Summary 删除 Agent 令牌
// @Tags Agent 令牌
// @Produce json
// @Param id path int true "令牌 ID"
// @Success 200 {object} swaggerDeletedResponse
// @Failure 404 {object} swaggerErrorResponse
// @Router /api/agent-tokens/{id} [delete]
func swaggerDeleteAgentToken() {}

// swaggerListAudit documents GET /api/audit.
// @Summary 获取审计日志
// @Tags 审计
// @Produce json
// @Param q query string false "操作、目标、详情或 IP 搜索关键字"
// @Param module query string false "模块：instances、environments、nginx、agents 或 audit"
// @Param result query string false "结果：success 或 failure"
// @Param start query string false "开始时间，RFC3339 格式"
// @Param end query string false "结束时间，RFC3339 格式"
// @Param limit query int false "返回条数，0 表示全部，默认 50，最大 1000"
// @Param offset query int false "偏移量，默认 0"
// @Success 200 {object} swaggerAuditResponse
// @Failure 400 {object} swaggerErrorResponse
// @Router /api/audit [get]
func swaggerListAudit() {}

// swaggerCreateAudit documents POST /api/audit.
// @Summary 记录审计日志
// @Description 供前端导出等客户端操作写入审计记录，模块须为 instances、environments、nginx、agents 或 audit
// @Tags 审计
// @Accept json
// @Produce json
// @Param body body swaggerCreateAuditRequest true "审计记录"
// @Success 200 {object} swaggerRecordedResponse
// @Failure 400 {object} swaggerErrorResponse
// @Router /api/audit [post]
func swaggerCreateAudit() {}

// swaggerClearAudit documents POST /api/audit/clear.
// @Summary 清空审计日志
// @Tags 审计
// @Accept json
// @Produce json
// @Param body body swaggerClearAuditRequest true "待清空的日志 ID"
// @Success 200 {object} swaggerDeletedCountResponse
// @Failure 400 {object} swaggerErrorResponse
// @Router /api/audit/clear [post]
func swaggerClearAudit() {}

// swaggerAgentHeartbeat documents POST /api/agent/heartbeat.
// @Summary Agent 心跳
// @Tags Agent 通道
// @Accept json
// @Produce json
// @Param X-Agent-Token header string true "Agent 注册令牌"
// @Param body body heartbeatRequest true "心跳参数"
// @Success 200 {object} swaggerHeartbeatResponse
// @Failure 401 {object} swaggerErrorResponse
// @Security AgentToken
// @Description 使用注册令牌直连，按机器标识新增或刷新 Agent
// @Router /api/agent/heartbeat [post]
func swaggerAgentHeartbeat() {}

// swaggerAgentWebSocket documents GET /api/agent/ws.
// @Summary Agent WebSocket 连接
// @Tags Agent 通道
// @Param X-Agent-Token header string true "Agent 注册令牌"
// @Param uuid query string true "Agent 机器标识"
// @Param hostname query string false "主机名，绑定令牌时需要匹配"
// @Success 101 {string} string "Switching Protocols"
// @Failure 400 {object} swaggerErrorResponse
// @Failure 401 {object} swaggerErrorResponse
// @Security AgentToken
// @Description 升级为 WebSocket 长连接，接收任务与更新；需先成功上报心跳
// @Router /api/agent/ws [get]
func swaggerAgentWebSocket() {}

// swaggerAgentDownload documents GET /api/agent/download.
// @Summary 下载 Agent 二进制
// @Tags Agent 通道
// @Produce application/octet-stream
// @Param X-Agent-Token header string true "Agent 注册令牌"
// @Param platform query string false "平台，取值 linux 或 windows，默认 linux"
// @Param arch query string false "架构，取值 amd64 或 arm64，默认 amd64"
// @Param version query string false "版本号，省略时返回最新版本"
// @Success 200 {file} file
// @Failure 401 {object} swaggerErrorResponse
// @Failure 404 {object} swaggerErrorResponse
// @Security AgentToken
// @Router /api/agent/download [get]
func swaggerAgentDownload() {}

// swaggerAgentTaskResult documents POST /api/agent/tasks/{key}/result.
// @Summary 提交 Agent 任务回执
// @Tags Agent 通道
// @Accept json
// @Produce json
// @Param X-Agent-Token header string true "Agent 注册令牌"
// @Param key path string true "任务键"
// @Param uuid query string true "Agent 机器标识"
// @Param body body swaggerTaskResultRequest true "任务回执"
// @Success 200 {object} swaggerAcceptedResponse
// @Failure 400 {object} swaggerErrorResponse
// @Failure 401 {object} swaggerErrorResponse
// @Failure 403 {object} swaggerErrorResponse
// @Security AgentToken
// @Description HTTP 兜底任务回执
// @Router /api/agent/tasks/{key}/result [post]
func swaggerAgentTaskResult() {}
