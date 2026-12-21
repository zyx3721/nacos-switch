package service

import (
	"strings"
	"testing"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
)

func batchInstance(ip string, port int) nacos.Instance {
	return nacos.Instance{ServiceName: "ad-web", IP: ip, Port: port, Cluster: "DEFAULT"}
}

func TestValidateBatchPlanRejectsInvalidGroups(t *testing.T) {
	plan := domain.BatchPlan{"ad-web": [][]string{{"10.0.0.1:80", "10.0.0.1:80"}, {"10.0.0.2:80"}}}
	if err := ValidateBatchPlan(plan); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("duplicate plan error = %v, want duplicate address error", err)
	}
	if err := ValidateBatchPlan(domain.BatchPlan{"ad-web": [][]string{{"10.0.0.1:80"}}}); err == nil {
		t.Fatalf("single group plan should be rejected")
	}
	if err := ValidateBatchPlan(domain.BatchPlan{"ad-web": [][]string{{}, {"10.0.0.1:80"}}}); err == nil {
		t.Fatalf("empty group plan should be rejected")
	}
}

func TestValidateOperationSelectionRequiresOneCompleteGroup(t *testing.T) {
	plan := domain.BatchPlan{"ad-web": [][]string{
		{"10.0.0.1:80", "10.0.0.2:80"},
		{"10.0.0.3:80"},
	}}
	state := InitializeBatchPlanState(plan)

	firstGroup := []nacos.Instance{batchInstance("10.0.0.1", 80), batchInstance("10.0.0.2", 80)}
	selections, err := ValidateOperationSelection(plan, state, "offline", firstGroup)
	if err != nil {
		t.Fatalf("first group offline: %v", err)
	}
	if selections["ad-web"] != 1 {
		t.Fatalf("selected group = %d, want 1", selections["ad-web"])
	}

	if _, err := ValidateOperationSelection(plan, state, "offline", []nacos.Instance{batchInstance("10.0.0.1", 80)}); err == nil {
		t.Fatalf("partial group should be rejected")
	}
	if _, err := ValidateOperationSelection(plan, state, "offline", []nacos.Instance{batchInstance("10.0.0.3", 80)}); err == nil {
		t.Fatalf("second group before first group should be rejected")
	}
	if _, err := ValidateOperationSelection(plan, state, "offline", append(firstGroup, batchInstance("10.0.0.3", 80))); err == nil {
		t.Fatalf("multiple groups should be rejected")
	}
	if _, err := ValidateOperationSelection(plan, state, "online", firstGroup); err == nil {
		t.Fatalf("online before offline should be rejected")
	}
}

func TestBatchPlanStateAdvancesAfterOnline(t *testing.T) {
	plan := domain.BatchPlan{"ad-web": [][]string{
		{"10.0.0.1:80", "10.0.0.2:80"},
		{"10.0.0.3:80"},
	}}
	state := InitializeBatchPlanState(plan)
	firstGroup := []nacos.Instance{batchInstance("10.0.0.1", 80), batchInstance("10.0.0.2", 80)}

	if _, err := ValidateOperationSelection(plan, state, "offline", firstGroup); err != nil {
		t.Fatalf("offline first group: %v", err)
	}
	state = NextBatchPlanState(plan, state, "ad-web", 1, false)
	if state["ad-web"].Phase != batchPhaseOfflined {
		t.Fatalf("phase = %s, want offlined", state["ad-web"].Phase)
	}
	if _, err := ValidateOperationSelection(plan, state, "offline", firstGroup); err == nil {
		t.Fatalf("second offline before online should be rejected")
	}
	if _, err := ValidateOperationSelection(plan, state, "online", firstGroup); err != nil {
		t.Fatalf("online first group: %v", err)
	}
	state = NextBatchPlanState(plan, state, "ad-web", 1, true)
	if state["ad-web"].CurrentGroup != 2 || state["ad-web"].Phase != batchPhaseIdle {
		t.Fatalf("state after online = %+v, want current group 2 idle", state["ad-web"])
	}
	secondGroup := []nacos.Instance{batchInstance("10.0.0.3", 80)}
	if _, err := ValidateOperationSelection(plan, state, "offline", secondGroup); err != nil {
		t.Fatalf("offline second group: %v", err)
	}
}

