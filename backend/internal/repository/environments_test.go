package repository

import (
	"errors"
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestReorderEnvironments(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "environment-order.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	create := func(name string, enabled bool) int64 {
		id, err := store.CreateEnvironment(domain.Environment{
			Name: name, Version: "2.x", ServerURL: "http://nacos:8848",
			Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
			Parallel: 8, Enabled: enabled,
		})
		if err != nil {
			t.Fatalf("create environment %s: %v", name, err)
		}
		return id
	}
	first := create("a-env", true)
	second := create("b-env", true)
	disabled := create("c-env", false)

	if err := store.ReorderEnvironments([]int64{second, first}); err != nil {
		t.Fatalf("reorder environments: %v", err)
	}
	for id, want := range map[int64]int{second: 1, first: 2} {
		env, err := store.GetEnvironment(id)
		if err != nil {
			t.Fatalf("get environment %d: %v", id, err)
		}
		if env.SortOrder != want {
			t.Fatalf("environment %d sortOrder = %d, want %d", id, env.SortOrder, want)
		}
	}
	if err := store.ReorderEnvironments([]int64{first, disabled}); err == nil {
		t.Fatal("disabled environment should not be reordered")
	}
	if err := store.ReorderEnvironments([]int64{first, first}); err == nil {
		t.Fatal("duplicate environment ids should fail")
	}
}

func TestEnvironmentBatchPlanPersistence(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "environment-batch-plan.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	plan := domain.BatchPlan{"ad-web": [][]string{
		{"10.0.0.1:80", "10.0.0.2:80"},
		{"10.0.0.3:80"},
	}}
	id, err := store.CreateEnvironment(domain.Environment{
		Name: "batch", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 8, Enabled: true, BatchPlan: plan,
		BatchPlanState: domain.BatchPlanState{"ad-web": {CurrentGroup: 1, Phase: "idle"}},
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	env, err := store.GetEnvironment(id)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	if !env.HasBatchPlan || len(env.BatchPlan["ad-web"]) != 2 {
		t.Fatalf("batch plan not persisted: %+v", env.BatchPlan)
	}
	if env.BatchPlanState["ad-web"].Phase != "idle" {
		t.Fatalf("batch plan state not persisted: %+v", env.BatchPlanState)
	}

	if err := store.UpdateEnvironmentBatchGroupState(id, "ad-web", domain.BatchGroupState{CurrentGroup: 2, Phase: "idle"}); err != nil {
		t.Fatalf("update batch group state: %v", err)
	}
	env, err = store.GetEnvironment(id)
	if err != nil {
		t.Fatalf("get environment after state update: %v", err)
	}
	if env.BatchPlanState["ad-web"].CurrentGroup != 2 {
		t.Fatalf("current group = %d, want 2", env.BatchPlanState["ad-web"].CurrentGroup)
	}

	reset := map[string]domain.BatchGroupState{"ad-web": {CurrentGroup: 1, Phase: "idle"}}
	if err := store.UpdateEnvironmentBatchPlanState(id, reset); err != nil {
		t.Fatalf("reset batch plan state: %v", err)
	}
	env, err = store.GetEnvironment(id)
	if err != nil {
		t.Fatalf("get environment after reset: %v", err)
	}
	if env.BatchPlanState["ad-web"].CurrentGroup != 1 {
		t.Fatalf("current group after reset = %d, want 1", env.BatchPlanState["ad-web"].CurrentGroup)
	}
}

func TestEnvironmentCRUD(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "environments.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	id, err := store.CreateEnvironment(domain.Environment{
		Name: "demo", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 8, OfflineVerifyBufferSec: 15, OfflineVerifyIntervalSec: 7, OfflineVerifyMaxAttempts: 5,
		OnlineVerifyIntervalSec: 6, OnlineVerifyMaxAttempts: 3,
		SpugPollIntervalSec: 5, SpugPollMaxMinutes: 45,
		Enabled: true, Remark: "test",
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
	if env.OfflineVerifyBufferSec != 15 || env.OfflineVerifyIntervalSec != 7 || env.OfflineVerifyMaxAttempts != 5 {
		t.Fatalf("unexpected offline verify settings: %+v", env)
	}
	if env.OnlineVerifyIntervalSec != 6 || env.OnlineVerifyMaxAttempts != 3 {
		t.Fatalf("unexpected online verify settings: %+v", env)
	}
	if env.VerifyBufferSec != 15 || env.VerifyIntervalSec != 7 || env.VerifyMaxAttempts != 5 {
		t.Fatalf("unexpected legacy verify aliases: %+v", env)
	}
	if env.SpugPollIntervalSec != 5 || env.SpugPollMaxMinutes != 45 {
		t.Fatalf("unexpected spug poll settings: %+v", env)
	}

	env.Enabled = false
	env.Remark = "updated"
	env.SpugPollIntervalSec = 9
	env.SpugPollMaxMinutes = 60
	env.OfflineVerifyBufferSec = 0
	env.OfflineVerifyIntervalSec = 3
	env.OfflineVerifyMaxAttempts = 2
	env.OnlineVerifyIntervalSec = 4
	env.OnlineVerifyMaxAttempts = 2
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
	if items[0].OfflineVerifyBufferSec != 0 || items[0].OfflineVerifyIntervalSec != 3 || items[0].OfflineVerifyMaxAttempts != 2 {
		t.Fatalf("unexpected offline verify settings after update: %+v", items[0])
	}
	if items[0].OnlineVerifyIntervalSec != 4 || items[0].OnlineVerifyMaxAttempts != 2 {
		t.Fatalf("unexpected online verify settings after update: %+v", items[0])
	}
	if items[0].SpugPollIntervalSec != 9 || items[0].SpugPollMaxMinutes != 60 {
		t.Fatalf("unexpected spug poll settings after update: %+v", items[0])
	}

	if err := store.DeleteEnvironment(id); err != nil {
		t.Fatalf("delete environment: %v", err)
	}
	if _, err := store.GetEnvironment(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get deleted environment error = %v, want ErrNotFound", err)
	}
}
