package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
)

// AgentService 负责 Agent 注册、认证、任务下发与自动更新。
type AgentService struct {
	store       *repository.Store
	hub         *AgentHub
	autoUpdate  bool
	taskTimeout time.Duration
	mu          sync.Mutex
	updating    map[int64]string
}

// NewAgentService 创建 Agent 服务。
func NewAgentService(store *repository.Store, hub *AgentHub, autoUpdate bool, taskTimeout time.Duration) *AgentService {
	return &AgentService{
		store:       store,
		hub:         hub,
		autoUpdate:  autoUpdate,
		taskTimeout: taskTimeout,
		updating:    make(map[int64]string),
	}
}

// HeartbeatRequest 是 Agent 心跳上报。
type HeartbeatRequest struct {
	UUID        string            `json:"uuid"`
	Hostname    string            `json:"hostname"`
	Platform    string            `json:"platform"`
	Arch        string            `json:"arch"`
	Version     string            `json:"version"`
	IP          string            `json:"ip"`
	Role        string            `json:"role"`
	Roles       []string          `json:"roles"`
	ServiceLogs map[string]string `json:"serviceLogs"`
	LogPath     string            `json:"logPath"`
	LogPaths    []string          `json:"logPaths"`
	IPs         []string          `json:"ips"`
}

// ErrServiceAgentNotFound 表示没有找到实例 IP 对应的 service Agent。
var ErrServiceAgentNotFound = errors.New("未找到实例服务 Agent")

// EnsureAgentTokens 初始化注册令牌，环境变量令牌优先。
func EnsureAgentTokens(store *repository.Store, configured string) error {
	configured = strings.TrimSpace(configured)
	if configured != "" {
		exists, err := store.AgentTokenExists(configured)
		if err != nil {
			return err
		}
		if !exists {
			if _, err := store.CreateAgentToken(domain.AgentToken{
				Name:     "环境变量令牌",
				Token:    configured,
				Hostname: "",
				Enabled:  true,
			}); err != nil {
				return err
			}
		}
	}

	count, err := store.CountAgentTokens()
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err = store.CreateAgentToken(domain.AgentToken{
		Name:     "默认令牌",
		Token:    randomToken(),
		Hostname: "",
		Enabled:  true,
	})
	return err
}

// AuthenticateToken 校验服务端注册令牌并刷新最后使用时间。
func (s *AgentService) AuthenticateToken(token, hostname string) error {
	record, err := s.store.FindEnabledAgentToken(strings.TrimSpace(token))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return errors.New("Agent 注册令牌无效")
		}
		return err
	}
	boundHostname := strings.TrimSpace(record.Hostname)
	if boundHostname != "" && strings.TrimSpace(hostname) != "" && !strings.EqualFold(boundHostname, strings.TrimSpace(hostname)) {
		return errors.New("注册令牌与当前主机名不匹配")
	}
	_ = s.store.TouchAgentToken(record.ID, repository.Now())
	return nil
}

