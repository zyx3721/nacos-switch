package router

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/service"
)

var agentTokenPattern = regexp.MustCompile(`^[A-Za-z0-9._~!@#$%^&*+=:-]{16,128}$`)

type createAgentTokenRequest struct {
	Name     string `json:"name"`
	Hostname string `json:"hostname"`
	Token    string `json:"token"`
}

type updateAgentTokenRequest struct {
	Name     *string `json:"name"`
	Hostname *string `json:"hostname"`
	Enabled  *bool   `json:"enabled"`
}

func (a *App) listAgentTokens(w http.ResponseWriter, _ *http.Request) {
	items, err := a.store.ListAgentTokens()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, items)
}

func (a *App) createAgentToken(w http.ResponseWriter, r *http.Request) {
	var request createAgentTokenRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	name := strings.TrimSpace(request.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "令牌名称不能为空")
		return
	}
	hostname := strings.TrimSpace(request.Hostname)
	token := strings.TrimSpace(request.Token)
	if token == "" {
		buffer := make([]byte, 24)
		if _, err := rand.Read(buffer); err != nil {
			writeError(w, http.StatusInternalServerError, "生成令牌失败")
			return
		}
		token = hex.EncodeToString(buffer)
	} else if !agentTokenPattern.MatchString(token) {
		writeError(w, http.StatusBadRequest, "自定义令牌需 16-128 位，仅限字母、数字与常见符号")
		return
	}
	exists, err := a.store.AgentTokenExists(token)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if exists {
		writeError(w, http.StatusConflict, "令牌已存在，请更换")
		return
	}
	id, err := a.store.CreateAgentToken(domain.AgentToken{
		Name:     name,
		Token:    token,
		Hostname: hostname,
		Enabled:  true,
	})
	if err != nil {
		if repository.IsUniqueViolation(err, "agent_token.token") {
			writeError(w, http.StatusConflict, "令牌已存在，请更换")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	item, err := a.store.GetAgentToken(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.recordAudit(r, service.AuditModuleAgents, "创建 Agent 令牌", item.Name,
		"Agent 令牌 "+item.Name+" 已创建", service.AuditResultSuccess)
	writeOK(w, item)
}

func (a *App) updateAgentToken(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var request updateAgentTokenRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	item, err := a.store.GetAgentToken(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	name := item.Name
	if request.Name != nil {
		name = strings.TrimSpace(*request.Name)
		if name == "" {
			writeError(w, http.StatusBadRequest, "令牌名称不能为空")
			return
		}
	}
	hostname := item.Hostname
	if request.Hostname != nil {
		hostname = strings.TrimSpace(*request.Hostname)
	}
	enabled := item.Enabled
	if request.Enabled != nil {
		enabled = *request.Enabled
	}
	if err := a.store.UpdateAgentToken(id, name, hostname, enabled); err != nil {
		writeStoreError(w, err)
		return
	}
	nameChanged := name != item.Name
	hostChanged := hostname != item.Hostname
	enabledChanged := enabled != item.Enabled
	if enabledChanged && !nameChanged && !hostChanged {
		action := "启用 Agent 令牌"
		state := "已启用"
		if !enabled {
			action = "停用 Agent 令牌"
			state = "已停用"
		}
		a.recordAudit(r, service.AuditModuleAgents, action, item.Name,
			"Agent 令牌 "+item.Name+" "+state, service.AuditResultSuccess)
	} else if changes := service.AgentTokenChangeItems(item, domain.AgentToken{
		Name: name, Hostname: hostname, Enabled: enabled,
	}); changes != "" {
		a.recordAudit(r, service.AuditModuleAgents, "更新 Agent 令牌", item.Name,
			"Agent 令牌 "+item.Name+" 已更新"+changes, service.AuditResultSuccess)
	}
	updated, err := a.store.GetAgentToken(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, updated)
}

func (a *App) deleteAgentToken(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	item, err := a.store.GetAgentToken(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if err := a.store.DeleteAgentToken(id); err != nil {
		writeStoreError(w, err)
		return
	}
	a.recordAudit(r, service.AuditModuleAgents, "删除 Agent 令牌", item.Name,
		"Agent 令牌 "+item.Name+" 已删除", service.AuditResultSuccess)
	writeOK(w, map[string]bool{"deleted": true})
}
