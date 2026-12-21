package service

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/repository"
)

func TestSpugStatusStateAndLabel(t *testing.T) {
	cases := []struct {
		status string
		state  string
		label  string
	}{
		{"0", "monitoring", "待审核"},
		{"1", "monitoring", "待发布"},
		{"2", "monitoring", "发布中"},
		{"3", "success", "发布成功"},
		{"4", "success", "灰度成功"},
		{"-1", "failed", "审核驳回"},
		{"-3", "failed", "发布失败"},
	}
	for _, item := range cases {
		if got := spugStatusState(item.status); got != item.state {
			t.Fatalf("spugStatusState(%s) = %s, want %s", item.status, got, item.state)
		}
		if got := SpugStatusLabel(item.status); got != item.label {
			t.Fatalf("SpugStatusLabel(%s) = %s, want %s", item.status, got, item.label)
		}
	}
}

func TestOutputTextAndOrder(t *testing.T) {
	if got := outputText(json.RawMessage(`"hello"`)); got != "hello" {
		t.Fatalf("outputText string = %q", got)
	}
	if got := outputText(json.RawMessage(`{"step":1}`)); got != `{"step":1}` {
		t.Fatalf("outputText object = %q", got)
	}
	keys := []string{"12", "local", "3"}
	want := []string{"local", "3", "12"}
	for index := 0; index < len(keys); index++ {
		for next := index + 1; next < len(keys); next++ {
			if outputLess(keys[next], keys[index]) {
				keys[index], keys[next] = keys[next], keys[index]
			}
		}
	}
	for index := range want {
		if keys[index] != want[index] {
			t.Fatalf("ordered keys = %#v, want %#v", keys, want)
		}
	}
}

