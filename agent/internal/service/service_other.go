//go:build !linux

package service

import (
	"context"
	"errors"
)

// Install 在不支持 systemd 的平台返回错误。
func Install(executable, configPath, name, displayName string) (string, error) {
	return "", errors.New("当前平台不支持安装 systemd 服务")
}

// Uninstall 在不支持 systemd 的平台返回错误。
func Uninstall(name string) (string, error) {
	return "", errors.New("当前平台不支持卸载 systemd 服务")
}

// Run 在非 Linux 平台直接执行主循环。
func Run(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}

// IsService 在非 Linux 平台始终返回 false。
func IsService() bool {
	return false
}
