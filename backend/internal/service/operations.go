package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/repository"
)

// ToggleRequest 是批量上下线请求。
type ToggleRequest struct {
	Action         string           `json:"action"`
	Instances      []nacos.Instance `json:"instances"`
	NginxTargetID  *int64           `json:"nginxTargetId"`
	NginxTargetIDs []int64          `json:"nginxTargetIds"`
	ForceNginx     bool             `json:"forceNginx"`
	Note           string           `json:"note"`
}

// NginxTaskResult 是 Agent 执行 nginx 任务后的结构化结果。
type NginxTaskResult struct {
	Changed         bool                  `json:"changed"`
	AlreadyDisabled bool                  `json:"alreadyDisabled"`
	AlreadyEnabled  bool                  `json:"alreadyEnabled"`
	NotFound        bool                  `json:"notFound"`
	BackupFile      string                `json:"backupFile"`
	Matched         []domain.NginxMatched `json:"matched"`
	Message         string                `json:"message"`
}

// OperationService 负责批次创建与逐实例编排。
type OperationService struct {
	store              *repository.Store
	agents             *AgentService
	events             *EventHub
	backupKeep         int
	offlineVerifyDelay time.Duration
	onlineVerifyDelay  time.Duration
	nginxCall          func(target domain.NginxTarget, taskType, address string, operationID int64) domain.NginxTargetResult
}

// NewOperationService 创建编排服务。
func NewOperationService(store *repository.Store, agents *AgentService, events *EventHub, backupKeep int, offlineVerifyDelay, onlineVerifyDelay time.Duration) *OperationService {
	return &OperationService{
		store:              store,
		agents:             agents,
		events:             events,
		backupKeep:         backupKeep,
		offlineVerifyDelay: offlineVerifyDelay,
		onlineVerifyDelay:  onlineVerifyDelay,
	}
}

// Start 创建批次并异步执行。
func (s *OperationService) Start(env domain.Environment, request ToggleRequest, sourceIP string) (int64, error) {
	action := strings.ToLower(strings.TrimSpace(request.Action))
	if action != "online" && action != "offline" {
		return 0, errors.New("操作类型必须是 online 或 offline")
	}
	if len(request.Instances) == 0 {
		return 0, errors.New("请选择至少一个实例")
	}
	for _, instance := range request.Instances {
		if strings.TrimSpace(instance.ServiceName) == "" || strings.TrimSpace(instance.IP) == "" || instance.Port <= 0 {
			return 0, errors.New("实例参数不完整")
		}
	}
	running, err := s.store.HasRunningOperation(env.ID)
	if err != nil {
		return 0, err
	}
	if running {
		return 0, errors.New("该环境还有运行中的批次，请等待完成")
	}

	ids := domain.NormalizeNginxTargetIDs(request.NginxTargetIDs, request.NginxTargetID)
	targets, err := s.loadNginxTargets(ids)
	if err != nil {
		return 0, err
	}

	refs := nginxTargetRefs(targets)
	var primary *int64
	if len(refs) > 0 {
		id := refs[0].ID
		primary = &id
	}
	operationID, err := s.store.CreateOperation(domain.Operation{
		EnvID:         env.ID,
		Action:        action,
		NginxTargetID: primary,
		NginxTargets:  refs,
		SourceIP:      sourceIP,
		Note:          request.Note,
		Total:         len(request.Instances),
	})
	if err != nil {
		return 0, err
	}
	go s.run(operationID, env, action, request.Instances, targets, request.ForceNginx, sourceIP, request.Note)
	return operationID, nil
}

