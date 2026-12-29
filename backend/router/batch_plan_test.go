package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
)

type batchPlanProgressResponse struct {
	Code int `json:"code"`
	Data struct {
		EnvironmentID   int64  `json:"environmentId"`
		EnvironmentName string `json:"environmentName"`
		HasBatchPlan    bool   `json:"hasBatchPlan"`
		Services        []struct {
			ServiceName  string `json:"serviceName"`
			TotalGroups  int    `json:"totalGroups"`
			CurrentGroup int    `json:"currentGroup"`
			Phase        string `json:"phase"`
			Initial      bool   `json:"initial"`
		} `json:"services"`
	} `json:"data"`
}

type batchPlanResetResponse struct {
	Code int `json:"code"`
	Data struct {
		Reset         bool     `json:"reset"`
		ResetServices []string `json:"resetServices"`
	} `json:"data"`
}

func TestEnvironmentBatchPlanProgressAndReset(t *testing.T) {
	store, err := repository.Open(filepath.Join(t.TempDir(), "router-batch-plan.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	plan := domain.BatchPlan{
		"pm-web":       [][]string{{"10.0.2.1:80"}, {"10.0.2.2:80"}},
		"pcmc-service": [][]string{{"10.0.0.1:80"}, {"10.0.0.2:80"}},
		"pm-server":    [][]string{{"10.0.1.1:80"}, {"10.0.1.2:80"}},
	}
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "batch", Version: "3.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 4, Enabled: true, BatchPlan: plan,
		BatchPlanState: domain.BatchPlanState{
			"pm-web":       {CurrentGroup: 2, Phase: "idle"},
			"pcmc-service": {CurrentGroup: 1, Phase: "idle"},
			"pm-server":    {CurrentGroup: 1, Phase: "offlined"},
		},
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	emptyEnvID, err := store.CreateEnvironment(domain.Environment{
		Name: "empty", Version: "3.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 4, Enabled: true,
	})
	if err != nil {
		t.Fatalf("create empty environment: %v", err)
	}
	app := &App{store: store}
	router := chi.NewRouter()
	router.Get("/api/environments/{id}/batch-plan", app.getEnvironmentBatchPlan)
	router.Post("/api/environments/{id}/batch-plan/reset", app.resetEnvironmentBatchPlan)

	requestJSON := func(method string, path string, body string) *httptest.ResponseRecorder {
		var reader *strings.Reader
		if body != "" {
			reader = strings.NewReader(body)
		} else {
			reader = strings.NewReader("")
		}
		request := httptest.NewRequest(method, path, reader)
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		return recorder
	}

	progressRecorder := requestJSON(http.MethodGet, fmt.Sprintf("/api/environments/%d/batch-plan", envID), "")
	if progressRecorder.Code != http.StatusOK {
		t.Fatalf("get batch plan status = %d, body = %s", progressRecorder.Code, progressRecorder.Body.String())
	}
	var progress batchPlanProgressResponse
	if err := json.Unmarshal(progressRecorder.Body.Bytes(), &progress); err != nil {
		t.Fatalf("decode progress response: %v", err)
	}
	if progress.Data.EnvironmentID != envID || progress.Data.EnvironmentName != "batch" || !progress.Data.HasBatchPlan {
		t.Fatalf("progress environment = %+v", progress.Data)
	}
	wantNames := []string{"pcmc-service", "pm-server", "pm-web"}
	if len(progress.Data.Services) != len(wantNames) {
		t.Fatalf("progress services = %+v, want %d", progress.Data.Services, len(wantNames))
	}
	for index, name := range wantNames {
		if progress.Data.Services[index].ServiceName != name {
			t.Fatalf("progress[%d] = %s, want %s", index, progress.Data.Services[index].ServiceName, name)
		}
	}
	if !progress.Data.Services[0].Initial || progress.Data.Services[1].Initial || progress.Data.Services[2].Initial {
		t.Fatalf("progress initial flags = %+v", progress.Data.Services)
	}
	if progress.Data.Services[1].Phase != "offlined" || progress.Data.Services[2].CurrentGroup != 2 {
		t.Fatalf("progress details = %+v", progress.Data.Services)
	}

	emptyProgress := requestJSON(http.MethodGet, fmt.Sprintf("/api/environments/%d/batch-plan", emptyEnvID), "")
	if emptyProgress.Code != http.StatusOK {
		t.Fatalf("get empty batch plan status = %d, body = %s", emptyProgress.Code, emptyProgress.Body.String())
	}
	var emptyPayload batchPlanProgressResponse
	if err := json.Unmarshal(emptyProgress.Body.Bytes(), &emptyPayload); err != nil {
		t.Fatalf("decode empty progress response: %v", err)
	}
	if emptyPayload.Data.HasBatchPlan || len(emptyPayload.Data.Services) != 0 {
		t.Fatalf("empty env progress = %+v, want no plan and empty services", emptyPayload.Data)
	}

	unknownRecorder := requestJSON(http.MethodPost, fmt.Sprintf("/api/environments/%d/batch-plan/reset", envID), `{"services":["missing"]}`)
	if unknownRecorder.Code != http.StatusBadRequest {
		t.Fatalf("unknown service status = %d, want 400", unknownRecorder.Code)
	}
	emptySelection := requestJSON(http.MethodPost, fmt.Sprintf("/api/environments/%d/batch-plan/reset", envID), `{"services":[]}`)
	if emptySelection.Code != http.StatusBadRequest {
		t.Fatalf("empty selection status = %d, want 400", emptySelection.Code)
	}
	blankService := requestJSON(http.MethodPost, fmt.Sprintf("/api/environments/%d/batch-plan/reset", envID), `{"services":[" "]}`)
	if blankService.Code != http.StatusBadRequest {
		t.Fatalf("blank service status = %d, want 400", blankService.Code)
	}
	emptyEnvSelection := requestJSON(http.MethodPost, fmt.Sprintf("/api/environments/%d/batch-plan/reset", emptyEnvID), `{"services":["pm-web"]}`)
	if emptyEnvSelection.Code != http.StatusBadRequest {
		t.Fatalf("reset service in empty env status = %d, want 400", emptyEnvSelection.Code)
	}
	env, err := store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment after invalid requests: %v", err)
	}
	if env.BatchPlanState["pm-web"].CurrentGroup != 2 || env.BatchPlanState["pm-server"].Phase != "offlined" {
		t.Fatalf("invalid requests changed state: %+v", env.BatchPlanState)
	}

	resetOne := requestJSON(http.MethodPost, fmt.Sprintf("/api/environments/%d/batch-plan/reset", envID), `{"services":["pm-web"]}`)
	if resetOne.Code != http.StatusOK {
		t.Fatalf("reset selected status = %d, body = %s", resetOne.Code, resetOne.Body.String())
	}
	var resetPayload batchPlanResetResponse
	if err := json.Unmarshal(resetOne.Body.Bytes(), &resetPayload); err != nil {
		t.Fatalf("decode reset response: %v", err)
	}
	if !resetPayload.Data.Reset || len(resetPayload.Data.ResetServices) != 1 || resetPayload.Data.ResetServices[0] != "pm-web" {
		t.Fatalf("reset selected payload = %+v", resetPayload.Data)
	}
	env, err = store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment after selected reset: %v", err)
	}
	if env.BatchPlanState["pm-web"] != (domain.BatchGroupState{CurrentGroup: 1, Phase: "idle"}) {
		t.Fatalf("pm-web state after reset = %+v, want initial", env.BatchPlanState["pm-web"])
	}
	if env.BatchPlanState["pm-server"] != (domain.BatchGroupState{CurrentGroup: 1, Phase: "offlined"}) {
		t.Fatalf("pm-server state after selected reset = %+v, want preserved", env.BatchPlanState["pm-server"])
	}
	audits, err := store.ListAudit(10)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(audits) == 0 || audits[0].Action != "重置分批进度" || !strings.Contains(audits[0].Detail, "pm-web") {
		t.Fatalf("latest audit = %+v, want reset audit with service detail", audits)
	}

	resetAll := requestJSON(http.MethodPost, fmt.Sprintf("/api/environments/%d/batch-plan/reset", envID), "")
	if resetAll.Code != http.StatusOK {
		t.Fatalf("reset all status = %d, body = %s", resetAll.Code, resetAll.Body.String())
	}
	var resetAllPayload batchPlanResetResponse
	if err := json.Unmarshal(resetAll.Body.Bytes(), &resetAllPayload); err != nil {
		t.Fatalf("decode reset all response: %v", err)
	}
	if len(resetAllPayload.Data.ResetServices) != len(wantNames) {
		t.Fatalf("reset all services = %v, want %v", resetAllPayload.Data.ResetServices, wantNames)
	}
	env, err = store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment after all reset: %v", err)
	}
	for _, name := range wantNames {
		if env.BatchPlanState[name] != (domain.BatchGroupState{CurrentGroup: 1, Phase: "idle"}) {
			t.Fatalf("%s state after all reset = %+v, want initial", name, env.BatchPlanState[name])
		}
	}
}

