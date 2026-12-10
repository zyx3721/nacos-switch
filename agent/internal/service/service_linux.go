//go:build linux

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var systemdDirs = []string{"/etc/systemd/system", "/run/systemd/system", "/usr/lib/systemd/system", "/lib/systemd/system"}

const legacyName = "nacos-nginx-agent"

// Install 写入并启动指定名称的 systemd 单元，并迁移旧 nacos-nginx-agent 服务。
func Install(executable, configPath, name, displayName string) (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New("安装系统服务需要 root 权限")
	}
	if strings.TrimSpace(name) == "" {
		name = Name
	}
	if strings.TrimSpace(displayName) == "" {
		displayName = DisplayName
	}
	absolute, err := filepath.Abs(executable)
	if err != nil {
		return "", fmt.Errorf("解析可执行文件路径失败: %w", err)
	}
	if path, ok := findUnitFile(name); ok {
		return "systemd 服务 " + name + " 已安装（" + path + "）", nil
	}
	if name != legacyName {
		if legacyPath, ok := findUnitFile(legacyName); ok {
			if err := runSystemctl("disable", "--now", legacyName); err != nil {
				return "", fmt.Errorf("停止旧服务失败: %w", err)
			}
			if err := os.Remove(legacyPath); err != nil && !os.IsNotExist(err) {
				return "", fmt.Errorf("删除旧 systemd 单元失败: %w", err)
			}
			if err := runSystemctl("daemon-reload"); err != nil {
				return "", err
			}
		}
	}
	unit := fmt.Sprintf(`[Unit]
Description=%s
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=%q -config %q
# 日志由 Agent 自行写入二进制同目录 agent.log（服务模式下不写 journald）
StandardOutput=null
StandardError=null
SyslogIdentifier=nacos-agent
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
`, displayName, absolute, configPath)

	target := filepath.Join(systemdDirs[0], name+".service")
	if err := os.WriteFile(target, []byte(unit), 0o644); err != nil {
		return "", fmt.Errorf("写入 systemd 单元失败: %w", err)
	}
	if err := runSystemctl("daemon-reload"); err != nil {
		return "", err
	}
	if err := runSystemctl("enable", name); err != nil {
		return "", err
	}
	if err := runSystemctl("restart", name); err != nil {
		return "", err
	}
	return "已安装并启动 systemd 服务 " + name, nil
}

// Uninstall 停止并删除指定名称的 systemd 单元，查找范围包含系统级目录。
func Uninstall(name string) (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New("卸载系统服务需要 root 权限")
	}
	if strings.TrimSpace(name) == "" {
		name = Name
	}
	path, ok := findUnitFile(name)
	if !ok {
		return "", errors.New("systemd 服务未安装")
	}
	var failures []error
	if err := runSystemctl("disable", "--now", name); err != nil {
		failures = append(failures, err)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		failures = append(failures, fmt.Errorf("删除 systemd 单元失败: %w", err))
	}
	if err := runSystemctl("daemon-reload"); err != nil {
		failures = append(failures, err)
	}
	if len(failures) > 0 {
		return "", errors.Join(failures...)
	}
	return "已停止并卸载 systemd 服务 " + name, nil
}

// Run 在服务模式下直接执行主循环。
func Run(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}

// IsService 判断当前进程是否由 systemd 托管。
func IsService() bool {
	if strings.TrimSpace(os.Getenv("INVOCATION_ID")) != "" {
		return true
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false
	}
	return os.Getppid() == 1
}

func findUnitFile(name string) (string, bool) {
	fileName := name + ".service"
	for _, dir := range systemdDirs {
		path := filepath.Join(dir, fileName)
		if _, err := os.Stat(path); err == nil {
			return path, true
		}
	}
	return "", false
}

func runSystemctl(args ...string) error {
	command := exec.Command("systemctl", args...)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s 失败: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}
