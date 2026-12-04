package repository

import (
	"database/sql"
	"errors"

	"nacos-switch-backend/internal/domain"
)

// ListAgentTokens 返回全部注册令牌，按创建时间倒序。
func (s *Store) ListAgentTokens() ([]domain.AgentToken, error) {
	rows, err := s.db.Query(`SELECT id,name,token,hostname,enabled,last_seen_at,created_at,updated_at
		FROM agent_token ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.AgentToken, 0)
	for rows.Next() {
		item, err := scanAgentToken(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// GetAgentToken 按 ID 读取注册令牌。
func (s *Store) GetAgentToken(id int64) (domain.AgentToken, error) {
	row := s.db.QueryRow(`SELECT id,name,token,hostname,enabled,last_seen_at,created_at,updated_at
		FROM agent_token WHERE id=?`, id)
	item, err := scanAgentToken(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AgentToken{}, ErrNotFound
	}
	return item, err
}

// FindEnabledAgentToken 按令牌值读取启用中的注册令牌。
func (s *Store) FindEnabledAgentToken(value string) (domain.AgentToken, error) {
	row := s.db.QueryRow(`SELECT id,name,token,hostname,enabled,last_seen_at,created_at,updated_at
		FROM agent_token WHERE token=? AND enabled=1`, value)
	item, err := scanAgentToken(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AgentToken{}, ErrNotFound
	}
	return item, err
}

// AgentTokenExists 判断令牌值是否已被占用（含停用令牌）。
func (s *Store) AgentTokenExists(value string) (bool, error) {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM agent_token WHERE token=?`, value).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// CountAgentTokens 返回注册令牌总数。
func (s *Store) CountAgentTokens() (int, error) {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM agent_token`).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// CreateAgentToken 新增注册令牌。
func (s *Store) CreateAgentToken(item domain.AgentToken) (int64, error) {
	now := Now()
	result, err := s.db.Exec(`INSERT INTO agent_token(name,token,hostname,enabled,last_seen_at,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?)`,
		item.Name, item.Token, item.Hostname, BoolInt(item.Enabled), item.LastSeenAt, now, now)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// UpdateAgentToken 更新注册令牌名称、绑定主机与启用状态。
func (s *Store) UpdateAgentToken(id int64, name, hostname string, enabled bool) error {
	result, err := s.db.Exec(`UPDATE agent_token SET name=?,hostname=?,enabled=?,updated_at=? WHERE id=?`,
		name, hostname, BoolInt(enabled), Now(), id)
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

// DeleteAgentToken 删除注册令牌。
func (s *Store) DeleteAgentToken(id int64) error {
	result, err := s.db.Exec(`DELETE FROM agent_token WHERE id=?`, id)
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

// TouchAgentToken 刷新令牌最后使用时间。
func (s *Store) TouchAgentToken(id int64, at string) error {
	_, err := s.db.Exec(`UPDATE agent_token SET last_seen_at=?,updated_at=? WHERE id=?`, at, at, id)
	return err
}

func scanAgentToken(row rowScanner) (domain.AgentToken, error) {
	var item domain.AgentToken
	var enabled int
	err := row.Scan(&item.ID, &item.Name, &item.Token, &item.Hostname, &enabled,
		&item.LastSeenAt, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		return domain.AgentToken{}, err
	}
	item.Enabled = IntBool(enabled)
	return item, nil
}
