package repository

import (
	"errors"
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestEnvironmentCRUD(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "environments.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	id, err := store.CreateEnvironment(domain.Environment{
		Name: "demo", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 8, Enabled: true, Remark: "test",
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	env, err := store.GetEnvironment(id)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	if env.Name != "demo" || env.ServerURL != "http://nacos:8848" || !env.Enabled || env.Remark != "test" {
		t.Fatalf("unexpected environment: %+v", env)
	}

	env.Enabled = false
	env.Remark = "updated"
	if err := store.UpdateEnvironment(env); err != nil {
		t.Fatalf("update environment: %v", err)
	}
	items, err := store.ListEnvironments()
	if err != nil {
		t.Fatalf("list environments: %v", err)
	}
	if len(items) != 1 || items[0].Enabled || items[0].Remark != "updated" {
		t.Fatalf("unexpected environments: %+v", items)
	}

	if err := store.DeleteEnvironment(id); err != nil {
		t.Fatalf("delete environment: %v", err)
	}
	if _, err := store.GetEnvironment(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get deleted environment error = %v, want ErrNotFound", err)
	}
}
