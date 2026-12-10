package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
)

// VerifyTarget 是待日志检查的实例目标。
type VerifyTarget struct {
	ItemID      int64
	ServiceName string
	IP          string
	Port        int
	Cluster     string
}

// VerifyItemResult 是单个实例的日志检查结果。
type VerifyItemResult struct {
	ItemID      int64  `json:"itemId"`
	ServiceName string `json:"serviceName"`
	IP          string `json:"ip"`
	Port        int    `json:"port"`
	Cluster     string `json:"cluster"`
	Result      string `json:"result"`
	Message     string `json:"message"`
	Round       int    `json:"round"`
	Path        string `json:"path"`
}

// VerifySummary 是批次日志检查汇总。
type VerifySummary struct {
	Status  string             `json:"status"`
	Message string             `json:"message"`
	Items   []VerifyItemResult `json:"items"`
}

type logCheckPayload struct {
	KnownServices []string       `json:"knownServices"`
	Items         []logCheckItem `json:"items"`
}

type logCheckItem struct {
	ServiceName string `json:"serviceName"`
	WindowSec   int    `json:"windowSec"`
}

type logCheckResponse struct {
	Items []logCheckItemResult `json:"items"`
}

type logCheckItemResult struct {
	ServiceName string `json:"serviceName"`
	Path        string `json:"path"`
	Exists      bool   `json:"exists"`
	Readable    bool   `json:"readable"`
	Active      bool   `json:"active"`
	MtimeUnix   int64  `json:"mtimeUnix"`
	NowUnix     int64  `json:"nowUnix"`
	Error       string `json:"error"`
}

// verifyItemKey 生成实例检查结果的匹配键。
func verifyItemKey(serviceName, ip string, port int, cluster string) string {
	return fmt.Sprintf("%s|%s|%d|%s", serviceName, ip, port, cluster)
}

// key 返回检查目标的匹配键。
func (t VerifyTarget) key() string {
	return verifyItemKey(t.ServiceName, t.IP, t.Port, t.Cluster)
}

// key 返回检查结果的匹配键。
func (r VerifyItemResult) key() string {
	return verifyItemKey(r.ServiceName, r.IP, r.Port, r.Cluster)
}

// waitAndCheckLogs 按环境配置执行下线缓冲与多轮日志检查。
func (s *OperationService) waitAndCheckLogs(operationID int64, action string, env domain.Environment, targets []VerifyTarget) VerifySummary {
	if len(targets) == 0 {
		message := "没有需要检查日志的实例"
		if err := s.store.SkipOperationVerify(operationID, message); err != nil {
			log.Printf("skip operation verify failed: %v", err)
		}
		return VerifySummary{Status: "skipped", Message: message}
	}
	intervalSec := env.OnlineVerifyIntervalSec
	maxAttempts := env.OnlineVerifyMaxAttempts
	bufferSec := 0
	multiplier := 2
	if action == "offline" {
		intervalSec = env.OfflineVerifyIntervalSec
		maxAttempts = env.OfflineVerifyMaxAttempts
		bufferSec = env.OfflineVerifyBufferSec
		multiplier = env.OfflineVerifyMultiplier
		if bufferSec < 0 {
			bufferSec = 0
		}
	}
	if intervalSec <= 0 {
		intervalSec = 5
	}
	if maxAttempts <= 0 {
		maxAttempts = 4
	}
	totalAttempts := maxAttempts
	if action == "offline" {
		totalAttempts = totalAttemptsFor(maxAttempts, multiplier)
	}
	phase := "check"
	if action == "offline" && bufferSec > 0 {
		phase = "buffer"
	}
	deadline := time.Now().Add(time.Duration(bufferSec) * time.Second)
	if err := s.store.MarkOperationVerifying(operationID, repository.Now(), bufferSec, intervalSec, maxAttempts, totalAttempts, phase, deadline.UTC().Format(time.RFC3339)); err != nil {
		log.Printf("mark operation verifying failed: %v", err)
	}
	if phase == "buffer" {
		s.publish(operationID, "operation_verifying", map[string]any{
			"action": action, "phase": "buffer", "round": 0, "maxAttempts": maxAttempts,
			"intervalSec": intervalSec, "bufferSec": bufferSec, "remainingSec": bufferSec, "total": len(targets),
		})
		time.Sleep(time.Duration(bufferSec) * time.Second)
	}

	pending := append([]VerifyTarget{}, targets...)
	resultByKey := make(map[string]VerifyItemResult, len(targets))
	consecutiveSilent := make(map[string]int, len(targets))
	for round := 1; round <= totalAttempts && len(pending) > 0; round++ {
		roundDeadline := time.Now().Add(time.Duration(intervalSec) * time.Second)
		if err := s.store.UpdateOperationVerifyStage(operationID, "check", round, roundDeadline.UTC().Format(time.RFC3339)); err != nil {
			log.Printf("update operation verify stage failed: %v", err)
		}
		s.publish(operationID, "operation_verifying", map[string]any{
			"action": action, "phase": "check", "round": round, "maxAttempts": maxAttempts,
			"totalAttempts": totalAttempts, "intervalSec": intervalSec, "bufferSec": bufferSec,
			"remainingSec": intervalSec, "total": len(pending),
		})
		time.Sleep(time.Duration(intervalSec) * time.Second)
		roundResults := s.checkLogTargets(action, pending, targets, intervalSec, round)
		next := make([]VerifyTarget, 0, len(pending))
		for index := range roundResults {
			item := roundResults[index]
			if action == "offline" {
				key := item.key()
				consecutiveSilent[key], item.Result = advanceSilence(consecutiveSilent[key], item.Result, maxAttempts)
				switch item.Result {
				case "confirmed":
					item.Message = fmt.Sprintf("连续 %d 轮日志无新写入", maxAttempts)
				case "silent_pending":
					item.Message = fmt.Sprintf("连续静默 %d/%d 轮", consecutiveSilent[key], maxAttempts)
				}
				roundResults[index] = item
			}
			resultByKey[item.key()] = item
			if !isTerminalVerifyResult(item.Result) {
				next = append(next, VerifyTarget{
					ItemID: item.ItemID, ServiceName: item.ServiceName, IP: item.IP, Port: item.Port, Cluster: item.Cluster,
				})
			}
		}
		pending = next
		s.publish(operationID, "operation_verify_round", map[string]any{
			"action": action, "round": round, "maxAttempts": maxAttempts,
			"totalAttempts": totalAttempts, "passed": len(targets) - len(pending),
			"total": len(targets), "items": roundResults,
		})
	}

	items := make([]VerifyItemResult, 0, len(targets))
	for _, target := range targets {
		key := target.key()
		if item, ok := resultByKey[key]; ok {
			if action == "offline" && item.Result == "silent_pending" {
				item.Result = "insufficient_silence"
				item.Message = fmt.Sprintf("连续静默 %d/%d 轮，未达到要求", consecutiveSilent[key], maxAttempts)
			}
			items = append(items, item)
			continue
		}
		items = append(items, VerifyItemResult{
			ItemID: target.ItemID, ServiceName: target.ServiceName, IP: target.IP, Port: target.Port, Cluster: target.Cluster,
			Result: "error", Message: "未执行日志检查", Round: maxAttempts,
		})
	}
	summary := summarizeLogCheck(action, items)
	if err := s.store.FinishOperationVerify(operationID, summary.Status, summary.Message); err != nil {
		log.Printf("finish operation verify failed: %v", err)
	}
	return summary
}

