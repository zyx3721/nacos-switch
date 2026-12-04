package repository

import (
	"path/filepath"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestAgentBinaryGoVersionRoundTrip(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "agent-binaries.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	id, err := store.CreateAgentBinary(domain.AgentBinary{
		Platform: "linux", Arch: "amd64", Version: "1.2.0", GoVersion: "go1.24.5",
		FileName: "agent", FilePath: "/tmp/agent", SHA256: "sha", Size: 1,
	})
	if err != nil {
		t.Fatalf("create binary: %v", err)
	}
	byID, err := store.GetAgentBinary(id)
	if err != nil {
		t.Fatalf("get binary: %v", err)
	}
	if byID.GoVersion != "go1.24.5" {
		t.Fatalf("go version = %q, want go1.24.5", byID.GoVersion)
	}
	latest, err := store.LatestAgentBinary("linux", "amd64")
	if err != nil || latest.GoVersion != "go1.24.5" {
		t.Fatalf("latest binary = %#v, err = %v", latest, err)
	}
	byVersion, err := store.GetAgentBinaryByVersion("linux", "amd64", "1.2.0")
	if err != nil || byVersion.GoVersion != "go1.24.5" {
		t.Fatalf("binary by version = %#v, err = %v", byVersion, err)
	}
	list, err := store.ListAgentBinaries()
	if err != nil || len(list) != 1 || list[0].GoVersion != "go1.24.5" {
		t.Fatalf("list = %#v, err = %v", list, err)
	}
}