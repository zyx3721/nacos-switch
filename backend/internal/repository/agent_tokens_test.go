package repository

import (
	"errors"
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestAgentTokenCRUD(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "agent-tokens.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	id, err := store.CreateAgentToken(domain.AgentToken{
		Name:     "生产环境",
		Token:    "token-value-1234567890",
		Hostname: "web-01",
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("create token: %v", err)
	}

	found, err := store.FindEnabledAgentToken("token-value-1234567890")
	if err != nil {
		t.Fatalf("find enabled token: %v", err)
	}
	if found.ID != id || found.Name != "生产环境" || found.Hostname != "web-01" {
		t.Fatalf("unexpected token: %+v", found)
	}

	if err := store.UpdateAgentToken(id, "生产环境-停用", "", false); err != nil {
		t.Fatalf("update token: %v", err)
	}
	if _, err := store.FindEnabledAgentToken("token-value-1234567890"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("disabled token error = %v, want ErrNotFound", err)
	}

	items, err := store.ListAgentTokens()
	if err != nil || len(items) != 1 {
		t.Fatalf("list tokens = %+v, err = %v", items, err)
	}
	if items[0].Enabled || items[0].Name != "生产环境-停用" {
		t.Fatalf("unexpected updated token: %+v", items[0])
	}

	if err := store.TouchAgentToken(id, "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("touch token: %v", err)
	}
	item, err := store.GetAgentToken(id)
	if err != nil || item.LastSeenAt != "2026-01-01T00:00:00Z" {
		t.Fatalf("last seen = %q, err = %v", item.LastSeenAt, err)
	}

	if err := store.DeleteAgentToken(id); err != nil {
		t.Fatalf("delete token: %v", err)
	}
	if _, err := store.GetAgentToken(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted token error = %v, want ErrNotFound", err)
	}
}
