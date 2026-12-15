// nacos-switch 服务端入口：加载配置、初始化 SQLite 并启动 HTTP 服务。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"nacos-switch-backend/config"
	"nacos-switch-backend/internal/buildinfo"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
	"nacos-switch-backend/router"
)

// versionText 组装 -v/-version 输出的版本信息文本。
func versionText() string {
	return fmt.Sprintf("nacos-switch %s\ncommit: %s\nbuild: %s\ngo: %s\n", buildinfo.Version, buildinfo.Commit, buildinfo.BuildDate, runtime.Version())
}

// setUsage 输出服务端命令行帮助。
func setUsage() {
	flag.Usage = func() {
		w := flag.CommandLine.Output()
		fmt.Fprintf(w, "Usage of %s:\n", os.Args[0])
		flag.VisitAll(func(f *flag.Flag) {
			if f.Name == "version" {
				return
			}
			if f.Name == "v" {
				fmt.Fprintf(w, "  -v, -version\n    \t%s\n", f.Usage)
				return
			}
			name, usage := flag.UnquoteUsage(f)
			fmt.Fprintf(w, "  -%s %s\n    \t%s (default %q)\n", f.Name, name, usage, f.DefValue)
		})
	}
}

// @title nacos-switch API
// @version 1.0.0
// @description Nacos 实例批量上下线与 nginx 联动平台 API。控制台接口无登录，受 ACCESS_ALLOWLIST 限制；Agent 通道使用 X-Agent-Token。
// @BasePath /
// @securityDefinitions.apikey AgentToken
// @in header
// @name X-Agent-Token
func main() {
	showVersion := flag.Bool("v", false, "显示版本信息并退出")
	flag.BoolVar(showVersion, "version", false, "显示版本信息并退出")
	envPath := flag.String("env", "", ".env 配置文件路径，默认按 ./.env、backend/.env、可执行文件同目录顺序查找")
	addr := flag.String("addr", "", "监听地址，等价环境变量 ADDR")
	port := flag.String("port", "", "监听端口，未设置 -addr 时生效，等价环境变量 PORT")
	dbPath := flag.String("db", "", "SQLite 数据库路径，等价环境变量 DB_PATH")
	agentToken := flag.String("agent-token", "", "Agent 注册令牌初始值，等价环境变量 AGENT_TOKEN")
	taskTimeout := flag.Int("task-timeout", 0, "Agent 任务超时秒数，等价环境变量 TASK_TIMEOUT_SEC")
	nginxBackupKeep := flag.Int("nginx-backup-keep", 0, "失败或回滚时保留的 nginx 备份上限，等价环境变量 NGINX_BACKUP_KEEP")
	auditLogDays := flag.Int("audit-log-days", 0, "审计日志保留天数，等价环境变量 AUDIT_LOG_DAYS")
	accessAllowlist := flag.String("access-allowlist", "", "访问白名单，逗号分隔的 CIDR 或 IP，等价环境变量 ACCESS_ALLOWLIST")
	autoUpdate := flag.Bool("auto-update", false, "Agent 自动更新开关，等价环境变量 AUTO_UPDATE")
	setUsage()
	flag.Parse()

	if *showVersion {
		fmt.Print(versionText())
		return
	}

	cfg, err := config.Load(*envPath)
	if err != nil {
		log.Fatalf("load config failed: %v", err)
	}
	explicit := map[string]bool{}
	flag.Visit(func(item *flag.Flag) { explicit[item.Name] = true })
	overrides := config.Overrides{
		Addr:            *addr,
		Port:            *port,
		DBPath:          *dbPath,
		AgentToken:      *agentToken,
		TaskTimeoutSec:  *taskTimeout,
		NginxBackupKeep: *nginxBackupKeep,
		AuditLogDays:    *auditLogDays,
		AccessAllowlist: *accessAllowlist,
	}
	if explicit["auto-update"] {
		overrides.AutoUpdate = *autoUpdate
		overrides.AutoUpdateSet = true
	}
	if err := config.ApplyOverrides(&cfg, overrides); err != nil {
		log.Fatalf("load config failed: %v", err)
	}

	store, err := repository.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("init database failed: %v", err)
	}
	defer store.Close()

	credentialKey, err := store.EnsureEncryptionKey()
	if err != nil {
		log.Fatalf("init credential key failed: %v", err)
	}
	cipher, err := security.NewCipher(credentialKey)
	if err != nil {
		log.Fatalf("init credential cipher failed: %v", err)
	}
	app, err := router.New(cfg, store, cipher)
	if err != nil {
		log.Fatalf("init application failed: %v", err)
	}

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("nacos-switch started, listen=%s, db=%s", cfg.Addr, cfg.DBPath)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server exited: %v", err)
		}
	}()

	go markStaleAgents(store)
	go cleanupLoop(store, cfg.AuditLogRetentionDays)
	monitorCtx, stopMonitor := context.WithCancel(context.Background())
	go app.StartSpugMonitor(monitorCtx)

	<-stop
	log.Println("shutting down server")
	stopMonitor()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("shutdown server failed: %v", err)
	}
}

func markStaleAgents(store *repository.Store) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		cutoff := time.Now().UTC().Add(-90 * time.Second).Format(time.RFC3339)
		if err := store.MarkStaleAgents(cutoff); err != nil {
			log.Printf("refresh agent online status failed: %v", err)
		}
	}
}

func cleanupLoop(store *repository.Store, days int) {
	cleanupOnce(store, days)
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for range ticker.C {
		cleanupOnce(store, days)
	}
}

func cleanupOnce(store *repository.Store, days int) {
	if days <= 0 {
		return
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339)
	if err := store.CleanupBefore(cutoff); err != nil {
		log.Printf("cleanup historical records failed: %v", err)
	}
}
