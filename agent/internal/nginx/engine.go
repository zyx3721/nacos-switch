package nginx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TaskResult 是 disable/enable/restore 的结构化结果。
type TaskResult struct {
	Changed         bool         `json:"changed"`
	AlreadyDisabled bool         `json:"alreadyDisabled"`
	AlreadyEnabled  bool         `json:"alreadyEnabled"`
	NotFound        bool         `json:"notFound"`
	BackupFile      string       `json:"backupFile"`
	Matched         []MarkerInfo `json:"matched"`
	Message         string       `json:"message"`
}

// ProbeResult 是配置与 nginx 可用性探测结果。
type ProbeResult struct {
	ConfExists   bool   `json:"confExists"`
	Readable     bool   `json:"readable"`
	Writable     bool   `json:"writable"`
	NginxFound   bool   `json:"nginxFound"`
	NginxVersion string `json:"nginxVersion"`
	TestOK       bool   `json:"testOk"`
	TestOutput   string `json:"testOutput"`
	Message      string `json:"message"`
}

// Engine 执行 nginx 配置修改，负责路径校验、文件锁与备份。
type Engine struct {
	BackupKeep int
	RunCommand func(nginxBin string, args ...string) (string, error)

	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

// NewEngine 创建引擎。
func NewEngine() *Engine {
	return &Engine{BackupKeep: 20, locks: make(map[string]*sync.Mutex)}
}

// resolveConfFiles 将多行配置路径或通配符展开为去重后的文件列表。
func resolveConfFiles(raw string) ([]string, error) {
	seen := make(map[string]bool)
	files := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		pattern := strings.TrimSpace(line)
		if pattern == "" {
			continue
		}
		if !filepath.IsAbs(pattern) {
			return nil, fmt.Errorf("配置文件必须是绝对路径: %s", pattern)
		}
		matches := []string{pattern}
		if strings.ContainsAny(pattern, "*?[") {
			expanded, err := filepath.Glob(pattern)
			if err != nil {
				return nil, fmt.Errorf("配置通配符无效: %s", pattern)
			}
			matches = expanded
		}
		for _, match := range matches {
			info, err := os.Stat(match)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			resolved, err := filepath.EvalSymlinks(match)
			if err != nil {
				resolved = match
			}
			if seen[resolved] {
				continue
			}
			seen[resolved] = true
			files = append(files, resolved)
		}
	}
	if len(files) == 0 {
		return nil, errors.New("未匹配到任何配置文件")
	}
	sort.Strings(files)
	return files, nil
}

// Probe 检查配置通配符匹配结果、nginx 可执行文件与配置语法。
func (e *Engine) Probe(confPath string) (ProbeResult, error) {
	files, err := resolveConfFiles(confPath)
	if err != nil {
		return ProbeResult{}, err
	}
	result := ProbeResult{ConfExists: true}
	for _, file := range files {
		if open, openErr := os.Open(file); openErr == nil {
			result.Readable = true
			_ = open.Close()
		}
		if open, openErr := os.OpenFile(file, os.O_WRONLY, 0); openErr == nil {
			result.Writable = true
			_ = open.Close()
		}
	}
	if e.RunCommand != nil {
		result.NginxFound = true
		if output, runErr := e.runNginx("", "-v"); runErr == nil || output != "" {
			result.NginxVersion = strings.TrimSpace(strings.TrimPrefix(output, "nginx version:"))
		}
		if output, runErr := e.runNginx("", "-t"); runErr == nil {
			result.TestOK = true
			result.TestOutput = output
		} else {
			result.TestOutput = output
		}
	} else if binary, lookupErr := resolveNginxBinary(""); lookupErr == nil {
		result.NginxFound = true
		if output, runErr := e.runNginx(binary, "-v"); runErr == nil || output != "" {
			result.NginxVersion = strings.TrimSpace(strings.TrimPrefix(output, "nginx version:"))
		}
		if output, runErr := e.runNginx(binary, "-t"); runErr == nil {
			result.TestOK = true
			result.TestOutput = output
		} else {
			result.TestOutput = output
		}
	}
	if !result.Readable || !result.Writable {
		result.Message = "配置文件不可读写"
	} else if !result.NginxFound {
		result.Message = "未找到 nginx 可执行文件"
	} else if !result.TestOK {
		result.Message = "nginx -t 未通过"
	} else {
		result.Message = fmt.Sprintf("已匹配 %d 个配置文件，探测通过", len(files))
	}
	return result, nil
}

