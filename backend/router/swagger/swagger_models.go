package swagger

import (
	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/service"
)

type environment = domain.Environment
type nginxTarget = domain.NginxTarget
type agent = domain.Agent
type agentToken = domain.AgentToken
type agentBinary = domain.AgentBinary
type agentTask = domain.AgentTask
type operation = domain.Operation
type operationItem = domain.OperationItem
type operationTrendPoint = domain.OperationTrendPoint
type nginxChange = domain.NginxChange
type auditLog = domain.AuditLog
type nacosInstance = nacos.Instance
type instanceLoadResult = service.InstanceLoadResult
type heartbeatRequest = service.HeartbeatRequest
type nginxTaskResult = service.NginxTaskResult

type swaggerErrorResponse struct {
	Code    int    `json:"code" example:"400"`
	Message string `json:"message" example:"请求参数错误"`
}

type swaggerHealthData struct {
	Status string `json:"status" example:"ok"`
}

type swaggerHealthResponse struct {
	Code    int               `json:"code" example:"0"`
	Message string            `json:"message" example:"ok"`
	Data    swaggerHealthData `json:"data"`
}

type swaggerCountPair struct {
	Total   int `json:"total" example:"3"`
	Enabled int `json:"enabled" example:"2"`
}

type swaggerAgentCountPair struct {
	Total  int `json:"total" example:"3"`
	Online int `json:"online" example:"2"`
}

type swaggerOperationSummary struct {
	Operations  int `json:"operations" example:"12"`
	Success     int `json:"success" example:"40"`
	Failed      int `json:"failed" example:"2"`
	SuccessRate int `json:"successRate" example:"95"`
}

type swaggerDashboardData struct {
	Environments       swaggerCountPair        `json:"environments"`
	Agents             swaggerAgentCountPair   `json:"agents"`
	NginxTargets       swaggerCountPair        `json:"nginxTargets"`
	Operations24h      swaggerOperationSummary `json:"operations24h"`
	ActiveNginxChanges int                     `json:"activeNginxChanges" example:"2"`
	OperationTrend     []operationTrendPoint   `json:"operationTrend"`
	RecentOperations   []operation             `json:"recentOperations"`
	RecentAudits       []auditLog              `json:"recentAudits"`
}

type swaggerDashboardResponse struct {
	Code    int                  `json:"code" example:"0"`
	Message string               `json:"message" example:"ok"`
	Data    swaggerDashboardData `json:"data"`
}

type swaggerEnvironmentRequest struct {
	Name                     string  `json:"name" example:"uat"`
	Version                  string  `json:"version" example:"2.x"`
	ServerURL                string  `json:"serverUrl" example:"http://127.0.0.1:8848"`
	Namespace                string  `json:"namespace" example:"public"`
	Group                    string  `json:"group" example:"DEFAULT_GROUP"`
	Cluster                  string  `json:"cluster" example:"DEFAULT"`
	Username                 string  `json:"username" example:"nacos"`
	Password                 string  `json:"password" example:"******"`
	AccessToken              string  `json:"accessToken" example:"******"`
	Parallel                 int     `json:"parallel" example:"8"`
	VerifyBufferSec          int     `json:"verifyBufferSec" example:"10"`
	VerifyIntervalSec        int     `json:"verifyIntervalSec" example:"5"`
	VerifyMaxAttempts        int     `json:"verifyMaxAttempts" example:"4"`
	OfflineVerifyBufferSec   int     `json:"offlineVerifyBufferSec" example:"10"`
	OfflineVerifyIntervalSec int     `json:"offlineVerifyIntervalSec" example:"5"`
	OfflineVerifyMaxAttempts int     `json:"offlineVerifyMaxAttempts" example:"4"`
	OfflineVerifyMultiplier  int     `json:"offlineVerifyMultiplier" example:"3"`
	OnlineVerifyIntervalSec  int     `json:"onlineVerifyIntervalSec" example:"5"`
	OnlineVerifyMaxAttempts  int     `json:"onlineVerifyMaxAttempts" example:"4"`
	NginxTargetID            *int64  `json:"nginxTargetId" example:"1"`
	NginxTargetIDs           []int64 `json:"nginxTargetIds" example:"1,2"`
	Enabled                  *bool   `json:"enabled" example:"true"`
	Remark                   string  `json:"remark" example:"测试环境"`
}

type swaggerReorderEnvironmentsRequest struct {
	IDs []int64 `json:"ids"`
}

type swaggerEnvironmentReorderData struct {
	Reordered bool `json:"reordered" example:"true"`
}

type swaggerEnvironmentReorderResponse struct {
	Code    int                           `json:"code" example:"0"`
	Message string                        `json:"message" example:"ok"`
	Data    swaggerEnvironmentReorderData `json:"data"`
}

