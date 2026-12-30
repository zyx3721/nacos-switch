package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
)

const (
	multiAppCommit101 = "aaa1111bbbb2222cccc3333dddd4444eeee5555"
	multiAppCommit202 = "bbb2222cccc3333dddd4444eeee5555ffff6666"
)

type multiAppCreatePayload struct {
	DeployID int64   `json:"deploy_id"`
	Name     string  `json:"name"`
	HostIDs  []int64 `json:"host_ids"`
	Extra    []any   `json:"extra"`
}

type multiAppSpugServer struct {
	*httptest.Server
	mu           sync.Mutex
	creates      []multiAppCreatePayload
	requests     []map[string]any
	nextID       int64
	versionCalls map[string]int
	lastMode     string
}

func newMultiAppSpugServer(t *testing.T) *multiAppSpugServer {
	t.Helper()
	state := &multiAppSpugServer{nextID: 100, versionCalls: make(map[string]int)}
	write := func(w http.ResponseWriter, data any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"error": nil, "data": data})
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case path == "/api/account/login/":
			write(w, map[string]any{"access_token": "multi-token-123456789012345678901234"})
		case path == "/api/host/":
			write(w, []map[string]any{
				{"id": 1, "name": "172.18.0.168", "hostname": "172.18.0.168"},
				{"id": 2, "name": "172.18.0.170", "hostname": "172.18.0.170"},
				{"id": 3, "name": "172.18.0.165", "hostname": "172.18.0.165"},
				{"id": 4, "name": "172.18.0.166", "hostname": "172.18.0.166"},
			})
		case path == "/api/config/environment/":
			write(w, []map[string]any{{"id": 2, "name": "ERP-PRO", "key": "erp-pro"}})
		case path == "/api/app/deploy/":
			write(w, []map[string]any{
				{
					"id": 101, "app_id": 1, "env_id": 2, "host_ids": []int64{1, 2},
					"extend": "1", "is_audit": false, "app_name": "erp-ad", "env_name": "ERP-PRO",
				},
				{
					"id": 202, "app_id": 2, "env_id": 2, "host_ids": []int64{3, 4},
					"extend": "1", "is_audit": false, "app_name": "erp-ss", "env_name": "ERP-PRO",
				},
			})
		case strings.HasPrefix(path, "/api/app/deploy/") && strings.HasSuffix(path, "/versions/"):
			deployID := strings.TrimSuffix(strings.TrimPrefix(path, "/api/app/deploy/"), "/versions/")
			state.mu.Lock()
			state.versionCalls[deployID]++
			state.mu.Unlock()
			switch deployID {
			case "101":
				write(w, map[string]any{
					"branches": map[string]any{
						"V1.0.0": []map[string]any{{"id": multiAppCommit101, "author": "admin", "date": "2026-12-29T10:00:00+08:00", "message": "ad release"}},
					},
					"tags": map[string]any{"ad-tag": map[string]any{"id": multiAppCommit101}},
				})
			case "202":
				write(w, map[string]any{
					"branches": map[string]any{
						"main": []map[string]any{{"id": multiAppCommit202, "author": "admin", "date": "2026-12-29T11:00:00+08:00", "message": "ss release"}},
					},
					"tags": map[string]any{"ss-tag": map[string]any{"id": multiAppCommit202}},
				})
			default:
				http.Error(w, "unknown deploy", http.StatusNotFound)
			}
		case path == "/api/deploy/request/" && r.Method == http.MethodGet:
			state.mu.Lock()
			defer state.mu.Unlock()
			write(w, append([]map[string]any{}, state.requests...))
		case strings.HasPrefix(path, "/api/deploy/request/ext") && r.Method == http.MethodPost:
			var payload multiAppCreatePayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			state.mu.Lock()
			item := map[string]any{
				"id":        state.nextID,
				"deploy_id": payload.DeployID,
				"app_id":    1,
				"env_id":    2,
				"name":      payload.Name,
				"host_ids":  payload.HostIDs,
				"status":    "1",
				"extra":     payload.Extra,
			}
			state.nextID++
			state.creates = append(state.creates, payload)
			state.requests = append(state.requests, item)
			state.mu.Unlock()
			write(w, nil)
		case strings.HasPrefix(path, "/api/deploy/request/"):
			requestID, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(path, "/api/deploy/request/"), "/"), 10, 64)
			if err != nil || requestID <= 0 {
				http.Error(w, "invalid request id", http.StatusBadRequest)
				return
			}
			state.mu.Lock()
			defer state.mu.Unlock()
			if r.Method == http.MethodPost {
				var payload struct {
					Mode string `json:"mode"`
				}
				_ = json.NewDecoder(r.Body).Decode(&payload)
				state.lastMode = payload.Mode
				for _, item := range state.requests {
					if id, _ := item["id"].(int64); id == requestID {
						item["status"] = "3"
					}
				}
				write(w, nil)
				return
			}
			payload := map[string]any{"id": requestID, "deploy_id": 101, "status": "1", "host_ids": []int64{1}}
			for _, item := range state.requests {
				if id, _ := item["id"].(int64); id == requestID {
					payload = item
					break
				}
			}
			write(w, payload)
		default:
			http.Error(w, "mock spug route not found", http.StatusNotFound)
		}
	})
	server := httptest.NewServer(handler)
	state.Server = server
	t.Cleanup(server.Close)
	return state
}

