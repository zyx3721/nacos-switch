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

func TestBatchPlanProgressNormalizesServices(t *testing.T) {
	plan := domain.BatchPlan{
		"pm-web":     [][]string{{"10.0.2.1:80"}, {"10.0.2.2:80"}},
		"ad-web":     [][]string{{"10.0.0.1:80"}, {"10.0.0.2:80"}},
		"static-web": [][]string{{"10.0.3.1:80"}, {"10.0.3.2:80"}},
		"kpi-web":    [][]string{{"10.0.1.1:80"}, {"10.0.1.2:80"}},
	}
	state := domain.BatchPlanState{
		"pm-web":  {CurrentGroup: 2, Phase: batchPhaseIdle},
		"ad-web":  {CurrentGroup: 1, Phase: batchPhaseOfflined},
		"kpi-web": {CurrentGroup: 9, Phase: "legacy"},
	}
	progress := BatchPlanProgress(plan, state)
	wantNames := []string{"ad-web", "kpi-web", "pm-web", "static-web"}
	if len(progress) != len(wantNames) {
		t.Fatalf("progress count = %d, want %d", len(progress), len(wantNames))
	}
	for index, name := range wantNames {
		if progress[index].ServiceName != name {
			t.Fatalf("progress[%d].ServiceName = %s, want %s", index, progress[index].ServiceName, name)
		}
		if progress[index].TotalGroups != 2 {
			t.Fatalf("%s totalGroups = %d, want 2", name, progress[index].TotalGroups)
		}
	}
	if progress[0].Initial || progress[0].Phase != batchPhaseOfflined || progress[0].CurrentGroup != 1 {
		t.Fatalf("ad-web progress = %+v, want non-initial offlined group 1", progress[0])
	}
	if !progress[1].Initial || progress[1].Phase != batchPhaseIdle || progress[1].CurrentGroup != 1 {
		t.Fatalf("kpi-web progress = %+v, want normalized initial state", progress[1])
	}
	if progress[2].Initial || progress[2].CurrentGroup != 2 || progress[2].Phase != batchPhaseIdle {
		t.Fatalf("pm-web progress = %+v, want non-initial idle group 2", progress[2])
	}
	if !progress[3].Initial || progress[3].CurrentGroup != 1 || progress[3].Phase != batchPhaseIdle {
		t.Fatalf("static-web progress = %+v, want initial state for missing state", progress[3])
	}
}

func TestResetBatchPlanServicesResetsSelectedOnly(t *testing.T) {
	plan := domain.BatchPlan{
		"ad-web":     [][]string{{"10.0.0.1:80"}, {"10.0.0.2:80"}},
		"kpi-web":    [][]string{{"10.0.1.1:80"}, {"10.0.1.2:80"}},
		"static-web": [][]string{{"10.0.2.1:80"}, {"10.0.2.2:80"}},
	}
	state := domain.BatchPlanState{
		"ad-web":  {CurrentGroup: 2, Phase: batchPhaseIdle},
		"kpi-web": {CurrentGroup: 1, Phase: batchPhaseOfflined},
	}
	next, reset, err := ResetBatchPlanServices(plan, state, []string{" ad-web ", "ad-web"})
	if err != nil {
		t.Fatalf("reset selected services: %v", err)
	}
	if len(reset) != 1 || reset[0] != "ad-web" {
		t.Fatalf("reset services = %v, want [ad-web]", reset)
	}
	if next["ad-web"] != (domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseIdle}) {
		t.Fatalf("ad-web state = %+v, want initial", next["ad-web"])
	}
	if next["kpi-web"] != (domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseOfflined}) {
		t.Fatalf("kpi-web state = %+v, want preserved offlined", next["kpi-web"])
	}
	if next["static-web"] != (domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseIdle}) {
		t.Fatalf("static-web state = %+v, want initial", next["static-web"])
	}
	if state["ad-web"].CurrentGroup != 2 {
		t.Fatalf("input state should not be mutated")
	}

	if _, _, err := ResetBatchPlanServices(domain.BatchPlan{}, state, []string{"ad-web"}); err == nil || !strings.Contains(err.Error(), "未配置实例分批计划") {
		t.Fatalf("empty plan error = %v, want unconfigured plan", err)
	}
	if _, _, err := ResetBatchPlanServices(plan, state, nil); err == nil || !strings.Contains(err.Error(), "请选择") {
		t.Fatalf("empty selection error = %v, want selection error", err)
	}
	if _, _, err := ResetBatchPlanServices(plan, state, []string{" "}); err == nil || !strings.Contains(err.Error(), "服务名不能为空") {
		t.Fatalf("blank service error = %v, want blank error", err)
	}
	if _, _, err := ResetBatchPlanServices(plan, state, []string{"missing"}); err == nil || !strings.Contains(err.Error(), "未配置分批计划") {
		t.Fatalf("unknown service error = %v, want unknown error", err)
	}
}

