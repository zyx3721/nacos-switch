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
var Version = "1.0.2"

// Config 是 Agent 本地配置。
type Config struct {
	ServerURL    string `json:"serverUrl"`
	Token        string `json:"token"`
	Hostname     string `json:"hostname"`
	HeartbeatSec int    `json:"heartbeatSec"`
	LogFile      string `json:"logFile"`
	LogMaxMB     int    `json:"logMaxMb"`
	LogBackups   int    `json:"logBackups"`
	path         string
}

// Default 返回带默认值的配置。
func Default() Config {
	return Config{
		HeartbeatSec: 30,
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
	candidates := make([]string, 0, 2)
	if executable, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), "config.json"))
	}
	candidates = append(candidates, "/etc/nacos-nginx-agent/config.json")
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", nil
}
