package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadExplicitEnvPath(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, "custom.env")
	dbPath := filepath.Join(dir, "custom.db")
	content := "ADDR=127.0.0.1:12345\nDB_PATH=" + dbPath + "\n"
	if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}
	unsetEnvForTest(t, "ADDR")
	unsetEnvForTest(t, "DB_PATH")

	cfg, err := Load(envFile)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Addr != "127.0.0.1:12345" || cfg.DBPath != dbPath {
		t.Fatalf("unexpected config: addr=%q db=%q", cfg.Addr, cfg.DBPath)
	}
}

func unsetEnvForTest(t *testing.T, name string) {
	t.Helper()
	previous, existed := os.LookupEnv(name)
	if err := os.Unsetenv(name); err != nil {
		t.Fatalf("unset %s: %v", name, err)
	}
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(name, previous)
			return
		}
		_ = os.Unsetenv(name)
	})
}

func TestIntEnv(t *testing.T) {
	t.Setenv("TEST_INT_ENV", "")
	if value, err := intEnv("TEST_INT_ENV", 60, 5, 600); err != nil || value != 60 {
		t.Fatalf("default = %d, err = %v", value, err)
	}

	t.Setenv("TEST_INT_ENV", "120")
	if value, err := intEnv("TEST_INT_ENV", 60, 5, 600); err != nil || value != 120 {
		t.Fatalf("value = %d, err = %v", value, err)
	}

	for _, raw := range []string{"4", "601", "abc"} {
		t.Setenv("TEST_INT_ENV", raw)
		if _, err := intEnv("TEST_INT_ENV", 60, 5, 600); err == nil {
			t.Fatalf("%q should be rejected", raw)
		}
	}
}

func TestBoolEnv(t *testing.T) {
	t.Setenv("TEST_BOOL_ENV", "")
	if value, err := boolEnv("TEST_BOOL_ENV", false); err != nil || value {
		t.Fatalf("default = %v, err = %v", value, err)
	}

	t.Setenv("TEST_BOOL_ENV", "TRUE")
	if value, err := boolEnv("TEST_BOOL_ENV", false); err != nil || !value {
		t.Fatalf("value = %v, err = %v", value, err)
	}

	t.Setenv("TEST_BOOL_ENV", "yes")
	if _, err := boolEnv("TEST_BOOL_ENV", false); err == nil {
		t.Fatal("yes should be rejected")
	}
}

func TestAllowlistEnv(t *testing.T) {
	t.Setenv("TEST_ALLOWLIST_ENV", "")
	if prefixes, err := allowlistEnv("TEST_ALLOWLIST_ENV"); err != nil || len(prefixes) != 0 {
		t.Fatalf("default prefixes = %v, err = %v", prefixes, err)
	}

	t.Setenv("TEST_ALLOWLIST_ENV", "10.0.0.0/8, 192.168.1.10, 2001:db8::/32")
	prefixes, err := allowlistEnv("TEST_ALLOWLIST_ENV")
	if err != nil {
		t.Fatalf("parse allowlist: %v", err)
	}
	if len(prefixes) != 3 {
		t.Fatalf("prefixes = %d, want 3", len(prefixes))
	}

	for _, raw := range []string{"10.0.0.0/8,,192.168.1.0/24", "not-a-cidr", "999.1.1.1"} {
		t.Setenv("TEST_ALLOWLIST_ENV", raw)
		if _, err := allowlistEnv("TEST_ALLOWLIST_ENV"); err == nil {
			t.Fatalf("%q should be rejected", raw)
		}
	}
}

