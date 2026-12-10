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

func TestCheckMatchesServiceNameAcrossLevels(t *testing.T) {
	root := t.TempDir()
	wecom := filepath.Join(root, "data", "erp-service", "boot", "sunerp-wecom-1.0-SNAPSHOT", "logs", "default.log")
	gateway := filepath.Join(root, "data", "erp-service", "gateway", "sunerp-wecom-gateway-1.0-SNAPSHOT", "logs", "default.log")
	old := time.Now().Add(-10 * time.Second)
	writeLog(t, wecom, old)
	writeLog(t, gateway, old)

	checker := New([]string{filepath.Join(root, "data", "erp-service", "*", "logs", "default.log")})
	results := checker.Check([]Item{
		{ServiceName: "sunerp-wecom", WindowSec: 5},
		{ServiceName: "sunerp-wecom-gateway", WindowSec: 5},
	})

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if !strings.Contains(filepath.ToSlash(results[0].Path), "sunerp-wecom-1.0-SNAPSHOT") {
		t.Fatalf("sunerp-wecom matched wrong file: %s", results[0].Path)
	}
	if strings.Contains(filepath.ToSlash(results[0].Path), "gateway") {
		t.Fatalf("sunerp-wecom must not match gateway: %s", results[0].Path)
	}
	if !strings.Contains(filepath.ToSlash(results[1].Path), "sunerp-wecom-gateway") {
		t.Fatalf("gateway matched wrong file: %s", results[1].Path)
	}
}

func TestCheckActiveWindow(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "app", "ad-server-1.0-SNAPSHOT", "logs", "default.log")
	now := time.Now()
	writeLog(t, path, now.Add(-10*time.Second))

	checker := New([]string{filepath.Join(root, "app", "*", "logs", "default.log")})
	results := checker.Check([]Item{{ServiceName: "ad-server", WindowSec: 5}})
	if results[0].Active {
		t.Fatalf("expected inactive when mtime is 10s ago")
	}

	writeLog(t, path, now)
	results = checker.Check([]Item{{ServiceName: "ad-server", WindowSec: 5}})
	if !results[0].Active {
		t.Fatalf("expected active when mtime is now")
	}
}

func TestCheckExactSegment(t *testing.T) {
	root := t.TempDir()
	exact := filepath.Join(root, "apps", "sunerp-wecom", "logs", "default.log")
	longer := filepath.Join(root, "apps", "sunerp-wecom-gateway", "logs", "default.log")
	old := time.Now().Add(-10 * time.Second)
	writeLog(t, exact, old)
	writeLog(t, longer, old)

	checker := New([]string{filepath.Join(root, "apps", "*", "logs", "default.log")})
	results := checker.Check([]Item{{ServiceName: "sunerp-wecom", WindowSec: 5}})
	if !strings.Contains(filepath.ToSlash(results[0].Path), "/apps/sunerp-wecom/") {
		t.Fatalf("expected exact segment match, got %s", results[0].Path)
	}
}

func TestCheckMissing(t *testing.T) {
	root := t.TempDir()
	checker := New([]string{filepath.Join(root, "empty", "*", "logs", "default.log")})
	results := checker.Check([]Item{{ServiceName: "ad-server", WindowSec: 5}})
	if results[0].Exists {
		t.Fatalf("expected missing")
	}
	if strings.TrimSpace(results[0].Error) == "" {
		t.Fatalf("expected error message")
	}
}

func TestCheckGlobstar(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "data", "boot", "deep", "ad-web-1.0", "logs", "default.log")
	writeLog(t, path, time.Now().Add(-10*time.Second))

	checker := New([]string{filepath.Join(root, "data", "**", "logs", "default.log")})
	results := checker.Check([]Item{{ServiceName: "ad-web", WindowSec: 5}})
	if !results[0].Exists || !strings.Contains(filepath.ToSlash(results[0].Path), "ad-web-1.0") {
		t.Fatalf("globstar did not match: %+v", results[0])
	}
}
