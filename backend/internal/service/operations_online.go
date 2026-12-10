package service

import (
	"context"
	"fmt"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
)

// onlinePending 记录已完成 Nacos 上线、等待恢复 nginx 或日志检查的实例。
type onlinePending struct {
	item     domain.OperationItem
	instance nacos.Instance
	started  time.Time
}

func (p onlinePending) itemKey() string {
	return verifyItemKey(p.instance.ServiceName, p.instance.IP, p.instance.Port, p.instance.Cluster)
}

// runOnline 执行上线批次：Nacos 上线后立即恢复 nginx，仅无 nginx 配置的实例做日志检查。
func (s *OperationService) runOnline(operationID int64, env domain.Environment, client *nacos.Client, instances []nacos.Instance, nginxTargets []domain.NginxTarget, forceNginx bool) (int, int, int, VerifySummary) {
	success, skipped, failed := 0, 0, 0
	pending := make([]onlinePending, 0, len(instances))
	for _, instance := range instances {
		started := time.Now()
		item := newOperationItem(operationID, instance)
		if instance.Enabled {
			if forceNginx && len(nginxTargets) > 0 {
				address := fmt.Sprintf("%s:%d", instance.IP, instance.Port)
				results, err := s.enableNginxTargets(nginxTargets, address, operationID)
				item.NginxResults = results
				item.NginxResult = aggregateNginxResult(results, "enable")
				if err != nil {
					item.Result = "failed"
					item.Message = "实例已在线，nginx 同步失败: " + err.Error()
					failed++
				} else {
					item.Result = "success"
					item.Message = "实例已在线，nginx 已同步"
					success++
				}
				item.DurationMS = time.Since(started).Milliseconds()
				s.finishItem(operationID, item, success, skipped, failed, len(instances))
				continue
			}
			item.Result = "skipped"
			item.Message = "实例已处于目标状态"
			skipped++
			item.DurationMS = time.Since(started).Milliseconds()
			s.finishItem(operationID, item, success, skipped, failed, len(instances))
			continue
		}
		if err := client.Toggle(context.Background(), instance, true); err != nil {
			item.Result = "failed"
			item.Message = "Nacos 上线失败: " + err.Error()
			failed++
			item.DurationMS = time.Since(started).Milliseconds()
			s.finishItem(operationID, item, success, skipped, failed, len(instances))
			continue
		}
		pending = append(pending, onlinePending{item: item, instance: instance, started: started})
	}

	logCheckTargets := make([]VerifyTarget, 0, len(pending))
	needsLogCheck := make(map[string]bool, len(pending))
	for index := range pending {
		entry := &pending[index]
		address := fmt.Sprintf("%s:%d", entry.instance.IP, entry.instance.Port)
		if len(nginxTargets) > 0 {
			results, err := s.enableNginxTargets(nginxTargets, address, operationID)
			entry.item.NginxResults = results
			entry.item.NginxResult = aggregateNginxResult(results, "enable")
			if err != nil {
				entry.item.Result = "failed"
				entry.item.Message = "实例已上线，nginx 恢复失败: " + err.Error()
				failed++
				entry.item.DurationMS = time.Since(entry.started).Milliseconds()
				s.finishItem(operationID, entry.item, success, skipped, failed, len(instances))
				continue
			}
			if nginxConfigMatched(results) {
				entry.item.Result = "success"
				entry.item.VerifyResult = "skipped"
				entry.item.VerifyMessage = "已恢复 nginx，跳过日志检查"
				entry.item.Message = "上线成功"
				success++
				entry.item.DurationMS = time.Since(entry.started).Milliseconds()
				s.finishItem(operationID, entry.item, success, skipped, failed, len(instances))
				continue
			}
		}
		key := entry.itemKey()
		needsLogCheck[key] = true
		logCheckTargets = append(logCheckTargets, VerifyTarget{
			ServiceName: entry.instance.ServiceName, IP: entry.instance.IP,
			Port: entry.instance.Port, Cluster: entry.instance.Cluster,
		})
	}

	summary := s.waitAndCheckLogs(operationID, "online", env, logCheckTargets)
	verified := make(map[string]*VerifyItemResult, len(summary.Items))
	for index := range summary.Items {
		verified[summary.Items[index].key()] = &summary.Items[index]
	}
	for index := range pending {
		entry := &pending[index]
		key := entry.itemKey()
		if !needsLogCheck[key] {
			continue
		}
		item := entry.item
		verify := verified[key]
		if verify == nil {
			verify = &VerifyItemResult{Result: "error", Message: "日志检查结果缺失", Round: env.VerifyMaxAttempts}
		}
		item.VerifyResult = verify.Result
		item.VerifyMessage = verify.Message
		item.VerifyRound = verify.Round
		item.VerifyPath = verify.Path
		if verify.Result == "confirmed" {
			item.Result = "success"
			item.Message = "上线成功，日志已恢复写入"
			success++
		} else {
			item.Result = "failed"
			item.Message = "日志检查未通过: " + verify.Message
			failed++
		}
		item.DurationMS = time.Since(entry.started).Milliseconds()
		itemID := s.finishItem(operationID, item, success, skipped, failed, len(instances))
		verify.ItemID = itemID
	}
	if len(logCheckTargets) > 0 {
		s.publish(operationID, "operation_verified", summary)
	}
	return success, skipped, failed, summary
}

// nginxConfigMatched 判断实例地址是否在任一 nginx 目标中被识别到。
func nginxConfigMatched(results []domain.NginxTargetResult) bool {
	for _, result := range results {
		switch result.Result {
		case "restored", "skipped", "disabled":
			return true
		}
	}
	return false
}