func TestBatchPlanReleaseSelections(t *testing.T) {
	plan := domain.BatchPlan{
		"ad-web":    [][]string{{"10.0.0.1:80", "10.0.0.2:80"}, {"10.0.0.3:80"}},
		"ad-server": [][]string{{"10.0.1.1:80"}, {"10.0.1.2:80"}},
	}
	state := domain.BatchPlanState{
		"ad-web":    {CurrentGroup: 1, Phase: batchPhaseOfflined},
		"ad-server": {CurrentGroup: 1, Phase: batchPhaseIdle},
	}
	selections := BatchPlanReleaseSelections(
		plan,
		state,
		[]string{"ad-web", "ad-server"},
		[]string{"10.0.0.1:80", "10.0.0.2:80", "10.0.1.1:80"},
	)
	if len(selections) != 1 || selections["ad-web"] != 1 {
		t.Fatalf("selections = %#v, want ad-web group 1", selections)
	}
	if len(BatchPlanReleaseSelections(plan, state, []string{"ad-web"}, []string{"10.0.0.1:80"})) != 0 {
		t.Fatal("partial group coverage should not advance")
	}
	if len(BatchPlanReleaseSelections(plan, state, []string{"ad-server"}, []string{"10.0.0.1:80", "10.0.0.2:80"})) != 0 {
		t.Fatal("service name mismatch should not advance")
	}
	state["ad-web"] = domain.BatchGroupState{CurrentGroup: 2, Phase: batchPhaseOfflined}
	selections = BatchPlanReleaseSelections(plan, state, []string{"ad-web"}, []string{"10.0.0.3:80"})
	if len(selections) != 1 || selections["ad-web"] != 2 {
		t.Fatalf("current group 2 selections = %#v", selections)
	}
	state["ad-web"] = domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseIdle}
	if len(BatchPlanReleaseSelections(plan, state, []string{"ad-web"}, []string{"10.0.0.1:80", "10.0.0.2:80"})) != 0 {
		t.Fatal("idle group should not advance")
	}
}

func TestResolveBatchPlanReportsMissingAndUncoveredInstances(t *testing.T) {
	plan := domain.BatchPlan{"ad-web": [][]string{
		{"10.0.0.1:80", "10.0.0.2:80"},
		{"10.0.0.3:80"},
	}}
	view, warnings := ResolveBatchPlan(plan, nil, []nacos.Instance{
		batchInstance("10.0.0.1", 80),
		batchInstance("10.0.0.2", 80),
		batchInstance("10.0.0.3", 80),
		batchInstance("10.0.0.4", 80),
	})
	if len(view["ad-web"].Groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(view["ad-web"].Groups))
	}
	if view["ad-web"].Groups[0].State != groupStateAvailable {
		t.Fatalf("first group state = %s, want available", view["ad-web"].Groups[0].State)
	}
	if view["ad-web"].Groups[1].State != groupStateLocked {
		t.Fatalf("second group state = %s, want locked", view["ad-web"].Groups[1].State)
	}
	joined := strings.Join(warnings, "；")
	if !strings.Contains(joined, "10.0.0.4:80") || !strings.Contains(joined, "不在分批计划中") {
		t.Fatalf("warnings = %q, want uncovered instance warning", joined)
	}
}

func TestMergeBatchPlanStateResetsChangedService(t *testing.T) {
	oldPlan := domain.BatchPlan{
		"ad-web":    [][]string{{"10.0.0.1:80"}, {"10.0.0.2:80"}},
		"ad-server": [][]string{{"10.0.1.1:80"}, {"10.0.1.2:80"}},
	}
	oldState := domain.BatchPlanState{
		"ad-web":    {CurrentGroup: 2, Phase: batchPhaseIdle},
		"ad-server": {CurrentGroup: 1, Phase: batchPhaseOfflined},
	}
	newPlan := domain.BatchPlan{
		"ad-web":    [][]string{{"10.0.0.1:80"}, {"10.0.0.2:80"}},
		"ad-server": [][]string{{"10.0.1.1:80"}, {"10.0.1.3:80"}},
	}
	merged := MergeBatchPlanState(oldPlan, newPlan, oldState)
	if merged["ad-web"].CurrentGroup != 2 {
		t.Fatalf("unchanged service state = %+v, want preserved", merged["ad-web"])
	}
	if merged["ad-server"].CurrentGroup != 1 || merged["ad-server"].Phase != batchPhaseIdle {
		t.Fatalf("changed service state = %+v, want reset", merged["ad-server"])
	}
}

