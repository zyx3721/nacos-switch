// nacos-agent 是部署在 nginx 或实例服务器上的通用 Agent，支持 nginx 配置操作与实例日志检查。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"nacos-switch-agent/internal/api"
	"nacos-switch-agent/internal/config"
	"nacos-switch-agent/internal/identity"
	"nacos-switch-agent/internal/logcheck"
	"nacos-switch-agent/internal/logging"
	"nacos-switch-agent/internal/nginx"
	"nacos-switch-agent/internal/service"
	"nacos-switch-agent/internal/update"
	"nacos-switch-agent/internal/wshb"
)

func main() {
	os.Exit(run())
}

func run() int {
	configFlag := flag.String("config", "", "配置文件路径，留空按同目录、系统目录顺序查找，等价环境变量 NS_CONFIG_FILE（默认空）")
	serverFlag := flag.String("server", "", "服务端地址，等价环境变量 NS_SERVER_URL（默认空）")
	tokenFlag := flag.String("token", "", "Agent 注册令牌，等价环境变量 NS_AGENT_TOKEN（默认空）")
	hostnameFlag := flag.String("hostname", "", "上报主机名，留空使用系统主机名，等价环境变量 NS_HOSTNAME（默认空）")
	logFlag := flag.String("log", "", "日志文件路径，留空写入二进制同目录 agent.log，等价环境变量 NS_LOG_FILE（默认空）")
	logMaxMBFlag := flag.Int("log-max-mb", 0, "单个日志文件上限（MB），留空用 10，等价环境变量 NS_LOG_MAX_MB（默认 0）")
	logBackupsFlag := flag.Int("log-backups", 0, "日志保留的历史文件个数，留空用 2（即共 3 个文件），等价环境变量 NS_LOG_BACKUPS（默认 0）")
	serviceFlag := flag.Bool("service", false, "以服务方式运行，日志不写 stdout（由服务管理器传入，默认 false）")
	installFlag := flag.Bool("install", false, "安装并启动 systemd 服务（默认 false）")
	uninstallFlag := flag.Bool("uninstall", false, "停止并卸载 systemd 服务（默认 false）")
	nameFlag := flag.String("name", "", "服务名，默认 nacos-agent，等价环境变量 NS_SERVICE_NAME（默认空）")
	displayNameFlag := flag.String("displayname", "", "服务显示名，留空按服务名生成，等价环境变量 NS_DISPLAY_NAME（默认空）")
	roleFlag := flag.String("role", "", "Agent 角色：nginx 或 service，可逗号分隔或使用 JSON 数组，如 nginx,service，留空用 nginx，等价环境变量 NS_ROLE（默认空）")
	serviceLogsFlag := flag.String("service-logs", "", "服务名到日志路径的 JSON 对象，等价环境变量 NS_SERVICE_LOGS")
	versionFlag := flag.Bool("version", false, "显示版本信息并退出（默认 false）")
	versionShortFlag := flag.Bool("v", false, "显示版本信息并退出（-version 的缩写）")
	flag.Parse()

	if *versionFlag || *versionShortFlag {
		fmt.Printf("nacos-agent %s %s/%s\n", config.Version, runtime.GOOS, runtime.GOARCH)
		return 0
	}

	cfg, err := config.Load(*configFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		return 1
	}
	if err := applyOverrides(&cfg, serverFlag, tokenFlag, hostnameFlag, logFlag, logMaxMBFlag, logBackupsFlag, roleFlag, serviceLogsFlag); err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		return 1
	}
	if err := cfg.Normalize(); err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		return 1
	}
	if strings.TrimSpace(cfg.Hostname) == "" {
		if hostname, hostnameErr := os.Hostname(); hostnameErr == nil {
			cfg.Hostname = hostname
		}
	}

	serviceName := resolveServiceName(*nameFlag)
	displayName := resolveDisplayName(*displayNameFlag, serviceName)
	serviceMode := *serviceFlag || service.IsService()
	logger, closeLog, logErr := setupLogger(cfg, serviceMode)
	defer closeLog()
	if logErr != nil {
		logger.Printf("日志文件不可用，改为输出到标准输出: %v", logErr)
	}
	logger.Printf("nacos-agent-version:%s", config.Version)
	if strings.TrimSpace(cfg.Path()) != "" {
		logger.Printf("配置文件 %s", cfg.Path())
	} else {
		logger.Printf("配置文件 未找到，使用默认配置")
	}
	logger.Printf("当前角色 %s，服务日志绑定 %d 个", cfg.Roles.String(), len(cfg.ServiceLogs))

	executable, err := os.Executable()
	if err != nil {
		logger.Printf("获取可执行文件路径失败: %v", err)
		return 1
	}

	if *installFlag {
		message, installErr := service.Install(executable, absoluteConfigPath(cfg, executable), serviceName, displayName)
		if installErr != nil {
			logger.Printf("安装服务失败: %v", installErr)
			return 1
		}
		logger.Printf("%s", message)
		return 0
	}
	if *uninstallFlag {
		message, uninstallErr := service.Uninstall(serviceName)
		if uninstallErr != nil {
			logger.Printf("卸载服务失败: %v", uninstallErr)
			return 1
		}
		logger.Printf("%s", message)
		return 0
	}

	if strings.TrimSpace(cfg.ServerURL) == "" {
		logger.Printf("未配置服务端地址，请设置 serverUrl 或使用 -server")
		return 1
	}
	if strings.TrimSpace(cfg.Token) == "" {
		logger.Printf("未配置 Agent 注册令牌，请设置 token 或使用 -token")
		return 1
	}
	uuid, idErr := identity.Get(cfg.Hostname)
	if idErr != nil {
		logger.Printf("读取机器标识失败，使用备用标识: %v", idErr)
	}

	client, err := api.New(cfg.ServerURL, 30*time.Second)
	if err != nil {
		logger.Printf("创建服务端客户端失败: %v", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	engine := nginx.NewEngine()
	checker := logcheck.New(cfg.ServiceLogs)
	go heartbeatLoop(ctx, client, cfg, uuid, logger)

	ws := wshb.New(wshb.Options{
		ServerURL: cfg.ServerURL,
		UUID:      uuid,
		Hostname:  cfg.Hostname,
		Token:     cfg.Token,
		Logger:    logger,
		Handler: func(taskType string, payload json.RawMessage) (any, error) {
			return handleTask(ctx, engine, checker, client, cfg, taskType, payload)
		},
		OnTaskDone: func(taskType string, taskErr error) {
			if taskType == "update" && taskErr == nil {
				if err := update.Restart(executable, os.Args[1:]); err != nil {
					logger.Printf("重启新版本失败: %v", err)
					return
				}
				os.Exit(0)
			}
		},
	})
	go ws.Run(ctx)

	<-ctx.Done()
	logger.Printf("Agent 已停止")
	return 0
}

func applyOverrides(cfg *config.Config, server, token, hostname, logFile *string, logMaxMB, logBackups *int, role *string, serviceLogs *string) error {
	explicit := map[string]bool{}
	flag.Visit(func(item *flag.Flag) { explicit[item.Name] = true })

	if explicit["role"] {
		roles, err := config.ParseRoles(*role)
		if err != nil {
			return err
		}
		cfg.Roles = roles
	} else if value := envString("NS_ROLE"); value != "" {
		roles, err := config.ParseRoles(value)
		if err != nil {
			return err
		}
		cfg.Roles = roles
	}
	if explicit["service-logs"] {
		logs, err := config.ParseServiceLogs(*serviceLogs)
		if err != nil {
			return err
		}
		cfg.ServiceLogs = logs
	} else if value := envString("NS_SERVICE_LOGS"); value != "" {
		logs, err := config.ParseServiceLogs(value)
		if err != nil {
			return err
		}
		cfg.ServiceLogs = logs
	}
	if explicit["server"] {
		cfg.ServerURL = strings.TrimSpace(*server)
	} else if value := envString("NS_SERVER_URL"); value != "" {
		cfg.ServerURL = value
	}
	if explicit["token"] {
		cfg.Token = strings.TrimSpace(*token)
	} else if value := envString("NS_AGENT_TOKEN"); value != "" {
		cfg.Token = value
	}
	if explicit["hostname"] {
		cfg.Hostname = strings.TrimSpace(*hostname)
	} else if value := envString("NS_HOSTNAME"); value != "" {
		cfg.Hostname = value
	}
	if explicit["log"] {
		cfg.LogFile = strings.TrimSpace(*logFile)
	} else if value := envString("NS_LOG_FILE"); value != "" {
		cfg.LogFile = value
	}
	if explicit["log-max-mb"] {
		if *logMaxMB < 0 {
			return fmt.Errorf("log-max-mb 不能为负数")
		}
		if *logMaxMB > 0 {
			cfg.LogMaxMB = *logMaxMB
		}
	} else if value, ok, err := envInt("NS_LOG_MAX_MB"); err != nil {
		return err
	} else if ok {
		if value < 0 {
			return fmt.Errorf("环境变量 NS_LOG_MAX_MB 不能为负数: %d", value)
		}
		if value > 0 {
			cfg.LogMaxMB = value
		}
	}
	if explicit["log-backups"] {
		if *logBackups < 0 {
			return fmt.Errorf("log-backups 不能为负数")
		}
		cfg.LogBackups = *logBackups
	} else if value, ok, err := envInt("NS_LOG_BACKUPS"); err != nil {
		return err
	} else if ok {
		if value < 0 {
			return fmt.Errorf("环境变量 NS_LOG_BACKUPS 不能为负数: %d", value)
		}
		cfg.LogBackups = value
	}
	return nil
}

func envString(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

func flattenServiceLogs(logs map[string]string) []string {
	if len(logs) == 0 {
		return nil
	}
	services := make([]string, 0, len(logs))
	for service := range logs {
		services = append(services, service)
	}
	sort.Strings(services)
	paths := make([]string, 0, len(services))
	for _, service := range services {
		paths = append(paths, logs[service])
	}
	return paths
}

func envInt(key string) (int, bool, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return 0, false, nil
	}
	number, err := strconv.Atoi(value)
	if err != nil {
		return 0, false, fmt.Errorf("环境变量 %s 不是有效的整数: %q", key, value)
	}
	return number, true, nil
}

func resolveServiceName(value string) string {
	if name := normalizeServiceName(value); name != "" {
		return name
	}
	if name := normalizeServiceName(envString("NS_SERVICE_NAME")); name != "" {
		return name
	}
	return service.Name
}

func normalizeServiceName(value string) string {
	return strings.TrimSuffix(strings.TrimSpace(value), ".service")
}

func resolveDisplayName(value, serviceName string) string {
	if name := strings.TrimSpace(value); name != "" {
		return name
	}
	if name := envString("NS_DISPLAY_NAME"); name != "" {
		return name
	}
	return service.DisplayNameFor(serviceName)
}

func absoluteConfigPath(cfg config.Config, executable string) string {
	path := cfg.Path()
	if strings.TrimSpace(path) == "" {
		path = filepath.Join(filepath.Dir(executable), "config.json")
	}
	if absolute, err := filepath.Abs(path); err == nil {
		return absolute
	}
	return path
}

type nginxTaskPayload struct {
	ConfPath   string `json:"confPath"`
	Address    string `json:"address"`
	BackupFile string `json:"backupFile"`
	BackupKeep int    `json:"backupKeep"`
}

type logCheckPayload struct {
	Items []logcheck.Item `json:"items"`
}

func handleTask(ctx context.Context, engine *nginx.Engine, checker *logcheck.Checker, client *api.Client, cfg config.Config, taskType string, payload json.RawMessage) (any, error) {
	if taskType == "log_check" {
		if !cfg.Roles.Has("service") {
			return nil, fmt.Errorf("当前 Agent 角色不支持日志检查")
		}
		var request logCheckPayload
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &request); err != nil {
				return nil, fmt.Errorf("日志检查参数解析失败: %w", err)
			}
		}
		return map[string]any{"items": checker.Check(request.Items)}, nil
	}
	if taskType != "update" && !cfg.Roles.Has("nginx") {
		return nil, fmt.Errorf("当前 Agent 角色不支持 nginx 任务")
	}
	var request nginxTaskPayload
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &request); err != nil {
			return nil, fmt.Errorf("任务参数解析失败: %w", err)
		}
	}
	if request.BackupKeep > 0 {
		engine.BackupKeep = request.BackupKeep
	}
	switch taskType {
	case "probe":
		return engine.Probe(request.ConfPath)
	case "scan":
		return engine.Scan(request.ConfPath)
	case "disable":
		return engine.Disable(request.ConfPath, request.Address)
	case "enable":
		return engine.Enable(request.ConfPath, request.Address)
	case "list_changes":
		return engine.ListChanges(request.ConfPath)
	case "restore_backup":
		return engine.RestoreBackup(request.ConfPath, request.BackupFile)
	case "test":
		output, err := engine.Test()
		if err != nil {
			return nil, err
		}
		return map[string]string{"output": output}, nil
	case "reload":
		output, err := engine.Reload()
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(output) == "" {
			output = "success"
		}
		return map[string]string{"output": output}, nil
	case "update":
		var updatePayload update.Payload
		if err := json.Unmarshal(payload, &updatePayload); err != nil {
			return nil, fmt.Errorf("更新参数解析失败: %w", err)
		}
		executable, err := os.Executable()
		if err != nil {
			return nil, err
		}
		return update.Prepare(ctx, client, cfg.Token, executable, updatePayload)
	default:
		return nil, fmt.Errorf("不支持的任务类型: %s", taskType)
	}
}

