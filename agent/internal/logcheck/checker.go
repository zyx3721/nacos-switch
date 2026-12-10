// Package logcheck 按实例服务名定位日志文件并检查最近写入。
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

// Checker 按配置的日志路径模板执行检查。
type Checker struct {
	patterns []string
}

// New 创建检查器。
func New(patterns []string) *Checker {
	return &Checker{patterns: patterns}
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

// Check 检查一批服务。
func (c *Checker) Check(items []Item) []Result {
	return c.CheckWithKnown(items, nil)
}

// CheckWithKnown 使用同主机已知服务名集合做最长匹配归属。
func (c *Checker) CheckWithKnown(items []Item, knownServices []string) []Result {
	now := time.Now()
	candidates, expandErrors := c.expand()
	serviceSet := make(map[string]bool)
	for _, service := range knownServices {
		if service = strings.TrimSpace(service); service != "" {
			serviceSet[service] = true
		}
	}
	for _, item := range items {
		if item.ServiceName != "" {
			serviceSet[item.ServiceName] = true
		}
	}
	services := make([]string, 0, len(serviceSet))
	for service := range serviceSet {
		services = append(services, service)
	}
	sort.Strings(services)
	assigned := assignCandidates(services, candidates)
	results := make([]Result, 0, len(items))
	for _, item := range items {
		results = append(results, checkItem(item, assigned[item.ServiceName], candidates, expandErrors, now))
	}
	return results
}

func (c *Checker) expand() ([]candidate, []string) {
	budget := &expandBudget{maxDirs: 20000, maxFiles: 200}
	seen := make(map[string]bool)
	candidates := make([]candidate, 0)
	expandErrors := make([]string, 0)
	for _, pattern := range c.patterns {
		pattern = filepath.Clean(pattern)
		if !filepath.IsAbs(pattern) {
			expandErrors = append(expandErrors, "日志路径不是绝对路径: "+pattern)
			continue
		}
		base, segments := splitPattern(pattern)
		paths := make([]string, 0)
		if len(segments) == 0 {
			info, err := os.Stat(pattern)
			if err == nil && !info.IsDir() {
				paths = append(paths, pattern)
			}
		} else if err := expandSegments(base, segments, 0, budget, &paths); err != nil {
			expandErrors = append(expandErrors, pattern+": "+err.Error())
		}
		if len(paths) == 0 {
			expandErrors = append(expandErrors, "未匹配到日志文件: "+pattern)
		}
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
	}
	return candidates, expandErrors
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

func assignCandidates(services []string, candidates []candidate) map[string][]candidate {
	assigned := make(map[string][]candidate)
	for _, candidate := range candidates {
		bestService := ""
		bestLevel := 0
		for _, service := range services {
			level := matchLevel(candidate.path, service)
			if level > bestLevel || (level == bestLevel && len(service) > len(bestService)) {
				bestService = service
				bestLevel = level
			}
		}
		if bestLevel >= 1 && bestService != "" {
			assigned[bestService] = append(assigned[bestService], candidate)
		}
	}
	return assigned
}

func checkItem(item Item, assigned []candidate, candidates []candidate, expandErrors []string, now time.Time) Result {
	result := Result{ServiceName: item.ServiceName, NowUnix: now.Unix()}
	if len(assigned) == 0 {
		assigned = uniqueCandidateForService(item.ServiceName, candidates)
	}
	if len(assigned) == 0 {
		result.Error = "未找到匹配服务名的日志文件"
		if len(expandErrors) > 0 {
			result.Error += ": " + strings.Join(expandErrors, "; ")
		}
		return result
	}
	sort.Slice(assigned, func(i, j int) bool {
		left := matchLevel(assigned[i].path, item.ServiceName)
		right := matchLevel(assigned[j].path, item.ServiceName)
		if left != right {
			return left > right
		}
		if !assigned[i].mtime.Equal(assigned[j].mtime) {
			return assigned[i].mtime.After(assigned[j].mtime)
		}
		return assigned[i].path < assigned[j].path
	})
	chosen := assigned[0]
	result.Path = chosen.path
	result.Exists = true
	result.Size = chosen.size
	result.MtimeUnix = chosen.mtime.Unix()
	result.Matched = make([]string, 0, len(assigned))
	for _, candidate := range assigned {
		result.Matched = append(result.Matched, candidate.path)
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

func uniqueCandidateForService(service string, candidates []candidate) []candidate {
	if len(candidates) != 1 {
		return nil
	}
	service = strings.ToLower(strings.TrimSpace(service))
	if service == "" {
		return nil
	}
	if !strings.Contains(strings.ToLower(filepath.ToSlash(candidates[0].path)), service) {
		return nil
	}
	return candidates
}

func checkReadable(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("日志文件不可读: %w", err)
	}
	return file.Close()
}

func matchLevel(path, service string) int {
	service = strings.ToLower(strings.TrimSpace(service))
	if service == "" {
		return 0
	}
	lowerPath := strings.ToLower(filepath.ToSlash(path))
	best := 0
	for _, segment := range strings.Split(lowerPath, "/") {
		if segment == "" {
			continue
		}
		if segment == service {
			return 3
		}
		if hasVersionSuffix(segment, service) {
			if best < 2 {
				best = 2
			}
			continue
		}
		if strings.HasPrefix(segment, service+"-") || strings.HasPrefix(segment, service+"_") || strings.HasPrefix(segment, service+".") {
			if best < 1 {
				best = 1
			}
		}
	}
	if best > 0 {
		return best
	}
	if strings.Contains(lowerPath, service) {
		return 0
	}
	return 0
}

func hasVersionSuffix(segment, service string) bool {
	if len(segment) <= len(service)+1 {
		return false
	}
	if !strings.HasPrefix(segment, service+"-") {
		return false
	}
	rest := segment[len(service)+1:]
	return rest != "" && rest[0] >= '0' && rest[0] <= '9'
}
