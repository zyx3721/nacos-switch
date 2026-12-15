// Package repository 封装 SQLite 持久化访问。
package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// Store 持有数据库连接并暴露各领域仓储方法。
type Store struct {
	db *sql.DB
}

// Open 打开并初始化 SQLite 数据库。
func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	pragmas := []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = NORMAL",
		"PRAGMA foreign_keys = ON",
	}
	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("init sqlite pragmas: %w", err)
		}
	}
	store := &Store{db: db}
	if err := store.ensureSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

// Close 关闭数据库连接。
func (s *Store) Close() error {
	return s.db.Close()
}

// ensureSchema 在启动时初始化数据库结构，只创建缺失的表与索引。
func (s *Store) ensureSchema() error {
	for _, statement := range schemaStatements {
		if _, err := s.db.Exec(statement); err != nil {
			return fmt.Errorf("execute schema statement: %w", err)
		}
	}
	if err := s.ensureVerifyColumns(); err != nil {
		return err
	}
	if err := s.ensureEnvironmentVerifyColumns(); err != nil {
		return err
	}
	if err := s.ensureEnvironmentOrderColumns(); err != nil {
		return err
	}
	if err := s.ensureEnvironmentBatchColumns(); err != nil {
		return err
	}
	if err := s.ensureEnvironmentSpugColumns(); err != nil {
		return err
	}
	if err := s.ensureSpugConfigColumns(); err != nil {
		return err
	}
	if err := s.ensureLogCheckColumns(); err != nil {
		return err
	}
	if err := s.ensureAgentRoleColumns(); err != nil {
		return err
	}
	if err := s.ensureNginxColumns(); err != nil {
		return err
	}
	return s.ensureAgentBinarySlots()
}

// Now 返回 UTC RFC3339 时间字符串。
func Now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// IsUniqueViolation 判断错误是否由指定列的唯一约束触发。
func IsUniqueViolation(err error, column string) bool {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	code := sqliteErr.Code()
	if code != 19 && code != 2067 {
		return false
	}
	return strings.Contains(sqliteErr.Error(), "UNIQUE constraint failed: "+column)
}

// BoolInt 将布尔值转成 SQLite 的 0/1。
func BoolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// IntBool 将 SQLite 的 0/1 转成布尔值。
func IntBool(value int) bool {
	return value != 0
}
