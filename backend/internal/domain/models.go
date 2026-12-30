// Package domain 定义服务端跨层使用的数据模型。
package domain

import "strings"

// BatchPlan 描述某个环境下每个服务的固定分批地址。
type BatchPlan map[string][][]string

// BatchGroupState 描述某个服务当前允许操作的批次。
type BatchGroupState struct {
	CurrentGroup int    `json:"currentGroup"`
	Phase        string `json:"phase"`
}

// BatchPlanState 保存某个环境各服务的批次进度。
type BatchPlanState map[string]BatchGroupState

// BatchBundle 描述一个分批服务联动组。
type BatchBundle struct {
	Name     string   `json:"name,omitempty"`
	Services []string `json:"services"`
}

// SpugAppBinding 描述环境在某个 Spug 应用下绑定的服务与发布配置。
type SpugAppBinding struct {
	AppID          int64            `json:"appId"`
	ServiceDeploys map[string]int64 `json:"serviceDeploys"`
}

// Environment 是保存到 SQLite 的 Nacos 环境配置。
type Environment struct {
	ID                       int64             `json:"id"`
	Name                     string            `json:"name"`
	Version                  string            `json:"version"`
	ServerURL                string            `json:"serverUrl"`
	Namespace                string            `json:"namespace"`
	Group                    string            `json:"group"`
	Cluster                  string            `json:"cluster"`
	Username                 string            `json:"username"`
	Password                 string            `json:"password,omitempty"`
	PasswordCipher           string            `json:"-"`
	HasPassword              bool              `json:"hasPassword"`
	AccessToken              string            `json:"accessToken,omitempty"`
	AccessTokenCipher        string            `json:"-"`
	HasToken                 bool              `json:"hasToken"`
	Parallel                 int               `json:"parallel"`
	NginxTargetID            *int64            `json:"nginxTargetId"`
	NginxTargetIDs           []int64           `json:"nginxTargetIds"`
	VerifyBufferSec          int               `json:"verifyBufferSec,omitempty"`
	VerifyIntervalSec        int               `json:"verifyIntervalSec,omitempty"`
	VerifyMaxAttempts        int               `json:"verifyMaxAttempts,omitempty"`
	OfflineVerifyBufferSec   int               `json:"offlineVerifyBufferSec"`
	OfflineVerifyIntervalSec int               `json:"offlineVerifyIntervalSec"`
	OfflineVerifyMaxAttempts int               `json:"offlineVerifyMaxAttempts"`
	OfflineVerifyMultiplier  int               `json:"offlineVerifyMultiplier"`
	OnlineVerifyIntervalSec  int               `json:"onlineVerifyIntervalSec"`
	OnlineVerifyMaxAttempts  int               `json:"onlineVerifyMaxAttempts"`
	BatchPlan                BatchPlan         `json:"batchPlan,omitempty"`
	BatchPlanState           BatchPlanState    `json:"-"`
	BatchBundles             []BatchBundle     `json:"batchBundles,omitempty"`
	HasBatchPlan             bool              `json:"hasBatchPlan"`
	HasBatchBundles          bool              `json:"hasBatchBundles"`
	SpugAppID                *int64            `json:"spugAppId,omitempty"`
	SpugDeployMap            map[string]int64  `json:"spugDeployMap,omitempty"`
	SpugBindings             []SpugAppBinding  `json:"spugBindings,omitempty"`
	SpugHostAliases          map[string]string `json:"spugHostAliases,omitempty"`
	SpugRequireOffline       bool              `json:"spugRequireOffline"`
	SpugPollIntervalSec      int               `json:"spugPollIntervalSec"`
	SpugPollMaxMinutes       int               `json:"spugPollMaxMinutes"`
	HasSpugBinding           bool              `json:"hasSpugBinding"`
	Enabled                  bool              `json:"enabled"`
	SortOrder                int               `json:"sortOrder"`
	Remark                   string            `json:"remark"`
	CreatedAt                string            `json:"createdAt"`
	UpdatedAt                string            `json:"updatedAt"`
}

// SpugConfig 是保存到 SQLite 的 Spug 连接配置。
type SpugConfig struct {
	BaseURL           string `json:"baseUrl"`
	Username          string `json:"username"`
	PasswordCipher    string `json:"-"`
	Version           string `json:"version"`
	Enabled           bool   `json:"enabled"`
	CacheMinutes      int    `json:"cacheMinutes"`
	RequestTimeoutSec int    `json:"requestTimeoutSec"`
	HasPassword       bool   `json:"hasPassword"`
	LastCheckAt       string `json:"lastCheckAt"`
	UpdatedAt         string `json:"updatedAt"`
}

