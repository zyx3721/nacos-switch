package router

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/service"
)

type createOperationRequest struct {
	EnvID          int64            `json:"envId"`
	Action         string           `json:"action"`
	Instances      []nacos.Instance `json:"instances"`
	NginxTargetID  *int64           `json:"nginxTargetId"`
	NginxTargetIDs []int64          `json:"nginxTargetIds"`
	ForceNginx     bool             `json:"forceNginx"`
	Note           string           `json:"note"`
}

func (a *App) createOperation(w http.ResponseWriter, r *http.Request) {
	var request createOperationRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	env, err := a.store.GetEnvironment(request.EnvID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if !env.Enabled {
		writeError(w, http.StatusConflict, "环境已停用")
		return
	}
	env, err = a.decryptEnvironment(env)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取环境凭据失败: "+err.Error())
		return
	}
	if recovered, recoveries := service.ReconcileBatchPlanState(env.BatchPlan, env.BatchPlanState, request.Instances); len(recoveries) > 0 {
		if err := a.store.UpdateEnvironmentBatchPlanState(env.ID, recovered); err != nil {
			log.Printf("reconcile batch plan state before operation failed, env=%d: %v", env.ID, err)
		} else {
			env.BatchPlanState = recovered
			for _, item := range recoveries {
				if err := a.store.AddAudit(domain.AuditLog{
					Module: service.AuditModuleInstances,
					IP:     clientIP(r),
					Action: "分批进度自动校准",
					Target: env.Name,
					Detail: fmt.Sprintf("服务 %s 第 %d/%d 批已恢复在线，批次进度恢复为可操作", item.ServiceName, item.GroupIndex, item.TotalGroups),
					Result: service.AuditResultSuccess,
				}); err != nil {
					log.Printf("write batch plan reconcile audit failed: %v", err)
				}
			}
		}
	}
	operationID, err := a.operations.Start(env, service.ToggleRequest{
		Action:         request.Action,
		Instances:      request.Instances,
		NginxTargetID:  request.NginxTargetID,
		NginxTargetIDs: request.NginxTargetIDs,
		ForceNginx:     request.ForceNginx,
		Note:           request.Note,
	}, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, map[string]any{"operationId": operationID})
}

// listActiveOperations 返回全部运行中的批次。
func (a *App) listActiveOperations(w http.ResponseWriter, _ *http.Request) {
	items, err := a.store.ListOperations(0, "running", "", 50, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for index := range items {
		a.applyVerifyRemaining(&items[index])
	}
	writeOK(w, map[string]any{"items": items})
}

// getOperation 返回批次详情与实例明细。
func (a *App) getOperation(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	operation, err := a.store.GetOperation(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	items, err := a.store.ListOperationItems(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.applyVerifyRemaining(&operation)
	writeOK(w, map[string]any{"operation": operation, "items": items})
}

func (a *App) operationEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	events, cancel := a.events.Subscribe(id)
	defer cancel()

	operation, err := a.store.GetOperation(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "当前环境不支持 SSE")
		return
	}
	items, _ := a.store.ListOperationItems(id)
	a.applyVerifyRemaining(&operation)

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	writeSSE(w, flusher, "snapshot", map[string]any{"operation": operation, "items": items})
	if operation.Status != "running" {
		return
	}

	keepAlive := time.NewTicker(20 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			_, _ = fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		case event, channelOpen := <-events:
			if !channelOpen {
				return
			}
			if !writeSSE(w, flusher, event.Type, event.Data) {
				return
			}
			if event.Type == "operation_finished" {
				return
			}
		}
	}
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, eventType string, data any) bool {
	raw, err := json.Marshal(data)
	if err != nil {
		return false
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventType, raw); err != nil {
		return false
	}
	flusher.Flush()
	return true
}

// applyVerifyRemaining 填充快照中的日志检查剩余秒数。
func (a *App) applyVerifyRemaining(operation *domain.Operation) {
	if operation.VerifyStatus != "pending" || operation.VerifyDeadlineAt == "" {
		return
	}
	deadline, err := time.Parse(time.RFC3339, operation.VerifyDeadlineAt)
	if err != nil {
		return
	}
	remaining := int(math.Ceil(time.Until(deadline).Seconds()))
	if remaining < 0 {
		remaining = 0
	}
	operation.RemainingSec = remaining
}
