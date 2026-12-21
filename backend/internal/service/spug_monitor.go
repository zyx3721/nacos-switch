// spug_monitor.go 负责自动执行后的状态轮询与 nginx 恢复。
package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
)

const (
	spugMonitorWorkerInterval  = time.Second
	restoreStatusWaitingOnline = "waiting_online"
	restoreStatusOnlineTimeout = "online_timeout"
	restoreStatusNotFound      = "not_found"
	restoreStatusNoTarget      = "no_target"
	restoreStatusNotRun        = "not_run"
	spugOnlineWaitMin          = 5 * time.Minute
)

// SpugMonitorService 轮询 Spug 发布状态并在成功后恢复 nginx 注释。
type SpugMonitorService struct {
	store      *repository.Store
	spug       *SpugService
	operations *OperationService
	cipher     *security.Cipher
	mu         sync.Mutex
}

// NewSpugMonitorService 创建发布监控服务。
func NewSpugMonitorService(store *repository.Store, spug *SpugService, operations *OperationService, cipher *security.Cipher) *SpugMonitorService {
	return &SpugMonitorService{store: store, spug: spug, operations: operations, cipher: cipher}
}

// Track 将已自动执行的发布申请写入监控任务。
func (m *SpugMonitorService) Track(batchID string, envID, operationID int64, links []SpugCreateLink) ([]domain.SpugReleaseMonitor, error) {
	if m == nil || strings.TrimSpace(batchID) == "" {
		return nil, nil
	}
	env, err := m.store.GetEnvironment(envID)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(time.Duration(env.SpugPollMaxMinutes) * time.Minute)
	result := make([]domain.SpugReleaseMonitor, 0)
	for _, link := range links {
		if !link.Executed || link.RequestID <= 0 {
			continue
		}
		item := domain.SpugReleaseMonitor{
			BatchID:        batchID,
			EnvID:          envID,
			OperationID:    operationID,
			RequestID:      link.RequestID,
			ServiceNames:   append([]string{}, link.ServiceNames...),
			Addresses:      append([]string{}, link.Addresses...),
			NginxTargetIDs: append([]int64{}, env.NginxTargetIDs...),
			ReleaseStatus:  "monitoring",
			RestoreStatus:  "pending",
			Mode:           "all",
			PollInterval:   env.SpugPollIntervalSec,
			DeadlineAt:     deadline.UTC().Format(time.RFC3339),
			LastStatus:     link.Status,
			CreatedAt:      repository.Now(),
			UpdatedAt:      repository.Now(),
		}
		id, err := m.store.CreateSpugReleaseMonitor(item)
		if err != nil {
			return result, err
		}
		item.ID = id
		result = append(result, item)
	}
	return result, nil
}

// Start 启动发布监控循环，直到上下文结束。
func (m *SpugMonitorService) Start(ctx context.Context) {
	ticker := time.NewTicker(spugMonitorWorkerInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.pollDue(ctx)
		}
	}
}

// ListByBatch 返回批次监控任务。
func (m *SpugMonitorService) ListByBatch(batchID string) ([]domain.SpugReleaseMonitor, error) {
	return m.store.ListSpugReleaseMonitorsByBatch(batchID)
}

// ClearFinished 清空已结束的发布监控任务，保留监控中的任务。
func (m *SpugMonitorService) ClearFinished() (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.store.ClearFinishedSpugReleaseMonitors()
}

// ListRecent 返回最近的发布监控任务并补充环境名称。
func (m *SpugMonitorService) ListRecent(limit int) ([]domain.SpugReleaseMonitor, error) {
	items, err := m.store.ListSpugReleaseMonitors(limit)
	if err != nil {
		return nil, err
	}
	names := make(map[int64]string)
	for index := range items {
		envID := items[index].EnvID
		name, ok := names[envID]
		if !ok {
			if env, err := m.store.GetEnvironment(envID); err == nil {
				name = env.Name
			}
			names[envID] = name
		}
		items[index].EnvName = name
	}
	return items, nil
}

