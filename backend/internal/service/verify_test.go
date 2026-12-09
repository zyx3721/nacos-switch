package service

import (
	"strings"
	"testing"

	"nacos-switch-backend/internal/nacos"
)

func TestVerifyInstance(t *testing.T) {
	target := VerifyTarget{ServiceName: "demo-service", IP: "192.0.2.10", Port: 8080, Cluster: "DEFAULT"}
	cases := []struct {
		name      string
		instances []nacos.Instance
		want      string
	}{
		{
			name:      "disabled instance is confirmed",
			instances: []nacos.Instance{{IP: "192.0.2.10", Port: 8080, Cluster: "DEFAULT", Enabled: false}},
			want:      "confirmed",
		},
		{
			name:      "enabled instance is still online",
			instances: []nacos.Instance{{IP: "192.0.2.10", Port: 8080, Cluster: "DEFAULT", Enabled: true}},
			want:      "still_online",
		},
		{
			name:      "missing instance counts as removed",
			instances: nil,
			want:      "confirmed",
		},
		{
			name:      "different port is not matched",
			instances: []nacos.Instance{{IP: "192.0.2.10", Port: 8081, Cluster: "DEFAULT", Enabled: true}},
			want:      "confirmed",
		},
		{
			name:      "different cluster is not matched",
			instances: []nacos.Instance{{IP: "192.0.2.10", Port: 8080, Cluster: "OTHER", Enabled: true}},
			want:      "confirmed",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, _ := verifyInstance(tc.instances, target)
			if result != tc.want {
				t.Fatalf("result = %q, want %q", result, tc.want)
			}
		})
	}
}

func TestSummarizeVerify(t *testing.T) {
	cases := []struct {
		name       string
		items      []VerifyItemResult
		wantStatus string
		wantText   string
	}{
		{
			name: "all confirmed",
			items: []VerifyItemResult{
				{Result: "confirmed"}, {Result: "confirmed"},
			},
			wantStatus: "passed",
			wantText:   "2 个确认离线",
		},
		{
			name: "partially confirmed",
			items: []VerifyItemResult{
				{Result: "confirmed"}, {Result: "still_online"},
			},
			wantStatus: "partial",
			wantText:   "1 个确认离线",
		},
		{
			name: "none confirmed",
			items: []VerifyItemResult{
				{Result: "still_online"}, {Result: "still_online"},
			},
			wantStatus: "failed",
			wantText:   "0 个确认离线",
		},
		{
			name: "query error is partial",
			items: []VerifyItemResult{
				{Result: "confirmed"}, {Result: "error"},
			},
			wantStatus: "partial",
			wantText:   "1 个查询失败",
		},
		{
			name:       "empty targets are skipped",
			items:      nil,
			wantStatus: "skipped",
			wantText:   "没有需要复核的实例",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			summary := summarizeVerify(tc.items)
			if summary.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", summary.Status, tc.wantStatus)
			}
			if !strings.Contains(summary.Message, tc.wantText) {
				t.Fatalf("message = %q, want substring %q", summary.Message, tc.wantText)
			}
		})
	}
}
