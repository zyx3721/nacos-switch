// Package identity 解析稳定的主机标识，缺失时生成 UUID 并持久化。
package identity

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const fallbackFileName = ".agent-id"

// Get 返回稳定的节点标识：优先使用主机名，其次系统机器标识，最后使用同目录持久化文件。
func Get(hostname string) (string, error) {
	if value := normalize(hostname); value != "" {
		return value, nil
	}

	if value := normalize(systemID()); value != "" {
		return value, nil
	}

	path, err := fallbackPath()
	if err != nil {
		return newUUID(), err
	}
	if data, readErr := os.ReadFile(path); readErr == nil {
		if value := normalize(string(data)); value != "" {
			return value, nil
		}
	}

	value := newUUID()
	if writeErr := os.WriteFile(path, []byte(value+"\n"), 0o600); writeErr != nil {
		return value, fmt.Errorf("persist agent id to %s: %w", path, writeErr)
	}
	return value, nil
}

func fallbackPath() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return filepath.Join(filepath.Dir(executable), fallbackFileName), nil
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func newUUID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("fallback-%d", os.Getpid())
	}
	buffer[6] = (buffer[6] & 0x0f) | 0x40
	buffer[8] = (buffer[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(buffer[0:4]),
		hex.EncodeToString(buffer[4:6]),
		hex.EncodeToString(buffer[6:8]),
		hex.EncodeToString(buffer[8:10]),
		hex.EncodeToString(buffer[10:16]),
	)
}
