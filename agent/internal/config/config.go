// Package config 负责 Agent 本地配置的加载、默认值与持久化。
package config

import (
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
var Version = "1.2.0"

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
	Role         string            `json:"role"`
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
		Role:         "nginx",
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
	c.Role = strings.ToLower(strings.TrimSpace(c.Role))
	if c.Role == "" {
		c.Role = "nginx"
	}
	if c.Role != "nginx" && c.Role != "service" {
		return fmt.Errorf("role 必须是 nginx 或 service")
	}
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
	if c.Role == "service" && len(c.ServiceLogs) == 0 {
		return fmt.Errorf("service 角色必须配置至少一个 serviceLogs")
	}
	if c.Role == "nginx" {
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