type swaggerEnvironmentTestData struct {
	OK        bool   `json:"ok" example:"true"`
	Message   string `json:"message" example:"连接成功，版本 2.x，服务数 12"`
	ElapsedMS int64  `json:"elapsedMs" example:"35"`
}

type swaggerEnvironmentTestResponse struct {
	Code    int                        `json:"code" example:"0"`
	Message string                     `json:"message" example:"ok"`
	Data    swaggerEnvironmentTestData `json:"data"`
}

type swaggerEnvironmentListResponse struct {
	Code    int           `json:"code" example:"0"`
	Message string        `json:"message" example:"ok"`
	Data    []environment `json:"data"`
}

type swaggerEnvironmentResponse struct {
	Code    int         `json:"code" example:"0"`
	Message string      `json:"message" example:"ok"`
	Data    environment `json:"data"`
}

type swaggerInstanceLoadResponse struct {
	Code    int                `json:"code" example:"0"`
	Message string             `json:"message" example:"ok"`
	Data    instanceLoadResult `json:"data"`
}

type swaggerNginxTargetRequest struct {
	Name     string `json:"name" example:"uat-nginx"`
	AgentID  int64  `json:"agentId" example:"1"`
	ConfPath string `json:"confPath" example:"/etc/nginx/conf.d/*.conf"`
	Enabled  *bool  `json:"enabled" example:"true"`
	Remark   string `json:"remark" example:"UAT nginx"`
}

type swaggerNginxRestoreRequest struct {
	Address    string `json:"address" example:"192.0.2.10:10101"`
	BackupFile string `json:"backupFile" example:"/etc/nginx/conf.d/site.conf.nacos-switch.bak.20260101-120000.000000000"`
}

type swaggerNginxLocation struct {
	Start       int      `json:"start" example:"10"`
	End         int      `json:"end" example:"15"`
	Addresses   []string `json:"addresses"`
	ProxyPasses []string `json:"proxyPasses"`
	File        string   `json:"file" example:"/etc/nginx/conf.d/site.conf"`
}

type swaggerNginxServer struct {
	Line          int    `json:"line" example:"3"`
	Address       string `json:"address" example:"10.0.0.11:8080"`
	Upstream      string `json:"upstream" example:"app_pool"`
	UpstreamStart int    `json:"upstreamStart" example:"1"`
	ServerCount   int    `json:"serverCount" example:"2"`
	File          string `json:"file" example:"/etc/nginx/conf.d/site.conf"`
}

type swaggerNginxMarker struct {
	Address   string `json:"address" example:"10.0.0.11:8080"`
	Kind      string `json:"kind" example:"location"`
	LineStart int    `json:"lineStart" example:"10"`
	LineEnd   int    `json:"lineEnd" example:"15"`
	File      string `json:"file" example:"/etc/nginx/conf.d/site.conf"`
}

type swaggerNginxScanData struct {
	Locations []swaggerNginxLocation `json:"locations"`
	Servers   []swaggerNginxServer   `json:"servers"`
	Markers   []swaggerNginxMarker   `json:"markers"`
}

type swaggerNginxProbeData struct {
	ConfExists   bool   `json:"confExists" example:"true"`
	Readable     bool   `json:"readable" example:"true"`
	Writable     bool   `json:"writable" example:"true"`
	NginxFound   bool   `json:"nginxFound" example:"true"`
	NginxVersion string `json:"nginxVersion" example:"nginx/1.26.2"`
	TestOK       bool   `json:"testOk" example:"true"`
	TestOutput   string `json:"testOutput" example:"nginx: configuration file test is successful"`
	Message      string `json:"message" example:"探测完成"`
}

type swaggerNginxOutput struct {
	Output string `json:"output" example:"nginx: configuration file test is successful"`
}

type swaggerNginxTargetListResponse struct {
	Code    int           `json:"code" example:"0"`
	Message string        `json:"message" example:"ok"`
	Data    []nginxTarget `json:"data"`
}

type swaggerNginxTargetResponse struct {
	Code    int         `json:"code" example:"0"`
	Message string      `json:"message" example:"ok"`
	Data    nginxTarget `json:"data"`
}

type swaggerNginxChangesResponse struct {
	Code    int           `json:"code" example:"0"`
	Message string        `json:"message" example:"ok"`
	Data    []nginxChange `json:"data"`
}

type swaggerNginxProbeResponse struct {
	Code    int                   `json:"code" example:"0"`
	Message string                `json:"message" example:"ok"`
	Data    swaggerNginxProbeData `json:"data"`
}

type swaggerNginxScanResponse struct {
	Code    int                  `json:"code" example:"0"`
	Message string               `json:"message" example:"ok"`
	Data    swaggerNginxScanData `json:"data"`
}