// Scan 解析配置通配符匹配到的全部文件并返回 location、upstream 与标记。
func (e *Engine) Scan(confPath string) (ScanResult, error) {
	files, err := resolveConfFiles(confPath)
	if err != nil {
		return ScanResult{}, err
	}
	result := ScanResult{
		Locations: make([]LocationInfo, 0),
		Servers:   make([]ServerInfo, 0),
		Markers:   make([]MarkerInfo, 0),
	}
	for _, file := range files {
		doc, err := ReadDocument(file)
		if err != nil {
			return ScanResult{}, err
		}
		scanned := ScanDocument(doc)
		result.Locations = append(result.Locations, scanned.Locations...)
		result.Servers = append(result.Servers, scanned.Servers...)
		result.Markers = append(result.Markers, scanned.Markers...)
	}
	return result, nil
}

type appliedFile struct {
	path   string
	backup string
}

// Disable 注释实例地址对应的 location 块或 upstream server 行，并执行 test 与 reload。
func (e *Engine) Disable(confPath, address string) (TaskResult, error) {
	ip, port, err := splitAddress(address)
	if err != nil {
		return TaskResult{}, err
	}
	files, err := resolveConfFiles(confPath)
	if err != nil {
		return TaskResult{}, err
	}
	result := TaskResult{}
	applied := make([]appliedFile, 0)
	for _, file := range files {
		item, err := e.disableFile(file, address, ip, port)
		if err != nil {
			if item.Changed && item.BackupFile != "" {
				applied = append(applied, appliedFile{path: file, backup: item.BackupFile})
			}
			return TaskResult{}, e.failWithRollback(applied, err.Error())
		}
		result.Matched = append(result.Matched, item.Matched...)
		result.AlreadyDisabled = result.AlreadyDisabled || item.AlreadyDisabled
		result.NotFound = result.NotFound || item.NotFound
		if item.Changed {
			result.Changed = true
			result.BackupFile = item.BackupFile
			applied = append(applied, appliedFile{path: file, backup: item.BackupFile})
		}
	}
	if !result.Changed {
		if result.AlreadyDisabled {
			result.Message = "地址已处于注释状态，跳过"
		} else {
			result.Message = "未在配置中找到对应 location 块或 upstream server 行"
		}
		return result, nil
	}
	if output, runErr := e.runNginx("", "-t"); runErr != nil {
		return TaskResult{}, e.failWithRollback(applied, fmt.Sprintf("nginx -t 失败: %s", strings.TrimSpace(output)))
	}
	if output, runErr := e.runNginx("", "-s", "reload"); runErr != nil {
		return TaskResult{}, e.failWithRollback(applied, fmt.Sprintf("nginx reload 失败: %s", strings.TrimSpace(output)))
	}
	e.discardBackups(applied)
	result.BackupFile = ""
	result.Message = fmt.Sprintf("已注释 %d 个配置文件并 reload", len(applied))
	return result, nil
}

