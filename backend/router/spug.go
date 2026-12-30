package router

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/service"
)

type spugConnectionRequest struct {
	BaseURL           string `json:"baseUrl"`
	Username          string `json:"username"`
	Password          string `json:"password"`
	Version           string `json:"version"`
	Enabled           bool   `json:"enabled"`
	CacheMinutes      int    `json:"cacheMinutes"`
	RequestTimeoutSec int    `json:"requestTimeoutSec"`
}

type spugPreviewRequest struct {
	EnvID           int64            `json:"envId"`
	Instances       []nacos.Instance `json:"instances"`
	RefreshVersions bool             `json:"refreshVersions"`
}

type spugCreateRequest struct {
	EnvID          int64                                `json:"envId"`
	Instances      []nacos.Instance                     `json:"instances"`
	Name           string                               `json:"name"`
	Desc           string                               `json:"desc"`
	Branch         string                               `json:"branch"`
	Commit         string                               `json:"commit"`
	Tag            string                               `json:"tag"`
	RepositoryID   int64                                `json:"repositoryId"`
	DeployVersions map[string]service.SpugDeployVersion `json:"deployVersions"`
	DeployNames    map[string]string                    `json:"deployNames"`
	Execute        bool                                 `json:"execute"`
	OperationID    int64                                `json:"operationId"`
}

func (a *App) getSpugConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := a.spug.GetConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, cfg)
}

func (a *App) saveSpugConfig(w http.ResponseWriter, r *http.Request) {
	var request spugConnectionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	before, err := a.spug.GetConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.spug.SaveConnection(service.SpugConnectionInput{
		BaseURL:           request.BaseURL,
		Username:          request.Username,
		Password:          request.Password,
		Version:           request.Version,
		Enabled:           request.Enabled,
		CacheMinutes:      request.CacheMinutes,
		RequestTimeoutSec: request.RequestTimeoutSec,
	}); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := a.spug.GetConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if changes := service.SpugConnectionChangeItems(before, cfg); len(changes) > 0 {
		a.recordAudit(r, service.AuditModuleSpug, "更新 Spug 连接配置", cfg.BaseURL,
			service.SpugConnectionAuditDetail(changes, cfg.Version, cfg.CacheMinutes, cfg.RequestTimeoutSec),
			service.AuditResultSuccess)
	}
	writeOK(w, cfg)
}