// Heartbeat 按机器标识刷新 Agent 并触发自动更新检查。
func (s *AgentService) Heartbeat(request HeartbeatRequest) (int64, error) {
	if strings.TrimSpace(request.UUID) == "" {
		return 0, errors.New("缺少 Agent 机器标识")
	}
	roles, err := normalizeAgentRoles(request.Roles, request.Role)
	if err != nil {
		return 0, err
	}
	serviceLogs, err := normalizeServiceLogs(request.ServiceLogs)
	if err != nil {
		return 0, err
	}
	logPaths, err := normalizeLogPaths(request.LogPaths, request.LogPath)
	if err != nil {
		return 0, err
	}
	if hasAgentRole(roles, "service") {
		if len(serviceLogs) > 0 {
			logPaths = flattenServiceLogs(serviceLogs)
		}
	} else {
		serviceLogs = nil
	}
	if hasAgentRole(roles, "service") && len(serviceLogs) == 0 && len(logPaths) == 0 {
		return 0, errors.New("实例服务 Agent 必须上报至少一个日志路径")
	}
	agentID, err := s.store.UpsertAgentHeartbeat(domain.Agent{
		UUID:        strings.TrimSpace(request.UUID),
		Hostname:    strings.TrimSpace(request.Hostname),
		Platform:    strings.ToLower(strings.TrimSpace(request.Platform)),
		Arch:        strings.ToLower(strings.TrimSpace(request.Arch)),
		Version:     strings.TrimSpace(request.Version),
		IP:          strings.TrimSpace(request.IP),
		Role:        primaryAgentRole(roles),
		Roles:       roles,
		ServiceLogs: serviceLogs,
		LogPaths:    logPaths,
		IPs:         normalizeAgentIPs(request.IPs),
		AutoUpdate:  true,
	})
	if err != nil {
		return 0, err
	}
	agent, err := s.store.GetAgent(agentID)
	if err != nil {
		return agentID, nil
	}
	if s.shouldAutoUpdate(agent) {
		go func(target domain.Agent) {
			updateCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if err := s.PushUpdate(updateCtx, target.ID, target.IP, false); err != nil {
				return
			}
			binary, err := s.store.LatestAgentBinary(target.Platform, target.Arch)
			if err != nil {
				return
			}
			name := strings.TrimSpace(target.Hostname)
			if name == "" {
				name = fmt.Sprintf("#%d", target.ID)
			}
			detail := AgentPushAuditDetail(target.Platform, []string{binary.Version},
				[]string{firstNonEmptyValue(target.IP, name)}, nil, nil)
			if err := s.store.AddAudit(domain.AuditLog{
				Module: AuditModuleAgents, IP: target.IP, Action: "推送 Agent 二进制",
				Target: "Agent " + binary.Version, Detail: detail, Result: AuditResultSuccess,
			}); err != nil {
				log.Printf("write agent push audit failed: %v", err)
			}
		}(agent)
	}
	return agentID, nil
}

// CallTask 记录任务并通过 WebSocket 下发，等待回执。
func (s *AgentService) CallTask(ctx context.Context, agentID int64, taskType string, payload any, operatorIP string) (json.RawMessage, error) {
	return s.callTask(ctx, agentID, taskType, payload, operatorIP, s.taskTimeoutValue())
}

// CallTaskWithTimeout 按指定超时下发任务。
func (s *AgentService) CallTaskWithTimeout(ctx context.Context, agentID int64, taskType string, payload any, operatorIP string, timeout time.Duration) (json.RawMessage, error) {
	if timeout <= 0 {
		timeout = s.taskTimeoutValue()
	}
	return s.callTask(ctx, agentID, taskType, payload, operatorIP, timeout)
}

func (s *AgentService) callTask(ctx context.Context, agentID int64, taskType string, payload any, operatorIP string, timeout time.Duration) (json.RawMessage, error) {
	payloadRaw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	task := domain.AgentTask{
		TaskKey:    randomToken(),
		AgentID:    agentID,
		Type:       taskType,
		Payload:    string(payloadRaw),
		OperatorIP: operatorIP,
	}
	if err := s.store.CreateAgentTask(task); err != nil {
		return nil, err
	}
	_ = s.store.MarkAgentTaskRunning(task.TaskKey)
	result, err := s.hub.Call(ctx, agentID, task.TaskKey, taskType, payload, timeout)
	if err != nil {
		_ = s.store.FinishAgentTask(task.TaskKey, "failed", "", err.Error())
		return nil, err
	}
	_ = s.store.FinishAgentTask(task.TaskKey, "success", string(result), "")
	return result, nil
}

// FindServiceAgentByIP 按实例 IP 查找在线的实例服务 Agent。
func (s *AgentService) FindServiceAgentByIP(ip string) (domain.Agent, error) {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return domain.Agent{}, ErrServiceAgentNotFound
	}
	agents, err := s.store.ListAgents()
	if err != nil {
		return domain.Agent{}, err
	}
	var best *domain.Agent
	matches := 0
	for index := range agents {
		agent := agents[index]
		if !agent.HasRole("service") || agent.Status != "online" {
			continue
		}
		matched := agent.IP == ip
		if !matched {
			for _, value := range agent.IPs {
				if value == ip {
					matched = true
					break
				}
			}
		}
		if !matched {
			continue
		}
		matches++
		if best == nil || agent.LastSeenAt > best.LastSeenAt {
			best = &agent
		}
	}
	if best == nil {
		return domain.Agent{}, ErrServiceAgentNotFound
	}
	if matches > 1 {
		log.Printf("multiple service agents match ip %s; using agent %d", ip, best.ID)
	}
	return *best, nil
}