// Retry 对发布失败的申请执行补偿发布。
func (m *SpugMonitorService) Retry(ctx context.Context, requestID int64) (domain.SpugReleaseMonitor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, err := m.store.GetSpugReleaseMonitorByRequest(requestID)
	if err != nil {
		return domain.SpugReleaseMonitor{}, err
	}
	if item.ReleaseStatus != "failed" {
		return domain.SpugReleaseMonitor{}, errors.New("只有发布失败的申请可以补偿重试")
	}
	if item.LastStatus == "-1" {
		return domain.SpugReleaseMonitor{}, errors.New("发布申请已被审核驳回，请重新创建发布申请")
	}
	env, err := m.store.GetEnvironment(item.EnvID)
	if err != nil {
		return domain.SpugReleaseMonitor{}, err
	}
	client, _, err := m.spug.client(ctx)
	if err != nil {
		return domain.SpugReleaseMonitor{}, err
	}
	if err := client.ExecuteRequest(ctx, requestID, "fail"); err != nil {
		return domain.SpugReleaseMonitor{}, fmt.Errorf("补偿发布失败: %w", err)
	}
	deadline := time.Now().Add(time.Duration(env.SpugPollMaxMinutes) * time.Minute)
	if err := m.store.ResetSpugReleaseMonitorForRetry(item.ID, "fail", deadline.UTC().Format(time.RFC3339)); err != nil {
		return domain.SpugReleaseMonitor{}, err
	}
	return m.store.GetSpugReleaseMonitorByRequest(requestID)
}

func (m *SpugMonitorService) pollDue(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.store.ListActiveSpugReleaseMonitors()
	if err != nil {
		log.Printf("list spug release monitors failed: %v", err)
		return
	}
	for _, item := range items {
		if !monitorDue(item, time.Now()) {
			continue
		}
		m.pollOne(ctx, item)
	}
}

func monitorDue(item domain.SpugReleaseMonitor, now time.Time) bool {
	interval := time.Duration(item.PollInterval) * time.Second
	if interval <= 0 {
		interval = 3 * time.Second
	}
	last := parseMonitorTime(item.LastPollAt)
	return last.IsZero() || now.Sub(last) >= interval
}

func (m *SpugMonitorService) pollOne(ctx context.Context, item domain.SpugReleaseMonitor) {
	now := time.Now()
	item.Attempts++
	item.LastPollAt = now.UTC().Format(time.RFC3339)
	if item.ReleaseStatus == "success" && item.RestoreStatus == restoreStatusWaitingOnline {
		m.pollOnlineWait(ctx, &item, now)
		m.save(item)
		return
	}
	request, err := m.spug.Request(ctx, item.RequestID)
	if err != nil {
		item.LastError = err.Error()
		if monitorExpired(item, now) {
			item.ReleaseStatus = "unknown"
			item.RestoreStatus = restoreStatusNotRun
			item.FinishedAt = now.UTC().Format(time.RFC3339)
		}
		m.save(item)
		return
	}
	item.LastStatus = strings.TrimSpace(request.Status)
	if item.LastStatus == "" {
		item.LastStatus = strings.TrimSpace(request.StatusAlias)
	}
	state := spugStatusState(request.Status)
	switch state {
	case "success":
		item.ReleaseStatus = "success"
		item.LastError = ""
		m.startOnlineWait(ctx, &item, now)
	case "failed":
		item.ReleaseStatus = "failed"
		item.RestoreStatus = restoreStatusNotRun
		item.FinishedAt = now.UTC().Format(time.RFC3339)
	default:
		if monitorExpired(item, now) {
			item.ReleaseStatus = "unknown"
			item.RestoreStatus = restoreStatusNotRun
			item.LastError = "超过最长轮询时长，请到 Spug 查看发布结果"
			item.FinishedAt = now.UTC().Format(time.RFC3339)
		}
	}
	m.save(item)
}

