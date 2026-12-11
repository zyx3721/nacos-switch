package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"nacos-switch-backend/internal/domain"
)

// ListAgents 返回全部 Agent。
func (s *Store) ListAgents() ([]domain.Agent, error) {
	rows, err := s.db.Query(`SELECT id,agent_uuid,hostname,platform,arch,version,ip,role,roles,log_path,ips,status,auto_update,last_seen_at,created_at,updated_at
		FROM agent ORDER BY hostname, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.Agent, 0)
	for rows.Next() {
		agent, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, agent)
	}
	return result, rows.Err()
}

// GetAgent 按 ID 读取 Agent。
func (s *Store) GetAgent(id int64) (domain.Agent, error) {
	row := s.db.QueryRow(`SELECT id,agent_uuid,hostname,platform,arch,version,ip,role,roles,log_path,ips,status,auto_update,last_seen_at,created_at,updated_at
		FROM agent WHERE id=?`, id)
	agent, err := scanAgent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Agent{}, ErrNotFound
	}
	return agent, err
}

// GetAgentByUUID 按 UUID 读取 Agent。
func (s *Store) GetAgentByUUID(uuid string) (domain.Agent, error) {
	row := s.db.QueryRow(`SELECT id,agent_uuid,hostname,platform,arch,version,ip,role,roles,log_path,ips,status,auto_update,last_seen_at,created_at,updated_at
		FROM agent WHERE agent_uuid=?`, uuid)
	agent, err := scanAgent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Agent{}, ErrNotFound
	}
	return agent, err
}

// UpsertAgentHeartbeat 按 UUID 新增或刷新 Agent 心跳，返回记录 ID。
func (s *Store) UpsertAgentHeartbeat(agent domain.Agent) (int64, error) {
	now := Now()
	logPath := strings.Join(agent.LogPaths, "\n")
	if len(agent.ServiceLogs) > 0 {
		raw, err := json.Marshal(agent.ServiceLogs)
		if err != nil {
			return 0, err
		}
		logPath = string(raw)
	}
	ips := ""
	if len(agent.IPs) > 0 {
		raw, err := json.Marshal(agent.IPs)
		if err != nil {
			return 0, err
		}
		ips = string(raw)
	}
	roles := ""
	if len(agent.Roles) > 0 {
		raw, err := json.Marshal(agent.Roles)
		if err != nil {
			return 0, err
		}
		roles = string(raw)
	}
	_, err := s.db.Exec(`INSERT INTO agent(agent_uuid,hostname,platform,arch,version,ip,role,roles,log_path,ips,status,auto_update,last_seen_at,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,'online',?,?,?,?)
		ON CONFLICT(agent_uuid) DO UPDATE SET
			hostname=excluded.hostname, platform=excluded.platform, arch=excluded.arch, version=excluded.version,
			ip=excluded.ip, role=excluded.role, roles=excluded.roles, log_path=excluded.log_path, ips=excluded.ips, status='online',
			last_seen_at=excluded.last_seen_at, updated_at=excluded.updated_at`,
		agent.UUID, agent.Hostname, agent.Platform, agent.Arch, agent.Version, agent.IP,
		agent.Role, roles, logPath, ips, BoolInt(agent.AutoUpdate), now, now, now)
	if err != nil {
		return 0, err
	}
	return s.GetAgentIDByUUID(agent.UUID)
}

// GetAgentIDByUUID 按 UUID 查询 Agent ID。
func (s *Store) GetAgentIDByUUID(uuid string) (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM agent WHERE agent_uuid=?`, uuid).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// HeartbeatAgent 更新 Agent 心跳信息。
func (s *Store) HeartbeatAgent(id int64, version, ip, hostname, platform, arch string) error {
	result, err := s.db.Exec(`UPDATE agent SET version=?,ip=?,hostname=?,platform=?,arch=?,status='online',last_seen_at=?,updated_at=? WHERE id=?`,
		version, ip, hostname, platform, arch, Now(), Now(), id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkAgentOffline 将指定 Agent 标记为离线。
func (s *Store) MarkAgentOffline(id int64) error {
	_, err := s.db.Exec(`UPDATE agent SET status='offline',updated_at=? WHERE id=?`, Now(), id)
	return err
}

// SetAgentAutoUpdate 更新 Agent 自动更新开关。
func (s *Store) SetAgentAutoUpdate(id int64, enabled bool) error {
	_, err := s.db.Exec(`UPDATE agent SET auto_update=?,updated_at=? WHERE id=?`, BoolInt(enabled), Now(), id)
	return err
}

// MarkStaleAgents 将超时未心跳的 Agent 置为离线。
func (s *Store) MarkStaleAgents(cutoff string) error {
	_, err := s.db.Exec(`UPDATE agent SET status='offline',updated_at=? WHERE status='online' AND last_seen_at < ?`, Now(), cutoff)
	return err
}

// DeleteAgent 删除 Agent；存在绑定的 nginx 目标时拒绝。
func (s *Store) DeleteAgent(id int64) error {
	count, err := s.CountTargetsByAgent(id)
	if err != nil {
		return err
	}
	if count > 0 {
		return errors.New("该 Agent 仍有 nginx 目标绑定，请先解绑")
	}
	_, err = s.db.Exec(`DELETE FROM agent WHERE id=?`, id)
	return err
}

// SaveAgentBinary 按平台与架构槽位保存托管的 Agent 二进制记录，已存在时覆盖。
func (s *Store) SaveAgentBinary(binary domain.AgentBinary) (int64, error) {
	createdAt := binary.CreatedAt
	if createdAt == "" {
		createdAt = Now()
	}
	_, err := s.db.Exec(`INSERT INTO agent_binary(platform,arch,version,go_version,file_name,file_path,sha256,size,created_at)
		VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(platform,arch) DO UPDATE SET
			version=excluded.version,go_version=excluded.go_version,file_name=excluded.file_name,
			file_path=excluded.file_path,sha256=excluded.sha256,size=excluded.size,created_at=excluded.created_at`,
		binary.Platform, binary.Arch, binary.Version, binary.GoVersion, binary.FileName, binary.FilePath,
		binary.SHA256, binary.Size, createdAt)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.db.QueryRow(`SELECT id FROM agent_binary WHERE platform=? AND arch=?`,
		binary.Platform, binary.Arch).Scan(&id)
	return id, err
}

// ListAgentBinaries 返回全部托管的二进制。
func (s *Store) ListAgentBinaries() ([]domain.AgentBinary, error) {
	rows, err := s.db.Query(`SELECT id,platform,arch,version,go_version,file_name,file_path,sha256,size,created_at
		FROM agent_binary ORDER BY platform,arch,created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.AgentBinary, 0)
	for rows.Next() {
		var item domain.AgentBinary
		if err := rows.Scan(&item.ID, &item.Platform, &item.Arch, &item.Version, &item.GoVersion, &item.FileName, &item.FilePath,
			&item.SHA256, &item.Size, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// GetAgentBinary 按 ID 读取二进制记录。
func (s *Store) GetAgentBinary(id int64) (domain.AgentBinary, error) {
	var item domain.AgentBinary
	err := s.db.QueryRow(`SELECT id,platform,arch,version,go_version,file_name,file_path,sha256,size,created_at
		FROM agent_binary WHERE id=?`, id).Scan(&item.ID, &item.Platform, &item.Arch, &item.Version,
		&item.GoVersion, &item.FileName, &item.FilePath, &item.SHA256, &item.Size, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AgentBinary{}, ErrNotFound
	}
	return item, err
}

// LatestAgentBinary 返回指定平台与架构下最新上传的二进制。
func (s *Store) LatestAgentBinary(platform, arch string) (domain.AgentBinary, error) {
	var item domain.AgentBinary
	err := s.db.QueryRow(`SELECT id,platform,arch,version,go_version,file_name,file_path,sha256,size,created_at
		FROM agent_binary WHERE platform=? AND arch=? ORDER BY id DESC LIMIT 1`, platform, arch).
		Scan(&item.ID, &item.Platform, &item.Arch, &item.Version, &item.GoVersion, &item.FileName, &item.FilePath,
			&item.SHA256, &item.Size, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AgentBinary{}, ErrNotFound
	}
	return item, err
}

// GetAgentBinaryByVersion 按平台、架构与版本读取二进制。
func (s *Store) GetAgentBinaryByVersion(platform, arch, version string) (domain.AgentBinary, error) {
	var item domain.AgentBinary
	err := s.db.QueryRow(`SELECT id,platform,arch,version,go_version,file_name,file_path,sha256,size,created_at
		FROM agent_binary WHERE platform=? AND arch=? AND version=? ORDER BY id DESC LIMIT 1`,
		platform, arch, version).Scan(&item.ID, &item.Platform, &item.Arch, &item.Version, &item.GoVersion,
		&item.FileName, &item.FilePath, &item.SHA256, &item.Size, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AgentBinary{}, ErrNotFound
	}
	return item, err
}

// DeleteAgentBinary 删除二进制记录。
func (s *Store) DeleteAgentBinary(id int64) error {
	_, err := s.db.Exec(`DELETE FROM agent_binary WHERE id=?`, id)
	return err
}

// CreateAgentTask 创建任务记录。
func (s *Store) CreateAgentTask(task domain.AgentTask) error {
	_, err := s.db.Exec(`INSERT INTO agent_task(task_key,agent_id,type,payload,status,operator_ip,created_at)
		VALUES(?,?,?,?,?,?,?)`,
		task.TaskKey, task.AgentID, task.Type, task.Payload, "pending", task.OperatorIP, Now())
	return err
}

// MarkAgentTaskRunning 将任务置为执行中。
func (s *Store) MarkAgentTaskRunning(taskKey string) error {
	_, err := s.db.Exec(`UPDATE agent_task SET status='running',started_at=? WHERE task_key=?`, Now(), taskKey)
	return err
}

// FinishAgentTask 保存任务回执。
func (s *Store) FinishAgentTask(taskKey, status, result, message string) error {
	_, err := s.db.Exec(`UPDATE agent_task SET status=?,result=?,error=?,finished_at=? WHERE task_key=?`,
		status, result, message, Now(), taskKey)
	return err
}

// GetAgentTaskByKey 按任务键读取任务。
func (s *Store) GetAgentTaskByKey(taskKey string) (domain.AgentTask, error) {
	var task domain.AgentTask
	err := s.db.QueryRow(`SELECT id,task_key,agent_id,type,payload,status,result,error,operator_ip,created_at,started_at,finished_at
		FROM agent_task WHERE task_key=?`, taskKey).Scan(&task.ID, &task.TaskKey, &task.AgentID, &task.Type,
		&task.Payload, &task.Status, &task.Result, &task.Error, &task.OperatorIP, &task.CreatedAt,
		&task.StartedAt, &task.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AgentTask{}, ErrNotFound
	}
	return task, err
}

// ListAgentTasks 返回指定 Agent 的最近任务。
func (s *Store) ListAgentTasks(agentID int64, limit int) ([]domain.AgentTask, error) {
	rows, err := s.db.Query(`SELECT id,task_key,agent_id,type,payload,status,result,error,operator_ip,created_at,started_at,finished_at
		FROM agent_task WHERE agent_id=? ORDER BY id DESC LIMIT ?`, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.AgentTask, 0)
	for rows.Next() {
		var task domain.AgentTask
		if err := rows.Scan(&task.ID, &task.TaskKey, &task.AgentID, &task.Type, &task.Payload, &task.Status,
			&task.Result, &task.Error, &task.OperatorIP, &task.CreatedAt, &task.StartedAt, &task.FinishedAt); err != nil {
			return nil, err
		}
		result = append(result, task)
	}
	return result, rows.Err()
}

func scanAgent(row rowScanner) (domain.Agent, error) {
	var agent domain.Agent
	var autoUpdate int
	var roles, logPath, ips string
	err := row.Scan(&agent.ID, &agent.UUID, &agent.Hostname, &agent.Platform, &agent.Arch, &agent.Version,
		&agent.IP, &agent.Role, &roles, &logPath, &ips, &agent.Status, &autoUpdate, &agent.LastSeenAt, &agent.CreatedAt, &agent.UpdatedAt)
	if err != nil {
		return domain.Agent{}, err
	}
	agent.AutoUpdate = IntBool(autoUpdate)
	if strings.TrimSpace(roles) != "" {
		if err := json.Unmarshal([]byte(roles), &agent.Roles); err != nil {
			return domain.Agent{}, err
		}
	}
	if len(agent.Roles) == 0 {
		role := strings.TrimSpace(agent.Role)
		if role == "" {
			role = "nginx"
		}
		agent.Roles = []string{role}
	}
	trimmedLogPath := strings.TrimSpace(logPath)
	if strings.HasPrefix(trimmedLogPath, "{") {
		if err := json.Unmarshal([]byte(trimmedLogPath), &agent.ServiceLogs); err != nil {
			return domain.Agent{}, err
		}
		services := make([]string, 0, len(agent.ServiceLogs))
		for service := range agent.ServiceLogs {
			services = append(services, service)
		}
		sort.Strings(services)
		for _, service := range services {
			agent.LogPaths = append(agent.LogPaths, agent.ServiceLogs[service])
		}
	} else {
		for _, line := range strings.Split(trimmedLogPath, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				agent.LogPaths = append(agent.LogPaths, line)
			}
		}
	}
	if strings.TrimSpace(ips) != "" {
		if err := json.Unmarshal([]byte(ips), &agent.IPs); err != nil {
			return domain.Agent{}, err
		}
	}
	return agent, nil
}
