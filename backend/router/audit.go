package router

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/service"
)

func (a *App) listAudit(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	limit := 50
	if raw := strings.TrimSpace(values.Get("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	if limit < 0 {
		limit = 0
	}
	if limit > 1000 {
		limit = 1000
	}
	offset := 0
	if raw := strings.TrimSpace(values.Get("offset")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			offset = parsed
		}
	}
	start := strings.TrimSpace(values.Get("start"))
	end := strings.TrimSpace(values.Get("end"))
	if start != "" {
		if _, err := time.Parse(time.RFC3339, start); err != nil {
			writeError(w, http.StatusBadRequest, "开始时间格式无效")
			return
		}
	}
	if end != "" {
		if _, err := time.Parse(time.RFC3339, end); err != nil {
			writeError(w, http.StatusBadRequest, "结束时间格式无效")
			return
		}
	}
	filter := repository.AuditFilter{
		Module: strings.TrimSpace(values.Get("module")),
		Result: strings.TrimSpace(values.Get("result")),
		Query:  strings.TrimSpace(values.Get("q")),
		Start:  start,
		End:    end,
	}
	items, total, err := a.store.ListAuditFiltered(filter, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	allTotal, err := a.store.CountAudit()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]any{
		"items": items, "total": total, "allTotal": allTotal, "limit": limit, "offset": offset,
	})
}

// createAudit 记录前端导出等客户端操作产生的审计日志。
func (a *App) createAudit(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Module string `json:"module"`
		Action string `json:"action"`
		Target string `json:"target"`
		Detail string `json:"detail"`
		Result string `json:"result"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	module := strings.TrimSpace(request.Module)
	if !validAuditModule(module) {
		writeError(w, http.StatusBadRequest, "审计模块无效")
		return
	}
	action := strings.TrimSpace(request.Action)
	if action == "" {
		writeError(w, http.StatusBadRequest, "审计操作不能为空")
		return
	}
	if utf8.RuneCountInString(action) > 200 {
		writeError(w, http.StatusBadRequest, "审计操作过长")
		return
	}
	target := strings.TrimSpace(request.Target)
	if target == "" {
		target = "-"
	}
	if utf8.RuneCountInString(target) > 200 {
		writeError(w, http.StatusBadRequest, "审计目标过长")
		return
	}
	detail := strings.TrimSpace(request.Detail)
	if utf8.RuneCountInString(detail) > 2000 {
		writeError(w, http.StatusBadRequest, "审计详情过长")
		return
	}
	result := strings.TrimSpace(request.Result)
	if result == "" {
		result = service.AuditResultSuccess
	}
	if result != service.AuditResultSuccess && result != service.AuditResultFailure {
		writeError(w, http.StatusBadRequest, "审计结果无效")
		return
	}
	if err := a.store.AddAudit(domain.AuditLog{
		Module: module,
		IP:     clientIP(r),
		Action: action,
		Target: target,
		Detail: detail,
		Result: result,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]bool{"recorded": true})
}

// validAuditModule 判断模块是否属于可写入的审计模块。
func validAuditModule(module string) bool {
	switch module {
	case service.AuditModuleInstances, service.AuditModuleEnvironments,
		service.AuditModuleNginx, service.AuditModuleAgents, service.AuditModuleAudit,
		service.AuditModuleSpug:
		return true
	default:
		return false
	}
}

// clearAudit 按 ID 删除审计日志，并为清空操作写入一条留痕记录。
func (a *App) clearAudit(w http.ResponseWriter, r *http.Request) {
	var request struct {
		IDs []int64 `json:"ids"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if len(request.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "请选择要清空的审计日志")
		return
	}
	deleted, err := a.store.DeleteAudit(request.IDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if deleted > 0 {
		a.recordAudit(r, service.AuditModuleAudit, "清空审计日志",
			fmt.Sprintf("%d 条", deleted), fmt.Sprintf("清空 %d 条审计日志记录", deleted),
			service.AuditResultSuccess)
	}
	writeOK(w, map[string]int64{"deleted": deleted})
}

// recordAudit 写入一条当前请求产生的审计日志。
func (a *App) recordAudit(r *http.Request, module, action, target, detail, result string) {
	target = strings.TrimSpace(target)
	if target == "" {
		target = "-"
	}
	result = strings.TrimSpace(result)
	if result == "" {
		result = service.AuditResultSuccess
	}
	if err := a.store.AddAudit(domain.AuditLog{
		Module: module,
		IP:     clientIP(r),
		Action: action,
		Target: target,
		Detail: detail,
		Result: result,
	}); err != nil {
		log.Printf("write audit log failed: %v", err)
	}
}
