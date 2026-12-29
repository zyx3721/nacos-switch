package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
	"nacos-switch-backend/internal/spug"
)

func TestResolveSpugRequestTimeout(t *testing.T) {
	stored := domain.SpugConfig{RequestTimeoutSec: 90}
	cases := []struct {
		name    string
		input   int
		stored  domain.SpugConfig
		want    int
		wantErr bool
	}{
		{name: "input wins", input: 120, stored: stored, want: 120},
		{name: "fallback to stored", input: 0, stored: stored, want: 90},
		{name: "fallback to default", input: 0, stored: domain.SpugConfig{}, want: 60},
		{name: "too small", input: 4, stored: stored, wantErr: true},
		{name: "negative", input: -1, stored: stored, wantErr: true},
		{name: "too large", input: 301, stored: stored, wantErr: true},
	}
	for _, item := range cases {
		got, err := resolveSpugRequestTimeout(item.input, item.stored)
		if item.wantErr {
			if err == nil {
				t.Fatalf("%s: expected error", item.name)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", item.name, err)
		}
		if got != item.want {
			t.Fatalf("%s: got %d, want %d", item.name, got, item.want)
		}
	}
}

func TestBuildHostIndexMatchesMultipleAddressFields(t *testing.T) {
	index := buildHostIndex([]spug.Host{
		{ID: 1, Name: "web-1", Hostname: "10.0.0.1", PrivateIPAddress: []any{"10.0.0.11"}},
		{ID: 2, Name: "10.0.0.2", Hostname: "10.0.0.2"},
	})
	if len(index["10.0.0.1"]) != 1 || len(index["10.0.0.11"]) != 1 || len(index["10.0.0.2"]) != 1 {
		t.Fatalf("index = %#v", index)
	}
}

func TestSameInt64Set(t *testing.T) {
	if !sameInt64Set([]int64{3, 1, 2}, []int64{1, 2, 3}) {
		t.Fatal("same set should match")
	}
	if sameInt64Set([]int64{1, 2}, []int64{1, 2, 3}) {
		t.Fatal("different set should not match")
	}
}

func TestFindExistingRequestsDeduplicates(t *testing.T) {
	services := []SpugServicePreview{
		{ServiceName: "ad-server", DeployID: 12, HostIDs: []int64{1, 2}},
		{ServiceName: "ad-web", DeployID: 12, HostIDs: []int64{1, 2}},
	}
	requests := []spug.Request{
		{ID: 7047, DeployID: 12, Name: "ERP-PRO 第 1 批", Status: "1", HostIDs: []int64{1, 2}},
		{ID: 7048, DeployID: 12, Name: "已完成", Status: "3", HostIDs: []int64{1, 2}},
	}
	result := findExistingRequests(requests, services)
	if len(result) != 1 || result[0].ID != 7047 {
		t.Fatalf("existing requests = %#v", result)
	}
}

func TestReleaseNameKeepsInput(t *testing.T) {
	if got := releaseName("ERP-PRO 第 1 批", "ERP-PRO"); got != "ERP-PRO 第 1 批" {
		t.Fatalf("releaseName() = %q, want input unchanged", got)
	}
	if got := releaseName("", "ERP-PRO"); got != "ERP-PRO 发布" {
		t.Fatalf("releaseName() fallback = %q", got)
	}
}

func TestPreviewAndCreateRelease(t *testing.T) {
	server := newServiceSpugServer(t)
	store, err := repository.Open(filepath.Join(t.TempDir(), "spug.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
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
		PasswordCipher: passwordCipher, Version: "3.x", Enabled: true,
	}); err != nil {
		t.Fatalf("save spug config: %v", err)
	}
	appID := int64(1)
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "ERP-PRO", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 8, Enabled: true,
		SpugAppID:     &appID,
		SpugDeployMap: map[string]int64{"ad-server": 12},
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	service := NewSpugService(store, cipher)
	instances := []nacos.Instance{
		{ServiceName: "ad-server", IP: "172.18.0.168", Port: 10102, Cluster: "DEFAULT"},
		{ServiceName: "ad-server", IP: "172.18.0.170", Port: 10102, Cluster: "DEFAULT"},
	}
	preview, err := service.Preview(context.Background(), envID, instances, false)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(preview.Services) != 1 {
		t.Fatalf("services = %#v", preview.Services)
	}
	result := preview.Services[0]
	if len(result.HostIDs) != 2 || result.HostIDs[0] != 1 || result.HostIDs[1] != 2 {
		t.Fatalf("host ids = %#v", result.HostIDs)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("warnings = %#v", result.Warnings)
	}
	if result.DeployName != "erp-ad · ERP-PRO" {
		t.Fatalf("deploy name = %s, want erp-ad · ERP-PRO", result.DeployName)
	}

	created, err := service.CreateRelease(context.Background(), SpugCreateInput{
		EnvID:     envID,
		Instances: instances,
		Name:      "ERP-PRO 第 1 批",
		Tag:       "v1.0.0",
	})
	if err != nil {
		t.Fatalf("create release: %v", err)
	}
	if len(created.Links) != 1 || created.Links[0].RequestID != 100 {
		t.Fatalf("links = %#v", created.Links)
	}
	link, err := store.GetSpugReleaseLinkByRequest(100)
	if err != nil {
		t.Fatalf("get release link: %v", err)
	}
	if link.EnvID != envID || link.DeployID != 12 || len(link.HostIDs) != 2 {
		t.Fatalf("link = %#v", link)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if len(server.lastCreate.HostIDs) != 2 || server.lastCreate.Extra[0] != "tag" {
		t.Fatalf("create payload = %#v", server.lastCreate)
	}
}

func TestPreviewBlocksInstanceProcessingOffline(t *testing.T) {
	store, err := repository.Open(filepath.Join(t.TempDir(), "spug-offline.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	cipher, err := security.NewCipher("test-secret")
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	appID := int64(1)
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "ERP-PRO", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 8, Enabled: true,
		SpugAppID:     &appID,
		SpugDeployMap: map[string]int64{"ad-server": 12},
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	operationID, err := store.CreateOperation(domain.Operation{EnvID: envID, Action: "offline", Total: 1})
	if err != nil {
		t.Fatalf("create offline operation: %v", err)
	}
	if _, err := store.AddOperationItem(domain.OperationItem{
		OperationID: operationID,
		ServiceName: "ad-server",
		IP:          "172.18.0.168",
		Port:        10102,
	}); err != nil {
		t.Fatalf("add operation item: %v", err)
	}
	service := NewSpugService(store, cipher)
	_, err = service.Preview(context.Background(), envID, []nacos.Instance{
		{ServiceName: "ad-server", IP: "172.18.0.168", Port: 10102, Cluster: "DEFAULT"},
	}, false)
	if err == nil || !strings.Contains(err.Error(), "正在处理下线操作") {
		t.Fatalf("preview error = %v, want active offline block", err)
	}
}

func TestCreateReleaseAutoExecuteUsesFullMode(t *testing.T) {
	server := newServiceSpugServer(t)
	store, err := repository.Open(filepath.Join(t.TempDir(), "spug-execute.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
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
		PasswordCipher: passwordCipher, Version: "3.x", Enabled: true,
	}); err != nil {
		t.Fatalf("save spug config: %v", err)
	}
	appID := int64(1)
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "ERP-PRO", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 8, Enabled: true,
		SpugAppID:     &appID,
		SpugDeployMap: map[string]int64{"ad-server": 12},
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	service := NewSpugService(store, cipher)
	instances := []nacos.Instance{
		{ServiceName: "ad-server", IP: "172.18.0.168", Port: 10102, Cluster: "DEFAULT"},
	}
	created, err := service.CreateRelease(context.Background(), SpugCreateInput{
		EnvID:     envID,
		Instances: instances,
		Name:      "ERP-PRO 第 1 批",
		Tag:       "v1.0.0",
		Execute:   true,
	})
	if err != nil {
		t.Fatalf("create release: %v", err)
	}
	if created.BatchID == "" {
		t.Fatal("batch id should not be empty")
	}
	if len(created.Links) != 1 || !created.Links[0].Executed || created.Links[0].Status != "2" {
		t.Fatalf("links = %#v", created.Links)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if server.lastExecuteMode != "all" {
		t.Fatalf("execute mode = %q, want all", server.lastExecuteMode)
	}
}

func TestSpugMonitorPollingAndRetry(t *testing.T) {
	server := newServiceSpugServer(t)
	store, err := repository.Open(filepath.Join(t.TempDir(), "spug-monitor-poll.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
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
		PasswordCipher: passwordCipher, Version: "3.x", Enabled: true,
	}); err != nil {
		t.Fatalf("save spug config: %v", err)
	}
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "ERP-PRO", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 8, Enabled: true, SpugPollIntervalSec: 3, SpugPollMaxMinutes: 10,
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	spugService := NewSpugService(store, cipher)
	monitor := NewSpugMonitorService(store, spugService, nil, cipher)
	if _, err := monitor.Track("SPUG-POLL", envID, 0, []SpugCreateLink{
		{RequestID: 100, Executed: true, Status: "2"},
	}); err != nil {
		t.Fatalf("track monitor: %v", err)
	}
	server.mu.Lock()
	server.requestStatus = "3"
	server.mu.Unlock()
	monitor.pollDue(context.Background())
	item, err := store.GetSpugReleaseMonitorByRequest(100)
	if err != nil {
		t.Fatalf("get monitor: %v", err)
	}
	if item.ReleaseStatus != "success" || item.RestoreStatus != restoreStatusNotFound {
		t.Fatalf("monitor after success = %#v", item)
	}

	item.ReleaseStatus = "failed"
	item.RestoreStatus = restoreStatusNotRun
	item.LastStatus = "-3"
	if err := store.UpdateSpugReleaseMonitor(item); err != nil {
		t.Fatalf("mark monitor failed: %v", err)
	}
	server.mu.Lock()
	server.requestStatus = "1"
	server.lastExecuteMode = ""
	server.mu.Unlock()
	retried, err := monitor.Retry(context.Background(), 100)
	if err != nil {
		t.Fatalf("retry monitor: %v", err)
	}
	if retried.ReleaseStatus != "monitoring" || retried.Mode != "fail" {
		t.Fatalf("retried monitor = %#v", retried)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if server.lastExecuteMode != "fail" {
		t.Fatalf("retry execute mode = %q, want fail", server.lastExecuteMode)
	}
}

func TestReleaseLogsFullMode(t *testing.T) {
	server := newServiceSpugServer(t)
	store, err := repository.Open(filepath.Join(t.TempDir(), "spug-logs.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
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
		PasswordCipher: passwordCipher, Version: "3.x", Enabled: true,
	}); err != nil {
		t.Fatalf("save spug config: %v", err)
	}
	logText := strings.Repeat("x", spugLogOutputLimit+128)
	server.mu.Lock()
	server.requestOutputs = map[string]any{
		"local": map[string]any{
			"id": "local", "title": "构建", "status": "running", "step": 20, "data": logText,
		},
	}
	server.mu.Unlock()
	service := NewSpugService(store, cipher)
	truncated, err := service.ReleaseLogs(context.Background(), 100, false)
	if err != nil {
		t.Fatalf("release logs: %v", err)
	}
	if !truncated.Truncated || len(truncated.Outputs) != 1 {
		t.Fatalf("truncated logs = %#v", truncated)
	}
	if !strings.Contains(truncated.Outputs[0].Data, "日志已截断") {
		t.Fatalf("truncated data missing marker")
	}
	full, err := service.ReleaseLogs(context.Background(), 100, true)
	if err != nil {
		t.Fatalf("full release logs: %v", err)
	}
	if full.Truncated || len(full.Outputs) != 1 || full.Outputs[0].Data != logText {
		t.Fatalf("full logs = %#v", full)
	}
}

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

type serviceSpugServer struct {
	*httptest.Server
	mu           sync.Mutex
	requests     []map[string]any
	versionCalls int
	versions     map[string]any
	versionsFail bool
	lastCreate   struct {
		Name    string  `json:"name"`
		HostIDs []int64 `json:"host_ids"`
		Extra   []any   `json:"extra"`
	}
	lastExecuteMode string
	requestStatus   string
	requestOutputs  map[string]any
}

func defaultSpugVersionsPayload(commitID string) map[string]any {
	return map[string]any{
		"branches": map[string]any{"master": []map[string]any{{"id": commitID}}},
		"tags":     map[string]any{"v1.0.0": map[string]any{"id": commitID}},
	}
}

func newServiceSpugServer(t *testing.T) *serviceSpugServer {
	t.Helper()
	state := &serviceSpugServer{}
	write := func(w http.ResponseWriter, data any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"error": nil, "data": data})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/account/login/", func(w http.ResponseWriter, r *http.Request) {
		write(w, map[string]any{"access_token": "token-123456789012345678901234567890"})
	})
	mux.HandleFunc("/api/host/", func(w http.ResponseWriter, r *http.Request) {
		write(w, []map[string]any{
			{"id": 1, "name": "172.18.0.168", "hostname": "172.18.0.168"},
			{"id": 2, "name": "172.18.0.170", "hostname": "172.18.0.170"},
		})
	})
	mux.HandleFunc("/api/config/environment/", func(w http.ResponseWriter, r *http.Request) {
		write(w, []map[string]any{{"id": 2, "name": "ERP-PRO", "key": "erp-pro"}})
	})
	mux.HandleFunc("/api/app/deploy/", func(w http.ResponseWriter, r *http.Request) {
		write(w, []map[string]any{{
			"id": 12, "app_id": 1, "env_id": 2, "host_ids": []int64{1, 2},
			"extend": "1", "is_audit": false, "app_name": "erp-ad",
		}})
	})
	mux.HandleFunc("/api/app/deploy/12/versions/", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		state.versionCalls++
		payload := state.versions
		fail := state.versionsFail
		state.mu.Unlock()
		if fail {
			http.Error(w, "versions failed", http.StatusInternalServerError)
			return
		}
		if payload == nil {
			payload = defaultSpugVersionsPayload("abc1234")
		}
		write(w, payload)
	})
	mux.HandleFunc("/api/deploy/request/", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		write(w, append([]map[string]any{{"id": 1, "deploy_id": 12, "name": "old", "host_ids": []int64{1}, "status": "1"}}, state.requests...))
	})
	mux.HandleFunc("/api/deploy/request/ext1/", func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Name    string  `json:"name"`
			HostIDs []int64 `json:"host_ids"`
			Extra   []any   `json:"extra"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		state.mu.Lock()
		state.lastCreate.Name = payload.Name
		state.lastCreate.HostIDs = payload.HostIDs
		state.lastCreate.Extra = payload.Extra
		state.requests = append(state.requests, map[string]any{
			"id": 100, "deploy_id": 12, "name": payload.Name, "host_ids": payload.HostIDs, "status": "1",
		})
		state.mu.Unlock()
		write(w, nil)
	})
	mux.HandleFunc("/api/deploy/request/100/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var payload struct {
				Mode string `json:"mode"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			state.mu.Lock()
			state.lastExecuteMode = payload.Mode
			state.mu.Unlock()
			write(w, nil)
			return
		}
		state.mu.Lock()
		status := state.requestStatus
		outputs := state.requestOutputs
		state.mu.Unlock()
		if status == "" {
			status = "1"
		}
		payload := map[string]any{"id": 100, "deploy_id": 12, "status": status, "host_ids": []int64{1, 2}}
		if outputs != nil {
			payload["outputs"] = outputs
		}
		write(w, payload)
	})
	server := httptest.NewServer(mux)
	state.Server = server
	t.Cleanup(server.Close)
	return state
}
