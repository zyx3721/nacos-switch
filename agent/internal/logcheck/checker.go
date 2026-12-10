// Package logcheck 按服务名绑定日志文件并检查最近写入。
package logcheck

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Item 是一次日志检查请求。
type Item struct {
	ServiceName string `json:"serviceName"`
	WindowSec   int    `json:"windowSec"`
}

// Result 是单个服务的日志检查结果。
type Result struct {
	ServiceName string   `json:"serviceName"`
	Path        string   `json:"path"`
	Exists      bool     `json:"exists"`
	Readable    bool     `json:"readable"`
	Size        int64    `json:"size"`
	MtimeUnix   int64    `json:"mtimeUnix"`
	NowUnix     int64    `json:"nowUnix"`
	Active      bool     `json:"active"`
	Matched     []string `json:"matched"`
	Error       string   `json:"error"`
}

// Checker 按服务名绑定的日志路径执行检查。
type Checker struct {
	serviceLogs map[string]string
}

// New 创建检查器。
func New(serviceLogs map[string]string) *Checker {
	logs := make(map[string]string, len(serviceLogs))
	for service, pattern := range serviceLogs {
		logs[service] = pattern
	}
	return &Checker{serviceLogs: logs}
}

type candidate struct {
	path  string
	mtime time.Time
	size  int64
}

type expandBudget struct {
	dirs     int
	files    int
	maxDirs  int
	maxFiles int
}

type expandedPattern struct {
	candidates []candidate
	errors     []string
}

// Check 检查一批服务。
func (c *Checker) Check(items []Item) []Result {
	now := time.Now()
	cache := make(map[string]expandedPattern)
	results := make([]Result, 0, len(items))
	for _, item := range items {
		pattern := strings.TrimSpace(c.serviceLogs[item.ServiceName])
		expanded, ok := cache[pattern]
		if !ok {
			expanded = expandPattern(pattern)
			cache[pattern] = expanded
		}
		results = append(results, checkItem(item, pattern, expanded, now))
	}
	return results
}

func expandPattern(pattern string) expandedPattern {
	if pattern == "" {
		return expandedPattern{}
	}
	budget := &expandBudget{maxDirs: 20000, maxFiles: 200}
	pattern = filepath.Clean(pattern)
	if !filepath.IsAbs(pattern) {
		return expandedPattern{errors: []string{"日志路径不是绝对路径: " + pattern}}
	}
	base, segments := splitPattern(pattern)
	paths := make([]string, 0)
	errors := make([]string, 0)
	if len(segments) == 0 {
		info, err := os.Stat(pattern)
		if err == nil && !info.IsDir() {
			paths = append(paths, pattern)
		}
	} else if err := expandSegments(base, segments, 0, budget, &paths); err != nil {
		errors = append(errors, pattern+": "+err.Error())
	}
	if len(paths) == 0 {
		errors = append(errors, "未匹配到日志文件: "+pattern)
	}
	seen := make(map[string]bool, len(paths))
	candidates := make([]candidate, 0, len(paths))
	for _, path := range paths {
		if seen[path] {
			continue
		}
		seen[path] = true
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		candidates = append(candidates, candidate{path: path, mtime: info.ModTime(), size: info.Size()})
	}
	return expandedPattern{candidates: candidates, errors: errors}
}

func splitPattern(pattern string) (string, []string) {
	slashPattern := filepath.ToSlash(pattern)
	parts := strings.Split(slashPattern, "/")
	prefix := make([]string, 0, len(parts))
	segments := make([]string, 0, len(parts))
	foundWildcard := false
	for _, part := range parts {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		if !foundWildcard && strings.ContainsAny(part, "*?[") {
			foundWildcard = true
		}
		if foundWildcard {
			segments = append(segments, part)
		} else {
			prefix = append(prefix, part)
		}
	}
	if !foundWildcard {
		return pattern, nil
	}
	base := strings.Join(prefix, string(filepath.Separator))
	if strings.HasPrefix(slashPattern, "/") {
		base = string(filepath.Separator) + base
	}
	return filepath.Clean(base), segments
}

