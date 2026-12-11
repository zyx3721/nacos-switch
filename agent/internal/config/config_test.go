package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadExplicitMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")
	if _, err := Load(missing); err == nil {
		t.Fatal("missing explicit config should fail")
	}
}

func TestLoadExplicitFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	content := `{"serverUrl":"http://127.0.0.1:8080","token":"token-1234567890","heartbeatSec":15}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.ServerURL != "http://127.0.0.1:8080" || cfg.Token != "token-1234567890" || cfg.HeartbeatSec != 15 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.Path() != path {
		t.Fatalf("path = %q, want %q", cfg.Path(), path)
	}
}

func TestLoadEnvMissingFile(t *testing.T) {
	t.Setenv("NS_CONFIG_FILE", filepath.Join(t.TempDir(), "missing.json"))
	if _, err := Load(""); err == nil {
		t.Fatal("missing env config should fail")
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	content := `{"serverUrl":"http://127.0.0.1:8080","unknownField":1}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("unknown config field should fail")
	}
}

func TestNormalizeRejectsInvalidServerURL(t *testing.T) {
	for _, raw := range []string{"127.0.0.1:8080", "ftp://127.0.0.1", "http://"} {
		cfg := Default()
		cfg.ServerURL = raw
		if err := cfg.Normalize(); err == nil {
			t.Fatalf("server URL %q should fail", raw)
		}
	}
}

func TestNormalizeTrimsTrailingSlash(t *testing.T) {
	cfg := Default()
	cfg.ServerURL = " http://127.0.0.1:8080/ "
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("normalize config: %v", err)
	}
	if cfg.ServerURL != "http://127.0.0.1:8080" {
		t.Fatalf("server URL = %q", cfg.ServerURL)
	}
}

func TestLoadServiceLogs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	content := `{"serverUrl":"http://127.0.0.1:8080","token":"token-1234567890","role":"service","serviceLogs":{"demo-web":"/data/demo-web/logs/*.log","demo-api":"/data/demo-api/logs/default.log"}}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if len(cfg.ServiceLogs) != 2 {
		t.Fatalf("serviceLogs = %+v", cfg.ServiceLogs)
	}
	if cfg.ServiceLogs["demo-web"] != "/data/demo-web/logs/*.log" {
		t.Fatalf("demo-web path = %q", cfg.ServiceLogs["demo-web"])
	}
}

func TestNormalizeRejectsInvalidServiceLogs(t *testing.T) {
	cases := []struct {
		name string
		logs map[string]string
	}{
		{name: "empty service", logs: map[string]string{" ": "/data/logs/*.log"}},
		{name: "empty path", logs: map[string]string{"demo-web": " "}},
		{name: "relative path", logs: map[string]string{"demo-web": "logs/default.log"}},
		{name: "parent path", logs: map[string]string{"demo-web": "/data/../logs/default.log"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			cfg.Roles = RoleSet{"service"}
			cfg.ServiceLogs = tc.logs
			if err := cfg.Normalize(); err == nil {
				t.Fatalf("expected error for %+v", tc.logs)
			}
		})
	}
}

func TestNormalizeRequiresServiceLogsForServiceRole(t *testing.T) {
	cfg := Default()
	cfg.Roles = RoleSet{"service"}
	if err := cfg.Normalize(); err == nil {
		t.Fatal("expected missing serviceLogs error")
	}
	cfg.ServiceLogs = map[string]string{"demo-web": "/data/demo-web/logs/*.log"}
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if len(cfg.ServiceLogs) != 1 {
		t.Fatalf("serviceLogs = %+v", cfg.ServiceLogs)
	}
}

func TestNormalizeClearsServiceLogsForNginxRole(t *testing.T) {
	cfg := Default()
	cfg.ServiceLogs = map[string]string{"demo-web": "/data/demo-web/logs/*.log"}
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if len(cfg.ServiceLogs) != 0 {
		t.Fatalf("nginx role should clear serviceLogs: %+v", cfg.ServiceLogs)
	}
}

func TestNormalizeKeepsServiceLogsForDualRole(t *testing.T) {
	cfg := Default()
	cfg.Roles = RoleSet{"service", "nginx", "service"}
	cfg.ServiceLogs = map[string]string{"demo-web": "/data/demo-web/logs/*.log"}
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if got := cfg.Roles.String(); got != "nginx,service" {
		t.Fatalf("roles = %q, want nginx,service", got)
	}
	if len(cfg.ServiceLogs) != 1 {
		t.Fatalf("serviceLogs = %+v", cfg.ServiceLogs)
	}
}

func TestLoadRoleArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	content := `{"role":["service","nginx"],"serviceLogs":{"demo-web":"/data/demo-web/logs/*.log"}}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if got := cfg.Roles.String(); got != "nginx,service" {
		t.Fatalf("roles = %q, want nginx,service", got)
	}
	if cfg.Roles.Primary() != "nginx" {
		t.Fatalf("primary role = %q, want nginx", cfg.Roles.Primary())
	}
}

func TestLoadEmptyRoleStringDefaultsToNginx(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"role":"  "}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if got := cfg.Roles.String(); got != "nginx" {
		t.Fatalf("roles = %q, want nginx", got)
	}
}

func TestLoadRejectsEmptyRoleArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"role":[]}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("empty role array should fail")
	}
}

func TestLoadRejectsUnknownRole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"role":["nginx","worker"]}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("unknown role should fail")
	}
}

func TestParseRoles(t *testing.T) {
	cases := []struct {
		value string
		want  string
	}{
		{value: "", want: ""},
		{value: "nginx", want: "nginx"},
		{value: "service,nginx", want: "service,nginx"},
		{value: `["service","nginx"]`, want: "service,nginx"},
	}
	for _, tc := range cases {
		roles, err := ParseRoles(tc.value)
		if err != nil {
			t.Fatalf("ParseRoles(%q): %v", tc.value, err)
		}
		if got := roles.String(); got != tc.want {
			t.Fatalf("ParseRoles(%q) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestLoadRejectsNegativeValues(t *testing.T) {
	for _, content := range []string{
		`{"heartbeatSec":-1}`,
		`{"logMaxMb":-1}`,
		`{"logBackups":-1}`,
	} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
		if _, err := Load(path); err == nil {
			t.Fatalf("negative config should fail: %s", content)
		}
	}
}
