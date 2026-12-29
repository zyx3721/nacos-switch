package service

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
)

// BatchPlanGroupView 是返回给前端的单个批次分组。
type BatchPlanGroupView struct {
	Index     int      `json:"index"`
	Label     string   `json:"label"`
	Addresses []string `json:"addresses"`
	State     string   `json:"state"`
}

// BatchPlanServiceView 是单个服务的分批计划视图。
type BatchPlanServiceView struct {
	Groups       []BatchPlanGroupView `json:"groups"`
	CurrentGroup int                  `json:"currentGroup"`
	Phase        string               `json:"phase"`
}

// BatchPlanView 是环境内全部服务的分批计划视图。
type BatchPlanView map[string]BatchPlanServiceView

const (
	batchPhaseIdle      = "idle"
	batchPhaseOfflined  = "offlined"
	groupStateAvailable = "available"
	groupStatePending   = "pending_online"
	groupStateComplete  = "completed"
	groupStateLocked    = "locked"
)

// ValidateBatchPlan 校验分批计划的结构与固定分组约束。
func ValidateBatchPlan(plan domain.BatchPlan) error {
	for serviceName, groups := range plan {
		serviceName = strings.TrimSpace(serviceName)
		if serviceName == "" {
			return fmt.Errorf("分批计划包含空服务名")
		}
		if len(groups) < 2 {
			return fmt.Errorf("服务 %s 的分批计划至少需要 2 个分组", serviceName)
		}
		seen := make(map[string]bool)
		for index, group := range groups {
			if len(group) == 0 {
				return fmt.Errorf("服务 %s 的第 %d 批为空", serviceName, index+1)
			}
			for _, address := range group {
				address = strings.TrimSpace(address)
				if address == "" {
					return fmt.Errorf("服务 %s 的第 %d 批包含空地址", serviceName, index+1)
				}
				if !strings.Contains(address, ":") {
					return fmt.Errorf("服务 %s 的地址 %s 格式无效", serviceName, address)
				}
				if seen[address] {
					return fmt.Errorf("服务 %s 的地址 %s 重复出现在多个分组", serviceName, address)
				}
				seen[address] = true
			}
		}
	}
	return nil
}

// InitializeBatchPlanState 为新建或重置的分批计划生成初始进度。
func InitializeBatchPlanState(plan domain.BatchPlan) domain.BatchPlanState {
	state := make(domain.BatchPlanState, len(plan))
	for serviceName := range plan {
		state[serviceName] = domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseIdle}
	}
	return state
}

// MergeBatchPlanState 保留未变化服务的进度，重置新增或已修改服务的进度。
func MergeBatchPlanState(oldPlan, newPlan domain.BatchPlan, oldState domain.BatchPlanState) domain.BatchPlanState {
	state := make(domain.BatchPlanState, len(newPlan))
	for serviceName, groups := range newPlan {
		if existing, ok := oldState[serviceName]; ok && reflect.DeepEqual(oldPlan[serviceName], groups) {
			state[serviceName] = existing
			continue
		}
		state[serviceName] = domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseIdle}
	}
	return state
}

// BatchPlanServiceNames 返回分批计划内按名称升序排列的服务名。
func BatchPlanServiceNames(plan domain.BatchPlan) []string {
	names := make([]string, 0, len(plan))
	for serviceName := range plan {
		names = append(names, serviceName)
	}
	sort.Strings(names)
	return names
}

// BatchPlanServiceProgress 描述单个服务的分批进度摘要。
type BatchPlanServiceProgress struct {
	ServiceName  string `json:"serviceName"`
	TotalGroups  int    `json:"totalGroups"`
	CurrentGroup int    `json:"currentGroup"`
	Phase        string `json:"phase"`
	Initial      bool   `json:"initial"`
}

// BatchPlanProgress 返回计划内全部服务的归一化进度摘要。
func BatchPlanProgress(plan domain.BatchPlan, state domain.BatchPlanState) []BatchPlanServiceProgress {
	names := BatchPlanServiceNames(plan)
	progress := make([]BatchPlanServiceProgress, 0, len(names))
	for _, serviceName := range names {
		groups := plan[serviceName]
		current := currentGroup(state[serviceName], len(groups))
		phase := normalizedBatchPhase(state[serviceName].Phase)
		progress = append(progress, BatchPlanServiceProgress{
			ServiceName:  serviceName,
			TotalGroups:  len(groups),
			CurrentGroup: current,
			Phase:        phase,
			Initial:      current == 1 && phase == batchPhaseIdle,
		})
	}
	return progress
}

