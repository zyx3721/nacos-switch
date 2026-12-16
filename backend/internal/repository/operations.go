package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"nacos-switch-backend/internal/domain"
)

// CreateOperation 创建批次记录，返回 ID。
func (s *Store) CreateOperation(op domain.Operation) (int64, error) {
	refs := operationNginxTargetRefs(op)
	primary := domain.PrimaryNginxTargetID(op.NginxTargetIDs)
	if primary == nil && len(refs) > 0 {
		id := refs[0].ID
		primary = &id
	}
	now := Now()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO operation(env_id,action,nginx_target_id,source_ip,note,total,success,skipped,failed,status,message,started_at)
		VALUES(?,?,?,?,?,?,0,0,0,'running','',?)`,
		op.EnvID, op.Action, primary, op.SourceIP, op.Note, op.Total, now)
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	for index, ref := range refs {
		if _, err := tx.Exec(`INSERT INTO operation_nginx_target(operation_id,target_id,target_name,sort_order) VALUES(?,?,?,?)`,
			id, ref.ID, ref.Name, index); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func operationNginxTargetRefs(op domain.Operation) []domain.NginxTargetRef {
	refs := make([]domain.NginxTargetRef, 0, len(op.NginxTargets)+1)
	seen := make(map[int64]bool, len(op.NginxTargets)+1)
	for _, ref := range op.NginxTargets {
		if ref.ID <= 0 || seen[ref.ID] {
			continue
		}
		seen[ref.ID] = true
		refs = append(refs, ref)
	}
	for _, id := range op.NginxTargetIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		refs = append(refs, domain.NginxTargetRef{ID: id})
	}
	if len(refs) == 0 && op.NginxTargetID != nil && *op.NginxTargetID > 0 {
		refs = append(refs, domain.NginxTargetRef{ID: *op.NginxTargetID, Name: op.NginxTarget})
	}
	return refs
}

// AddOperationItem 追加一条实例结果，返回自增 ID。
func (s *Store) AddOperationItem(item domain.OperationItem) (int64, error) {
	nginxResults := ""
	if len(item.NginxResults) > 0 {
		raw, err := json.Marshal(item.NginxResults)
		if err != nil {
			return 0, err
		}
		nginxResults = string(raw)
	}
	result, err := s.db.Exec(`INSERT INTO operation_item(operation_id,service_name,ip,port,cluster_name,prev_enabled,result,nginx_result,nginx_results,message,verify_result,verify_message,verify_round,verify_path,duration_ms)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		item.OperationID, item.ServiceName, item.IP, item.Port, item.Cluster, BoolInt(item.PrevEnabled),
		item.Result, item.NginxResult, nginxResults, item.Message, item.VerifyResult, item.VerifyMessage,
		item.VerifyRound, item.VerifyPath, item.DurationMS)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// UpdateOperationProgress 保存批次当前的累计结果。
func (s *Store) UpdateOperationProgress(id int64, success, skipped, failed int) error {
	_, err := s.db.Exec(`UPDATE operation SET success=?,skipped=?,failed=? WHERE id=?`,
		success, skipped, failed, id)
	return err
}

// FinishOperation 保存批次汇总。
func (s *Store) FinishOperation(id int64, success, skipped, failed int, status, message string) error {
	_, err := s.db.Exec(`UPDATE operation SET success=?,skipped=?,failed=?,status=?,message=?,finished_at=? WHERE id=?`,
		success, skipped, failed, status, message, Now(), id)
	return err
}

// MarkOperationVerifying 记录批次进入日志检查阶段。
func (s *Store) MarkOperationVerifying(id int64, startedAt string, bufferSec, intervalSec, maxAttempts, totalAttempts int, phase, deadlineAt string) error {
	_, err := s.db.Exec(`UPDATE operation SET verify_status='pending',verify_message='',verify_phase=?,
		verify_round=0,verify_buffer_sec=?,verify_interval_sec=?,verify_max_attempts=?,verify_total_attempts=?,
		verify_started_at=?,verify_finished_at='',verify_deadline_at=? WHERE id=?`,
		phase, bufferSec, intervalSec, maxAttempts, totalAttempts, startedAt, deadlineAt, id)
	return err
}

// UpdateOperationVerifyStage 更新当前检查阶段、轮次与截止时间。
func (s *Store) UpdateOperationVerifyStage(id int64, phase string, round int, deadlineAt string) error {
	_, err := s.db.Exec(`UPDATE operation SET verify_phase=?,verify_round=?,verify_deadline_at=? WHERE id=?`,
		phase, round, deadlineAt, id)
	return err
}

// FinishOperationVerify 保存检查汇总。
func (s *Store) FinishOperationVerify(id int64, status, message string) error {
	_, err := s.db.Exec(`UPDATE operation SET verify_status=?,verify_message=?,verify_finished_at=?,verify_deadline_at='' WHERE id=?`,
		status, message, Now(), id)
	return err
}