func (e *Engine) disableFile(resolved, address, ip string, port int) (TaskResult, error) {
	release, err := e.lock(resolved)
	if err != nil {
		return TaskResult{}, err
	}
	defer release()

	doc, err := ReadDocument(resolved)
	if err != nil {
		return TaskResult{}, err
	}
	if hasMarker(doc, address) {
		return TaskResult{AlreadyDisabled: true}, nil
	}
	ranges, found := collectTargets(doc, ip, port)
	if !found {
		return TaskResult{NotFound: true}, nil
	}
	plan := make([]Range, 0, len(ranges))
	skippedUpstream := make([]string, 0)
	for _, item := range ranges {
		if item.Kind == "location" {
			plan = append(plan, item)
			continue
		}
		name, count, _, _, ok := upstreamMeta(doc, item.Start)
		if !ok {
			continue
		}
		if count > 1 {
			plan = append(plan, item)
			continue
		}
		references := scanLocations(doc, func(line string) bool { return matchesUpstreamReference(line, name) })
		if len(references) == 0 {
			skippedUpstream = append(skippedUpstream, name)
			continue
		}
		plan = append(plan, references...)
	}
	if len(plan) == 0 {
		if len(skippedUpstream) > 0 {
			return TaskResult{NotFound: true}, nil
		}
		return TaskResult{NotFound: true}, nil
	}
	backupFile, err := e.backup(resolved)
	if err != nil {
		return TaskResult{}, fmt.Errorf("备份配置文件失败: %w", err)
	}
	matched := commentRanges(doc, plan, address)
	if err := doc.WriteAtomic(); err != nil {
		return TaskResult{Changed: true, BackupFile: backupFile}, fmt.Errorf("写入配置文件失败: %w", err)
	}
	return TaskResult{Changed: true, BackupFile: backupFile, Matched: matched}, nil
}

// Enable 按地址标记恢复配置并执行 test 与 reload。
func (e *Engine) Enable(confPath, address string) (TaskResult, error) {
	files, err := resolveConfFiles(confPath)
	if err != nil {
		return TaskResult{}, err
	}
	result := TaskResult{}
	applied := make([]appliedFile, 0)
	for _, file := range files {
		item, err := e.enableFile(file, address)
		if err != nil {
			if item.Changed && item.BackupFile != "" {
				applied = append(applied, appliedFile{path: file, backup: item.BackupFile})
			}
			return TaskResult{}, e.failWithRollback(applied, err.Error())
		}
		result.Matched = append(result.Matched, item.Matched...)
		result.NotFound = result.NotFound || item.NotFound
		if item.Changed {
			result.Changed = true
			result.BackupFile = item.BackupFile
			applied = append(applied, appliedFile{path: file, backup: item.BackupFile})
		}
	}
	if !result.Changed {
		result.Message = "未找到该地址的注释标记，跳过"
		return result, nil
	}
	if output, runErr := e.runNginx("", "-t"); runErr != nil {
		return TaskResult{}, e.failWithRollback(applied, fmt.Sprintf("nginx -t 失败: %s", strings.TrimSpace(output)))
	}
	if output, runErr := e.runNginx("", "-s", "reload"); runErr != nil {
		return TaskResult{}, e.failWithRollback(applied, fmt.Sprintf("nginx reload 失败: %s", strings.TrimSpace(output)))
	}
	e.discardBackups(applied)
	result.BackupFile = ""
	result.Message = fmt.Sprintf("已恢复 %d 个配置文件并 reload", len(applied))
	return result, nil
}

func (e *Engine) enableFile(resolved, address string) (TaskResult, error) {
	release, err := e.lock(resolved)
	if err != nil {
		return TaskResult{}, err
	}
	defer release()

	doc, err := ReadDocument(resolved)
	if err != nil {
		return TaskResult{}, err
	}
	if !hasMarker(doc, address) {
		return TaskResult{NotFound: true}, nil
	}
	backupFile, err := e.backup(resolved)
	if err != nil {
		return TaskResult{}, fmt.Errorf("备份配置文件失败: %w", err)
	}
	matched, err := uncommentByAddress(doc, address)
	if err != nil {
		return TaskResult{}, err
	}
	if err := doc.WriteAtomic(); err != nil {
		return TaskResult{Changed: true, BackupFile: backupFile}, fmt.Errorf("写入配置文件失败: %w", err)
	}
	return TaskResult{Changed: true, BackupFile: backupFile, Matched: matched}, nil
}

// discardBackups 删除本次任务成功应用后不再需要的备份文件。
func (e *Engine) discardBackups(applied []appliedFile) {
	for _, item := range applied {
		if item.backup == "" {
			continue
		}
		_ = os.Remove(item.backup)
	}
}

func (e *Engine) rollbackApplied(applied []appliedFile) error {
	failures := make([]string, 0)
	for _, item := range applied {
		if err := copyFile(item.backup, item.path); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", item.path, err))
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "；"))
	}
	return nil
}