// ResetBatchPlanServices 将指定服务恢复为初始进度并保留其他服务进度。
func ResetBatchPlanServices(plan domain.BatchPlan, state domain.BatchPlanState, serviceNames []string) (domain.BatchPlanState, []string, error) {
	if len(plan) == 0 {
		return nil, nil, fmt.Errorf("当前环境未配置实例分批计划")
	}
	if len(serviceNames) == 0 {
		return nil, nil, fmt.Errorf("请选择需要重置的服务")
	}
	resetSet := make(map[string]bool, len(serviceNames))
	resetNames := make([]string, 0, len(serviceNames))
	for _, raw := range serviceNames {
		serviceName := strings.TrimSpace(raw)
		if serviceName == "" {
			return nil, nil, fmt.Errorf("服务名不能为空")
		}
		if resetSet[serviceName] {
			continue
		}
		if _, ok := plan[serviceName]; !ok {
			return nil, nil, fmt.Errorf("服务 %s 未配置分批计划", serviceName)
		}
		resetSet[serviceName] = true
		resetNames = append(resetNames, serviceName)
	}
	sort.Strings(resetNames)
	next := make(domain.BatchPlanState, len(plan))
	for serviceName := range plan {
		if resetSet[serviceName] {
			next[serviceName] = domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseIdle}
			continue
		}
		if existing, ok := state[serviceName]; ok {
			next[serviceName] = existing
			continue
		}
		next[serviceName] = domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseIdle}
	}
	return next, resetNames, nil
}

// BatchPlanAdjustItem 描述手动调整单个服务的目标批次。
type BatchPlanAdjustItem struct {
	ServiceName string
	TargetGroup int
}

// BatchPlanAdjustChange 描述单个服务手动调整前后的批次进度。
type BatchPlanAdjustChange struct {
	ServiceName   string `json:"serviceName"`
	PreviousGroup int    `json:"previousGroup"`
	PreviousPhase string `json:"previousPhase"`
	CurrentGroup  int    `json:"currentGroup"`
	TotalGroups   int    `json:"totalGroups"`
}

// AdjustBatchPlanServices 手动将指定服务写为目标批次可操作并保留其他服务进度。
func AdjustBatchPlanServices(plan domain.BatchPlan, state domain.BatchPlanState, items []BatchPlanAdjustItem) (domain.BatchPlanState, []BatchPlanAdjustChange, error) {
	if len(plan) == 0 {
		return nil, nil, fmt.Errorf("当前环境未配置实例分批计划")
	}
	if len(items) == 0 {
		return nil, nil, fmt.Errorf("请选择需要调整的服务")
	}
	next := make(domain.BatchPlanState, len(plan))
	for _, serviceName := range BatchPlanServiceNames(plan) {
		if existing, ok := state[serviceName]; ok {
			next[serviceName] = existing
		} else {
			next[serviceName] = domain.BatchGroupState{CurrentGroup: 1, Phase: batchPhaseIdle}
		}
	}
	seen := make(map[string]bool, len(items))
	changes := make([]BatchPlanAdjustChange, 0, len(items))
	for _, item := range items {
		serviceName := strings.TrimSpace(item.ServiceName)
		if serviceName == "" {
			return nil, nil, fmt.Errorf("服务名不能为空")
		}
		if seen[serviceName] {
			return nil, nil, fmt.Errorf("服务 %s 重复提交", serviceName)
		}
		seen[serviceName] = true
		groups, ok := plan[serviceName]
		if !ok {
			return nil, nil, fmt.Errorf("服务 %s 未配置分批计划", serviceName)
		}
		total := len(groups)
		if item.TargetGroup < 1 || item.TargetGroup > total {
			return nil, nil, fmt.Errorf("服务 %s 的目标批次必须在 1 到 %d 之间", serviceName, total)
		}
		current := next[serviceName]
		previousGroup := currentGroup(current, total)
		previousPhase := normalizedBatchPhase(current.Phase)
		if previousGroup == item.TargetGroup && previousPhase == batchPhaseIdle {
			return nil, nil, fmt.Errorf("服务 %s 已是第 %d 批可操作", serviceName, item.TargetGroup)
		}
		next[serviceName] = domain.BatchGroupState{CurrentGroup: item.TargetGroup, Phase: batchPhaseIdle}
		changes = append(changes, BatchPlanAdjustChange{
			ServiceName:   serviceName,
			PreviousGroup: previousGroup,
			PreviousPhase: previousPhase,
			CurrentGroup:  item.TargetGroup,
			TotalGroups:   total,
		})
	}
	sort.Slice(changes, func(left, right int) bool {
		return changes[left].ServiceName < changes[right].ServiceName
	})
	return next, changes, nil
}

