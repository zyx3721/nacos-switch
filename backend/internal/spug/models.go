// Package spug 封装 Spug 发布系统 HTTP API 与 3.x/4.x 版本差异。
package spug

import (
	"encoding/json"
	"strings"
)

// App 是 Spug 应用。
type App struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Key  string `json:"key"`
	Desc string `json:"desc"`
}

// Environment 是 Spug 发布环境。
type Environment struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Key  string `json:"key"`
	Desc string `json:"desc"`
}

// Deploy 是 Spug 发布配置。
type Deploy struct {
	ID        int64   `json:"id"`
	App       int64   `json:"app_id"`
	Env       int64   `json:"env_id"`
	HostIDs   []int64 `json:"host_ids"`
	Extend    string  `json:"extend"`
	IsAudit   bool    `json:"is_audit"`
	AppName   string  `json:"app_name"`
	AppKey    string  `json:"app_key"`
	EnvName   string  `json:"env_name"`
	RstNotify any     `json:"rst_notify"`
}

// Host 是 Spug 主机。
type Host struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Hostname         string  `json:"hostname"`
	Port             int     `json:"port"`
	Desc             string  `json:"desc"`
	GroupIDs         []int64 `json:"group_ids"`
	PrivateIPAddress any     `json:"private_ip_address"`
	PublicIPAddress  any     `json:"public_ip_address"`
}

// Commit 是分支上的提交记录。
type Commit struct {
	ID      string `json:"id"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Message string `json:"message"`
}

// Tag 是标签信息。
type Tag struct {
	ID      string `json:"id"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Message string `json:"message"`
}

// Versions 是发布配置可用的分支与标签。
type Versions struct {
	Branches map[string][]Commit `json:"branches"`
	Tags     map[string]Tag      `json:"tags"`
}

// Output 是发布申请详情中单台主机或构建步骤的日志。
type Output struct {
	ID     any             `json:"id"`
	Title  string          `json:"title"`
	Step   int             `json:"step"`
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
}

// Request 是 Spug 发布申请。
type Request struct {
	ID           int64             `json:"id"`
	DeployID     int64             `json:"deploy_id"`
	AppID        int64             `json:"app_id"`
	EnvID        int64             `json:"env_id"`
	Name         string            `json:"name"`
	Status       string            `json:"status"`
	StatusAlias  string            `json:"status_alias"`
	Version      string            `json:"version"`
	AppName      string            `json:"app_name"`
	EnvName      string            `json:"env_name"`
	HostIDs      []int64           `json:"host_ids"`
	Extra        any               `json:"extra"`
	DeployStatus map[string]any    `json:"deploy_status"`
	FailHostIDs  []int64           `json:"fail_host_ids"`
	Outputs      map[string]Output `json:"outputs"`
}

// Capabilities 描述某个 Spug 主版本支持的能力。
type Capabilities struct {
	SupportsGray        bool `json:"supportsGray"`
	SupportsFailRetry   bool `json:"supportsFailRetry"`
	HasDeployStatus     bool `json:"hasDeployStatus"`
	HasFailHostIDs      bool `json:"hasFailHostIDs"`
	ExecuteReturnsToken bool `json:"executeReturnsToken"`
}

// VersionInfo 是连接探测结果。
type VersionInfo struct {
	Family       string       `json:"family"`
	Endpoint     string       `json:"endpoint"`
	Capabilities Capabilities `json:"capabilities"`
}

// CreateRequestInput 是创建发布申请的入参。
type CreateRequestInput struct {
	DeployID     int64
	Name         string
	Desc         string
	HostIDs      []int64
	Kind         string
	Branch       string
	Commit       string
	Tag          string
	RepositoryID int64
	Extra        map[string]any
	Version      string
}

// Config 是 Spug 连接配置。
type Config struct {
	BaseURL    string
	Username   string
	Password   string
	Version    string
	TimeoutSec int
}

// NormalizeConfig 清理并补全配置默认值。
func NormalizeConfig(cfg Config) Config {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	cfg.Username = strings.TrimSpace(cfg.Username)
	cfg.Version = strings.ToLower(strings.TrimSpace(cfg.Version))
	switch cfg.Version {
	case "3.x", "4.x":
	default:
		cfg.Version = "auto"
	}
	if cfg.TimeoutSec <= 0 {
		cfg.TimeoutSec = DefaultRequestTimeoutSeconds
	}
	return cfg
}

// HostAddresses 返回主机可匹配的地址集合，兼容字符串与数组两种返回。
func (h Host) HostAddresses() []string {
	result := make([]string, 0, 5)
	result = append(result, strings.TrimSpace(h.Hostname), strings.TrimSpace(h.Name))
	result = append(result, stringValues(h.PrivateIPAddress)...)
	result = append(result, stringValues(h.PublicIPAddress)...)
	return result
}

func stringValues(value any) []string {
	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return nil
		}
		return []string{text}
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				result = append(result, strings.TrimSpace(text))
			}
		}
		return result
	default:
		return nil
	}
}

func capabilitiesFor(family string) Capabilities {
	if family == "4.x" {
		return Capabilities{
			SupportsGray:        true,
			SupportsFailRetry:   true,
			HasDeployStatus:     true,
			HasFailHostIDs:      false,
			ExecuteReturnsToken: true,
		}
	}
	return Capabilities{
		SupportsGray:        false,
		SupportsFailRetry:   true,
		HasDeployStatus:     false,
		HasFailHostIDs:      true,
		ExecuteReturnsToken: false,
	}
}
