package router

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nacos-switch-backend/config"
	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
)

func TestReadGoVersionFromCurrentExecutable(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve executable: %v", err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatalf("read executable: %v", err)
	}
	version := readGoVersion(data)
	if !strings.HasPrefix(version, "go") {
		t.Fatalf("readGoVersion(%q) = %q, want go-prefixed version", executable, version)
	}
}

func fakeAgentBinary(version string) []byte {
	header := make([]byte, 64)
	copy(header, []byte{0x7f, 'E', 'L', 'F'})
	binary.LittleEndian.PutUint16(header[18:20], 0x3e)
	return append(header, []byte(" nacos-nginx-agent-version:"+version)...)
}

func TestUploadAgentBinaryReplacesSlot(t *testing.T) {
	dataDir := t.TempDir()
	store, err := repository.Open(filepath.Join(dataDir, "agents.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	app, err := New(config.Config{DataDir: dataDir}, store, nil)
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	upload := func(version string) {
		body := &bytes.Buffer{}
		writer := multipart.NewWriter(body)
		part, err := writer.CreateFormFile("file", "nacos-nginx-agent")
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := part.Write(fakeAgentBinary(version)); err != nil {
			t.Fatalf("write form file: %v", err)
		}
		if err := writer.WriteField("platform", "linux"); err != nil {
			t.Fatalf("write platform: %v", err)
		}
		if err := writer.Close(); err != nil {
			t.Fatalf("close multipart writer: %v", err)
		}
		request := httptest.NewRequest(http.MethodPost, "/api/agents/binaries", body)
		request.Header.Set("Content-Type", writer.FormDataContentType())
		recorder := httptest.NewRecorder()
		app.uploadAgentBinary(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("upload %s status = %d, body = %s", version, recorder.Code, recorder.Body.String())
		}
	}
	upload("1.0.2")
	upload("1.0.3")

	list, err := store.ListAgentBinaries()
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %#v, err = %v, want one slot", list, err)
	}
	if list[0].Version != "1.0.3" || list[0].FilePath != filepath.Join(dataDir, "agents", "linux-amd64", "nacos-nginx-agent") {
		t.Fatalf("slot = %#v, want replaced binary", list[0])
	}
	entries, err := os.ReadDir(filepath.Join(dataDir, "agents", "linux-amd64"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "nacos-nginx-agent" {
		t.Fatalf("directory entries = %#v, err = %v, want only slot file", entries, err)
	}
}

func TestPushAgentUpdatesByPlatform(t *testing.T) {
	dataDir := t.TempDir()
	store, err := repository.Open(filepath.Join(dataDir, "agents.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	app, err := New(config.Config{DataDir: dataDir}, store, nil)
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	agents := []struct {
		uuid, hostname, ip, arch string
	}{
		{"amd64-agent", "amd64-host", "10.0.0.1", "amd64"},
		{"arm64-agent", "arm64-host", "10.0.0.2", "arm64"},
	}
	for _, item := range agents {
		id, err := store.UpsertAgentHeartbeat(domain.Agent{
			UUID: item.uuid, Hostname: item.hostname, Platform: "linux", Arch: item.arch,
			Version: "1.0.0", IP: item.ip, AutoUpdate: true,
		})
		if err != nil {
			t.Fatalf("upsert agent %s: %v", item.arch, err)
		}
		if err := store.MarkAgentOffline(id); err != nil {
			t.Fatalf("mark agent offline: %v", err)
		}
	}
	if _, err := store.SaveAgentBinary(domain.AgentBinary{
		Platform: "linux", Arch: "amd64", Version: "1.0.3", FileName: "nacos-nginx-agent",
		FilePath: filepath.Join(dataDir, "agents", "linux-amd64", "nacos-nginx-agent"),
		SHA256:   "sha", Size: 1,
	}); err != nil {
		t.Fatalf("save binary: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/agents/push",
		bytes.NewBufferString(`{"platform":"linux","all":true}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	app.pushAgentUpdates(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("push status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Data struct {
			Platform string `json:"platform"`
			Total    int    `json:"total"`
			Skipped  int    `json:"skipped"`
			Results  []struct {
				AgentID       int64  `json:"agentId"`
				Arch          string `json:"arch"`
				TargetVersion string `json:"targetVersion"`
				Status        string `json:"status"`
				Message       string `json:"message"`
			} `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Data.Platform != "linux" || payload.Data.Total != 2 || payload.Data.Skipped != 2 {
		t.Fatalf("payload = %+v, want two skipped linux agents", payload.Data)
	}
	byArch := make(map[string]string, len(payload.Data.Results))
	for _, item := range payload.Data.Results {
		byArch[item.Arch] = item.Status + "|" + item.Message + "|" + item.TargetVersion
	}
	if got := byArch["amd64"]; got != "skipped|Agent 离线|1.0.3" {
		t.Fatalf("amd64 result = %q", got)
	}
	if got := byArch["arm64"]; got != "skipped|未上传匹配版本|" {
		t.Fatalf("arm64 result = %q", got)
	}
}

func TestNacosAgentVersionPattern(t *testing.T) {
	data := []byte("binary-text nacos-nginx-agent-version:1.2.3 more")
	match := nacosAgentVersionPattern.FindSubmatch(data)
	if len(match) < 2 || string(match[1]) != "1.2.3" {
		t.Fatalf("version match = %#v", match)
	}
}

func TestAgentLogName(t *testing.T) {
	cases := []struct {
		name  string
		agent domain.Agent
		want  string
	}{
		{name: "hostname", agent: domain.Agent{Hostname: "nginx-01", IP: "10.0.0.1"}, want: "nginx-01"},
		{name: "ip fallback", agent: domain.Agent{IP: "10.0.0.1"}, want: "10.0.0.1"},
		{name: "id fallback", agent: domain.Agent{}, want: "#7"},
	}
	for _, item := range cases {
		if got := agentLogName(item.agent, 7); got != item.want {
			t.Fatalf("%s: agentLogName = %q, want %q", item.name, got, item.want)
		}
	}
}

func TestResolveUploadArch(t *testing.T) {
	newELF := func(machine uint16) []byte {
		header := make([]byte, 20)
		copy(header, []byte{0x7f, 'E', 'L', 'F'})
		binary.LittleEndian.PutUint16(header[18:20], machine)
		return header
	}
	cases := []struct {
		name      string
		platform  string
		requested string
		data      []byte
		want      string
		wantErr   string
	}{
		{name: "linux ignores requested arch", platform: "linux", requested: "amd64", data: newELF(0xb7), want: "arm64"},
		{name: "linux detects without requested arch", platform: "linux", requested: "", data: newELF(0xb7), want: "arm64"},
		{name: "linux rejects non-ELF", platform: "linux", requested: "amd64", data: []byte("plain"), wantErr: "仅接受 ELF"},
		{name: "windows keeps requested arch", platform: "windows", requested: "arm64", data: []byte("MZ"), want: "arm64"},
		{name: "windows rejects missing arch", platform: "windows", requested: "", data: []byte("MZ"), wantErr: "架构必须是"},
		{name: "windows rejects invalid arch", platform: "windows", requested: "x86", data: []byte("MZ"), wantErr: "架构必须是"},
	}
	for _, item := range cases {
		got, err := resolveUploadArch(item.platform, item.requested, item.data)
		if item.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), item.wantErr) {
				t.Fatalf("%s: err = %v, want contains %q", item.name, err, item.wantErr)
			}
			continue
		}
		if err != nil || got != item.want {
			t.Fatalf("%s: resolveUploadArch = %q, %v, want %q", item.name, got, err, item.want)
		}
	}
}

func TestValidateLinuxBinary(t *testing.T) {
	newELF := func(machine uint16) []byte {
		header := make([]byte, 20)
		copy(header, []byte{0x7f, 'E', 'L', 'F'})
		binary.LittleEndian.PutUint16(header[18:20], machine)
		return header
	}
	if arch, err := validateLinuxBinary(newELF(0x3e)); err != nil || arch != "amd64" {
		t.Fatalf("amd64 ELF = %q, %v", arch, err)
	}
	if arch, err := validateLinuxBinary(newELF(0xb7)); err != nil || arch != "arm64" {
		t.Fatalf("arm64 ELF = %q, %v", arch, err)
	}
	if _, err := validateLinuxBinary([]byte("not an elf binary")); err == nil || !strings.Contains(err.Error(), "仅接受 ELF") {
		t.Fatalf("non-ELF error = %v", err)
	}
	if _, err := validateLinuxBinary(newELF(0x28)); err == nil || !strings.Contains(err.Error(), "不支持的 ELF 架构") {
		t.Fatalf("unsupported machine error = %v", err)
	}
}
