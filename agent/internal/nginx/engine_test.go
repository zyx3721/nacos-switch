package nginx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRunner struct {
	failOn string
}

func (f *fakeRunner) Run(_ string, args ...string) (string, error) {
	key := strings.Join(args, " ")
	if f.failOn != "" && strings.Contains(key, f.failOn) {
		return "nginx: [emerg] simulated failure", errors.New("exit status 1")
	}
	if key == "-t" {
		return "nginx: configuration file test is successful", nil
	}
	return "reload ok", nil
}

func newTestEngine() (*Engine, *fakeRunner) {
	runner := &fakeRunner{}
	engine := NewEngine()
	engine.BackupKeep = 5
	engine.RunCommand = runner.Run
	return engine, runner
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "site.conf")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	return string(raw)
}

func assertNoBackups(t *testing.T, confPath string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(confPath), filepath.Base(confPath)+".nacos-switch.bak.*"))
	if err != nil {
		t.Fatalf("glob backups: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("backups should be removed after success, found %v", matches)
	}
}

const locationConfig = `server {
    listen 80;
    location /svc/ {
        proxy_pass http://10.0.0.20:8080;
    }
}
`

func TestDisableLocationAndEnableRestoresOriginal(t *testing.T) {
	path := writeConfig(t, locationConfig)
	engine, _ := newTestEngine()

	result, err := engine.Disable(path, "10.0.0.20:8080")
	if err != nil {
		t.Fatalf("disable: %v", err)
	}
	if !result.Changed || result.BackupFile != "" {
		t.Fatalf("expected changed result without retained backup, got %+v", result)
	}
	disabled := readFile(t, path)
	if !strings.Contains(disabled, "# >>> nacos-switch disable 10.0.0.20:8080 >>>") {
		t.Fatalf("missing marker: %s", disabled)
	}
	if !strings.Contains(disabled, "#         proxy_pass http://10.0.0.20:8080;") {
		t.Fatalf("location line not commented: %s", disabled)
	}
	assertNoBackups(t, path)

	if _, err := engine.Enable(path, "10.0.0.20:8080"); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if restored := readFile(t, path); restored != locationConfig {
		t.Fatalf("restored content differs:\n--- got ---\n%s\n--- want ---\n%s", restored, locationConfig)
	}
	assertNoBackups(t, path)
}

func TestRestoreBackupRemovesSafetyBackup(t *testing.T) {
	path := writeConfig(t, locationConfig)
	backup := filepath.Join(filepath.Dir(path), "site.conf.nacos-switch.bak.20260101-000000.000000000")
	if err := os.WriteFile(backup, []byte(locationConfig), 0o644); err != nil {
		t.Fatalf("write backup: %v", err)
	}
	if err := os.WriteFile(path, []byte("server {\n    listen 80;\n}\n"), 0o644); err != nil {
		t.Fatalf("overwrite config: %v", err)
	}
	engine, _ := newTestEngine()
	result, err := engine.RestoreBackup(path, backup)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !result.Changed || result.BackupFile != "" {
		t.Fatalf("expected restore without retained backup, got %+v", result)
	}
	if got := readFile(t, path); got != locationConfig {
		t.Fatalf("restored content differs:\n%s", got)
	}
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), "site.conf.nacos-switch.bak.*"))
	if err != nil {
		t.Fatalf("glob backups: %v", err)
	}
	if len(matches) != 1 || matches[0] != backup {
		t.Fatalf("only the source backup should remain, got %v", matches)
	}
}

func TestDisableFallsBackToLoopback(t *testing.T) {
	config := `server {
    location /svc/ {
        proxy_pass http://127.0.0.1:9000;
    }
}
`
	path := writeConfig(t, config)
	engine, _ := newTestEngine()
	result, err := engine.Disable(path, "10.0.0.30:9000")
	if err != nil || !result.Changed {
		t.Fatalf("disable loopback: result=%+v err=%v", result, err)
	}
	if !strings.Contains(readFile(t, path), "disable 10.0.0.30:9000") {
		t.Fatal("marker should use requested address")
	}
}

func TestDisableMultipleLocations(t *testing.T) {
	config := `server {
    location /a/ {
        proxy_pass http://10.0.0.20:8080;
    }
    location /b/ {
        proxy_pass http://10.0.0.20:8080;
    }
}
`
	path := writeConfig(t, config)
	engine, _ := newTestEngine()
	result, err := engine.Disable(path, "10.0.0.20:8080")
	if err != nil || !result.Changed {
		t.Fatalf("disable: %+v %v", result, err)
	}
	disabled := readFile(t, path)
	if count := strings.Count(disabled, "# >>> nacos-switch disable"); count != 2 {
		t.Fatalf("expected 2 markers, got %d:\n%s", count, disabled)
	}
	if _, err := engine.Enable(path, "10.0.0.20:8080"); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if restored := readFile(t, path); restored != config {
		t.Fatalf("restore mismatch:\n%s", restored)
	}
}

