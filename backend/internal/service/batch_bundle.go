package service

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"nacos-switch-backend/internal/domain"
)

const maxBatchBundleNameRunes = 64

// ValidateBatchBundles 校验分批联动组与分批计划的一致性。
func ValidateBatchBundles(plan domain.BatchPlan, bundles []domain.BatchBundle) error {
	if len(bundles) == 0 {
		return nil
	}
	if len(plan) == 0 {
		return fmt.Errorf("当前环境未配置实例分批计划，不能配置分批联动组")
	}
	usedServices := make(map[string]bool)
	usedNames := make(map[string]bool)
	for index, bundle := range bundles {
		label := fmt.Sprintf("联动组 %d", index+1)
		name := strings.TrimSpace(bundle.Name)
		if utf8.RuneCountInString(name) > maxBatchBundleNameRunes {
			return fmt.Errorf("%s名称不能超过 %d 个字符", label, maxBatchBundleNameRunes)
		}
		if name != "" {
			if usedNames[name] {
				return fmt.Errorf("联动组名称 %s 重复", name)
			}
			usedNames[name] = true
		}
		seen := make(map[string]bool)
		validCount := 0
		for _, raw := range bundle.Services {
			serviceName := strings.TrimSpace(raw)
			if serviceName == "" {
				return fmt.Errorf("%s包含空服务名", label)
			}
			if seen[serviceName] {
				return fmt.Errorf("%s中的服务 %s 重复", label, serviceName)
			}
			seen[serviceName] = true
			if _, ok := plan[serviceName]; !ok {
				return fmt.Errorf("%s中的服务 %s 未配置分批计划", label, serviceName)
			}
			if usedServices[serviceName] {
				return fmt.Errorf("服务 %s 不能同时属于多个联动组", serviceName)
			}
			usedServices[serviceName] = true
			validCount++
		}
		if validCount < 2 {
			return fmt.Errorf("%s至少需要 2 个服务", label)
		}
	}
	return nil
}

// NormalizeBatchBundles 按最新分批计划裁剪联动组并移除不足 2 个服务的组。
func NormalizeBatchBundles(plan domain.BatchPlan, bundles []domain.BatchBundle) []domain.BatchBundle {
	result := make([]domain.BatchBundle, 0, len(bundles))
	if len(plan) == 0 || len(bundles) == 0 {
		return result
	}
	usedServices := make(map[string]bool)
	for _, bundle := range bundles {
		seen := make(map[string]bool)
		services := make([]string, 0, len(bundle.Services))
		for _, raw := range bundle.Services {
			serviceName := strings.TrimSpace(raw)
			if serviceName == "" || seen[serviceName] || usedServices[serviceName] {
				continue
			}
			if _, ok := plan[serviceName]; !ok {
				continue
			}
			seen[serviceName] = true
			services = append(services, serviceName)
		}
		if len(services) < 2 {
			continue
		}
		for _, serviceName := range services {
			usedServices[serviceName] = true
		}
		sort.Strings(services)
		result = append(result, domain.BatchBundle{Name: strings.TrimSpace(bundle.Name), Services: services})
	}
	return result
}
