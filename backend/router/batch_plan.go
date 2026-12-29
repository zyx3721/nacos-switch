package router

import (
	"fmt"
	"net/http"
	"strings"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/service"
)

type batchPlanResetRequest struct {
	Services []string `json:"services"`
}

type batchPlanAdjustItemRequest struct {
	ServiceName string `json:"serviceName"`
	TargetGroup int    `json:"targetGroup"`
}

type batchPlanAdjustRequest struct {
	Items []batchPlanAdjustItemRequest `json:"items"`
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

// adjustEnvironmentBatchPlan 手动将指定服务调整到目标批次可操作。
func (a *App) adjustEnvironmentBatchPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var request batchPlanAdjustRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	env, err := a.store.GetEnvironment(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if len(env.BatchPlan) == 0 {
		writeError(w, http.StatusBadRequest, "当前环境未配置实例分批计划")
		return
	}
	if a.hasActiveBatchPlanActivity(env.ID) {
		writeError(w, http.StatusConflict, "当前环境存在运行中的批次或发布监控，请等待结束后再调整批次进度")
		return
	}
	items := make([]service.BatchPlanAdjustItem, 0, len(request.Items))
	for _, item := range request.Items {
		items = append(items, service.BatchPlanAdjustItem{
			ServiceName: item.ServiceName,
			TargetGroup: item.TargetGroup,
		})
	}
	state, changes, err := service.AdjustBatchPlanServices(env.BatchPlan, env.BatchPlanState, items)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.store.UpdateEnvironmentBatchPlanState(id, state); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.recordAudit(r, service.AuditModuleEnvironments, "手动调整分批进度", env.Name,
		batchPlanAdjustAuditDetail(changes), service.AuditResultSuccess)
	writeOK(w, map[string]any{"updated": changes})
}

func batchPlanAdjustAuditDetail(changes []service.BatchPlanAdjustChange) string {
	parts := make([]string, 0, len(changes))
	for _, change := range changes {
		phase := "可操作"
		if change.PreviousPhase == "offlined" {
			phase = "待上线"
		}
		parts = append(parts, fmt.Sprintf("服务 %s：第 %d/%d 批（%s）→ 第 %d/%d 批（可操作）",
			change.ServiceName, change.PreviousGroup, change.TotalGroups, phase,
			change.CurrentGroup, change.TotalGroups))
	}
	return strings.Join(parts, "；")
}
