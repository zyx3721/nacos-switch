package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"nacos-switch-backend/internal/domain"
)

// ErrNotFound 表示目标记录不存在。
var ErrNotFound = errors.New("记录不存在")

// ListEnvironments 返回全部环境配置，按名称排序。
func (s *Store) ListEnvironments() ([]domain.Environment, error) {
	rows, err := s.db.Query(`SELECT id,name,version,server_url,namespace_id,group_name,cluster_name,username,password_cipher,
		access_token_cipher,parallel,verify_buffer_sec,verify_interval_sec,verify_max_attempts,offline_verify_multiplier,online_verify_interval_sec,online_verify_max_attempts,nginx_target_id,enabled,sort_order,remark,created_at,updated_at,batch_plan_json,batch_plan_state_json,batch_bundles_json,spug_app_id,spug_deploy_map_json,spug_host_alias_json,spug_bindings_json,spug_require_offline,spug_poll_interval_sec,spug_poll_max_minutes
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	for index := range result {
		if err := s.attachEnvironmentNginxTargets(&result[index]); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// ReorderEnvironments 按给定顺序更新启用环境的展示顺序。
func (s *Store) ReorderEnvironments(ids []int64) error {
	if len(ids) == 0 {
		return errors.New("环境顺序不能为空")
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return errors.New("环境顺序包含无效或重复的 ID")
		}
		seen[id] = true
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for index, id := range ids {
		result, err := tx.Exec(`UPDATE nacos_env SET sort_order=?,updated_at=? WHERE id=? AND enabled=1`,
			index+1, Now(), id)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return fmt.Errorf("环境 #%d 不存在或已停用", id)
		}
	}
	return tx.Commit()
}

// GetEnvironment 按 ID 读取环境配置，包含加密后的凭据。
func (s *Store) GetEnvironment(id int64) (domain.Environment, error) {
	row := s.db.QueryRow(`SELECT id,name,version,server_url,namespace_id,group_name,cluster_name,username,password_cipher,
		access_token_cipher,parallel,verify_buffer_sec,verify_interval_sec,verify_max_attempts,offline_verify_multiplier,online_verify_interval_sec,online_verify_max_attempts,nginx_target_id,enabled,sort_order,remark,created_at,updated_at,batch_plan_json,batch_plan_state_json,batch_bundles_json,spug_app_id,spug_deploy_map_json,spug_host_alias_json,spug_bindings_json,spug_require_offline,spug_poll_interval_sec,spug_poll_max_minutes
		FROM nacos_env WHERE id=?`, id)
	env, err := scanEnvironment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Environment{}, ErrNotFound
	}
	if err != nil {
		return domain.Environment{}, err
	}
	if err := s.attachEnvironmentNginxTargets(&env); err != nil {
		return domain.Environment{}, err
	}
	return env, nil
}

// CreateEnvironment 新增环境并返回 ID。
func (s *Store) CreateEnvironment(env domain.Environment) (int64, error) {
	ids := domain.NormalizeNginxTargetIDs(env.NginxTargetIDs, env.NginxTargetID)
	now := Now()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	sortOrder := 0
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sort_order),0)+1 FROM nacos_env`).Scan(&sortOrder); err != nil {
		return 0, err
	}
	result, err := tx.Exec(`INSERT INTO nacos_env
		(name,version,server_url,namespace_id,group_name,cluster_name,username,password_cipher,access_token_cipher,
		 parallel,verify_buffer_sec,verify_interval_sec,verify_max_attempts,offline_verify_multiplier,online_verify_interval_sec,online_verify_max_attempts,nginx_target_id,enabled,sort_order,remark,created_at,updated_at,batch_plan_json,batch_plan_state_json,batch_bundles_json,spug_app_id,spug_deploy_map_json,spug_host_alias_json,spug_bindings_json,spug_require_offline,spug_poll_interval_sec,spug_poll_max_minutes)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		env.Name, env.Version, env.ServerURL, env.Namespace, env.Group, env.Cluster, env.Username,
		env.PasswordCipher, env.AccessTokenCipher, env.Parallel, env.OfflineVerifyBufferSec,
		env.OfflineVerifyIntervalSec, env.OfflineVerifyMaxAttempts, env.OfflineVerifyMultiplier,
		env.OnlineVerifyIntervalSec, env.OnlineVerifyMaxAttempts, domain.PrimaryNginxTargetID(ids),
		BoolInt(env.Enabled), sortOrder, env.Remark, now, now, marshalBatchPlan(env.BatchPlan),
		marshalBatchPlanState(env.BatchPlanState), marshalBatchBundles(env.BatchBundles),
		nullableInt64(env.SpugAppID),
		marshalSpugDeployMap(env.SpugDeployMap), marshalSpugHostAliases(env.SpugHostAliases),
		marshalSpugBindings(env.SpugBindings), BoolInt(env.SpugRequireOffline),
		env.SpugPollIntervalSec, env.SpugPollMaxMinutes)
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := replaceEnvironmentNginxTargets(tx, id, ids); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateEnvironment 更新环境配置。
func (s *Store) UpdateEnvironment(env domain.Environment) error {
	ids := domain.NormalizeNginxTargetIDs(env.NginxTargetIDs, env.NginxTargetID)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE nacos_env SET
		name=?,version=?,server_url=?,namespace_id=?,group_name=?,cluster_name=?,username=?,
		password_cipher=?,access_token_cipher=?,parallel=?,verify_buffer_sec=?,verify_interval_sec=?,verify_max_attempts=?,
		offline_verify_multiplier=?,online_verify_interval_sec=?,online_verify_max_attempts=?,
		nginx_target_id=?,enabled=?,remark=?,updated_at=?,batch_plan_json=?,batch_plan_state_json=?,batch_bundles_json=?,
		spug_app_id=?,spug_deploy_map_json=?,spug_host_alias_json=?,spug_bindings_json=?,spug_require_offline=?,spug_poll_interval_sec=?,spug_poll_max_minutes=?
		WHERE id=?`,
		env.Name, env.Version, env.ServerURL, env.Namespace, env.Group, env.Cluster, env.Username,
		env.PasswordCipher, env.AccessTokenCipher, env.Parallel, env.OfflineVerifyBufferSec,
		env.OfflineVerifyIntervalSec, env.OfflineVerifyMaxAttempts, env.OfflineVerifyMultiplier,
		env.OnlineVerifyIntervalSec, env.OnlineVerifyMaxAttempts, domain.PrimaryNginxTargetID(ids),
		BoolInt(env.Enabled), env.Remark, Now(), marshalBatchPlan(env.BatchPlan),
		marshalBatchPlanState(env.BatchPlanState), marshalBatchBundles(env.BatchBundles),
		nullableInt64(env.SpugAppID),
		marshalSpugDeployMap(env.SpugDeployMap), marshalSpugHostAliases(env.SpugHostAliases),
		marshalSpugBindings(env.SpugBindings), BoolInt(env.SpugRequireOffline),
		env.SpugPollIntervalSec, env.SpugPollMaxMinutes, env.ID)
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
	if err := replaceEnvironmentNginxTargets(tx, env.ID, ids); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteEnvironment 删除环境配置。
func (s *Store) DeleteEnvironment(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM environment_nginx_target WHERE env_id=?`, id); err != nil {
		return err
	}
	result, err := tx.Exec(`DELETE FROM nacos_env WHERE id=?`, id)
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

// ListEnvironmentNginxTargetIDs 返回环境绑定的全部 nginx 目标。
func (s *Store) ListEnvironmentNginxTargetIDs(envID int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT target_id FROM environment_nginx_target WHERE env_id=? ORDER BY sort_order,target_id`, envID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}

func (s *Store) attachEnvironmentNginxTargets(env *domain.Environment) error {
	ids, err := s.ListEnvironmentNginxTargetIDs(env.ID)
	if err != nil {
		return err
	}
	if len(ids) == 0 && env.NginxTargetID != nil && *env.NginxTargetID > 0 {
		ids = []int64{*env.NginxTargetID}
	}
	env.NginxTargetIDs = ids
	if env.NginxTargetID == nil && len(ids) > 0 {
		env.NginxTargetID = domain.PrimaryNginxTargetID(ids)
	}
	return nil
}

func replaceEnvironmentNginxTargets(tx *sql.Tx, envID int64, ids []int64) error {
	if _, err := tx.Exec(`DELETE FROM environment_nginx_target WHERE env_id=?`, envID); err != nil {
		return err
	}
	for index, targetID := range ids {
		if _, err := tx.Exec(`INSERT INTO environment_nginx_target(env_id,target_id,sort_order) VALUES(?,?,?)`,
			envID, targetID, index); err != nil {
			return err
		}
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

// UpdateEnvironmentBatchGroupState 只更新指定服务的分批进度，避免并发覆盖其他服务。
func (s *Store) UpdateEnvironmentBatchGroupState(id int64, serviceName string, state domain.BatchGroupState) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw string
	if err := tx.QueryRow(`SELECT batch_plan_state_json FROM nacos_env WHERE id=?`, id).Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	current, err := parseBatchPlanState(raw)
	if err != nil {
		return err
	}
	current[serviceName] = state
	if _, err := tx.Exec(`UPDATE nacos_env SET batch_plan_state_json=?,updated_at=? WHERE id=?`,
		marshalBatchPlanState(current), Now(), id); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateEnvironmentBatchPlanState 保存环境的分批进度状态。
func (s *Store) UpdateEnvironmentBatchPlanState(id int64, state domain.BatchPlanState) error {
	result, err := s.db.Exec(`UPDATE nacos_env SET batch_plan_state_json=?,updated_at=? WHERE id=?`,
		marshalBatchPlanState(state), Now(), id)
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

func scanEnvironment(row rowScanner) (domain.Environment, error) {
	var env domain.Environment
	var enabled int
	var planJSON, stateJSON, bundlesJSON, deployMapJSON, bindingsJSON, aliasJSON string
	var spugAppID sql.NullInt64
	var spugRequireOffline int
	err := row.Scan(&env.ID, &env.Name, &env.Version, &env.ServerURL, &env.Namespace, &env.Group, &env.Cluster,
		&env.Username, &env.PasswordCipher, &env.AccessTokenCipher, &env.Parallel,
		&env.OfflineVerifyBufferSec, &env.OfflineVerifyIntervalSec, &env.OfflineVerifyMaxAttempts,
		&env.OfflineVerifyMultiplier, &env.OnlineVerifyIntervalSec, &env.OnlineVerifyMaxAttempts,
		&env.NginxTargetID,
		&enabled, &env.SortOrder, &env.Remark, &env.CreatedAt, &env.UpdatedAt, &planJSON, &stateJSON, &bundlesJSON,
		&spugAppID, &deployMapJSON, &aliasJSON, &bindingsJSON, &spugRequireOffline,
		&env.SpugPollIntervalSec, &env.SpugPollMaxMinutes)
	if err != nil {
		return domain.Environment{}, err
	}
	plan, err := parseBatchPlan(planJSON)
	if err != nil {
		return domain.Environment{}, err
	}
	state, err := parseBatchPlanState(stateJSON)
	if err != nil {
		return domain.Environment{}, err
	}
	bundles, err := parseBatchBundles(bundlesJSON)
	if err != nil {
		return domain.Environment{}, err
	}
	deployMap, err := parseSpugDeployMap(deployMapJSON)
	if err != nil {
		return domain.Environment{}, err
	}
	bindings, err := parseSpugBindings(bindingsJSON)
	if err != nil {
		return domain.Environment{}, err
	}
	aliases, err := parseSpugHostAliases(aliasJSON)
	if err != nil {
		return domain.Environment{}, err
	}
	env.BatchPlan = plan
	env.BatchPlanState = state
	env.BatchBundles = bundles
	env.HasBatchPlan = len(plan) > 0
	env.HasBatchBundles = len(bundles) > 0
	if len(bindings) == 0 && spugAppID.Valid && spugAppID.Int64 > 0 {
		bindings = []domain.SpugAppBinding{{AppID: spugAppID.Int64, ServiceDeploys: deployMap}}
	}
	env.SpugBindings = bindings
	env.SpugDeployMap = deployMap
	if len(bindings) > 0 {
		id := bindings[0].AppID
		env.SpugAppID = &id
		env.SpugDeployMap = bindings[0].ServiceDeploys
	}
	env.SpugHostAliases = aliases
	env.SpugRequireOffline = IntBool(spugRequireOffline)
	if env.SpugPollIntervalSec <= 0 {
		env.SpugPollIntervalSec = 3
	}
	if env.SpugPollMaxMinutes <= 0 {
		env.SpugPollMaxMinutes = 30
	}
	env.HasSpugBinding = len(bindings) > 0
	env.VerifyBufferSec = env.OfflineVerifyBufferSec
	env.VerifyIntervalSec = env.OfflineVerifyIntervalSec
	env.VerifyMaxAttempts = env.OfflineVerifyMaxAttempts
	env.Enabled = IntBool(enabled)
	env.HasPassword = env.PasswordCipher != ""
	env.HasToken = env.AccessTokenCipher != ""
	return env, nil
}

func marshalBatchPlan(plan domain.BatchPlan) string {
	if len(plan) == 0 {
		return "{}"
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func marshalBatchPlanState(state domain.BatchPlanState) string {
	if len(state) == 0 {
		return "{}"
	}
	raw, err := json.Marshal(state)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func parseBatchPlan(raw string) (domain.BatchPlan, error) {
	plan := domain.BatchPlan{}
	if raw == "" || raw == "{}" {
		return plan, nil
	}
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		return nil, fmt.Errorf("解析环境分批计划失败: %w", err)
	}
	return plan, nil
}

func parseBatchPlanState(raw string) (domain.BatchPlanState, error) {
	state := domain.BatchPlanState{}
	if raw == "" || raw == "{}" {
		return state, nil
	}
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return nil, fmt.Errorf("解析环境分批进度失败: %w", err)
	}
	return state, nil
}

func marshalBatchBundles(bundles []domain.BatchBundle) string {
	if len(bundles) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(bundles)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func parseBatchBundles(raw string) ([]domain.BatchBundle, error) {
	bundles := make([]domain.BatchBundle, 0)
	if raw == "" || raw == "[]" {
		return bundles, nil
	}
	if err := json.Unmarshal([]byte(raw), &bundles); err != nil {
		return nil, fmt.Errorf("解析环境分批联动组失败: %w", err)
	}
	return bundles, nil
}

func nullableInt64(value *int64) any {
	if value == nil || *value <= 0 {
		return nil
	}
	return *value
}

func marshalSpugDeployMap(value map[string]int64) string {
	if len(value) == 0 {
		return "{}"
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func marshalSpugBindings(value []domain.SpugAppBinding) string {
	if len(value) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func parseSpugBindings(raw string) ([]domain.SpugAppBinding, error) {
	result := make([]domain.SpugAppBinding, 0)
	if raw == "" || raw == "[]" {
		return result, nil
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, fmt.Errorf("解析环境 Spug 发布绑定失败: %w", err)
	}
	for index := range result {
		if result[index].ServiceDeploys == nil {
			result[index].ServiceDeploys = map[string]int64{}
		}
	}
	return result, nil
}

func marshalSpugHostAliases(value map[string]string) string {
	if len(value) == 0 {
		return "{}"
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func parseSpugDeployMap(raw string) (map[string]int64, error) {
	result := make(map[string]int64)
	if raw == "" || raw == "{}" {
		return result, nil
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, fmt.Errorf("解析环境 Spug 服务映射失败: %w", err)
	}
	return result, nil
}

func parseSpugHostAliases(raw string) (map[string]string, error) {
	result := make(map[string]string)
	if raw == "" || raw == "{}" {
		return result, nil
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, fmt.Errorf("解析环境 Spug 主机别名失败: %w", err)
	}
	return result, nil
}
