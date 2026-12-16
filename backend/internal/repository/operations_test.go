package repository

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"nacos-switch-backend/internal/domain"
)

func TestOperationTrend(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "operation-trend.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	now := time.Now().In(time.Local)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	insert := func(dayOffset int, status string) {
		startedAt := today.AddDate(0, 0, dayOffset).Add(12 * time.Hour).UTC().Format(time.RFC3339)
		if _, err := store.db.Exec(`INSERT INTO operation(env_id,action,total,status,started_at)
			VALUES(1,'online',1,?,?)`, status, startedAt); err != nil {
			t.Fatalf("insert operation: %v", err)
		}
	}
	insert(0, "success")
	insert(0, "partial")
	insert(-1, "failed")
	insert(-2, "running")

	points, err := store.OperationTrend(3)
	if err != nil {
		t.Fatalf("operation trend: %v", err)
	}
	if len(points) != 3 {
		t.Fatalf("points = %d, want 3", len(points))
	}
	if points[2].Date != today.Format("2006-01-02") {
		t.Fatalf("last date = %s, want %s", points[2].Date, today.Format("2006-01-02"))
	}
	if points[2].Success != 1 || points[2].Partial != 1 {
		t.Fatalf("today = %+v, want success=1 partial=1", points[2])
	}
	if points[1].Failed != 1 || points[0].Running != 1 {
		t.Fatalf("trend = %+v, want failed yesterday and running two days ago", points)
	}
}

func TestUpdateOperationProgress(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "operation-progress.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	operationID, err := store.CreateOperation(domain.Operation{
		EnvID:  1,
		Action: "offline",
		Total:  3,
	})
	if err != nil {
		t.Fatalf("create operation: %v", err)
	}
	if err := store.UpdateOperationProgress(operationID, 1, 1, 1); err != nil {
		t.Fatalf("update operation progress: %v", err)
	}
	operation, err := store.GetOperation(operationID)
	if err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if operation.Success != 1 || operation.Skipped != 1 || operation.Failed != 1 {
		t.Fatalf("progress = success %d skipped %d failed %d, want 1/1/1", operation.Success, operation.Skipped, operation.Failed)
	}
}

func TestAddOperationItemReturnsID(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "operations.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	operationID, err := store.CreateOperation(domain.Operation{
		EnvID:  1,
		Action: "online",
		Total:  1,
	})
	if err != nil {
		t.Fatalf("create operation: %v", err)
	}

	itemID, err := store.AddOperationItem(domain.OperationItem{
		OperationID: operationID,
		ServiceName: "demo-service",
		IP:          "127.0.0.1",
		Port:        8080,
		Result:      "success",
	})
	if err != nil {
		t.Fatalf("add operation item: %v", err)
	}
	if itemID <= 0 {
		t.Fatalf("item id = %d, want positive id", itemID)
	}

	items, err := store.ListOperationItems(operationID)
	if err != nil {
		t.Fatalf("list operation items: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	if items[0].ID != itemID {
		t.Fatalf("stored item id = %d, want %d", items[0].ID, itemID)
	}
}

func TestFindActiveOfflineOperationForInstance(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "operation-active-offline.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	operationID, err := store.CreateOperation(domain.Operation{EnvID: 1, Action: "offline", Total: 1})
	if err != nil {
		t.Fatalf("create operation: %v", err)
	}
	if _, err := store.AddOperationItem(domain.OperationItem{
		OperationID: operationID,
		ServiceName: "demo-service",
		IP:          "10.0.0.1",
		Port:        8080,
	}); err != nil {
		t.Fatalf("add operation item: %v", err)
	}
	foundID, err := store.FindActiveOfflineOperationForInstance(1, "demo-service", "10.0.0.1", 8080)
	if err != nil {
		t.Fatalf("find active offline operation: %v", err)
	}
	if foundID != operationID {
		t.Fatalf("operation id = %d, want %d", foundID, operationID)
	}
	if _, err := store.FindActiveOfflineOperationForInstance(2, "demo-service", "10.0.0.1", 8080); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other env error = %v, want ErrNotFound", err)
	}
	if err := store.FinishOperation(operationID, 1, 0, 0, "success", "done"); err != nil {
		t.Fatalf("finish operation: %v", err)
	}
	if _, err := store.FindActiveOfflineOperationForInstance(1, "demo-service", "10.0.0.1", 8080); !errors.Is(err, ErrNotFound) {
		t.Fatalf("finished operation error = %v, want ErrNotFound", err)
	}
}

func TestReconcileNginxChanges(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "nginx-reconcile.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	changes := []domain.NginxChange{
		{TargetID: 1, Address: "10.0.0.1:8080", State: "disabled"},
		{TargetID: 1, Address: "10.0.0.2:8080", State: "disabled"},
		{TargetID: 2, Address: "10.0.0.3:8080", State: "disabled"},
	}
	for _, change := range changes {
		if err := store.AddNginxChange(change); err != nil {
			t.Fatalf("add nginx change: %v", err)
		}
	}
	reconciled, err := store.ReconcileNginxChanges(1, []string{"10.0.0.1:8080"})
	if err != nil {
		t.Fatalf("reconcile nginx changes: %v", err)
	}
	if reconciled != 1 {
		t.Fatalf("reconciled = %d, want 1", reconciled)
	}
	active, err := store.ListNginxChanges(1, true)
	if err != nil {
		t.Fatalf("list active changes: %v", err)
	}
	if len(active) != 1 || active[0].Address != "10.0.0.1:8080" {
		t.Fatalf("active changes = %#v", active)
	}
	other, err := store.ListNginxChanges(2, true)
	if err != nil || len(other) != 1 {
		t.Fatalf("other target changes = %#v, err = %v", other, err)
	}
}