func (s *OperationService) run(operationID int64, env domain.Environment, action string, instances []nacos.Instance, nginxTargets []domain.NginxTarget, forceNginx bool, sourceIP string, note string) {
	client := nacos.New(env, 30*time.Second)

	s.publish(operationID, "operation_started", map[string]any{
		"operationId": operationID, "total": len(instances), "status": "running",
	})

	success, skipped, failed := 0, 0, 0
	verifySummary := VerifySummary{}
	if action == "offline" {
		success, skipped, failed, verifySummary = s.runOffline(operationID, client, instances, nginxTargets, forceNginx)
	} else {
		success, skipped, failed, verifySummary = s.runOnline(operationID, client, instances, nginxTargets, forceNginx)
	}

	status := "success"
	if failed > 0 && success == 0 {
		status = "failed"
	} else if failed > 0 {
		status = "partial"
	}
	message := fmt.Sprintf("成功 %d，跳过 %d，失败 %d，共 %d 个", success, skipped, failed, len(instances))
	_ = s.store.FinishOperation(operationID, success, skipped, failed, status, message)
	actionLabel := "批量上线"
	if action == "offline" {
		actionLabel = "批量下线"
	}
	auditDetail := fmt.Sprintf("%s：%s；批次 ID：%d", actionLabel, message, operationID)
	if verifySummary.Message != "" {
		auditDetail += "；复核：" + verifySummary.Message
	}
	if target := nginxTargetNames(nginxTargets); target != "" {
		auditDetail += "；nginx 目标：" + target
	} else {
		auditDetail += "；未联动 nginx"
	}
	if trimmedNote := strings.TrimSpace(note); trimmedNote != "" {
		auditDetail += "；备注：" + trimmedNote
	}
	auditResult := AuditResultSuccess
	if failed > 0 {
		auditResult = AuditResultFailure
	}
	if err := s.store.AddAudit(domain.AuditLog{
		Module: AuditModuleInstances, IP: sourceIP, Action: actionLabel,
		Target: env.Name, Detail: auditDetail, Result: auditResult, OperationID: operationID,
	}); err != nil {
		log.Printf("write operation audit failed: %v", err)
	}
	s.publish(operationID, "operation_finished", map[string]any{
		"operationId": operationID, "status": status, "message": message,
		"success": success, "skipped": skipped, "failed": failed, "total": len(instances),
		"verifyStatus": verifySummary.Status, "verifyMessage": verifySummary.Message,
	})
}

// onlinePending 记录等待复核的上线实例。
type onlinePending struct {
	item     domain.OperationItem
	instance nacos.Instance
	started  time.Time
}

// itemKey 返回待复核实例的匹配键。
func (p onlinePending) itemKey() string {
	return verifyItemKey(p.instance.ServiceName, p.instance.IP, p.instance.Port, p.instance.Cluster)
}

// newOperationItem 构造批次实例明细。
func newOperationItem(operationID int64, instance nacos.Instance) domain.OperationItem {
	return domain.OperationItem{
		OperationID: operationID,
		ServiceName: instance.ServiceName,
		IP:          instance.IP,
		Port:        instance.Port,
		Cluster:     instance.Cluster,
		PrevEnabled: instance.Enabled,
	}
}