func normalizedBatchPhase(phase string) string {
	if phase == batchPhaseOfflined {
		return batchPhaseOfflined
	}
	return batchPhaseIdle
}

// ResolveBatchPlan 将配置分组与实际实例匹配，返回分组视图与告警。
func ResolveBatchPlan(plan domain.BatchPlan, state domain.BatchPlanState, instances []nacos.Instance) (BatchPlanView, []string) {
	view := make(BatchPlanView, len(plan))
	warnings := make([]string, 0)
	instancesByService := make(map[string]map[string]bool, len(plan))
	for _, instance := range instances {
		serviceName := instance.ServiceName
		if instancesByService[serviceName] == nil {
			instancesByService[serviceName] = make(map[string]bool)
		}
		instancesByService[serviceName][instanceAddress(instance.IP, instance.Port)] = true
	}

	for serviceName, groups := range plan {
		actual := instancesByService[serviceName]
		if len(actual) == 0 {
			warnings = append(warnings, fmt.Sprintf("服务 %s 在实例列表中不存在", serviceName))
			continue
		}
		seenPlan := make(map[string]bool)
		groupViews := make([]BatchPlanGroupView, 0, len(groups))
		for index, group := range groups {
			addresses := make([]string, 0, len(group))
			for _, address := range group {
				address = strings.TrimSpace(address)
				if !actual[address] {
					warnings = append(warnings, fmt.Sprintf("服务 %s 的计划地址 %s 未找到", serviceName, address))
					continue
				}
				seenPlan[address] = true
				addresses = append(addresses, address)
			}
			groupViews = append(groupViews, BatchPlanGroupView{
				Index:     index + 1,
				Label:     fmt.Sprintf("第 %d/%d 批", index+1, len(groups)),
				Addresses: addresses,
				State:     batchGroupState(state[serviceName], index+1, len(groups)),
			})
		}
		for address := range actual {
			if !seenPlan[address] {
				warnings = append(warnings, fmt.Sprintf("服务 %s 的实例 %s 不在分批计划中", serviceName, address))
			}
		}
		if len(actual) > 1 && len(groups) < 2 {
			warnings = append(warnings, fmt.Sprintf("服务 %s 配置了多个实例但只有一个分组", serviceName))
		}
		for index, group := range groups {
			if len(group) >= len(actual) && len(actual) > 1 {
				warnings = append(warnings, fmt.Sprintf("服务 %s 的第 %d 批包含全部实例", serviceName, index+1))
			}
		}
		current := currentGroup(state[serviceName], len(groups))
		phase := state[serviceName].Phase
		if phase == "" {
			phase = batchPhaseIdle
		}
		view[serviceName] = BatchPlanServiceView{
			Groups:       groupViews,
			CurrentGroup: current,
			Phase:        phase,
		}
	}
	return view, warnings
}