func (m *SpugMonitorService) startOnlineWait(
	ctx context.Context,
	item *domain.SpugReleaseMonitor,
	now time.Time,
) {
	if !releaseNeedsOnlineWait(*item) {
		m.finishRelease(item, now)
		return
	}
	item.DeadlineAt = onlineWaitDeadline(item.DeadlineAt, now)
	online, err := m.releaseAddressesOnline(ctx, *item)
	if err != nil {
		item.RestoreStatus = restoreStatusWaitingOnline
		item.LastError = err.Error()
		return
	}
	if !online {
		item.RestoreStatus = restoreStatusWaitingOnline
		item.LastError = ""
		return
	}
	item.LastError = ""
	m.finishRelease(item, now)
}

func (m *SpugMonitorService) pollOnlineWait(
	ctx context.Context,
	item *domain.SpugReleaseMonitor,
	now time.Time,
) {
	if monitorExpired(*item, now) {
		item.RestoreStatus = restoreStatusOnlineTimeout
		item.LastError = "等待服务上线超时，未恢复 nginx 注释"
		item.FinishedAt = now.UTC().Format(time.RFC3339)
		return
	}
	online, err := m.releaseAddressesOnline(ctx, *item)
	if err != nil {
		item.LastError = err.Error()
		return
	}
	if !online {
		item.LastError = ""
		return
	}
	item.LastError = ""
	m.finishRelease(item, now)
}

func (m *SpugMonitorService) finishRelease(item *domain.SpugReleaseMonitor, now time.Time) {
	m.restore(item)
	if item.RestoreStatus != "failed" && m.operations != nil && releaseNeedsOnlineWait(*item) {
		if err := m.operations.advanceBatchPlanAfterRelease(item.EnvID, item.ServiceNames, item.Addresses); err != nil {
			log.Printf("advance batch plan after release failed, request=%d: %v", item.RequestID, err)
		}
	}
	item.FinishedAt = now.UTC().Format(time.RFC3339)
}

func releaseNeedsOnlineWait(item domain.SpugReleaseMonitor) bool {
	return len(item.Addresses) > 0 && len(uniqueStrings(item.ServiceNames)) > 0
}

func onlineWaitDeadline(current string, now time.Time) string {
	minimum := now.Add(spugOnlineWaitMin).UTC()
	existing := parseMonitorTime(current)
	if existing.After(minimum) {
		return current
	}
	return minimum.Format(time.RFC3339)
}

func (m *SpugMonitorService) releaseAddressesOnline(
	ctx context.Context,
	item domain.SpugReleaseMonitor,
) (bool, error) {
	if len(item.Addresses) == 0 {
		return true, nil
	}
	serviceNames := uniqueStrings(item.ServiceNames)
	if len(serviceNames) == 0 {
		return true, nil
	}
	env, err := LoadDecryptedEnvironment(m.store, m.cipher, item.EnvID)
	if err != nil {
		return false, fmt.Errorf("load environment failed: %w", err)
	}
	client := nacos.New(env, 30*time.Second)
	online := make(map[string]bool)
	for _, serviceName := range serviceNames {
		instances, err := client.ListInstances(ctx, serviceName)
		if err != nil {
			return false, fmt.Errorf("list instances failed, service=%s: %w", serviceName, err)
		}
		for _, instance := range instances {
			if instance.Enabled {
				online[instanceAddress(instance.IP, instance.Port)] = true
			}
		}
	}
	for _, address := range item.Addresses {
		if !online[strings.TrimSpace(address)] {
			return false, nil
		}
	}
	return true, nil
}

func (m *SpugMonitorService) save(item domain.SpugReleaseMonitor) {
	if err := m.store.UpdateSpugReleaseMonitor(item); err != nil {
		log.Printf("update spug release monitor %d failed: %v", item.ID, err)
	}
}

