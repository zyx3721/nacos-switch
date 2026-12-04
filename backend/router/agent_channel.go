package router

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	"nacos-switch-backend/internal/service"
)

var agentUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

func (a *App) agentHeartbeat(w http.ResponseWriter, r *http.Request) {
	var request service.HeartbeatRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := a.agents.AuthenticateToken(agentTokenFromRequest(r), request.Hostname); err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	if strings.TrimSpace(request.IP) == "" {
		request.IP = clientIP(r)
	}
	agentID, err := a.agents.Heartbeat(request)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]any{"agentId": agentID, "serverTime": timeNow(), "heartbeatSec": 30})
}

func (a *App) agentWebSocket(w http.ResponseWriter, r *http.Request) {
	uuid := strings.TrimSpace(r.URL.Query().Get("uuid"))
	hostname := strings.TrimSpace(r.URL.Query().Get("hostname"))
	if uuid == "" {
		writeError(w, http.StatusBadRequest, "缺少 Agent 机器标识")
		return
	}
	if err := a.agents.AuthenticateToken(agentTokenFromRequest(r), hostname); err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	agent, err := a.store.GetAgentByUUID(uuid)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Agent 尚未上报心跳")
		return
	}
	connection, err := agentUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	_ = a.store.HeartbeatAgent(agent.ID, agent.Version, clientIP(r), agent.Hostname, agent.Platform, agent.Arch)
	a.hub.ServeWS(agent.ID, connection)
	if !a.hub.Online(agent.ID) {
		_ = a.store.MarkAgentOffline(agent.ID)
	}
}

func (a *App) agentDownload(w http.ResponseWriter, r *http.Request) {
	if err := a.agents.AuthenticateToken(agentTokenFromRequest(r), ""); err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	binary, err := a.resolveBinary(r.URL.Query().Get("platform"), r.URL.Query().Get("arch"), r.URL.Query().Get("version"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	a.serveBinary(w, binary)
}

func (a *App) agentTaskResult(w http.ResponseWriter, r *http.Request) {
	if err := a.agents.AuthenticateToken(agentTokenFromRequest(r), ""); err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	uuid := strings.TrimSpace(r.URL.Query().Get("uuid"))
	agent, err := a.store.GetAgentByUUID(uuid)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Agent 尚未上报心跳")
		return
	}
	agentID := agent.ID
	taskKey := strings.TrimSpace(chi.URLParam(r, "key"))
	if taskKey == "" {
		writeError(w, http.StatusBadRequest, "缺少任务键")
		return
	}
	task, err := a.store.GetAgentTaskByKey(taskKey)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if task.AgentID != agentID {
		writeError(w, http.StatusForbidden, "任务不属于当前 Agent")
		return
	}
	var request struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	status := "success"
	if !request.OK {
		status = "failed"
	}
	_ = a.store.FinishAgentTask(taskKey, status, string(request.Result), request.Error)
	a.hub.Deliver(taskKey, request.OK, request.Result, request.Error)
	writeOK(w, map[string]bool{"accepted": true})
}

func agentTokenFromRequest(r *http.Request) string {
	token := strings.TrimSpace(r.Header.Get("X-Agent-Token"))
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	return token
}
