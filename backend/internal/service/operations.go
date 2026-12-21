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
	"nacos-switch-backend/internal/security"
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

const (
	batchStateSyncWait     = 10 * time.Second
	batchStateSyncInterval = time.Second
)

// operationCounts 记录批次累计结果。
type operationCounts struct {
	success int
	skipped int
	failed  int
	total   int
}

// OperationService 负责批次创建与逐实例编排。
type OperationService struct {
	store      *repository.Store
	agents     *AgentService
	events     *EventHub
	instances  *InstanceService
	backupKeep int
	cipher     *security.Cipher
	claims     *claimRegistry
	nginxCall  func(target domain.NginxTarget, taskType, address string, operationID int64) domain.NginxTargetResult
}

// NewOperationService 创建编排服务。
func NewOperationService(store *repository.Store, agents *AgentService, events *EventHub, backupKeep int, instances *InstanceService, cipher *security.Cipher) *OperationService {
	return &OperationService{
		store:      store,
		agents:     agents,
		events:     events,
		instances:  instances,
		backupKeep: backupKeep,
		cipher:     cipher,
		claims:     newClaimRegistry(),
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
	instances := normalizeInstances(request.Instances)
	if len(instances) == 0 {
		return 0, errors.New("请选择至少一个实例")
	}
	planSelections, err := ValidateOperationSelection(env.BatchPlan, env.BatchPlanState, action, instances)
	if err != nil {
		return 0, err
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
		Total:         len(instances),
	})
	if err != nil {
		return 0, err
	}
	go s.run(operationID, env, action, instances, targets, request.ForceNginx, sourceIP, request.Note, planSelections)
	return operationID, nil
}

// normalizeInstances 按服务与地址去重，避免同一批次重复处理同一实例。
func normalizeInstances(instances []nacos.Instance) []nacos.Instance {
	result := make([]nacos.Instance, 0, len(instances))
	seen := make(map[string]bool, len(instances))
	for _, instance := range instances {
		key := verifyItemKey(instance.ServiceName, instance.IP, instance.Port, instance.Cluster)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, instance)
	}
	return result
}

