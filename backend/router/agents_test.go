package router

import (
	"encoding/binary"
	"os"
	"strings"
	"testing"

	"nacos-switch-backend/internal/domain"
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