// normalizeAgentRoles 规范化新旧心跳中的角色并校验合法性。
func normalizeAgentRoles(roles []string, legacy string) ([]string, error) {
	values := roles
	if len(values) == 0 {
		if strings.TrimSpace(legacy) == "" {
			values = []string{"nginx"}
		} else {
			values = []string{legacy}
		}
	}
	seen := make(map[string]bool, 2)
	for _, value := range values {
		role := strings.ToLower(strings.TrimSpace(value))
		if role == "" {
			continue
		}
		if role != "nginx" && role != "service" {
			return nil, errors.New("Agent 角色必须是 nginx 或 service")
		}
		seen[role] = true
	}
	if len(seen) == 0 {
		return nil, errors.New("Agent 角色不能为空")
	}
	result := make([]string, 0, 2)
	if seen["nginx"] {
		result = append(result, "nginx")
	}
	if seen["service"] {
		result = append(result, "service")
	}
	return result, nil
}

// primaryAgentRole 返回兼容旧协议的主角色。
func primaryAgentRole(roles []string) string {
	if hasAgentRole(roles, "nginx") {
		return "nginx"
	}
	return "service"
}

// hasAgentRole 判断角色集合是否包含指定角色。
func hasAgentRole(roles []string, role string) bool {
	for _, value := range roles {
		if value == role {
			return true
		}
	}
	return false
}

func normalizeServiceLogs(logs map[string]string) (map[string]string, error) {
	if len(logs) == 0 {
		return nil, nil
	}
	result := make(map[string]string, len(logs))
	for service, path := range logs {
		service = strings.TrimSpace(service)
		if service == "" {
			return nil, errors.New("serviceLogs 中的服务名不能为空")
		}
		if len(service) > 128 {
			return nil, fmt.Errorf("serviceLogs 服务名过长: %s", service)
		}
		if _, exists := result[service]; exists {
			return nil, fmt.Errorf("serviceLogs 服务名重复: %s", service)
		}
		path = strings.TrimSpace(path)
		if path == "" {
			return nil, fmt.Errorf("服务 %s 的日志路径不能为空", service)
		}
		if !isAbsoluteLogPath(path) {
			return nil, fmt.Errorf("服务 %s 的日志路径必须是绝对路径: %s", service, path)
		}
		if strings.Contains(path, "..") {
			return nil, fmt.Errorf("服务 %s 的日志路径不能包含 ..: %s", service, path)
		}
		if len(path) > 1024 {
			return nil, fmt.Errorf("服务 %s 的日志路径过长", service)
		}
		result[service] = path
	}
	return result, nil
}

func flattenServiceLogs(logs map[string]string) []string {
	if len(logs) == 0 {
		return nil
	}
	services := make([]string, 0, len(logs))
	for service := range logs {
		services = append(services, service)
	}
	sort.Strings(services)
	paths := make([]string, 0, len(services))
	for _, service := range services {
		paths = append(paths, logs[service])
	}
	return paths
}

func normalizeLogPaths(paths []string, single string) ([]string, error) {
	result := make([]string, 0, len(paths))
	seen := make(map[string]bool)
	appendPath := func(value string) error {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			return nil
		}
		if !isAbsoluteLogPath(value) {
			return fmt.Errorf("日志路径必须是绝对路径: %s", value)
		}
		if strings.Contains(value, "..") {
			return fmt.Errorf("日志路径不能包含 ..: %s", value)
		}
		if len(value) > 1024 {
			return fmt.Errorf("日志路径过长")
		}
		seen[value] = true
		result = append(result, value)
		return nil
	}
	for _, value := range paths {
		if err := appendPath(value); err != nil {
			return nil, err
		}
	}
	if len(result) == 0 && strings.TrimSpace(single) != "" {
		normalized := strings.NewReplacer("\r\n", "\n", "\r", "\n", ",", "\n").Replace(single)
		for _, value := range strings.Split(normalized, "\n") {
			if err := appendPath(value); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

// isAbsoluteLogPath 判断 Linux 与 Windows 风格的绝对路径。
func isAbsoluteLogPath(value string) bool {
	if strings.HasPrefix(value, "/") {
		return true
	}
	if len(value) >= 3 && value[1] == ':' && (value[2] == '/' || value[2] == '\\') {
		first := value[0]
		return (first >= 'A' && first <= 'Z') || (first >= 'a' && first <= 'z')
	}
	return false
}

func normalizeAgentIPs(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]bool)
	for _, value := range values {
		ip := net.ParseIP(strings.TrimSpace(value))
		if ip == nil || seen[ip.String()] {
			continue
		}
		seen[ip.String()] = true
		result = append(result, ip.String())
		if len(result) >= 16 {
			break
		}
	}
	return result
}

