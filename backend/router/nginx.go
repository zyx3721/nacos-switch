package router

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/service"
)

type nginxTargetRequest struct {
	Name     string `json:"name"`
	AgentID  int64  `json:"agentId"`
	ConfPath string `json:"confPath"`
	Enabled  *bool  `json:"enabled"`
	Remark   string `json:"remark"`
}

type nginxRestoreRequest struct {
	Address    string `json:"address"`
	BackupFile string `json:"backupFile"`
}

type nginxScanMarker struct {
	Address string `json:"address"`
}

type nginxScanResult struct {
	Markers []nginxScanMarker `json:"markers"`
}

func (a *App) listNginxTargets(w http.ResponseWriter, _ *http.Request) {
	items, err := a.store.ListNginxTargets()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for index := range items {
		items[index] = a.withLiveAgentStatus(items[index])
	}
	writeOK(w, items)
}

func (a *App) getNginxTarget(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	target, err := a.store.GetNginxTarget(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, a.withLiveAgentStatus(target))
}

func (a *App) createNginxTarget(w http.ResponseWriter, r *http.Request) {
	var request nginxTargetRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	target, err := a.nginxTargetFromRequest(request, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := a.store.CreateNginxTarget(target)
	if err != nil {
		if repository.IsUniqueViolation(err, "nginx_target.name") {
			writeError(w, http.StatusConflict, fmt.Sprintf("nginx 目标名称 %s 已存在", target.Name))
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	created, _ := a.store.GetNginxTarget(id)
	created = a.withLiveAgentStatus(created)
	a.recordAudit(r, service.AuditModuleNginx, "创建 nginx 目标", created.Name,
		fmt.Sprintf("nginx 目标 %s 已创建（Agent：%s，配置文件：%s）",
			created.Name, nginxAgentLabel(created), nginxConfPathLabel(created.ConfPath)),
		service.AuditResultSuccess)
	writeOK(w, created)
}

func (a *App) updateNginxTarget(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	existing, err := a.store.GetNginxTarget(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var request nginxTargetRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	target, err := a.nginxTargetFromRequest(request, &existing)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	target.ID = id
	if err := a.store.UpdateNginxTarget(target); err != nil {
		if repository.IsUniqueViolation(err, "nginx_target.name") {
			writeError(w, http.StatusConflict, fmt.Sprintf("nginx 目标名称 %s 已存在", target.Name))
			return
		}
		writeStoreError(w, err)
		return
	}
	updated, _ := a.store.GetNginxTarget(id)
	updated = a.withLiveAgentStatus(updated)
	if changes := nginxTargetChangeItems(existing, target); len(changes) > 0 {
		a.recordAudit(r, service.AuditModuleNginx, "更新 nginx 目标", existing.Name,
			"nginx 目标 "+existing.Name+" 已更新"+service.AuditChangeSuffix(changes),
			service.AuditResultSuccess)
	}
	writeOK(w, updated)
}

func (a *App) deleteNginxTarget(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	target, _ := a.store.GetNginxTarget(id)
	if err := a.store.DeleteNginxTarget(id); err != nil {
		writeStoreError(w, err)
		return
	}
	a.recordAudit(r, service.AuditModuleNginx, "删除 nginx 目标", target.Name,
		"nginx 目标 "+target.Name+" 已删除", service.AuditResultSuccess)
	writeOK(w, map[string]bool{"deleted": true})
}

func (a *App) probeNginxTarget(w http.ResponseWriter, r *http.Request) {
	target, ok := a.requireNginxTarget(w, r)
	if !ok {
		return
	}
	payload := map[string]any{"confPath": target.ConfPath}
	a.callNginxTask(w, r, target, "probe", payload)
}

func (a *App) scanNginxTarget(w http.ResponseWriter, r *http.Request) {
	target, ok := a.requireNginxTarget(w, r)
	if !ok {
		return
	}
	payload := map[string]any{"confPath": target.ConfPath}
	a.callNginxTask(w, r, target, "scan", payload)
}

func (a *App) testNginx(w http.ResponseWriter, r *http.Request) {
	target, ok := a.requireNginxTarget(w, r)
	if !ok {
		return
	}
	a.callNginxTask(w, r, target, "test", map[string]any{})
}

func (a *App) reloadNginx(w http.ResponseWriter, r *http.Request) {
	target, ok := a.requireNginxTarget(w, r)
	if !ok {
		return
	}
	a.callNginxTask(w, r, target, "reload", map[string]any{})
}

func (a *App) listNginxChanges(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	activeOnly := r.URL.Query().Get("active") == "1"
	items, err := a.store.ListNginxChanges(id, activeOnly)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, items)
}

func (a *App) syncNginxChanges(w http.ResponseWriter, r *http.Request) {
	target, ok := a.requireNginxTarget(w, r)
	if !ok {
		return
	}
	raw, err := a.callAgent(r, target, "scan", map[string]any{"confPath": target.ConfPath})
	if err != nil {
		a.recordAudit(r, service.AuditModuleNginx, "校准 nginx 变更", target.Name,
			fmt.Sprintf("Agent %s 执行配置扫描失败：%s", nginxAgentLabel(target), err.Error()),
			service.AuditResultFailure)
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	var scan nginxScanResult
	if err := json.Unmarshal(raw, &scan); err != nil {
		a.recordAudit(r, service.AuditModuleNginx, "校准 nginx 变更", target.Name,
			"解析 Agent 扫描结果失败："+err.Error(), service.AuditResultFailure)
		writeError(w, http.StatusBadGateway, "解析 Agent 扫描结果失败: "+err.Error())
		return
	}
	addresses := make([]string, 0, len(scan.Markers))
	for _, marker := range scan.Markers {
		if strings.TrimSpace(marker.Address) != "" {
			addresses = append(addresses, strings.TrimSpace(marker.Address))
		}
	}
	reconciled, err := a.store.ReconcileNginxChanges(target.ID, addresses)
	if err != nil {
		a.recordAudit(r, service.AuditModuleNginx, "校准 nginx 变更", target.Name,
			"校准 nginx 注释记录失败："+err.Error(), service.AuditResultFailure)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.recordAudit(r, service.AuditModuleNginx, "校准 nginx 变更", target.Name,
		fmt.Sprintf("配置扫描完成，当前注释 %d 条，清理 %d 条已失效记录（Agent：%s，配置文件：%s）",
			len(addresses), reconciled, nginxAgentLabel(target), nginxConfPathLabel(target.ConfPath)),
		service.AuditResultSuccess)
	writeOK(w, map[string]int{"reconciled": int(reconciled), "markers": len(addresses)})
}

func (a *App) restoreNginx(w http.ResponseWriter, r *http.Request) {
	target, ok := a.requireNginxTarget(w, r)
	if !ok {
		return
	}
	var request nginxRestoreRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Address = strings.TrimSpace(request.Address)
	request.BackupFile = strings.TrimSpace(request.BackupFile)
	if request.Address == "" && request.BackupFile == "" {
		writeError(w, http.StatusBadRequest, "请提供要恢复的地址或备份文件")
		return
	}

	if request.BackupFile != "" {
		payload := map[string]any{"confPath": target.ConfPath, "backupFile": request.BackupFile}
		raw, err := a.callAgent(r, target, "restore_backup", payload)
		if err != nil {
			a.recordAudit(r, service.AuditModuleNginx, "从备份恢复 nginx", target.Name,
				fmt.Sprintf("备份文件 %s 恢复失败：%s", request.BackupFile, err.Error()),
				service.AuditResultFailure)
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		a.recordAudit(r, service.AuditModuleNginx, "从备份恢复 nginx", target.Name,
			"备份文件 "+request.BackupFile+" 恢复完成", service.AuditResultSuccess)
		var result any
		_ = json.Unmarshal(raw, &result)
		writeOK(w, result)
		return
	}

	payload := map[string]any{
		"confPath": target.ConfPath, "address": request.Address,
	}
	raw, err := a.callAgent(r, target, "enable", payload)
	if err != nil {
		a.recordAudit(r, service.AuditModuleNginx, "恢复 nginx 注释", target.Name,
			fmt.Sprintf("地址 %s 恢复失败：%s", request.Address, err.Error()),
			service.AuditResultFailure)
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	var result service.NginxTaskResult
	if err := json.Unmarshal(raw, &result); err != nil {
		writeError(w, http.StatusBadGateway, "解析 Agent 结果失败: "+err.Error())
		return
	}
	if !result.Changed {
		message := strings.TrimSpace(result.Message)
		if message == "" {
			message = "未找到该地址的注释标记"
		}
		a.recordAudit(r, service.AuditModuleNginx, "恢复 nginx 注释", target.Name,
			fmt.Sprintf("地址 %s 恢复失败：%s", request.Address, message), service.AuditResultFailure)
		writeError(w, http.StatusConflict, message)
		return
	}
	_ = a.store.RestoreNginxChangeByAddress(target.ID, request.Address)
	a.recordAudit(r, service.AuditModuleNginx, "恢复 nginx 注释", target.Name,
		"地址 "+request.Address+" 恢复完成", service.AuditResultSuccess)
	writeOK(w, result)
}

func (a *App) requireNginxTarget(w http.ResponseWriter, r *http.Request) (domain.NginxTarget, bool) {
	id, ok := parseID(w, r)
	if !ok {
		return domain.NginxTarget{}, false
	}
	target, err := a.store.GetNginxTarget(id)
	if err != nil {
		writeStoreError(w, err)
		return domain.NginxTarget{}, false
	}
	if !target.Enabled {
		writeError(w, http.StatusConflict, "nginx 目标已停用")
		return domain.NginxTarget{}, false
	}
	return target, true
}

func (a *App) callNginxTask(w http.ResponseWriter, r *http.Request, target domain.NginxTarget, taskType string, payload map[string]any) {
	action := nginxTaskAction(taskType)
	raw, err := a.callAgent(r, target, taskType, payload)
	if err != nil {
		a.recordAudit(r, service.AuditModuleNginx, action, target.Name,
			fmt.Sprintf("Agent %s 执行失败：%s", nginxAgentLabel(target), err.Error()),
			service.AuditResultFailure)
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	var result any
	if err := json.Unmarshal(raw, &result); err != nil {
		a.recordAudit(r, service.AuditModuleNginx, action, target.Name,
			"解析 Agent 结果失败："+err.Error(), service.AuditResultFailure)
		writeError(w, http.StatusBadGateway, "解析 Agent 结果失败: "+err.Error())
		return
	}
	a.recordAudit(r, service.AuditModuleNginx, action, target.Name,
		nginxTaskSuccessDetail(taskType, target), service.AuditResultSuccess)
	writeOK(w, result)
}

func nginxTaskAction(taskType string) string {
	switch taskType {
	case "probe":
		return "探测 nginx 目标"
	case "scan":
		return "解析 nginx 配置"
	case "test":
		return "校验 nginx 配置"
	case "reload":
		return "重载 nginx"
	default:
		return "执行 nginx 任务"
	}
}

func nginxTaskSuccessDetail(taskType string, target domain.NginxTarget) string {
	label := map[string]string{
		"probe":  "探测完成",
		"scan":   "配置解析完成",
		"test":   "nginx -t 校验通过",
		"reload": "nginx 重载完成",
	}[taskType]
	if label == "" {
		label = "执行完成"
	}
	return fmt.Sprintf("%s（Agent：%s，配置文件：%s）", label, nginxAgentLabel(target), nginxConfPathLabel(target.ConfPath))
}

func (a *App) callAgent(r *http.Request, target domain.NginxTarget, taskType string, payload map[string]any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	raw, err := a.agents.CallTask(ctx, target.AgentID, taskType, payload, clientIP(r))
	return raw, err
}

// isAbsoluteNginxPath 判断 Linux 与 Windows 风格的绝对路径。
func isAbsoluteNginxPath(value string) bool {
	if path.IsAbs(value) {
		return true
	}
	if len(value) >= 3 && value[1] == ':' && (value[2] == '/' || value[2] == '\\') {
		first := value[0]
		return (first >= 'A' && first <= 'Z') || (first >= 'a' && first <= 'z')
	}
	return false
}

func (a *App) nginxTargetFromRequest(request nginxTargetRequest, existing *domain.NginxTarget) (domain.NginxTarget, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" {
		return domain.NginxTarget{}, errors.New("目标名称不能为空")
	}
	if request.AgentID <= 0 {
		return domain.NginxTarget{}, errors.New("请选择 Agent")
	}
	agent, err := a.store.GetAgent(request.AgentID)
	if err != nil {
		return domain.NginxTarget{}, errors.New("所选 Agent 不存在")
	}
	if !agent.HasRole("nginx") {
		return domain.NginxTarget{}, errors.New("所选 Agent 不具备 nginx 角色，不能用于 nginx 目标")
	}
	confPath := strings.TrimSpace(request.ConfPath)
	if confPath == "" {
		return domain.NginxTarget{}, errors.New("nginx 配置文件路径不能为空")
	}
	paths := make([]string, 0)
	for _, line := range strings.Split(confPath, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !isAbsoluteNginxPath(line) {
			return domain.NginxTarget{}, errors.New("nginx 配置文件必须是绝对路径")
		}
		paths = append(paths, line)
	}
	if len(paths) == 0 {
		return domain.NginxTarget{}, errors.New("nginx 配置文件路径不能为空")
	}
	confPath = strings.Join(paths, "\n")
	enabled := true
	if request.Enabled != nil {
		enabled = *request.Enabled
	} else if existing != nil {
		enabled = existing.Enabled
	}
	return domain.NginxTarget{
		Name:     name,
		AgentID:  request.AgentID,
		ConfPath: confPath,
		Enabled:  enabled,
		Remark:   strings.TrimSpace(request.Remark),
	}, nil
}

func (a *App) withLiveAgentStatus(target domain.NginxTarget) domain.NginxTarget {
	if a.agents.Online(target.AgentID) {
		target.AgentStatus = "online"
	} else {
		target.AgentStatus = "offline"
	}
	return target
}

func nginxAgentLabel(target domain.NginxTarget) string {
	if name := strings.TrimSpace(target.AgentName); name != "" {
		return name
	}
	return fmt.Sprintf("#%d", target.AgentID)
}

func nginxConfPathLabel(confPath string) string {
	lines := strings.Split(strings.ReplaceAll(confPath, "\r\n", "\n"), "\n")
	paths := make([]string, 0, len(lines))
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			paths = append(paths, trimmed)
		}
	}
	return strings.Join(paths, "、")
}

func nginxTargetChangeItems(before, after domain.NginxTarget) []string {
	changes := make([]string, 0, 5)
	if before.Name != after.Name {
		changes = append(changes, "名称")
	}
	if before.AgentID != after.AgentID {
		changes = append(changes, "Agent")
	}
	if before.ConfPath != after.ConfPath {
		changes = append(changes, "配置文件")
	}
	if before.Enabled != after.Enabled {
		changes = append(changes, "启用")
	}
	if before.Remark != after.Remark {
		changes = append(changes, "备注")
	}
	return changes
}
