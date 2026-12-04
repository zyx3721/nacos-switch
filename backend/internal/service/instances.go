package service

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
)

// InstanceLoadResult 是实例加载结果。
type InstanceLoadResult struct {
	Instances []nacos.Instance `json:"instances"`
	Services  int              `json:"services"`
	Warnings  []string         `json:"warnings"`
	ElapsedMS int64            `json:"elapsedMs"`
}

// InstanceService 负责并发加载环境下的服务与实例。
type InstanceService struct{}

// NewInstanceService 创建实例服务。
func NewInstanceService() *InstanceService {
	return &InstanceService{}
}

// Load 拉取环境的全部实例；单个服务失败只记录警告，不中断整体加载。
func (s *InstanceService) Load(ctx context.Context, env domain.Environment, timeout time.Duration) (InstanceLoadResult, error) {
	started := time.Now()
	client := nacos.New(env, timeout)
	services, err := client.ListServices(ctx)
	if err != nil {
		return InstanceLoadResult{}, err
	}

	parallel := env.Parallel
	if parallel < 1 {
		parallel = 8
	}
	if parallel > 64 {
		parallel = 64
	}

	active := make([]nacos.Service, 0, len(services))
	for _, item := range services {
		if item.IPCount == 0 {
			continue
		}
		active = append(active, item)
	}

	type outcome struct {
		instances []nacos.Instance
		err       error
		service   string
	}
	jobs := make(chan nacos.Service)
	results := make(chan outcome, len(active))
	var waitGroup sync.WaitGroup

	workers := parallel
	if workers > len(active) {
		workers = len(active)
	}
	for index := 0; index < workers; index++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for service := range jobs {
				instances, err := client.ListInstances(ctx, service.Name)
				results <- outcome{instances: instances, err: err, service: service.Name}
			}
		}()
	}
	go func() {
		for _, service := range active {
			jobs <- service
		}
		close(jobs)
		waitGroup.Wait()
		close(results)
	}()

	all := make([]nacos.Instance, 0)
	warnings := make([]string, 0)
	for item := range results {
		if item.err != nil {
			warnings = append(warnings, fmt.Sprintf("服务 %s 加载失败: %v", item.service, item.err))
			continue
		}
		all = append(all, item.instances...)
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].ServiceName != all[j].ServiceName {
			return all[i].ServiceName < all[j].ServiceName
		}
		if all[i].Cluster != all[j].Cluster {
			return all[i].Cluster < all[j].Cluster
		}
		if all[i].IP != all[j].IP {
			return all[i].IP < all[j].IP
		}
		return all[i].Port < all[j].Port
	})

	return InstanceLoadResult{
		Instances: all,
		Services:  len(services),
		Warnings:  warnings,
		ElapsedMS: time.Since(started).Milliseconds(),
	}, nil
}
