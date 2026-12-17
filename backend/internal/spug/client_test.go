package spug

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestClientRequestTimeout(t *testing.T) {
	if got := NewClient(Config{}).RequestTimeoutSeconds(); got != DefaultRequestTimeoutSeconds {
		t.Fatalf("default timeout = %d, want %d", got, DefaultRequestTimeoutSeconds)
	}
	if got := NewClient(Config{TimeoutSec: 120}).RequestTimeoutSeconds(); got != 120 {
		t.Fatalf("custom timeout = %d, want 120", got)
	}
}

func TestPingDetects3xAndListsResources(t *testing.T) {
	server := newTestServer(t, false)
	client := NewClient(Config{BaseURL: server.URL, Username: "admin", Password: "secret", Version: "auto"})
	info, err := client.Ping(context.Background())
	if err != nil {
		t.Fatalf("ping: %v", err)
	}
	if info.Family != "3.x" {
		t.Fatalf("family = %s, want 3.x", info.Family)
	}
	if info.Capabilities.SupportsGray {
		t.Fatal("3.x should not support gray")
	}
	apps, err := client.ListApps(context.Background())
	if err != nil || len(apps) != 1 || apps[0].Name != "erp-ad" {
		t.Fatalf("apps = %#v, err = %v", apps, err)
	}
	hosts, err := client.ListHosts(context.Background())
	if err != nil || len(hosts) != 2 {
		t.Fatalf("hosts = %#v, err = %v", hosts, err)
	}
	deploys, err := client.ListDeploys(context.Background(), 1)
	if err != nil || len(deploys) != 1 {
		t.Fatalf("deploys = %#v, err = %v", deploys, err)
	}
	if deploys[0].App != 1 || deploys[0].Env != 2 || len(deploys[0].HostIDs) != 2 {
		t.Fatalf("deploy = %#v, want app 1 env 2 hosts 2", deploys[0])
	}
}

func TestPingDetects4xByDeployStatus(t *testing.T) {
	server := newTestServer(t, true)
	client := NewClient(Config{BaseURL: server.URL, Username: "admin", Password: "secret", Version: "auto"})
	info, err := client.Ping(context.Background())
	if err != nil {
		t.Fatalf("ping: %v", err)
	}
	if info.Family != "4.x" {
		t.Fatalf("family = %s, want 4.x", info.Family)
	}
	if !info.Capabilities.SupportsGray {
		t.Fatal("4.x should support gray")
	}
}

func TestCreateRequestSendsHostIDsAndFindsRequest(t *testing.T) {
	server := newTestServer(t, false)
	client := NewClient(Config{BaseURL: server.URL, Username: "admin", Password: "secret", Version: "3.x"})
	if _, err := client.Ping(context.Background()); err != nil {
		t.Fatalf("ping: %v", err)
	}
	requestID, err := client.CreateRequest(context.Background(), CreateRequestInput{
		DeployID: 12,
		Name:     "ERP-PRO ad-server 第 1 批",
		HostIDs:  []int64{1, 2},
		Kind:     "regular",
		Branch:   "master",
		Commit:   "abc1234",
	})
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if requestID != 100 {
		t.Fatalf("request id = %d, want 100", requestID)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if server.lastCreate.HostIDs[0] != 1 || server.lastCreate.HostIDs[1] != 2 {
		t.Fatalf("host ids = %#v", server.lastCreate.HostIDs)
	}
	if len(server.lastCreate.Extra) != 3 || server.lastCreate.Extra[0] != "branch" {
		t.Fatalf("extra = %#v", server.lastCreate.Extra)
	}
}

func TestLoginTokenUsesXTokenHeader(t *testing.T) {
	server := newTestServer(t, false)
	client := NewClient(Config{BaseURL: server.URL, Username: "admin", Password: "secret", Version: "3.x"})
	if _, err := client.ListApps(context.Background()); err != nil {
		t.Fatalf("list apps: %v", err)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if server.lastToken != "token-123456789012345678901234567890" {
		t.Fatalf("x-token = %s", server.lastToken)
	}
}

type testServer struct {
	*httptest.Server
	mu         sync.Mutex
	requests   []map[string]any
	lastCreate createPayload
	lastToken  string
}

type createPayload struct {
	Name    string  `json:"name"`
	HostIDs []int64 `json:"host_ids"`
	Extra   []any   `json:"extra"`
}

func newTestServer(t *testing.T, modern bool) *testServer {
	t.Helper()
	state := &testServer{}
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, data any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"error": nil, "data": data})
	}
	mux.HandleFunc("/api/account/login/", func(w http.ResponseWriter, r *http.Request) {
		write(w, map[string]any{"access_token": "token-123456789012345678901234567890"})
	})
	mux.HandleFunc("/api/app/", func(w http.ResponseWriter, r *http.Request) {
		write(w, []map[string]any{{"id": 1, "name": "erp-ad", "key": "erp-ad"}})
	})
	mux.HandleFunc("/api/app/deploy/", func(w http.ResponseWriter, r *http.Request) {
		write(w, []map[string]any{{"id": 12, "app_id": 1, "env_id": 2, "host_ids": []int64{1, 2}, "extend": "1", "is_audit": false, "app_name": "erp-ad"}})
	})
	mux.HandleFunc("/api/config/environment/", func(w http.ResponseWriter, r *http.Request) {
		write(w, []map[string]any{{"id": 2, "name": "ERP-FUAT", "key": "erp-fuat"}})
	})
	mux.HandleFunc("/api/host/", func(w http.ResponseWriter, r *http.Request) {
		write(w, []map[string]any{
			{"id": 1, "name": "172.18.0.168", "hostname": "172.18.0.168", "port": 22},
			{"id": 2, "name": "172.18.0.170", "hostname": "172.18.0.170", "port": 22},
		})
	})
	mux.HandleFunc("/api/app/deploy/12/versions/", func(w http.ResponseWriter, r *http.Request) {
		write(w, map[string]any{
			"branches": map[string]any{"master": []map[string]any{{"id": "abc1234"}}},
			"tags":     map[string]any{},
		})
	})
	mux.HandleFunc("/api/deploy/request/", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		state.lastToken = r.Header.Get("X-Token")
		items := []map[string]any{{"id": 1, "deploy_id": 12, "name": "old", "host_ids": []int64{1}, "status": "1"}}
		if len(state.requests) > 0 {
			items = append(items, state.requests...)
		}
		if modern {
			items[0]["deploy_status"] = map[string]any{}
		}
		write(w, items)
	})
	mux.HandleFunc("/api/deploy/request/ext1/", func(w http.ResponseWriter, r *http.Request) {
		var payload createPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		state.mu.Lock()
		state.lastCreate = payload
		state.requests = append(state.requests, map[string]any{
			"id": 100, "deploy_id": 12, "name": payload.Name, "host_ids": payload.HostIDs, "status": "1",
		})
		state.mu.Unlock()
		write(w, nil)
	})
	mux.HandleFunc("/api/deploy/request/100/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			write(w, map[string]any{"outputs": map[string]any{}})
			return
		}
		write(w, map[string]any{"id": 100, "deploy_id": 12, "status": "1", "host_ids": []int64{1, 2}})
	})
	server := httptest.NewServer(mux)
	state.Server = server
	t.Cleanup(server.Close)
	return state
}
