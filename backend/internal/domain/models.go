// Package domain 定义服务端跨层使用的数据模型。
package domain

// Environment 是保存到 SQLite 的 Nacos 环境配置。
type Environment struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	Version           string `json:"version"`
	ServerURL         string `json:"serverUrl"`
	Namespace         string `json:"namespace"`
	Group             string `json:"group"`
	Cluster           string `json:"cluster"`
	Username          string `json:"username"`
	Password          string `json:"password,omitempty"`
	PasswordCipher    string `json:"-"`
	HasPassword       bool   `json:"hasPassword"`
	AccessToken       string `json:"accessToken,omitempty"`
	AccessTokenCipher string `json:"-"`
	HasToken          bool   `json:"hasToken"`
	Parallel          int    `json:"parallel"`
	NginxTargetID     *int64 `json:"nginxTargetId"`
	Enabled           bool   `json:"enabled"`
	Remark            string `json:"remark"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`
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
	ID         int64  `json:"id"`
	UUID       string `json:"uuid"`
	Hostname   string `json:"hostname"`
	Platform   string `json:"platform"`
	Arch       string `json:"arch"`
	Version    string `json:"version"`
	IP         string `json:"ip"`
	Status     string `json:"status"`
	AutoUpdate bool   `json:"autoUpdate"`
	LastSeenAt string `json:"lastSeenAt"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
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

// Operation 是一次批量上下线批次。
type Operation struct {
	ID               int64  `json:"id"`
	EnvID            int64  `json:"envId"`
	EnvName          string `json:"envName"`
	Action           string `json:"action"`
	NginxTargetID    *int64 `json:"nginxTargetId"`
	NginxTarget      string `json:"nginxTarget"`
	SourceIP         string `json:"sourceIp"`
	Note             string `json:"note"`
	Total            int    `json:"total"`
	Success          int    `json:"success"`
	Skipped          int    `json:"skipped"`
	Failed           int    `json:"failed"`
	Status           string `json:"status"`
	Message          string `json:"message"`
	VerifyStatus     string `json:"verifyStatus"`
	VerifyMessage    string `json:"verifyMessage"`
	VerifyStartedAt  string `json:"verifyStartedAt"`
	VerifyFinishedAt string `json:"verifyFinishedAt"`
	RemainingSec     int    `json:"remainingSec"`
	StartedAt        string `json:"startedAt"`
	FinishedAt       string `json:"finishedAt"`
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
	ID            int64  `json:"id"`
	OperationID   int64  `json:"operationId"`
	ServiceName   string `json:"serviceName"`
	IP            string `json:"ip"`
	Port          int    `json:"port"`
	Cluster       string `json:"cluster"`
	PrevEnabled   bool   `json:"prevEnabled"`
	Result        string `json:"result"`
	NginxResult   string `json:"nginxResult"`
	Message       string `json:"message"`
	VerifyResult  string `json:"verifyResult"`
	VerifyMessage string `json:"verifyMessage"`
	DurationMS    int64  `json:"durationMs"`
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
