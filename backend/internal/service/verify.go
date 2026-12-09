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
	Result      string `json:"result"`
	Message     string `json:"message"`
}

// VerifySummary 是批次复核汇总。
type VerifySummary struct {
	Status  string             `json:"status"`
	Message string             `json:"message"`
	Items   []VerifyItemResult `json:"items"`
}

// verifyInstance 判断实例在最新列表中是否已离线。
func verifyInstance(instances []nacos.Instance, target VerifyTarget) (string, string) {
	for _, instance := range instances {
		if instance.IP != target.IP || instance.Port != target.Port {
			continue
		}
		if target.Cluster != "" && instance.Cluster != "" && instance.Cluster != target.Cluster {
			continue
		}
		if instance.Enabled {
			return "still_online", "实例仍处于上线状态"
		}
		return "confirmed", "实例已下线"
	}
	return "confirmed", "实例已从注册中心移除"
}

// summarizeVerify 汇总复核结果。
func summarizeVerify(items []VerifyItemResult) VerifySummary {
	if len(items) == 0 {
		return VerifySummary{Status: "skipped", Message: "没有需要复核的实例", Items: items}
	}
	confirmed, online, failed := 0, 0, 0
	for _, item := range items {
		switch item.Result {
		case "confirmed":
			confirmed++
		case "still_online":
			online++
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
	if online > 0 {
		message += fmt.Sprintf("，%d 个仍在线", online)
	}
	if failed > 0 {
		message += fmt.Sprintf("，%d 个查询失败", failed)
	}
	return VerifySummary{Status: status, Message: message, Items: items}
}

// verifyOffline 按服务分组重新拉取实例并复核下线结果。
func (s *OperationService) verifyOffline(ctx context.Context, client *nacos.Client, targets []VerifyTarget) VerifySummary {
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
				ItemID: target.ItemID, ServiceName: target.ServiceName, IP: target.IP, Port: target.Port,
			}
			if err != nil {
				result.Result = "error"
				result.Message = "查询 Nacos 失败: " + err.Error()
			} else {
				result.Result, result.Message = verifyInstance(instances, target)
			}
			items = append(items, result)
		}
	}
	return summarizeVerify(items)
}
