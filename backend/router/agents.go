package router

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/service"
)

// agentBinaryFileName 是托管槽位内固定的二进制文件名。
const agentBinaryFileName = "nacos-agent"

// agentBinaryUploadMu 串行化二进制上传，避免同一槽位的文件与记录竞争。
var agentBinaryUploadMu sync.Mutex

var (
	agentVersionPattern      = regexp.MustCompile(`(?i)v?(\d+\.\d+\.\d+)`)
	nacosAgentVersionPattern = regexp.MustCompile(`(?:nacos-agent|nacos-nginx-agent)-version:(\d+\.\d+\.\d+)`)
)

type agentView struct {
	domain.Agent
	LatestVersion   string `json:"latestVersion"`
	LatestSHA256    string `json:"latestSha256"`
	UpdateAvailable bool   `json:"updateAvailable"`
	Online          bool   `json:"online"`
}

type updateAgentRequest struct {
	AutoUpdate *bool `json:"autoUpdate"`
}

type pushAgentUpdatesRequest struct {
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	All      *bool  `json:"all"`
	IPs      string `json:"ips"`
}

type pushAgentUpdateResult struct {
	AgentID       int64  `json:"agentId"`
	Hostname      string `json:"hostname"`
	IP            string `json:"ip"`
	Arch          string `json:"arch"`
	AgentVersion  string `json:"agentVersion"`
	TargetVersion string `json:"targetVersion"`
	Status        string `json:"status"`
	Message       string `json:"message"`
}

func (a *App) listAgents(w http.ResponseWriter, _ *http.Request) {
	items, err := a.store.ListAgents()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	views := make([]agentView, 0, len(items))
	for _, agent := range items {
		view := agentView{Agent: agent, Online: a.agents.Online(agent.ID)}
		if latest, hasUpdate, err := a.agents.LatestForAgent(agent); err == nil && latest != nil {
			view.LatestVersion = latest.Version
			view.LatestSHA256 = latest.SHA256
			view.UpdateAvailable = hasUpdate
		}
		views = append(views, view)
	}
	writeOK(w, views)
}

func (a *App) getAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	agent, err := a.store.GetAgent(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	tasks, err := a.store.ListAgentTasks(id, 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	view := agentView{Agent: agent, Online: a.agents.Online(agent.ID)}
	if latest, hasUpdate, err := a.agents.LatestForAgent(agent); err == nil && latest != nil {
		view.LatestVersion = latest.Version
		view.LatestSHA256 = latest.SHA256
		view.UpdateAvailable = hasUpdate
	}
	writeOK(w, map[string]any{"agent": view, "tasks": tasks})
}

func (a *App) updateAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var request updateAgentRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.AutoUpdate == nil {
		writeError(w, http.StatusBadRequest, "缺少 autoUpdate")
		return
	}
	agent, err := a.store.GetAgent(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	previous := agent.AutoUpdate
	if err := a.store.SetAgentAutoUpdate(id, *request.AutoUpdate); err != nil {
		writeStoreError(w, err)
		return
	}
	agent.AutoUpdate = *request.AutoUpdate
	if previous == agent.AutoUpdate {
		writeOK(w, agent)
		return
	}
	name := agentLogName(agent, id)
	if *request.AutoUpdate {
		a.recordAudit(r, service.AuditModuleAgents, "启用 Agent 自动更新", name,
			"Agent "+name+" 自动更新已启用", service.AuditResultSuccess)
	} else {
		a.recordAudit(r, service.AuditModuleAgents, "停用 Agent 自动更新", name,
			"Agent "+name+" 自动更新已停用", service.AuditResultSuccess)
	}
	writeOK(w, agent)
}

func (a *App) deleteAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	agent, _ := a.store.GetAgent(id)
	name := agentLogName(agent, id)
	if err := a.store.DeleteAgent(id); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	a.hub.Disconnect(id)
	a.recordAudit(r, service.AuditModuleAgents, "删除 Agent 主机", name,
		"Agent 主机 "+name+" 已删除", service.AuditResultSuccess)
	writeOK(w, map[string]bool{"deleted": true})
}

func (a *App) pushAgentUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	agent, _ := a.store.GetAgent(id)
	binary, _ := a.store.LatestAgentBinary(agent.Platform, agent.Arch)
	if err := a.agents.PushUpdate(ctx, id, clientIP(r), true); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	name := agentLogName(agent, id)
	target := "Agent 更新"
	versions := make([]string, 0, 1)
	if binary.Version != "" {
		versions = append(versions, binary.Version)
		target = "Agent " + binary.Version
	}
	detail := service.AgentPushAuditDetail(agent.Platform, versions,
		[]string{firstNonEmpty(agent.IP, name)}, nil, nil)
	a.recordAudit(r, service.AuditModuleAgents, "推送 Agent 二进制", target, detail, service.AuditResultSuccess)
	writeOK(w, map[string]string{"message": "更新任务已下发"})
}

