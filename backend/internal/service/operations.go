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
	Action        string           `json:"action"`
	Instances     []nacos.Instance `json:"instances"`
	NginxTargetID *int64           `json:"nginxTargetId"`
	Note          string           `json:"note"`
}

// NginxMatched 是 Agent 返回的单条变更目标。
type NginxMatched struct {
	Kind      string `json:"kind"`
	LineStart int    `json:"lineStart"`
	LineEnd   int    `json:"lineEnd"`
}

// NginxTaskResult 是 Agent 执行 nginx 任务后的结构化结果。
type NginxTaskResult struct {
	Changed         bool           `json:"changed"`
	AlreadyDisabled bool           `json:"alreadyDisabled"`
	AlreadyEnabled  bool           `json:"alreadyEnabled"`
	NotFound        bool           `json:"notFound"`
	BackupFile      string         `json:"backupFile"`
	Matched         []NginxMatched `json:"matched"`
	Message         string         `json:"message"`
}

// OperationService 负责批次创建与逐实例编排。
type OperationService struct {
	store       *repository.Store
	agents      *AgentService
	events      *EventHub
	backupKeep  int
	verifyDelay time.Duration
}

// NewOperationService 创建编排服务。
func NewOperationService(store *repository.Store, agents *AgentService, events *EventHub, backupKeep int, verifyDelay time.Duration) *OperationService {
	return &OperationService{
		store:       store,
		agents:      agents,
		events:      events,
		backupKeep:  backupKeep,
		verifyDelay: verifyDelay,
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

	var target *domain.NginxTarget
	if request.NginxTargetID != nil && *request.NginxTargetID > 0 {
		loaded, err := s.store.GetNginxTarget(*request.NginxTargetID)
		if err != nil {
			return 0, fmt.Errorf("读取 nginx 目标失败: %w", err)
		}
		if !loaded.Enabled {
			return 0, errors.New("nginx 目标已停用")
		}
		if !s.agents.hub.Online(loaded.AgentID) {
			return 0, errors.New("nginx 目标所属 Agent 不在线")
		}
		target = &loaded
	}

	operationID, err := s.store.CreateOperation(domain.Operation{
		EnvID:         env.ID,
		Action:        action,
		NginxTargetID: request.NginxTargetID,
		SourceIP:      sourceIP,
		Note:          request.Note,
		Total:         len(request.Instances),
	})
	if err != nil {
		return 0, err
	}
	go s.run(operationID, env, action, request.Instances, target, sourceIP, request.Note)
	return operationID, nil
}

func (s *OperationService) run(operationID int64, env domain.Environment, action string, instances []nacos.Instance, target *domain.NginxTarget, sourceIP string, note string) {
	client := nacos.New(env, 30*time.Second)
	enabled := action == "online"
	success, skipped, failed := 0, 0, 0
	verifyTargets := make([]VerifyTarget, 0, len(instances))

	s.publish(operationID, "operation_started", map[string]any{
		"operationId": operationID, "total": len(instances), "status": "running",
	})

	for _, instance := range instances {
		started := time.Now()
		item := domain.OperationItem{
			OperationID: operationID,
			ServiceName: instance.ServiceName,
			IP:          instance.IP,
			Port:        instance.Port,
			Cluster:     instance.Cluster,
			PrevEnabled: instance.Enabled,
		}

		if instance.Enabled == enabled {
			item.Result = "skipped"
			item.Message = "实例已处于目标状态"
			skipped++
			item.DurationMS = time.Since(started).Milliseconds()
			s.finishItem(operationID, item, success, skipped, failed, len(instances))
			continue
		}

		result, nginxResult, message := s.executeInstance(client, instance, enabled, target, operationID)
		item.Result = result
		item.NginxResult = nginxResult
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
			verifyTargets = append(verifyTargets, VerifyTarget{
				ItemID: itemID, ServiceName: instance.ServiceName, IP: instance.IP, Port: instance.Port, Cluster: instance.Cluster,
			})
		}
	}

	verifySummary := VerifySummary{}
	if action == "offline" {
		verifySummary = s.runVerify(operationID, client, verifyTargets)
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
	if target != nil {
		auditDetail += "；nginx 目标：" + target.Name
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

// runVerify 等待配置时长后复核下线实例。
func (s *OperationService) runVerify(operationID int64, client *nacos.Client, targets []VerifyTarget) VerifySummary {
	if len(targets) == 0 {
		message := "没有成功下线的实例，跳过复核"
		if err := s.store.SkipOperationVerify(operationID, message); err != nil {
			log.Printf("skip operation verify failed: %v", err)
		}
		return VerifySummary{Status: "skipped", Message: message}
	}
	if err := s.store.MarkOperationVerifying(operationID, repository.Now()); err != nil {
		log.Printf("mark operation verifying failed: %v", err)
	}
	delaySec := int(s.verifyDelay / time.Second)
	s.publish(operationID, "operation_verifying", map[string]any{
		"delaySec": delaySec, "remainingSec": delaySec, "total": len(targets),
	})
	if s.verifyDelay > 0 {
		time.Sleep(s.verifyDelay)
	}
	summary := s.verifyOffline(context.Background(), client, targets)
	if err := s.store.FinishOperationVerify(operationID, summary.Status, summary.Message); err != nil {
		log.Printf("finish operation verify failed: %v", err)
	}
	for _, item := range summary.Items {
		if err := s.store.UpdateOperationItemVerify(item.ItemID, item.Result, item.Message); err != nil {
			log.Printf("update operation item verify failed: %v", err)
		}
	}
	s.publish(operationID, "operation_verified", summary)
	return summary
}

func (s *OperationService) executeInstance(client *nacos.Client, instance nacos.Instance, enabled bool, target *domain.NginxTarget, operationID int64) (string, string, string) {
	address := fmt.Sprintf("%s:%d", instance.IP, instance.Port)

	if !enabled {
		nginxResult := ""
		if target != nil {
			result, err := s.callNginx(target, "disable", address, operationID)
			if err != nil {
				return "failed", "failed", "nginx 处理失败，未执行下线: " + err.Error()
			}
			nginxResult = disableResultLabel(result)
		}
		if err := client.Toggle(context.Background(), instance, false); err != nil {
			message := "Nacos 下线失败: " + err.Error()
			if nginxResult == "disabled" {
				message += "（nginx 已注释，请人工检查）"
			}
			return "failed", nginxResult, message
		}
		return "success", nginxResult, "下线成功"
	}

	if err := client.Toggle(context.Background(), instance, true); err != nil {
		return "failed", "", "Nacos 上线失败: " + err.Error()
	}
	nginxResult := ""
	if target != nil {
		result, err := s.callNginx(target, "enable", address, operationID)
		if err != nil {
			return "failed", "failed", "实例已上线，nginx 恢复失败: " + err.Error()
		}
		nginxResult = enableResultLabel(result)
	}
	return "success", nginxResult, "上线成功"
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

func disableResultLabel(result NginxTaskResult) string {
	switch {
	case result.Changed:
		return "disabled"
	case result.AlreadyDisabled:
		return "skipped"
	case result.NotFound:
		return "not_found"
	default:
		return "skipped"
	}
}

func enableResultLabel(result NginxTaskResult) string {
	switch {
	case result.Changed:
		return "restored"
	case result.AlreadyEnabled:
		return "skipped"
	case result.NotFound:
		return "not_found"
	default:
		return "skipped"
	}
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