func (a *App) testSpugConnection(w http.ResponseWriter, r *http.Request) {
	var request spugConnectionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	info, err := a.spug.TestConnection(r.Context(), service.SpugConnectionInput{
		BaseURL:           request.BaseURL,
		Username:          request.Username,
		Password:          request.Password,
		Version:           request.Version,
		Enabled:           request.Enabled,
		CacheMinutes:      request.CacheMinutes,
		RequestTimeoutSec: request.RequestTimeoutSec,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeOK(w, info)
}

func (a *App) listSpugApps(w http.ResponseWriter, r *http.Request) {
	items, info, err := a.spug.Apps(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeOK(w, map[string]any{"items": items, "versionInfo": info})
}

func (a *App) listSpugDeploys(w http.ResponseWriter, r *http.Request) {
	appID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("appId")), 10, 64)
	items, err := a.spug.Deploys(r.Context(), appID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeOK(w, items)
}

func (a *App) listSpugHosts(w http.ResponseWriter, r *http.Request) {
	items, err := a.spug.Hosts(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeOK(w, items)
}

func (a *App) listSpugVersions(w http.ResponseWriter, r *http.Request) {
	deployID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("deployId")), 10, 64)
	if deployID <= 0 {
		writeError(w, http.StatusBadRequest, "发布配置 ID 无效")
		return
	}
	versions, err := a.spug.Versions(r.Context(), deployID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeOK(w, versions)
}

func (a *App) previewSpugRelease(w http.ResponseWriter, r *http.Request) {
	var request spugPreviewRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	result, err := a.spug.Preview(r.Context(), request.EnvID, request.Instances, request.RefreshVersions)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeOK(w, result)
}

func (a *App) createSpugRelease(w http.ResponseWriter, r *http.Request) {
	var request spugCreateRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	deployVersions := make(map[int64]service.SpugDeployVersion, len(request.DeployVersions))
	for rawID, version := range request.DeployVersions {
		deployID, err := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
		if err != nil || deployID <= 0 {
			writeError(w, http.StatusBadRequest, "发布配置版本映射中的发布配置 ID 无效")
			return
		}
		if _, exists := deployVersions[deployID]; exists {
			writeError(w, http.StatusBadRequest, "发布配置版本映射包含重复的发布配置 ID")
			return
		}
		deployVersions[deployID] = version
	}
	deployNames := make(map[int64]string, len(request.DeployNames))
	for rawID, title := range request.DeployNames {
		deployID, err := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
		if err != nil || deployID <= 0 {
			writeError(w, http.StatusBadRequest, "发布配置标题映射中的发布配置 ID 无效")
			return
		}
		if _, exists := deployNames[deployID]; exists {
			writeError(w, http.StatusBadRequest, "发布配置标题映射包含重复的发布配置 ID")
			return
		}
		deployNames[deployID] = title
	}
	result, err := a.spug.CreateRelease(r.Context(), service.SpugCreateInput{
		EnvID:          request.EnvID,
		Instances:      request.Instances,
		Name:           request.Name,
		Desc:           request.Desc,
		Branch:         request.Branch,
		Commit:         request.Commit,
		Tag:            request.Tag,
		RepositoryID:   request.RepositoryID,
		DeployVersions: deployVersions,
		DeployNames:    deployNames,
		Execute:        request.Execute,
		OperationID:    request.OperationID,
		OperatorIP:     clientIP(r),
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	monitors, err := a.spugMonitor.Track(result.BatchID, request.EnvID, request.OperationID, result.Links)
	if err != nil {
		result.Warnings = append(result.Warnings, "保存发布监控任务失败: "+err.Error())
	} else {
		result.Monitors = monitors
	}
	requestIDs := make([]string, 0, len(result.Links))
	hostCount := 0
	executed := 0
	executeFailed := 0
	for _, link := range result.Links {
		if link.RequestID > 0 {
			requestIDs = append(requestIDs, strconv.FormatInt(link.RequestID, 10))
		} else {
			requestIDs = append(requestIDs, "待确认")
		}
		hostCount += len(link.HostIDs)
		if link.Executed {
			executed++
		}
		if link.ExecuteError != "" {
			executeFailed++
			a.recordAudit(r, service.AuditModuleSpug, "自动执行 Spug 发布",
				strconv.FormatInt(link.RequestID, 10),
				fmt.Sprintf("Spug 申请单号 %d 自动执行失败：%s", link.RequestID, link.ExecuteError),
				service.AuditResultFailure)
		}
	}
	requestIDText := strings.Join(requestIDs, "、")
	if requestIDText == "" {
		requestIDText = "待确认"
	}
	detail := fmt.Sprintf("Spug 申请单号 %s：已为 %d 个服务创建发布申请，目标主机 %d 台",
		requestIDText, len(result.Links), hostCount)
	if executed > 0 {
		detail += fmt.Sprintf("，已自动执行 %d 个发布申请", executed)
	}
	if executeFailed > 0 {
		detail += fmt.Sprintf("，%d 个自动执行失败", executeFailed)
	}
	if executed == 0 && executeFailed == 0 && result.AutoExecuteBlocked {
		detail += "，含需审核配置未自动执行"
	}
	a.recordAudit(r, service.AuditModuleSpug, "创建 Spug 发布申请",
		strings.Join(requestIDs, "、"), detail, service.AuditResultSuccess)
	writeOK(w, result)
}

func (a *App) getSpugRelease(w http.ResponseWriter, r *http.Request) {
	requestID, err := strconv.ParseInt(chi.URLParam(r, "requestId"), 10, 64)
	if err != nil || requestID <= 0 {
		writeError(w, http.StatusBadRequest, "发布申请 ID 无效")
		return
	}
	request, err := a.spug.Request(r.Context(), requestID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeOK(w, request)
}

func (a *App) getSpugReleaseLogs(w http.ResponseWriter, r *http.Request) {
	requestID, err := strconv.ParseInt(chi.URLParam(r, "requestId"), 10, 64)
	if err != nil || requestID <= 0 {
		writeError(w, http.StatusBadRequest, "发布申请 ID 无效")
		return
	}
	full := r.URL.Query().Get("full") == "1" || r.URL.Query().Get("full") == "true"
	logs, err := a.spug.ReleaseLogs(r.Context(), requestID, full)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeOK(w, logs)
}

func (a *App) retrySpugRelease(w http.ResponseWriter, r *http.Request) {
	requestID, err := strconv.ParseInt(chi.URLParam(r, "requestId"), 10, 64)
	if err != nil || requestID <= 0 {
		writeError(w, http.StatusBadRequest, "发布申请 ID 无效")
		return
	}
	monitor, err := a.spugMonitor.Retry(r.Context(), requestID)
	if err != nil {
		a.recordAudit(r, service.AuditModuleSpug, "补偿执行 Spug 发布",
			strconv.FormatInt(requestID, 10), "补偿执行失败："+err.Error(), service.AuditResultFailure)
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	a.recordAudit(r, service.AuditModuleSpug, "补偿执行 Spug 发布",
		strconv.FormatInt(requestID, 10),
		fmt.Sprintf("Spug 申请单号 %d：已按补偿模式重新执行，仅重试失败主机", requestID),
		service.AuditResultSuccess)
	writeOK(w, monitor)
}

func (a *App) listSpugReleaseMonitors(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	items, err := a.spugMonitor.ListRecent(limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]any{"items": items})
}

func (a *App) clearSpugReleaseMonitors(w http.ResponseWriter, r *http.Request) {
	cleared, err := a.spugMonitor.ClearFinished()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.recordAudit(r, service.AuditModuleSpug, "清空发布联动任务", fmt.Sprintf("%d 条", cleared),
		fmt.Sprintf("已清空 %d 条已结束的发布联动任务", cleared), service.AuditResultSuccess)
	writeOK(w, map[string]int64{"cleared": cleared})
}

func (a *App) getSpugReleaseBatch(w http.ResponseWriter, r *http.Request) {
	batchID := strings.TrimSpace(chi.URLParam(r, "batchId"))
	if batchID == "" {
		writeError(w, http.StatusBadRequest, "发布批次 ID 无效")
		return
	}
	items, err := a.spugMonitor.ListByBatch(batchID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, items)
}
