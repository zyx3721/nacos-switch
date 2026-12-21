package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/go-chi/chi/v5"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
	"nacos-switch-backend/internal/service"
)

func TestEnvironmentChangeItemsFollowDialogOrder(t *testing.T) {
	before := domain.Environment{
		Name:                     "旧环境",
		Version:                  "1.x",
		ServerURL:                "http://old:8848",
		Namespace:                "old",
		Group:                    "OLD_GROUP",
		Cluster:                  "OLD",
		Username:                 "old-user",
		PasswordCipher:           "old-password",
		AccessTokenCipher:        "old-token",
		Parallel:                 8,
		OfflineVerifyBufferSec:   10,
		OfflineVerifyIntervalSec: 5,
		OfflineVerifyMaxAttempts: 4,
		OfflineVerifyMultiplier:  3,
		OnlineVerifyIntervalSec:  5,
		OnlineVerifyMaxAttempts:  4,
		BatchPlan: domain.BatchPlan{
			"order-service": {{"10.0.0.1:8080"}, {"10.0.0.2:8080"}},
		},
		NginxTargetIDs: []int64{1},
		Remark:         "旧备注",
		Enabled:        true,
	}
	after := domain.Environment{
		Name:                     "新环境",
		Version:                  "2.x",
		ServerURL:                "http://new:8848",
		Namespace:                "new",
		Group:                    "NEW_GROUP",
		Cluster:                  "NEW",
		Username:                 "new-user",
		PasswordCipher:           "new-password",
		AccessTokenCipher:        "new-token",
		Parallel:                 16,
		OfflineVerifyBufferSec:   20,
		OfflineVerifyIntervalSec: 15,
		OfflineVerifyMaxAttempts: 14,
		OfflineVerifyMultiplier:  13,
		OnlineVerifyIntervalSec:  12,
		OnlineVerifyMaxAttempts:  11,
		BatchPlan: domain.BatchPlan{
			"pay-service": {{"10.0.1.1:7070"}, {"10.0.1.2:7070"}},
		},
		NginxTargetIDs: []int64{2},
		Remark:         "新备注",
		Enabled:        false,
	}

	want := []string{
		"名称", "Nacos 版本", "服务地址", "命名空间", "分组", "集群", "并发数",
		"下线缓冲秒数", "下线每轮等待秒数", "下线最大检查轮数", "下线总轮数倍数",
		"上线每轮等待秒数", "上线最大检查轮数", "用户名", "密码", "AccessToken",
		"实例分批计划", "nginx 目标", "备注", "启用",
	}
	if got := environmentChangeItems(before, after); !reflect.DeepEqual(got, want) {
		t.Fatalf("environmentChangeItems() = %v, want %v", got, want)
	}
}

func TestEnvironmentChangeItemsDetectsBatchPlan(t *testing.T) {
	before := domain.Environment{
		BatchPlan: domain.BatchPlan{
			"order-service": {{"10.0.0.1:8080"}, {"10.0.0.2:8080"}},
		},
	}
	after := before
	after.BatchPlan = domain.BatchPlan{
		"order-service": {{"10.0.0.1:8080", "10.0.0.2:8080"}, {"10.0.0.3:8080"}},
	}

	want := []string{"实例分批计划"}
	if got := environmentChangeItems(before, after); !reflect.DeepEqual(got, want) {
		t.Fatalf("environmentChangeItems() = %v, want %v", got, want)
	}
}

func TestEnvironmentChangeItemsTreatsEmptyBatchPlansAsEqual(t *testing.T) {
	before := domain.Environment{BatchPlan: nil}
	after := domain.Environment{BatchPlan: domain.BatchPlan{}}

	if got := environmentChangeItems(before, after); len(got) != 0 {
		t.Fatalf("environmentChangeItems() = %v, want empty", got)
	}
}

func TestEnvironmentChangeItemsDetectsSpugBindings(t *testing.T) {
	before := domain.Environment{
		SpugBindings: []domain.SpugAppBinding{
			{AppID: 1, ServiceDeploys: map[string]int64{"ad-server": 115}},
		},
	}
	after := domain.Environment{
		SpugBindings: []domain.SpugAppBinding{
			{AppID: 1, ServiceDeploys: map[string]int64{"ad-server": 115, "ad-web": 116}},
		},
	}

	want := []string{"Spug 发布联动"}
	if got := environmentChangeItems(before, after); !reflect.DeepEqual(got, want) {
		t.Fatalf("environmentChangeItems() = %v, want %v", got, want)
	}
}

