package service

import (
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestAgentTokenChangeItems(t *testing.T) {
	changes := AgentTokenChangeItems(
		domain.AgentToken{Name: "old", Hostname: "", Enabled: true},
		domain.AgentToken{Name: "new", Hostname: "web-01", Enabled: false},
	)
	want := "：令牌名称、绑定主机、启用已修改"
	if changes != want {
		t.Fatalf("changes = %q, want %q", changes, want)
	}
}

func TestAgentTokenChangeItemsEmpty(t *testing.T) {
	changes := AgentTokenChangeItems(
		domain.AgentToken{Name: "same", Hostname: "web-01", Enabled: true},
		domain.AgentToken{Name: "same", Hostname: "web-01", Enabled: true},
	)
	if changes != "" {
		t.Fatalf("changes = %q, want empty", changes)
	}
}

func TestAgentBinaryUploadDetail(t *testing.T) {
	detail := AgentBinaryUploadDetail("nacos-nginx-agent", "linux", "amd64", "go1.26.11", 5*1024*1024, "abc123")
	want := "Agent 二进制文件 nacos-nginx-agent （平台：Linux，架构：amd64，通道：standard，Go：go1.26.11，大小：5.0 MB，sha256：abc123）已上传"
	if detail != want {
		t.Fatalf("detail = %q, want %q", detail, want)
	}
}

func TestAgentPushAuditDetail(t *testing.T) {
	detail := AgentPushAuditDetail("linux",
		[]string{"1.0.36"},
		[]string{"10.0.0.1", "10.0.0.2"},
		[]string{"10.0.0.3"},
		nil,
	)
	want := "推送 Agent 更新（平台：Linux，版本：1.0.36），推送成功：10.0.0.1、10.0.0.2，推送失败：10.0.0.3"
	if detail != want {
		t.Fatalf("detail = %q, want %q", detail, want)
	}
}
