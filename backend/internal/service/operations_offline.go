package service

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
)

// runOffline 执行下线批次，等待后检查实例日志。
func (s *OperationService) runOffline(operationID int64, env domain.Environment, client *nacos.Client, instances []nacos.Instance, nginxTargets []domain.NginxTarget, forceNginx bool) (int, int, int, VerifySummary) {
	success, skipped, failed := 0, 0, 0
	targets := make([]VerifyTarget, 0, len(instances))
	for _, instance := range instances {
		started := time.Now()
		item := newOperationItem(operationID, instance)
		if !instance.Enabled {
			if forceNginx && len(nginxTargets) > 0 {
				address := fmt.Sprintf("%s:%d", instance.IP, instance.Port)
				results, err := s.disableNginxTargets(nginxTargets, address, operationID)
				item.NginxResults = results
				item.NginxResult = aggregateNginxResult(results, "disable")
				if err != nil {
					item.Result = "failed"
					item.Message = "实例已下线，nginx 同步失败: " + err.Error()
					failed++
				} else {
					item.Result = "success"
					item.Message = "实例已下线，nginx 已同步"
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
		result, nginxResults, message := s.executeOffline(client, instance, nginxTargets, operationID)
		item.Result = result
		item.NginxResults = nginxResults
		item.NginxResult = aggregateNginxResult(nginxResults, "disable")
		item.Message = message
		item.DurationMS = time.Since(started).Milliseconds()
		switch result {
		case "success":
			success++
		case "skipped":
			skipped++
		default:
			failed++
		}
		itemID := s.finishItem(operationID, item, success, skipped, failed, len(instances))
		if result == "success" {
			targets = append(targets, VerifyTarget{
				ItemID: itemID, ServiceName: instance.ServiceName, IP: instance.IP, Port: instance.Port, Cluster: instance.Cluster,
			})
		}
	}
	summary := s.waitAndCheckLogs(operationID, "offline", env, targets)
	for _, item := range summary.Items {
		if err := s.store.UpdateOperationItemVerify(item.ItemID, item.Result, item.Message, item.Round, item.Path); err != nil {
			log.Printf("update operation item verify failed: %v", err)
		}
	}
	if summary.Status != "skipped" {
		s.publish(operationID, "operation_verified", summary)
	}
	return success, skipped, failed, summary
}

// executeOffline 先注释全部 nginx 目标，再调用 Nacos 下线。
func (s *OperationService) executeOffline(client *nacos.Client, instance nacos.Instance, nginxTargets []domain.NginxTarget, operationID int64) (string, []domain.NginxTargetResult, string) {
	address := fmt.Sprintf("%s:%d", instance.IP, instance.Port)
	var nginxResults []domain.NginxTargetResult
	if len(nginxTargets) > 0 {
		results, err := s.disableNginxTargets(nginxTargets, address, operationID)
		nginxResults = results
		if err != nil {
			return "failed", nginxResults, "nginx 处理失败，未执行下线: " + err.Error()
		}
	}
	if err := client.Toggle(context.Background(), instance, false); err != nil {
		restored, restoreFailures := s.restoreDisabledNginxTargets(nginxTargets, nginxResults, address, operationID)
		message := "Nacos 下线失败: " + err.Error()
		switch {
		case len(restoreFailures) > 0:
			message += "；Nacos 下线失败且 nginx 恢复失败，请立即人工检查：" + strings.Join(restoreFailures, "、")
		case restored > 0:
			message += "；Nacos 下线失败，已恢复 nginx"
		}
		return "failed", nginxResults, message
	}
	return "success", nginxResults, "下线成功"
}

// restoreDisabledNginxTargets 在 Nacos 下线失败时恢复本次已注释的目标。
func (s *OperationService) restoreDisabledNginxTargets(targets []domain.NginxTarget, results []domain.NginxTargetResult, address string, operationID int64) (int, []string) {
	changed := make([]domain.NginxTarget, 0, len(results))
	for _, result := range results {
		if result.Result != "disabled" {
			continue
		}
		if target := findNginxTarget(targets, result.TargetID); target != nil {
			changed = append(changed, *target)
		}
	}
	if len(changed) == 0 {
		return 0, nil
	}
	restoreResults, _ := s.enableNginxTargets(changed, address, operationID)
	restored := 0
	failures := make([]string, 0)
	for _, restore := range restoreResults {
		index := findNginxResultIndex(results, restore.TargetID)
		if index < 0 {
			continue
		}
		if restore.Result == "restored" || restore.Result == "skipped" {
			results[index].Result = "rolled_back"
			results[index].Message = appendMessage(results[index].Message, "Nacos 下线失败，已恢复")
			restored++
			continue
		}
		results[index].Result = "rollback_failed"
		results[index].Message = appendMessage(results[index].Message, "恢复失败: "+restore.Message)
		failures = append(failures, results[index].TargetName)
	}
	return restored, failures
}

func findNginxResultIndex(results []domain.NginxTargetResult, targetID int64) int {
	for index := range results {
		if results[index].TargetID == targetID {
			return index
		}
	}
	return -1
}