// SkipOperationVerify 标记批次无需检查。
func (s *Store) SkipOperationVerify(id int64, message string) error {
	_, err := s.db.Exec(`UPDATE operation SET verify_status='skipped',verify_message=?,verify_finished_at=?,verify_phase='',verify_deadline_at='' WHERE id=?`,
		message, Now(), id)
	return err
}

// FindActiveOfflineOperationForInstance 查找包含指定实例的运行中下线批次。
func (s *Store) FindActiveOfflineOperationForInstance(envID int64, serviceName, ip string, port int) (int64, error) {
	var operationID int64
	err := s.db.QueryRow(`SELECT o.id FROM operation o
		JOIN operation_item i ON i.operation_id=o.id
		WHERE o.env_id=? AND o.action='offline' AND o.status='running'
			AND i.service_name=? AND i.ip=? AND i.port=?
		ORDER BY o.id DESC LIMIT 1`, envID, serviceName, ip, port).Scan(&operationID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return operationID, nil
}

// UpdateOperationItemVerify 保存单实例检查结果。
func (s *Store) UpdateOperationItemVerify(id int64, result, message string, round int, path string) error {
	_, err := s.db.Exec(`UPDATE operation_item SET verify_result=?,verify_message=?,verify_round=?,verify_path=? WHERE id=?`,
		result, message, round, path, id)
	return err
}

// GetOperation 读取批次详情。
func (s *Store) GetOperation(id int64) (domain.Operation, error) {
	row := s.db.QueryRow(`SELECT o.id,o.env_id,COALESCE(e.name,''),o.action,o.nginx_target_id,COALESCE(t.name,''),
		o.source_ip,o.note,o.total,o.success,o.skipped,o.failed,o.status,o.message,
		o.verify_status,o.verify_message,o.verify_phase,o.verify_round,o.verify_buffer_sec,o.verify_interval_sec,
		o.verify_max_attempts,o.verify_total_attempts,o.verify_deadline_at,o.verify_started_at,o.verify_finished_at,o.started_at,o.finished_at
		FROM operation o LEFT JOIN nacos_env e ON e.id=o.env_id LEFT JOIN nginx_target t ON t.id=o.nginx_target_id
		WHERE o.id=?`, id)
	op, err := scanOperation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Operation{}, ErrNotFound
	}
	if err != nil {
		return domain.Operation{}, err
	}
	if err := s.attachOperationNginxTargets(&op); err != nil {
		return domain.Operation{}, err
	}
	return op, nil
}

