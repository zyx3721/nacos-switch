package repository

import (
	"errors"
	"fmt"
	"log"
	"os"
)

// schemaStatements 是启动时幂等执行的建表语句。
var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS nacos_env (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		version TEXT NOT NULL DEFAULT '2.x',
		server_url TEXT NOT NULL DEFAULT '',
		namespace_id TEXT NOT NULL DEFAULT 'public',
		group_name TEXT NOT NULL DEFAULT 'DEFAULT_GROUP',
		cluster_name TEXT NOT NULL DEFAULT 'DEFAULT',
		username TEXT NOT NULL DEFAULT '',
		password_cipher TEXT NOT NULL DEFAULT '',
		access_token_cipher TEXT NOT NULL DEFAULT '',
		parallel INTEGER NOT NULL DEFAULT 8,
		verify_buffer_sec INTEGER NOT NULL DEFAULT 10,
		verify_interval_sec INTEGER NOT NULL DEFAULT 5,
		verify_max_attempts INTEGER NOT NULL DEFAULT 4,
		offline_verify_multiplier INTEGER NOT NULL DEFAULT 3,
		online_verify_interval_sec INTEGER NOT NULL DEFAULT 5,
		online_verify_max_attempts INTEGER NOT NULL DEFAULT 4,
		batch_plan_json TEXT NOT NULL DEFAULT '{}',
		batch_plan_state_json TEXT NOT NULL DEFAULT '{}',
		batch_bundles_json TEXT NOT NULL DEFAULT '[]',
		nginx_target_id INTEGER,
		enabled INTEGER NOT NULL DEFAULT 1,
		sort_order INTEGER NOT NULL DEFAULT 0,
		remark TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		FOREIGN KEY (nginx_target_id) REFERENCES nginx_target(id) ON DELETE SET NULL
	)`,
	`CREATE TABLE IF NOT EXISTS nginx_target (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		agent_id INTEGER NOT NULL,
		conf_path TEXT NOT NULL,
		enabled INTEGER NOT NULL DEFAULT 1,
		remark TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS agent (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		agent_uuid TEXT NOT NULL UNIQUE,
		hostname TEXT NOT NULL DEFAULT '',
		platform TEXT NOT NULL DEFAULT '',
		arch TEXT NOT NULL DEFAULT '',
		version TEXT NOT NULL DEFAULT '',
		ip TEXT NOT NULL DEFAULT '',
		role TEXT NOT NULL DEFAULT 'nginx',
		roles TEXT NOT NULL DEFAULT '',
		log_path TEXT NOT NULL DEFAULT '',
		ips TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'offline',
		auto_update INTEGER NOT NULL DEFAULT 1,
		last_seen_at TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS agent_token (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		token TEXT NOT NULL UNIQUE,
		hostname TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL DEFAULT 1,
		last_seen_at TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS agent_binary (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		platform TEXT NOT NULL,
		arch TEXT NOT NULL,
		version TEXT NOT NULL,
		go_version TEXT NOT NULL DEFAULT '',
		file_name TEXT NOT NULL,
		file_path TEXT NOT NULL,
		sha256 TEXT NOT NULL,
		size INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS agent_task (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		task_key TEXT NOT NULL UNIQUE,
		agent_id INTEGER NOT NULL,
		type TEXT NOT NULL,
		payload TEXT NOT NULL DEFAULT '{}',
		status TEXT NOT NULL DEFAULT 'pending',
		result TEXT NOT NULL DEFAULT '',
		error TEXT NOT NULL DEFAULT '',
		operator_ip TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		started_at TEXT NOT NULL DEFAULT '',
		finished_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS operation (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		env_id INTEGER NOT NULL,
		action TEXT NOT NULL,
		nginx_target_id INTEGER,
		source_ip TEXT NOT NULL DEFAULT '',
		note TEXT NOT NULL DEFAULT '',
		total INTEGER NOT NULL DEFAULT 0,
		success INTEGER NOT NULL DEFAULT 0,
		skipped INTEGER NOT NULL DEFAULT 0,
		failed INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'running',
		message TEXT NOT NULL DEFAULT '',
		verify_status TEXT NOT NULL DEFAULT '',
		verify_message TEXT NOT NULL DEFAULT '',
		verify_phase TEXT NOT NULL DEFAULT '',
		verify_round INTEGER NOT NULL DEFAULT 0,
		verify_buffer_sec INTEGER NOT NULL DEFAULT 0,
		verify_interval_sec INTEGER NOT NULL DEFAULT 0,
		verify_max_attempts INTEGER NOT NULL DEFAULT 0,
		verify_total_attempts INTEGER NOT NULL DEFAULT 0,
		verify_deadline_at TEXT NOT NULL DEFAULT '',
		verify_started_at TEXT NOT NULL DEFAULT '',
		verify_finished_at TEXT NOT NULL DEFAULT '',
		started_at TEXT NOT NULL DEFAULT '',
		finished_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS operation_item (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		operation_id INTEGER NOT NULL,
		service_name TEXT NOT NULL,
		ip TEXT NOT NULL,
		port INTEGER NOT NULL,
		cluster_name TEXT NOT NULL DEFAULT '',
		prev_enabled INTEGER NOT NULL DEFAULT 1,
		result TEXT NOT NULL DEFAULT '',
		nginx_result TEXT NOT NULL DEFAULT '',
		nginx_results TEXT NOT NULL DEFAULT '',
		message TEXT NOT NULL DEFAULT '',
		verify_result TEXT NOT NULL DEFAULT '',
		verify_message TEXT NOT NULL DEFAULT '',
		verify_round INTEGER NOT NULL DEFAULT 0,
		verify_path TEXT NOT NULL DEFAULT '',
		duration_ms INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS environment_nginx_target (
		env_id INTEGER NOT NULL,
		target_id INTEGER NOT NULL,
		sort_order INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (env_id, target_id)
	)`,
	`CREATE TABLE IF NOT EXISTS operation_nginx_target (
		operation_id INTEGER NOT NULL,
		target_id INTEGER NOT NULL,
		target_name TEXT NOT NULL DEFAULT '',
		sort_order INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (operation_id, target_id)
	)`,
	`CREATE TABLE IF NOT EXISTS nginx_change (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		target_id INTEGER NOT NULL,
		operation_id INTEGER,
		address TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT '',
		line_start INTEGER NOT NULL DEFAULT 0,
		line_end INTEGER NOT NULL DEFAULT 0,
		backup_file TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT 'disabled',
		created_at TEXT NOT NULL DEFAULT '',
		restored_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS audit_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		at TEXT NOT NULL DEFAULT '',
		module TEXT NOT NULL DEFAULT '',
		ip TEXT NOT NULL DEFAULT '',
		action TEXT NOT NULL DEFAULT '',
		target TEXT NOT NULL DEFAULT '',
		detail TEXT NOT NULL DEFAULT '',
		result TEXT NOT NULL DEFAULT 'success',
		operation_id INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS app_secret (
		name TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		created_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS spug_config (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		base_url TEXT NOT NULL DEFAULT '',
		auth_mode TEXT NOT NULL DEFAULT 'password',
		username TEXT NOT NULL DEFAULT '',
		password_cipher TEXT NOT NULL DEFAULT '',
		token_cipher TEXT NOT NULL DEFAULT '',
		version TEXT NOT NULL DEFAULT 'auto',
		enabled INTEGER NOT NULL DEFAULT 0,
		cache_minutes INTEGER NOT NULL DEFAULT 60,
		request_timeout_sec INTEGER NOT NULL DEFAULT 60,
		last_check_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS spug_release_link (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		env_id INTEGER NOT NULL,
		operation_id INTEGER NOT NULL DEFAULT 0,
		app_id INTEGER NOT NULL,
		deploy_id INTEGER NOT NULL,
		request_id INTEGER NOT NULL,
		host_ids_json TEXT NOT NULL DEFAULT '[]',
		version TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		operator_ip TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS idx_spug_release_link_request ON spug_release_link(request_id)`,
	`CREATE INDEX IF NOT EXISTS idx_spug_release_link_operation ON spug_release_link(operation_id)`,
	`CREATE TABLE IF NOT EXISTS spug_release_monitor (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		batch_id TEXT NOT NULL,
		env_id INTEGER NOT NULL,
		operation_id INTEGER NOT NULL DEFAULT 0,
		request_id INTEGER NOT NULL,
		service_names_json TEXT NOT NULL DEFAULT '[]',
		addresses_json TEXT NOT NULL DEFAULT '[]',
		nginx_target_ids_json TEXT NOT NULL DEFAULT '[]',
		release_status TEXT NOT NULL DEFAULT 'monitoring',
		restore_status TEXT NOT NULL DEFAULT 'pending',
		mode TEXT NOT NULL DEFAULT 'all',
		attempts INTEGER NOT NULL DEFAULT 0,
		last_status TEXT NOT NULL DEFAULT '',
		last_error TEXT NOT NULL DEFAULT '',
		poll_interval_sec INTEGER NOT NULL DEFAULT 3,
		deadline_at TEXT NOT NULL DEFAULT '',
		last_poll_at TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		finished_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS idx_spug_release_monitor_batch ON spug_release_monitor(batch_id)`,
	`CREATE INDEX IF NOT EXISTS idx_spug_release_monitor_status ON spug_release_monitor(release_status)`,
	`CREATE INDEX IF NOT EXISTS idx_spug_release_monitor_request ON spug_release_monitor(request_id)`,
	`CREATE INDEX IF NOT EXISTS idx_operation_started ON operation(started_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_operation_status ON operation(status, id DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_operation_env ON operation(env_id)`,
	`CREATE INDEX IF NOT EXISTS idx_operation_item_op ON operation_item(operation_id)`,
	`CREATE INDEX IF NOT EXISTS idx_nginx_change_target ON nginx_change(target_id, address)`,
	`CREATE INDEX IF NOT EXISTS idx_environment_nginx_target_env ON environment_nginx_target(env_id)`,
	`CREATE INDEX IF NOT EXISTS idx_operation_nginx_target_op ON operation_nginx_target(operation_id)`,
	`INSERT OR IGNORE INTO environment_nginx_target(env_id, target_id, sort_order)
		SELECT id, nginx_target_id, 0 FROM nacos_env WHERE nginx_target_id IS NOT NULL AND nginx_target_id > 0`,
	`DELETE FROM environment_nginx_target WHERE target_id NOT IN (SELECT id FROM nginx_target)`,
	`CREATE INDEX IF NOT EXISTS idx_agent_task_agent ON agent_task(agent_id, created_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_at ON audit_log(at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_module ON audit_log(module)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_result ON audit_log(result)`,
}

// ensureNginxColumns 为旧库补充多目标结果字段，可重复执行。
func (s *Store) ensureNginxColumns() error {
	columns := []struct {
		table  string
		column string
		ddl    string
	}{
		{"operation_item", "nginx_results", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, item := range columns {
		exists, err := s.hasColumn(item.table, item.column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := s.db.Exec("ALTER TABLE " + item.table + " ADD COLUMN " + item.column + " " + item.ddl); err != nil {
			return fmt.Errorf("add column %s.%s: %w", item.table, item.column, err)
		}
	}
	return nil
}

// ensureVerifyColumns 为旧库补充下线复核字段，可重复执行。
func (s *Store) ensureVerifyColumns() error {
	columns := []struct {
		table  string
		column string
		ddl    string
	}{
		{"operation", "verify_status", "TEXT NOT NULL DEFAULT ''"},
		{"operation", "verify_message", "TEXT NOT NULL DEFAULT ''"},
		{"operation", "verify_started_at", "TEXT NOT NULL DEFAULT ''"},
		{"operation", "verify_finished_at", "TEXT NOT NULL DEFAULT ''"},
		{"operation_item", "verify_result", "TEXT NOT NULL DEFAULT ''"},
		{"operation_item", "verify_message", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, item := range columns {
		exists, err := s.hasColumn(item.table, item.column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := s.db.Exec("ALTER TABLE " + item.table + " ADD COLUMN " + item.column + " " + item.ddl); err != nil {
			return fmt.Errorf("add column %s.%s: %w", item.table, item.column, err)
		}
	}
	return nil
}

type columnSpec struct {
	table  string
	column string
	ddl    string
}

// ensureColumns 按列定义幂等补列。
func (s *Store) ensureColumns(columns []columnSpec) error {
	for _, item := range columns {
		exists, err := s.hasColumn(item.table, item.column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := s.db.Exec("ALTER TABLE " + item.table + " ADD COLUMN " + item.column + " " + item.ddl); err != nil {
			return fmt.Errorf("add column %s.%s: %w", item.table, item.column, err)
		}
	}
	return nil
}

// ensureEnvironmentVerifyColumns 为旧库补充环境级日志检查参数。
func (s *Store) ensureEnvironmentVerifyColumns() error {
	return s.ensureColumns([]columnSpec{
		{"nacos_env", "verify_buffer_sec", "INTEGER NOT NULL DEFAULT 10"},
		{"nacos_env", "verify_interval_sec", "INTEGER NOT NULL DEFAULT 5"},
		{"nacos_env", "verify_max_attempts", "INTEGER NOT NULL DEFAULT 4"},
		{"nacos_env", "offline_verify_multiplier", "INTEGER NOT NULL DEFAULT 3"},
		{"nacos_env", "online_verify_interval_sec", "INTEGER NOT NULL DEFAULT 5"},
		{"nacos_env", "online_verify_max_attempts", "INTEGER NOT NULL DEFAULT 4"},
	})
}

// ensureEnvironmentBatchColumns 为旧库补充分批计划与批次进度字段。
func (s *Store) ensureEnvironmentBatchColumns() error {
	return s.ensureColumns([]columnSpec{
		{"nacos_env", "batch_plan_json", "TEXT NOT NULL DEFAULT '{}'"},
		{"nacos_env", "batch_plan_state_json", "TEXT NOT NULL DEFAULT '{}'"},
		{"nacos_env", "batch_bundles_json", "TEXT NOT NULL DEFAULT '[]'"},
	})
}

// ensureEnvironmentSpugColumns 为旧库补充 Spug 发布联动绑定字段。
func (s *Store) ensureEnvironmentSpugColumns() error {
	return s.ensureColumns([]columnSpec{
		{"nacos_env", "spug_app_id", "INTEGER"},
		{"nacos_env", "spug_deploy_map_json", "TEXT NOT NULL DEFAULT '{}'"},
		{"nacos_env", "spug_host_alias_json", "TEXT NOT NULL DEFAULT '{}'"},
		{"nacos_env", "spug_bindings_json", "TEXT NOT NULL DEFAULT '[]'"},
		{"nacos_env", "spug_require_offline", "INTEGER NOT NULL DEFAULT 1"},
		{"nacos_env", "spug_poll_interval_sec", "INTEGER NOT NULL DEFAULT 3"},
		{"nacos_env", "spug_poll_max_minutes", "INTEGER NOT NULL DEFAULT 30"},
	})
}

// ensureSpugConfigColumns 为旧库补充 Spug 连接缓存时长与请求超时字段。
func (s *Store) ensureSpugConfigColumns() error {
	return s.ensureColumns([]columnSpec{
		{"spug_config", "cache_minutes", "INTEGER NOT NULL DEFAULT 60"},
		{"spug_config", "request_timeout_sec", "INTEGER NOT NULL DEFAULT 60"},
	})
}

// ensureEnvironmentOrderColumns 为旧库补充环境展示顺序字段。
func (s *Store) ensureEnvironmentOrderColumns() error {
	return s.ensureColumns([]columnSpec{
		{"nacos_env", "sort_order", "INTEGER NOT NULL DEFAULT 0"},
	})
}

// ensureLogCheckColumns 为旧库补充日志检查阶段字段。
func (s *Store) ensureLogCheckColumns() error {
	return s.ensureColumns([]columnSpec{
		{"operation", "verify_phase", "TEXT NOT NULL DEFAULT ''"},
		{"operation", "verify_round", "INTEGER NOT NULL DEFAULT 0"},
		{"operation", "verify_buffer_sec", "INTEGER NOT NULL DEFAULT 0"},
		{"operation", "verify_interval_sec", "INTEGER NOT NULL DEFAULT 0"},
		{"operation", "verify_max_attempts", "INTEGER NOT NULL DEFAULT 0"},
		{"operation", "verify_total_attempts", "INTEGER NOT NULL DEFAULT 0"},
		{"operation", "verify_deadline_at", "TEXT NOT NULL DEFAULT ''"},
		{"operation_item", "verify_round", "INTEGER NOT NULL DEFAULT 0"},
		{"operation_item", "verify_path", "TEXT NOT NULL DEFAULT ''"},
	})
}

// ensureAgentRoleColumns 为旧库补充 Agent 角色与日志路径字段。
func (s *Store) ensureAgentRoleColumns() error {
	return s.ensureColumns([]columnSpec{
		{"agent", "role", "TEXT NOT NULL DEFAULT 'nginx'"},
		{"agent", "roles", "TEXT NOT NULL DEFAULT ''"},
		{"agent", "log_path", "TEXT NOT NULL DEFAULT ''"},
		{"agent", "ips", "TEXT NOT NULL DEFAULT ''"},
	})
}

// hasColumn 判断表是否已包含指定列。
func (s *Store) hasColumn(table, column string) (bool, error) {
	rows, err := s.db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false, fmt.Errorf("inspect table %s: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid          int
			name         string
			columnType   string
			notNull      int
			defaultValue any
			primaryKey   int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, fmt.Errorf("scan table %s columns: %w", table, err)
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// ensureAgentBinarySlots 将历史重复的托管二进制收敛为每个平台与架构仅保留最新一份。
func (s *Store) ensureAgentBinarySlots() error {
	rows, err := s.db.Query(`SELECT id,platform,arch,file_path FROM agent_binary ORDER BY id DESC`)
	if err != nil {
		return fmt.Errorf("query agent binaries for slot migration: %w", err)
	}
	seen := make(map[string]bool)
	staleIDs := make([]int64, 0)
	stalePaths := make([]string, 0)
	for rows.Next() {
		var id int64
		var platform, arch, path string
		if err := rows.Scan(&id, &platform, &arch, &path); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan agent binary for slot migration: %w", err)
		}
		key := platform + "\x00" + arch
		if seen[key] {
			staleIDs = append(staleIDs, id)
			if path != "" {
				stalePaths = append(stalePaths, path)
			}
			continue
		}
		seen[key] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate agent binaries for slot migration: %w", err)
	}
	_ = rows.Close()
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin agent binary slot migration: %w", err)
	}
	for _, id := range staleIDs {
		if _, err := tx.Exec(`DELETE FROM agent_binary WHERE id=?`, id); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("delete duplicate agent binary %d: %w", id, err)
		}
	}
	if _, err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_binary_slot ON agent_binary(platform, arch)`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("create agent binary slot index: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit agent binary slot migration: %w", err)
	}
	for _, path := range stalePaths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("remove duplicate agent binary file %s: %v", path, err)
		}
	}
	return nil
}
