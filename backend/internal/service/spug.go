package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
	"nacos-switch-backend/internal/spug"
)

// SpugConnectionInput 是保存或测试 Spug 连接的入参。
type SpugConnectionInput struct {
	BaseURL           string
	Username          string
	Password          string
	Version           string
	Enabled           bool
	CacheMinutes      int
	RequestTimeoutSec int
}

// SpugService 负责 Spug 连接、主机匹配与发布申请编排。
type SpugService struct {
	store  *repository.Store
	cipher *security.Cipher

	mu           sync.Mutex
	cachedClient *spug.Client
	cachedInfo   spug.VersionInfo
	cacheKey     string
	cacheAt      time.Time

	dataMu sync.Mutex
	data   map[string]spugDataEntry
}

// NewSpugService 创建 Spug 服务。
func NewSpugService(store *repository.Store, cipher *security.Cipher) *SpugService {
	return &SpugService{store: store, cipher: cipher}
}

// GetConfig 读取 Spug 连接配置。
func (s *SpugService) GetConfig() (domain.SpugConfig, error) {
	return s.store.GetSpugConfig()
}

// SaveConnection 保存 Spug 连接配置，空凭据表示沿用旧值。
func (s *SpugService) SaveConnection(input SpugConnectionInput) error {
	existing, err := s.store.GetSpugConfig()
	if err != nil {
		return err
	}
	baseURL := strings.TrimRight(strings.TrimSpace(input.BaseURL), "/")
	if baseURL == "" {
		return errors.New("Spug 地址不能为空")
	}
	username := strings.TrimSpace(input.Username)
	if username == "" {
		return errors.New("用户名不能为空")
	}
	if (input.Password == "" || input.Password == "******") && existing.PasswordCipher == "" {
		return errors.New("密码不能为空")
	}
	parsed, parseErr := url.Parse(baseURL)
	if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("Spug 地址格式不正确")
	}
	cacheMinutes := input.CacheMinutes
	if cacheMinutes == 0 {
		cacheMinutes = existing.CacheMinutes
	}
	if cacheMinutes == 0 {
		cacheMinutes = 60
	}
	if cacheMinutes < 1 || cacheMinutes > 1440 {
		return errors.New("Spug 缓存时长必须在 1-1440 分钟之间")
	}
	requestTimeoutSec, err := resolveSpugRequestTimeout(input.RequestTimeoutSec, existing)
	if err != nil {
		return err
	}
	passwordCipher := existing.PasswordCipher
	if input.Password != "" && input.Password != "******" {
		encrypted, err := s.cipher.Encrypt(input.Password)
		if err != nil {
			return fmt.Errorf("加密 Spug 密码失败: %w", err)
		}
		passwordCipher = encrypted
	}
	cfg := domain.SpugConfig{
		BaseURL:           baseURL,
		Username:          username,
		PasswordCipher:    passwordCipher,
		Version:           strings.ToLower(strings.TrimSpace(input.Version)),
		Enabled:           input.Enabled,
		CacheMinutes:      cacheMinutes,
		RequestTimeoutSec: requestTimeoutSec,
		LastCheckAt:       existing.LastCheckAt,
	}
	if cfg.Version != "3.x" && cfg.Version != "4.x" {
		cfg.Version = "auto"
	}
	if err := s.store.SaveSpugConfig(cfg); err != nil {
		return err
	}
	s.invalidateClient()
	s.clearData()
	return nil
}

// TestConnection 使用当前入参或已保存配置探测 Spug。
func (s *SpugService) TestConnection(ctx context.Context, input SpugConnectionInput) (spug.VersionInfo, error) {
	cfg, err := s.connectionConfig(input)
	if err != nil {
		return spug.VersionInfo{}, err
	}
	client := spug.NewClient(cfg)
	info, err := client.Ping(ctx)
	if err != nil {
		return spug.VersionInfo{}, err
	}
	stored, err := s.store.GetSpugConfig()
	if err == nil && strings.TrimSpace(stored.BaseURL) != "" {
		stored.LastCheckAt = repository.Now()
		_ = s.store.SaveSpugConfig(stored)
	}
	return info, nil
}

// Apps 返回 Spug 应用列表。
func (s *SpugService) Apps(ctx context.Context) ([]spug.App, spug.VersionInfo, error) {
	client, info, err := s.client(ctx)
	if err != nil {
		return nil, spug.VersionInfo{}, err
	}
	items, err := s.cachedApps(ctx, client)
	return items, info, err
}

