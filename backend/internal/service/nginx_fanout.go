package service

import (
	"fmt"
	"log"
	"strings"
	"sync"

	"nacos-switch-backend/internal/domain"
)

const maxNginxTargetConcurrency = 8

// loadNginxTargets 读取并校验批次目标，按 Agent 与配置文件去重。
func (s *OperationService) loadNginxTargets(ids []int64) ([]domain.NginxTarget, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	result := make([]domain.NginxTarget, 0, len(ids))
	seenID := make(map[int64]bool, len(ids))
	seenFile := make(map[string]bool, len(ids))
	for _, id := range ids {
		if seenID[id] {
			continue
		}
		target, err := s.store.GetNginxTarget(id)
		if err != nil {
			return nil, fmt.Errorf("读取 nginx 目标 #%d 失败: %w", id, err)
		}
		if !target.Enabled {
			return nil, fmt.Errorf("nginx 目标 %s 已停用", target.Name)
		}
		if !s.agents.hub.Online(target.AgentID) {
			return nil, fmt.Errorf("nginx 目标 %s 所属 Agent 不在线", target.Name)
		}
		fileKey := fmt.Sprintf("%d\x00%s", target.AgentID, target.ConfPath)
		if seenFile[fileKey] {
			log.Printf("skip duplicate nginx target %d: same agent and conf path", target.ID)
			continue
		}
		seenID[id] = true
		seenFile[fileKey] = true
		result = append(result, target)
	}
	return result, nil
}

// nginxTargetRefs 生成批次目标快照。
func nginxTargetRefs(targets []domain.NginxTarget) []domain.NginxTargetRef {
	refs := make([]domain.NginxTargetRef, 0, len(targets))
	for _, target := range targets {
		refs = append(refs, domain.NginxTargetRef{ID: target.ID, Name: target.Name})
	}
	return refs
}

// nginxTargetNames 返回审计展示用的目标名称。
func nginxTargetNames(targets []domain.NginxTarget) string {
	names := make([]string, 0, len(targets))
	for _, target := range targets {
		names = append(names, target.Name)
	}
	return strings.Join(names, "、")
}

// disableNginxTargets 并行注释全部目标，任一硬失败时回滚已成功目标。
func (s *OperationService) disableNginxTargets(targets []domain.NginxTarget, address string, operationID int64) ([]domain.NginxTargetResult, error) {
	results := runNginxTargets(targets, func(target domain.NginxTarget) domain.NginxTargetResult {
		return s.callNginxTarget(target, "disable", address, operationID)
	})
	failures := failedNginxTargets(results)
	if len(failures) == 0 {
		return results, nil
	}
	s.compensateDisabledTargets(targets, results, address, operationID)
	return results, fmt.Errorf("nginx 目标 %s 处理失败", strings.Join(failures, "、"))
}

// enableNginxTargets 并行恢复全部目标，失败目标保持注释状态。
func (s *OperationService) enableNginxTargets(targets []domain.NginxTarget, address string, operationID int64) ([]domain.NginxTargetResult, error) {
	results := runNginxTargets(targets, func(target domain.NginxTarget) domain.NginxTargetResult {
		return s.callNginxTarget(target, "enable", address, operationID)
	})
	failures := failedNginxTargets(results)
	if len(failures) == 0 {
		return results, nil
	}
	return results, fmt.Errorf("nginx 目标 %s 恢复失败", strings.Join(failures, "、"))
}

func (s *OperationService) callNginxTarget(target domain.NginxTarget, taskType, address string, operationID int64) domain.NginxTargetResult {
	if s.nginxCall != nil {
		return s.nginxCall(target, taskType, address, operationID)
	}
	result := domain.NginxTargetResult{TargetID: target.ID, TargetName: target.Name}
	raw, err := s.callNginx(&target, taskType, address, operationID)
	if err != nil {
		result.Result = "failed"
		result.Message = err.Error()
		return result
	}
	result.Changed = raw.Changed
	result.BackupFile = raw.BackupFile
	result.Matched = raw.Matched
	result.Message = raw.Message
	result.Result = nginxTargetResultLabel(raw, taskType)
	return result
}

