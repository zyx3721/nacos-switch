package repository

import (
	"fmt"
	"strings"

	"nacos-switch-backend/internal/domain"
)

// AddAudit 写入一条审计记录。
func (s *Store) AddAudit(entry domain.AuditLog) error {
	at := strings.TrimSpace(entry.At)
	if at == "" {
		at = Now()
	}
	target := strings.TrimSpace(entry.Target)
	if target == "" {
		target = "-"
	}
	result := strings.TrimSpace(entry.Result)
	if result == "" {
		result = "success"
	}
	_, err := s.db.Exec(`INSERT INTO audit_log(at,module,ip,action,target,detail,result,operation_id) VALUES(?,?,?,?,?,?,?,?)`,
		at, strings.TrimSpace(entry.Module), entry.IP, entry.Action, target, entry.Detail, result, entry.OperationID)
	return err
}

// ListAudit 按时间倒序返回审计记录；limit <= 0 时返回全部。
func (s *Store) ListAudit(limit int) ([]domain.AuditLog, error) {
	query := `SELECT id,at,module,ip,action,target,detail,result,operation_id FROM audit_log ORDER BY id DESC`
	args := []any{}
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.AuditLog, 0)
	for rows.Next() {
		var entry domain.AuditLog
		if err := rows.Scan(&entry.ID, &entry.At, &entry.Module, &entry.IP, &entry.Action,
			&entry.Target, &entry.Detail, &entry.Result, &entry.OperationID); err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, rows.Err()
}

// AuditFilter 是审计日志的服务端筛选条件。
type AuditFilter struct {
	Module string
	Result string
	Query  string
	Start  string
	End    string
}

// ListAuditFiltered 按筛选条件分页返回审计记录与匹配总数；limit <= 0 时返回全部。
func (s *Store) ListAuditFiltered(filter AuditFilter, limit, offset int) ([]domain.AuditLog, int, error) {
	conditions := []string{"1=1"}
	args := make([]any, 0, 10)
	if module := strings.TrimSpace(filter.Module); module != "" {
		conditions = append(conditions, "module=?")
		args = append(args, module)
	}
	switch strings.TrimSpace(filter.Result) {
	case "success":
		conditions = append(conditions, "result='success'")
	case "failure":
		conditions = append(conditions, "result<>'success'")
	}
	if keyword := strings.TrimSpace(filter.Query); keyword != "" {
		like := "%" + escapeLike(keyword) + "%"
		conditions = append(conditions,
			`(action LIKE ? ESCAPE '\' OR target LIKE ? ESCAPE '\' OR detail LIKE ? ESCAPE '\' OR ip LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like)
	}
	if start := strings.TrimSpace(filter.Start); start != "" {
		conditions = append(conditions, "at>=?")
		args = append(args, start)
	}
	if end := strings.TrimSpace(filter.End); end != "" {
		conditions = append(conditions, "at<=?")
		args = append(args, end)
	}
	where := strings.Join(conditions, " AND ")
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := `SELECT id,at,module,ip,action,target,detail,result,operation_id FROM audit_log WHERE ` +
		where + ` ORDER BY id DESC`
	listArgs := append([]any(nil), args...)
	if limit > 0 {
		query += ` LIMIT ? OFFSET ?`
		listArgs = append(listArgs, limit, offset)
	}
	rows, err := s.db.Query(query, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]domain.AuditLog, 0)
	for rows.Next() {
		var entry domain.AuditLog
		if err := rows.Scan(&entry.ID, &entry.At, &entry.Module, &entry.IP, &entry.Action,
			&entry.Target, &entry.Detail, &entry.Result, &entry.OperationID); err != nil {
			return nil, 0, err
		}
		items = append(items, entry)
	}
	return items, total, rows.Err()
}

func escapeLike(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

// CountAudit 返回审计记录总数。
func (s *Store) CountAudit() (int64, error) {
	var total int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM audit_log`).Scan(&total)
	return total, err
}

// DeleteAudit 按 ID 删除审计记录，返回实际删除数量。
func (s *Store) DeleteAudit(ids []int64) (int64, error) {
	unique := make([]int64, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return 0, nil
	}
	placeholders := make([]string, len(unique))
	args := make([]any, len(unique))
	for index, id := range unique {
		placeholders[index] = "?"
		args[index] = id
	}
	result, err := s.db.Exec(fmt.Sprintf(`DELETE FROM audit_log WHERE id IN (%s)`,
		strings.Join(placeholders, ",")), args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
