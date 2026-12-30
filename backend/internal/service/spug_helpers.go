package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/spug"
)

type spugDeployGroup struct {
	DeployID     int64
	AppID        int64
	Extend       string
	ServiceNames []string
	HostIDs      []int64
}

type spugReleasePlan struct {
	group   spugDeployGroup
	kind    string
	version SpugDeployVersion
}

func (input SpugCreateInput) deployVersion(deployID int64) SpugDeployVersion {
	if version, ok := input.DeployVersions[deployID]; ok {
		return SpugDeployVersion{
			Branch:       strings.TrimSpace(version.Branch),
			Commit:       strings.TrimSpace(version.Commit),
			Tag:          strings.TrimSpace(version.Tag),
			RepositoryID: version.RepositoryID,
		}
	}
	return SpugDeployVersion{
		Branch:       strings.TrimSpace(input.Branch),
		Commit:       strings.TrimSpace(input.Commit),
		Tag:          strings.TrimSpace(input.Tag),
		RepositoryID: input.RepositoryID,
	}
}

func validateDeployVersion(version SpugDeployVersion) error {
	switch {
	case strings.TrimSpace(version.Tag) != "":
		return nil
	case strings.TrimSpace(version.Branch) != "":
		if strings.TrimSpace(version.Commit) == "" {
			return errors.New("常规发布必须选择提交记录")
		}
		return nil
	case version.RepositoryID > 0:
		return nil
	default:
		return errors.New("常规发布必须选择分支、标签或构建版本")
	}
}

func groupPreviewByDeploy(services []SpugServicePreview) []spugDeployGroup {
	order := make([]int64, 0)
	grouped := make(map[int64]*spugDeployGroup)
	for _, service := range services {
		if len(service.HostIDs) == 0 {
			continue
		}
		group, ok := grouped[service.DeployID]
		if !ok {
			group = &spugDeployGroup{
				DeployID: service.DeployID,
				AppID:    service.AppID,
				Extend:   service.Extend,
			}
			if group.Extend == "" {
				group.Extend = "2"
			}
			grouped[service.DeployID] = group
			order = append(order, service.DeployID)
		}
		group.ServiceNames = append(group.ServiceNames, service.ServiceName)
		group.HostIDs = append(group.HostIDs, service.HostIDs...)
	}
	result := make([]spugDeployGroup, 0, len(order))
	for _, deployID := range order {
		group := grouped[deployID]
		group.HostIDs = uniqueInt64(group.HostIDs)
		result = append(result, *group)
	}
	return result
}

func findExistingRequests(requests []spug.Request, services []SpugServicePreview) []SpugExistingRequest {
	result := make([]SpugExistingRequest, 0)
	seen := make(map[int64]bool)
	for _, service := range services {
		for _, item := range requests {
			if seen[item.ID] {
				continue
			}
			if item.DeployID != service.DeployID {
				continue
			}
			if item.Status != "0" && item.Status != "1" {
				continue
			}
			if !sameInt64Set(item.HostIDs, service.HostIDs) {
				continue
			}
			seen[item.ID] = true
			result = append(result, SpugExistingRequest{
				ID:       item.ID,
				DeployID: item.DeployID,
				Name:     item.Name,
				Status:   item.Status,
				HostIDs:  item.HostIDs,
			})
		}
	}
	return result
}

func buildHostIndex(hosts []spug.Host) map[string][]spug.Host {
	index := make(map[string][]spug.Host)
	for _, host := range hosts {
		seen := make(map[string]bool)
		for _, address := range host.HostAddresses() {
			address = strings.TrimSpace(address)
			if address == "" || seen[address] {
				continue
			}
			seen[address] = true
			index[address] = append(index[address], host)
		}
	}
	return index
}

func groupInstancesByService(instances []nacos.Instance) map[string][]nacos.Instance {
	result := make(map[string][]nacos.Instance)
	for _, instance := range instances {
		serviceName := strings.TrimSpace(instance.ServiceName)
		if serviceName == "" {
			continue
		}
		result[serviceName] = append(result[serviceName], instance)
	}
	return result
}

func dedupeHosts(hosts []spug.Host) []spug.Host {
	seen := make(map[int64]bool, len(hosts))
	result := make([]spug.Host, 0, len(hosts))
	for _, host := range hosts {
		if seen[host.ID] {
			continue
		}
		seen[host.ID] = true
		result = append(result, host)
	}
	return result
}

func deployDisplayName(deploy spug.Deploy) string {
	name := strings.TrimSpace(deploy.AppName)
	if name == "" {
		name = fmt.Sprintf("应用 #%d", deploy.App)
	}
	if envName := strings.TrimSpace(deploy.EnvName); envName != "" {
		return fmt.Sprintf("%s · %s", name, envName)
	}
	return fmt.Sprintf("%s · 发布配置 #%d", name, deploy.ID)
}

func releaseName(input, envName string) string {
	name := strings.TrimSpace(input)
	if name == "" {
		name = strings.TrimSpace(envName) + " 发布"
	}
	runes := []rune(name)
	if len(runes) > 100 {
		name = string(runes[:100])
	}
	return name
}

func releaseVersionFor(version SpugDeployVersion) string {
	if tag := strings.TrimSpace(version.Tag); tag != "" {
		return tag
	}
	if branch := strings.TrimSpace(version.Branch); branch != "" {
		return branch + "#" + strings.TrimSpace(version.Commit)
	}
	if version.RepositoryID > 0 {
		return fmt.Sprintf("repository:%d", version.RepositoryID)
	}
	return ""
}

func uniqueInt64(values []int64) []int64 {
	seen := make(map[int64]bool, len(values))
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if value <= 0 || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func sameInt64Set(left, right []int64) bool {
	if len(left) != len(right) || len(left) == 0 {
		return false
	}
	leftCopy := append([]int64(nil), left...)
	rightCopy := append([]int64(nil), right...)
	sort.Slice(leftCopy, func(i, j int) bool { return leftCopy[i] < leftCopy[j] })
	sort.Slice(rightCopy, func(i, j int) bool { return rightCopy[i] < rightCopy[j] })
	for index := range leftCopy {
		if leftCopy[index] != rightCopy[index] {
			return false
		}
	}
	return true
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func instanceIP(instance nacos.Instance) string {
	return strings.TrimSpace(instance.IP)
}