// runOffline 执行下线批次，等待后复核实例离线状态。
func (s *OperationService) runOffline(operationID int64, client *nacos.Client, instances []nacos.Instance, nginxTargets []domain.NginxTarget, forceNginx bool) (int, int, int, VerifySummary) {
	success, skipped, failed := 0, 0, 0
	targets := make([]VerifyTarget, 0, len(instances))
	for _, instance := range instances {
		started := time.Now()
		item := newOperationItem(operationID, instance)
		if !instance.Enabled {
			if forceNginx && len(nginxTargets) > 0 {
				address := fmt.Sprintf("%s:%d", instance.IP, instance.Port)
				results, err := s.disableNginxTargets(nginxTargets, address, operationID)
				item.NginxResults = results
				item.NginxResult = aggregateNginxResult(results, "disable")
				if err != nil {
					item.Result = "failed"
					item.Message = "实例已下线，nginx 同步失败: " + err.Error()
					failed++
				} else {
					item.Result = "success"
					item.Message = "实例已下线，nginx 已同步"
					success++
				}
				item.DurationMS = time.Since(started).Milliseconds()
				s.finishItem(operationID, item, success, skipped, failed, len(instances))
				continue
			}
			item.Result = "skipped"
			item.Message = "实例已处于目标状态"
			skipped++
			item.DurationMS = time.Since(started).Milliseconds()
			s.finishItem(operationID, item, success, skipped, failed, len(instances))
			continue
		}
		result, nginxResults, message := s.executeOffline(client, instance, nginxTargets, operationID)
		item.Result = result
		item.NginxResults = nginxResults
		item.NginxResult = aggregateNginxResult(nginxResults, "disable")
		item.Message = message
		item.DurationMS = time.Since(started).Milliseconds()
		switch result {
		case "success":
			success++
		case "skipped":
			skipped++
		default:
			failed++
		}
		itemID := s.finishItem(operationID, item, success, skipped, failed, len(instances))
		if result == "success" {
			targets = append(targets, VerifyTarget{
				ItemID: itemID, ServiceName: instance.ServiceName, IP: instance.IP, Port: instance.Port, Cluster: instance.Cluster,
			})
		}
	}
	summary := s.waitAndVerify(operationID, "offline", client, targets, s.offlineVerifyDelay, "没有成功下线的实例，跳过复核")
	for _, item := range summary.Items {
		if err := s.store.UpdateOperationItemVerify(item.ItemID, item.Result, item.Message); err != nil {
			log.Printf("update operation item verify failed: %v", err)
		}
	}
	if summary.Status != "skipped" {
		s.publish(operationID, "operation_verified", summary)
	}
	return success, skipped, failed, summary
}

// runOnline 执行上线批次，复核实例在线后再恢复 nginx。
func (s *OperationService) runOnline(operationID int64, client *nacos.Client, instances []nacos.Instance, nginxTargets []domain.NginxTarget, forceNginx bool) (int, int, int, VerifySummary) {
	success, skipped, failed := 0, 0, 0
	pending := make([]onlinePending, 0, len(instances))
	for _, instance := range instances {
		started := time.Now()
		item := newOperationItem(operationID, instance)
		if instance.Enabled {
			if forceNginx && len(nginxTargets) > 0 {
				address := fmt.Sprintf("%s:%d", instance.IP, instance.Port)
				results, err := s.enableNginxTargets(nginxTargets, address, operationID)
				item.NginxResults = results
				item.NginxResult = aggregateNginxResult(results, "enable")
				if err != nil {
					item.Result = "failed"
					item.Message = "实例已在线，nginx 同步失败: " + err.Error()
					failed++
				} else {
					item.Result = "success"
					item.Message = "实例已在线，nginx 已同步"
					success++
				}
				item.DurationMS = time.Since(started).Milliseconds()
				s.finishItem(operationID, item, success, skipped, failed, len(instances))
				continue
			}
			item.Result = "skipped"
			item.Message = "实例已处于目标状态"
			skipped++
			item.DurationMS = time.Since(started).Milliseconds()
			s.finishItem(operationID, item, success, skipped, failed, len(instances))
			continue
		}
		if err := client.Toggle(context.Background(), instance, true); err != nil {
			item.Result = "failed"
			item.Message = "Nacos 上线失败: " + err.Error()
			failed++
			item.DurationMS = time.Since(started).Milliseconds()
			s.finishItem(operationID, item, success, skipped, failed, len(instances))
			continue
		}
		pending = append(pending, onlinePending{item: item, instance: instance, started: started})
	}

	targets := make([]VerifyTarget, 0, len(pending))
	for _, entry := range pending {
		targets = append(targets, VerifyTarget{
			ServiceName: entry.instance.ServiceName, IP: entry.instance.IP,
			Port: entry.instance.Port, Cluster: entry.instance.Cluster,
		})
	}
	summary := s.waitAndVerify(operationID, "online", client, targets, s.onlineVerifyDelay, "没有成功上线的实例，跳过复核")
	if len(pending) == 0 {
		return success, skipped, failed, summary
	}

	verified := make(map[string]*VerifyItemResult, len(summary.Items))
	for index := range summary.Items {
		verified[summary.Items[index].key()] = &summary.Items[index]
	}
	for _, entry := range pending {
		item := entry.item
		verify := verified[entry.itemKey()]
		if verify == nil {
			verify = &VerifyItemResult{Result: "error", Message: "复核结果缺失"}
		}
		item.VerifyResult = verify.Result
		item.VerifyMessage = verify.Message
		address := fmt.Sprintf("%s:%d", entry.instance.IP, entry.instance.Port)
		switch {
		case verify.Result != "confirmed":
			item.Result = "failed"
			if len(nginxTargets) > 0 {
				item.NginxResults = blockedNginxResults(nginxTargets, verify.Message)
				item.NginxResult = "blocked"
				item.Message = "复核未确认实例在线，未恢复 nginx: " + verify.Message
			} else {
				item.Message = "复核未确认实例在线: " + verify.Message
			}
			failed++
		case len(nginxTargets) > 0:
			results, err := s.enableNginxTargets(nginxTargets, address, operationID)
			item.NginxResults = results
			item.NginxResult = aggregateNginxResult(results, "enable")
			if err != nil {
				item.Result = "failed"
				item.Message = "实例已上线且复核通过，nginx 恢复失败: " + err.Error()
				failed++
				break
			}
			item.Result = "success"
			item.Message = "上线成功"
			success++
		default:
			item.Result = "success"
			item.Message = "上线成功"
			success++
		}
		item.DurationMS = time.Since(entry.started).Milliseconds()
		itemID := s.finishItem(operationID, item, success, skipped, failed, len(instances))
		verify.ItemID = itemID
	}
	s.publish(operationID, "operation_verified", summary)
	return success, skipped, failed, summary
}