func (e *Engine) failWithRollback(applied []appliedFile, cause string) error {
	if len(applied) == 0 {
		return errors.New(cause)
	}
	if err := e.rollbackApplied(applied); err != nil {
		return fmt.Errorf("%s；自动回滚失败：%v；请立即人工检查配置文件", cause, err)
	}
	output, err := e.runNginx("", "-t")
	if err != nil {
		return fmt.Errorf("%s；已回滚配置但校验失败（未重载，运行中的 nginx 仍使用旧配置）：%s",
			cause, strings.TrimSpace(output))
	}
	return fmt.Errorf("%s；已回滚配置并通过校验（未重载，运行中的 nginx 仍使用旧配置）", cause)
}

// ListChanges 返回配置通配符匹配到的全部文件中的注释标记。
func (e *Engine) ListChanges(confPath string) ([]MarkerInfo, error) {
	files, err := resolveConfFiles(confPath)
	if err != nil {
		return nil, err
	}
	result := make([]MarkerInfo, 0)
	for _, file := range files {
		doc, err := ReadDocument(file)
		if err != nil {
			return nil, err
		}
		result = append(result, listMarkers(doc)...)
	}
	return result, nil
}

// RestoreBackup 用指定备份整体恢复配置。
func (e *Engine) RestoreBackup(confPath, backupFile string) (TaskResult, error) {
	files, err := resolveConfFiles(confPath)
	if err != nil {
		return TaskResult{}, err
	}
	for _, resolved := range files {
		backupPath, err := e.validateBackupPath(resolved, backupFile)
		if err != nil {
			continue
		}
		release, err := e.lock(resolved)
		if err != nil {
			return TaskResult{}, err
		}
		safety, err := e.backup(resolved)
		if err != nil {
			release()
			return TaskResult{}, fmt.Errorf("备份当前配置失败: %w", err)
		}
		if err := copyFile(backupPath, resolved); err != nil {
			rollbackErr := e.failWithRollback([]appliedFile{{path: resolved, backup: safety}},
				fmt.Sprintf("恢复备份失败: %v", err))
			release()
			return TaskResult{}, rollbackErr
		}
		if output, runErr := e.runNginx("", "-t"); runErr != nil {
			rollbackErr := e.failWithRollback([]appliedFile{{path: resolved, backup: safety}},
				fmt.Sprintf("nginx -t 失败: %s", strings.TrimSpace(output)))
			release()
			return TaskResult{}, rollbackErr
		}
		if output, runErr := e.runNginx("", "-s", "reload"); runErr != nil {
			rollbackErr := e.failWithRollback([]appliedFile{{path: resolved, backup: safety}},
				fmt.Sprintf("nginx reload 失败: %s", strings.TrimSpace(output)))
			release()
			return TaskResult{}, rollbackErr
		}
		e.discardBackups([]appliedFile{{path: resolved, backup: safety}})
		release()
		return TaskResult{Changed: true, Message: "已从备份恢复并 reload"}, nil
	}
	return TaskResult{}, errors.New("备份文件与配置路径不匹配")
}

// Test 执行 nginx -t。
func (e *Engine) Test() (string, error) {
	output, err := e.runNginx("", "-t")
	if err != nil {
		return output, fmt.Errorf("nginx -t 失败: %s", strings.TrimSpace(output))
	}
	return output, nil
}

// Reload 执行 nginx -s reload。
func (e *Engine) Reload() (string, error) {
	output, err := e.runNginx("", "-s", "reload")
	if err != nil {
		return output, fmt.Errorf("nginx reload 失败: %s", strings.TrimSpace(output))
	}
	return output, nil
}

func (e *Engine) runNginx(nginxBin string, args ...string) (string, error) {
	if e.RunCommand != nil {
		return e.RunCommand(nginxBin, args...)
	}
	binary, err := resolveNginxBinary(nginxBin)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, args...)
	output, runErr := command.CombinedOutput()
	return string(output), runErr
}

