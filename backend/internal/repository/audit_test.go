package repository

import (
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestAuditAddListCountDelete(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "audit.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	firstAt := "2026-12-03T10:00:00Z"
	if err := store.AddAudit(domain.AuditLog{
		At: firstAt, Module: "environments", Action: "创建环境",
		Detail: "环境 demo 已创建",
	}); err != nil {
		t.Fatalf("add first audit: %v", err)
	}
	if err := store.AddAudit(domain.AuditLog{
		Module: "agents", Action: "删除 Agent 令牌", Target: "token-a",
		Detail: "Agent 令牌 token-a 已删除", Result: "success", OperationID: 9,
	}); err != nil {
		t.Fatalf("add second audit: %v", err)
	}

	items, err := store.ListAudit(0)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if items[0].Module != "agents" || items[0].Target != "token-a" || items[0].OperationID != 9 {
		t.Fatalf("unexpected first item: %+v", items[0])
	}
	if items[1].At != firstAt || items[1].Target != "-" || items[1].Result != "success" {
		t.Fatalf("unexpected second item: %+v", items[1])
	}

	total, err := store.CountAudit()
	if err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if total != 2 {
		t.Fatalf("total = %d, want 2", total)
	}

	deleted, err := store.DeleteAudit([]int64{items[0].ID, items[0].ID, 0})
	if err != nil {
		t.Fatalf("delete audit: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}
	total, err = store.CountAudit()
	if err != nil {
		t.Fatalf("count audit after delete: %v", err)
	}
	if total != 1 {
		t.Fatalf("total after delete = %d, want 1", total)
	}
}

func TestListAuditFiltered(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "audit-filter.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	entries := []domain.AuditLog{
		{At: "2026-12-01T10:00:00Z", Module: "environments", Action: "创建环境", Target: "web-01", Detail: "环境 web-01 已创建"},
		{At: "2026-12-02T10:00:00Z", Module: "agents", Action: "删除 Agent 主机", Target: "host-a", Detail: "Agent 主机 host-a 已删除"},
		{At: "2026-12-03T10:00:00Z", Module: "nginx", Action: "探测 nginx 目标", Target: "target-a", Detail: "探测失败", Result: "failure"},
	}
	for _, entry := range entries {
		if err := store.AddAudit(entry); err != nil {
			t.Fatalf("add audit: %v", err)
		}
	}

	items, total, err := store.ListAuditFiltered(AuditFilter{Module: "agents"}, 0, 0)
	if err != nil || total != 1 || len(items) != 1 || items[0].Target != "host-a" {
		t.Fatalf("module filter = %+v, total=%d, err=%v", items, total, err)
	}
	items, total, err = store.ListAuditFiltered(AuditFilter{Result: "failure"}, 0, 0)
	if err != nil || total != 1 || items[0].Module != "nginx" {
		t.Fatalf("result filter = %+v, total=%d, err=%v", items, total, err)
	}
	items, total, err = store.ListAuditFiltered(AuditFilter{Query: "host-a"}, 0, 0)
	if err != nil || total != 1 || items[0].Module != "agents" {
		t.Fatalf("query filter = %+v, total=%d, err=%v", items, total, err)
	}
	items, total, err = store.ListAuditFiltered(AuditFilter{Query: "%"}, 0, 0)
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("escaped wildcard = %+v, total=%d, err=%v", items, total, err)
	}
	items, total, err = store.ListAuditFiltered(AuditFilter{
		Start: "2026-12-02T00:00:00Z", End: "2026-12-02T23:59:59Z",
	}, 0, 0)
	if err != nil || total != 1 || items[0].Target != "host-a" {
		t.Fatalf("time filter = %+v, total=%d, err=%v", items, total, err)
	}
	items, total, err = store.ListAuditFiltered(AuditFilter{}, 2, 0)
	if err != nil || total != 3 || len(items) != 2 {
		t.Fatalf("first page = %+v, total=%d, err=%v", items, total, err)
	}
	items, total, err = store.ListAuditFiltered(AuditFilter{}, 2, 2)
	if err != nil || total != 3 || len(items) != 1 {
		t.Fatalf("second page = %+v, total=%d, err=%v", items, total, err)
	}
}
