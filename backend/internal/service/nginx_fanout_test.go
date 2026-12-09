package service

import (
	"fmt"
	"sync"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func nginxTargetsForTest() []domain.NginxTarget {
	return []domain.NginxTarget{
		{ID: 1, Name: "nginx-a"},
		{ID: 2, Name: "nginx-b"},
	}
}

func TestAggregateNginxResult(t *testing.T) {
	cases := []struct {
		name     string
		results  []domain.NginxTargetResult
		taskType string
		want     string
	}{
		{name: "empty", results: nil, taskType: "disable", want: ""},
		{name: "all disabled", results: []domain.NginxTargetResult{{Result: "disabled"}, {Result: "disabled"}}, taskType: "disable", want: "disabled"},
		{name: "all restored", results: []domain.NginxTargetResult{{Result: "restored"}, {Result: "restored"}}, taskType: "enable", want: "restored"},
		{name: "mixed", results: []domain.NginxTargetResult{{Result: "disabled"}, {Result: "not_found"}}, taskType: "disable", want: "partial"},
		{name: "all not found", results: []domain.NginxTargetResult{{Result: "not_found"}, {Result: "not_found"}}, taskType: "disable", want: "not_found"},
		{name: "all skipped", results: []domain.NginxTargetResult{{Result: "skipped"}}, taskType: "disable", want: "skipped"},
		{name: "failed", results: []domain.NginxTargetResult{{Result: "disabled"}, {Result: "failed"}}, taskType: "disable", want: "failed"},
		{name: "rolled back", results: []domain.NginxTargetResult{{Result: "rolled_back"}, {Result: "disabled"}}, taskType: "disable", want: "failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := aggregateNginxResult(tc.results, tc.taskType); got != tc.want {
				t.Fatalf("aggregateNginxResult = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDisableNginxTargetsAllSucceed(t *testing.T) {
	service := &OperationService{
		nginxCall: func(target domain.NginxTarget, taskType, address string, operationID int64) domain.NginxTargetResult {
			return domain.NginxTargetResult{TargetID: target.ID, TargetName: target.Name, Result: "disabled", Changed: true}
		},
	}
	results, err := service.disableNginxTargets(nginxTargetsForTest(), "10.0.0.1:10101", 1)
	if err != nil {
		t.Fatalf("disableNginxTargets: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	for _, result := range results {
		if result.Result != "disabled" {
			t.Fatalf("unexpected result: %+v", result)
		}
	}
}

func TestDisableNginxTargetsCompensatesOnFailure(t *testing.T) {
	var mu sync.Mutex
	calls := make(map[string]int)
	service := &OperationService{
		nginxCall: func(target domain.NginxTarget, taskType, address string, operationID int64) domain.NginxTargetResult {
			mu.Lock()
			calls[fmt.Sprintf("%d:%s", target.ID, taskType)]++
			mu.Unlock()
			if taskType == "disable" && target.ID == 2 {
				return domain.NginxTargetResult{TargetID: target.ID, TargetName: target.Name, Result: "failed", Message: "模拟失败"}
			}
			result := "disabled"
			if taskType == "enable" {
				result = "restored"
			}
			return domain.NginxTargetResult{TargetID: target.ID, TargetName: target.Name, Result: result, Changed: true}
		},
	}
	results, err := service.disableNginxTargets(nginxTargetsForTest(), "10.0.0.1:10101", 1)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, result := range results {
		if result.Result != "rolled_back" {
			t.Fatalf("expected rolled_back, got %+v", result)
		}
	}
	if calls["1:disable"] != 1 || calls["1:enable"] != 1 || calls["2:disable"] != 1 || calls["2:enable"] != 1 {
		t.Fatalf("unexpected compensation calls: %+v", calls)
	}
}

func TestDisableNginxTargetsNotFoundDoesNotCompensate(t *testing.T) {
	var mu sync.Mutex
	enableCalls := 0
	service := &OperationService{
		nginxCall: func(target domain.NginxTarget, taskType, address string, operationID int64) domain.NginxTargetResult {
			if taskType == "enable" {
				mu.Lock()
				enableCalls++
				mu.Unlock()
			}
			result := "disabled"
			if target.ID == 1 {
				result = "not_found"
			}
			return domain.NginxTargetResult{TargetID: target.ID, TargetName: target.Name, Result: result}
		},
	}
	results, err := service.disableNginxTargets(nginxTargetsForTest(), "10.0.0.1:10101", 1)
	if err != nil {
		t.Fatalf("disableNginxTargets: %v", err)
	}
	if results[0].Result != "not_found" || results[1].Result != "disabled" {
		t.Fatalf("unexpected results: %+v", results)
	}
	if enableCalls != 0 {
		t.Fatalf("not_found must not trigger compensation, got %d enable calls", enableCalls)
	}
}

func TestEnableNginxTargetsReportsFailure(t *testing.T) {
	service := &OperationService{
		nginxCall: func(target domain.NginxTarget, taskType, address string, operationID int64) domain.NginxTargetResult {
			result := "restored"
			if target.ID == 2 {
				result = "failed"
			}
			return domain.NginxTargetResult{TargetID: target.ID, TargetName: target.Name, Result: result}
		},
	}
	results, err := service.enableNginxTargets(nginxTargetsForTest(), "10.0.0.1:10101", 1)
	if err == nil {
		t.Fatal("expected error")
	}
	if len(results) != 2 || results[0].Result != "restored" || results[1].Result != "failed" {
		t.Fatalf("unexpected results: %+v", results)
	}
}

func TestBlockedNginxResults(t *testing.T) {
	results := blockedNginxResults(nginxTargetsForTest(), "实例仍离线")
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	for _, result := range results {
		if result.Result != "blocked" || result.Message != "实例仍离线" {
			t.Fatalf("unexpected blocked result: %+v", result)
		}
	}
}

func TestRestoreDisabledNginxTargetsOnNacosFailure(t *testing.T) {
	service := &OperationService{
		nginxCall: func(target domain.NginxTarget, taskType, address string, operationID int64) domain.NginxTargetResult {
			return domain.NginxTargetResult{TargetID: target.ID, TargetName: target.Name, Result: "restored", Changed: true}
		},
	}
	results := []domain.NginxTargetResult{
		{TargetID: 1, TargetName: "nginx-a", Result: "disabled"},
		{TargetID: 2, TargetName: "nginx-b", Result: "not_found"},
	}
	restored, failures := service.restoreDisabledNginxTargets(nginxTargetsForTest(), results, "10.0.0.1:10101", 1)
	if restored != 1 || len(failures) != 0 {
		t.Fatalf("restored=%d failures=%v", restored, failures)
	}
	if results[0].Result != "rolled_back" || results[1].Result != "not_found" {
		t.Fatalf("unexpected results: %+v", results)
	}
}

func TestRestoreDisabledNginxTargetsReportsFailure(t *testing.T) {
	service := &OperationService{
		nginxCall: func(target domain.NginxTarget, taskType, address string, operationID int64) domain.NginxTargetResult {
			if target.ID == 1 {
				return domain.NginxTargetResult{TargetID: target.ID, TargetName: target.Name, Result: "failed", Message: "模拟恢复失败"}
			}
			return domain.NginxTargetResult{TargetID: target.ID, TargetName: target.Name, Result: "restored", Changed: true}
		},
	}
	results := []domain.NginxTargetResult{
		{TargetID: 1, TargetName: "nginx-a", Result: "disabled"},
		{TargetID: 2, TargetName: "nginx-b", Result: "disabled"},
	}
	restored, failures := service.restoreDisabledNginxTargets(nginxTargetsForTest(), results, "10.0.0.1:10101", 1)
	if restored != 1 || len(failures) != 1 || failures[0] != "nginx-a" {
		t.Fatalf("restored=%d failures=%v", restored, failures)
	}
	if results[0].Result != "rollback_failed" || results[1].Result != "rolled_back" {
		t.Fatalf("unexpected results: %+v", results)
	}
}
