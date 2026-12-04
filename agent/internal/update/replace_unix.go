//go:build !windows

package update

import (
	"fmt"
	"os"
	"os/exec"
)

func replaceExecutable(executable, temporary string) error {
	previous := PreviousPath(executable)
	_ = os.Remove(previous)
	if err := os.Rename(executable, previous); err != nil {
		return fmt.Errorf("备份当前二进制失败: %w", err)
	}
	if err := os.Rename(temporary, executable); err != nil {
		_ = os.Rename(previous, executable)
		return fmt.Errorf("替换二进制失败: %w", err)
	}
	return nil
}

func spawnReplacement(executable string, args []string) error {
	command := exec.Command(executable, args...)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Stdin = os.Stdin
	return command.Start()
}