func (a *App) pushAgentUpdates(w http.ResponseWriter, r *http.Request) {
	var request pushAgentUpdatesRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	platform := strings.ToLower(strings.TrimSpace(request.Platform))
	if platform == "" {
		platform = "linux"
	}
	if platform != "linux" {
		writeError(w, http.StatusBadRequest, "平台必须是 linux")
		return
	}
	arch := strings.ToLower(strings.TrimSpace(request.Arch))
	if arch != "" && arch != "amd64" && arch != "arm64" {
		writeError(w, http.StatusBadRequest, "架构必须是 amd64 或 arm64")
		return
	}
	all := true
	if request.All != nil {
		all = *request.All
	}
	filters, err := parseIPFilters(request.IPs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !all && len(filters) == 0 {
		writeError(w, http.StatusBadRequest, "请输入目标主机 IP，或选择全部主机")
		return
	}
	agents, err := a.store.ListAgents()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	results := make([]pushAgentUpdateResult, 0, len(agents))
	var mutex sync.Mutex
	var group sync.WaitGroup
	for _, agent := range agents {
		if agent.Platform != platform {
			continue
		}
		if arch != "" && agent.Arch != arch {
			continue
		}
		if !all && !matchIPFilters(agent.IP, filters) {
			continue
		}
		binary, binaryErr := a.store.LatestAgentBinary(agent.Platform, agent.Arch)
		if binaryErr != nil {
			result := pushAgentUpdateResult{
				AgentID: agent.ID, Hostname: agent.Hostname, IP: agent.IP, Arch: agent.Arch,
				AgentVersion: agent.Version, Status: "skipped", Message: "未上传匹配版本",
			}
			if !errors.Is(binaryErr, repository.ErrNotFound) {
				result.Status = "failed"
				result.Message = binaryErr.Error()
			}
			mutex.Lock()
			results = append(results, result)
			mutex.Unlock()
			continue
		}
		if agent.Status != "online" {
			mutex.Lock()
			results = append(results, pushAgentUpdateResult{
				AgentID: agent.ID, Hostname: agent.Hostname, IP: agent.IP, Arch: agent.Arch,
				AgentVersion: agent.Version, TargetVersion: binary.Version, Status: "skipped", Message: "Agent 离线",
			})
			mutex.Unlock()
			continue
		}
		group.Add(1)
		go func(target domain.Agent, targetVersion string) {
			defer group.Done()
			result := pushAgentUpdateResult{
				AgentID: target.ID, Hostname: target.Hostname, IP: target.IP, Arch: target.Arch,
				AgentVersion: target.Version, TargetVersion: targetVersion, Status: "pushed",
			}
			if updateErr := a.agents.PushUpdate(ctx, target.ID, clientIP(r), true); updateErr != nil {
				result.Status = "failed"
				result.Message = updateErr.Error()
			} else {
				result.Message = "更新任务已下发，等待 Agent 重启"
			}
			mutex.Lock()
			results = append(results, result)
			mutex.Unlock()
		}(agent, binary.Version)
	}
	group.Wait()
	sort.Slice(results, func(left, right int) bool { return results[left].AgentID < results[right].AgentID })
	pushed, skipped, failed := 0, 0, 0
	successIPs := make([]string, 0, len(results))
	failedIPs := make([]string, 0, len(results))
	skippedIPs := make([]string, 0, len(results))
	versions := make([]string, 0, 2)
	seenVersion := make(map[string]bool)
	for _, item := range results {
		if item.TargetVersion != "" && !seenVersion[item.TargetVersion] {
			seenVersion[item.TargetVersion] = true
			versions = append(versions, item.TargetVersion)
		}
		switch item.Status {
		case "pushed":
			pushed++
			successIPs = append(successIPs, firstNonEmpty(item.IP, item.Hostname))
		case "skipped":
			skipped++
			skippedIPs = append(skippedIPs, firstNonEmpty(item.IP, item.Hostname))
		default:
			failed++
			failedIPs = append(failedIPs, firstNonEmpty(item.IP, item.Hostname))
		}
	}
	target := "Agent 更新"
	if len(versions) == 1 {
		target = "Agent " + versions[0]
	}
	detail := service.AgentPushAuditDetail(platform, versions, successIPs, failedIPs, skippedIPs)
	a.recordAudit(r, service.AuditModuleAgents, "推送 Agent 二进制", target, detail, service.AuditResultSuccess)
	writeOK(w, map[string]any{
		"platform": platform,
		"arch":     arch,
		"total":    len(results),
		"pushed":   pushed,
		"skipped":  skipped,
		"failed":   failed,
		"results":  results,
	})
}

func (a *App) listAgentBinaries(w http.ResponseWriter, _ *http.Request) {
	items, err := a.store.ListAgentBinaries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, items)
}

