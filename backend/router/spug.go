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
	BaseURL      string `json:"baseUrl"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	Version      string `json:"version"`
	Enabled      bool   `json:"enabled"`
	CacheMinutes int    `json:"cacheMinutes"`
}

type spugPreviewRequest struct {
	EnvID     int64            `json:"envId"`
	Instances []nacos.Instance `json:"instances"`
}

type spugCreateRequest struct {
	EnvID        int64            `json:"envId"`
	Instances    []nacos.Instance `json:"instances"`
	Name         string           `json:"name"`
	Desc         string           `json:"desc"`
	Branch       string           `json:"branch"`
	Commit       string           `json:"commit"`
	Tag          string           `json:"tag"`
	RepositoryID int64            `json:"repositoryId"`
	Execute      bool             `json:"execute"`
	OperationID  int64            `json:"operationId"`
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
		BaseURL:      request.BaseURL,
		Username:     request.Username,
		Password:     request.Password,
		Version:      request.Version,
		Enabled:      request.Enabled,
		CacheMinutes: request.CacheMinutes,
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
			service.SpugConnectionAuditDetail(changes, cfg.Version, cfg.CacheMinutes),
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
		BaseURL:      request.BaseURL,
		Username:     request.Username,
		Password:     request.Password,
		Version:      request.Version,
		Enabled:      request.Enabled,
		CacheMinutes: request.CacheMinutes,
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
	result, err := a.spug.Preview(r.Context(), request.EnvID, request.Instances)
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
	result, err := a.spug.CreateRelease(r.Context(), service.SpugCreateInput{
		EnvID:        request.EnvID,
		Instances:    request.Instances,
		Name:         request.Name,
		Desc:         request.Desc,
		Branch:       request.Branch,
		Commit:       request.Commit,
		Tag:          request.Tag,
		RepositoryID: request.RepositoryID,
		Execute:      request.Execute,
		OperationID:  request.OperationID,
		OperatorIP:   clientIP(r),
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	requestIDs := make([]string, 0, len(result.Links))
	hostCount := 0
	for _, link := range result.Links {
		if link.RequestID > 0 {
			requestIDs = append(requestIDs, strconv.FormatInt(link.RequestID, 10))
		} else {
			requestIDs = append(requestIDs, "待确认")
		}
		hostCount += len(link.HostIDs)
	}
	requestIDText := strings.Join(requestIDs, "、")
	if requestIDText == "" {
		requestIDText = "待确认"
	}
	a.recordAudit(r, service.AuditModuleSpug, "创建 Spug 发布申请",
		strings.Join(requestIDs, "、"),
		fmt.Sprintf("Spug 申请单号 %s：已为 %d 个服务创建发布申请，目标主机 %d 台", requestIDText, len(result.Links), hostCount),
		service.AuditResultSuccess)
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