func TestAdjustBatchPlanServicesSetsTargetAndPreservesOthers(t *testing.T) {
	plan := domain.BatchPlan{
		"ad-server": [][]string{{"10.0.0.1:80"}, {"10.0.0.2:80"}},
		"ad-web":    [][]string{{"10.0.1.1:80"}, {"10.0.1.2:80"}, {"10.0.1.3:80"}},
		"kpi-web":   [][]string{{"10.0.2.1:80"}, {"10.0.2.2:80"}},
	}
	state := domain.BatchPlanState{
		"ad-server": {CurrentGroup: 1, Phase: batchPhaseOfflined},
		"ad-web":    {CurrentGroup: 1, Phase: batchPhaseOfflined},
		"kpi-web":   {CurrentGroup: 2, Phase: batchPhaseIdle},
	}
	next, changes, err := AdjustBatchPlanServices(plan, state, []BatchPlanAdjustItem{
		{ServiceName: " ad-web ", TargetGroup: 2},
		{ServiceName: "ad-server", TargetGroup: 2},
	})
	if err != nil {
		t.Fatalf("adjust services: %v", err)
	}
	if next["ad-web"] != (domain.BatchGroupState{CurrentGroup: 2, Phase: batchPhaseIdle}) {
		t.Fatalf("ad-web state = %+v, want group 2 idle", next["ad-web"])
	}
	if next["ad-server"] != (domain.BatchGroupState{CurrentGroup: 2, Phase: batchPhaseIdle}) {
		t.Fatalf("ad-server state = %+v, want group 2 idle", next["ad-server"])
	}
	if next["kpi-web"] != (domain.BatchGroupState{CurrentGroup: 2, Phase: batchPhaseIdle}) {
		t.Fatalf("kpi-web state = %+v, want preserved group 2 idle", next["kpi-web"])
	}
	if len(changes) != 2 || changes[0].ServiceName != "ad-server" || changes[1].ServiceName != "ad-web" {
		t.Fatalf("changes = %+v, want sorted ad-server and ad-web", changes)
	}
	if changes[0].PreviousGroup != 1 || changes[0].PreviousPhase != batchPhaseOfflined ||
		changes[0].CurrentGroup != 2 || changes[0].TotalGroups != 2 {
		t.Fatalf("ad-server change = %+v", changes[0])
	}
	if state["ad-web"].CurrentGroup != 1 || state["ad-server"].Phase != batchPhaseOfflined {
		t.Fatalf("input state should not be mutated: %+v", state)
	}
	same, sameChanges, err := AdjustBatchPlanServices(plan, domain.BatchPlanState{
		"ad-web": {CurrentGroup: 1, Phase: batchPhaseOfflined},
	}, []BatchPlanAdjustItem{{ServiceName: "ad-web", TargetGroup: 1}})
	if err != nil {
		t.Fatalf("adjust current offlined group: %v", err)
	}
	if same["ad-web"] != (domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseIdle}) {
		t.Fatalf("same group state = %+v, want idle", same["ad-web"])
	}
	if len(sameChanges) != 1 || sameChanges[0].PreviousPhase != batchPhaseOfflined {
		t.Fatalf("same group changes = %+v", sameChanges)
	}
}

func TestAdjustBatchPlanServicesRejectsInvalidRequests(t *testing.T) {
	plan := domain.BatchPlan{
		"ad-web": [][]string{{"10.0.0.1:80"}, {"10.0.0.2:80"}},
	}
	state := domain.BatchPlanState{
		"ad-web": {CurrentGroup: 1, Phase: batchPhaseIdle},
	}
	cases := []struct {
		name    string
		plan    domain.BatchPlan
		items   []BatchPlanAdjustItem
		message string
	}{
		{"empty plan", domain.BatchPlan{}, []BatchPlanAdjustItem{{ServiceName: "ad-web", TargetGroup: 2}}, "未配置实例分批计划"},
		{"empty items", plan, nil, "请选择"},
		{"blank service", plan, []BatchPlanAdjustItem{{ServiceName: " ", TargetGroup: 2}}, "服务名不能为空"},
		{"unknown service", plan, []BatchPlanAdjustItem{{ServiceName: "missing", TargetGroup: 2}}, "未配置分批计划"},
		{"duplicate service", plan, []BatchPlanAdjustItem{{ServiceName: "ad-web", TargetGroup: 2}, {ServiceName: "ad-web", TargetGroup: 2}}, "重复提交"},
		{"target too small", plan, []BatchPlanAdjustItem{{ServiceName: "ad-web", TargetGroup: 0}}, "必须在 1 到 2 之间"},
		{"target too large", plan, []BatchPlanAdjustItem{{ServiceName: "ad-web", TargetGroup: 3}}, "必须在 1 到 2 之间"},
		{"no change", plan, []BatchPlanAdjustItem{{ServiceName: "ad-web", TargetGroup: 1}}, "已是第 1 批可操作"},
	}
	for _, item := range cases {
		if _, _, err := AdjustBatchPlanServices(item.plan, state, item.items); err == nil || !strings.Contains(err.Error(), item.message) {
			t.Fatalf("%s error = %v, want %s", item.name, err, item.message)
		}
	}
}