// Deploys 返回指定应用的发布配置。
func (s *SpugService) Deploys(ctx context.Context, appID int64) ([]spug.Deploy, error) {
	client, _, err := s.client(ctx)
	if err != nil {
		return nil, err
	}
	return s.cachedDeployList(ctx, client, appID)
}

func (s *SpugService) deployList(ctx context.Context, client *spug.Client, appID int64) ([]spug.Deploy, error) {
	deploys, err := client.ListDeploys(ctx, appID)
	if err != nil {
		return nil, err
	}
	envs, err := s.cachedEnvironments(ctx, client)
	if err != nil {
		return deploys, nil
	}
	names := make(map[int64]string, len(envs))
	for _, env := range envs {
		names[env.ID] = env.Name
	}
	for index := range deploys {
		deploys[index].EnvName = names[deploys[index].Env]
	}
	return deploys, nil
}

// Hosts 返回 Spug 主机列表。
func (s *SpugService) Hosts(ctx context.Context) ([]spug.Host, error) {
	client, _, err := s.client(ctx)
	if err != nil {
		return nil, err
	}
	return s.cachedHosts(ctx, client)
}

// Versions 返回指定发布配置的分支与标签。
func (s *SpugService) Versions(ctx context.Context, deployID int64) (spug.Versions, error) {
	client, _, err := s.client(ctx)
	if err != nil {
		return spug.Versions{}, err
	}
	return s.cachedVersions(ctx, client, deployID, false)
}

// SpugDeployVersion 是单个 Spug 发布配置的版本选择。
type SpugDeployVersion struct {
	Branch       string `json:"branch"`
	Commit       string `json:"commit"`
	Tag          string `json:"tag"`
	RepositoryID int64  `json:"repositoryId"`
}

// SpugCreateInput 是创建发布申请的入参。
type SpugCreateInput struct {
	EnvID          int64
	Instances      []nacos.Instance
	Name           string
	Desc           string
	Branch         string
	Commit         string
	Tag            string
	RepositoryID   int64
	DeployVersions map[int64]SpugDeployVersion
	DeployNames    map[int64]string
	Execute        bool
	OperationID    int64
	OperatorIP     string
}

// SpugCreateLink 是单个发布申请的结果。
type SpugCreateLink struct {
	ServiceName  string   `json:"serviceName"`
	ServiceNames []string `json:"serviceNames"`
	DeployID     int64    `json:"deployId"`
	AppID        int64    `json:"appId"`
	RequestID    int64    `json:"requestId"`
	Status       string   `json:"status"`
	HostIDs      []int64  `json:"hostIds"`
	Addresses    []string `json:"addresses"`
	Executed     bool     `json:"executed"`
	ExecuteError string   `json:"executeError,omitempty"`
	URL          string   `json:"url"`
	Warning      string   `json:"warning,omitempty"`
}

// SpugCreateResult 是创建发布申请的结果。
type SpugCreateResult struct {
	BatchID            string                      `json:"batchId"`
	Links              []SpugCreateLink            `json:"links"`
	Warnings           []string                    `json:"warnings"`
	Monitors           []domain.SpugReleaseMonitor `json:"monitors"`
	AutoExecuteBlocked bool                        `json:"autoExecuteBlocked"`
}