// PushUpdate 向指定 Agent 推送最新二进制。
func (s *AgentService) PushUpdate(ctx context.Context, agentID int64, operatorIP string, force bool) error {
	agent, err := s.store.GetAgent(agentID)
	if err != nil {
		return err
	}
	binary, err := s.store.LatestAgentBinary(agent.Platform, agent.Arch)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return errors.New("尚未上传该平台与架构的 Agent 二进制")
		}
		return err
	}
	if !force && compareVersions(binary.Version, agent.Version) <= 0 {
		return fmt.Errorf("Agent 已是较新版本（当前 %s，最新 %s）", agent.Version, binary.Version)
	}
	if !s.hub.Online(agentID) {
		return ErrAgentOffline
	}

	s.mu.Lock()
	if s.updating[agentID] == binary.Version {
		s.mu.Unlock()
		return nil
	}
	s.updating[agentID] = binary.Version
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.updating, agentID)
		s.mu.Unlock()
	}()

	payload := map[string]any{
		"version":     binary.Version,
		"sha256":      binary.SHA256,
		"size":        binary.Size,
		"downloadUrl": fmt.Sprintf("/api/agent/download?platform=%s&arch=%s&version=%s", agent.Platform, agent.Arch, binary.Version),
	}
	_, err = s.CallTask(ctx, agentID, "update", payload, operatorIP)
	return err
}

// Online 返回 Agent 是否存在活动 WebSocket 连接。
func (s *AgentService) Online(agentID int64) bool {
	return s.hub.Online(agentID)
}

// LatestForAgent 返回 Agent 平台架构下最新二进制与是否有更新。
func (s *AgentService) LatestForAgent(agent domain.Agent) (*domain.AgentBinary, bool, error) {
	binary, err := s.store.LatestAgentBinary(agent.Platform, agent.Arch)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return &binary, compareVersions(binary.Version, agent.Version) > 0, nil
}

func (s *AgentService) shouldAutoUpdate(agent domain.Agent) bool {
	if !s.hub.Online(agent.ID) {
		return false
	}
	if !agent.AutoUpdate && !s.autoUpdate {
		return false
	}
	binary, err := s.store.LatestAgentBinary(agent.Platform, agent.Arch)
	if err != nil {
		return false
	}
	return compareVersions(binary.Version, agent.Version) > 0
}

func (s *AgentService) taskTimeoutValue() time.Duration {
	if s.taskTimeout > 0 {
		return s.taskTimeout
	}
	return 30 * time.Second
}

func randomToken() string {
	buffer := make([]byte, 24)
	if _, err := rand.Read(buffer); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buffer)
}

// compareVersions 比较形如 1.2.3 的版本号。
func compareVersions(left, right string) int {
	parse := func(value string) []int {
		value = strings.TrimPrefix(strings.TrimSpace(value), "v")
		parts := strings.FieldsFunc(value, func(r rune) bool { return r == '.' || r == '-' || r == '+' })
		result := make([]int, 0, len(parts))
		for _, part := range parts {
			number, _ := strconv.Atoi(part)
			result = append(result, number)
		}
		return result
	}
	a, b := parse(left), parse(right)
	length := len(a)
	if len(b) > length {
		length = len(b)
	}
	for index := 0; index < length; index++ {
		var x, y int
		if index < len(a) {
			x = a[index]
		}
		if index < len(b) {
			y = b[index]
		}
		if x > y {
			return 1
		}
		if x < y {
			return -1
		}
	}
	return 0
}
