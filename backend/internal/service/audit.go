package service

import (
	"fmt"
	"strings"

	"nacos-switch-backend/internal/domain"
)

const (
	AuditModuleInstances    = "instances"
	AuditModuleEnvironments = "environments"
	AuditModuleNginx        = "nginx"
	AuditModuleAgents       = "agents"
	AuditModuleAudit        = "audit"
	AuditModuleSpug         = "spug"

	AuditResultSuccess = "success"
	AuditResultFailure = "failure"
)

// AuditChangeSuffix 将变更字段转为审计详情后缀。
func AuditChangeSuffix(fields []string) string {
	if len(fields) == 0 {
		return ""
	}
	return "：" + strings.Join(fields, "、") + "已修改"
}

// AgentTokenChangeItems 生成 Agent 令牌编辑的变更项后缀。
func AgentTokenChangeItems(before, after domain.AgentToken) string {
	changes := make([]string, 0, 3)
	if before.Name != after.Name {
		changes = append(changes, "令牌名称")
	}
	if before.Hostname != after.Hostname {
		changes = append(changes, "绑定主机")
	}
	if before.Enabled != after.Enabled {
		changes = append(changes, "启用")
	}
	return AuditChangeSuffix(changes)
}

// AuditPlatformLabel 返回审计文案使用的平台名称。
func AuditPlatformLabel(platform string) string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	default:
		return platform
	}
}

// SpugConnectionChangeItems 生成 Spug 连接配置的变更项，按配置表单顺序排列。
func SpugConnectionChangeItems(before, after domain.SpugConfig) []string {
	changes := make([]string, 0, 6)
	if before.BaseURL != after.BaseURL {
		changes = append(changes, "Spug 地址")
	}
	if before.Version != after.Version {
		changes = append(changes, "版本策略")
	}
	if before.Username != after.Username {
		changes = append(changes, "用户名")
	}
	if before.PasswordCipher != after.PasswordCipher {
		changes = append(changes, "密码")
	}
	if before.CacheMinutes != after.CacheMinutes {
		changes = append(changes, "缓存时长")
	}
	if before.RequestTimeoutSec != after.RequestTimeoutSec {
		changes = append(changes, "请求超时")
	}
	if before.Enabled != after.Enabled {
		changes = append(changes, "启用")
	}
	return changes
}

// SpugConnectionAuditDetail 生成 Spug 连接配置更新的审计详情。
func SpugConnectionAuditDetail(changes []string, version string, cacheMinutes int, requestTimeoutSec int) string {
	return fmt.Sprintf("Spug 连接配置已更新：%s已修改（版本：%s，缓存：%d 分钟，请求超时：%d 秒）",
		strings.Join(changes, "、"), version, cacheMinutes, requestTimeoutSec)
}

// AgentBinarySizeText 将字节数格式化为审计文案使用的可读大小。
func AgentBinarySizeText(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	for _, unit := range []string{"KB", "MB", "GB"} {
		value /= 1024
		if value < 1024 || unit == "GB" {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return fmt.Sprintf("%d B", size)
}

// AgentBinaryUploadDetail 生成上传 Agent 二进制的审计详情。
func AgentBinaryUploadDetail(fileName, platform, arch, goVersion string, size int64, sha256 string) string {
	toolchain := ""
	if strings.TrimSpace(goVersion) != "" {
		toolchain = "Go：" + strings.TrimSpace(goVersion) + "，"
	}
	return fmt.Sprintf("Agent 二进制文件 %s （平台：%s，架构：%s，通道：standard，%s大小：%s，sha256：%s）已上传",
		fileName, AuditPlatformLabel(platform), arch, toolchain, AgentBinarySizeText(size), sha256)
}

// AgentPushAuditDetail 生成推送 Agent 更新的审计详情。
func AgentPushAuditDetail(platform string, versions, successIPs, failedIPs, skippedIPs []string) string {
	head := fmt.Sprintf("推送 Agent 更新（平台：%s", AuditPlatformLabel(platform))
	if len(versions) > 0 {
		head += "，版本：" + strings.Join(versions, "、")
	}
	head += "）"
	parts := make([]string, 0, 3)
	if len(successIPs) > 0 {
		parts = append(parts, "推送成功："+strings.Join(successIPs, "、"))
	}
	if len(failedIPs) > 0 {
		parts = append(parts, "推送失败："+strings.Join(failedIPs, "、"))
	}
	if len(skippedIPs) > 0 {
		parts = append(parts, "已跳过："+strings.Join(skippedIPs, "、")+"（无匹配安装包）")
	}
	if len(parts) == 0 {
		return head
	}
	return head + "，" + strings.Join(parts, "，")
}

func firstNonEmptyValue(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