func TestEnvironmentBatchPlanAdjust(t *testing.T) {
	store, err := repository.Open(filepath.Join(t.TempDir(), "router-batch-adjust.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "erp-gw01", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 4, Enabled: true,
		BatchPlan: domain.BatchPlan{
			"ad-server": [][]string{{"10.0.0.1:80"}, {"10.0.0.2:80"}},
			"ad-web":    [][]string{{"10.0.1.1:80"}, {"10.0.1.2:80"}},
			"kpi-web":   [][]string{{"10.0.2.1:80"}, {"10.0.2.2:80"}},
		},
		BatchPlanState: domain.BatchPlanState{
			"ad-server": {CurrentGroup: 1, Phase: "offlined"},
			"ad-web":    {CurrentGroup: 1, Phase: "offlined"},
			"kpi-web":   {CurrentGroup: 2, Phase: "idle"},
		},
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	emptyEnvID, err := store.CreateEnvironment(domain.Environment{
		Name: "empty-adjust", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 4, Enabled: true,
	})
	if err != nil {
		t.Fatalf("create empty environment: %v", err)
	}
	spugEnvID, err := store.CreateEnvironment(domain.Environment{
		Name: "spug-active", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 4, Enabled: true,
		BatchPlan:      domain.BatchPlan{"ad-web": [][]string{{"10.0.3.1:80"}, {"10.0.3.2:80"}}},
		BatchPlanState: domain.BatchPlanState{"ad-web": {CurrentGroup: 1, Phase: "offlined"}},
	})
	if err != nil {
		t.Fatalf("create spug environment: %v", err)
	}
	if _, err := store.CreateSpugReleaseMonitor(domain.SpugReleaseMonitor{
		BatchID: "SPUG-1-1", EnvID: spugEnvID, OperationID: 1, RequestID: 100,
		ServiceNames: []string{"ad-web"}, Addresses: []string{"10.0.3.1:80"},
		ReleaseStatus: "success", RestoreStatus: "waiting_online", Mode: "all", PollInterval: 5,
	}); err != nil {
		t.Fatalf("create active monitor: %v", err)
	}
	timeoutEnvID, err := store.CreateEnvironment(domain.Environment{
		Name: "spug-timeout", Version: "2.x", ServerURL: "http://nacos:8848",
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 4, Enabled: true,
		BatchPlan:      domain.BatchPlan{"ad-web": [][]string{{"10.0.4.1:80"}, {"10.0.4.2:80"}}},
		BatchPlanState: domain.BatchPlanState{"ad-web": {CurrentGroup: 1, Phase: "offlined"}},
	})
	if err != nil {
		t.Fatalf("create timeout environment: %v", err)
	}
	if _, err := store.CreateSpugReleaseMonitor(domain.SpugReleaseMonitor{
		BatchID: "SPUG-2-2", EnvID: timeoutEnvID, OperationID: 2, RequestID: 200,
		ServiceNames: []string{"ad-web"}, Addresses: []string{"10.0.4.1:80"},
		ReleaseStatus: "success", RestoreStatus: "online_timeout", Mode: "all", PollInterval: 5,
		FinishedAt: "2026-12-29T17:55:09+08:00",
	}); err != nil {
		t.Fatalf("create timeout monitor: %v", err)
	}
	app := &App{store: store}
	router := chi.NewRouter()
	router.Post("/api/environments/{id}/batch-plan/adjust", app.adjustEnvironmentBatchPlan)
	requestJSON := func(path string, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		return recorder
	}

	adjustPath := fmt.Sprintf("/api/environments/%d/batch-plan/adjust", envID)
	success := requestJSON(adjustPath, `{"items":[{"serviceName":"ad-server","targetGroup":2},{"serviceName":"ad-web","targetGroup":2}]}`)
	if success.Code != http.StatusOK {
		t.Fatalf("adjust status = %d, body = %s", success.Code, success.Body.String())
	}
	var payload struct {
		Data struct {
			Updated []struct {
				ServiceName   string `json:"serviceName"`
				PreviousGroup int    `json:"previousGroup"`
				PreviousPhase string `json:"previousPhase"`
				CurrentGroup  int    `json:"currentGroup"`
				TotalGroups   int    `json:"totalGroups"`
			} `json:"updated"`
		} `json:"data"`
	}
	if err := json.Unmarshal(success.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode adjust response: %v", err)
	}
	if len(payload.Data.Updated) != 2 || payload.Data.Updated[0].ServiceName != "ad-server" ||
		payload.Data.Updated[0].PreviousGroup != 1 || payload.Data.Updated[0].PreviousPhase != "offlined" ||
		payload.Data.Updated[0].CurrentGroup != 2 || payload.Data.Updated[0].TotalGroups != 2 {
		t.Fatalf("updated payload = %+v", payload.Data.Updated)
	}
	env, err := store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment after adjust: %v", err)
	}
	if env.BatchPlanState["ad-server"] != (domain.BatchGroupState{CurrentGroup: 2, Phase: "idle"}) ||
		env.BatchPlanState["ad-web"] != (domain.BatchGroupState{CurrentGroup: 2, Phase: "idle"}) {
		t.Fatalf("adjusted state = %+v", env.BatchPlanState)
	}
	if env.BatchPlanState["kpi-web"] != (domain.BatchGroupState{CurrentGroup: 2, Phase: "idle"}) {
		t.Fatalf("kpi-web state should be preserved: %+v", env.BatchPlanState["kpi-web"])
	}
	audits, err := store.ListAudit(10)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(audits) == 0 || audits[0].Action != "手动调整分批进度" ||
		!strings.Contains(audits[0].Detail, "ad-server") || !strings.Contains(audits[0].Detail, "第 1/2 批（待上线）→ 第 2/2 批（可操作）") {
		t.Fatalf("latest audit = %+v, want adjust audit detail", audits)
	}

	invalidBodies := []string{
		`{}`,
		`{"items":[]}`,
		`{"items":[{"serviceName":"missing","targetGroup":2}]}`,
		`{"items":[{"serviceName":"ad-server","targetGroup":2}]}`,
		`{"items":[{"serviceName":"kpi-web","targetGroup":3}]}`,
		`{"items":[{"serviceName":"ad-web","targetGroup":2},{"serviceName":"ad-web","targetGroup":1}]}`,
	}
	for _, body := range invalidBodies {
		recorder := requestJSON(adjustPath, body)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("invalid body %s status = %d, want 400, response = %s", body, recorder.Code, recorder.Body.String())
		}
	}
	emptyRecorder := requestJSON(fmt.Sprintf("/api/environments/%d/batch-plan/adjust", emptyEnvID),
		`{"items":[{"serviceName":"ad-web","targetGroup":2}]}`)
	if emptyRecorder.Code != http.StatusBadRequest {
		t.Fatalf("empty plan status = %d, want 400", emptyRecorder.Code)
	}

	operationID, err := store.CreateOperation(domain.Operation{
		EnvID: envID, Action: "offline", SourceIP: "127.0.0.1", Total: 1,
	})
	if err != nil || operationID <= 0 {
		t.Fatalf("create running operation = %d, err = %v", operationID, err)
	}
	runningRecorder := requestJSON(adjustPath, `{"items":[{"serviceName":"ad-web","targetGroup":1}]}`)
	if runningRecorder.Code != http.StatusConflict {
		t.Fatalf("running operation status = %d, want 409", runningRecorder.Code)
	}
	spugRecorder := requestJSON(fmt.Sprintf("/api/environments/%d/batch-plan/adjust", spugEnvID),
		`{"items":[{"serviceName":"ad-web","targetGroup":2}]}`)
	if spugRecorder.Code != http.StatusConflict {
		t.Fatalf("active spug monitor status = %d, want 409", spugRecorder.Code)
	}
	timeoutRecorder := requestJSON(fmt.Sprintf("/api/environments/%d/batch-plan/adjust", timeoutEnvID),
		`{"items":[{"serviceName":"ad-web","targetGroup":2}]}`)
	if timeoutRecorder.Code != http.StatusOK {
		t.Fatalf("finished online_timeout monitor status = %d, want 200, body = %s", timeoutRecorder.Code, timeoutRecorder.Body.String())
	}
}
