// Package config 负责 Agent 本地配置的加载、默认值与持久化。
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Version 是 Agent 版本号，可通过 -ldflags -X 注入，上传二进制时与服务端版本比较。
var Version = "1.2.5"

// RoleSet 是 Agent 角色集合，兼容配置文件中的字符串与字符串数组。
type RoleSet []string

// UnmarshalJSON 接受单个角色字符串或字符串数组。
func (r *RoleSet) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*r = nil
		return nil
	}
	if data[0] == '[' {
		var roles []string
		if err := json.Unmarshal(data, &roles); err != nil {
			return fmt.Errorf("role 必须是字符串或字符串数组: %w", err)
		}
		if len(roles) == 0 {
			return fmt.Errorf("role 数组不能为空")
		}
		*r = roles
		return nil
	}
	var role string
	if err := json.Unmarshal(data, &role); err != nil {
		return fmt.Errorf("role 必须是字符串或字符串数组: %w", err)
	}
	if strings.TrimSpace(role) == "" {
		*r = nil
		return nil
	}
	*r = []string{role}
	return nil
}

// ParseRoles 解析命令行或环境变量中的角色，支持逗号分隔与 JSON 数组。
func ParseRoles(value string) (RoleSet, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if strings.HasPrefix(value, "[") {
		var roles []string
		if err := json.Unmarshal([]byte(value), &roles); err != nil {
			return nil, fmt.Errorf("role 必须是字符串或字符串数组: %w", err)
		}
		if len(roles) == 0 {
			return nil, fmt.Errorf("role 数组不能为空")
		}
		return RoleSet(roles), nil
	}
	parts := strings.Split(value, ",")
	roles := make(RoleSet, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			roles = append(roles, part)
		}
	}
	if len(roles) == 0 {
		return nil, fmt.Errorf("role 不能为空")
	}
	return roles, nil
}

// Has 判断角色集合是否包含指定角色。
func (r RoleSet) Has(role string) bool {
	role = strings.ToLower(strings.TrimSpace(role))
	for _, item := range r {
		if strings.ToLower(strings.TrimSpace(item)) == role {
			return true
		}
	}
	return false
}

// Primary 返回兼容旧协议的主角色，包含 nginx 时优先 nginx。
func (r RoleSet) Primary() string {
	if r.Has("nginx") {
		return "nginx"
	}
	if r.Has("service") {
		return "service"
	}
	return "nginx"
}

// String 返回逗号分隔的角色文本。
func (r RoleSet) String() string {
	return strings.Join(r, ",")
}

// normalizeRoles 校验、去重并固定角色顺序。
func normalizeRoles(roles RoleSet) (RoleSet, error) {
	if len(roles) == 0 {
		return RoleSet{"nginx"}, nil
	}
	seen := make(map[string]bool, len(roles))
	for _, raw := range roles {
		role := strings.ToLower(strings.TrimSpace(raw))
		if role == "" {
			continue
		}
		if role != "nginx" && role != "service" {
			return nil, fmt.Errorf("role 必须是 nginx 或 service，当前值: %s", raw)
		}
		seen[role] = true
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("role 不能为空")
	}
	normalized := make(RoleSet, 0, 2)
	if seen["nginx"] {
		normalized = append(normalized, "nginx")
	}
	if seen["service"] {
		normalized = append(normalized, "service")
	}
	return normalized, nil
}

// ParseServiceLogs 解析 serviceLogs JSON 对象。
func ParseServiceLogs(value string) (map[string]string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	var logs map[string]string
	if err := json.Unmarshal([]byte(value), &logs); err != nil {
		return nil, fmt.Errorf("serviceLogs 必须是 JSON 对象: %w", err)
	}
	return logs, nil
}

// Config 是 Agent 本地配置。
type Config struct {
	ServerURL    string            `json:"serverUrl"`
	Token        string            `json:"token"`
	Hostname     string            `json:"hostname"`
	HeartbeatSec int               `json:"heartbeatSec"`
	Roles        RoleSet           `json:"role"`
	ServiceLogs  map[string]string `json:"serviceLogs"`
	LogFile      string            `json:"logFile"`
	LogMaxMB     int               `json:"logMaxMb"`
	LogBackups   int               `json:"logBackups"`
	path         string
}

// Default 返回带默认值的配置。
func Default() Config {
	return Config{
		HeartbeatSec: 30,
		Roles:        RoleSet{"nginx"},
		LogMaxMB:     10,
		LogBackups:   2,
	}
}

