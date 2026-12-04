// Package update 负责 Agent 二进制下载、校验与替换。
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"nacos-switch-agent/internal/api"
)

// Payload 是服务端下发的更新参数。
type Payload struct {
	Version     string `json:"version"`
	SHA256      string `json:"sha256"`
	DownloadURL string `json:"downloadUrl"`
}

// Prepare 下载并校验新版本，替换当前二进制；重启由 Restart 完成。
func Prepare(ctx context.Context, client *api.Client, token, executable string, payload Payload) (map[string]any, error) {
	expected := strings.ToLower(strings.TrimSpace(payload.SHA256))
	if expected == "" {
		return nil, fmt.Errorf("更新缺少 SHA-256")
	}
	downloadURL := strings.TrimSpace(payload.DownloadURL)
	if downloadURL == "" {
		return nil, fmt.Errorf("更新缺少下载地址")
	}
	temporary := executable + ".new"
	_ = os.Remove(temporary)
	if err := client.Download(ctx, downloadURL, token, temporary); err != nil {
		return nil, fmt.Errorf("下载更新失败: %w", err)
	}
	actual, err := fileSHA256(temporary)
	if err != nil {
		_ = os.Remove(temporary)
		return nil, err
	}
	if !strings.EqualFold(actual, expected) {
		_ = os.Remove(temporary)
		return nil, fmt.Errorf("SHA-256 校验失败: 实际 %s，期望 %s", actual, expected)
	}
	if err := os.Chmod(temporary, 0o755); err != nil {
		_ = os.Remove(temporary)
		return nil, fmt.Errorf("设置文件权限失败: %w", err)
	}
	if err := replaceExecutable(executable, temporary); err != nil {
		_ = os.Remove(temporary)
		return nil, err
	}
	return map[string]any{
		"version": payload.Version,
		"sha256":  actual,
		"message": "已替换二进制，准备重启",
	}, nil
}

// Restart 启动新进程并退出当前进程；调用方应在回执发送后调用。
func Restart(executable string, args []string) error {
	return spawnReplacement(executable, args)
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// PreviousPath 返回旧版本备份路径。
func PreviousPath(executable string) string {
	return filepath.Clean(executable) + ".bak"
}
