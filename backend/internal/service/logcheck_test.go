package service

import (
	"strings"
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestClassifyLogCheck(t *testing.T) {
	cases := []struct {
		name   string
		action string
		item   logCheckItemResult
		want   string
	}{
		{
			name:   "offline silent needs consecutive rounds",
			action: "offline",
			item:   logCheckItemResult{Exists: true, Readable: true, Active: false},
			want:   "silent",
		},
		{
			name:   "offline writing keeps checking",
			action: "offline",
			item:   logCheckItemResult{Exists: true, Readable: true, Active: true},
			want:   "still_writing",
		},
		{
			name:   "online active is confirmed",
			action: "online",
			item:   logCheckItemResult{Exists: true, Readable: true, Active: true},
			want:   "confirmed",
		},
		{
			name:   "online inactive is no write",
			action: "online",
			item:   logCheckItemResult{Exists: true, Readable: true, Active: false},
			want:   "no_write",
		},
		{
			name:   "missing file",
			action: "offline",
			item:   logCheckItemResult{},
			want:   "missing",
		},
		{
			name:   "missing file with diagnostic",
			action: "offline",
			item:   logCheckItemResult{Exists: false, Error: "未找到匹配服务名的日志文件"},
			want:   "missing",
		},
		{
			name:   "agent error",
			action: "offline",
			item:   logCheckItemResult{Exists: true, Readable: true, Error: "permission denied"},
			want:   "error",
		},
		{
			name:   "unreadable file",
			action: "offline",
			item:   logCheckItemResult{Exists: true, Readable: false},
			want:   "error",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, message := classifyLogCheck(tc.action, tc.item)
			if result != tc.want {
				t.Fatalf("result = %q, want %q", result, tc.want)
			}
			if strings.TrimSpace(message) == "" {
				t.Fatalf("expected message")
			}
		})
	}
}

func TestIsTerminalVerifyResult(t *testing.T) {
	cases := map[string]bool{
		"confirmed":            true,
		"missing":              true,
		"no_agent":             true,
		"still_writing":        false,
		"silent_pending":       false,
		"no_write":             false,
		"error":                false,
		"insufficient_silence": false,
	}
	for result, want := range cases {
		if got := isTerminalVerifyResult(result); got != want {
			t.Fatalf("isTerminalVerifyResult(%q) = %v, want %v", result, got, want)
		}
	}
}

func TestClassifyLogCheckMissingMessage(t *testing.T) {
	cases := []struct {
		name string
		item logCheckItemResult
		want string
	}{
		{name: "unconfigured service", item: logCheckItemResult{Error: "未配置该服务的日志文件"}, want: "未配置该服务的日志文件"},
		{name: "missing file", item: logCheckItemResult{Error: "未匹配到日志文件: /data/apps/*.log"}, want: "未匹配到日志文件: /data/apps/*.log"},
		{name: "empty diagnostic", item: logCheckItemResult{}, want: "未找到日志文件"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, message := classifyLogCheck("offline", tc.item)
			if result != "missing" {
				t.Fatalf("result = %q, want missing", result)
			}
			if message != tc.want {
				t.Fatalf("message = %q, want %q", message, tc.want)
			}
			if strings.HasPrefix(message, "未找到日志文件: 未") {
				t.Fatalf("message has duplicated prefix: %q", message)
			}
		})
	}
}

func TestTotalAttemptsFor(t *testing.T) {
	cases := []struct {
		maxAttempts int
		multiplier  int
		want        int
	}{
		{maxAttempts: 0, multiplier: 3, want: 1},
		{maxAttempts: 1, multiplier: 2, want: 2},
		{maxAttempts: 4, multiplier: 2, want: 8},
		{maxAttempts: 5, multiplier: 3, want: 15},
		{maxAttempts: 5, multiplier: 0, want: 10},
		{maxAttempts: 5, multiplier: 6, want: 30},
	}
	for _, tc := range cases {
		if got := totalAttemptsFor(tc.maxAttempts, tc.multiplier); got != tc.want {
			t.Fatalf("totalAttemptsFor(%d, %d) = %d, want %d", tc.maxAttempts, tc.multiplier, got, tc.want)
		}
	}
}