func newMultiAppSpugFixture(t *testing.T) (*multiAppSpugServer, *SpugService, int64) {
	t.Helper()
	server := newMultiAppSpugServer(t)
	store, err := repository.Open(filepath.Join(t.TempDir(), "spug-multi.db"))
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
		Parallel: 8, Enabled: true, SpugRequireOffline: false,
		SpugBindings: []domain.SpugAppBinding{
			{AppID: 1, ServiceDeploys: map[string]int64{"ad-server": 101}},
			{AppID: 2, ServiceDeploys: map[string]int64{"ss-server": 202}},
		},
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	return server, NewSpugService(store, cipher), envID
}

func multiAppInstances() []nacos.Instance {
	return []nacos.Instance{
		{ServiceName: "ad-server", IP: "172.18.0.168", Port: 10102, Cluster: "DEFAULT", Enabled: true},
		{ServiceName: "ss-server", IP: "172.18.0.165", Port: 10086, Cluster: "DEFAULT", Enabled: true},
	}
}

func TestMultiAppPreviewReturnsPerDeployVersions(t *testing.T) {
	server, service, envID := newMultiAppSpugFixture(t)
	preview, err := service.Preview(context.Background(), envID, multiAppInstances(), false)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(preview.Services) != 2 {
		t.Fatalf("services = %#v", preview.Services)
	}
	for _, item := range preview.Services {
		if len(item.HostIDs) != 1 || len(item.Warnings) != 0 {
			t.Fatalf("service preview = %#v", item)
		}
	}
	if preview.Services[0].AppID != 1 || preview.Services[0].DeployID != 101 || preview.Services[0].DeployName != "erp-ad · ERP-PRO" {
		t.Fatalf("first service = %#v", preview.Services[0])
	}
	if preview.Services[1].AppID != 2 || preview.Services[1].DeployID != 202 || preview.Services[1].DeployName != "erp-ss · ERP-PRO" {
		t.Fatalf("second service = %#v", preview.Services[1])
	}
	first := preview.Versions["101"]
	second := preview.Versions["202"]
	if len(first.Branches["V1.0.0"]) != 1 || first.Branches["V1.0.0"][0].ID != multiAppCommit101 {
		t.Fatalf("deploy 101 versions = %#v", first)
	}
	if len(second.Branches["main"]) != 1 || second.Branches["main"][0].ID != multiAppCommit202 {
		t.Fatalf("deploy 202 versions = %#v", second)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if server.versionCalls["101"] != 1 || server.versionCalls["202"] != 1 {
		t.Fatalf("version calls = %#v", server.versionCalls)
	}
}

func TestMultiAppCreateReleaseUsesDeployVersions(t *testing.T) {
	server, service, envID := newMultiAppSpugFixture(t)
	created, err := service.CreateRelease(context.Background(), SpugCreateInput{
		EnvID:     envID,
		Instances: multiAppInstances(),
		Name:      "全局标题",
		DeployNames: map[int64]string{
			101: "erp-ad 第 1 批",
			202: "erp-ss 第 1 批",
		},
		DeployVersions: map[int64]SpugDeployVersion{
			101: {Branch: "V1.0.0", Commit: multiAppCommit101},
			202: {Tag: "ss-tag"},
		},
		OperatorIP: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("create release: %v", err)
	}
	if len(created.Links) != 2 {
		t.Fatalf("links = %#v", created.Links)
	}
	if created.Links[0].DeployID != 101 || created.Links[0].AppID != 1 || created.Links[0].RequestID != 100 {
		t.Fatalf("first link = %#v", created.Links[0])
	}
	if created.Links[1].DeployID != 202 || created.Links[1].AppID != 2 || created.Links[1].RequestID != 101 {
		t.Fatalf("second link = %#v", created.Links[1])
	}
	server.mu.Lock()
	creates := append([]multiAppCreatePayload{}, server.creates...)
	server.mu.Unlock()
	if len(creates) != 2 {
		t.Fatalf("creates = %#v", creates)
	}
	byDeploy := make(map[int64]multiAppCreatePayload)
	for _, item := range creates {
		byDeploy[item.DeployID] = item
	}
	first := byDeploy[101]
	if first.Name != "erp-ad 第 1 批" {
		t.Fatalf("deploy 101 name = %q", first.Name)
	}
	if len(first.Extra) != 3 || first.Extra[0] != "branch" || first.Extra[1] != "V1.0.0" || first.Extra[2] != multiAppCommit101 {
		t.Fatalf("deploy 101 extra = %#v", first.Extra)
	}
	second := byDeploy[202]
	if second.Name != "erp-ss 第 1 批" {
		t.Fatalf("deploy 202 name = %q", second.Name)
	}
	if len(second.Extra) != 2 || second.Extra[0] != "tag" || second.Extra[1] != "ss-tag" {
		t.Fatalf("deploy 202 extra = %#v", second.Extra)
	}
	firstLink, err := service.store.GetSpugReleaseLinkByRequest(100)
	if err != nil {
		t.Fatalf("get first link: %v", err)
	}
	if firstLink.DeployID != 101 || firstLink.AppID != 1 || firstLink.Version != "V1.0.0#"+multiAppCommit101 {
		t.Fatalf("first link record = %#v", firstLink)
	}
	secondLink, err := service.store.GetSpugReleaseLinkByRequest(101)
	if err != nil {
		t.Fatalf("get second link: %v", err)
	}
	if secondLink.DeployID != 202 || secondLink.AppID != 2 || secondLink.Version != "ss-tag" {
		t.Fatalf("second link record = %#v", secondLink)
	}

	legacy, err := service.CreateRelease(context.Background(), SpugCreateInput{
		EnvID:     envID,
		Instances: multiAppInstances(),
		Name:      "旧版全局版本",
		Tag:       "legacy-tag",
	})
	if err != nil {
		t.Fatalf("legacy create release: %v", err)
	}
	if len(legacy.Links) != 2 {
		t.Fatalf("legacy links = %#v", legacy.Links)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if len(server.creates) != 4 {
		t.Fatalf("creates after legacy = %#v", server.creates)
	}
	for _, item := range server.creates[2:] {
		if item.Name != "旧版全局版本" {
			t.Fatalf("legacy name = %q", item.Name)
		}
		if len(item.Extra) != 2 || item.Extra[0] != "tag" || item.Extra[1] != "legacy-tag" {
			t.Fatalf("legacy extra = %#v", item.Extra)
		}
	}
}

func TestMultiAppCreateReleasePrevalidatesDeployVersions(t *testing.T) {
	server, service, envID := newMultiAppSpugFixture(t)
	_, err := service.CreateRelease(context.Background(), SpugCreateInput{
		EnvID:     envID,
		Instances: multiAppInstances(),
		Name:      "缺少发布配置版本",
		DeployVersions: map[int64]SpugDeployVersion{
			101: {Branch: "V1.0.0", Commit: multiAppCommit101},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "202") || !strings.Contains(err.Error(), "ss-server") {
		t.Fatalf("missing deploy version error = %v", err)
	}
	_, err = service.CreateRelease(context.Background(), SpugCreateInput{
		EnvID:     envID,
		Instances: multiAppInstances(),
		Name:      "缺少提交",
		DeployVersions: map[int64]SpugDeployVersion{
			101: {Branch: "V1.0.0"},
			202: {Tag: "ss-tag"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "提交记录") {
		t.Fatalf("missing commit error = %v", err)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if len(server.creates) != 0 {
		t.Fatalf("creates should stay empty, got %#v", server.creates)
	}
}
