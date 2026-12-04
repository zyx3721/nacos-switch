package repository

import (
	"errors"
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestNginxTargetSchemaAndCRUD(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "nginx-target.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	rows, err := store.db.Query(`PRAGMA table_info(nginx_target)`)
	if err != nil {
		t.Fatalf("inspect schema: %v", err)
	}
	for rows.Next() {
		var columnID, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&columnID, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			t.Fatalf("scan schema: %v", err)
		}
		if name == "nginx_bin" || name == "backup_dir" {
			rows.Close()
			t.Fatalf("legacy column %q still exists", name)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatalf("iterate schema: %v", err)
	}
	rows.Close()

	agentID, err := store.UpsertAgentHeartbeat(domain.Agent{
		UUID: "nginx-crud-agent", Hostname: "nginx-crud", Platform: "linux", Arch: "amd64",
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	id, err := store.CreateNginxTarget(domain.NginxTarget{
		Name: "demo", AgentID: agentID, ConfPath: "/etc/nginx/conf.d/app.conf",
		Enabled: true, Remark: "primary",
	})
	if err != nil {
		t.Fatalf("create target: %v", err)
	}

	target, err := store.GetNginxTarget(id)
	if err != nil {
		t.Fatalf("get target: %v", err)
	}
	if target.Name != "demo" || target.ConfPath != "/etc/nginx/conf.d/app.conf" || !target.Enabled || target.Remark != "primary" {
		t.Fatalf("unexpected target: %+v", target)
	}

	target.Enabled = false
	target.Remark = "updated"
	if err := store.UpdateNginxTarget(target); err != nil {
		t.Fatalf("update target: %v", err)
	}
	target, err = store.GetNginxTarget(id)
	if err != nil {
		t.Fatalf("get updated target: %v", err)
	}
	if target.Enabled || target.Remark != "updated" {
		t.Fatalf("unexpected updated target: %+v", target)
	}

	targets, err := store.ListNginxTargets()
	if err != nil {
		t.Fatalf("list targets: %v", err)
	}
	if len(targets) != 1 {
		t.Fatalf("targets = %d, want 1", len(targets))
	}

	if err := store.DeleteNginxTarget(id); err != nil {
		t.Fatalf("delete target: %v", err)
	}
	if _, err := store.GetNginxTarget(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get deleted target error = %v, want ErrNotFound", err)
	}
}
