package service

import (
	"reflect"
	"strings"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestValidateBatchBundles(t *testing.T) {
	plan := domain.BatchPlan{
		"ad-server": {{"172.18.0.168:10102"}, {"172.18.0.170:10102"}},
		"ad-web":    {{"172.18.0.168:10101"}, {"172.18.0.170:10101"}},
		"ss-server": {{"172.18.0.165:10086"}, {"172.18.0.166:10086"}},
	}
	valid := []domain.BatchBundle{{Services: []string{"ad-server", "ad-web"}}}
	if err := ValidateBatchBundles(plan, valid); err != nil {
		t.Fatalf("valid bundles rejected: %v", err)
	}
	if err := ValidateBatchBundles(domain.BatchPlan{}, valid); err == nil {
		t.Fatal("bundles without plan should fail")
	}
	if err := ValidateBatchBundles(plan, []domain.BatchBundle{{Services: []string{"ad-server"}}}); err == nil {
		t.Fatal("single-service bundle should fail")
	}
	if err := ValidateBatchBundles(plan, []domain.BatchBundle{{Services: []string{"ad-server", "missing"}}}); err == nil || !strings.Contains(err.Error(), "未配置分批计划") {
		t.Fatalf("unknown service error = %v", err)
	}
	if err := ValidateBatchBundles(plan, []domain.BatchBundle{{Services: []string{"ad-server", "ad-server"}}}); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("duplicate service error = %v", err)
	}
	if err := ValidateBatchBundles(plan, []domain.BatchBundle{{Services: []string{"ad-server", "ad-web"}}, {Services: []string{"ad-web", "ss-server"}}}); err == nil || !strings.Contains(err.Error(), "多个联动组") {
		t.Fatalf("cross-group duplicate error = %v", err)
	}
	if err := ValidateBatchBundles(plan, []domain.BatchBundle{{Services: []string{"ad-server", " "}}}); err == nil || !strings.Contains(err.Error(), "空服务名") {
		t.Fatalf("blank service error = %v", err)
	}
	if err := ValidateBatchBundles(plan, []domain.BatchBundle{{Name: " 广告联动组 ", Services: []string{"ad-server", "ad-web"}}}); err != nil {
		t.Fatalf("named bundle rejected: %v", err)
	}
	if err := ValidateBatchBundles(plan, []domain.BatchBundle{
		{Name: "广告联动组", Services: []string{"ad-server", "ad-web"}},
		{Name: " 广告联动组 ", Services: []string{"ss-server", "ad-server"}},
	}); err == nil || !strings.Contains(err.Error(), "名称 广告联动组 重复") {
		t.Fatalf("duplicate bundle name error = %v", err)
	}
	if err := ValidateBatchBundles(plan, []domain.BatchBundle{{Name: strings.Repeat("长", 65), Services: []string{"ad-server", "ad-web"}}}); err == nil || !strings.Contains(err.Error(), "64") {
		t.Fatalf("long bundle name error = %v", err)
	}
}

func TestNormalizeBatchBundles(t *testing.T) {
	plan := domain.BatchPlan{
		"ad-server": {{"172.18.0.168:10102"}, {"172.18.0.170:10102"}},
		"ad-web":    {{"172.18.0.168:10101"}, {"172.18.0.170:10101"}},
		"ss-server": {{"172.18.0.165:10086"}, {"172.18.0.166:10086"}},
		"ss-web":    {{"172.18.0.165:10076"}, {"172.18.0.166:10076"}},
	}
	bundles := []domain.BatchBundle{
		{Name: " 广告联动组 ", Services: []string{"ad-web", "ad-server", "removed"}},
		{Name: "已移除联动组", Services: []string{"ss-server", "removed"}},
		{Name: " 搜索联动组 ", Services: []string{"ss-web", "ss-server", "ss-web"}},
	}
	got := NormalizeBatchBundles(plan, bundles)
	want := []domain.BatchBundle{
		{Name: "广告联动组", Services: []string{"ad-server", "ad-web"}},
		{Name: "搜索联动组", Services: []string{"ss-server", "ss-web"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized bundles = %#v, want %#v", got, want)
	}
	if got := NormalizeBatchBundles(domain.BatchPlan{}, bundles); len(got) != 0 {
		t.Fatalf("empty plan should clear bundles, got %#v", got)
	}
}