func TestLoadOfflineVerifyDelay(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DB_PATH", filepath.Join(dir, "test.db"))
	envFile := filepath.Join(dir, "missing.env")
	cases := []struct {
		name    string
		raw     string
		want    time.Duration
		wantErr bool
	}{
		{name: "default", raw: "", want: 30 * time.Second},
		{name: "zero", raw: "0", want: 0},
		{name: "custom", raw: "45", want: 45 * time.Second},
		{name: "max", raw: "600", want: 600 * time.Second},
		{name: "negative", raw: "-1", wantErr: true},
		{name: "overflow", raw: "601", wantErr: true},
		{name: "invalid", raw: "abc", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OFFLINE_VERIFY_DELAY_SEC", tc.raw)
			cfg, err := Load(envFile)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("load config: %v", err)
			}
			if cfg.OfflineVerifyDelay != tc.want {
				t.Fatalf("offline verify delay = %v, want %v", cfg.OfflineVerifyDelay, tc.want)
			}
		})
	}
}

func TestLoadOnlineVerifyDelay(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DB_PATH", filepath.Join(dir, "test.db"))
	envFile := filepath.Join(dir, "missing.env")
	cases := []struct {
		name    string
		raw     string
		want    time.Duration
		wantErr bool
	}{
		{name: "default", raw: "", want: 30 * time.Second},
		{name: "zero", raw: "0", want: 0},
		{name: "custom", raw: "45", want: 45 * time.Second},
		{name: "max", raw: "600", want: 600 * time.Second},
		{name: "negative", raw: "-1", wantErr: true},
		{name: "overflow", raw: "601", wantErr: true},
		{name: "invalid", raw: "abc", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ONLINE_VERIFY_DELAY_SEC", tc.raw)
			cfg, err := Load(envFile)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("load config: %v", err)
			}
			if cfg.OnlineVerifyDelay != tc.want {
				t.Fatalf("online verify delay = %v, want %v", cfg.OnlineVerifyDelay, tc.want)
			}
		})
	}
}

func TestApplyOverrides(t *testing.T) {
	cfg := Config{
		Addr:                  "127.0.0.1:8080",
		DBPath:                "data/nacos_switch.db",
		DataDir:               "data",
		AgentToken:            "env-token",
		TaskTimeout:           60,
		NginxBackupKeep:       20,
		AuditLogRetentionDays: 180,
		AccessAllowlist:       nil,
		AutoUpdate:            false,
	}
	err := ApplyOverrides(&cfg, Overrides{
		Addr:            "127.0.0.1:9090",
		DBPath:          "custom/state.db",
		AgentToken:      "flag-token",
		TaskTimeoutSec:  120,
		NginxBackupKeep: 5,
		AuditLogDays:    30,
		AccessAllowlist: "10.0.0.0/8,192.168.1.10",
		AutoUpdate:      true,
		AutoUpdateSet:   true,
	})
	if err != nil {
		t.Fatalf("apply overrides: %v", err)
	}
	if cfg.Addr != "127.0.0.1:9090" || cfg.DBPath != "custom/state.db" || cfg.DataDir != "custom" {
		t.Fatalf("unexpected address or database: %+v", cfg)
	}
	if cfg.AgentToken != "flag-token" || cfg.TaskTimeout != 120*time.Second {
		t.Fatalf("unexpected agent settings: %+v", cfg)
	}
	if cfg.NginxBackupKeep != 5 || cfg.AuditLogRetentionDays != 30 || !cfg.AutoUpdate {
		t.Fatalf("unexpected limits: %+v", cfg)
	}
	if len(cfg.AccessAllowlist) != 2 {
		t.Fatalf("allowlist = %v, want 2 entries", cfg.AccessAllowlist)
	}
}

func TestApplyOverridesRejectsInvalidValues(t *testing.T) {
	cases := []Overrides{
		{TaskTimeoutSec: 4},
		{NginxBackupKeep: 201},
		{AuditLogDays: 3651},
		{AccessAllowlist: "not-a-cidr"},
	}
	for _, overrides := range cases {
		cfg := Config{}
		if err := ApplyOverrides(&cfg, overrides); err == nil {
			t.Fatalf("overrides %+v should be rejected", overrides)
		}
	}
}
