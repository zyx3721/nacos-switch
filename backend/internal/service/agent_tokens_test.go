package service

import (
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
)

func newAgentTokenStore(t *testing.T) *repository.Store {
	t.Helper()
	store, err := repository.Open(filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestEnsureAgentTokensCreatesDefaultToken(t *testing.T) {
	store := newAgentTokenStore(t)
	if err := EnsureAgentTokens(store, ""); err != nil {
		t.Fatalf("ensure tokens: %v", err)
	}
	items, err := store.ListAgentTokens()
	if err != nil {
		t.Fatalf("list tokens: %v", err)
	}
	if len(items) != 1 || items[0].Name != "默认令牌" || items[0].Token == "" || !items[0].Enabled {
		t.Fatalf("unexpected initialized tokens: %+v", items)
	}
	if err := EnsureAgentTokens(store, ""); err != nil {
		t.Fatalf("ensure tokens again: %v", err)
	}
	items, err = store.ListAgentTokens()
	if err != nil {
		t.Fatalf("list tokens again: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("duplicated tokens: %+v", items)
	}
}

func TestEnsureAgentTokensUsesConfiguredToken(t *testing.T) {
	store := newAgentTokenStore(t)
	if err := EnsureAgentTokens(store, "configured-token-1234567890"); err != nil {
		t.Fatalf("ensure tokens: %v", err)
	}
	items, err := store.ListAgentTokens()
	if err != nil {
		t.Fatalf("list tokens: %v", err)
	}
	if len(items) != 1 || items[0].Token != "configured-token-1234567890" || items[0].Name != "环境变量令牌" {
		t.Fatalf("unexpected initialized tokens: %+v", items)
	}
}

func TestAuthenticateTokenAndHeartbeat(t *testing.T) {
	store := newAgentTokenStore(t)
	if _, err := store.CreateAgentToken(domain.AgentToken{
		Name:     "web",
		Token:    "web-token-1234567890",
		Hostname: "web-01",
		Enabled:  true,
	}); err != nil {
		t.Fatalf("create token: %v", err)
	}
	agentService := &AgentService{store: store, hub: NewAgentHub()}
	if err := agentService.AuthenticateToken("web-token-1234567890", "web-02"); err == nil {
		t.Fatal("token with mismatched hostname should fail")
	}
	if err := agentService.AuthenticateToken("web-token-1234567890", "web-01"); err != nil {
		t.Fatalf("authenticate token: %v", err)
	}
	agentID, err := agentService.Heartbeat(HeartbeatRequest{
		UUID:     "uuid-1",
		Hostname: "web-01",
		Platform: "linux",
		Arch:     "amd64",
		Version:  "0.1.0",
	})
	if err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	agent, err := store.GetAgent(agentID)
	if err != nil {
		t.Fatalf("get agent: %v", err)
	}
	if agent.UUID != "uuid-1" || agent.Hostname != "web-01" || agent.Status != "online" {
		t.Fatalf("unexpected agent: %+v", agent)
	}
}