// ValidateOperationSelection 校验批次操作是否按固定分组与顺序执行。
func ValidateOperationSelection(plan domain.BatchPlan, state domain.BatchPlanState, action string, selected []nacos.Instance) (map[string]int, error) {
	selections := make(map[string]int)
	if len(plan) == 0 {
		return selections, nil
	}
	selectedByService := make(map[string]map[string]bool)
	for _, instance := range selected {
		if selectedByService[instance.ServiceName] == nil {
			selectedByService[instance.ServiceName] = make(map[string]bool)
		}
		selectedByService[instance.ServiceName][instanceAddress(instance.IP, instance.Port)] = true
	}
	for serviceName, groups := range plan {
		selectedAddresses := selectedByService[serviceName]
		if len(selectedAddresses) == 0 {
			continue
		}
		groupIndex := -1
		for index, group := range groups {
			matches := len(group) == len(selectedAddresses)
			for _, address := range group {
				if !selectedAddresses[strings.TrimSpace(address)] {
					matches = false
					break
				}
			}
			if matches {
				if groupIndex >= 0 {
					return nil, fmt.Errorf("服务 %s 本次选中了多个分组，操作每次只能选择一个批次", serviceName)
				}
				groupIndex = index + 1
			}
		}
		if groupIndex < 0 {
			if !batchSelectionWithinGroup(groups, selectedAddresses) {
				return nil, fmt.Errorf("服务 %s 本次选中的实例与分批计划不匹配，请按分组完整选择", serviceName)
			}
			return nil, fmt.Errorf("服务 %s 本次只选中了一个分组中的部分实例，请按分组完整选择", serviceName)
		}
		current := currentGroup(state[serviceName], len(groups))
		if groupIndex != current {
			return nil, fmt.Errorf("服务 %s 当前只能操作第 %d 批，不能操作第 %d 批", serviceName, current, groupIndex)
		}
		phase := state[serviceName].Phase
		if action == "offline" && phase == batchPhaseOfflined {
			return nil, fmt.Errorf("服务 %s 的第 %d 批已经下线，请先完成上线", serviceName, groupIndex)
		}
		if action == "online" && phase != batchPhaseOfflined {
			return nil, fmt.Errorf("服务 %s 的第 %d 批尚未下线，不能直接上线", serviceName, groupIndex)
		}
		selections[serviceName] = groupIndex
	}
	return selections, nil
}

// BatchGroupInstances 返回某服务某批次的配置地址。
func BatchGroupInstances(plan domain.BatchPlan, serviceName string, groupIndex int) []string {
	groups := plan[serviceName]
	if groupIndex < 1 || groupIndex > len(groups) {
		return nil
	}
	return groups[groupIndex-1]
}

// BatchGroupAllOffline 判断分组实例是否全部下线。
func BatchGroupAllOffline(plan domain.BatchPlan, serviceName string, groupIndex int, instances []nacos.Instance) bool {
	return batchGroupAllState(plan, serviceName, groupIndex, instances, false)
}

// BatchGroupAllOnline 判断分组实例是否全部上线。
func BatchGroupAllOnline(plan domain.BatchPlan, serviceName string, groupIndex int, instances []nacos.Instance) bool {
	return batchGroupAllState(plan, serviceName, groupIndex, instances, true)
}

// NextBatchPlanState 根据操作结果推进某个服务的批次进度。
func NextBatchPlanState(plan domain.BatchPlan, state domain.BatchPlanState, serviceName string, groupIndex int, online bool) domain.BatchPlanState {
	if state == nil {
		state = make(domain.BatchPlanState)
	}
	result := make(domain.BatchPlanState, len(state)+1)
	for key, value := range state {
		result[key] = value
	}
	groups := plan[serviceName]
	if !online {
		result[serviceName] = domain.BatchGroupState{CurrentGroup: groupIndex, Phase: batchPhaseOfflined}
		return result
	}
	next := groupIndex + 1
	if next > len(groups) {
		next = 1
	}
	result[serviceName] = domain.BatchGroupState{CurrentGroup: next, Phase: batchPhaseIdle}
	return result
}

// BatchPlanRecovery 描述一次分批进度的自动恢复。
type BatchPlanRecovery struct {
	ServiceName string
	GroupIndex  int
	TotalGroups int
}

// ReconcileBatchPlanState 将已下线但实际恢复在线的当前批次恢复为可操作状态。
func ReconcileBatchPlanState(plan domain.BatchPlan, state domain.BatchPlanState, instances []nacos.Instance) (domain.BatchPlanState, []BatchPlanRecovery) {
	if len(plan) == 0 || len(state) == 0 {
		return state, nil
	}
	recoveries := make([]BatchPlanRecovery, 0)
	result := make(domain.BatchPlanState, len(state))
	for serviceName, value := range state {
		result[serviceName] = value
	}
	for serviceName, groups := range plan {
		current, ok := state[serviceName]
		if !ok || current.Phase != batchPhaseOfflined {
			continue
		}
		groupIndex := currentGroup(current, len(groups))
		if groupIndex < 1 || groupIndex > len(groups) {
			continue
		}
		if !BatchGroupAllOnline(plan, serviceName, groupIndex, instances) {
			continue
		}
		result[serviceName] = domain.BatchGroupState{CurrentGroup: groupIndex, Phase: batchPhaseIdle}
		recoveries = append(recoveries, BatchPlanRecovery{
			ServiceName: serviceName,
			GroupIndex:  groupIndex,
			TotalGroups: len(groups),
		})
	}
	if len(recoveries) == 0 {
		return state, nil
	}
	return result, recoveries
}

