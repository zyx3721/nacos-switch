package repository

import (
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestEnvironmentNginxTargetBindings(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "bindings.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	if _, err := store.db.Exec(`INSERT INTO nginx_target(id,name,agent_id,conf_path,enabled,remark,created_at,updated_at) VALUES
		(2,'nginx-a',1,'/etc/nginx/a.conf',1,'','',''),
		(3,'nginx-b',1,'/etc/nginx/b.conf',1,'','','')`); err != nil {
		t.Fatalf("insert targets: %v", err)
	}

	envID, err := store.CreateEnvironment(domain.Environment{
		Name:           "binding-env",
		Version:        "2.x",
		ServerURL:      "http://127.0.0.1:8848",
		Namespace:      "public",
		Group:          "DEFAULT_GROUP",
		Cluster:        "DEFAULT",
		Parallel:       8,
		NginxTargetIDs: []int64{2, 3},
		Enabled:        true,
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	env, err := store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	if len(env.NginxTargetIDs) != 2 || env.NginxTargetIDs[0] != 2 || env.NginxTargetIDs[1] != 3 {
		t.Fatalf("unexpected bindings: %+v", env.NginxTargetIDs)
	}
	if env.NginxTargetID == nil || *env.NginxTargetID != 2 {
		t.Fatalf("unexpected primary target: %+v", env.NginxTargetID)
	}

	env.NginxTargetIDs = []int64{3}
	if err := store.UpdateEnvironment(env); err != nil {
		t.Fatalf("update environment: %v", err)
	}
	updated, err := store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get updated environment: %v", err)
	}
	if len(updated.NginxTargetIDs) != 1 || updated.NginxTargetIDs[0] != 3 {
		t.Fatalf("unexpected updated bindings: %+v", updated.NginxTargetIDs)
	}
	if updated.NginxTargetID == nil || *updated.NginxTargetID != 3 {
		t.Fatalf("unexpected updated primary target: %+v", updated.NginxTargetID)
	}

	if err := store.DeleteEnvironment(envID); err != nil {
		t.Fatalf("delete environment: %v", err)
	}
	remaining, err := store.ListEnvironmentNginxTargetIDs(envID)
	if err != nil {
		t.Fatalf("list bindings after delete: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("bindings should be removed after delete, got %+v", remaining)
	}
}

func TestOperationNginxTargetsAndResults(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "operation-targets.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	operationID, err := store.CreateOperation(domain.Operation{
		EnvID:  1,
		Action: "offline",
		NginxTargets: []domain.NginxTargetRef{
			{ID: 1, Name: "nginx-a"},
			{ID: 2, Name: "nginx-b"},
		},
		Total: 1,
	})
	if err != nil {
		t.Fatalf("create operation: %v", err)
	}
	operation, err := store.GetOperation(operationID)
	if err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if len(operation.NginxTargetIDs) != 2 || operation.NginxTargetIDs[0] != 1 || operation.NginxTargetIDs[1] != 2 {
		t.Fatalf("unexpected operation target ids: %+v", operation.NginxTargetIDs)
	}
	if len(operation.NginxTargets) != 2 || operation.NginxTargets[1].Name != "nginx-b" {
		t.Fatalf("unexpected operation targets: %+v", operation.NginxTargets)
	}
	if operation.NginxTargetID == nil || *operation.NginxTargetID != 1 {
		t.Fatalf("unexpected primary target: %+v", operation.NginxTargetID)
	}

	itemID, err := store.AddOperationItem(domain.OperationItem{
		OperationID: operationID,
		ServiceName: "demo-web",
		IP:          "192.0.2.10",
		Port:        10101,
		Cluster:     "DEFAULT",
		PrevEnabled: true,
		Result:      "success",
		NginxResult: "partial",
		NginxResults: []domain.NginxTargetResult{
			{TargetID: 1, TargetName: "nginx-a", Result: "disabled", Changed: true},
			{TargetID: 2, TargetName: "nginx-b", Result: "failed", Message: "模拟失败"},
		},
	})
	if err != nil {
		t.Fatalf("add operation item: %v", err)
	}
	items, err := store.ListOperationItems(operationID)
	if err != nil {
		t.Fatalf("list operation items: %v", err)
	}
	if len(items) != 1 || items[0].ID != itemID {
		t.Fatalf("unexpected items: %+v", items)
	}
	if items[0].NginxResult != "partial" || len(items[0].NginxResults) != 2 {
		t.Fatalf("unexpected nginx results: %+v", items[0].NginxResults)
	}
	if items[0].NginxResults[1].TargetName != "nginx-b" || items[0].NginxResults[1].Result != "failed" {
		t.Fatalf("unexpected second target result: %+v", items[0].NginxResults[1])
	}
}

func TestEnvironmentNginxTargetLegacyBackfill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backfill.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if _, err := store.db.Exec(`INSERT INTO nginx_target(id,name,agent_id,conf_path,enabled,remark,created_at,updated_at)
		VALUES(7,'legacy-target',1,'/etc/nginx/nginx.conf',1,'','','')`); err != nil {
		t.Fatalf("insert legacy target: %v", err)
	}
	result, err := store.db.Exec(`INSERT INTO nacos_env(name,version,server_url,namespace_id,group_name,cluster_name,parallel,nginx_target_id,enabled,remark,created_at,updated_at)
		VALUES('legacy-env','2.x','http://127.0.0.1:8848','public','DEFAULT_GROUP','DEFAULT',8,7,1,'','','')`)
	if err != nil {
		t.Fatalf("insert legacy environment: %v", err)
	}
	envID, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("legacy environment id: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()
	ids, err := reopened.ListEnvironmentNginxTargetIDs(envID)
	if err != nil {
		t.Fatalf("list backfilled bindings: %v", err)
	}
	if len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("unexpected backfilled bindings: %+v", ids)
	}
	env, err := reopened.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get backfilled environment: %v", err)
	}
	if env.NginxTargetID == nil || *env.NginxTargetID != 7 {
		t.Fatalf("unexpected backfilled primary target: %+v", env.NginxTargetID)
	}
}
