package logcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeLog(t *testing.T, path string, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte("log line\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
}

func TestCheckUsesServiceBoundPath(t *testing.T) {
	root := t.TempDir()
	web := filepath.Join(root, "data", "apps", "demo", "demo-web-boot-2.3.4", "logs", "default.log")
	service := filepath.Join(root, "data", "apps", "demo", "demo-service-boot-2.3.4", "logs", "default.log")
	old := time.Now().Add(-10 * time.Second)
	writeLog(t, web, old)
	writeLog(t, service, old)

	checker := New(map[string]string{
		"demo":         web,
		"demo-service": service,
	})
	results := checker.Check([]Item{
		{ServiceName: "demo", WindowSec: 5},
		{ServiceName: "demo-service", WindowSec: 5},
	})

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if filepath.Clean(results[0].Path) != filepath.Clean(web) {
		t.Fatalf("demo matched wrong file: %s", results[0].Path)
	}
	if filepath.Clean(results[1].Path) != filepath.Clean(service) {
		t.Fatalf("demo-service matched wrong file: %s", results[1].Path)
	}
}

func TestCheckWildcardPicksLatestFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "apps", "demo-web", "logs")
	oldFile := filepath.Join(dir, "default.log")
	newFile := filepath.Join(dir, "default.log.1")
	writeLog(t, oldFile, time.Now().Add(-20*time.Second))
	writeLog(t, newFile, time.Now())

	checker := New(map[string]string{"demo-web": filepath.Join(dir, "*")})
	results := checker.Check([]Item{{ServiceName: "demo-web", WindowSec: 5}})

	if !results[0].Exists || !results[0].Active {
		t.Fatalf("expected active result: %+v", results[0])
	}
	if filepath.Clean(results[0].Path) != filepath.Clean(newFile) {
		t.Fatalf("expected latest file, got %s", results[0].Path)
	}
	if len(results[0].Matched) != 2 {
		t.Fatalf("expected 2 matched files, got %d", len(results[0].Matched))
	}
}

func TestCheckActiveWindow(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "app", "demo-api-1.0-SNAPSHOT", "logs", "default.log")
	now := time.Now()
	writeLog(t, path, now.Add(-10*time.Second))

	checker := New(map[string]string{"demo-api": path})
	results := checker.Check([]Item{{ServiceName: "demo-api", WindowSec: 5}})
	if results[0].Active {
		t.Fatalf("expected inactive when mtime is 10s ago")
	}

	writeLog(t, path, now)
	results = checker.Check([]Item{{ServiceName: "demo-api", WindowSec: 5}})
	if !results[0].Active {
		t.Fatalf("expected active when mtime is now")
	}
}

func TestCheckUnconfiguredService(t *testing.T) {
	checker := New(map[string]string{"demo-web": filepath.Join(t.TempDir(), "logs", "default.log")})
	results := checker.Check([]Item{{ServiceName: "demo-api", WindowSec: 5}})
	if results[0].Exists {
		t.Fatalf("expected missing")
	}
	if !strings.Contains(results[0].Error, "未配置该服务") {
		t.Fatalf("unexpected error: %s", results[0].Error)
	}
}

func TestCheckMissingFile(t *testing.T) {
	checker := New(map[string]string{
		"demo-api": filepath.Join(t.TempDir(), "empty", "*", "logs", "default.log"),
	})
	results := checker.Check([]Item{{ServiceName: "demo-api", WindowSec: 5}})
	if results[0].Exists {
		t.Fatalf("expected missing")
	}
	if strings.TrimSpace(results[0].Error) == "" {
		t.Fatalf("expected error message")
	}
}

func TestCheckGlobstar(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "data", "boot", "deep", "demo-web-1.0", "logs", "default.log")
	writeLog(t, path, time.Now().Add(-10*time.Second))

	checker := New(map[string]string{
		"demo-web": filepath.Join(root, "data", "**", "logs", "*.log"),
	})
	results := checker.Check([]Item{{ServiceName: "demo-web", WindowSec: 5}})
	if !results[0].Exists || filepath.Clean(results[0].Path) != filepath.Clean(path) {
		t.Fatalf("globstar did not match: %+v", results[0])
	}
}