type swaggerNginxOutputResponse struct {
	Code    int                `json:"code" example:"0"`
	Message string             `json:"message" example:"ok"`
	Data    swaggerNginxOutput `json:"data"`
}

type swaggerNginxTaskResponse struct {
	Code    int             `json:"code" example:"0"`
	Message string          `json:"message" example:"ok"`
	Data    nginxTaskResult `json:"data"`
}

type swaggerCreateOperationRequest struct {
	EnvID          int64           `json:"envId" example:"1"`
	Action         string          `json:"action" example:"offline"`
	Instances      []nacosInstance `json:"instances"`
	NginxTargetID  *int64          `json:"nginxTargetId" example:"1"`
	NginxTargetIDs []int64         `json:"nginxTargetIds" example:"1,2"`
	ForceNginx     bool            `json:"forceNginx" example:"false"`
	Note           string          `json:"note" example:"发布窗口"`
}

type swaggerOperationCreateData struct {
	OperationID int64 `json:"operationId" example:"12"`
}

type swaggerOperationCreateResponse struct {
	Code    int                        `json:"code" example:"0"`
	Message string                     `json:"message" example:"ok"`
	Data    swaggerOperationCreateData `json:"data"`
}

type swaggerOperationDetailData struct {
	Operation operation       `json:"operation"`
	Items     []operationItem `json:"items"`
}

type swaggerOperationDetailResponse struct {
	Code    int                        `json:"code" example:"0"`
	Message string                     `json:"message" example:"ok"`
	Data    swaggerOperationDetailData `json:"data"`
}

type swaggerAgentView struct {
	ID              int64  `json:"id" example:"1"`
	UUID            string `json:"uuid" example:"9f2c1a3e4b5d6f708192a3b4c5d6e7f0"`
	Hostname        string `json:"hostname" example:"nginx-01"`
	Platform        string `json:"platform" example:"linux"`
	Arch            string `json:"arch" example:"amd64"`
	Version         string `json:"version" example:"1.0.1"`
	IP              string `json:"ip" example:"192.0.2.10"`
	Status          string `json:"status" example:"online"`
	AutoUpdate      bool   `json:"autoUpdate" example:"true"`
	LastSeenAt      string `json:"lastSeenAt" example:"2026-12-04T02:18:10Z"`
	CreatedAt       string `json:"createdAt" example:"2026-12-01T10:00:00Z"`
	UpdatedAt       string `json:"updatedAt" example:"2026-12-04T02:18:10Z"`
	LatestVersion   string `json:"latestVersion" example:"1.0.1"`
	LatestSHA256    string `json:"latestSha256" example:"abc123"`
	UpdateAvailable bool   `json:"updateAvailable" example:"false"`
	Online          bool   `json:"online" example:"true"`
}

type swaggerAgentDetailData struct {
	Agent swaggerAgentView `json:"agent"`
	Tasks []agentTask      `json:"tasks"`
}

type swaggerAgentUpdateRequest struct {
	AutoUpdate bool `json:"autoUpdate" example:"true"`
}

type swaggerPushAgentUpdatesRequest struct {
	Platform string `json:"platform" example:"linux"`
	Arch     string `json:"arch" example:"amd64"`
	All      *bool  `json:"all" example:"true"`
	IPs      string `json:"ips" example:"10.0.0.0/8,127.0.0.1"`
}

type swaggerPushAgentUpdateResult struct {
	AgentID       int64  `json:"agentId" example:"1"`
	Hostname      string `json:"hostname" example:"nginx-01"`
	IP            string `json:"ip" example:"192.0.2.10"`
	Arch          string `json:"arch" example:"amd64"`
	AgentVersion  string `json:"agentVersion" example:"1.0.0"`
	TargetVersion string `json:"targetVersion" example:"1.0.1"`
	Status        string `json:"status" example:"pushed"`
	Message       string `json:"message" example:"更新任务已下发，等待 Agent 重启"`
}

type swaggerAgentPushData struct {
	Platform string                         `json:"platform" example:"linux"`
	Arch     string                         `json:"arch" example:"amd64"`
	Total    int                            `json:"total" example:"2"`
	Pushed   int                            `json:"pushed" example:"1"`
	Skipped  int                            `json:"skipped" example:"1"`
	Failed   int                            `json:"failed" example:"0"`
	Results  []swaggerPushAgentUpdateResult `json:"results"`
}

type swaggerAgentListResponse struct {
	Code    int                `json:"code" example:"0"`
	Message string             `json:"message" example:"ok"`
	Data    []swaggerAgentView `json:"data"`
}

type swaggerAgentDetailResponse struct {
	Code    int                    `json:"code" example:"0"`
	Message string                 `json:"message" example:"ok"`
	Data    swaggerAgentDetailData `json:"data"`
}

