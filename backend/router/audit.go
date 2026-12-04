package router

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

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
