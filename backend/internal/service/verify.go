package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"nacos-switch-backend/internal/nacos"
)

// VerifyTarget 是待复核的实例目标。
type VerifyTarget struct {
	ItemID      int64
	ServiceName string
	IP          string
	Port        int
	Cluster     string
}

// VerifyItemResult 是单个实例的复核结果。
type VerifyItemResult struct {
	ItemID      int64  `json:"itemId"`
	ServiceName string `json:"serviceName"`
	IP          string `json:"ip"`
	Port        int    `json:"port"`
	Cluster     string `json:"cluster"`
	Result      string `json:"result"`
	Message     string `json:"message"`
}

// VerifySummary 是批次复核汇总。
type VerifySummary struct {
	Status  string             `json:"status"`
	Message string             `json:"message"`
	Items   []VerifyItemResult `json:"items"`
}

// verifyItemKey 生成实例复核结果的匹配键。
func verifyItemKey(serviceName, ip string, port int, cluster string) string {
	return fmt.Sprintf("%s|%s|%d|%s", serviceName, ip, port, cluster)
}

// key 返回复核目标的匹配键。
func (t VerifyTarget) key() string {
	return verifyItemKey(t.ServiceName, t.IP, t.Port, t.Cluster)
}

// key 返回复核结果的匹配键。
func (r VerifyItemResult) key() string {
	return verifyItemKey(r.ServiceName, r.IP, r.Port, r.Cluster)
}

// verifyInstance 判断实例在最新列表中的状态是否符合目标。
func verifyInstance(instances []nacos.Instance, target VerifyTarget, wantEnabled bool) (string, string) {
	for _, instance := range instances {
		if instance.IP != target.IP || instance.Port != target.Port {
			continue
		}
		if target.Cluster != "" && instance.Cluster != "" && instance.Cluster != target.Cluster {
			continue
		}
		if wantEnabled {
			if instance.Enabled {
				return "confirmed", "实例已上线"
			}
			return "still_offline", "实例仍处于下线状态"
		}
		if instance.Enabled {
			return "still_online", "实例仍处于上线状态"
		}
		return "confirmed", "实例已下线"
	}
	if wantEnabled {
		return "missing", "实例未在注册中心找到"
	}
	return "confirmed", "实例已从注册中心移除"
}

// summarizeVerify 汇总复核结果。
func summarizeVerify(items []VerifyItemResult, wantEnabled bool) VerifySummary {
	if len(items) == 0 {
		return VerifySummary{Status: "skipped", Message: "没有需要复核的实例", Items: items}
	}
	confirmed, wrong, missing, failed := 0, 0, 0, 0
	for _, item := range items {
		switch item.Result {
		case "confirmed":
			confirmed++
		case "still_online", "still_offline":
			wrong++
		case "missing":
			missing++
		default:
			failed++
		}
	}
	status := "partial"
	switch {
	case confirmed == len(items):
		status = "passed"
	case confirmed == 0:
		status = "failed"
	}
	message := fmt.Sprintf("复核完成：%d 个确认离线", confirmed)
	if wantEnabled {
		message = fmt.Sprintf("复核完成：%d 个确认在线", confirmed)
		if wrong > 0 {
			message += fmt.Sprintf("，%d 个仍离线", wrong)
		}
		if missing > 0 {
			message += fmt.Sprintf("，%d 个未找到", missing)
		}
	} else if wrong > 0 {
		message += fmt.Sprintf("，%d 个仍在线", wrong)
	}
	if failed > 0 {
		message += fmt.Sprintf("，%d 个查询失败", failed)
	}
	return VerifySummary{Status: status, Message: message, Items: items}
}

// verifyTargets 按服务分组重新拉取实例并复核目标状态。
func (s *OperationService) verifyTargets(ctx context.Context, client *nacos.Client, targets []VerifyTarget, wantEnabled bool) VerifySummary {
	grouped := make(map[string][]VerifyTarget)
	names := make([]string, 0)
	for _, target := range targets {
		if _, ok := grouped[target.ServiceName]; !ok {
			names = append(names, target.ServiceName)
		}
		grouped[target.ServiceName] = append(grouped[target.ServiceName], target)
	}
	sort.Strings(names)

	items := make([]VerifyItemResult, 0, len(targets))
	for _, serviceName := range names {
		queryCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		instances, err := client.ListInstances(queryCtx, serviceName)
		cancel()
		for _, target := range grouped[serviceName] {
			result := VerifyItemResult{
				ItemID: target.ItemID, ServiceName: target.ServiceName, IP: target.IP, Port: target.Port, Cluster: target.Cluster,
			}
			if err != nil {
				result.Result = "error"
				result.Message = "查询 Nacos 失败: " + err.Error()
			} else {
				result.Result, result.Message = verifyInstance(instances, target, wantEnabled)
			}
			items = append(items, result)
		}
	}
	return summarizeVerify(items, wantEnabled)
}