// ListOperations 分页返回批次，可按环境与状态过滤。
func (s *Store) ListOperations(envID int64, status, query string, limit, offset int) ([]domain.Operation, error) {
	conditions := make([]string, 0, 3)
	args := make([]any, 0, 8)
	if envID > 0 {
		conditions = append(conditions, "o.env_id=?")
		args = append(args, envID)
	}
	if strings.TrimSpace(status) != "" {
		conditions = append(conditions, "o.status=?")
		args = append(args, status)
	}
	if keyword := strings.TrimSpace(query); keyword != "" {
		like := "%" + keyword + "%"
		conditions = append(conditions, "(CAST(o.id AS TEXT) LIKE ? OR COALESCE(e.name,'') LIKE ? OR o.source_ip LIKE ? OR o.note LIKE ?)")
		args = append(args, like, like, like, like)
	}
	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}
	args = append(args, limit, offset)
	rows, err := s.db.Query(`SELECT o.id,o.env_id,COALESCE(e.name,''),o.action,o.nginx_target_id,COALESCE(t.name,''),
		o.source_ip,o.note,o.total,o.success,o.skipped,o.failed,o.status,o.message,
		o.verify_status,o.verify_message,o.verify_phase,o.verify_round,o.verify_buffer_sec,o.verify_interval_sec,
		o.verify_max_attempts,o.verify_total_attempts,o.verify_deadline_at,o.verify_started_at,o.verify_finished_at,o.started_at,o.finished_at
		FROM operation o LEFT JOIN nacos_env e ON e.id=o.env_id LEFT JOIN nginx_target t ON t.id=o.nginx_target_id`+
		where+` ORDER BY o.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.Operation, 0)
	for rows.Next() {
		op, err := scanOperation(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, op)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	for index := range result {
		if err := s.attachOperationNginxTargets(&result[index]); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (s *Store) attachOperationNginxTargets(op *domain.Operation) error {
	rows, err := s.db.Query(`SELECT target_id,target_name FROM operation_nginx_target WHERE operation_id=? ORDER BY sort_order,target_id`, op.ID)
	if err != nil {
		return err
	}
	refs := make([]domain.NginxTargetRef, 0)
	for rows.Next() {
		var ref domain.NginxTargetRef
		if err := rows.Scan(&ref.ID, &ref.Name); err != nil {
			_ = rows.Close()
			return err
		}
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if len(refs) == 0 && op.NginxTargetID != nil && *op.NginxTargetID > 0 {
		refs = append(refs, domain.NginxTargetRef{ID: *op.NginxTargetID, Name: op.NginxTarget})
	}
	op.NginxTargets = refs
	op.NginxTargetIDs = make([]int64, 0, len(refs))
	for _, ref := range refs {
		op.NginxTargetIDs = append(op.NginxTargetIDs, ref.ID)
	}
	if op.NginxTargetID == nil && len(op.NginxTargetIDs) > 0 {
		op.NginxTargetID = domain.PrimaryNginxTargetID(op.NginxTargetIDs)
	}
	return nil
}

// ListOperationItems 返回批次的实例明细。
func (s *Store) ListOperationItems(operationID int64) ([]domain.OperationItem, error) {
	rows, err := s.db.Query(`SELECT id,operation_id,service_name,ip,port,cluster_name,prev_enabled,result,nginx_result,nginx_results,message,verify_result,verify_message,verify_round,verify_path,duration_ms
		FROM operation_item WHERE operation_id=? ORDER BY id`, operationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.OperationItem, 0)
	for rows.Next() {
		var item domain.OperationItem
		var prev int
		var nginxResults string
		if err := rows.Scan(&item.ID, &item.OperationID, &item.ServiceName, &item.IP, &item.Port, &item.Cluster,
			&prev, &item.Result, &item.NginxResult, &nginxResults, &item.Message, &item.VerifyResult, &item.VerifyMessage,
			&item.VerifyRound, &item.VerifyPath, &item.DurationMS); err != nil {
			return nil, err
		}
		item.PrevEnabled = IntBool(prev)
		if strings.TrimSpace(nginxResults) != "" {
			if err := json.Unmarshal([]byte(nginxResults), &item.NginxResults); err != nil {
				return nil, err
			}
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// HasRunningOperation 判断指定环境是否有运行中的批次。
func (s *Store) HasRunningOperation(envID int64) (bool, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM operation WHERE env_id=? AND status='running'`, envID).Scan(&count)
	return count > 0, err
}

// AddNginxChange 记录一次 nginx 变更。
func (s *Store) AddNginxChange(change domain.NginxChange) error {
	_, err := s.db.Exec(`INSERT INTO nginx_change(target_id,operation_id,address,kind,line_start,line_end,backup_file,state,created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		change.TargetID, change.OperationID, change.Address, change.Kind, change.LineStart, change.LineEnd,
		change.BackupFile, change.State, Now())
	return err
}

// RestoreNginxChangeByAddress 将指定地址的未恢复变更标记为已恢复。
func (s *Store) RestoreNginxChangeByAddress(targetID int64, address string) error {
	_, err := s.db.Exec(`UPDATE nginx_change SET state='restored',restored_at=? WHERE target_id=? AND address=? AND state='disabled'`,
		Now(), targetID, address)
	return err
}

// ListNginxChanges 返回目标的 nginx 变更记录。
func (s *Store) ListNginxChanges(targetID int64, activeOnly bool) ([]domain.NginxChange, error) {
	query := `SELECT id,target_id,operation_id,address,kind,line_start,line_end,backup_file,state,created_at,restored_at
		FROM nginx_change WHERE target_id=?`
	if activeOnly {
		query += ` AND state='disabled'`
	}
	query += ` ORDER BY id DESC LIMIT 500`
	rows, err := s.db.Query(query, targetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.NginxChange, 0)
	for rows.Next() {
		var change domain.NginxChange
		if err := rows.Scan(&change.ID, &change.TargetID, &change.OperationID, &change.Address, &change.Kind,
			&change.LineStart, &change.LineEnd, &change.BackupFile, &change.State, &change.CreatedAt, &change.RestoredAt); err != nil {
			return nil, err
		}
		result = append(result, change)
	}
	return result, rows.Err()
}

// ReconcileNginxChanges 根据 Agent 当前扫描到的注释地址校准未恢复记录。
func (s *Store) ReconcileNginxChanges(targetID int64, activeAddresses []string) (int64, error) {
	active := make(map[string]bool, len(activeAddresses))
	for _, address := range activeAddresses {
		if address != "" {
			active[address] = true
		}
	}
	rows, err := s.db.Query(`SELECT id,address FROM nginx_change WHERE target_id=? AND state='disabled'`, targetID)
	if err != nil {
		return 0, err
	}
	staleIDs := make([]int64, 0)
	for rows.Next() {
		var id int64
		var address string
		if err := rows.Scan(&id, &address); err != nil {
			_ = rows.Close()
			return 0, err
		}
		if !active[address] {
			staleIDs = append(staleIDs, id)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	if len(staleIDs) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := Now()
	for _, id := range staleIDs {
		if _, err := tx.Exec(`UPDATE nginx_change SET state='restored',restored_at=? WHERE id=? AND state='disabled'`,
			now, id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int64(len(staleIDs)), nil
}

// CountActiveNginxChanges 统计全部未恢复的 nginx 注释地址数。
func (s *Store) CountActiveNginxChanges() (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM nginx_change WHERE state='disabled'`).Scan(&count)
	return count, err
}