func TestEnvironmentChangeItemsDetectsSpugBindingOrder(t *testing.T) {
	before := domain.Environment{
		SpugBindings: []domain.SpugAppBinding{
			{AppID: 1, ServiceDeploys: map[string]int64{"ad-server": 115}},
			{AppID: 2, ServiceDeploys: map[string]int64{"dm-server": 120}},
		},
	}
	after := domain.Environment{
		SpugBindings: []domain.SpugAppBinding{
			{AppID: 2, ServiceDeploys: map[string]int64{"dm-server": 120}},
			{AppID: 1, ServiceDeploys: map[string]int64{"ad-server": 115}},
		},
	}

	want := []string{"Spug 发布联动"}
	if got := environmentChangeItems(before, after); !reflect.DeepEqual(got, want) {
		t.Fatalf("environmentChangeItems() = %v, want %v", got, want)
	}
}

func TestEnvironmentChangeItemsKeepsSpugBindingInDialogOrder(t *testing.T) {
	before := domain.Environment{
		BatchPlan: domain.BatchPlan{
			"order-service": {{"10.0.0.1:8080"}, {"10.0.0.2:8080"}},
		},
		SpugBindings: []domain.SpugAppBinding{
			{AppID: 1, ServiceDeploys: map[string]int64{"ad-server": 115}},
		},
		NginxTargetIDs: []int64{1},
	}
	after := domain.Environment{
		BatchPlan: domain.BatchPlan{
			"order-service": {{"10.0.0.1:8080", "10.0.0.2:8080"}},
		},
		SpugBindings: []domain.SpugAppBinding{
			{AppID: 1, ServiceDeploys: map[string]int64{"ad-server": 116}},
		},
		NginxTargetIDs: []int64{2},
	}

	want := []string{"实例分批计划", "Spug 发布联动", "nginx 目标"}
	if got := environmentChangeItems(before, after); !reflect.DeepEqual(got, want) {
		t.Fatalf("environmentChangeItems() = %v, want %v", got, want)
	}
}

