package repository

import (
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestIsUniqueViolation(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "unique.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	token := domain.AgentToken{Name: "web", Token: "unique-token-1234567890", Enabled: true}
	if _, err := store.CreateAgentToken(token); err != nil {
		t.Fatalf("create token: %v", err)
	}
	_, err = store.CreateAgentToken(token)
	if err == nil {
		t.Fatal("duplicate token should fail")
	}
	if !IsUniqueViolation(err, "agent_token.token") {
		t.Fatalf("expected unique violation, got %v", err)
	}
	if IsUniqueViolation(err, "nacos_env.name") {
		t.Fatal("unexpected match for another column")
	}
}