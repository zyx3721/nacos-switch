// spug_logs.go 提供 Spug 发布申请日志的读取与截断。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"nacos-switch-backend/internal/repository"
)

const (
	spugLogOutputLimit = 512 * 1024
	spugLogTotalLimit  = 2 * 1024 * 1024
)

// SpugReleaseLogItem 是单台主机或构建步骤的日志。
type SpugReleaseLogItem struct {
	Key       string `json:"key"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Step      int    `json:"step"`
	Data      string `json:"data"`
	Truncated bool   `json:"truncated"`
}

// SpugReleaseLogs 是发布申请日志查询结果。
type SpugReleaseLogs struct {
	RequestID      int64                `json:"requestId"`
	Status         string               `json:"status"`
	StatusLabel    string               `json:"statusLabel"`
	Outputs        []SpugReleaseLogItem `json:"outputs"`
	Truncated      bool                 `json:"truncated"`
	Full           bool                 `json:"full"`
	PollInterval   int                  `json:"pollIntervalSec"`
	DeadlineAt     string               `json:"deadlineAt"`
	ReleaseStatus  string               `json:"releaseStatus"`
	RestoreStatus  string               `json:"restoreStatus"`
	UpdatedAt      string               `json:"updatedAt"`
	StatusTerminal bool                 `json:"statusTerminal"`
}

// ReleaseLogs 查询 Spug 发布申请的实时日志与监控状态。
func (s *SpugService) ReleaseLogs(ctx context.Context, requestID int64, full bool) (SpugReleaseLogs, error) {
	request, err := s.Request(ctx, requestID)
	if err != nil {
		return SpugReleaseLogs{}, err
	}
	result := SpugReleaseLogs{
		RequestID:    requestID,
		Status:       strings.TrimSpace(request.Status),
		StatusLabel:  SpugStatusLabel(request.Status),
		Outputs:      make([]SpugReleaseLogItem, 0, len(request.Outputs)),
		PollInterval: 3,
		Full:         full,
		UpdatedAt:    repository.Now(),
	}
	if result.StatusLabel == "未知状态" && strings.TrimSpace(request.StatusAlias) != "" {
		result.StatusLabel = strings.TrimSpace(request.StatusAlias)
	}
	result.StatusTerminal = spugStatusState(result.Status) != "monitoring"
	if monitor, err := s.store.GetSpugReleaseMonitorByRequest(requestID); err == nil {
		result.ReleaseStatus = monitor.ReleaseStatus
		result.RestoreStatus = monitor.RestoreStatus
		result.DeadlineAt = monitor.DeadlineAt
		if monitor.PollInterval > 0 {
			result.PollInterval = monitor.PollInterval
		}
	}
	keys := make([]string, 0, len(request.Outputs))
	for key := range request.Outputs {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return outputLess(keys[i], keys[j]) })
	remaining := spugLogTotalLimit
	for _, key := range keys {
		output := request.Outputs[key]
		text := outputText(output.Data)
		truncated := false
		if !full {
			if len(text) > spugLogOutputLimit {
				text = text[:spugLogOutputLimit]
				truncated = true
			}
			if len(text) > remaining {
				text = text[:remaining]
				truncated = true
				result.Truncated = true
			}
			remaining -= len(text)
			if remaining < 0 {
				remaining = 0
			}
			if truncated {
				text += "\n...（日志已截断）"
				result.Truncated = true
			}
		}
		result.Outputs = append(result.Outputs, SpugReleaseLogItem{
			Key:       key,
			ID:        outputID(output.ID),
			Title:     strings.TrimSpace(output.Title),
			Status:    strings.TrimSpace(output.Status),
			Step:      output.Step,
			Data:      strings.ToValidUTF8(text, "?"),
			Truncated: truncated,
		})
	}
	return result, nil
}

func outputText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	return string(raw)
}

func outputID(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return strconv.FormatInt(int64(typed), 10)
	case json.Number:
		return typed.String()
	default:
		return fmt.Sprint(typed)
	}
}

func outputLess(left, right string) bool {
	if left == "local" {
		return right != "local"
	}
	if right == "local" {
		return false
	}
	leftIndex, leftErr := strconv.Atoi(left)
	rightIndex, rightErr := strconv.Atoi(right)
	if leftErr == nil && rightErr == nil {
		return leftIndex < rightIndex
	}
	if leftErr == nil {
		return true
	}
	if rightErr == nil {
		return false
	}
	return left < right
}