func TestReconcileBatchPlanStateRecoversCurrentGroup(t *testing.T) {
	plan := domain.BatchPlan{
		"ad-web":  [][]string{{"10.0.0.1:80", "10.0.0.2:80"}, {"10.0.0.3:80"}},
		"kpi-web": [][]string{{"10.0.1.1:80"}, {"10.0.1.2:80"}},
	}
	state := domain.BatchPlanState{
		"ad-web":  {CurrentGroup: 1, Phase: batchPhaseOfflined},
		"kpi-web": {CurrentGroup: 2, Phase: batchPhaseOfflined},
	}
	instances := []nacos.Instance{
		{ServiceName: "ad-web", IP: "10.0.0.1", Port: 80, Enabled: true},
		{ServiceName: "ad-web", IP: "10.0.0.2", Port: 80, Enabled: true},
		{ServiceName: "ad-web", IP: "10.0.0.3", Port: 80, Enabled: false},
		{ServiceName: "kpi-web", IP: "10.0.1.1", Port: 80, Enabled: true},
		{ServiceName: "kpi-web", IP: "10.0.1.2", Port: 80, Enabled: false},
	}
	recovered, recoveries := ReconcileBatchPlanState(plan, state, instances)
	if len(recoveries) != 1 || recoveries[0].ServiceName != "ad-web" || recoveries[0].GroupIndex != 1 {
		t.Fatalf("recoveries = %+v, want ad-web group 1", recoveries)
	}
	if recovered["ad-web"] != (domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseIdle}) {
		t.Fatalf("ad-web state = %+v, want idle group 1", recovered["ad-web"])
	}
	if recovered["kpi-web"].Phase != batchPhaseOfflined {
		t.Fatalf("kpi-web should stay offlined, got %+v", recovered["kpi-web"])
	}
	if state["ad-web"].Phase != batchPhaseOfflined {
		t.Fatalf("input state should not be mutated")
	}
	again, recoveriesAgain := ReconcileBatchPlanState(plan, recovered, instances)
	if len(recoveriesAgain) != 0 || again["ad-web"].Phase != batchPhaseIdle {
		t.Fatalf("reconcile should be idempotent, got %+v recoveries=%+v", again, recoveriesAgain)
	}
}

func TestReconcileBatchPlanStateSkipsPartialMissingAndIdle(t *testing.T) {
	plan := domain.BatchPlan{"ad-web": [][]string{{"10.0.0.1:80", "10.0.0.2:80"}, {"10.0.0.3:80"}}}
	offlined := domain.BatchPlanState{"ad-web": {CurrentGroup: 1, Phase: batchPhaseOfflined}}
	partial := []nacos.Instance{
		{ServiceName: "ad-web", IP: "10.0.0.1", Port: 80, Enabled: true},
		{ServiceName: "ad-web", IP: "10.0.0.2", Port: 80, Enabled: false},
	}
	if _, recoveries := ReconcileBatchPlanState(plan, offlined, partial); len(recoveries) != 0 {
		t.Fatalf("partial online should not recover: %+v", recoveries)
	}
	missing := []nacos.Instance{{ServiceName: "ad-web", IP: "10.0.0.1", Port: 80, Enabled: true}}
	if _, recoveries := ReconcileBatchPlanState(plan, offlined, missing); len(recoveries) != 0 {
		t.Fatalf("missing address should not recover: %+v", recoveries)
	}
	idle := domain.BatchPlanState{"ad-web": {CurrentGroup: 1, Phase: batchPhaseIdle}}
	full := []nacos.Instance{
		{ServiceName: "ad-web", IP: "10.0.0.1", Port: 80, Enabled: true},
		{ServiceName: "ad-web", IP: "10.0.0.2", Port: 80, Enabled: true},
	}
	if _, recoveries := ReconcileBatchPlanState(plan, idle, full); len(recoveries) != 0 {
		t.Fatalf("idle state should not recover: %+v", recoveries)
	}
	if _, recoveries := ReconcileBatchPlanState(nil, offlined, full); len(recoveries) != 0 {
		t.Fatalf("empty plan should not recover: %+v", recoveries)
	}
}