func TestLoadInstancesBatchReconcileSkipsPlatformActivity(t *testing.T) {
	nacosServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/nacos/v3/admin/ns/service/list":
			_, _ = w.Write([]byte(`{"code":0,"data":{"totalCount":1,"pageItems":[{"name":"demo-web","groupName":"DEFAULT_GROUP","ipCount":3}]}}`))
		case "/nacos/v3/admin/ns/instance/list":
			_, _ = w.Write([]byte(`{"code":0,"data":[
				{"ip":"172.31.0.11","port":80,"clusterName":"DEFAULT","enabled":true,"healthy":true,"ephemeral":false},
				{"ip":"172.31.0.12","port":80,"clusterName":"DEFAULT","enabled":true,"healthy":true,"ephemeral":false},
				{"ip":"172.31.0.13","port":80,"clusterName":"DEFAULT","enabled":true,"healthy":true,"ephemeral":false}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer nacosServer.Close()

	store, err := repository.Open(filepath.Join(t.TempDir(), "router-batch.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	cipher, err := security.NewCipher("test-secret")
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "demo", Version: "3.x", ServerURL: nacosServer.URL,
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Parallel: 4, Enabled: true,
		BatchPlan: domain.BatchPlan{
			"demo-web": [][]string{{"172.31.0.11:80", "172.31.0.12:80"}, {"172.31.0.13:80"}},
		},
		BatchPlanState: domain.BatchPlanState{
			"demo-web": {CurrentGroup: 1, Phase: "offlined"},
		},
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	operationID, err := store.CreateOperation(domain.Operation{EnvID: envID, Action: "online", Total: 2})
	if err != nil {
		t.Fatalf("create operation: %v", err)
	}
	app := &App{store: store, cipher: cipher, instances: service.NewInstanceService()}
	router := chi.NewRouter()
	router.Get("/api/environments/{id}/instances", app.loadInstances)
	call := func() (map[string]any, *httptest.ResponseRecorder) {
		request := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/environments/%d/instances", envID), nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		var payload map[string]any
		_ = json.Unmarshal(recorder.Body.Bytes(), &payload)
		return payload, recorder
	}

	payload, recorder := call()
	if recorder.Code != http.StatusOK {
		t.Fatalf("load instances status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	env, err := store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	if env.BatchPlanState["demo-web"].Phase != "offlined" {
		t.Fatalf("state during running operation = %+v, want offlined", env.BatchPlanState["demo-web"])
	}
	data, _ := payload["data"].(map[string]any)
	if warnings, ok := data["batchWarnings"].([]any); !ok || len(warnings) != 0 {
		t.Fatalf("batchWarnings during running operation = %#v, want empty", data["batchWarnings"])
	}
	audits, err := store.ListAudit(10)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	for _, item := range audits {
		if item.Action == "分批进度自动校准" {
			t.Fatalf("unexpected reconcile audit during running operation: %+v", item)
		}
	}

	if err := store.FinishOperation(operationID, 2, 0, 0, "success", ""); err != nil {
		t.Fatalf("finish operation: %v", err)
	}
	payload, recorder = call()
	if recorder.Code != http.StatusOK {
		t.Fatalf("load instances status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	env, err = store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	if env.BatchPlanState["demo-web"].Phase != "idle" {
		t.Fatalf("state after operation finished = %+v, want idle", env.BatchPlanState["demo-web"])
	}
	data, _ = payload["data"].(map[string]any)
	if warnings, ok := data["batchWarnings"].([]any); !ok || len(warnings) == 0 {
		t.Fatalf("batchWarnings after operation finished = %#v, want reconcile warning", data["batchWarnings"])
	}
	audits, err = store.ListAudit(10)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	found := false
	for _, item := range audits {
		if item.Action == "分批进度自动校准" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected reconcile audit after operation finished")
	}

	if err := store.UpdateEnvironmentBatchPlanState(envID, domain.BatchPlanState{
		"demo-web": {CurrentGroup: 1, Phase: "offlined"},
	}); err != nil {
		t.Fatalf("reset batch plan state: %v", err)
	}
	if _, err := store.CreateSpugReleaseMonitor(domain.SpugReleaseMonitor{
		BatchID: "SPUG-TEST", EnvID: envID, RequestID: 1,
		ReleaseStatus: "monitoring", RestoreStatus: "pending", Mode: "all",
		PollInterval: 3, DeadlineAt: "2030-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("create spug release monitor: %v", err)
	}
	payload, recorder = call()
	if recorder.Code != http.StatusOK {
		t.Fatalf("load instances status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	env, err = store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	if env.BatchPlanState["demo-web"].Phase != "offlined" {
		t.Fatalf("state during spug release = %+v, want offlined", env.BatchPlanState["demo-web"])
	}
	data, _ = payload["data"].(map[string]any)
	if warnings, ok := data["batchWarnings"].([]any); !ok || len(warnings) != 0 {
		t.Fatalf("batchWarnings during spug release = %#v, want empty", data["batchWarnings"])
	}
	monitor, err := store.GetSpugReleaseMonitorByRequest(1)
	if err != nil {
		t.Fatalf("get spug release monitor: %v", err)
	}
	monitor.ReleaseStatus = "success"
	monitor.RestoreStatus = "restored"
	if err := store.UpdateSpugReleaseMonitor(monitor); err != nil {
		t.Fatalf("finish spug release monitor: %v", err)
	}
	payload, recorder = call()
	if recorder.Code != http.StatusOK {
		t.Fatalf("load instances status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	env, err = store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	if env.BatchPlanState["demo-web"].Phase != "idle" {
		t.Fatalf("state after spug release finished = %+v, want idle", env.BatchPlanState["demo-web"])
	}
	data, _ = payload["data"].(map[string]any)
	if warnings, ok := data["batchWarnings"].([]any); !ok || len(warnings) == 0 {
		t.Fatalf("batchWarnings after spug release finished = %#v, want reconcile warning", data["batchWarnings"])
	}
}