func nginxTargetResultLabel(result NginxTaskResult, taskType string) string {
	switch {
	case result.Changed:
		if taskType == "enable" {
			return "restored"
		}
		return "disabled"
	case result.AlreadyDisabled || result.AlreadyEnabled:
		return "skipped"
	case result.NotFound:
		return "not_found"
	default:
		return "skipped"
	}
}

func runNginxTargets(targets []domain.NginxTarget, call func(domain.NginxTarget) domain.NginxTargetResult) []domain.NginxTargetResult {
	results := make([]domain.NginxTargetResult, len(targets))
	sem := make(chan struct{}, maxNginxTargetConcurrency)
	var wait sync.WaitGroup
	for index, target := range targets {
		index, target := index, target
		wait.Add(1)
		go func() {
			defer wait.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[index] = call(target)
		}()
	}
	wait.Wait()
	return results
}

func (s *OperationService) compensateDisabledTargets(targets []domain.NginxTarget, results []domain.NginxTargetResult, address string, operationID int64) {
	for index := range results {
		if results[index].Result != "disabled" && results[index].Result != "failed" {
			continue
		}
		target := findNginxTarget(targets, results[index].TargetID)
		if target == nil {
			results[index].Result = "rollback_failed"
			results[index].Message = appendMessage(results[index].Message, "回滚失败: 目标不存在")
			continue
		}
		compensation := s.callNginxTarget(*target, "enable", address, operationID)
		if compensation.Result == "failed" {
			results[index].Result = "rollback_failed"
			results[index].Message = appendMessage(results[index].Message, "回滚失败: "+compensation.Message)
			continue
		}
		results[index].Result = "rolled_back"
		results[index].Message = appendMessage(results[index].Message, "已回滚")
	}
}

func findNginxTarget(targets []domain.NginxTarget, id int64) *domain.NginxTarget {
	for index := range targets {
		if targets[index].ID == id {
			return &targets[index]
		}
	}
	return nil
}

func failedNginxTargets(results []domain.NginxTargetResult) []string {
	names := make([]string, 0)
	for _, result := range results {
		if result.Result == "failed" {
			names = append(names, result.TargetName)
		}
	}
	return names
}

func aggregateNginxResult(results []domain.NginxTargetResult, taskType string) string {
	if len(results) == 0 {
		return ""
	}
	changedLabel := "disabled"
	if taskType == "enable" {
		changedLabel = "restored"
	}
	changed, skipped, notFound, failed := 0, 0, 0, 0
	for _, result := range results {
		switch result.Result {
		case "failed", "rollback_failed", "rolled_back":
			failed++
		case "disabled", "restored":
			changed++
		case "not_found":
			notFound++
		default:
			skipped++
		}
	}
	switch {
	case failed > 0:
		return "failed"
	case changed == len(results):
		return changedLabel
	case notFound == len(results):
		return "not_found"
	case skipped == len(results):
		return "skipped"
	default:
		return "partial"
	}
}

func blockedNginxResults(targets []domain.NginxTarget, message string) []domain.NginxTargetResult {
	results := make([]domain.NginxTargetResult, 0, len(targets))
	for _, target := range targets {
		results = append(results, domain.NginxTargetResult{
			TargetID:   target.ID,
			TargetName: target.Name,
			Result:     "blocked",
			Message:    message,
		})
	}
	return results
}

func activeNginxTargetNames(results []domain.NginxTargetResult) string {
	names := make([]string, 0)
	for _, result := range results {
		switch result.Result {
		case "disabled", "failed", "rollback_failed":
			names = append(names, result.TargetName)
		}
	}
	return strings.Join(names, "、")
}

func appendMessage(existing, extra string) string {
	existing = strings.TrimSpace(existing)
	extra = strings.TrimSpace(extra)
	if existing == "" {
		return extra
	}
	if extra == "" {
		return existing
	}
	return existing + "；" + extra
}