// checkLogTargets 按 Agent 分组并行执行一轮日志检查。
func (s *OperationService) checkLogTargets(action string, targets, known []VerifyTarget, windowSec, round int) []VerifyItemResult {
	agentByKey := make(map[string]int64, len(known))
	knownByAgent := make(map[int64][]string, len(known))
	for _, target := range known {
		agent, err := s.agents.FindServiceAgentByIP(target.IP)
		if err != nil {
			continue
		}
		agentByKey[target.key()] = agent.ID
		knownByAgent[agent.ID] = append(knownByAgent[agent.ID], target.ServiceName)
	}
	grouped := make(map[int64][]VerifyTarget)
	for _, target := range targets {
		agentID, ok := agentByKey[target.key()]
		if !ok {
			continue
		}
		grouped[agentID] = append(grouped[agentID], target)
	}
	resultByKey := make(map[string]VerifyItemResult, len(targets))
	var mutex sync.Mutex
	var wait sync.WaitGroup
	semaphore := make(chan struct{}, 8)
	for agentID, agentTargets := range grouped {
		wait.Add(1)
		go func(agentID int64, items []VerifyTarget) {
			defer wait.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			agentResults := s.checkAgentLogs(agentID, action, items, knownByAgent[agentID], windowSec, round)
			mutex.Lock()
			for _, item := range agentResults {
				resultByKey[item.key()] = item
			}
			mutex.Unlock()
		}(agentID, agentTargets)
	}
	wait.Wait()

	results := make([]VerifyItemResult, 0, len(targets))
	for _, target := range targets {
		if item, ok := resultByKey[target.key()]; ok {
			results = append(results, item)
			continue
		}
		result := VerifyItemResult{
			ItemID: target.ItemID, ServiceName: target.ServiceName, IP: target.IP, Port: target.Port, Cluster: target.Cluster,
			Result: "no_agent", Message: "未找到对应实例 IP 的 service Agent", Round: round,
		}
		if _, ok := agentByKey[target.key()]; ok {
			result.Result = "error"
			result.Message = "Agent 未返回日志检查结果"
		}
		results = append(results, result)
	}
	return results
}