// CreateRelease 按选中实例创建 Spug 发布申请。
func (s *SpugService) CreateRelease(ctx context.Context, input SpugCreateInput) (SpugCreateResult, error) {
	preview, err := s.Preview(ctx, input.EnvID, input.Instances, false)
	if err != nil {
		return SpugCreateResult{}, err
	}
	if len(preview.Services) == 0 {
		return SpugCreateResult{}, errors.New("没有可创建发布申请的服务")
	}
	for _, service := range preview.Services {
		for _, host := range service.Hosts {
			if host.Status != "matched" {
				return SpugCreateResult{}, fmt.Errorf("服务 %s 的实例 %s 未通过主机匹配，请先处理冲突或未匹配项", service.ServiceName, host.Instance)
			}
		}
		if len(service.HostIDs) == 0 {
			return SpugCreateResult{}, fmt.Errorf("服务 %s 没有可发布的主机", service.ServiceName)
		}
	}
	client, _, err := s.client(ctx)
	if err != nil {
		return SpugCreateResult{}, err
	}
	env, err := s.store.GetEnvironment(input.EnvID)
	if err != nil {
		return SpugCreateResult{}, err
	}
	serviceAddresses := make(map[string][]string)
	for _, instance := range input.Instances {
		address := instanceAddress(instance.IP, instance.Port)
		serviceAddresses[instance.ServiceName] = append(serviceAddresses[instance.ServiceName], address)
	}
	autoExecute := input.Execute
	autoExecuteBlocked := false
	if autoExecute {
		for _, service := range preview.Services {
			if service.IsAudit {
				autoExecute = false
				autoExecuteBlocked = true
				break
			}
		}
	}
	baseURL := ""
	if cfg, err := s.store.GetSpugConfig(); err == nil {
		baseURL = strings.TrimRight(cfg.BaseURL, "/")
	}
	grouped := groupPreviewByDeploy(preview.Services)
	plans := make([]spugReleasePlan, 0, len(grouped))
	for _, group := range grouped {
		kind := "custom"
		if group.Extend == "1" {
			kind = "regular"
		}
		version := input.deployVersion(group.DeployID)
		if kind == "regular" {
			if err := validateDeployVersion(version); err != nil {
				return SpugCreateResult{}, fmt.Errorf("发布配置 #%d（服务 %s）版本选择不完整: %w", group.DeployID, strings.Join(group.ServiceNames, "、"), err)
			}
		}
		plans = append(plans, spugReleasePlan{group: group, kind: kind, version: version})
	}
	result := SpugCreateResult{
		BatchID:            fmt.Sprintf("SPUG-%d-%d", time.Now().UnixMilli(), input.EnvID),
		Links:              make([]SpugCreateLink, 0),
		Warnings:           append([]string{}, preview.Warnings...),
		Monitors:           make([]domain.SpugReleaseMonitor, 0),
		AutoExecuteBlocked: autoExecuteBlocked,
	}
	if autoExecuteBlocked {
		result.Warnings = append(result.Warnings, "含需审核发布配置，创建后需审核通过再发布，本次未自动执行")
	}
	for _, plan := range plans {
		group := plan.group
		version := plan.version
		requestTitle := input.Name
		if title, ok := input.DeployNames[group.DeployID]; ok {
			requestTitle = title
		}
		name := releaseName(requestTitle, env.Name)
		hostIDs := group.HostIDs
		sort.Slice(hostIDs, func(i, j int) bool { return hostIDs[i] < hostIDs[j] })
		addresses := make([]string, 0)
		for _, serviceName := range group.ServiceNames {
			addresses = append(addresses, serviceAddresses[serviceName]...)
		}
		addresses = uniqueStrings(addresses)
		requestID, err := client.CreateRequest(ctx, spug.CreateRequestInput{
			DeployID:     group.DeployID,
			Name:         name,
			Desc:         input.Desc,
			HostIDs:      hostIDs,
			Kind:         plan.kind,
			Branch:       version.Branch,
			Commit:       version.Commit,
			Tag:          version.Tag,
			RepositoryID: version.RepositoryID,
		})
		if err != nil {
			return SpugCreateResult{}, fmt.Errorf("创建服务 %s 的 Spug 发布申请失败: %w", strings.Join(group.ServiceNames, "、"), err)
		}
		s.invalidateVersions(group.DeployID)
		status := "1"
		if requestID > 0 {
			if request, err := client.GetRequest(ctx, requestID); err == nil && strings.TrimSpace(request.Status) != "" {
				status = request.Status
			}
		}
		link := SpugCreateLink{
			ServiceName:  strings.Join(group.ServiceNames, "、"),
			ServiceNames: append([]string{}, group.ServiceNames...),
			DeployID:     group.DeployID,
			AppID:        group.AppID,
			RequestID:    requestID,
			Status:       status,
			HostIDs:      hostIDs,
			Addresses:    addresses,
			URL:          fmt.Sprintf("%s/deploy/request", baseURL),
		}
		if requestID == 0 {
			link.Warning = "Spug 已创建申请，但未能确认申请单号，请到 Spug 发布申请列表核对"
			result.Warnings = append(result.Warnings, link.Warning)
		}
		if autoExecute && requestID > 0 {
			switch status {
			case "1", "-3":
				if err := client.ExecuteRequest(ctx, requestID, "all"); err != nil {
					link.ExecuteError = err.Error()
					link.Warning = "发布申请已创建，但执行发布失败: " + err.Error()
					result.Warnings = append(result.Warnings, link.Warning)
				} else {
					link.Executed = true
					link.Status = "2"
				}
			default:
				link.Warning = fmt.Sprintf("发布申请当前状态为%s，未自动执行", SpugStatusLabel(status))
				result.Warnings = append(result.Warnings, link.Warning)
			}
		}
		if requestID > 0 {
			if _, err := s.store.CreateSpugReleaseLink(domain.SpugReleaseLink{
				EnvID:       input.EnvID,
				OperationID: input.OperationID,
				AppID:       group.AppID,
				DeployID:    group.DeployID,
				RequestID:   requestID,
				HostIDs:     hostIDs,
				Version:     releaseVersionFor(version),
				Status:      link.Status,
				OperatorIP:  input.OperatorIP,
			}); err != nil {
				result.Warnings = append(result.Warnings, "保存发布联动记录失败: "+err.Error())
			}
		}
		result.Links = append(result.Links, link)
	}
	return result, nil
}

