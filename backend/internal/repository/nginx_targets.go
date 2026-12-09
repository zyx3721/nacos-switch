package repository

import (
	"database/sql"
	"errors"

	"nacos-switch-backend/internal/domain"
)

// ListNginxTargets 返回全部 nginx 目标，并带出所属 Agent 的名称与状态。
func (s *Store) ListNginxTargets() ([]domain.NginxTarget, error) {
	rows, err := s.db.Query(`SELECT t.id,t.name,t.agent_id,COALESCE(a.hostname,''),COALESCE(a.status,'offline'),
		t.conf_path,t.enabled,t.remark,t.created_at,t.updated_at
		FROM nginx_target t LEFT JOIN agent a ON a.id=t.agent_id ORDER BY t.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]domain.NginxTarget, 0)
	for rows.Next() {
		target, err := scanNginxTarget(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, target)
	}
	return result, rows.Err()
}

// GetNginxTarget 按 ID 读取 nginx 目标。
func (s *Store) GetNginxTarget(id int64) (domain.NginxTarget, error) {
	row := s.db.QueryRow(`SELECT t.id,t.name,t.agent_id,COALESCE(a.hostname,''),COALESCE(a.status,'offline'),
		t.conf_path,t.enabled,t.remark,t.created_at,t.updated_at
		FROM nginx_target t LEFT JOIN agent a ON a.id=t.agent_id WHERE t.id=?`, id)
	target, err := scanNginxTarget(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NginxTarget{}, ErrNotFound
	}
	return target, err
}

// CreateNginxTarget 新增 nginx 目标。
func (s *Store) CreateNginxTarget(target domain.NginxTarget) (int64, error) {
	now := Now()
	result, err := s.db.Exec(`INSERT INTO nginx_target(name,agent_id,conf_path,enabled,remark,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?)`,
		target.Name, target.AgentID, target.ConfPath,
		BoolInt(target.Enabled), target.Remark, now, now)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// UpdateNginxTarget 更新 nginx 目标。
func (s *Store) UpdateNginxTarget(target domain.NginxTarget) error {
	result, err := s.db.Exec(`UPDATE nginx_target SET name=?,agent_id=?,conf_path=?,enabled=?,remark=?,updated_at=? WHERE id=?`,
		target.Name, target.AgentID, target.ConfPath,
		BoolInt(target.Enabled), target.Remark, Now(), target.ID)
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

// DeleteNginxTarget 删除 nginx 目标，并清理环境上的默认绑定。
func (s *Store) DeleteNginxTarget(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE nacos_env SET nginx_target_id=NULL WHERE nginx_target_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM environment_nginx_target WHERE target_id=?`, id); err != nil {
		return err
	}
	result, err := tx.Exec(`DELETE FROM nginx_target WHERE id=?`, id)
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
	return tx.Commit()
}

// CountTargetsByAgent 返回绑定到指定 Agent 的目标数量。
func (s *Store) CountTargetsByAgent(agentID int64) (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM nginx_target WHERE agent_id=?`, agentID).Scan(&count)
	return count, err
}

func scanNginxTarget(row rowScanner) (domain.NginxTarget, error) {
	var target domain.NginxTarget
	var enabled int
	err := row.Scan(&target.ID, &target.Name, &target.AgentID, &target.AgentName, &target.AgentStatus,
		&target.ConfPath, &enabled, &target.Remark,
		&target.CreatedAt, &target.UpdatedAt)
	if err != nil {
		return domain.NginxTarget{}, err
	}
	target.Enabled = IntBool(enabled)
	return target, nil
}