func (m *SpugMonitorService) restore(item *domain.SpugReleaseMonitor) {
	if len(item.Addresses) == 0 {
		item.RestoreStatus = restoreStatusNotFound
		return
	}
	if m.operations == nil {
		item.RestoreStatus = "failed"
		item.LastError = "nginx 恢复服务未初始化"
		return
	}
	targetIDs := item.NginxTargetIDs
	if len(targetIDs) == 0 {
		if env, err := m.store.GetEnvironment(item.EnvID); err == nil {
			targetIDs = env.NginxTargetIDs
		}
	}
	if len(targetIDs) == 0 {
		item.RestoreStatus = restoreStatusNoTarget
		return
	}
	var failures []string
	restored := make(map[string]bool)
	for attempt := 0; attempt < 2; attempt++ {
		addresses, applyFailures := m.restoreAddresses(item, targetIDs)
		for address := range addresses {
			restored[address] = true
		}
		failures = applyFailures
		if len(failures) == 0 {
			break
		}
		if attempt == 0 {
			time.Sleep(time.Second)
		}
	}
	if len(failures) > 0 {
		item.RestoreStatus = "failed"
		item.LastError = "nginx 恢复失败: " + strings.Join(failures, "；")
		m.recordRestoreAudit(item, false, len(restored))
		return
	}
	if len(restored) == 0 {
		item.RestoreStatus = restoreStatusNotFound
		return
	}
	item.RestoreStatus = "restored"
	m.recordRestoreAudit(item, true, len(restored))
}

func (m *SpugMonitorService) restoreAddresses(item *domain.SpugReleaseMonitor, targetIDs []int64) (map[string]bool, []string) {
	restored := make(map[string]bool)
	failures := make([]string, 0)
	for _, targetID := range targetIDs {
		for _, address := range item.Addresses {
			result, err := m.operations.RestoreNginxAddress(targetID, address, item.OperationID)
			if err != nil {
				failures = append(failures, fmt.Sprintf("%s@%d: %v", address, targetID, err))
				continue
			}
			if result.Result == "failed" {
				failures = append(failures, fmt.Sprintf("%s@%d: %s", address, targetID, strings.TrimSpace(result.Message)))
				continue
			}
			if result.Result == "restored" {
				restored[address] = true
			}
		}
	}
	return restored, failures
}

func (m *SpugMonitorService) recordRestoreAudit(item *domain.SpugReleaseMonitor, success bool, restoredCount int) {
	result := AuditResultSuccess
	detail := fmt.Sprintf("Spug 申请单号 %d 发布成功，已恢复 %d 个实例地址的 nginx 注释并重载", item.RequestID, restoredCount)
	if !success {
		result = AuditResultFailure
		detail = fmt.Sprintf("Spug 申请单号 %d 发布成功，但 nginx 恢复失败：%s", item.RequestID, item.LastError)
	}
	if err := m.store.AddAudit(domain.AuditLog{
		At:     repository.Now(),
		Module: AuditModuleSpug,
		IP:     "system",
		Action: "自动恢复 nginx 注释",
		Target: fmt.Sprintf("%d", item.RequestID),
		Detail: detail,
		Result: result,
	}); err != nil {
		log.Printf("record spug restore audit failed: %v", err)
	}
}

func monitorExpired(item domain.SpugReleaseMonitor, now time.Time) bool {
	deadline := parseMonitorTime(item.DeadlineAt)
	return !deadline.IsZero() && now.After(deadline)
}

func parseMonitorTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func spugStatusState(status string) string {
	switch strings.TrimSpace(status) {
	case "3", "4":
		return "success"
	case "-1", "-3":
		return "failed"
	default:
		return "monitoring"
	}
}

// SpugStatusLabel 返回发布状态的中文名称。
func SpugStatusLabel(status string) string {
	switch strings.TrimSpace(status) {
	case "0":
		return "待审核"
	case "1":
		return "待发布"
	case "2":
		return "发布中"
	case "3":
		return "发布成功"
	case "4":
		return "灰度成功"
	case "-1":
		return "审核驳回"
	case "-3":
		return "发布失败"
	default:
		return "未知状态"
	}
}
