package repository

import (
	"database/sql"
	"encoding/json"
	"errors"

	"nacos-switch-backend/internal/domain"
)

// GetSpugConfig 读取全局 Spug 连接配置。
func (s *Store) GetSpugConfig() (domain.SpugConfig, error) {
	row := s.db.QueryRow(`SELECT base_url,username,password_cipher,version,enabled,cache_minutes,request_timeout_sec,last_check_at,updated_at
		FROM spug_config WHERE id=1`)
	var cfg domain.SpugConfig
	var enabled int
	err := row.Scan(&cfg.BaseURL, &cfg.Username, &cfg.PasswordCipher,
		&cfg.Version, &enabled, &cfg.CacheMinutes, &cfg.RequestTimeoutSec, &cfg.LastCheckAt, &cfg.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.SpugConfig{Version: "auto", CacheMinutes: 60, RequestTimeoutSec: 60}, nil
	}
	if err != nil {
		return domain.SpugConfig{}, err
	}
	cfg.Enabled = IntBool(enabled)
	if cfg.CacheMinutes <= 0 {
		cfg.CacheMinutes = 60
	}
	if cfg.RequestTimeoutSec <= 0 {
		cfg.RequestTimeoutSec = 60
	}
	cfg.HasPassword = cfg.PasswordCipher != ""
	return cfg, nil
}

// SaveSpugConfig 保存全局 Spug 连接配置。
func (s *Store) SaveSpugConfig(cfg domain.SpugConfig) error {
	if cfg.CacheMinutes <= 0 {
		cfg.CacheMinutes = 60
	}
	if cfg.RequestTimeoutSec <= 0 {
		cfg.RequestTimeoutSec = 60
	}
	now := Now()
	_, err := s.db.Exec(`INSERT INTO spug_config
		(id,base_url,username,password_cipher,version,enabled,cache_minutes,request_timeout_sec,last_check_at,updated_at)
		VALUES(1,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
		base_url=excluded.base_url,username=excluded.username,
		password_cipher=excluded.password_cipher,
		version=excluded.version,enabled=excluded.enabled,cache_minutes=excluded.cache_minutes,
		request_timeout_sec=excluded.request_timeout_sec,
		last_check_at=excluded.last_check_at,
		updated_at=excluded.updated_at`,
		cfg.BaseURL, cfg.Username, cfg.PasswordCipher,
		cfg.Version, BoolInt(cfg.Enabled), cfg.CacheMinutes, cfg.RequestTimeoutSec, cfg.LastCheckAt, now)
	return err
}

// CreateSpugReleaseLink 保存一条发布联动记录。
func (s *Store) CreateSpugReleaseLink(link domain.SpugReleaseLink) (int64, error) {
	now := Now()
	hostIDs, err := json.Marshal(link.HostIDs)
	if err != nil {
		return 0, err
	}
	result, err := s.db.Exec(`INSERT INTO spug_release_link
		(env_id,operation_id,app_id,deploy_id,request_id,host_ids_json,version,status,operator_ip,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		link.EnvID, link.OperationID, link.AppID, link.DeployID, link.RequestID,
		string(hostIDs), link.Version, link.Status, link.OperatorIP, now, now)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// UpdateSpugReleaseLinkStatus 按申请单号更新联动状态。
func (s *Store) UpdateSpugReleaseLinkStatus(requestID int64, status string) error {
	result, err := s.db.Exec(`UPDATE spug_release_link SET status=?,updated_at=? WHERE request_id=?`,
		status, Now(), requestID)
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

// GetSpugReleaseLinkByRequest 按 Spug 申请单号读取联动记录。
func (s *Store) GetSpugReleaseLinkByRequest(requestID int64) (domain.SpugReleaseLink, error) {
	row := s.db.QueryRow(`SELECT id,env_id,operation_id,app_id,deploy_id,request_id,host_ids_json,version,status,operator_ip,created_at,updated_at
		FROM spug_release_link WHERE request_id=? ORDER BY id DESC LIMIT 1`, requestID)
	var link domain.SpugReleaseLink
	var hostIDs string
	err := row.Scan(&link.ID, &link.EnvID, &link.OperationID, &link.AppID, &link.DeployID,
		&link.RequestID, &hostIDs, &link.Version, &link.Status, &link.OperatorIP, &link.CreatedAt, &link.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.SpugReleaseLink{}, ErrNotFound
	}
	if err != nil {
		return domain.SpugReleaseLink{}, err
	}
	if hostIDs != "" {
		if err := json.Unmarshal([]byte(hostIDs), &link.HostIDs); err != nil {
			return domain.SpugReleaseLink{}, err
		}
	}
	return link, nil
}
