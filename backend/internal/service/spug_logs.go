// spug_logs.go 提供 Spug 发布申请日志的读取、终端文本归一化与截断。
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
		text := normalizeTerminalText(outputText(output.Data))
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

// normalizeTerminalText 将回车覆盖行折叠为最终显示内容，并保留 ANSI SGR 颜色码。
func normalizeTerminalText(input string) string {
	if input == "" {
		return ""
	}
	var output strings.Builder
	var line strings.Builder
	var activeSGR strings.Builder
	resetPending := false
	for index := 0; index < len(input); {
		switch input[index] {
		case 0x1b:
			index = consumeEscape(input, index, &line, &activeSGR, resetPending)
		case '\r':
			if index+1 < len(input) && input[index+1] == '\n' {
				output.WriteString(line.String())
				output.WriteByte('\n')
				line.Reset()
				resetPending = false
				index += 2
				continue
			}
			resetPending = true
			index++
		case '\n':
			output.WriteString(line.String())
			output.WriteByte('\n')
			line.Reset()
			resetPending = false
			index++
		case '\b':
			index++
		default:
			if input[index] == '\t' || (input[index] >= 0x20 && input[index] != 0x7f) {
				if resetPending {
					line.Reset()
					if activeSGR.Len() > 0 {
						line.WriteString(activeSGR.String())
					}
					resetPending = false
				}
				line.WriteByte(input[index])
			}
			index++
		}
	}
	if line.Len() > 0 {
		output.WriteString(line.String())
	}
	return output.String()
}

func consumeEscape(
	input string,
	start int,
	line *strings.Builder,
	activeSGR *strings.Builder,
	resetPending bool,
) int {
	if start+1 >= len(input) {
		return start + 1
	}
	switch input[start+1] {
	case '[':
		end := start + 2
		for end < len(input) && (input[end] < 0x40 || input[end] > 0x7e) {
			end++
		}
		if end >= len(input) {
			return len(input)
		}
		if input[end] == 'm' {
			sequence := input[start : end+1]
			updateActiveSGR(activeSGR, sequence)
			if !resetPending {
				line.WriteString(sequence)
			}
		}
		return end + 1
	case ']':
		end := start + 2
		for end < len(input) {
			if input[end] == 0x07 {
				return end + 1
			}
			if input[end] == 0x1b && end+1 < len(input) && input[end+1] == '\\' {
				return end + 2
			}
			end++
		}
		return len(input)
	default:
		return start + 2
	}
}

func updateActiveSGR(active *strings.Builder, sequence string) {
	params := strings.TrimSuffix(strings.TrimPrefix(sequence, "\x1b["), "m")
	if params == "" {
		active.Reset()
		return
	}
	if sgrHasReset(params) {
		active.Reset()
		if sgrOnlyReset(params) {
			return
		}
	}
	if strings.Contains(active.String(), sequence) {
		return
	}
	active.WriteString(sequence)
}

func sgrHasReset(params string) bool {
	for _, part := range strings.Split(params, ";") {
		if part == "" {
			return true
		}
		value, err := strconv.Atoi(part)
		if err == nil && value == 0 {
			return true
		}
	}
	return false
}

func sgrOnlyReset(params string) bool {
	for _, part := range strings.Split(params, ";") {
		if part == "" {
			continue
		}
		value, err := strconv.Atoi(part)
		if err != nil || value != 0 {
			return false
		}
	}
	return true
}
