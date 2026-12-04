package repository

import (
	"errors"
	"os"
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
	id, err := store.SaveAgentBinary(domain.AgentBinary{
		Platform: "linux", Arch: "amd64", Version: "1.2.0", GoVersion: "go1.24.5",
		FileName: "agent", FilePath: "/tmp/agent", SHA256: "sha", Size: 1,
	})
	if err != nil {
		t.Fatalf("save binary: %v", err)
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

func TestAgentBinarySlotReplace(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "agent-binaries.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	firstID, err := store.SaveAgentBinary(domain.AgentBinary{
		Platform: "linux", Arch: "arm64", Version: "1.0.2", FileName: "nacos-nginx-agent",
		FilePath: "/data/agents/linux-arm64/nacos-nginx-agent", SHA256: "old", Size: 1,
	})
	if err != nil {
		t.Fatalf("save first binary: %v", err)
	}
	secondID, err := store.SaveAgentBinary(domain.AgentBinary{
		Platform: "linux", Arch: "arm64", Version: "1.0.3", FileName: "nacos-nginx-agent",
		FilePath: "/data/agents/linux-arm64/nacos-nginx-agent", SHA256: "new", Size: 2,
	})
	if err != nil {
		t.Fatalf("save second binary: %v", err)
	}
	if firstID != secondID {
		t.Fatalf("slot id = %d after replace, want %d", secondID, firstID)
	}
	list, err := store.ListAgentBinaries()
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %#v, err = %v, want one slot", list, err)
	}
	if list[0].Version != "1.0.3" || list[0].SHA256 != "new" {
		t.Fatalf("slot = %#v, want replaced version", list[0])
	}
	if _, err := store.GetAgentBinaryByVersion("linux", "arm64", "1.0.2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old version err = %v, want ErrNotFound", err)
	}
}

func TestAgentBinarySlotMigrationDedupe(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent-binaries.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if _, err := store.db.Exec(`DROP INDEX IF EXISTS idx_agent_binary_slot`); err != nil {
		t.Fatalf("drop slot index: %v", err)
	}
	oldFile := filepath.Join(dir, "1.0.2-1796389349-nacos-nginx-agent")
	newFile := filepath.Join(dir, "1.0.2-nacos-nginx-agent")
	for _, file := range []string{oldFile, newFile} {
		if err := os.WriteFile(file, []byte("agent"), 0o755); err != nil {
			t.Fatalf("write binary file: %v", err)
		}
	}
	for _, item := range []struct{ version, file string }{{"1.0.2", oldFile}, {"1.0.2", newFile}} {
		if _, err := store.db.Exec(`INSERT INTO agent_binary(platform,arch,version,file_name,file_path,sha256,size,created_at)
			VALUES('linux','arm64',?,?,?,'sha',1,'')`, item.version, filepath.Base(item.file), item.file); err != nil {
			t.Fatalf("insert duplicate binary: %v", err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()
	list, err := reopened.ListAgentBinaries()
	if err != nil || len(list) != 1 || list[0].FilePath != newFile {
		t.Fatalf("list = %#v, err = %v, want latest slot only", list, err)
	}
	if _, err := os.Stat(oldFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old binary file stat err = %v, want removed", err)
	}
	if _, err := reopened.db.Exec(`INSERT INTO agent_binary(platform,arch,version,file_name,file_path,sha256,size,created_at)
		VALUES('linux','arm64','1.0.3','agent','/tmp/agent','sha',1,'')`); err == nil {
		t.Fatal("insert duplicate slot succeeded, want unique constraint")
	}
}
