package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/spug"
)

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
	VersionErrors    map[string]string        `json:"versionErrors"`
	Version          spug.VersionInfo         `json:"versionInfo"`
}

// Preview 计算选中实例与 Spug 发布配置、主机的匹配结果。
func (s *SpugService) Preview(ctx context.Context, envID int64, instances []nacos.Instance, refreshVersions bool) (SpugPreviewResult, error) {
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
	wg.Add(2)
	go func() {
		defer wg.Done()
		hosts, hostsErr = s.cachedHosts(ctx, client)
	}()
	go func() {
		defer wg.Done()
		deploys, deploysErr = s.cachedDeployList(ctx, client, 0)
	}()
	var requestsWG sync.WaitGroup
	requestsWG.Add(1)
	go func() {
		defer requestsWG.Done()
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
		VersionErrors:    make(map[string]string),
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
		result.Services = append(result.Services, preview)
	}
	var versionWarnings []string
	result.Versions, result.VersionErrors, versionWarnings = s.loadPreviewVersions(ctx, client, result.Services, refreshVersions)
	result.Warnings = append(result.Warnings, versionWarnings...)
	requestsWG.Wait()
	result.ExistingRequests = findExistingRequests(requests, result.Services)
	return result, nil
}

type spugVersionTarget struct {
	deployID     int64
	serviceNames []string
}

type spugVersionFetch struct {
	versions spug.Versions
	err      error
}

func (s *SpugService) loadPreviewVersions(ctx context.Context, client *spug.Client, services []SpugServicePreview, refresh bool) (map[string]spug.Versions, map[string]string, []string) {
	targets := make([]spugVersionTarget, 0, len(services))
	positions := make(map[int64]int, len(services))
	for _, service := range services {
		if !service.VersionRequired {
			continue
		}
		position, ok := positions[service.DeployID]
		if !ok {
			positions[service.DeployID] = len(targets)
			targets = append(targets, spugVersionTarget{
				deployID:     service.DeployID,
				serviceNames: []string{service.ServiceName},
			})
			continue
		}
		targets[position].serviceNames = append(targets[position].serviceNames, service.ServiceName)
	}
	versions := make(map[string]spug.Versions, len(targets))
	versionErrors := make(map[string]string)
	warnings := make([]string, 0)
	if len(targets) == 0 {
		return versions, versionErrors, warnings
	}
	fetched := make([]spugVersionFetch, len(targets))
	var wg sync.WaitGroup
	for position, target := range targets {
		wg.Add(1)
		go func(position int, deployID int64) {
			defer wg.Done()
			fetched[position].versions, fetched[position].err = s.cachedVersions(ctx, client, deployID, refresh)
		}(position, target.deployID)
	}
	wg.Wait()
	for position, target := range targets {
		key := strconv.FormatInt(target.deployID, 10)
		if fetched[position].err != nil {
			message := spugVersionErrorMessage(fetched[position].err, client.RequestTimeoutSeconds())
			versionErrors[key] = message
			for _, serviceName := range target.serviceNames {
				warnings = append(warnings, fmt.Sprintf("服务 %s 获取发布版本失败: %s", serviceName, message))
			}
			continue
		}
		versions[key] = fetched[position].versions
		if len(fetched[position].versions.Branches) == 0 && len(fetched[position].versions.Tags) == 0 {
			for _, serviceName := range target.serviceNames {
				warnings = append(warnings, fmt.Sprintf("服务 %s 的 Spug 发布配置未返回分支或标签，请到 Spug 确认仓库状态或稍后重试", serviceName))
			}
		}
	}
	return versions, versionErrors, warnings
}

func spugVersionErrorMessage(err error, timeoutSec int) string {
	var timeout interface{ Timeout() bool }
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
		return fmt.Sprintf("Spug 响应超时（%d 秒），首次加载版本可能较慢，请点击重新加载", timeoutSec)
	}
	return err.Error()
}