// checkAgentLogs 向单个 Agent 下发批量日志检查。
func (s *OperationService) checkAgentLogs(agentID int64, action string, targets []VerifyTarget, knownServices []string, windowSec, round int) []VerifyItemResult {
	items := make([]logCheckItem, 0, len(targets))
	for _, target := range targets {
		items = append(items, logCheckItem{ServiceName: target.ServiceName, WindowSec: windowSec})
	}
	payload := logCheckPayload{KnownServices: knownServices, Items: items}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := s.agents.CallTaskWithTimeout(ctx, agentID, "log_check", payload, "", 10*time.Second)
	if err != nil {
		return logCheckErrorResults(targets, round, "日志检查失败: "+err.Error())
	}
	var response logCheckResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return logCheckErrorResults(targets, round, "解析日志检查结果失败: "+err.Error())
	}
	byService := make(map[string]logCheckItemResult, len(response.Items))
	for _, item := range response.Items {
		byService[item.ServiceName] = item
	}
	results := make([]VerifyItemResult, 0, len(targets))
	for _, target := range targets {
		item, ok := byService[target.ServiceName]
		if !ok {
			results = append(results, VerifyItemResult{
				ItemID: target.ItemID, ServiceName: target.ServiceName, IP: target.IP, Port: target.Port, Cluster: target.Cluster,
				Result: "error", Message: "Agent 未返回该服务的日志检查结果", Round: round,
			})
			continue
		}
		result, message := classifyLogCheck(action, item)
		results = append(results, VerifyItemResult{
			ItemID: target.ItemID, ServiceName: target.ServiceName, IP: target.IP, Port: target.Port, Cluster: target.Cluster,
			Result: result, Message: message, Round: round, Path: item.Path,
		})
	}
	return results
}

func logCheckErrorResults(targets []VerifyTarget, round int, message string) []VerifyItemResult {
	results := make([]VerifyItemResult, 0, len(targets))
	for _, target := range targets {
		results = append(results, VerifyItemResult{
			ItemID: target.ItemID, ServiceName: target.ServiceName, IP: target.IP, Port: target.Port, Cluster: target.Cluster,
			Result: "error", Message: message, Round: round,
		})
	}
	return results
}

// isTerminalVerifyResult 判断日志检查结果是否结束该实例的后续轮次。
func isTerminalVerifyResult(result string) bool {
	switch result {
	case "confirmed", "missing", "no_agent":
		return true
	default:
		return false
	}
}

// totalAttemptsFor 返回下线滚动静默检查的总轮数上限，倍数为连续静默轮数的倍数。
func totalAttemptsFor(maxAttempts, multiplier int) int {
	if maxAttempts <= 0 {
		return 1
	}
	if multiplier < 2 {
		multiplier = 2
	}
	total := maxAttempts * multiplier
	if total <= maxAttempts {
		return maxAttempts
	}
	return total
}

// advanceSilence 推进下线连续静默计数并返回本轮结果。
func advanceSilence(consecutive int, result string, maxAttempts int) (int, string) {
	if result != "silent" {
		return 0, result
	}
	consecutive++
	if consecutive >= maxAttempts {
		return consecutive, "confirmed"
	}
	return consecutive, "silent_pending"
}

// classifyLogCheck 根据动作与日志活跃状态判定本轮结果。
func classifyLogCheck(action string, item logCheckItemResult) (string, string) {
	if !item.Exists {
		message := strings.TrimSpace(item.Error)
		if message == "" {
			message = "未找到日志文件"
		}
		return "missing", message
	}
	if strings.TrimSpace(item.Error) != "" {
		return "error", item.Error
	}
	if !item.Readable {
		return "error", "日志文件不可读"
	}
	if action == "online" {
		if item.Active {
			return "confirmed", "本轮窗口内日志有新写入"
		}
		return "no_write", "本轮窗口内日志无新写入"
	}
	if item.Active {
		return "still_writing", "本轮窗口内日志仍有新写入"
	}
	return "silent", "本轮窗口内日志无新写入"
}

// summarizeLogCheck 汇总日志检查结果。
func summarizeLogCheck(action string, items []VerifyItemResult) VerifySummary {
	if len(items) == 0 {
		return VerifySummary{Status: "skipped", Message: "没有需要检查日志的实例", Items: items}
	}
	confirmed, wrong, insufficient, missing, noAgent, failed := 0, 0, 0, 0, 0, 0
	for _, item := range items {
		switch item.Result {
		case "confirmed":
			confirmed++
		case "still_writing", "no_write":
			wrong++
		case "insufficient_silence":
			insufficient++
		case "missing":
			missing++
		case "no_agent":
			noAgent++
		default:
			failed++
		}
	}
	status := "partial"
	switch {
	case confirmed == len(items):
		status = "passed"
	case confirmed == 0:
		status = "failed"
	}
	message := fmt.Sprintf("日志检查完成：%d 个确认静默", confirmed)
	if action == "online" {
		message = fmt.Sprintf("日志检查完成：%d 个确认恢复写入", confirmed)
		if wrong > 0 {
			message += fmt.Sprintf("，%d 个无新写入", wrong)
		}
	} else if wrong > 0 {
		message += fmt.Sprintf("，%d 个仍有写入", wrong)
	}
	if insufficient > 0 {
		message += fmt.Sprintf("，%d 个静默轮数不足", insufficient)
	}
	if missing > 0 {
		message += fmt.Sprintf("，%d 个未找到日志", missing)
	}
	if noAgent > 0 {
		message += fmt.Sprintf("，%d 个未找到 Agent", noAgent)
	}
	if failed > 0 {
		message += fmt.Sprintf("，%d 个检查失败", failed)
	}
	return VerifySummary{Status: status, Message: message, Items: items}
}
