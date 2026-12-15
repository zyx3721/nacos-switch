package router

import (
	"reflect"
	"testing"

	"nacos-switch-backend/internal/domain"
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
