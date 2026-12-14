package router

import (
	"reflect"
	"testing"

	"nacos-switch-backend/internal/domain"
)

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
