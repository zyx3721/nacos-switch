package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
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
	BaseURL      string
	Username     string
	Password     string
	Version      string
	Enabled      bool
	CacheMinutes int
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

type spugDataEntry struct {
	value     any
	expiresAt time.Time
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
	passwordCipher := existing.PasswordCipher
	if input.Password != "" && input.Password != "******" {
		encrypted, err := s.cipher.Encrypt(input.Password)
		if err != nil {
			return fmt.Errorf("加密 Spug 密码失败: %w", err)
		}
		passwordCipher = encrypted
	}
	cfg := domain.SpugConfig{
		BaseURL:        baseURL,
		Username:       username,
		PasswordCipher: passwordCipher,
		Version:        strings.ToLower(strings.TrimSpace(input.Version)),
		Enabled:        input.Enabled,
		CacheMinutes:   cacheMinutes,
		LastCheckAt:    existing.LastCheckAt,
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
	return s.cachedVersions(ctx, client, deployID)
}

// SpugHostMatch 是单个实例与 Spug 主机的匹配结果。
type SpugHostMatch struct {
	Instance string `json:"instance"`
	HostID   int64  `json:"hostId"`
	HostName string `json:"hostName"`
	Status   string `json:"status"`
	Message  string `json:"message,omitempty"`
}

// SpugServicePreview 是单个服务的发布匹配结果。
type SpugServicePreview struct {
	ServiceName     string          `json:"serviceName"`
	DeployID        int64           `json:"deployId"`
	DeployName      string          `json:"deployName"`
	AppID           int64           `json:"appId"`
	AppName         string          `json:"appName"`
	Extend          string          `json:"extend"`
	IsAudit         bool            `json:"isAudit"`
	Hosts           []SpugHostMatch `json:"hosts"`
	HostIDs         []int64         `json:"hostIds"`
	Warnings        []string        `json:"warnings"`
	VersionRequired bool            `json:"versionRequired"`
}

// SpugExistingRequest 是可复用的 Spug 发布申请。
type SpugExistingRequest struct {
	ID       int64   `json:"id"`
	DeployID int64   `json:"deployId"`
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	HostIDs  []int64 `json:"hostIds"`
}

// SpugPreviewResult 是发布联动预览结果。
type SpugPreviewResult struct {
	Services         []SpugServicePreview     `json:"services"`
	Warnings         []string                 `json:"warnings"`
	ExistingRequests []SpugExistingRequest    `json:"existingRequests"`
	Versions         map[string]spug.Versions `json:"versions"`
	Version          spug.VersionInfo         `json:"versionInfo"`
}

// SpugCreateInput 是创建发布申请的入参。
type SpugCreateInput struct {
	EnvID        int64
	Instances    []nacos.Instance
	Name         string
	Desc         string
	Branch       string
	Commit       string
	Tag          string
	RepositoryID int64
	Execute      bool
	OperationID  int64
	OperatorIP   string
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

// Preview 计算选中实例与 Spug 发布配置、主机的匹配结果。
func (s *SpugService) Preview(ctx context.Context, envID int64, instances []nacos.Instance) (SpugPreviewResult, error) {
	env, err := s.store.GetEnvironment(envID)
	if err != nil {
		return SpugPreviewResult{}, err
	}
	if len(env.SpugBindings) == 0 {
		return SpugPreviewResult{}, errors.New("环境未配置服务与 Spug 发布配置的映射")
	}
	if len(instances) == 0 {
		return SpugPreviewResult{}, errors.New("请先选择实例")
	}
	for _, instance := range instances {
		if instance.Enabled && env.SpugRequireOffline {
			return SpugPreviewResult{}, fmt.Errorf("服务 %s 的实例 %s 仍在线，请先下线后再创建发布申请", instance.ServiceName, instanceAddress(instance.IP, instance.Port))
		}
		operationID, err := s.store.FindActiveOfflineOperationForInstance(envID, instance.ServiceName, instance.IP, instance.Port)
		if err == nil {
			return SpugPreviewResult{}, fmt.Errorf("服务 %s 的实例 %s 正在处理下线操作（批次 #%d），请等待下线完成后再创建发布申请", instance.ServiceName, instanceAddress(instance.IP, instance.Port), operationID)
		}
		if !errors.Is(err, repository.ErrNotFound) {
			return SpugPreviewResult{}, fmt.Errorf("检查实例下线操作失败: %w", err)
		}
	}
	client, info, err := s.client(ctx)
	if err != nil {
		return SpugPreviewResult{}, err
	}
	var (
		hosts      []spug.Host
		deploys    []spug.Deploy
		requests   []spug.Request
		hostsErr   error
		deploysErr error
	)
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		hosts, hostsErr = s.cachedHosts(ctx, client)
	}()
	go func() {
		defer wg.Done()
		deploys, deploysErr = s.cachedDeployList(ctx, client, 0)
	}()
	go func() {
		defer wg.Done()
		requests, _ = client.ListRequests(ctx)
	}()
	wg.Wait()
	if hostsErr != nil {
		return SpugPreviewResult{}, hostsErr
	}
	if deploysErr != nil {
		return SpugPreviewResult{}, fmt.Errorf("读取 Spug 发布配置失败: %w", deploysErr)
	}
	deployByID := make(map[int64]spug.Deploy, len(deploys))
	for _, deploy := range deploys {
		deployByID[deploy.ID] = deploy
	}
	serviceDeploys := make(map[string]int64)
	for _, binding := range env.SpugBindings {
		for serviceName, deployID := range binding.ServiceDeploys {
			if _, exists := serviceDeploys[serviceName]; exists {
				continue
			}
			if deploy, ok := deployByID[deployID]; ok && deploy.App != binding.AppID {
				continue
			}
			serviceDeploys[serviceName] = deployID
		}
	}
	hostIndex := buildHostIndex(hosts)
	byService := groupInstancesByService(instances)
	result := SpugPreviewResult{
		Services:         make([]SpugServicePreview, 0),
		Warnings:         make([]string, 0),
		ExistingRequests: make([]SpugExistingRequest, 0),
		Version:          info,
		Versions:         make(map[string]spug.Versions),
	}
	serviceNames := make([]string, 0, len(byService))
	for name := range byService {
		serviceNames = append(serviceNames, name)
	}
	sort.Strings(serviceNames)
	for _, serviceName := range serviceNames {
		deployID, ok := serviceDeploys[serviceName]
		if !ok || deployID <= 0 {
			result.Warnings = append(result.Warnings, fmt.Sprintf("服务 %s 未绑定 Spug 发布配置", serviceName))
			continue
		}
		deploy, ok := deployByID[deployID]
		if !ok {
			result.Warnings = append(result.Warnings, fmt.Sprintf("服务 %s 绑定的 Spug 发布配置 #%d 不存在", serviceName, deployID))
			continue
		}
		preview := SpugServicePreview{
			ServiceName:     serviceName,
			DeployID:        deploy.ID,
			DeployName:      deployDisplayName(deploy),
			AppID:           deploy.App,
			AppName:         deploy.AppName,
			Extend:          deploy.Extend,
			IsAudit:         deploy.IsAudit,
			VersionRequired: deploy.Extend == "1",
			Hosts:           make([]SpugHostMatch, 0, len(byService[serviceName])),
			HostIDs:         make([]int64, 0, len(byService[serviceName])),
		}
		deployHosts := make(map[int64]bool, len(deploy.HostIDs))
		for _, hostID := range deploy.HostIDs {
			deployHosts[hostID] = true
		}
		seenHosts := make(map[int64]bool)
		for _, instance := range byService[serviceName] {
			address := instanceIP(instance)
			matchAddress := address
			if alias := strings.TrimSpace(env.SpugHostAliases[address]); alias != "" {
				matchAddress = alias
			}
			candidates := dedupeHosts(hostIndex[matchAddress])
			match := SpugHostMatch{Instance: instanceAddress(instance.IP, instance.Port)}
			switch {
			case len(candidates) == 0:
				match.Status = "not_found"
				match.Message = fmt.Sprintf("未找到地址为 %s 的 Spug 主机", matchAddress)
				preview.Warnings = append(preview.Warnings, fmt.Sprintf("服务 %s 的实例 %s 未匹配到 Spug 主机", serviceName, match.Instance))
			case len(candidates) > 1:
				names := make([]string, 0, len(candidates))
				for _, host := range candidates {
					names = append(names, fmt.Sprintf("#%d %s", host.ID, host.Name))
				}
				match.Status = "conflict"
				match.HostName = strings.Join(names, "、")
				match.Message = "同一地址匹配到多台 Spug 主机，请人工确认"
				preview.Warnings = append(preview.Warnings, fmt.Sprintf("服务 %s 的实例 %s 匹配到多台 Spug 主机", serviceName, match.Instance))
			default:
				host := candidates[0]
				match.HostID = host.ID
				match.HostName = host.Name
				if deployHosts[host.ID] {
					match.Status = "matched"
					if !seenHosts[host.ID] {
						seenHosts[host.ID] = true
						preview.HostIDs = append(preview.HostIDs, host.ID)
					}
				} else {
					match.Status = "outside_pool"
					match.Message = "主机不在该发布配置的关联主机中"
					preview.Warnings = append(preview.Warnings, fmt.Sprintf("服务 %s 的实例 %s 不在发布配置 #%d 的主机池中", serviceName, match.Instance, deploy.ID))
				}
			}
			preview.Hosts = append(preview.Hosts, match)
		}
		sort.Slice(preview.HostIDs, func(i, j int) bool { return preview.HostIDs[i] < preview.HostIDs[j] })
		if preview.VersionRequired {
			versions, err := s.cachedVersions(ctx, client, deploy.ID)
			if err != nil {
				preview.Warnings = append(preview.Warnings, fmt.Sprintf("服务 %s 获取发布版本失败: %v", serviceName, err))
			} else {
				result.Versions[fmt.Sprintf("%d", deploy.ID)] = versions
			}
		}
		result.Services = append(result.Services, preview)
	}
	result.ExistingRequests = findExistingRequests(requests, result.Services)
	return result, nil
}

// CreateRelease 按选中实例创建 Spug 发布申请。
func (s *SpugService) CreateRelease(ctx context.Context, input SpugCreateInput) (SpugCreateResult, error) {
	preview, err := s.Preview(ctx, input.EnvID, input.Instances)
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
	for _, group := range grouped {
		name := releaseName(input.Name, env.Name)
		hostIDs := group.HostIDs
		sort.Slice(hostIDs, func(i, j int) bool { return hostIDs[i] < hostIDs[j] })
		addresses := make([]string, 0)
		for _, serviceName := range group.ServiceNames {
			addresses = append(addresses, serviceAddresses[serviceName]...)
		}
		addresses = uniqueStrings(addresses)
		kind := "custom"
		if group.Extend == "1" {
			kind = "regular"
		}
		requestID, err := client.CreateRequest(ctx, spug.CreateRequestInput{
			DeployID:     group.DeployID,
			Name:         name,
			Desc:         input.Desc,
			HostIDs:      hostIDs,
			Kind:         kind,
			Branch:       input.Branch,
			Commit:       input.Commit,
			Tag:          input.Tag,
			RepositoryID: input.RepositoryID,
		})
		if err != nil {
			return SpugCreateResult{}, fmt.Errorf("创建服务 %s 的 Spug 发布申请失败: %w", strings.Join(group.ServiceNames, "、"), err)
		}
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
				Version:     releaseVersion(input),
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

func (s *SpugService) dataKey(kind string) string {
	s.mu.Lock()
	key := s.cacheKey
	s.mu.Unlock()
	if key == "" {
		key = "default"
	}
	return key + "|" + kind
}

func (s *SpugService) cacheTTL() time.Duration {
	cfg, err := s.store.GetSpugConfig()
	if err != nil {
		return time.Minute
	}
	minutes := cfg.CacheMinutes
	if minutes <= 0 {
		minutes = 60
	}
	return time.Duration(minutes) * time.Minute
}

func (s *SpugService) getData(key string) (any, bool) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	entry, ok := s.data[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expiresAt) {
		delete(s.data, key)
		return nil, false
	}
	return entry.value, true
}

func (s *SpugService) setData(key string, value any) {
	ttl := s.cacheTTL()
	s.dataMu.Lock()
	if s.data == nil {
		s.data = make(map[string]spugDataEntry)
	}
	s.data[key] = spugDataEntry{value: value, expiresAt: time.Now().Add(ttl)}
	s.dataMu.Unlock()
}

func (s *SpugService) clearData() {
	s.dataMu.Lock()
	s.data = nil
	s.dataMu.Unlock()
}

func (s *SpugService) cachedApps(ctx context.Context, client *spug.Client) ([]spug.App, error) {
	key := s.dataKey("apps")
	if value, ok := s.getData(key); ok {
		if items, ok := value.([]spug.App); ok {
			return items, nil
		}
	}
	items, err := client.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	s.setData(key, items)
	return items, nil
}

func (s *SpugService) cachedHosts(ctx context.Context, client *spug.Client) ([]spug.Host, error) {
	key := s.dataKey("hosts")
	if value, ok := s.getData(key); ok {
		if items, ok := value.([]spug.Host); ok {
			return items, nil
		}
	}
	items, err := client.ListHosts(ctx)
	if err != nil {
		return nil, err
	}
	s.setData(key, items)
	return items, nil
}

func (s *SpugService) cachedEnvironments(ctx context.Context, client *spug.Client) ([]spug.Environment, error) {
	key := s.dataKey("environments")
	if value, ok := s.getData(key); ok {
		if items, ok := value.([]spug.Environment); ok {
			return items, nil
		}
	}
	items, err := client.ListEnvironments(ctx)
	if err != nil {
		return nil, err
	}
	s.setData(key, items)
	return items, nil
}

func (s *SpugService) cachedDeployList(ctx context.Context, client *spug.Client, appID int64) ([]spug.Deploy, error) {
	key := s.dataKey(fmt.Sprintf("deploys:%d", appID))
	if value, ok := s.getData(key); ok {
		if items, ok := value.([]spug.Deploy); ok {
			return items, nil
		}
	}
	items, err := s.deployList(ctx, client, appID)
	if err != nil {
		return nil, err
	}
	s.setData(key, items)
	return items, nil
}

func (s *SpugService) cachedVersions(ctx context.Context, client *spug.Client, deployID int64) (spug.Versions, error) {
	key := s.dataKey(fmt.Sprintf("versions:%d", deployID))
	if value, ok := s.getData(key); ok {
		if versions, ok := value.(spug.Versions); ok {
			return versions, nil
		}
	}
	versions, err := client.ListVersions(ctx, deployID)
	if err != nil {
		return spug.Versions{}, err
	}
	s.setData(key, versions)
	return versions, nil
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
	return spug.NormalizeConfig(spug.Config{
		BaseURL:  baseURL,
		Username: username,
		Password: password,
		Version:  version,
	}), nil
}
