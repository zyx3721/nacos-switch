package service

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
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
	monitor := NewSpugMonitorService(store, nil, nil)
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
	stored.RestoreStatus = "restored"
	if err := store.UpdateSpugReleaseMonitor(stored); err != nil {
		t.Fatalf("mark monitor finished: %v", err)
	}
	cleared, err := monitor.ClearFinished()
	if err != nil || cleared != 1 {
		t.Fatalf("clear finished monitors = %d, err = %v", cleared, err)
	}
	recent, err = monitor.ListRecent(10)
	if err != nil || len(recent) != 0 {
		t.Fatalf("recent monitors after clear = %#v, err = %v", recent, err)
	}
}