// Load 按显式路径、环境变量与默认位置加载配置；显式路径不存在时返回错误。
func Load(explicit string) (Config, error) {
	cfg := Default()
	path, err := resolvePath(explicit)
	if err != nil {
		return cfg, err
	}
	if path != "" {
		loaded, err := readFile(path)
		if err != nil {
			return cfg, err
		}
		cfg = loaded
		cfg.path = path
	}
	if err := cfg.Normalize(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// readFile 读取并严格解析配置文件，拒绝未知字段与多余内容。
func readFile(path string) (Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("读取配置文件失败: %w", err)
	}
	defer file.Close()
	var loaded Config
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&loaded); err != nil {
		return Config{}, fmt.Errorf("解析配置文件失败: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("解析配置文件失败: 存在多余内容")
	}
	return loaded, nil
}

// Path 返回当前配置文件路径。
func (c Config) Path() string {
	return c.path
}

// Normalize 规范化配置并校验服务端地址。
func (c *Config) Normalize() error {
	c.ServerURL = strings.TrimRight(strings.TrimSpace(c.ServerURL), "/")
	if c.ServerURL != "" {
		parsed, err := url.Parse(c.ServerURL)
		if err != nil {
			return fmt.Errorf("服务端地址无效: %w", err)
		}
		if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("服务端地址无效: 必须是 http 或 https 绝对地址")
		}
	}
	c.Token = strings.TrimSpace(c.Token)
	c.Hostname = strings.TrimSpace(c.Hostname)
	c.LogFile = strings.TrimSpace(c.LogFile)
	roles, err := normalizeRoles(c.Roles)
	if err != nil {
		return err
	}
	c.Roles = roles
	normalizedLogs := make(map[string]string, len(c.ServiceLogs))
	for service, path := range c.ServiceLogs {
		service = strings.TrimSpace(service)
		if service == "" {
			return fmt.Errorf("serviceLogs 中的服务名不能为空")
		}
		if len(service) > 128 {
			return fmt.Errorf("serviceLogs 服务名过长: %s", service)
		}
		if _, exists := normalizedLogs[service]; exists {
			return fmt.Errorf("serviceLogs 服务名重复: %s", service)
		}
		path = strings.TrimSpace(path)
		if path == "" {
			return fmt.Errorf("服务 %s 的日志路径不能为空", service)
		}
		if !isAbsoluteLogPath(path) {
			return fmt.Errorf("服务 %s 的日志路径必须是绝对路径: %s", service, path)
		}
		if strings.Contains(path, "..") {
			return fmt.Errorf("服务 %s 的日志路径不能包含 ..: %s", service, path)
		}
		if len(path) > 1024 {
			return fmt.Errorf("服务 %s 的日志路径过长", service)
		}
		normalizedLogs[service] = path
	}
	c.ServiceLogs = normalizedLogs
	if c.Roles.Has("service") && len(c.ServiceLogs) == 0 {
		return fmt.Errorf("service 角色必须配置至少一个 serviceLogs")
	}
	if !c.Roles.Has("service") {
		c.ServiceLogs = nil
	}
	if c.HeartbeatSec < 0 {
		return fmt.Errorf("heartbeatSec 不能为负数")
	}
	if c.LogMaxMB < 0 {
		return fmt.Errorf("logMaxMb 不能为负数")
	}
	if c.LogBackups < 0 {
		return fmt.Errorf("logBackups 不能为负数")
	}
	if c.HeartbeatSec == 0 {
		c.HeartbeatSec = 30
	}
	if c.LogMaxMB == 0 {
		c.LogMaxMB = 10
	}
	return nil
}

// isAbsoluteLogPath 判断 Linux 与 Windows 风格的绝对路径。
func isAbsoluteLogPath(value string) bool {
	if strings.HasPrefix(value, "/") {
		return true
	}
	if len(value) >= 3 && value[1] == ':' && (value[2] == '/' || value[2] == '\\') {
		first := value[0]
		return (first >= 'A' && first <= 'Z') || (first >= 'a' && first <= 'z')
	}
	return filepath.IsAbs(value)
}

// resolvePath 返回配置文件路径，显式路径不存在时返回错误。
func resolvePath(explicit string) (string, error) {
	explicit = strings.TrimSpace(explicit)
	if explicit == "" {
		explicit = strings.TrimSpace(os.Getenv("NS_CONFIG_FILE"))
	}
	if explicit != "" {
		absolute, err := filepath.Abs(explicit)
		if err != nil {
			return "", fmt.Errorf("解析配置文件路径失败: %w", err)
		}
		if _, err := os.Stat(absolute); err != nil {
			return "", fmt.Errorf("读取配置文件失败: %w", err)
		}
		return absolute, nil
	}
	candidates := make([]string, 0, 3)
	if executable, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), "config.json"))
	}
	candidates = append(candidates, "/etc/nacos-agent/config.json", "/etc/nacos-nginx-agent/config.json")
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", nil
}
