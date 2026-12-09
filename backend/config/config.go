// Package config 负责服务端运行参数加载与本地密钥管理。
package config

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config 是服务端启动参数。
type Config struct {
	Addr                  string
	DBPath                string
	AgentToken            string
	DataDir               string
	TaskTimeout           time.Duration
	NginxBackupKeep       int
	OfflineVerifyDelay    time.Duration
	OnlineVerifyDelay     time.Duration
	AuditLogRetentionDays int
	AccessAllowlist       []netip.Prefix
	AutoUpdate            bool
}

// Overrides 是命令行显式传入的启动参数，零值表示未设置。
type Overrides struct {
	Addr            string
	Port            string
	DBPath          string
	AgentToken      string
	TaskTimeoutSec  int
	NginxBackupKeep int
	AuditLogDays    int
	AccessAllowlist string
	AutoUpdate      bool
	AutoUpdateSet   bool
}

// Load 加载 .env、环境变量与默认值；envPath 非空时优先从该路径读取。
func Load(envPath string) (Config, error) {
	loadDotEnvIfPresent(envPath)
	addr := strings.TrimSpace(os.Getenv("ADDR"))
	if addr == "" {
		port := strings.TrimSpace(os.Getenv("PORT"))
		if port == "" {
			port = "8080"
		}
		addr = "127.0.0.1:" + port
	}

	dbPath := strings.TrimSpace(os.Getenv("DB_PATH"))
	if dbPath == "" {
		dbPath = filepath.Join("data", "nacos_switch.db")
	}
	dataDir := filepath.Dir(dbPath)
	if dataDir == "." || dataDir == "" {
		dataDir = "data"
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return Config{}, fmt.Errorf("create data directory: %w", err)
	}

	taskTimeoutSec, err := intEnv("TASK_TIMEOUT_SEC", 60, 5, 600)
	if err != nil {
		return Config{}, err
	}
	nginxBackupKeep, err := intEnv("NGINX_BACKUP_KEEP", 20, 1, 200)
	if err != nil {
		return Config{}, err
	}
	offlineVerifyDelaySec, err := intEnv("OFFLINE_VERIFY_DELAY_SEC", 30, 0, 600)
	if err != nil {
		return Config{}, err
	}
	onlineVerifyDelaySec, err := intEnv("ONLINE_VERIFY_DELAY_SEC", 30, 0, 600)
	if err != nil {
		return Config{}, err
	}
	auditLogRetentionDays, err := intEnv("AUDIT_LOG_DAYS", 180, 1, 3650)
	if err != nil {
		return Config{}, err
	}
	accessAllowlist, err := allowlistEnv("ACCESS_ALLOWLIST")
	if err != nil {
		return Config{}, err
	}
	autoUpdate, err := boolEnv("AUTO_UPDATE", false)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Addr:                  addr,
		DBPath:                dbPath,
		AgentToken:            strings.TrimSpace(os.Getenv("AGENT_TOKEN")),
		DataDir:               dataDir,
		TaskTimeout:           time.Duration(taskTimeoutSec) * time.Second,
		NginxBackupKeep:       nginxBackupKeep,
		OfflineVerifyDelay:    time.Duration(offlineVerifyDelaySec) * time.Second,
		OnlineVerifyDelay:     time.Duration(onlineVerifyDelaySec) * time.Second,
		AuditLogRetentionDays: auditLogRetentionDays,
		AccessAllowlist:       accessAllowlist,
		AutoUpdate:            autoUpdate,
	}, nil
}

// ApplyOverrides 在环境变量与 .env 之上应用命令行显式参数并校验取值。
func ApplyOverrides(cfg *Config, overrides Overrides) error {
	if addr := strings.TrimSpace(overrides.Addr); addr != "" {
		cfg.Addr = addr
	} else if port := strings.TrimSpace(overrides.Port); port != "" {
		cfg.Addr = "127.0.0.1:" + port
	}
	if dbPath := strings.TrimSpace(overrides.DBPath); dbPath != "" {
		cfg.DBPath = dbPath
		cfg.DataDir = filepath.Dir(dbPath)
		if cfg.DataDir == "." || cfg.DataDir == "" {
			cfg.DataDir = "data"
		}
	}
	if token := strings.TrimSpace(overrides.AgentToken); token != "" {
		cfg.AgentToken = token
	}
	if overrides.TaskTimeoutSec != 0 {
		if err := validateIntRange("TASK_TIMEOUT_SEC", overrides.TaskTimeoutSec, 5, 600); err != nil {
			return err
		}
		cfg.TaskTimeout = time.Duration(overrides.TaskTimeoutSec) * time.Second
	}
	if overrides.NginxBackupKeep != 0 {
		if err := validateIntRange("NGINX_BACKUP_KEEP", overrides.NginxBackupKeep, 1, 200); err != nil {
			return err
		}
		cfg.NginxBackupKeep = overrides.NginxBackupKeep
	}
	if overrides.AuditLogDays != 0 {
		if err := validateIntRange("AUDIT_LOG_DAYS", overrides.AuditLogDays, 1, 3650); err != nil {
			return err
		}
		cfg.AuditLogRetentionDays = overrides.AuditLogDays
	}
	if raw := strings.TrimSpace(overrides.AccessAllowlist); raw != "" {
		prefixes, err := parseAllowlist(raw)
		if err != nil {
			return fmt.Errorf("ACCESS_ALLOWLIST %w", err)
		}
		cfg.AccessAllowlist = prefixes
	}
	if overrides.AutoUpdateSet {
		cfg.AutoUpdate = overrides.AutoUpdate
	}
	return nil
}

func intEnv(name string, fallback, min, max int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", name, min, max)
	}
	if err := validateIntRange(name, value, min, max); err != nil {
		return 0, err
	}
	return value, nil
}

func validateIntRange(name string, value, min, max int) error {
	if value < min || value > max {
		return fmt.Errorf("%s must be an integer between %d and %d", name, min, max)
	}
	return nil
}

func boolEnv(name string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	switch strings.ToLower(raw) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be true or false", name)
	}
}

func allowlistEnv(name string) ([]netip.Prefix, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return nil, nil
	}
	prefixes, err := parseAllowlist(raw)
	if err != nil {
		return nil, fmt.Errorf("%s %w", name, err)
	}
	return prefixes, nil
}

func parseAllowlist(raw string) ([]netip.Prefix, error) {
	parts := strings.Split(raw, ",")
	result := make([]netip.Prefix, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			return nil, fmt.Errorf("must not contain empty entries")
		}
		if strings.Contains(item, "/") {
			prefix, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, fmt.Errorf("contains invalid CIDR %q: %w", item, err)
			}
			result = append(result, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("contains invalid IP or CIDR %q: %w", item, err)
		}
		result = append(result, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return result, nil
}

func loadDotEnvIfPresent(customPath string) {
	seen := map[string]struct{}{}
	candidates := make([]string, 0, 4)
	if value := strings.TrimSpace(customPath); value != "" {
		candidates = append(candidates, value)
	}
	candidates = append(candidates, ".env", filepath.Join("backend", ".env"))
	if executable, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), ".env"))
	}
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		if _, exists := seen[candidate]; exists {
			continue
		}
		seen[candidate] = struct{}{}
		if _, err := os.Stat(candidate); err == nil {
			loadDotEnvFile(candidate)
			return
		}
	}
}

func loadDotEnvFile(path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
}
