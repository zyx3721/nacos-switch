package router

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/service"
)

type reorderEnvironmentsRequest struct {
	IDs []int64 `json:"ids"`
}

type copyEnvironmentRequest struct {
	CopyBatchPlan bool `json:"copyBatchPlan"`
}

type environmentProbeRequest struct {
	EnvID       int64  `json:"envId"`
	Version     string `json:"version"`
	ServerURL   string `json:"serverUrl"`
	Namespace   string `json:"namespace"`
	Group       string `json:"group"`
	Cluster     string `json:"cluster"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	AccessToken string `json:"accessToken"`
}

type environmentRequest struct {
	Name                     string                  `json:"name"`
	Version                  string                  `json:"version"`
	ServerURL                string                  `json:"serverUrl"`
	Namespace                string                  `json:"namespace"`
	Group                    string                  `json:"group"`
	Cluster                  string                  `json:"cluster"`
	Username                 string                  `json:"username"`
	Password                 string                  `json:"password"`
	AccessToken              string                  `json:"accessToken"`
	Parallel                 int                     `json:"parallel"`
	VerifyBufferSec          *int                    `json:"verifyBufferSec"`
	VerifyIntervalSec        *int                    `json:"verifyIntervalSec"`
	VerifyMaxAttempts        *int                    `json:"verifyMaxAttempts"`
	OfflineVerifyBufferSec   *int                    `json:"offlineVerifyBufferSec"`
	OfflineVerifyIntervalSec *int                    `json:"offlineVerifyIntervalSec"`
	OfflineVerifyMaxAttempts *int                    `json:"offlineVerifyMaxAttempts"`
	OfflineVerifyMultiplier  *int                    `json:"offlineVerifyMultiplier"`
	OnlineVerifyIntervalSec  *int                    `json:"onlineVerifyIntervalSec"`
	OnlineVerifyMaxAttempts  *int                    `json:"onlineVerifyMaxAttempts"`
	NginxTargetID            *int64                  `json:"nginxTargetId"`
	NginxTargetIDs           []int64                 `json:"nginxTargetIds"`
	BatchPlan                *domain.BatchPlan       `json:"batchPlan"`
	BatchBundles             *[]domain.BatchBundle   `json:"batchBundles"`
	SpugAppID                *int64                  `json:"spugAppId"`
	SpugDeployMap            map[string]int64        `json:"spugDeployMap"`
	SpugBindings             []domain.SpugAppBinding `json:"spugBindings"`
	SpugHostAliases          map[string]string       `json:"spugHostAliases"`
	SpugRequireOffline       *bool                   `json:"spugRequireOffline"`
	SpugPollIntervalSec      *int                    `json:"spugPollIntervalSec"`
	SpugPollMaxMinutes       *int                    `json:"spugPollMaxMinutes"`
	Enabled                  *bool                   `json:"enabled"`
	Remark                   string                  `json:"remark"`
}

func (a *App) listEnvironments(w http.ResponseWriter, _ *http.Request) {
	items, err := a.store.ListEnvironments()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, items)
}

func (a *App) reorderEnvironments(w http.ResponseWriter, r *http.Request) {
	var request reorderEnvironmentsRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := a.store.ReorderEnvironments(request.IDs); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, map[string]bool{"reordered": true})
}

func (a *App) getEnvironment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	env, err := a.store.GetEnvironment(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, env)
}

func (a *App) createEnvironment(w http.ResponseWriter, r *http.Request) {
	var request environmentRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	env, err := a.environmentFromRequest(request, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := a.store.CreateEnvironment(env)
	if err != nil {
		if repository.IsUniqueViolation(err, "nacos_env.name") {
			writeError(w, http.StatusConflict, fmt.Sprintf("环境名称 %s 已存在", env.Name))
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.recordAudit(r, service.AuditModuleEnvironments, "创建环境", env.Name,
		fmt.Sprintf("环境 %s 已创建（Nacos %s，服务地址 %s）", env.Name, env.Version, env.ServerURL),
		service.AuditResultSuccess)
	created, err := a.store.GetEnvironment(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, created)
}

func (a *App) updateEnvironment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	existing, err := a.store.GetEnvironment(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var request environmentRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	env, err := a.environmentFromRequest(request, &existing)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	env.ID = id
	if err := a.store.UpdateEnvironment(env); err != nil {
		if repository.IsUniqueViolation(err, "nacos_env.name") {
			writeError(w, http.StatusConflict, fmt.Sprintf("环境名称 %s 已存在", env.Name))
			return
		}
		writeStoreError(w, err)
		return
	}
	if changes := environmentChangeItems(existing, env); len(changes) > 0 {
		a.recordAudit(r, service.AuditModuleEnvironments, "更新环境", existing.Name,
			"环境 "+existing.Name+" 已更新"+service.AuditChangeSuffix(changes),
			service.AuditResultSuccess)
	}
	updated, _ := a.store.GetEnvironment(id)
	writeOK(w, updated)
}

func (a *App) deleteEnvironment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	running, err := a.store.HasRunningOperation(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if running {
		writeError(w, http.StatusConflict, "该环境存在运行中的批次，暂不能删除")
		return
	}
	env, _ := a.store.GetEnvironment(id)
	if err := a.store.DeleteEnvironment(id); err != nil {
		writeStoreError(w, err)
		return
	}
	a.recordAudit(r, service.AuditModuleEnvironments, "删除环境", env.Name,
		"环境 "+env.Name+" 已删除", service.AuditResultSuccess)
	writeOK(w, map[string]bool{"deleted": true})
}

func (a *App) copyEnvironment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var request copyEnvironmentRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	source, err := a.store.GetEnvironment(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	items, err := a.store.ListEnvironments()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	names := make(map[string]bool, len(items))
	for _, item := range items {
		names[item.Name] = true
	}
	base := source.Name + " 副本"
	name := base
	for index := 2; names[name]; index++ {
		name = fmt.Sprintf("%s %d", base, index)
	}
	copied := source
	copied.ID = 0
	copied.Name = name
	copied.Enabled = false
	copied.BatchPlan = domain.BatchPlan{}
	copied.BatchPlanState = domain.BatchPlanState{}
	copied.BatchBundles = nil
	if request.CopyBatchPlan && source.HasBatchPlan {
		copied.BatchPlan = source.BatchPlan
		copied.BatchPlanState = service.InitializeBatchPlanState(source.BatchPlan)
		copied.BatchBundles = append([]domain.BatchBundle{}, source.BatchBundles...)
	}
	copied.HasBatchPlan = len(copied.BatchPlan) > 0
	copied.HasBatchBundles = len(copied.BatchBundles) > 0
	newID, err := a.store.CreateEnvironment(copied)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	auditDetail := "环境 " + source.Name + " 已复制为 " + name
	if copied.HasBatchPlan {
		auditDetail += "；已复制分批计划"
	}
	if copied.HasBatchBundles {
		auditDetail += "与分批联动组"
	}
	a.recordAudit(r, service.AuditModuleEnvironments, "复制环境", source.Name,
		auditDetail, service.AuditResultSuccess)
	created, _ := a.store.GetEnvironment(newID)
	writeOK(w, created)
}

func (a *App) testEnvironment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	env, err := a.store.GetEnvironment(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	env, err = a.decryptEnvironment(env)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取环境凭据失败: "+err.Error())
		return
	}
	a.probeEnvironment(w, r, env)
}

// testEnvironmentForm 使用当前表单值测试连接，不保存环境。
func (a *App) testEnvironmentForm(w http.ResponseWriter, r *http.Request) {
	var request environmentProbeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	env, err := a.environmentForProbe(request)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	a.probeEnvironment(w, r, env)
}

// previewEnvironmentInstances 使用当前表单值加载实例，不保存环境。
func (a *App) previewEnvironmentInstances(w http.ResponseWriter, r *http.Request) {
	var request environmentProbeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	env, err := a.environmentForProbe(request)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	result, err := a.instances.Load(ctx, env, 30*time.Second)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeOK(w, result)
}

func (a *App) probeEnvironment(w http.ResponseWriter, r *http.Request, env domain.Environment) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	message, probeErr := nacos.New(env, 15*time.Second).Probe(ctx)
	elapsed := time.Since(started).Milliseconds()
	if probeErr != nil {
		writeOK(w, map[string]any{"ok": false, "message": probeErr.Error(), "elapsedMs": elapsed})
		return
	}
	writeOK(w, map[string]any{"ok": true, "message": message, "elapsedMs": elapsed})
}

func (a *App) environmentForProbe(request environmentProbeRequest) (domain.Environment, error) {
	version := strings.TrimSpace(request.Version)
	if version == "" {
		version = "2.x"
	}
	normalized, err := normalizeVersion(version)
	if err != nil {
		return domain.Environment{}, err
	}
	serverURL := strings.TrimRight(strings.TrimSpace(request.ServerURL), "/")
	if serverURL == "" {
		return domain.Environment{}, errors.New("Nacos 地址不能为空")
	}
	if !strings.HasPrefix(serverURL, "http://") && !strings.HasPrefix(serverURL, "https://") {
		return domain.Environment{}, errors.New("Nacos 地址必须以 http:// 或 https:// 开头")
	}
	namespace := strings.TrimSpace(request.Namespace)
	if namespace == "" {
		namespace = "public"
	}
	group := strings.TrimSpace(request.Group)
	if group == "" {
		group = "DEFAULT_GROUP"
	}
	cluster := strings.TrimSpace(request.Cluster)
	if cluster == "" {
		cluster = "DEFAULT"
	}
	env := domain.Environment{
		Version:     normalized,
		ServerURL:   serverURL,
		Namespace:   namespace,
		Group:       group,
		Cluster:     cluster,
		Username:    strings.TrimSpace(request.Username),
		Password:    request.Password,
		AccessToken: request.AccessToken,
	}
	if request.EnvID > 0 {
		existing, err := a.store.GetEnvironment(request.EnvID)
		if err != nil {
			return domain.Environment{}, err
		}
		existing, err = a.decryptEnvironment(existing)
		if err != nil {
			return domain.Environment{}, err
		}
		env.Name = existing.Name
		if env.Password == "" {
			env.Password = existing.Password
		}
		if env.AccessToken == "" {
			env.AccessToken = existing.AccessToken
		}
		if env.Username == "" {
			env.Username = existing.Username
		}
	}
	return env, nil
}

func (a *App) loadInstances(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	env, err := a.store.GetEnvironment(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	env, err = a.decryptEnvironment(env)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取环境凭据失败: "+err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	result, err := a.instances.Load(ctx, env, 30*time.Second)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	allInstances := result.Instances
	filtered := make([]nacos.Instance, 0, len(result.Instances))
	for _, instance := range result.Instances {
		if query != "" {
			haystack := strings.ToLower(instance.ServiceName + " " + instance.IP + " " + instance.Cluster)
			if !strings.Contains(haystack, query) {
				continue
			}
		}
		switch status {
		case "enabled":
			if !instance.Enabled {
				continue
			}
		case "disabled":
			if instance.Enabled {
				continue
			}
		case "unhealthy":
			if instance.Healthy {
				continue
			}
		}
		filtered = append(filtered, instance)
	}
	result.Instances = filtered
	batchWarnings := make([]string, 0)
	if !a.hasActiveBatchPlanActivity(env.ID) {
		freshEnv, err := a.store.GetEnvironment(env.ID)
		if err != nil {
			log.Printf("reload environment for batch plan reconcile failed, env=%d: %v", env.ID, err)
		} else {
			env.BatchPlan = freshEnv.BatchPlan
			env.BatchPlanState = freshEnv.BatchPlanState
			if recovered, recoveries := service.ReconcileBatchPlanState(env.BatchPlan, env.BatchPlanState, allInstances); len(recoveries) > 0 {
				if err := a.store.UpdateEnvironmentBatchPlanState(env.ID, recovered); err != nil {
					log.Printf("reconcile batch plan state failed, env=%d: %v", env.ID, err)
				} else {
					env.BatchPlanState = recovered
					for _, item := range recoveries {
						batchWarnings = append(batchWarnings, fmt.Sprintf("检测到服务 %s 第 %d/%d 批已恢复在线，批次进度已自动恢复", item.ServiceName, item.GroupIndex, item.TotalGroups))
					}
					a.recordBatchPlanRecoveries(r, env, recoveries)
				}
			}
		}
	}
	batchPlans, resolvedWarnings := service.ResolveBatchPlan(env.BatchPlan, env.BatchPlanState, result.Instances)
	batchWarnings = append(batchWarnings, resolvedWarnings...)
	batchBundles := service.NormalizeBatchBundles(env.BatchPlan, env.BatchBundles)
	writeOK(w, map[string]any{
		"instances":     result.Instances,
		"services":      result.Services,
		"warnings":      result.Warnings,
		"elapsedMs":     result.ElapsedMS,
		"batchPlans":    batchPlans,
		"batchBundles":  batchBundles,
		"batchWarnings": batchWarnings,
	})
}

func (a *App) environmentFromRequest(request environmentRequest, existing *domain.Environment) (domain.Environment, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" {
		return domain.Environment{}, errors.New("环境名称不能为空")
	}
	serverURL := strings.TrimRight(strings.TrimSpace(request.ServerURL), "/")
	if serverURL == "" {
		return domain.Environment{}, errors.New("Nacos 地址不能为空")
	}
	if !strings.HasPrefix(serverURL, "http://") && !strings.HasPrefix(serverURL, "https://") {
		return domain.Environment{}, errors.New("Nacos 地址必须以 http:// 或 https:// 开头")
	}
	version, err := normalizeVersion(request.Version)
	if err != nil {
		return domain.Environment{}, err
	}
	namespace := strings.TrimSpace(request.Namespace)
	if namespace == "" {
		namespace = "public"
	}
	group := strings.TrimSpace(request.Group)
	if group == "" {
		group = "DEFAULT_GROUP"
	}
	cluster := strings.TrimSpace(request.Cluster)
	if cluster == "" {
		cluster = "DEFAULT"
	}
	parallel := request.Parallel
	if parallel == 0 {
		parallel = 8
	}
	if parallel < 1 || parallel > 64 {
		return domain.Environment{}, errors.New("并发数必须在 1-64 之间")
	}
	offlineVerifyBufferSec := 10
	if request.OfflineVerifyBufferSec != nil {
		offlineVerifyBufferSec = *request.OfflineVerifyBufferSec
	} else if request.VerifyBufferSec != nil {
		offlineVerifyBufferSec = *request.VerifyBufferSec
	}
	if offlineVerifyBufferSec < 0 || offlineVerifyBufferSec > 600 {
		return domain.Environment{}, errors.New("下线缓冲秒数必须在 0-600 之间")
	}
	offlineVerifyIntervalSec := 5
	if request.OfflineVerifyIntervalSec != nil {
		offlineVerifyIntervalSec = *request.OfflineVerifyIntervalSec
	} else if request.VerifyIntervalSec != nil {
		offlineVerifyIntervalSec = *request.VerifyIntervalSec
	}
	if offlineVerifyIntervalSec < 1 || offlineVerifyIntervalSec > 60 {
		return domain.Environment{}, errors.New("下线每轮等待秒数必须在 1-60 之间")
	}
	offlineVerifyMaxAttempts := 4
	if request.OfflineVerifyMaxAttempts != nil {
		offlineVerifyMaxAttempts = *request.OfflineVerifyMaxAttempts
	} else if request.VerifyMaxAttempts != nil {
		offlineVerifyMaxAttempts = *request.VerifyMaxAttempts
	}
	if offlineVerifyMaxAttempts < 1 || offlineVerifyMaxAttempts > 20 {
		return domain.Environment{}, errors.New("下线最大检查轮数必须在 1-20 之间")
	}
	offlineVerifyMultiplier := 3
	if request.OfflineVerifyMultiplier != nil {
		offlineVerifyMultiplier = *request.OfflineVerifyMultiplier
	}
	if offlineVerifyMultiplier < 2 {
		return domain.Environment{}, errors.New("下线总轮数倍数必须大于等于 2")
	}
	onlineVerifyIntervalSec := 5
	if request.OnlineVerifyIntervalSec != nil {
		onlineVerifyIntervalSec = *request.OnlineVerifyIntervalSec
	}
	if onlineVerifyIntervalSec < 1 || onlineVerifyIntervalSec > 60 {
		return domain.Environment{}, errors.New("上线每轮等待秒数必须在 1-60 之间")
	}
	onlineVerifyMaxAttempts := 4
	if request.OnlineVerifyMaxAttempts != nil {
		onlineVerifyMaxAttempts = *request.OnlineVerifyMaxAttempts
	}
	if onlineVerifyMaxAttempts < 1 || onlineVerifyMaxAttempts > 20 {
		return domain.Environment{}, errors.New("上线最大检查轮数必须在 1-20 之间")
	}
	enabled := true
	if request.Enabled != nil {
		enabled = *request.Enabled
	} else if existing != nil {
		enabled = existing.Enabled
	}

	var nginxTargetIDs []int64
	nginxTargetIDs = domain.NormalizeNginxTargetIDs(request.NginxTargetIDs, request.NginxTargetID)
	for _, targetID := range nginxTargetIDs {
		if _, err := a.store.GetNginxTarget(targetID); err != nil {
			return domain.Environment{}, fmt.Errorf("nginx 目标 #%d 不存在", targetID)
		}
	}

	passwordCipher := ""
	tokenCipher := ""
	if existing != nil {
		passwordCipher = existing.PasswordCipher
		tokenCipher = existing.AccessTokenCipher
	}
	if request.Password != "" && request.Password != "******" {
		encrypted, err := a.cipher.Encrypt(request.Password)
		if err != nil {
			return domain.Environment{}, fmt.Errorf("加密 Nacos 密码失败: %w", err)
		}
		passwordCipher = encrypted
	}
	if request.AccessToken != "" && request.AccessToken != "******" {
		encrypted, err := a.cipher.Encrypt(request.AccessToken)
		if err != nil {
			return domain.Environment{}, fmt.Errorf("加密 AccessToken 失败: %w", err)
		}
		tokenCipher = encrypted
	}

	batchPlan := domain.BatchPlan{}
	if request.BatchPlan != nil {
		batchPlan = *request.BatchPlan
	} else if existing != nil {
		batchPlan = existing.BatchPlan
	}
	if err := service.ValidateBatchPlan(batchPlan); err != nil {
		return domain.Environment{}, err
	}
	batchPlanState := service.InitializeBatchPlanState(batchPlan)
	if existing != nil {
		batchPlanState = service.MergeBatchPlanState(existing.BatchPlan, batchPlan, existing.BatchPlanState)
	}
	batchBundles := make([]domain.BatchBundle, 0)
	switch {
	case request.BatchBundles != nil:
		if err := service.ValidateBatchBundles(batchPlan, *request.BatchBundles); err != nil {
			return domain.Environment{}, err
		}
		batchBundles = service.NormalizeBatchBundles(batchPlan, *request.BatchBundles)
	case existing != nil:
		batchBundles = service.NormalizeBatchBundles(batchPlan, existing.BatchBundles)
	}

	spugBindings := make([]domain.SpugAppBinding, 0)
	switch {
	case request.SpugBindings != nil:
		spugBindings = request.SpugBindings
	case request.SpugAppID != nil && *request.SpugAppID > 0:
		spugBindings = []domain.SpugAppBinding{{
			AppID:          *request.SpugAppID,
			ServiceDeploys: request.SpugDeployMap,
		}}
	case existing != nil:
		spugBindings = existing.SpugBindings
	}
	normalizedBindings, err := normalizeSpugBindings(spugBindings)
	if err != nil {
		return domain.Environment{}, err
	}
	spugBindings = normalizedBindings
	spugAppID := (*int64)(nil)
	spugDeployMap := make(map[string]int64)
	if len(spugBindings) > 0 {
		id := spugBindings[0].AppID
		spugAppID = &id
		spugDeployMap = spugBindings[0].ServiceDeploys
	}
	spugHostAliases := make(map[string]string)
	if request.SpugHostAliases != nil {
		spugHostAliases = request.SpugHostAliases
	} else if existing != nil {
		spugHostAliases = existing.SpugHostAliases
	}
	spugRequireOffline := true
	if request.SpugRequireOffline != nil {
		spugRequireOffline = *request.SpugRequireOffline
	} else if existing != nil {
		spugRequireOffline = existing.SpugRequireOffline
	}
	spugPollIntervalSec := 3
	if request.SpugPollIntervalSec != nil {
		spugPollIntervalSec = *request.SpugPollIntervalSec
	} else if existing != nil && existing.SpugPollIntervalSec > 0 {
		spugPollIntervalSec = existing.SpugPollIntervalSec
	}
	if spugPollIntervalSec < 1 || spugPollIntervalSec > 60 {
		return domain.Environment{}, errors.New("Spug 轮询间隔必须在 1-60 秒之间")
	}
	spugPollMaxMinutes := 30
	if request.SpugPollMaxMinutes != nil {
		spugPollMaxMinutes = *request.SpugPollMaxMinutes
	} else if existing != nil && existing.SpugPollMaxMinutes > 0 {
		spugPollMaxMinutes = existing.SpugPollMaxMinutes
	}
	if spugPollMaxMinutes < 1 || spugPollMaxMinutes > 1440 {
		return domain.Environment{}, errors.New("Spug 最长轮询时长必须在 1-1440 分钟之间")
	}

	return domain.Environment{
		Name:                     name,
		Version:                  version,
		ServerURL:                serverURL,
		Namespace:                namespace,
		Group:                    group,
		Cluster:                  cluster,
		Username:                 strings.TrimSpace(request.Username),
		PasswordCipher:           passwordCipher,
		AccessTokenCipher:        tokenCipher,
		Parallel:                 parallel,
		VerifyBufferSec:          offlineVerifyBufferSec,
		VerifyIntervalSec:        offlineVerifyIntervalSec,
		VerifyMaxAttempts:        offlineVerifyMaxAttempts,
		OfflineVerifyBufferSec:   offlineVerifyBufferSec,
		OfflineVerifyIntervalSec: offlineVerifyIntervalSec,
		OfflineVerifyMaxAttempts: offlineVerifyMaxAttempts,
		OfflineVerifyMultiplier:  offlineVerifyMultiplier,
		OnlineVerifyIntervalSec:  onlineVerifyIntervalSec,
		OnlineVerifyMaxAttempts:  onlineVerifyMaxAttempts,
		BatchPlan:                batchPlan,
		BatchPlanState:           batchPlanState,
		BatchBundles:             batchBundles,
		HasBatchPlan:             len(batchPlan) > 0,
		HasBatchBundles:          len(batchBundles) > 0,
		SpugAppID:                spugAppID,
		SpugDeployMap:            spugDeployMap,
		SpugBindings:             spugBindings,
		SpugHostAliases:          spugHostAliases,
		SpugRequireOffline:       spugRequireOffline,
		SpugPollIntervalSec:      spugPollIntervalSec,
		SpugPollMaxMinutes:       spugPollMaxMinutes,
		HasSpugBinding:           len(spugBindings) > 0,
		NginxTargetID:            domain.PrimaryNginxTargetID(nginxTargetIDs),
		NginxTargetIDs:           nginxTargetIDs,
		Enabled:                  enabled,
		Remark:                   strings.TrimSpace(request.Remark),
	}, nil
}

func (a *App) decryptEnvironment(env domain.Environment) (domain.Environment, error) {
	return service.DecryptEnvironment(env, a.cipher)
}

// recordBatchPlanRecoveries 记录分批进度自动校准审计。
func (a *App) recordBatchPlanRecoveries(r *http.Request, env domain.Environment, recoveries []service.BatchPlanRecovery) {
	for _, item := range recoveries {
		detail := fmt.Sprintf("服务 %s 第 %d/%d 批已恢复在线，批次进度恢复为可操作", item.ServiceName, item.GroupIndex, item.TotalGroups)
		a.recordAudit(r, service.AuditModuleInstances, "分批进度自动校准", env.Name, detail, service.AuditResultSuccess)
	}
}

// hasActiveBatchPlanActivity 判断环境是否存在本平台发起的运行中批次或发布监控。
func (a *App) hasActiveBatchPlanActivity(envID int64) bool {
	if running, err := a.store.HasRunningOperation(envID); err != nil {
		log.Printf("check running operations for batch plan reconcile failed, env=%d: %v", envID, err)
		return true
	} else if running {
		return true
	}
	if active, err := a.store.HasActiveSpugReleaseMonitor(envID); err != nil {
		log.Printf("check active spug release monitors for batch plan reconcile failed, env=%d: %v", envID, err)
		return true
	} else if active {
		return true
	}
	return false
}

func normalizeVersion(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case value == "" || value == "2" || value == "2.x":
		return "2.x", nil
	case value == "1" || value == "1.x":
		return "1.x", nil
	case value == "3" || value == "3.x":
		return "3.x", nil
	default:
		return "", errors.New("Nacos 版本必须是 1.x、2.x 或 3.x")
	}
}

func environmentChangeItems(before, after domain.Environment) []string {
	changes := make([]string, 0, 20)
	if before.Name != after.Name {
		changes = append(changes, "名称")
	}
	if before.Version != after.Version {
		changes = append(changes, "Nacos 版本")
	}
	if before.ServerURL != after.ServerURL {
		changes = append(changes, "服务地址")
	}
	if before.Namespace != after.Namespace {
		changes = append(changes, "命名空间")
	}
	if before.Group != after.Group {
		changes = append(changes, "分组")
	}
	if before.Cluster != after.Cluster {
		changes = append(changes, "集群")
	}
	if before.Parallel != after.Parallel {
		changes = append(changes, "并发数")
	}
	if before.OfflineVerifyBufferSec != after.OfflineVerifyBufferSec {
		changes = append(changes, "下线缓冲秒数")
	}
	if before.OfflineVerifyIntervalSec != after.OfflineVerifyIntervalSec {
		changes = append(changes, "下线每轮等待秒数")
	}
	if before.OfflineVerifyMaxAttempts != after.OfflineVerifyMaxAttempts {
		changes = append(changes, "下线最大检查轮数")
	}
	if before.OfflineVerifyMultiplier != after.OfflineVerifyMultiplier {
		changes = append(changes, "下线总轮数倍数")
	}
	if before.OnlineVerifyIntervalSec != after.OnlineVerifyIntervalSec {
		changes = append(changes, "上线每轮等待秒数")
	}
	if before.OnlineVerifyMaxAttempts != after.OnlineVerifyMaxAttempts {
		changes = append(changes, "上线最大检查轮数")
	}
	if before.Username != after.Username {
		changes = append(changes, "用户名")
	}
	if before.PasswordCipher != after.PasswordCipher {
		changes = append(changes, "密码")
	}
	if before.AccessTokenCipher != after.AccessTokenCipher {
		changes = append(changes, "AccessToken")
	}
	if !sameBatchPlan(before.BatchPlan, after.BatchPlan) {
		changes = append(changes, "实例分批计划")
	}
	if !sameBatchBundles(before.BatchBundles, after.BatchBundles) {
		changes = append(changes, "分批联动组")
	}
	if !sameSpugBindings(before.SpugBindings, after.SpugBindings) {
		changes = append(changes, "Spug 发布联动")
	}
	if before.SpugRequireOffline != after.SpugRequireOffline {
		changes = append(changes, "发布联动校验")
	}
	if before.SpugPollIntervalSec != after.SpugPollIntervalSec {
		changes = append(changes, "Spug 轮询间隔")
	}
	if before.SpugPollMaxMinutes != after.SpugPollMaxMinutes {
		changes = append(changes, "Spug 最长轮询时长")
	}
	if !sameStringMap(before.SpugHostAliases, after.SpugHostAliases) {
		changes = append(changes, "Spug 主机别名")
	}
	if !sameInt64Slice(before.NginxTargetIDs, after.NginxTargetIDs) {
		changes = append(changes, "nginx 目标")
	}
	if before.Remark != after.Remark {
		changes = append(changes, "备注")
	}
	if before.Enabled != after.Enabled {
		changes = append(changes, "启用")
	}
	return changes
}

func sameBatchPlan(left, right domain.BatchPlan) bool {
	if len(left) == 0 && len(right) == 0 {
		return true
	}
	return reflect.DeepEqual(left, right)
}

func sameBatchBundles(left, right []domain.BatchBundle) bool {
	if len(left) == 0 && len(right) == 0 {
		return true
	}
	return reflect.DeepEqual(left, right)
}

func sameInt64Slice(left, right []int64) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func sameInt64Map(left, right map[string]int64) bool {
	return reflect.DeepEqual(left, right)
}

func sameStringMap(left, right map[string]string) bool {
	return reflect.DeepEqual(left, right)
}

func normalizeSpugBindings(bindings []domain.SpugAppBinding) ([]domain.SpugAppBinding, error) {
	result := make([]domain.SpugAppBinding, 0, len(bindings))
	seenApps := make(map[int64]bool, len(bindings))
	seenServices := make(map[string]bool)
	for _, binding := range bindings {
		if binding.AppID <= 0 {
			return nil, errors.New("Spug 应用 ID 无效")
		}
		if seenApps[binding.AppID] {
			return nil, fmt.Errorf("Spug 应用 #%d 重复绑定", binding.AppID)
		}
		seenApps[binding.AppID] = true
		deploys := make(map[string]int64, len(binding.ServiceDeploys))
		for serviceName, deployID := range binding.ServiceDeploys {
			name := strings.TrimSpace(serviceName)
			if name == "" {
				return nil, errors.New("Spug 服务映射包含空服务名")
			}
			if deployID <= 0 {
				return nil, fmt.Errorf("服务 %s 的 Spug 发布配置无效", name)
			}
			if seenServices[name] {
				return nil, fmt.Errorf("服务 %s 在多个 Spug 应用中重复绑定", name)
			}
			seenServices[name] = true
			deploys[name] = deployID
		}
		result = append(result, domain.SpugAppBinding{AppID: binding.AppID, ServiceDeploys: deploys})
	}
	return result, nil
}

func sameSpugBindings(left, right []domain.SpugAppBinding) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index].AppID != right[index].AppID ||
			!sameInt64Map(left[index].ServiceDeploys, right[index].ServiceDeploys) {
			return false
		}
	}
	return true
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "ID 无效")
		return 0, false
	}
	return id, true
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "记录不存在")
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}