// waitAndVerify 等待配置时长后复核实例状态。
func (s *OperationService) waitAndVerify(operationID int64, action string, client *nacos.Client, targets []VerifyTarget, delay time.Duration, emptyMessage string) VerifySummary {
	if len(targets) == 0 {
		if err := s.store.SkipOperationVerify(operationID, emptyMessage); err != nil {
			log.Printf("skip operation verify failed: %v", err)
		}
		return VerifySummary{Status: "skipped", Message: emptyMessage}
	}
	if err := s.store.MarkOperationVerifying(operationID, repository.Now()); err != nil {
		log.Printf("mark operation verifying failed: %v", err)
	}
	delaySec := int(delay / time.Second)
	s.publish(operationID, "operation_verifying", map[string]any{
		"action": action, "delaySec": delaySec, "remainingSec": delaySec, "total": len(targets),
	})
	if delay > 0 {
		time.Sleep(delay)
	}
	summary := s.verifyTargets(context.Background(), client, targets, action == "online")
	if err := s.store.FinishOperationVerify(operationID, summary.Status, summary.Message); err != nil {
		log.Printf("finish operation verify failed: %v", err)
	}
	return summary
}

// executeOffline 先注释全部 nginx 目标，再调用 Nacos 下线。
func (s *OperationService) executeOffline(client *nacos.Client, instance nacos.Instance, nginxTargets []domain.NginxTarget, operationID int64) (string, []domain.NginxTargetResult, string) {
	address := fmt.Sprintf("%s:%d", instance.IP, instance.Port)
	var nginxResults []domain.NginxTargetResult
	if len(nginxTargets) > 0 {
		results, err := s.disableNginxTargets(nginxTargets, address, operationID)
		nginxResults = results
		if err != nil {
			return "failed", nginxResults, "nginx 处理失败，未执行下线: " + err.Error()
		}
	}
	if err := client.Toggle(context.Background(), instance, false); err != nil {
		restored, restoreFailures := s.restoreDisabledNginxTargets(nginxTargets, nginxResults, address, operationID)
		message := "Nacos 下线失败: " + err.Error()
		switch {
		case len(restoreFailures) > 0:
			message += "；Nacos 下线失败且 nginx 恢复失败，请立即人工检查：" + strings.Join(restoreFailures, "、")
		case restored > 0:
			message += "；Nacos 下线失败，已恢复 nginx"
		}
		return "failed", nginxResults, message
	}
	return "success", nginxResults, "下线成功"
}