type swaggerAgentResponse struct {
	Code    int    `json:"code" example:"0"`
	Message string `json:"message" example:"ok"`
	Data    agent  `json:"data"`
}

type swaggerAgentPushResponse struct {
	Code    int                  `json:"code" example:"0"`
	Message string               `json:"message" example:"ok"`
	Data    swaggerAgentPushData `json:"data"`
}

type swaggerMessageData struct {
	Message string `json:"message" example:"更新任务已下发"`
}

type swaggerAgentPushSingleResponse struct {
	Code    int                `json:"code" example:"0"`
	Message string             `json:"message" example:"ok"`
	Data    swaggerMessageData `json:"data"`
}

type swaggerAgentBinaryListResponse struct {
	Code    int           `json:"code" example:"0"`
	Message string        `json:"message" example:"ok"`
	Data    []agentBinary `json:"data"`
}

type swaggerAgentBinaryResponse struct {
	Code    int         `json:"code" example:"0"`
	Message string      `json:"message" example:"ok"`
	Data    agentBinary `json:"data"`
}

type swaggerCreateAgentTokenRequest struct {
	Name     string `json:"name" example:"nginx-01"`
	Hostname string `json:"hostname" example:"nginx-01"`
	Token    string `json:"token" example:"token-value-1234567890"`
}

type swaggerUpdateAgentTokenRequest struct {
	Name     *string `json:"name" example:"nginx-01"`
	Hostname *string `json:"hostname" example:"nginx-01"`
	Enabled  *bool   `json:"enabled" example:"true"`
}

type swaggerAgentTokenListResponse struct {
	Code    int          `json:"code" example:"0"`
	Message string       `json:"message" example:"ok"`
	Data    []agentToken `json:"data"`
}

type swaggerAgentTokenResponse struct {
	Code    int        `json:"code" example:"0"`
	Message string     `json:"message" example:"ok"`
	Data    agentToken `json:"data"`
}

type swaggerClearAuditRequest struct {
	IDs []int64 `json:"ids" example:"1,2,3"`
}

type swaggerCreateAuditRequest struct {
	Module string `json:"module" example:"instances"`
	Action string `json:"action" example:"导出实例服务"`
	Target string `json:"target" example:"生产环境"`
	Detail string `json:"detail" example:"环境 生产环境 的所有实例服务（12 条）已导出"`
	Result string `json:"result" example:"success"`
}

type swaggerRecordedData struct {
	Recorded bool `json:"recorded" example:"true"`
}

type swaggerRecordedResponse struct {
	Code    int                 `json:"code" example:"0"`
	Message string              `json:"message" example:"ok"`
	Data    swaggerRecordedData `json:"data"`
}

type swaggerAuditData struct {
	Items    []auditLog `json:"items"`
	Total    int        `json:"total" example:"50"`
	AllTotal int        `json:"allTotal" example:"128"`
	Limit    int        `json:"limit" example:"50"`
	Offset   int        `json:"offset" example:"0"`
}

type swaggerAuditResponse struct {
	Code    int              `json:"code" example:"0"`
	Message string           `json:"message" example:"ok"`
	Data    swaggerAuditData `json:"data"`
}

type swaggerDeletedData struct {
	Deleted bool `json:"deleted" example:"true"`
}

type swaggerDeletedCountData struct {
	Deleted int64 `json:"deleted" example:"3"`
}

type swaggerDeletedResponse struct {
	Code    int                `json:"code" example:"0"`
	Message string             `json:"message" example:"ok"`
	Data    swaggerDeletedData `json:"data"`
}

type swaggerDeletedCountResponse struct {
	Code    int                     `json:"code" example:"0"`
	Message string                  `json:"message" example:"ok"`
	Data    swaggerDeletedCountData `json:"data"`
}

type swaggerHeartbeatData struct {
	AgentID      int64  `json:"agentId" example:"1"`
	ServerTime   string `json:"serverTime" example:"2026-12-04T02:18:10Z"`
	HeartbeatSec int    `json:"heartbeatSec" example:"30"`
}

type swaggerHeartbeatResponse struct {
	Code    int                  `json:"code" example:"0"`
	Message string               `json:"message" example:"ok"`
	Data    swaggerHeartbeatData `json:"data"`
}

type swaggerTaskResultRequest struct {
	OK     bool   `json:"ok" example:"true"`
	Result string `json:"result" example:"{\"changed\":true}"`
	Error  string `json:"error" example:""`
}

type swaggerAcceptedData struct {
	Accepted bool `json:"accepted" example:"true"`
}

type swaggerAcceptedResponse struct {
	Code    int                 `json:"code" example:"0"`
	Message string              `json:"message" example:"ok"`
	Data    swaggerAcceptedData `json:"data"`
}
