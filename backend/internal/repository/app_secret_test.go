package repository

import (
	"path/filepath"
	"testing"
)

func TestEnsureEncryptionKeyGeneratesAndPersists(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "secret.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	key, err := store.EnsureEncryptionKey()
	if err != nil {
		t.Fatalf("ensure key: %v", err)
	}
	if len(key) != 64 {
		t.Fatalf("generated key length = %d, want 64", len(key))
	}
	again, err := store.EnsureEncryptionKey()
	if err != nil || again != key {
		t.Fatalf("persisted key = %q, err = %v", again, err)
	}
}
