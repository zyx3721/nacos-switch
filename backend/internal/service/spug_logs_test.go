package service

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
)

func TestNormalizeTerminalText(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "crlf",
			input: "a\r\nb",
			want:  "a\nb",
		},
		{
			name:  "progress",
			input: "09:37:51 数据准备...\r\n\r 32.0 KB/262.9 MB \r 64.0 KB/262.9 MB \r 262.9 MB/262.9 MB \x1b[32m完成√\x1b[0m\n",
			want:  "09:37:51 数据准备...\n 262.9 MB/262.9 MB \x1b[32m完成√\x1b[0m\n",
		},
		{
			name:  "ansi preserved",
			input: "\x1b[32m完成√\x1b[0m",
			want:  "\x1b[32m完成√\x1b[0m",
		},
		{
			name:  "style survives carriage return",
			input: "\x1b[32m50%\r100%\x1b[0m",
			want:  "\x1b[32m100%\x1b[0m",
		},
		{
			name:  "trailing carriage return keeps text",
			input: "progress\r",
			want:  "progress",
		},
		{
			name:  "non sgr sequences removed",
			input: "a\x1b[2Kb\x1b]0;title\x07c",
			want:  "abc",
		},
		{
			name:  "tab preserved",
			input: "a\tb",
			want:  "a\tb",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizeTerminalText(test.input); got != test.want {
				t.Fatalf("normalizeTerminalText() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestReleaseLogsNormalizesBeforeTruncation(t *testing.T) {
	server := newServiceSpugServer(t)
	store, err := repository.Open(filepath.Join(t.TempDir(), "spug.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	cipher, err := security.NewCipher("test-secret")
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	passwordCipher, err := cipher.Encrypt("secret")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if err := store.SaveSpugConfig(domain.SpugConfig{
		BaseURL: server.URL, Username: "admin",
		PasswordCipher: passwordCipher, Version: "3.x", Enabled: true,
	}); err != nil {
		t.Fatalf("save spug config: %v", err)
	}
	server.mu.Lock()
	server.requestOutputs = map[string]any{
		"local": map[string]any{
			"id": "local", "title": "构建", "status": "running", "step": 20,
			"data": strings.Repeat("progress\r", spugLogOutputLimit/8),
		},
	}
	server.mu.Unlock()
	service := NewSpugService(store, cipher)
	logs, err := service.ReleaseLogs(context.Background(), 100, false)
	if err != nil {
		t.Fatalf("release logs: %v", err)
	}
	if logs.Truncated || len(logs.Outputs) != 1 {
		t.Fatalf("logs = %#v", logs)
	}
	if logs.Outputs[0].Data != "progress" {
		t.Fatalf("normalized data = %q", logs.Outputs[0].Data)
	}
}