func heartbeatLoop(ctx context.Context, client *api.Client, cfg config.Config, uuid string, logger *log.Logger) {
	interval := time.Duration(cfg.HeartbeatSec) * time.Second
	if interval <= 0 {
		interval = 30 * time.Second
	}
	send := func() {
		heartbeatCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		_, err := client.Heartbeat(heartbeatCtx, cfg.Token, map[string]any{
			"uuid":        uuid,
			"version":     config.Version,
			"hostname":    cfg.Hostname,
			"platform":    runtime.GOOS,
			"arch":        runtime.GOARCH,
			"role":        cfg.Roles.Primary(),
			"roles":       cfg.Roles,
			"serviceLogs": cfg.ServiceLogs,
			"logPaths":    flattenServiceLogs(cfg.ServiceLogs),
			"ips":         localIPs(),
		})
		if err != nil {
			logger.Printf("心跳失败: %v", err)
		}
	}
	send()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			send()
		}
	}
}

func localIPs() []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	result := make([]string, 0)
	seen := make(map[string]bool)
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			var ip net.IP
			switch value := address.(type) {
			case *net.IPNet:
				ip = value.IP
			case *net.IPAddr:
				ip = value.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			text := ip.String()
			if seen[text] {
				continue
			}
			seen[text] = true
			result = append(result, text)
			if len(result) >= 16 {
				return result
			}
		}
	}
	return result
}

func setupLogger(cfg config.Config, serviceMode bool) (*log.Logger, func(), error) {
	var writer io.Writer = os.Stdout
	closeFunc := func() {}
	var logErr error
	logFile := strings.TrimSpace(cfg.LogFile)
	if logFile == "" {
		if executable, err := os.Executable(); err == nil {
			logFile = filepath.Join(filepath.Dir(executable), "agent.log")
		}
	}
	if logFile != "" {
		rotating, err := logging.New(logFile, cfg.LogMaxMB, cfg.LogBackups)
		if err != nil {
			logErr = err
		} else {
			closeFunc = func() { _ = rotating.Close() }
			if serviceMode {
				writer = rotating
			} else {
				writer = io.MultiWriter(os.Stdout, rotating)
			}
		}
	}
	if serviceMode && writer == os.Stdout {
		writer = io.Discard
	}
	return log.New(writer, "", log.LstdFlags|log.Lmicroseconds), closeFunc, logErr
}
