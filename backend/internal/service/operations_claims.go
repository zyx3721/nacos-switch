package service

import (
	"fmt"
	"sync"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
)

// instanceClaim 记录某个实例服务当前被哪个批次占用。
type instanceClaim struct {
	OperationID int64
	Action      string
	EnvName     string
	SourceIP    string
	Since       time.Time
}

// instanceConflict 表示实例已被其他批次占用。
type instanceConflict struct {
	Instance nacos.Instance
	Holder   instanceClaim
}

// claimRegistry 维护环境内实例级占用，允许同一环境不同实例并行执行。
type claimRegistry struct {
	mu    sync.Mutex
	items map[string]instanceClaim
}

// newClaimRegistry 创建实例占用登记表。
func newClaimRegistry() *claimRegistry {
	return &claimRegistry{items: make(map[string]instanceClaim)}
}

// claim 原子占用可用实例，返回成功占用的实例与冲突实例。
func (r *claimRegistry) claim(operationID int64, env domain.Environment, action, sourceIP string, instances []nacos.Instance) ([]nacos.Instance, []instanceConflict) {
	r.mu.Lock()
	defer r.mu.Unlock()
	claimed := make([]nacos.Instance, 0, len(instances))
	conflicts := make([]instanceConflict, 0)
	now := time.Now()
	for _, instance := range instances {
		key := instanceClaimKey(env.ID, instance)
		if holder, exists := r.items[key]; exists {
			conflicts = append(conflicts, instanceConflict{Instance: instance, Holder: holder})
			continue
		}
		r.items[key] = instanceClaim{
			OperationID: operationID,
			Action:      action,
			EnvName:     env.Name,
			SourceIP:    sourceIP,
			Since:       now,
		}
		claimed = append(claimed, instance)
	}
	return claimed, conflicts
}

// release 释放指定批次占用的全部实例。
func (r *claimRegistry) release(operationID int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, claim := range r.items {
		if claim.OperationID == operationID {
			delete(r.items, key)
		}
	}
}

// instanceClaimKey 生成环境内实例的唯一键。
func instanceClaimKey(envID int64, instance nacos.Instance) string {
	return fmt.Sprintf("%d|%s|%s|%d|%s", envID, instance.ServiceName, instance.IP, instance.Port, instance.Cluster)
}

// conflictMessage 生成冲突实例的跳过说明。
func conflictMessage(conflict instanceConflict) string {
	holder := conflict.Holder
	action := "上线"
	if holder.Action == "offline" {
		action = "下线"
	}
	source := holder.SourceIP
	if source == "" {
		source = "-"
	}
	return fmt.Sprintf("同一环境下该实例服务正在被批次 #%d 执行%s操作（来源 %s），本次已跳过", holder.OperationID, action, source)
}