func (s *OperationService) run(operationID int64, env domain.Environment, action string, instances []nacos.Instance, nginxTargets []domain.NginxTarget, forceNginx bool, sourceIP string, note string, planSelections map[string]int) {
	client := nacos.New(env, 30*time.Second)

	s.publish(operationID, "operation_started", map[string]any{
		"operationId": operationID, "total": len(instances), "status": "running",
	})
	claimed, conflicts := s.claims.claim(operationID, env, action, sourceIP, instances)
	defer s.claims.release(operationID)

	counts := &operationCounts{total: len(instances)}
	for _, conflict := range conflicts {
		item := newOperationItem(operationID, conflict.Instance)
		item.Result = "skipped"
		item.Message = conflictMessage(conflict)
		counts.skipped++
		s.finishItem(operationID, item, counts)
	}

	verifySummary := VerifySummary{}
	if action == "offline" {
		verifySummary = s.runOffline(operationID, env, client, claimed, nginxTargets, forceNginx, counts)
	} else {
		verifySummary = s.runOnline(operationID, env, client, claimed, nginxTargets, forceNginx, counts)
	}

	success, skipped, failed := counts.success, counts.skipped, counts.failed
	status := "success"
	if failed > 0 && success == 0 {
		status = "failed"
	} else if failed > 0 {
		status = "partial"
	}
	message := fmt.Sprintf("成功 %d，跳过 %d，失败 %d，共 %d 个", success, skipped, failed, len(instances))
	s.updateBatchPlanState(env.ID, action, planSelections)
	_ = s.store.FinishOperation(operationID, success, skipped, failed, status, message)
	actionLabel := "批量上线"
	if action == "offline" {
		actionLabel = "批量下线"
	}
	auditDetail := fmt.Sprintf("%s：%s；批次 ID：%d", actionLabel, message, operationID)
	if verifySummary.Message != "" {
		auditDetail += "；日志检查：" + verifySummary.Message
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

// updateBatchPlanState 在操作完成后按实际实例状态推进分批进度。
func (s *OperationService) updateBatchPlanState(envID int64, action string, selections map[string]int) {
	if len(selections) == 0 {
		return
	}
	env, err := LoadDecryptedEnvironment(s.store, s.cipher, envID)
	if err != nil {
		log.Printf("load environment for batch plan state failed, env=%d: %v", envID, err)
		return
	}
	if len(env.BatchPlan) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := nacos.New(env, 30*time.Second)
	for serviceName, groupIndex := range selections {
		groups := env.BatchPlan[serviceName]
		if groupIndex < 1 || groupIndex > len(groups) {
			continue
		}
		current := env.BatchPlanState[serviceName]
		currentGroup := current.CurrentGroup
		if currentGroup < 1 || currentGroup > len(groups) {
			currentGroup = 1
		}
		if currentGroup != groupIndex {
			continue
		}
		if action == "offline" {
			if current.Phase == batchPhaseOfflined {
				continue
			}
			if !s.waitBatchGroupState(ctx, client, env.BatchPlan, serviceName, groupIndex, false) {
				continue
			}
			next := domain.BatchGroupState{CurrentGroup: groupIndex, Phase: batchPhaseOfflined}
			if err := s.store.UpdateEnvironmentBatchGroupState(envID, serviceName, next); err != nil {
				log.Printf("update batch plan state failed, service=%s: %v", serviceName, err)
			}
			continue
		}
		if action == "online" {
			if current.Phase != batchPhaseOfflined {
				continue
			}
			if !s.waitBatchGroupState(ctx, client, env.BatchPlan, serviceName, groupIndex, true) {
				continue
			}
			nextGroup := groupIndex + 1
			if nextGroup > len(groups) {
				nextGroup = 1
			}
			next := domain.BatchGroupState{CurrentGroup: nextGroup, Phase: batchPhaseIdle}
			if err := s.store.UpdateEnvironmentBatchGroupState(envID, serviceName, next); err != nil {
				log.Printf("update batch plan state failed, service=%s: %v", serviceName, err)
			}
		}
	}
}

// waitBatchGroupState 轮询等待 Nacos 反映批次目标状态，避免持久化实例状态延迟导致进度不推进。
func (s *OperationService) waitBatchGroupState(ctx context.Context, client *nacos.Client, plan domain.BatchPlan, serviceName string, groupIndex int, online bool) bool {
	deadline := time.Now().Add(batchStateSyncWait)
	for {
		instances, err := client.ListInstances(ctx, serviceName)
		if err != nil {
			log.Printf("load instances for batch plan state failed, service=%s: %v", serviceName, err)
		} else if online && BatchGroupAllOnline(plan, serviceName, groupIndex, instances) {
			return true
		} else if !online && BatchGroupAllOffline(plan, serviceName, groupIndex, instances) {
			return true
		}
		if time.Now().After(deadline) {
			log.Printf("batch plan state not reflected by nacos, service=%s group=%d online=%t", serviceName, groupIndex, online)
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(batchStateSyncInterval):
		}
	}
}

// ReconcileBatchPlanLive 拉取待上线批次对应服务的实时实例并校准批次进度。
func (s *OperationService) ReconcileBatchPlanLive(ctx context.Context, env domain.Environment) (domain.BatchPlanState, []BatchPlanRecovery) {
	serviceNames := offlinedBatchPlanServices(env.BatchPlan, env.BatchPlanState)
	if len(serviceNames) == 0 {
		return env.BatchPlanState, nil
	}
	client := nacos.New(env, 30*time.Second)
	instances := make([]nacos.Instance, 0)
	for _, serviceName := range serviceNames {
		items, err := client.ListInstances(ctx, serviceName)
		if err != nil {
			log.Printf("load instances for batch plan reconcile failed, service=%s: %v", serviceName, err)
			continue
		}
		instances = append(instances, items...)
	}
	return ReconcileBatchPlanState(env.BatchPlan, env.BatchPlanState, instances)
}

// advanceBatchPlanAfterRelease 将发布完整覆盖且已下线的当前批次推进到下一批。
func (s *OperationService) advanceBatchPlanAfterRelease(envID int64, serviceNames, addresses []string) error {
	env, err := s.store.GetEnvironment(envID)
	if err != nil {
		return fmt.Errorf("load environment failed: %w", err)
	}
	selections := BatchPlanReleaseSelections(env.BatchPlan, env.BatchPlanState, serviceNames, addresses)
	for serviceName, groupIndex := range selections {
		groups := env.BatchPlan[serviceName]
		current := env.BatchPlanState[serviceName]
		if current.Phase != batchPhaseOfflined || currentGroup(current, len(groups)) != groupIndex {
			continue
		}
		nextGroup := groupIndex + 1
		if nextGroup > len(groups) {
			nextGroup = 1
		}
		next := domain.BatchGroupState{CurrentGroup: nextGroup, Phase: batchPhaseIdle}
		if err := s.store.UpdateEnvironmentBatchGroupState(envID, serviceName, next); err != nil {
			return fmt.Errorf("update batch plan state failed, service=%s: %w", serviceName, err)
		}
	}
	return nil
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

// finishItem 保存并推送单实例结果，返回明细 ID。
func (s *OperationService) finishItem(operationID int64, item domain.OperationItem, counts *operationCounts) int64 {
	var itemID int64
	if id, err := s.store.AddOperationItem(item); err == nil {
		item.ID = id
		itemID = id
	}
	if err := s.store.UpdateOperationProgress(operationID, counts.success, counts.skipped, counts.failed); err != nil {
		log.Printf("update operation progress failed: %v", err)
	}
	s.publish(operationID, "item_finished", map[string]any{
		"operationId": operationID, "item": item, "success": counts.success, "skipped": counts.skipped,
		"failed": counts.failed, "total": counts.total,
	})
	return itemID
}

func (s *OperationService) publish(operationID int64, eventType string, data any) {
	s.events.Publish(operationID, Event{Type: eventType, Data: data})
}

// RestoreNginxAddress 恢复单个地址在指定 nginx 目标上的注释。
func (s *OperationService) RestoreNginxAddress(targetID int64, address string, operationID int64) (domain.NginxTargetResult, error) {
	target, err := s.store.GetNginxTarget(targetID)
	if err != nil {
		return domain.NginxTargetResult{}, fmt.Errorf("读取 nginx 目标 #%d 失败: %w", targetID, err)
	}
	if !target.Enabled {
		return domain.NginxTargetResult{}, fmt.Errorf("nginx 目标 %s 已停用", target.Name)
	}
	if !s.agents.hub.Online(target.AgentID) {
		return domain.NginxTargetResult{}, fmt.Errorf("nginx 目标 %s 所属 Agent 不在线", target.Name)
	}
	return s.callNginxTarget(target, "enable", address, operationID), nil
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
