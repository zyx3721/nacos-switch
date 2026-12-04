//go:build windows

package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

var pending struct {
	sync.Mutex
	executable string
	temporary  string
}

func replaceExecutable(executable, temporary string) error {
	pending.Lock()
	defer pending.Unlock()
	pending.executable = executable
	pending.temporary = temporary
	return nil
}

func spawnReplacement(executable string, args []string) error {
	pending.Lock()
	temporary := pending.temporary
	pending.Unlock()
	if temporary == "" {
		temporary = executable + ".new"
	}

	scriptPath := filepath.Join(filepath.Dir(executable), "nacos-switch-update.bat")
	quotedArgs := make([]string, 0, len(args))
	for _, arg := range args {
		quotedArgs = append(quotedArgs, `"`+strings.ReplaceAll(arg, `"`, `""`)+`"`)
	}
	content := fmt.Sprintf(`@echo off
ping 127.0.0.1 -n 3 > nul
move /y "%s" "%s.bak" > nul
move /y "%s" "%s" > nul
start "" "%s" %s
del "%%~f0"
`, executable, executable, temporary, executable, executable, strings.Join(quotedArgs, " "))
	if err := os.WriteFile(scriptPath, []byte(content), 0o755); err != nil {
		return err
	}
	command := exec.Command("cmd", "/c", "start", "", scriptPath)
	return command.Start()
}
