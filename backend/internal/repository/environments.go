package repository

import (
	"database/sql"
	"errors"

	"nacos-switch-backend/internal/domain"
)

// ErrNotFound 表示目标记录不存在。
var ErrNotFound = errors.New("记录不存在")

// ListEnvironments 返回全部环境配置，按名称排序。
func (s *Store) ListEnvironments() ([]domain.Environment, error) {
	rows, err := s.db.Query(`SELECT id,name,version,server_url,namespace_id,group_name,cluster_name,username,password_cipher,
		access_token_cipher,parallel,nginx_target_id,enabled,remark,created_at,updated_at
		FROM nacos_env ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]domain.Environment, 0)
	for rows.Next() {
		env, err := scanEnvironment(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, env)
	}
	return result, rows.Err()
}

// GetEnvironment 按 ID 读取环境配置，包含加密后的凭据。
func (s *Store) GetEnvironment(id int64) (domain.Environment, error) {
	row := s.db.QueryRow(`SELECT id,name,version,server_url,namespace_id,group_name,cluster_name,username,password_cipher,
		access_token_cipher,parallel,nginx_target_id,enabled,remark,created_at,updated_at
		FROM nacos_env WHERE id=?`, id)
	env, err := scanEnvironment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Environment{}, ErrNotFound
	}
	return env, err
}

// CreateEnvironment 新增环境并返回 ID。
func (s *Store) CreateEnvironment(env domain.Environment) (int64, error) {
	now := Now()
	result, err := s.db.Exec(`INSERT INTO nacos_env
		(name,version,server_url,namespace_id,group_name,cluster_name,username,password_cipher,access_token_cipher,
		 parallel,nginx_target_id,enabled,remark,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		env.Name, env.Version, env.ServerURL, env.Namespace, env.Group, env.Cluster, env.Username,
		env.PasswordCipher, env.AccessTokenCipher, env.Parallel, env.NginxTargetID, BoolInt(env.Enabled),
		env.Remark, now, now)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// UpdateEnvironment 更新环境配置。
func (s *Store) UpdateEnvironment(env domain.Environment) error {
	result, err := s.db.Exec(`UPDATE nacos_env SET
		name=?,version=?,server_url=?,namespace_id=?,group_name=?,cluster_name=?,username=?,
		password_cipher=?,access_token_cipher=?,parallel=?,nginx_target_id=?,enabled=?,remark=?,updated_at=?
		WHERE id=?`,
		env.Name, env.Version, env.ServerURL, env.Namespace, env.Group, env.Cluster, env.Username,
		env.PasswordCipher, env.AccessTokenCipher, env.Parallel, env.NginxTargetID, BoolInt(env.Enabled),
		env.Remark, Now(), env.ID)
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

// DeleteEnvironment 删除环境配置。
func (s *Store) DeleteEnvironment(id int64) error {
	result, err := s.db.Exec(`DELETE FROM nacos_env WHERE id=?`, id)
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

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEnvironment(row rowScanner) (domain.Environment, error) {
	var env domain.Environment
	var enabled int
	err := row.Scan(&env.ID, &env.Name, &env.Version, &env.ServerURL, &env.Namespace, &env.Group, &env.Cluster,
		&env.Username, &env.PasswordCipher, &env.AccessTokenCipher, &env.Parallel, &env.NginxTargetID,
		&enabled, &env.Remark, &env.CreatedAt, &env.UpdatedAt)
	if err != nil {
		return domain.Environment{}, err
	}
	env.Enabled = IntBool(enabled)
	env.HasPassword = env.PasswordCipher != ""
	env.HasToken = env.AccessTokenCipher != ""
	return env, nil
}