func TestTrackSpugReleaseMonitor(t *testing.T) {
	store, err := repository.Open(filepath.Join(t.TempDir(), "spug-monitor.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "ERP-PRO", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 8, Enabled: true,
		SpugPollIntervalSec: 5, SpugPollMaxMinutes: 10,
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	monitor := NewSpugMonitorService(store, nil, nil, nil)
	items, err := monitor.Track("SPUG-1-1", envID, 0, []SpugCreateLink{
		{
			RequestID: 100, Executed: true, Status: "2",
			ServiceNames: []string{"ad-server"},
			Addresses:    []string{"10.0.0.1:8080"},
		},
		{RequestID: 101, Executed: false},
	})
	if err != nil {
		t.Fatalf("track monitor: %v", err)
	}
	if len(items) != 1 || items[0].RequestID != 100 {
		t.Fatalf("monitors = %#v", items)
	}
	stored, err := store.GetSpugReleaseMonitorByRequest(100)
	if err != nil {
		t.Fatalf("get monitor: %v", err)
	}
	if stored.BatchID != "SPUG-1-1" || stored.ReleaseStatus != "monitoring" || stored.RestoreStatus != "pending" {
		t.Fatalf("stored monitor = %#v", stored)
	}
	if stored.PollInterval != 5 || len(stored.Addresses) != 1 || stored.Addresses[0] != "10.0.0.1:8080" {
		t.Fatalf("stored monitor details = %#v", stored)
	}
	recent, err := monitor.ListRecent(10)
	if err != nil {
		t.Fatalf("list recent monitors: %v", err)
	}
	if len(recent) != 1 || recent[0].EnvName != "ERP-PRO" {
		t.Fatalf("recent monitors = %#v", recent)
	}
	stored.ReleaseStatus = "success"
	stored.RestoreStatus = restoreStatusWaitingOnline
	if err := store.UpdateSpugReleaseMonitor(stored); err != nil {
		t.Fatalf("mark monitor waiting online: %v", err)
	}
	active, err := store.ListActiveSpugReleaseMonitors()
	if err != nil || len(active) != 1 {
		t.Fatalf("active waiting monitors = %#v, err = %v", active, err)
	}
	cleared, err := monitor.ClearFinished()
	if err != nil || cleared != 0 {
		t.Fatalf("clear waiting monitors = %d, err = %v", cleared, err)
	}
	stored.RestoreStatus = "restored"
	if err := store.UpdateSpugReleaseMonitor(stored); err != nil {
		t.Fatalf("mark monitor finished: %v", err)
	}
	cleared, err = monitor.ClearFinished()
	if err != nil || cleared != 1 {
		t.Fatalf("clear finished monitors = %d, err = %v", cleared, err)
	}
	recent, err = monitor.ListRecent(10)
	if err != nil || len(recent) != 0 {
		t.Fatalf("recent monitors after clear = %#v, err = %v", recent, err)
	}
}

func TestOnlineWaitDeadline(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	minimum := now.Add(spugOnlineWaitMin).Format(time.RFC3339)
	if got := onlineWaitDeadline("", now); got != minimum {
		t.Fatalf("empty deadline = %q, want %q", got, minimum)
	}
	if got := onlineWaitDeadline(now.Add(time.Minute).Format(time.RFC3339), now); got != minimum {
		t.Fatalf("short deadline = %q, want %q", got, minimum)
	}
	later := now.Add(10 * time.Minute).Format(time.RFC3339)
	if got := onlineWaitDeadline(later, now); got != later {
		t.Fatalf("later deadline = %q, want %q", got, later)
	}
}

func TestReleaseNeedsOnlineWait(t *testing.T) {
	item := domain.SpugReleaseMonitor{
		ServiceNames: []string{"ad-web"},
		Addresses:    []string{"10.0.0.1:8080"},
	}
	if !releaseNeedsOnlineWait(item) {
		t.Fatal("release with service and address should wait online")
	}
	item.Addresses = nil
	if releaseNeedsOnlineWait(item) {
		t.Fatal("release without addresses should not wait online")
	}
}

func TestAdvanceBatchPlanAfterRelease(t *testing.T) {
	store, err := repository.Open(filepath.Join(t.TempDir(), "spug-batch.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "ERP-PRO", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT", Parallel: 8, Enabled: true,
		BatchPlan: domain.BatchPlan{
			"ad-web": [][]string{{"10.0.0.1:8080"}, {"10.0.0.2:8080"}},
		},
		BatchPlanState: domain.BatchPlanState{
			"ad-web": {CurrentGroup: 1, Phase: batchPhaseOfflined},
		},
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	service := &OperationService{store: store}
	if err := service.advanceBatchPlanAfterRelease(envID, []string{"ad-web"}, []string{"10.0.0.1:8080"}); err != nil {
		t.Fatalf("advance batch plan: %v", err)
	}
	env, err := store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	state := env.BatchPlanState["ad-web"]
	if state.CurrentGroup != 2 || state.Phase != batchPhaseIdle {
		t.Fatalf("batch state = %+v, want group 2 idle", state)
	}
}

func TestReleaseAddressesOnlineUsesDecryptedCredentials(t *testing.T) {
	fake := newFakeNacosAuthServer(t, "nacos", "secret")
	fake.setInstances("demo-web",
		nacos.Instance{IP: "172.31.0.11", Port: 80, Cluster: "DEFAULT", Enabled: true},
		nacos.Instance{IP: "172.31.0.12", Port: 80, Cluster: "DEFAULT", Enabled: true},
	)
	envID, store, cipher := createEncryptedBatchEnvironment(t, fake.server.URL, domain.BatchPlanState{
		"demo-web": {CurrentGroup: 1, Phase: batchPhaseOfflined},
	})
	monitor := &SpugMonitorService{store: store, cipher: cipher}
	online, err := monitor.releaseAddressesOnline(context.Background(), domain.SpugReleaseMonitor{
		EnvID:        envID,
		ServiceNames: []string{"demo-web"},
		Addresses:    []string{"172.31.0.11:80", "172.31.0.12:80"},
	})
	if err != nil {
		t.Fatalf("release addresses online: %v", err)
	}
	if !online {
		t.Fatal("release addresses should be online")
	}
}