func TestDisableUpstreamMultipleServersOnlyCommentsMatchedLine(t *testing.T) {
	config := `upstream app_pool {
    server 10.0.0.11:8080;
    server 10.0.0.12:8080;
}

server {
    location /api/ {
        proxy_pass http://app_pool;
    }
}
`
	path := writeConfig(t, config)
	engine, _ := newTestEngine()
	if _, err := engine.Disable(path, "10.0.0.11:8080"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	disabled := readFile(t, path)
	if !strings.Contains(disabled, "#     server 10.0.0.11:8080;") {
		t.Fatalf("matched server not commented:\n%s", disabled)
	}
	if !strings.Contains(disabled, "    server 10.0.0.12:8080;") {
		t.Fatalf("other server should stay active:\n%s", disabled)
	}
	if strings.Contains(disabled, "#     location /api/") {
		t.Fatalf("location should not be commented for multi-server upstream:\n%s", disabled)
	}
}

func TestDisableUpstreamSingleServerCommentsReferencingLocation(t *testing.T) {
	config := `upstream app_pool {
    server 10.0.0.11:8080;
}

server {
    location /api/ {
        proxy_pass http://app_pool;
    }
}
`
	path := writeConfig(t, config)
	engine, _ := newTestEngine()
	if _, err := engine.Disable(path, "10.0.0.11:8080"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	disabled := readFile(t, path)
	if !strings.Contains(disabled, "#     location /api/ {") {
		t.Fatalf("referencing location not commented:\n%s", disabled)
	}
	if !strings.Contains(disabled, "    server 10.0.0.11:8080;") {
		t.Fatalf("upstream server line should remain active:\n%s", disabled)
	}
}

func TestDisableUpstreamSingleServerUnreferencedIsSkipped(t *testing.T) {
	config := `upstream app_pool {
    server 10.0.0.11:8080;
}
`
	path := writeConfig(t, config)
	engine, _ := newTestEngine()
	result, err := engine.Disable(path, "10.0.0.11:8080")
	if err != nil {
		t.Fatalf("disable: %v", err)
	}
	if !result.NotFound {
		t.Fatalf("expected notFound, got %+v", result)
	}
	if got := readFile(t, path); got != config {
		t.Fatalf("file should be unchanged:\n%s", got)
	}
}

func TestDisableIsIdempotent(t *testing.T) {
	path := writeConfig(t, locationConfig)
	engine, _ := newTestEngine()
	if _, err := engine.Disable(path, "10.0.0.20:8080"); err != nil {
		t.Fatalf("first disable: %v", err)
	}
	second, err := engine.Disable(path, "10.0.0.20:8080")
	if err != nil {
		t.Fatalf("second disable: %v", err)
	}
	if !second.AlreadyDisabled {
		t.Fatalf("expected alreadyDisabled, got %+v", second)
	}
	if count := strings.Count(readFile(t, path), "# >>> nacos-switch disable"); count != 1 {
		t.Fatalf("expected one marker, got %d", count)
	}
}

func TestDisableRollsBackWhenNginxTestFails(t *testing.T) {
	path := writeConfig(t, locationConfig)
	engine, runner := newTestEngine()
	runner.failOn = "-t"
	_, err := engine.Disable(path, "10.0.0.20:8080")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "已回滚配置但校验失败") || !strings.Contains(err.Error(), "未重载") {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := readFile(t, path); got != locationConfig {
		t.Fatalf("file should roll back:\n%s", got)
	}
	matches, globErr := filepath.Glob(filepath.Join(filepath.Dir(path), "site.conf.nacos-switch.bak.*"))
	if globErr != nil {
		t.Fatalf("glob backups: %v", globErr)
	}
	if len(matches) == 0 {
		t.Fatal("failed operation should retain its backup for troubleshooting")
	}
}

func TestDisableRollsBackWhenReloadFails(t *testing.T) {
	path := writeConfig(t, locationConfig)
	engine, runner := newTestEngine()
	runner.failOn = "-s reload"
	_, err := engine.Disable(path, "10.0.0.20:8080")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "已回滚配置并通过校验") || !strings.Contains(err.Error(), "未重载") {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := readFile(t, path); got != locationConfig {
		t.Fatalf("file should roll back:\n%s", got)
	}
}

func TestRollbackFailureIsReported(t *testing.T) {
	path := writeConfig(t, locationConfig)
	engine, _ := newTestEngine()
	missingBackup := filepath.Join(t.TempDir(), "missing.conf.nacos-switch.bak.1")
	err := engine.failWithRollback(
		[]appliedFile{{path: path, backup: missingBackup}},
		"nginx reload 失败",
	)
	if err == nil {
		t.Fatal("expected rollback error")
	}
	if !strings.Contains(err.Error(), "自动回滚失败") || !strings.Contains(err.Error(), "人工检查") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEnableWithoutMarkerIsSkipped(t *testing.T) {
	path := writeConfig(t, locationConfig)
	engine, _ := newTestEngine()
	result, err := engine.Enable(path, "10.0.0.20:8080")
	if err != nil {
		t.Fatalf("enable: %v", err)
	}
	if !result.NotFound {
		t.Fatalf("expected notFound, got %+v", result)
	}
	if got := readFile(t, path); got != locationConfig {
		t.Fatalf("file should be unchanged:\n%s", got)
	}
}

func TestEnableFailureKeepsConfigCommented(t *testing.T) {
	path := writeConfig(t, locationConfig)
	engine, runner := newTestEngine()
	if _, err := engine.Disable(path, "10.0.0.20:8080"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	runner.failOn = "-t"
	if _, err := engine.Enable(path, "10.0.0.20:8080"); err == nil {
		t.Fatal("expected enable failure")
	}
	if !strings.Contains(readFile(t, path), "# >>> nacos-switch disable 10.0.0.20:8080 >>>") {
		t.Fatal("config should remain commented after failed enable")
	}
}

func TestCRLFAndMissingTrailingNewlinePreserved(t *testing.T) {
	config := "server {\r\n    location /svc/ {\r\n        proxy_pass http://10.0.0.20:8080;\r\n    }\r\n}"
	path := writeConfig(t, config)
	engine, _ := newTestEngine()
	if _, err := engine.Disable(path, "10.0.0.20:8080"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if _, err := engine.Enable(path, "10.0.0.20:8080"); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if got := readFile(t, path); got != config {
		t.Fatalf("CRLF/no-newline not preserved:\n%q\nwant\n%q", got, config)
	}
}

func TestScanDocumentReportsLocationsServersAndMarkers(t *testing.T) {
	config := `upstream app_pool {
    server 10.0.0.11:8080;
}

server {
    location /api/ {
        proxy_pass http://app_pool;
    }
}
`
	path := writeConfig(t, config)
	engine, _ := newTestEngine()
	scan, err := engine.Scan(path)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(scan.Locations) != 1 {
		t.Fatalf("locations = %d, want 1", len(scan.Locations))
	}
	if len(scan.Servers) != 1 || scan.Servers[0].Address != "10.0.0.11:8080" {
		t.Fatalf("unexpected servers: %+v", scan.Servers)
	}
	if scan.Servers[0].Upstream != "app_pool" || scan.Servers[0].ServerCount != 1 {
		t.Fatalf("unexpected upstream meta: %+v", scan.Servers[0])
	}
	if _, err := engine.Disable(path, "10.0.0.11:8080"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	scan, err = engine.Scan(path)
	if err != nil {
		t.Fatalf("scan after disable: %v", err)
	}
	if len(scan.Markers) != 1 || scan.Markers[0].Address != "10.0.0.11:8080" {
		t.Fatalf("markers = %+v", scan.Markers)
	}
}

func TestProbeWithInjectedRunner(t *testing.T) {
	path := writeConfig(t, locationConfig)
	engine, _ := newTestEngine()
	result, err := engine.Probe(path)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if !result.ConfExists || !result.Readable || !result.Writable || !result.NginxFound || !result.TestOK {
		t.Fatalf("unexpected probe result: %+v", result)
	}
}

func TestScanReturnsEmptySlicesForLocationWithoutAddress(t *testing.T) {
	path := writeConfig(t, `server {
    listen 80;
    location / {
        root /tmp;
    }
}
`)
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatalf("read document: %v", err)
	}
	result := ScanDocument(doc)
	if result.Locations == nil || result.Servers == nil || result.Markers == nil {
		t.Fatalf("scan slices must not be nil: %+v", result)
	}
	if len(result.Locations) != 1 {
		t.Fatalf("locations = %d, want 1", len(result.Locations))
	}
	if result.Locations[0].Addresses == nil || result.Locations[0].ProxyPasses == nil {
		t.Fatalf("location slices must not be nil: %+v", result.Locations[0])
	}
}

func TestScanReturnsEmptySlicesForEmptyConfig(t *testing.T) {
	engine, _ := newTestEngine()
	path := writeConfig(t, "server {\n    listen 80;\n}\n")
	result, err := engine.Scan(path)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if result.Locations == nil || result.Servers == nil || result.Markers == nil {
		t.Fatalf("scan slices must not be nil: %+v", result)
	}
}