// BatchPlanReleaseSelections 返回本次发布完整覆盖且当前已下线的批次。
func BatchPlanReleaseSelections(plan domain.BatchPlan, state domain.BatchPlanState, serviceNames, addresses []string) map[string]int {
	selections := make(map[string]int)
	if len(plan) == 0 || len(addresses) == 0 {
		return selections
	}
	names := make(map[string]bool, len(serviceNames))
	for _, serviceName := range serviceNames {
		serviceName = strings.TrimSpace(serviceName)
		if serviceName != "" {
			names[serviceName] = true
		}
	}
	addressSet := make(map[string]bool, len(addresses))
	for _, address := range addresses {
		address = strings.TrimSpace(address)
		if address != "" {
			addressSet[address] = true
		}
	}
	for serviceName, groups := range plan {
		if len(names) > 0 && !names[serviceName] {
			continue
		}
		current := state[serviceName]
		if current.Phase != batchPhaseOfflined {
			continue
		}
		groupIndex := currentGroup(current, len(groups))
		if groupIndex < 1 || groupIndex > len(groups) {
			continue
		}
		group := groups[groupIndex-1]
		if len(group) == 0 {
			continue
		}
		covered := true
		for _, address := range group {
			if !addressSet[strings.TrimSpace(address)] {
				covered = false
				break
			}
		}
		if covered {
			selections[serviceName] = groupIndex
		}
	}
	return selections
}

// offlinedBatchPlanServices 返回当前处于待上线状态的分批计划服务名。
func offlinedBatchPlanServices(plan domain.BatchPlan, state domain.BatchPlanState) []string {
	names := make([]string, 0, len(plan))
	for serviceName, groups := range plan {
		current, ok := state[serviceName]
		if !ok || current.Phase != batchPhaseOfflined {
			continue
		}
		groupIndex := currentGroup(current, len(groups))
		if groupIndex < 1 || groupIndex > len(groups) {
			continue
		}
		names = append(names, serviceName)
	}
	sort.Strings(names)
	return names
}

func batchGroupState(state domain.BatchGroupState, groupIndex, total int) string {
	current := currentGroup(state, total)
	if groupIndex < current {
		return groupStateComplete
	}
	if groupIndex > current {
		return groupStateLocked
	}
	if state.Phase == batchPhaseOfflined {
		return groupStatePending
	}
	return groupStateAvailable
}

func currentGroup(state domain.BatchGroupState, total int) int {
	if state.CurrentGroup < 1 || state.CurrentGroup > total {
		return 1
	}
	return state.CurrentGroup
}

func batchSelectionWithinGroup(groups [][]string, selected map[string]bool) bool {
	for _, group := range groups {
		matches := 0
		for _, address := range group {
			if selected[strings.TrimSpace(address)] {
				matches++
			}
		}
		if matches == len(selected) && matches > 0 {
			return true
		}
	}
	return false
}

func batchGroupAllState(plan domain.BatchPlan, serviceName string, groupIndex int, instances []nacos.Instance, online bool) bool {
	addresses := BatchGroupInstances(plan, serviceName, groupIndex)
	if len(addresses) == 0 {
		return false
	}
	enabledByAddress := make(map[string]bool, len(instances))
	for _, instance := range instances {
		if instance.ServiceName != serviceName {
			continue
		}
		enabledByAddress[instanceAddress(instance.IP, instance.Port)] = instance.Enabled
	}
	for _, address := range addresses {
		enabled, ok := enabledByAddress[strings.TrimSpace(address)]
		if !ok || enabled != online {
			return false
		}
	}
	return true
}

func instanceAddress(ip string, port int) string {
	return fmt.Sprintf("%s:%d", ip, port)
}
