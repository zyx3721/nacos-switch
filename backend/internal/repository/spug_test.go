package repository

import (
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestSpugConfigRequestTimeout(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "spug.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cfg, err := store.GetSpugConfig()
	if err != nil {
		t.Fatalf("get default config: %v", err)
	}
	if cfg.RequestTimeoutSec != 60 {
		t.Fatalf("default request timeout = %d, want 60", cfg.RequestTimeoutSec)
	}

	if err := store.SaveSpugConfig(domain.SpugConfig{
		BaseURL: "http://spug.example.com", Username: "admin",
		Version: "auto", CacheMinutes: 30, RequestTimeoutSec: 120,
	}); err != nil {
		t.Fatalf("save config: %v", err)
	}
	cfg, err = store.GetSpugConfig()
	if err != nil {
		t.Fatalf("get saved config: %v", err)
	}
	if cfg.RequestTimeoutSec != 120 || cfg.CacheMinutes != 30 {
		t.Fatalf("saved config = %#v, want timeout 120 and cache 30", cfg)
	}

	if err := store.SaveSpugConfig(domain.SpugConfig{
		BaseURL: "http://spug.example.com", Username: "admin", Version: "auto",
	}); err != nil {
		t.Fatalf("save config without timeout: %v", err)
	}
	cfg, err = store.GetSpugConfig()
	if err != nil {
		t.Fatalf("get fallback config: %v", err)
	}
	if cfg.RequestTimeoutSec != 60 {
		t.Fatalf("fallback request timeout = %d, want 60", cfg.RequestTimeoutSec)
	}
}
