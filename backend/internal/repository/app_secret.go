package repository

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
)

const credentialKeyName = "credential_key"

// EnsureEncryptionKey 返回数据库中的凭据加密密钥，首次启动时生成并持久化。
func (s *Store) EnsureEncryptionKey() (string, error) {
	key, err := s.credentialKey()
	if err != nil {
		return "", err
	}
	if key != "" {
		return key, nil
	}
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	candidate := hex.EncodeToString(buffer)
	if _, err := s.db.Exec(`INSERT OR IGNORE INTO app_secret(name,value,created_at) VALUES(?,?,?)`,
		credentialKeyName, candidate, Now()); err != nil {
		return "", err
	}
	key, err = s.credentialKey()
	if err != nil {
		return "", err
	}
	if key == "" {
		return "", errors.New("credential key was not persisted")
	}
	return key, nil
}

func (s *Store) credentialKey() (string, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM app_secret WHERE name=?`, credentialKeyName).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(value), nil
}
