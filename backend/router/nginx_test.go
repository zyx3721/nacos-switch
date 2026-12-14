package router

import (
	"path/filepath"
	"reflect"
	"testing"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
)

func TestNginxTargetFromRequestPreservesEnabledState(t *testing.T) {
	store, err := repository.Open(filepath.Join(t.TempDir(), "nginx-target.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	agentID, err := store.UpsertAgentHeartbeat(domain.Agent{
		UUID: "nginx-test-agent", Hostname: "nginx-test", Platform: "linux", Arch: "amd64",
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	app := &App{store: store}
	existing := domain.NginxTarget{Enabled: false}
	target, err := app.nginxTargetFromRequest(nginxTargetRequest{
		Name: "demo", AgentID: agentID, ConfPath: "/etc/nginx/conf.d/app.conf",
	}, &existing)
	if err != nil {
		t.Fatalf("build target: %v", err)
	}
	if target.Enabled {
		t.Fatal("existing disabled target became enabled")
	}
	created, err := app.nginxTargetFromRequest(nginxTargetRequest{
		Name: "new", AgentID: agentID, ConfPath: "/etc/nginx/conf.d/new.conf",
	}, nil)
	if err != nil {
		t.Fatalf("build new target: %v", err)
	}
	if !created.Enabled {
		t.Fatal("new target should default to enabled")
	}
}

func TestNginxConfPathLabel(t *testing.T) {
	cases := []struct {
		name     string
		confPath string
		want     string
	}{
		{name: "single", confPath: "/etc/nginx/conf.d/app.conf", want: "/etc/nginx/conf.d/app.conf"},
		{
			name:     "multiple lines",
			confPath: "/etc/nginx/conf.d/app.conf\n/etc/nginx/conf.d/extra.conf",
			want:     "/etc/nginx/conf.d/app.conf、/etc/nginx/conf.d/extra.conf",
		},
		{
			name:     "wildcard and crlf",
			confPath: "/etc/nginx/conf.d/app.conf\r\n\r\n/etc/nginx/conf.d/*.conf\r\n",
			want:     "/etc/nginx/conf.d/app.conf、/etc/nginx/conf.d/*.conf",
		},
	}
	for _, item := range cases {
		if got := nginxConfPathLabel(item.confPath); got != item.want {
			t.Fatalf("%s: nginxConfPathLabel = %q, want %q", item.name, got, item.want)
		}
	}
}

func TestNginxTargetRoleCheck(t *testing.T) {
	store, err := repository.Open(filepath.Join(t.TempDir(), "nginx-target-role.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	dualID, err := store.UpsertAgentHeartbeat(domain.Agent{
		UUID: "dual-agent", Hostname: "dual", Roles: []string{"nginx", "service"},
	})
	if err != nil {
		t.Fatalf("create dual agent: %v", err)
	}
	serviceID, err := store.UpsertAgentHeartbeat(domain.Agent{
		UUID: "service-agent", Hostname: "service", Roles: []string{"service"},
	})
	if err != nil {
		t.Fatalf("create service agent: %v", err)
	}
	app := &App{store: store}
	if _, err := app.nginxTargetFromRequest(nginxTargetRequest{
		Name: "dual", AgentID: dualID, ConfPath: "/etc/nginx/conf.d/dual.conf",
	}, nil); err != nil {
		t.Fatalf("dual role agent should be accepted: %v", err)
	}
	if _, err := app.nginxTargetFromRequest(nginxTargetRequest{
		Name: "service", AgentID: serviceID, ConfPath: "/etc/nginx/conf.d/service.conf",
	}, nil); err == nil {
		t.Fatal("service-only agent must be rejected")
	}
}

func TestNginxTargetChangeItemsFollowDialogOrder(t *testing.T) {
	before := domain.NginxTarget{
		Name:     "旧目标",
		AgentID:  1,
		ConfPath: "/etc/nginx/old.conf",
		Enabled:  true,
		Remark:   "旧备注",
	}
	after := domain.NginxTarget{
		Name:     "新目标",
		AgentID:  2,
		ConfPath: "/etc/nginx/new.conf",
		Enabled:  false,
		Remark:   "新备注",
	}

	want := []string{"名称", "Agent", "配置文件", "启用", "备注"}
	if got := nginxTargetChangeItems(before, after); !reflect.DeepEqual(got, want) {
		t.Fatalf("nginxTargetChangeItems() = %v, want %v", got, want)
	}
}
