package service

import (
	"strings"
	"testing"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
)

func TestClaimRegistryAllowsDifferentInstancesInSameEnvironment(t *testing.T) {
	registry := newClaimRegistry()
	env := domain.Environment{ID: 1, Name: "生产环境"}
	first := nacos.Instance{ServiceName: "order", IP: "10.0.0.1", Port: 8080, Cluster: "DEFAULT"}
	second := nacos.Instance{ServiceName: "order", IP: "10.0.0.2", Port: 8080, Cluster: "DEFAULT"}

	claimed, conflicts := registry.claim(11, env, "offline", "10.0.0.8", []nacos.Instance{first})
	if len(claimed) != 1 || len(conflicts) != 0 {
		t.Fatalf("first claim = (%d, %d), want (1, 0)", len(claimed), len(conflicts))
	}
	claimed, conflicts = registry.claim(12, env, "offline", "10.0.0.9", []nacos.Instance{second})
	if len(claimed) != 1 || len(conflicts) != 0 {
		t.Fatalf("different instance claim = (%d, %d), want (1, 0)", len(claimed), len(conflicts))
	}
}

func TestClaimRegistryRejectsSameInstanceAcrossBatches(t *testing.T) {
	registry := newClaimRegistry()
	env := domain.Environment{ID: 1, Name: "生产环境"}
	instance := nacos.Instance{ServiceName: "order", IP: "10.0.0.1", Port: 8080, Cluster: "DEFAULT"}

	claimed, conflicts := registry.claim(21, env, "offline", "10.0.0.8", []nacos.Instance{instance})
	if len(claimed) != 1 || len(conflicts) != 0 {
		t.Fatalf("first claim = (%d, %d), want (1, 0)", len(claimed), len(conflicts))
	}
	claimed, conflicts = registry.claim(22, env, "online", "10.0.0.9", []nacos.Instance{instance})
	if len(claimed) != 0 || len(conflicts) != 1 {
		t.Fatalf("conflicting claim = (%d, %d), want (0, 1)", len(claimed), len(conflicts))
	}
	if conflicts[0].Holder.OperationID != 21 {
		t.Fatalf("holder operation = %d, want 21", conflicts[0].Holder.OperationID)
	}
	message := conflictMessage(conflicts[0])
	for _, expected := range []string{"批次 #21", "下线", "10.0.0.8", "已跳过"} {
		if !strings.Contains(message, expected) {
			t.Fatalf("conflict message %q does not contain %q", message, expected)
		}
	}
}

func TestClaimRegistryIsolatedByEnvironment(t *testing.T) {
	registry := newClaimRegistry()
	instance := nacos.Instance{ServiceName: "order", IP: "10.0.0.1", Port: 8080, Cluster: "DEFAULT"}
	firstEnv := domain.Environment{ID: 1, Name: "生产环境"}
	secondEnv := domain.Environment{ID: 2, Name: "测试环境"}

	if claimed, conflicts := registry.claim(31, firstEnv, "offline", "", []nacos.Instance{instance}); len(claimed) != 1 || len(conflicts) != 0 {
		t.Fatalf("first env claim = (%d, %d), want (1, 0)", len(claimed), len(conflicts))
	}
	if claimed, conflicts := registry.claim(32, secondEnv, "offline", "", []nacos.Instance{instance}); len(claimed) != 1 || len(conflicts) != 0 {
		t.Fatalf("second env claim = (%d, %d), want (1, 0)", len(claimed), len(conflicts))
	}
}

func TestClaimRegistryReleaseAllowsReclaim(t *testing.T) {
	registry := newClaimRegistry()
	env := domain.Environment{ID: 1, Name: "生产环境"}
	instance := nacos.Instance{ServiceName: "order", IP: "10.0.0.1", Port: 8080, Cluster: "DEFAULT"}

	if claimed, conflicts := registry.claim(41, env, "offline", "", []nacos.Instance{instance}); len(claimed) != 1 || len(conflicts) != 0 {
		t.Fatalf("first claim = (%d, %d), want (1, 0)", len(claimed), len(conflicts))
	}
	registry.release(41)
	if claimed, conflicts := registry.claim(42, env, "online", "", []nacos.Instance{instance}); len(claimed) != 1 || len(conflicts) != 0 {
		t.Fatalf("reclaim after release = (%d, %d), want (1, 0)", len(claimed), len(conflicts))
	}
}

func TestNormalizeInstancesDeduplicates(t *testing.T) {
	instance := nacos.Instance{ServiceName: "order", IP: "10.0.0.1", Port: 8080, Cluster: "DEFAULT"}
	result := normalizeInstances([]nacos.Instance{instance, instance})
	if len(result) != 1 {
		t.Fatalf("normalized instances = %d, want 1", len(result))
	}
}