// SpugReleaseLink 记录一次 Nacos 批次与 Spug 发布申请的关联。
type SpugReleaseLink struct {
	ID          int64   `json:"id"`
	EnvID       int64   `json:"envId"`
	OperationID int64   `json:"operationId"`
	AppID       int64   `json:"appId"`
	DeployID    int64   `json:"deployId"`
	RequestID   int64   `json:"requestId"`
	HostIDs     []int64 `json:"hostIds"`
	Version     string  `json:"version"`
	Status      string  `json:"status"`
	OperatorIP  string  `json:"operatorIp"`
	CreatedAt   string  `json:"createdAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

// SpugReleaseMonitor 跟踪一次自动执行发布的状态与 nginx 恢复进度。
type SpugReleaseMonitor struct {
	ID             int64    `json:"id"`
	BatchID        string   `json:"batchId"`
	EnvID          int64    `json:"envId"`
	EnvName        string   `json:"envName"`
	OperationID    int64    `json:"operationId"`
	RequestID      int64    `json:"requestId"`
	ServiceNames   []string `json:"serviceNames"`
	Addresses      []string `json:"addresses"`
	NginxTargetIDs []int64  `json:"nginxTargetIds"`
	ReleaseStatus  string   `json:"releaseStatus"`
	RestoreStatus  string   `json:"restoreStatus"`
	Mode           string   `json:"mode"`
	Attempts       int      `json:"attempts"`
	LastStatus     string   `json:"lastStatus"`
	LastError      string   `json:"lastError"`
	PollInterval   int      `json:"pollIntervalSec"`
	DeadlineAt     string   `json:"deadlineAt"`
	LastPollAt     string   `json:"lastPollAt"`
	CreatedAt      string   `json:"createdAt"`
	UpdatedAt      string   `json:"updatedAt"`
	FinishedAt     string   `json:"finishedAt"`
}

// NginxTarget 是某个 Agent 上的一份 nginx 配置目标。
type NginxTarget struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	AgentID     int64  `json:"agentId"`
	AgentName   string `json:"agentName"`
	AgentStatus string `json:"agentStatus"`
	ConfPath    string `json:"confPath"`
	Enabled     bool   `json:"enabled"`
	Remark      string `json:"remark"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// Agent 是注册到服务端的 nginx Agent。
type Agent struct {
	ID          int64             `json:"id"`
	UUID        string            `json:"uuid"`
	Hostname    string            `json:"hostname"`
	Platform    string            `json:"platform"`
	Arch        string            `json:"arch"`
	Version     string            `json:"version"`
	IP          string            `json:"ip"`
	Role        string            `json:"role"`
	Roles       []string          `json:"roles"`
	ServiceLogs map[string]string `json:"serviceLogs,omitempty"`
	LogPaths    []string          `json:"logPaths"`
	IPs         []string          `json:"ips"`
	Status      string            `json:"status"`
	AutoUpdate  bool              `json:"autoUpdate"`
	LastSeenAt  string            `json:"lastSeenAt"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
}

// HasRole 判断 Agent 是否具备指定角色，旧数据回退到单角色字段。
func (a Agent) HasRole(role string) bool {
	role = strings.ToLower(strings.TrimSpace(role))
	if role == "" {
		return false
	}
	if len(a.Roles) > 0 {
		for _, item := range a.Roles {
			if strings.ToLower(strings.TrimSpace(item)) == role {
				return true
			}
		}
		return false
	}
	current := strings.ToLower(strings.TrimSpace(a.Role))
	if current == "" {
		current = "nginx"
	}
	return current == role
}

// AgentToken 是 Agent 首次注册使用的访问令牌。
type AgentToken struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Token      string `json:"token"`
	Hostname   string `json:"hostname"`
	Enabled    bool   `json:"enabled"`
	LastSeenAt string `json:"lastSeenAt"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// AgentBinary 是服务端托管的 Agent 二进制。
type AgentBinary struct {
	ID        int64  `json:"id"`
	Platform  string `json:"platform"`
	Arch      string `json:"arch"`
	Version   string `json:"version"`
	GoVersion string `json:"goVersion"`
	FileName  string `json:"fileName"`
	FilePath  string `json:"-"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	CreatedAt string `json:"createdAt"`
}

// AgentTask 记录下发给 Agent 的任务与回执。
type AgentTask struct {
	ID         int64  `json:"id"`
	TaskKey    string `json:"taskKey"`
	AgentID    int64  `json:"agentId"`
	Type       string `json:"type"`
	Payload    string `json:"payload"`
	Status     string `json:"status"`
	Result     string `json:"result"`
	Error      string `json:"error"`
	OperatorIP string `json:"operatorIp"`
	CreatedAt  string `json:"createdAt"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
}

// NginxTargetRef 是批次快照中记录的一个 nginx 目标。
type NginxTargetRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// NginxMatched 是 Agent 返回的单条变更目标。
type NginxMatched struct {
	Kind      string `json:"kind"`
	LineStart int    `json:"lineStart"`
	LineEnd   int    `json:"lineEnd"`
}

// NginxTargetResult 是单个 nginx 目标在一次实例操作中的结果。
type NginxTargetResult struct {
	TargetID   int64          `json:"targetId"`
	TargetName string         `json:"targetName"`
	Result     string         `json:"result"`
	Message    string         `json:"message"`
	Changed    bool           `json:"changed"`
	BackupFile string         `json:"backupFile"`
	Matched    []NginxMatched `json:"matched"`
}

// NormalizeNginxTargetIDs 合并兼容字段并去重。
func NormalizeNginxTargetIDs(ids []int64, single *int64) []int64 {
	result := make([]int64, 0, len(ids)+1)
	seen := make(map[int64]bool, len(ids)+1)
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	if len(result) == 0 && single != nil && *single > 0 {
		result = append(result, *single)
	}
	return result
}

// PrimaryNginxTargetID 返回目标列表中的第一个 ID。
func PrimaryNginxTargetID(ids []int64) *int64 {
	if len(ids) == 0 {
		return nil
	}
	id := ids[0]
	return &id
}

// Operation 是一次批量上下线批次。
type Operation struct {
	ID                  int64            `json:"id"`
	EnvID               int64            `json:"envId"`
	EnvName             string           `json:"envName"`
	Action              string           `json:"action"`
	NginxTargetID       *int64           `json:"nginxTargetId"`
	NginxTarget         string           `json:"nginxTarget"`
	NginxTargetIDs      []int64          `json:"nginxTargetIds"`
	NginxTargets        []NginxTargetRef `json:"nginxTargets"`
	SourceIP            string           `json:"sourceIp"`
	Note                string           `json:"note"`
	Total               int              `json:"total"`
	Success             int              `json:"success"`
	Skipped             int              `json:"skipped"`
	Failed              int              `json:"failed"`
	Status              string           `json:"status"`
	Message             string           `json:"message"`
	VerifyStatus        string           `json:"verifyStatus"`
	VerifyMessage       string           `json:"verifyMessage"`
	VerifyPhase         string           `json:"verifyPhase"`
	VerifyRound         int              `json:"verifyRound"`
	VerifyBufferSec     int              `json:"verifyBufferSec"`
	VerifyIntervalSec   int              `json:"verifyIntervalSec"`
	VerifyMaxAttempts   int              `json:"verifyMaxAttempts"`
	VerifyTotalAttempts int              `json:"verifyTotalAttempts"`
	VerifyStartedAt     string           `json:"verifyStartedAt"`
	VerifyFinishedAt    string           `json:"verifyFinishedAt"`
	VerifyDeadlineAt    string           `json:"verifyDeadlineAt"`
	RemainingSec        int              `json:"remainingSec"`
	StartedAt           string           `json:"startedAt"`
	FinishedAt          string           `json:"finishedAt"`
}

// OperationTrendPoint 是某一天的批次状态统计。
type OperationTrendPoint struct {
	Date    string `json:"date"`
	Success int    `json:"success"`
	Partial int    `json:"partial"`
	Failed  int    `json:"failed"`
	Running int    `json:"running"`
}

// OperationItem 是批次中的单个实例结果。
type OperationItem struct {
	ID            int64               `json:"id"`
	OperationID   int64               `json:"operationId"`
	ServiceName   string              `json:"serviceName"`
	IP            string              `json:"ip"`
	Port          int                 `json:"port"`
	Cluster       string              `json:"cluster"`
	PrevEnabled   bool                `json:"prevEnabled"`
	Result        string              `json:"result"`
	NginxResult   string              `json:"nginxResult"`
	NginxResults  []NginxTargetResult `json:"nginxResults"`
	Message       string              `json:"message"`
	VerifyResult  string              `json:"verifyResult"`
	VerifyMessage string              `json:"verifyMessage"`
	VerifyRound   int                 `json:"verifyRound"`
	VerifyPath    string              `json:"verifyPath"`
	DurationMS    int64               `json:"durationMs"`
}

// NginxChange 记录一次 nginx 地址注释或恢复。
type NginxChange struct {
	ID          int64  `json:"id"`
	TargetID    int64  `json:"targetId"`
	OperationID *int64 `json:"operationId"`
	Address     string `json:"address"`
	Kind        string `json:"kind"`
	LineStart   int    `json:"lineStart"`
	LineEnd     int    `json:"lineEnd"`
	BackupFile  string `json:"backupFile"`
	State       string `json:"state"`
	CreatedAt   string `json:"createdAt"`
	RestoredAt  string `json:"restoredAt"`
}

// AuditLog 是配置与操作审计记录。
type AuditLog struct {
	ID          int64  `json:"id"`
	At          string `json:"at"`
	Module      string `json:"module"`
	IP          string `json:"ip"`
	Action      string `json:"action"`
	Target      string `json:"target"`
	Detail      string `json:"detail"`
	Result      string `json:"result"`
	OperationID int64  `json:"operationId"`
}
