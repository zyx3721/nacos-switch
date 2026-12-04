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