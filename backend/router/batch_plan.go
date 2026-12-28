package router

import (
	"net/http"
	"strings"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/service"
)

type batchPlanResetRequest struct {
	Services []string `json:"services"`
}

// getEnvironmentBatchPlan 返回环境内各服务分批进度摘要。
func (a *App) getEnvironmentBatchPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	env, err := a.store.GetEnvironment(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"environmentId":   env.ID,
		"environmentName": env.Name,
		"hasBatchPlan":    env.HasBatchPlan,
		"services":        service.BatchPlanProgress(env.BatchPlan, env.BatchPlanState),
	})
}

// resetEnvironmentBatchPlan 将环境分批进度全部或按服务重置到第 1 批。
func (a *App) resetEnvironmentBatchPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var request batchPlanResetRequest
	if !decodeOptionalJSON(w, r, &request) {
		return
	}
	env, err := a.store.GetEnvironment(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var state domain.BatchPlanState
	var resetServices []string
	if request.Services == nil {
		state = service.InitializeBatchPlanState(env.BatchPlan)
		resetServices = service.BatchPlanServiceNames(env.BatchPlan)
	} else {
		state, resetServices, err = service.ResetBatchPlanServices(env.BatchPlan, env.BatchPlanState, request.Services)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := a.store.UpdateEnvironmentBatchPlanState(id, state); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail := "环境 " + env.Name + " 的分批进度已重置"
	if request.Services != nil && len(resetServices) > 0 {
		detail += "（服务：" + strings.Join(resetServices, "、") + "）"
	}
	a.recordAudit(r, service.AuditModuleEnvironments, "重置分批进度", env.Name,
		detail, service.AuditResultSuccess)
	writeOK(w, map[string]any{"reset": true, "resetServices": resetServices})
}
