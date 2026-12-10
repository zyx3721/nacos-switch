package service

import (
	"testing"
)

func TestHeartbeatDefaultRoleIsNginx(t *testing.T) {
	store := newAgentTokenStore(t)
	agentService := &AgentService{store: store, hub: NewAgentHub()}
	agentID, err := agentService.Heartbeat(HeartbeatRequest{
		UUID: "uuid-nginx", Hostname: "nginx-01", Platform: "linux", Arch: "amd64",
	})
	if err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	agent, err := store.GetAgent(agentID)
	if err != nil {
		t.Fatalf("get agent: %v", err)
	}
	if agent.Role != "nginx" {
		t.Fatalf("role = %q, want nginx", agent.Role)
	}
}

func TestHeartbeatRejectsInvalidRole(t *testing.T) {
	store := newAgentTokenStore(t)
	agentService := &AgentService{store: store, hub: NewAgentHub()}
	if _, err := agentService.Heartbeat(HeartbeatRequest{UUID: "uuid-bad", Role: "worker"}); err == nil {
		t.Fatal("expected invalid role error")
	}
}

func TestHeartbeatRequiresServiceLogPath(t *testing.T) {
	store := newAgentTokenStore(t)
	agentService := &AgentService{store: store, hub: NewAgentHub()}
	if _, err := agentService.Heartbeat(HeartbeatRequest{UUID: "uuid-svc", Role: "service"}); err == nil {
		t.Fatal("expected missing log path error")
	}
	if _, err := agentService.Heartbeat(HeartbeatRequest{
		UUID: "uuid-svc", Role: "service", ServiceLogs: map[string]string{"demo-web": "relative/path.log"},
	}); err == nil {
		t.Fatal("expected non-absolute log path error")
	}
	if _, err := agentService.Heartbeat(HeartbeatRequest{
		UUID: "uuid-svc", Role: "service", ServiceLogs: map[string]string{"demo-web": "/data/demo-web/logs/*.log"},
	}); err != nil {
		t.Fatalf("heartbeat with serviceLogs: %v", err)
	}
}

func TestHeartbeatAcceptsLegacyLogPaths(t *testing.T) {
	store := newAgentTokenStore(t)
	agentService := &AgentService{store: store, hub: NewAgentHub()}
	agentID, err := agentService.Heartbeat(HeartbeatRequest{
		UUID: "uuid-legacy", Role: "service",
		LogPaths: []string{"/data/apps/*/logs/default.log"},
	})
	if err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	agent, err := store.GetAgent(agentID)
	if err != nil {
		t.Fatalf("get agent: %v", err)
	}
	if len(agent.ServiceLogs) != 0 || len(agent.LogPaths) != 1 {
		t.Fatalf("unexpected agent: %+v", agent)
	}
}

func TestHeartbeatStoresServiceRoleAndFindsByIP(t *testing.T) {
	store := newAgentTokenStore(t)
	agentService := &AgentService{store: store, hub: NewAgentHub()}
	agentID, err := agentService.Heartbeat(HeartbeatRequest{
		UUID:     "uuid-svc",
		Hostname: "app-01-service",
		Platform: "linux",
		Arch:     "amd64",
		Role:     "service",
		ServiceLogs: map[string]string{
			"demo-web": "/data/apps/*/logs/default.log",
			"demo-api": "/opt/apps/*/logs/default.log",
		},
		IPs: []string{"192.0.2.10", "198.51.100.10"},
	})
	if err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	agent, err := store.GetAgent(agentID)
	if err != nil {
		t.Fatalf("get agent: %v", err)
	}
	if agent.Role != "service" || len(agent.ServiceLogs) != 2 || len(agent.LogPaths) != 2 || len(agent.IPs) != 2 {
		t.Fatalf("unexpected agent: %+v", agent)
	}
	found, err := agentService.FindServiceAgentByIP("198.51.100.10")
	if err != nil {
		t.Fatalf("find by ip: %v", err)
	}
	if found.ID != agentID {
		t.Fatalf("found agent %d, want %d", found.ID, agentID)
	}
	if _, err := agentService.FindServiceAgentByIP("203.0.113.10"); err == nil {
		t.Fatal("expected not found error")
	}
}

func TestFindServiceAgentIgnoresNginxRole(t *testing.T) {
	store := newAgentTokenStore(t)
	agentService := &AgentService{store: store, hub: NewAgentHub()}
	if _, err := agentService.Heartbeat(HeartbeatRequest{
		UUID: "uuid-nginx", Hostname: "nginx-01", Platform: "linux", Arch: "amd64",
		IPs: []string{"192.0.2.20"},
	}); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	if _, err := agentService.FindServiceAgentByIP("192.0.2.20"); err == nil {
		t.Fatal("nginx agent must not match service lookup")
	}
}