func resolveNginxBinary(nginxBin string) (string, error) {
	value := strings.TrimSpace(nginxBin)
	if value == "" {
		for _, candidate := range []string{"nginx", "/usr/sbin/nginx", "/usr/local/nginx/sbin/nginx", "/usr/local/sbin/nginx", "/opt/nginx/sbin/nginx", "/usr/nginx/sbin/nginx"} {
			if found, err := exec.LookPath(candidate); err == nil {
				return found, nil
			}
		}
		return "", errors.New("未找到 nginx 可执行文件")
	}
	if filepath.IsAbs(value) {
		info, err := os.Stat(value)
		if err != nil {
			return "", fmt.Errorf("nginx 可执行文件不存在: %w", err)
		}
		if info.IsDir() {
			return "", errors.New("nginx 路径是目录")
		}
		return value, nil
	}
	return exec.LookPath(value)
}

func (e *Engine) validateBackupPath(confPath, backupFile string) (string, error) {
	value := strings.TrimSpace(backupFile)
	if value == "" || !filepath.IsAbs(value) {
		return "", errors.New("备份文件必须是绝对路径")
	}
	clean := filepath.Clean(value)
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", fmt.Errorf("备份文件不可用: %w", err)
	}
	base := filepath.Base(confPath)
	if !strings.HasPrefix(filepath.Base(resolved), base+".nacos-switch.bak.") {
		return "", errors.New("备份文件命名不符合约定")
	}
	return resolved, nil
}

func (e *Engine) lock(path string) (func(), error) {
	e.mu.Lock()
	mutex := e.locks[path]
	if mutex == nil {
		mutex = &sync.Mutex{}
		e.locks[path] = mutex
	}
	e.mu.Unlock()
	mutex.Lock()

	releaseFile, err := acquireFileLock(path)
	if err != nil {
		mutex.Unlock()
		return nil, err
	}
	return func() {
		releaseFile()
		mutex.Unlock()
	}, nil
}

func acquireFileLock(path string) (func(), error) {
	lockPath := path + ".nacos-switch.lock"
	for attempt := 0; attempt < 50; attempt++ {
		file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintf(file, "%d\n", os.Getpid())
			return func() {
				_ = file.Close()
				_ = os.Remove(lockPath)
			}, nil
		}
		if info, statErr := os.Stat(lockPath); statErr == nil && time.Since(info.ModTime()) > 2*time.Minute {
			_ = os.Remove(lockPath)
			continue
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil, errors.New("配置文件正在被其他任务修改，请稍后重试")
}

func (e *Engine) backup(confPath string) (string, error) {
	directory := filepath.Dir(confPath)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", err
	}
	fileName := filepath.Base(confPath) + ".nacos-switch.bak." + time.Now().Format("20060102-150405.000000000")
	destination := filepath.Join(directory, fileName)
	if err := copyFile(confPath, destination); err != nil {
		return "", err
	}
	e.pruneBackups(directory, filepath.Base(confPath))
	return destination, nil
}

func (e *Engine) pruneBackups(directory, base string) {
	matches, err := filepath.Glob(filepath.Join(directory, base+".nacos-switch.bak.*"))
	if err != nil {
		return
	}
	sort.Strings(matches)
	if len(matches) <= e.BackupKeep {
		return
	}
	for _, item := range matches[:len(matches)-e.BackupKeep] {
		_ = os.Remove(item)
	}
}

func copyFile(source, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err := os.WriteFile(destination, raw, info.Mode().Perm()); err != nil {
		return err
	}
	return nil
}

func splitAddress(address string) (string, int, error) {
	value := strings.TrimSpace(address)
	index := strings.LastIndex(value, ":")
	if index <= 0 || index == len(value)-1 {
		return "", 0, fmt.Errorf("地址 %q 不是 IP:端口 格式", address)
	}
	ip := value[:index]
	port, err := strconv.Atoi(value[index+1:])
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, fmt.Errorf("地址 %q 的端口无效", address)
	}
	return ip, port, nil
}

func matchesUpstreamReference(line, name string) bool {
	pattern := regexp.MustCompile(`proxy_pass\s+https?://` + regexp.QuoteMeta(name) + `([/:;\s]|$)`)
	return pattern.MatchString(line)
}