func expandSegments(base string, segments []string, depth int, budget *expandBudget, out *[]string) error {
	if depth > 32 {
		return fmt.Errorf("目录深度超过限制")
	}
	if len(segments) == 0 {
		info, err := os.Stat(base)
		if err != nil || info.IsDir() {
			return nil
		}
		*out = append(*out, base)
		return nil
	}
	segment := segments[0]
	if segment == "*" || segment == "**" {
		if len(segments) == 1 {
			return expandFiles(base, "", budget, out)
		}
		if err := expandSegments(base, segments[1:], depth, budget, out); err != nil {
			return err
		}
		entries, err := os.ReadDir(base)
		if err != nil {
			return nil
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			budget.dirs++
			if budget.dirs > budget.maxDirs {
				return fmt.Errorf("目录遍历数量超过限制")
			}
			if err := expandSegments(filepath.Join(base, entry.Name()), segments, depth+1, budget, out); err != nil {
				return err
			}
		}
		return nil
	}
	if strings.ContainsAny(segment, "*?[") {
		entries, err := os.ReadDir(base)
		if err != nil {
			return nil
		}
		for _, entry := range entries {
			matched, matchErr := filepath.Match(segment, entry.Name())
			if matchErr != nil {
				return fmt.Errorf("通配符无效: %s", segment)
			}
			if !matched {
				continue
			}
			child := filepath.Join(base, entry.Name())
			if len(segments) == 1 {
				if entry.IsDir() {
					continue
				}
				*out = append(*out, child)
				budget.files++
				if budget.files > budget.maxFiles {
					return fmt.Errorf("匹配文件数量超过限制")
				}
				continue
			}
			if !entry.IsDir() {
				continue
			}
			budget.dirs++
			if budget.dirs > budget.maxDirs {
				return fmt.Errorf("目录遍历数量超过限制")
			}
			if err := expandSegments(child, segments[1:], depth+1, budget, out); err != nil {
				return err
			}
		}
		return nil
	}
	child := filepath.Join(base, segment)
	if len(segments) == 1 {
		info, err := os.Stat(child)
		if err != nil || info.IsDir() {
			return nil
		}
		*out = append(*out, child)
		budget.files++
		if budget.files > budget.maxFiles {
			return fmt.Errorf("匹配文件数量超过限制")
		}
		return nil
	}
	return expandSegments(child, segments[1:], depth+1, budget, out)
}

func expandFiles(base, pattern string, budget *expandBudget, out *[]string) error {
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if pattern != "" {
			matched, matchErr := filepath.Match(pattern, entry.Name())
			if matchErr != nil {
				return fmt.Errorf("通配符无效: %s", pattern)
			}
			if !matched {
				continue
			}
		}
		*out = append(*out, filepath.Join(base, entry.Name()))
		budget.files++
		if budget.files > budget.maxFiles {
			return fmt.Errorf("匹配文件数量超过限制")
		}
	}
	return nil
}

func checkItem(item Item, pattern string, expanded expandedPattern, now time.Time) Result {
	result := Result{ServiceName: item.ServiceName, NowUnix: now.Unix()}
	if pattern == "" {
		result.Error = "未配置该服务的日志文件"
		return result
	}
	if len(expanded.candidates) == 0 {
		if len(expanded.errors) > 0 {
			result.Error = strings.Join(expanded.errors, "; ")
		} else {
			result.Error = "未找到日志文件"
		}
		return result
	}
	candidates := append([]candidate{}, expanded.candidates...)
	sort.Slice(candidates, func(i, j int) bool {
		if !candidates[i].mtime.Equal(candidates[j].mtime) {
			return candidates[i].mtime.After(candidates[j].mtime)
		}
		return candidates[i].path < candidates[j].path
	})
	chosen := candidates[0]
	result.Path = chosen.path
	result.Exists = true
	result.Size = chosen.size
	result.MtimeUnix = chosen.mtime.Unix()
	result.Matched = make([]string, 0, len(candidates))
	for _, item := range candidates {
		result.Matched = append(result.Matched, item.path)
	}
	if err := checkReadable(chosen.path); err != nil {
		result.Error = err.Error()
		return result
	}
	result.Readable = true
	window := time.Duration(item.WindowSec) * time.Second
	result.Active = now.Sub(chosen.mtime) <= window
	return result
}

func checkReadable(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("日志文件不可读: %w", err)
	}
	return file.Close()
}