// OperationStats24h 返回最近 24 小时的批次与实例统计。
func (s *Store) OperationStats24h(cutoff string) (operations, success, failed int, err error) {
	err = s.db.QueryRow(`SELECT COUNT(*) FROM operation WHERE started_at>=?`, cutoff).Scan(&operations)
	if err != nil {
		return
	}
	err = s.db.QueryRow(`SELECT COUNT(*) FROM operation_item WHERE result='success' AND operation_id IN (SELECT id FROM operation WHERE started_at>=?)`, cutoff).Scan(&success)
	if err != nil {
		return
	}
	err = s.db.QueryRow(`SELECT COUNT(*) FROM operation_item WHERE result='failed' AND operation_id IN (SELECT id FROM operation WHERE started_at>=?)`, cutoff).Scan(&failed)
	return
}

// OperationTrend 返回最近若干天按本地日期分桶的批次状态统计。
func (s *Store) OperationTrend(days int) ([]domain.OperationTrendPoint, error) {
	if days <= 0 {
		days = 14
	}
	now := time.Now().In(time.Local)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).
		AddDate(0, 0, -(days - 1))
	cutoff := start.UTC().Format(time.RFC3339)
	rows, err := s.db.Query(`SELECT started_at,status FROM operation WHERE started_at>=?`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	buckets := make(map[string]*domain.OperationTrendPoint, days)
	result := make([]domain.OperationTrendPoint, days)
	for index := 0; index < days; index++ {
		date := start.AddDate(0, 0, index).Format("2006-01-02")
		result[index] = domain.OperationTrendPoint{Date: date}
		buckets[date] = &result[index]
	}
	for rows.Next() {
		var startedAt, status string
		if err := rows.Scan(&startedAt, &status); err != nil {
			return nil, err
		}
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(startedAt))
		if err != nil {
			continue
		}
		bucket, ok := buckets[parsed.In(time.Local).Format("2006-01-02")]
		if !ok {
			continue
		}
		switch status {
		case "success":
			bucket.Success++
		case "partial":
			bucket.Partial++
		case "failed":
			bucket.Failed++
		default:
			bucket.Running++
		}
	}
	return result, rows.Err()
}

// CleanupBefore 清理早于截止时间的操作记录、已恢复的 nginx 变更、审计与 Agent 任务。
func (s *Store) CleanupBefore(cutoff string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	statements := []string{
		`DELETE FROM operation_item WHERE operation_id IN (SELECT id FROM operation WHERE started_at < ?)`,
		`DELETE FROM operation_nginx_target WHERE operation_id IN (SELECT id FROM operation WHERE started_at < ?)`,
		`DELETE FROM nginx_change WHERE state='restored' AND created_at < ?`,
		`DELETE FROM operation WHERE started_at < ?`,
		`DELETE FROM audit_log WHERE at < ?`,
		`DELETE FROM agent_task WHERE created_at < ?`,
		`DELETE FROM spug_release_monitor WHERE updated_at < ? AND NOT (release_status='monitoring' OR (release_status='success' AND restore_status='waiting_online'))`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement, cutoff); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RecentOperations 返回最近批次。
func (s *Store) RecentOperations(limit int) ([]domain.Operation, error) {
	return s.ListOperations(0, "", "", limit, 0)
}

func scanOperation(row rowScanner) (domain.Operation, error) {
	var op domain.Operation
	err := row.Scan(&op.ID, &op.EnvID, &op.EnvName, &op.Action, &op.NginxTargetID, &op.NginxTarget,
		&op.SourceIP, &op.Note, &op.Total, &op.Success, &op.Skipped, &op.Failed, &op.Status, &op.Message,
		&op.VerifyStatus, &op.VerifyMessage, &op.VerifyPhase, &op.VerifyRound, &op.VerifyBufferSec,
		&op.VerifyIntervalSec, &op.VerifyMaxAttempts, &op.VerifyTotalAttempts, &op.VerifyDeadlineAt,
		&op.VerifyStartedAt, &op.VerifyFinishedAt, &op.StartedAt, &op.FinishedAt)
	if err != nil {
		return domain.Operation{}, err
	}
	return op, nil
}