func TestAdvanceSilence(t *testing.T) {
	cases := []struct {
		name        string
		consecutive int
		result      string
		maxAttempts int
		wantCount   int
		wantResult  string
	}{
		{name: "first silent", consecutive: 0, result: "silent", maxAttempts: 4, wantCount: 1, wantResult: "silent_pending"},
		{name: "last silent", consecutive: 3, result: "silent", maxAttempts: 4, wantCount: 4, wantResult: "confirmed"},
		{name: "writing resets", consecutive: 2, result: "still_writing", maxAttempts: 4, wantCount: 0, wantResult: "still_writing"},
		{name: "missing resets", consecutive: 2, result: "missing", maxAttempts: 4, wantCount: 0, wantResult: "missing"},
		{name: "single round", consecutive: 0, result: "silent", maxAttempts: 1, wantCount: 1, wantResult: "confirmed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			count, result := advanceSilence(tc.consecutive, tc.result, tc.maxAttempts)
			if count != tc.wantCount || result != tc.wantResult {
				t.Fatalf("advanceSilence = (%d, %q), want (%d, %q)", count, result, tc.wantCount, tc.wantResult)
			}
		})
	}
}

func TestSummarizeLogCheckOffline(t *testing.T) {
	cases := []struct {
		name       string
		items      []VerifyItemResult
		wantStatus string
		wantText   string
	}{
		{
			name:       "all confirmed",
			items:      []VerifyItemResult{{Result: "confirmed"}, {Result: "confirmed"}},
			wantStatus: "passed",
			wantText:   "2 个确认静默",
		},
		{
			name:       "partially confirmed",
			items:      []VerifyItemResult{{Result: "confirmed"}, {Result: "still_writing"}},
			wantStatus: "partial",
			wantText:   "1 个仍有写入",
		},
		{
			name:       "insufficient silence is partial",
			items:      []VerifyItemResult{{Result: "confirmed"}, {Result: "insufficient_silence"}},
			wantStatus: "partial",
			wantText:   "1 个静默轮数不足",
		},
		{
			name:       "missing and no agent are counted separately",
			items:      []VerifyItemResult{{Result: "confirmed"}, {Result: "missing"}, {Result: "no_agent"}},
			wantStatus: "partial",
			wantText:   "1 个未找到 Agent",
		},
		{
			name:       "none confirmed",
			items:      []VerifyItemResult{{Result: "still_writing"}, {Result: "missing"}},
			wantStatus: "failed",
			wantText:   "0 个确认静默",
		},
		{
			name:       "empty is skipped",
			items:      nil,
			wantStatus: "skipped",
			wantText:   "没有需要检查日志的实例",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			summary := summarizeLogCheck("offline", tc.items)
			if summary.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", summary.Status, tc.wantStatus)
			}
			if !strings.Contains(summary.Message, tc.wantText) {
				t.Fatalf("message = %q, want substring %q", summary.Message, tc.wantText)
			}
		})
	}
}

func TestSummarizeLogCheckOnline(t *testing.T) {
	summary := summarizeLogCheck("online", []VerifyItemResult{{Result: "confirmed"}, {Result: "no_write"}})
	if summary.Status != "partial" {
		t.Fatalf("status = %q, want partial", summary.Status)
	}
	if !strings.Contains(summary.Message, "1 个确认恢复写入") {
		t.Fatalf("unexpected message: %s", summary.Message)
	}
	if !strings.Contains(summary.Message, "1 个无新写入") {
		t.Fatalf("unexpected message: %s", summary.Message)
	}
}

func TestNginxConfigMatched(t *testing.T) {
	cases := []struct {
		name    string
		results []domain.NginxTargetResult
		want    bool
	}{
		{name: "restored", results: []domain.NginxTargetResult{{Result: "restored"}}, want: true},
		{name: "skipped", results: []domain.NginxTargetResult{{Result: "skipped"}}, want: true},
		{name: "not found", results: []domain.NginxTargetResult{{Result: "not_found"}}, want: false},
		{name: "mixed", results: []domain.NginxTargetResult{{Result: "not_found"}, {Result: "restored"}}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := nginxConfigMatched(tc.results); got != tc.want {
				t.Fatalf("nginxConfigMatched = %v, want %v", got, tc.want)
			}
		})
	}
}