func (a *App) uploadAgentBinary(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 128<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "解析上传内容失败或超过 128MB")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "请选择要上传的 Agent 二进制")
		return
	}
	defer file.Close()

	platform := strings.ToLower(strings.TrimSpace(r.FormValue("platform")))
	arch := strings.ToLower(strings.TrimSpace(r.FormValue("arch")))
	version := strings.TrimSpace(r.FormValue("version"))
	if platform != "linux" && platform != "windows" {
		writeError(w, http.StatusBadRequest, "平台必须是 linux 或 windows")
		return
	}

	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "读取上传内容失败或超过 128MB")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusBadRequest, "上传内容为空")
		return
	}
	arch, err = resolveUploadArch(platform, arch, data)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	fileName := strings.TrimSpace(filepath.Base(header.Filename))
	if fileName == "" || fileName == "." || fileName == ".." {
		fileName = "nacos-agent"
	}
	if match := nacosAgentVersionPattern.FindSubmatch(data); len(match) > 1 {
		version = string(match[1])
	} else if version == "" {
		if match := agentVersionPattern.FindStringSubmatch(fileName); len(match) > 1 {
			version = match[1]
		}
	}
	if version == "" {
		writeError(w, http.StatusBadRequest, "无法识别版本号，请填写版本号或使用包含版本标记的二进制")
		return
	}

	directory := filepath.Join(a.cfg.DataDir, "agents", platform+"-"+arch)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	agentBinaryUploadMu.Lock()
	defer agentBinaryUploadMu.Unlock()
	previous, previousErr := a.store.LatestAgentBinary(platform, arch)
	if previousErr != nil && !errors.Is(previousErr, repository.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, previousErr.Error())
		return
	}
	storedName := agentBinaryFileName
	destination := filepath.Join(directory, storedName)
	temp := destination + ".tmp"
	if err := os.WriteFile(temp, data, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	digest := sha256.Sum256(data)
	binary := domain.AgentBinary{
		Platform:  platform,
		Arch:      arch,
		Version:   version,
		GoVersion: readGoVersion(data),
		FileName:  storedName,
		FilePath:  destination,
		SHA256:    hex.EncodeToString(digest[:]),
		Size:      int64(len(data)),
	}
	id, err := a.store.SaveAgentBinary(binary)
	if err != nil {
		_ = os.Remove(temp)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.Rename(temp, destination); err != nil {
		if previousErr == nil {
			_, _ = a.store.SaveAgentBinary(previous)
		} else {
			_ = a.store.DeleteAgentBinary(id)
		}
		_ = os.Remove(temp)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if previousErr == nil && previous.FilePath != "" && previous.FilePath != destination {
		if err := os.Remove(previous.FilePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("remove replaced agent binary file %s: %v", previous.FilePath, err)
		}
	}
	detail := service.AgentBinaryUploadDetail(fileName, binary.Platform, binary.Arch,
		binary.GoVersion, binary.Size, binary.SHA256)
	a.recordAudit(r, service.AuditModuleAgents, "上传 Agent 二进制", "Agent "+binary.Version,
		detail, service.AuditResultSuccess)
	binary.ID = id
	writeOK(w, binary)
}

func (a *App) deleteAgentBinary(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	binary, err := a.store.GetAgentBinary(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	_ = os.Remove(binary.FilePath)
	if err := a.store.DeleteAgentBinary(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.recordAudit(r, service.AuditModuleAgents, "删除 Agent 二进制", "Agent "+binary.Version,
		"Agent 二进制文件 "+binary.FileName+" 已删除", service.AuditResultSuccess)
	writeOK(w, map[string]bool{"deleted": true})
}

func (a *App) downloadAgentBinaryPublic(w http.ResponseWriter, r *http.Request) {
	binary, err := a.resolveBinary(r.URL.Query().Get("platform"), r.URL.Query().Get("arch"), r.URL.Query().Get("version"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	a.serveBinary(w, binary)
}

func (a *App) resolveBinary(platform, arch, version string) (domain.AgentBinary, error) {
	platform = strings.ToLower(strings.TrimSpace(platform))
	arch = strings.ToLower(strings.TrimSpace(arch))
	version = strings.TrimSpace(version)
	if platform == "" {
		platform = "linux"
	}
	if arch == "" {
		arch = "amd64"
	}
	if version != "" {
		return a.store.GetAgentBinaryByVersion(platform, arch, version)
	}
	return a.store.LatestAgentBinary(platform, arch)
}

func (a *App) serveBinary(w http.ResponseWriter, binary domain.AgentBinary) {
	file, err := os.Open(binary.FilePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "二进制文件不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, binary.FileName))
	w.Header().Set("Content-Length", strconv.FormatInt(binary.Size, 10))
	w.Header().Set("X-Checksum-Sha256", binary.SHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, file)
}

type ipFilter struct {
	addr      netip.Addr
	prefix    netip.Prefix
	start     netip.Addr
	end       netip.Addr
	hasPrefix bool
	hasRange  bool
}

func parseIPFilters(raw string) ([]ipFilter, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	})
	filters := make([]ipFilter, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			prefix, err := netip.ParsePrefix(part)
			if err != nil {
				return nil, fmt.Errorf("IP 网段无效: %s", part)
			}
			filters = append(filters, ipFilter{prefix: prefix.Masked(), hasPrefix: true})
			continue
		}
		if index := strings.LastIndex(part, "-"); index > 0 {
			startText := strings.TrimSpace(part[:index])
			endText := strings.TrimSpace(part[index+1:])
			start, err := netip.ParseAddr(startText)
			if err != nil {
				return nil, fmt.Errorf("IP 范围无效: %s", part)
			}
			end, err := parseRangeEnd(startText, endText, start)
			if err != nil {
				return nil, fmt.Errorf("IP 范围无效: %s", part)
			}
			filters = append(filters, ipFilter{start: start, end: end, hasRange: true})
			continue
		}
		addr, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("IP 地址无效: %s", part)
		}
		filters = append(filters, ipFilter{addr: addr})
	}
	return filters, nil
}

func parseRangeEnd(startText, endText string, start netip.Addr) (netip.Addr, error) {
	if strings.Contains(endText, ".") {
		return netip.ParseAddr(endText)
	}
	parts := strings.Split(startText, ".")
	if len(parts) != 4 {
		return netip.Addr{}, errors.New("invalid ipv4 range")
	}
	last, err := strconv.Atoi(endText)
	if err != nil || last < 0 || last > 255 {
		return netip.Addr{}, errors.New("invalid ipv4 range end")
	}
	end, err := netip.ParseAddr(fmt.Sprintf("%s.%s.%s.%d", parts[0], parts[1], parts[2], last))
	if err != nil || end.Compare(start) < 0 {
		return netip.Addr{}, errors.New("invalid ipv4 range")
	}
	return end, nil
}

func matchIPFilters(rawIP string, filters []ipFilter) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(rawIP))
	if err != nil {
		return false
	}
	for _, filter := range filters {
		if filter.hasPrefix && filter.prefix.Contains(addr) {
			return true
		}
		if filter.hasRange && addr.Compare(filter.start) >= 0 && addr.Compare(filter.end) <= 0 {
			return true
		}
		if !filter.hasPrefix && !filter.hasRange && filter.addr == addr {
			return true
		}
	}
	return false
}

// readGoVersion 读取 Go build info 中的编译版本。
func readGoVersion(data []byte) string {
	info, err := buildinfo.Read(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(info.GoVersion)
}

// resolveUploadArch 确定归档架构：linux 以上传文件 ELF 头为准，windows 沿用显式架构。
func resolveUploadArch(platform, requested string, data []byte) (string, error) {
	if platform == "linux" {
		return validateLinuxBinary(data)
	}
	switch requested {
	case "amd64", "arm64":
		return requested, nil
	}
	return "", errors.New("架构必须是 amd64 或 arm64")
}

// validateLinuxBinary 校验 ELF 并解析 CPU 架构。
func validateLinuxBinary(data []byte) (string, error) {
	if len(data) < 20 || !bytes.Equal(data[:4], []byte{0x7f, 'E', 'L', 'F'}) {
		return "", errors.New("文件类型与平台不匹配：linux 仅接受 ELF 二进制")
	}
	switch binary.LittleEndian.Uint16(data[18:20]) {
	case 0x3e:
		return "amd64", nil
	case 0xb7:
		return "arm64", nil
	}
	return "", errors.New("不支持的 ELF 架构：仅支持 amd64 与 arm64")
}

func agentLogName(agent domain.Agent, id int64) string {
	if name := strings.TrimSpace(agent.Hostname); name != "" {
		return name
	}
	if ip := strings.TrimSpace(agent.IP); ip != "" {
		return ip
	}
	return fmt.Sprintf("#%d", id)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
