package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
)

func newSpugPreviewFixture(t *testing.T) (*serviceSpugServer, *SpugService, int64) {
	t.Helper()
	server := newServiceSpugServer(t)
	store, err := repository.Open(filepath.Join(t.TempDir(), "spug-cache.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	cipher, err := security.NewCipher("test-secret")
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	passwordCipher, err := cipher.Encrypt("secret")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if err := store.SaveSpugConfig(domain.SpugConfig{
		BaseURL: server.URL, Username: "admin",
		PasswordCipher: passwordCipher, Version: "3.x", Enabled: true, CacheMinutes: 60,
	}); err != nil {
		t.Fatalf("save spug config: %v", err)
	}
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "ERP-PRO", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 8, Enabled: true,
		SpugBindings: []domain.SpugAppBinding{{
			AppID:          1,
			ServiceDeploys: map[string]int64{"ad-server": 12},
		}},
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	return server, NewSpugService(store, cipher), envID
}

func testSpugInstances() []nacos.Instance {
	return []nacos.Instance{
		{ServiceName: "ad-server", IP: "172.18.0.168", Port: 10102, Cluster: "DEFAULT"},
		{ServiceName: "ad-server", IP: "172.18.0.170", Port: 10102, Cluster: "DEFAULT"},
	}
}

func TestCachedVersionsUsesShortTTL(t *testing.T) {
	server, service, envID := newSpugPreviewFixture(t)
	server.mu.Lock()
	server.versions = defaultSpugVersionsPayload("old1111")
	server.mu.Unlock()
	preview, err := service.Preview(context.Background(), envID, testSpugInstances(), false)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if got := preview.Versions["12"].Branches["master"][0].ID; got != "old1111" {
		t.Fatalf("commit = %q, want old1111", got)
	}
	key := service.dataKey("versions:12")
	service.dataMu.Lock()
	entry, ok := service.data[key]
	service.dataMu.Unlock()
	if !ok {
		t.Fatal("versions cache entry missing")
	}
	remaining := time.Until(entry.expiresAt)
	if remaining <= 0 || remaining > spugVersionsCacheTTL+2*time.Second || remaining < spugVersionsCacheTTL-5*time.Second {
		t.Fatalf("versions cache ttl remaining = %s, want about %s", remaining, spugVersionsCacheTTL)
	}
	server.mu.Lock()
	calls := server.versionCalls
	server.mu.Unlock()
	if calls != 1 {
		t.Fatalf("version calls = %d, want 1", calls)
	}
}

func TestPreviewForceRefreshVersions(t *testing.T) {
	server, service, envID := newSpugPreviewFixture(t)
	server.mu.Lock()
	server.versions = defaultSpugVersionsPayload("old1111")
	server.mu.Unlock()
	instances := testSpugInstances()
	first, err := service.Preview(context.Background(), envID, instances, false)
	if err != nil {
		t.Fatalf("first preview: %v", err)
	}
	if got := first.Versions["12"].Branches["master"][0].ID; got != "old1111" {
		t.Fatalf("first commit = %q", got)
	}
	server.mu.Lock()
	server.versions = defaultSpugVersionsPayload("new2222")
	server.mu.Unlock()
	cached, err := service.Preview(context.Background(), envID, instances, false)
	if err != nil {
		t.Fatalf("cached preview: %v", err)
	}
	if got := cached.Versions["12"].Branches["master"][0].ID; got != "old1111" {
		t.Fatalf("cached commit = %q, want old1111", got)
	}
	refreshed, err := service.Preview(context.Background(), envID, instances, true)
	if err != nil {
		t.Fatalf("refresh preview: %v", err)
	}
	if got := refreshed.Versions["12"].Branches["master"][0].ID; got != "new2222" {
		t.Fatalf("refreshed commit = %q, want new2222", got)
	}
	reused, err := service.Preview(context.Background(), envID, instances, false)
	if err != nil {
		t.Fatalf("reused preview: %v", err)
	}
	if got := reused.Versions["12"].Branches["master"][0].ID; got != "new2222" {
		t.Fatalf("reused commit = %q, want new2222", got)
	}
	server.mu.Lock()
	server.versionsFail = true
	server.mu.Unlock()
	failed, err := service.Preview(context.Background(), envID, instances, true)
	if err != nil {
		t.Fatalf("failed refresh preview: %v", err)
	}
	if len(failed.VersionErrors) == 0 {
		t.Fatal("failed refresh should report version error")
	}
	server.mu.Lock()
	server.versionsFail = false
	calls := server.versionCalls
	server.mu.Unlock()
	if calls != 3 {
		t.Fatalf("version calls = %d, want 3", calls)
	}
	recovered, err := service.Preview(context.Background(), envID, instances, false)
	if err != nil {
		t.Fatalf("recovered preview: %v", err)
	}
	if got := recovered.Versions["12"].Branches["master"][0].ID; got != "new2222" {
		t.Fatalf("recovered commit = %q, want cached new2222", got)
	}
}

func TestCreateReleaseInvalidatesVersionCache(t *testing.T) {
	server, service, envID := newSpugPreviewFixture(t)
	server.mu.Lock()
	server.versions = defaultSpugVersionsPayload("old1111")
	server.mu.Unlock()
	instances := testSpugInstances()
	if _, err := service.Preview(context.Background(), envID, instances, false); err != nil {
		t.Fatalf("preview: %v", err)
	}
	server.mu.Lock()
	server.versions = defaultSpugVersionsPayload("new2222")
	server.mu.Unlock()
	if _, err := service.CreateRelease(context.Background(), SpugCreateInput{
		EnvID:     envID,
		Instances: instances,
		Name:      "ERP-PRO 第 1 批",
		Tag:       "v1.0.0",
	}); err != nil {
		t.Fatalf("create release: %v", err)
	}
	key := service.dataKey("versions:12")
	service.dataMu.Lock()
	_, exists := service.data[key]
	service.dataMu.Unlock()
	if exists {
		t.Fatal("versions cache should be invalidated after create")
	}
	preview, err := service.Preview(context.Background(), envID, instances, false)
	if err != nil {
		t.Fatalf("preview after create: %v", err)
	}
	if got := preview.Versions["12"].Branches["master"][0].ID; got != "new2222" {
		t.Fatalf("commit after create = %q, want new2222", got)
	}
	server.mu.Lock()
	calls := server.versionCalls
	server.mu.Unlock()
	if calls != 2 {
		t.Fatalf("version calls = %d, want 2", calls)
	}
}
