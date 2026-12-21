package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"nacos-switch-backend/internal/domain"
)

// CreateSpugReleaseMonitor 保存一条发布监控任务。
func (s *Store) CreateSpugReleaseMonitor(item domain.SpugReleaseMonitor) (int64, error) {
	now := Now()
	result, err := s.db.Exec(`INSERT INTO spug_release_monitor
		(batch_id,env_id,operation_id,request_id,service_names_json,addresses_json,nginx_target_ids_json,
		 release_status,restore_status,mode,attempts,last_status,last_error,poll_interval_sec,deadline_at,
		 last_poll_at,created_at,updated_at,finished_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		item.BatchID, item.EnvID, item.OperationID, item.RequestID,
		marshalStringSlice(item.ServiceNames), marshalStringSlice(item.Addresses),
		marshalInt64List(item.NginxTargetIDs), item.ReleaseStatus, item.RestoreStatus, item.Mode,
		item.Attempts, item.LastStatus, item.LastError, item.PollInterval, item.DeadlineAt,
		item.LastPollAt, now, now, item.FinishedAt)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// GetSpugReleaseMonitorByRequest 返回申请单最近一条监控任务。
func (s *Store) GetSpugReleaseMonitorByRequest(requestID int64) (domain.SpugReleaseMonitor, error) {
	row := s.db.QueryRow(`SELECT id,batch_id,env_id,operation_id,request_id,service_names_json,addresses_json,
		nginx_target_ids_json,release_status,restore_status,mode,attempts,last_status,last_error,poll_interval_sec,
		deadline_at,last_poll_at,created_at,updated_at,finished_at
		FROM spug_release_monitor WHERE request_id=? ORDER BY id DESC LIMIT 1`, requestID)
	item, err := scanSpugReleaseMonitor(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.SpugReleaseMonitor{}, ErrNotFound
	}
	return item, err
}

// ListSpugReleaseMonitorsByBatch 返回同一批次的监控任务。
func (s *Store) ListSpugReleaseMonitorsByBatch(batchID string) ([]domain.SpugReleaseMonitor, error) {
	rows, err := s.db.Query(`SELECT id,batch_id,env_id,operation_id,request_id,service_names_json,addresses_json,
		nginx_target_ids_json,release_status,restore_status,mode,attempts,last_status,last_error,poll_interval_sec,
		deadline_at,last_poll_at,created_at,updated_at,finished_at
		FROM spug_release_monitor WHERE batch_id=? ORDER BY id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSpugReleaseMonitors(rows)
}

// ListActiveSpugReleaseMonitors 返回全部仍在监控中的任务。
func (s *Store) ListActiveSpugReleaseMonitors() ([]domain.SpugReleaseMonitor, error) {
	rows, err := s.db.Query(`SELECT id,batch_id,env_id,operation_id,request_id,service_names_json,addresses_json,
		nginx_target_ids_json,release_status,restore_status,mode,attempts,last_status,last_error,poll_interval_sec,
		deadline_at,last_poll_at,created_at,updated_at,finished_at
		FROM spug_release_monitor
		WHERE release_status='monitoring' OR (release_status='success' AND restore_status='waiting_online')
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSpugReleaseMonitors(rows)
}

// HasActiveSpugReleaseMonitor 判断指定环境是否存在运行中的发布监控任务。
func (s *Store) HasActiveSpugReleaseMonitor(envID int64) (bool, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM spug_release_monitor
		WHERE env_id=? AND (release_status='monitoring' OR (release_status='success' AND restore_status='waiting_online'))`,
		envID).Scan(&count)
	return count > 0, err
}

// ListSpugReleaseMonitors 返回最近的发布监控任务。
func (s *Store) ListSpugReleaseMonitors(limit int) ([]domain.SpugReleaseMonitor, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.Query(`SELECT id,batch_id,env_id,operation_id,request_id,service_names_json,addresses_json,
		nginx_target_ids_json,release_status,restore_status,mode,attempts,last_status,last_error,poll_interval_sec,
		deadline_at,last_poll_at,created_at,updated_at,finished_at
		FROM spug_release_monitor ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSpugReleaseMonitors(rows)
}

// ClearFinishedSpugReleaseMonitors 删除全部已结束的发布监控任务。
func (s *Store) ClearFinishedSpugReleaseMonitors() (int64, error) {
	result, err := s.db.Exec(`DELETE FROM spug_release_monitor
		WHERE NOT (release_status='monitoring' OR (release_status='success' AND restore_status='waiting_online'))`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// UpdateSpugReleaseMonitor 保存监控任务的最新状态。
func (s *Store) UpdateSpugReleaseMonitor(item domain.SpugReleaseMonitor) error {
	result, err := s.db.Exec(`UPDATE spug_release_monitor SET
		release_status=?,restore_status=?,mode=?,attempts=?,last_status=?,last_error=?,poll_interval_sec=?,
		deadline_at=?,last_poll_at=?,updated_at=?,finished_at=? WHERE id=?`,
		item.ReleaseStatus, item.RestoreStatus, item.Mode, item.Attempts, item.LastStatus, item.LastError,
		item.PollInterval, item.DeadlineAt, item.LastPollAt, Now(), item.FinishedAt, item.ID)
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

// ResetSpugReleaseMonitorForRetry 将失败任务重新置为监控中。
func (s *Store) ResetSpugReleaseMonitorForRetry(id int64, mode, deadlineAt string) error {
	result, err := s.db.Exec(`UPDATE spug_release_monitor SET
		release_status='monitoring',restore_status='pending',mode=?,attempts=0,last_error='',last_status='',
		deadline_at=?,last_poll_at='',finished_at='',updated_at=? WHERE id=?`,
		mode, deadlineAt, Now(), id)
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

type spugMonitorScanner interface {
	Scan(dest ...any) error
}

func scanSpugReleaseMonitor(row spugMonitorScanner) (domain.SpugReleaseMonitor, error) {
	var item domain.SpugReleaseMonitor
	var serviceNamesJSON, addressesJSON, targetIDsJSON string
	err := row.Scan(&item.ID, &item.BatchID, &item.EnvID, &item.OperationID, &item.RequestID,
		&serviceNamesJSON, &addressesJSON, &targetIDsJSON, &item.ReleaseStatus, &item.RestoreStatus,
		&item.Mode, &item.Attempts, &item.LastStatus, &item.LastError, &item.PollInterval,
		&item.DeadlineAt, &item.LastPollAt, &item.CreatedAt, &item.UpdatedAt, &item.FinishedAt)
	if err != nil {
		return domain.SpugReleaseMonitor{}, err
	}
	if err := json.Unmarshal([]byte(serviceNamesJSON), &item.ServiceNames); err != nil {
		return domain.SpugReleaseMonitor{}, fmt.Errorf("解析 Spug 监控服务名失败: %w", err)
	}
	if err := json.Unmarshal([]byte(addressesJSON), &item.Addresses); err != nil {
		return domain.SpugReleaseMonitor{}, fmt.Errorf("解析 Spug 监控实例地址失败: %w", err)
	}
	if err := json.Unmarshal([]byte(targetIDsJSON), &item.NginxTargetIDs); err != nil {
		return domain.SpugReleaseMonitor{}, fmt.Errorf("解析 Spug 监控 nginx 目标失败: %w", err)
	}
	if item.ServiceNames == nil {
		item.ServiceNames = make([]string, 0)
	}
	if item.Addresses == nil {
		item.Addresses = make([]string, 0)
	}
	if item.NginxTargetIDs == nil {
		item.NginxTargetIDs = make([]int64, 0)
	}
	return item, nil
}

func scanSpugReleaseMonitors(rows *sql.Rows) ([]domain.SpugReleaseMonitor, error) {
	result := make([]domain.SpugReleaseMonitor, 0)
	for rows.Next() {
		item, err := scanSpugReleaseMonitor(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func marshalStringSlice(value []string) string {
	if len(value) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func marshalInt64List(value []int64) string {
	if len(value) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "[]"
	}
	return string(raw)
}