// Request 查询 Spug 发布申请状态。
func (s *SpugService) Request(ctx context.Context, requestID int64) (spug.Request, error) {
	client, _, err := s.client(ctx)
	if err != nil {
		return spug.Request{}, err
	}
	return client.GetRequest(ctx, requestID)
}

func (s *SpugService) client(ctx context.Context) (*spug.Client, spug.VersionInfo, error) {
	cfg, err := s.store.GetSpugConfig()
	if err != nil {
		return nil, spug.VersionInfo{}, err
	}
	if !cfg.Enabled {
		return nil, spug.VersionInfo{}, errors.New("Spug 连接未启用")
	}
	connection, err := s.connectionConfig(SpugConnectionInput{
		BaseURL:  cfg.BaseURL,
		Username: cfg.Username,
		Version:  cfg.Version,
		Enabled:  cfg.Enabled,
	})
	if err != nil {
		return nil, spug.VersionInfo{}, err
	}
	key := strings.Join([]string{
		connection.BaseURL,
		connection.Username,
		connection.Password,
		connection.Version,
		strconv.Itoa(connection.TimeoutSec),
	}, "\x00")
	ttl := time.Duration(cfg.CacheMinutes) * time.Minute
	if ttl <= 0 {
		ttl = 60 * time.Minute
	}
	s.mu.Lock()
	if s.cachedClient != nil && s.cacheKey == key && time.Since(s.cacheAt) < ttl {
		cachedClient, cachedInfo := s.cachedClient, s.cachedInfo
		s.mu.Unlock()
		return cachedClient, cachedInfo, nil
	}
	s.mu.Unlock()
	client := spug.NewClient(connection)
	info, err := client.Ping(ctx)
	if err != nil {
		return nil, spug.VersionInfo{}, err
	}
	s.mu.Lock()
	s.cachedClient = client
	s.cachedInfo = info
	s.cacheKey = key
	s.cacheAt = time.Now()
	s.mu.Unlock()
	return client, info, nil
}

// invalidateClient 清理缓存的 Spug 客户端与版本信息。
func (s *SpugService) invalidateClient() {
	s.mu.Lock()
	s.cachedClient = nil
	s.cachedInfo = spug.VersionInfo{}
	s.cacheKey = ""
	s.cacheAt = time.Time{}
	s.mu.Unlock()
}

func (s *SpugService) connectionConfig(input SpugConnectionInput) (spug.Config, error) {
	stored, err := s.store.GetSpugConfig()
	if err != nil {
		return spug.Config{}, err
	}
	baseURL := strings.TrimRight(strings.TrimSpace(input.BaseURL), "/")
	if baseURL == "" {
		baseURL = stored.BaseURL
	}
	username := strings.TrimSpace(input.Username)
	if username == "" {
		username = stored.Username
	}
	password := input.Password
	if password == "" || password == "******" {
		password, err = s.cipher.Decrypt(stored.PasswordCipher)
		if err != nil {
			return spug.Config{}, fmt.Errorf("读取 Spug 密码失败: %w", err)
		}
	}
	version := strings.ToLower(strings.TrimSpace(input.Version))
	if version == "" {
		version = stored.Version
	}
	requestTimeoutSec, err := resolveSpugRequestTimeout(input.RequestTimeoutSec, stored)
	if err != nil {
		return spug.Config{}, err
	}
	return spug.NormalizeConfig(spug.Config{
		BaseURL:    baseURL,
		Username:   username,
		Password:   password,
		Version:    version,
		TimeoutSec: requestTimeoutSec,
	}), nil
}

// resolveSpugRequestTimeout 解析 Spug 请求超时秒数，未指定时沿用已保存值或默认 60 秒。
func resolveSpugRequestTimeout(input int, stored domain.SpugConfig) (int, error) {
	timeout := input
	if timeout == 0 {
		timeout = stored.RequestTimeoutSec
		if timeout <= 0 {
			timeout = spug.DefaultRequestTimeoutSeconds
		}
	}
	if timeout < 5 || timeout > 300 {
		return 0, errors.New("Spug 请求超时必须在 5-300 秒之间")
	}
	return timeout, nil
}