// restoreDisabledNginxTargets 在 Nacos 下线失败时恢复本次已注释的目标。
func (s *OperationService) restoreDisabledNginxTargets(targets []domain.NginxTarget, results []domain.NginxTargetResult, address string, operationID int64) (int, []string) {
	changed := make([]domain.NginxTarget, 0, len(results))
	for _, result := range results {
		if result.Result != "disabled" {
			continue
		}
		if target := findNginxTarget(targets, result.TargetID); target != nil {
			changed = append(changed, *target)
		}
	}
	if len(changed) == 0 {
		return 0, nil
	}
	restoreResults, _ := s.enableNginxTargets(changed, address, operationID)
	restored := 0
	failures := make([]string, 0)
	for _, restore := range restoreResults {
		index := findNginxResultIndex(results, restore.TargetID)
		if index < 0 {
			continue
		}
		if restore.Result == "restored" || restore.Result == "skipped" {
			results[index].Result = "rolled_back"
			results[index].Message = appendMessage(results[index].Message, "Nacos 下线失败，已恢复")
			restored++
			continue
		}
		results[index].Result = "rollback_failed"
		results[index].Message = appendMessage(results[index].Message, "恢复失败: "+restore.Message)
		failures = append(failures, results[index].TargetName)
	}
	return restored, failures
}

func findNginxResultIndex(results []domain.NginxTargetResult, targetID int64) int {
	for index := range results {
		if results[index].TargetID == targetID {
			return index
		}
	}
	return -1
}

func (s *OperationService) callNginx(target *domain.NginxTarget, taskType, address string, operationID int64) (NginxTaskResult, error) {
	payload := map[string]any{
		"confPath":   target.ConfPath,
		"address":    address,
		"backupKeep": s.backupKeep,
	}
	raw, err := s.agents.CallTask(context.Background(), target.AgentID, taskType, payload, "")
	if err != nil {
		return NginxTaskResult{}, err
	}
	var result NginxTaskResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return NginxTaskResult{}, fmt.Errorf("解析 Agent 结果失败: %w", err)
	}
	if result.Changed {
		state := "disabled"
		if taskType == "enable" {
			state = "restored"
			_ = s.store.RestoreNginxChangeByAddress(target.ID, address)
		}
		for _, matched := range result.Matched {
			change := domain.NginxChange{
				TargetID:    target.ID,
				OperationID: &operationID,
				Address:     address,
				Kind:        matched.Kind,
				LineStart:   matched.LineStart,
				LineEnd:     matched.LineEnd,
				BackupFile:  result.BackupFile,
				State:       state,
			}
			_ = s.store.AddNginxChange(change)
		}
	}
	return result, nil
}

// finishItem 保存并推送单实例结果，返回明细 ID。
func (s *OperationService) finishItem(operationID int64, item domain.OperationItem, success, skipped, failed, total int) int64 {
	var itemID int64
	if id, err := s.store.AddOperationItem(item); err == nil {
		item.ID = id
		itemID = id
	}
	s.publish(operationID, "item_finished", map[string]any{
		"operationId": operationID, "item": item, "success": success, "skipped": skipped,
		"failed": failed, "total": total,
	})
	return itemID
}

func (s *OperationService) publish(operationID int64, eventType string, data any) {
	s.events.Publish(operationID, Event{Type: eventType, Data: data})
}
