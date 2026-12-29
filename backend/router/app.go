// Package router 装配 HTTP 路由与处理器。
package router

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"nacos-switch-backend/config"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
	"nacos-switch-backend/internal/service"
	"nacos-switch-backend/router/swagger"
)

// App 持有服务端全部依赖。
type App struct {
	cfg         config.Config
	store       *repository.Store
	cipher      *security.Cipher
	hub         *service.AgentHub
	events      *service.EventHub
	instances   *service.InstanceService
	agents      *service.AgentService
	operations  *service.OperationService
	spug        *service.SpugService
	spugMonitor *service.SpugMonitorService
	visitors    *service.VisitorService
}

// New 创建应用并完成设置初始化。
func New(cfg config.Config, store *repository.Store, cipher *security.Cipher) (*App, error) {
	if err := service.EnsureAgentTokens(store, cfg.AgentToken); err != nil {
		return nil, err
	}
	hub := service.NewAgentHub()
	events := service.NewEventHub()
	agents := service.NewAgentService(store, hub, cfg.AutoUpdate, cfg.TaskTimeout)
	instances := service.NewInstanceService()
	operations := service.NewOperationService(store, agents, events, cfg.NginxBackupKeep, instances, cipher)
	spug := service.NewSpugService(store, cipher)
	app := &App{
		cfg:         cfg,
		store:       store,
		cipher:      cipher,
		hub:         hub,
		events:      events,
		instances:   instances,
		agents:      agents,
		operations:  operations,
		spug:        spug,
		spugMonitor: service.NewSpugMonitorService(store, spug, operations, cipher),
		visitors:    service.NewVisitorService(time.Minute),
	}
	return app, nil
}

// StartSpugMonitor 启动 Spug 发布状态轮询。
func (a *App) StartSpugMonitor(ctx context.Context) {
	a.spugMonitor.Start(ctx)
}

// Routes 返回完整 HTTP 处理器。
func (a *App) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(a.cors)
	r.Use(a.guard)

	r.Mount("/swagger", swagger.Handler())
	r.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeOK(w, map[string]string{"status": "ok"})
	})
	r.Get("/download/nacos-agent", a.downloadAgentBinaryPublic)
	r.Get("/download/nacos-nginx-agent", a.downloadAgentBinaryPublic)

	r.Route("/api", func(r chi.Router) {
		r.Get("/dashboard", a.dashboard)
		r.Route("/environments", func(r chi.Router) {
			r.Get("/", a.listEnvironments)
			r.Post("/", a.createEnvironment)
			r.Put("/reorder", a.reorderEnvironments)
			r.Post("/test", a.testEnvironmentForm)
			r.Post("/preview-instances", a.previewEnvironmentInstances)
			r.Get("/{id}", a.getEnvironment)
			r.Put("/{id}", a.updateEnvironment)
			r.Delete("/{id}", a.deleteEnvironment)
			r.Post("/{id}/copy", a.copyEnvironment)
			r.Post("/{id}/test", a.testEnvironment)
			r.Get("/{id}/batch-plan", a.getEnvironmentBatchPlan)
			r.Post("/{id}/batch-plan/reset", a.resetEnvironmentBatchPlan)
			r.Post("/{id}/batch-plan/adjust", a.adjustEnvironmentBatchPlan)
			r.Get("/{id}/instances", a.loadInstances)
		})
		r.Route("/nginx-targets", func(r chi.Router) {
			r.Get("/", a.listNginxTargets)
			r.Post("/", a.createNginxTarget)
			r.Get("/{id}", a.getNginxTarget)
			r.Put("/{id}", a.updateNginxTarget)
			r.Delete("/{id}", a.deleteNginxTarget)
			r.Post("/{id}/probe", a.probeNginxTarget)
			r.Post("/{id}/scan", a.scanNginxTarget)
			r.Get("/{id}/changes", a.listNginxChanges)
			r.Post("/{id}/changes/sync", a.syncNginxChanges)
			r.Post("/{id}/restore", a.restoreNginx)
			r.Post("/{id}/test", a.testNginx)
			r.Post("/{id}/reload", a.reloadNginx)
		})
		r.Route("/operations", func(r chi.Router) {
			r.Post("/", a.createOperation)
			r.Get("/active", a.listActiveOperations)
			r.Get("/{id}", a.getOperation)
			r.Get("/{id}/events", a.operationEvents)
		})
		r.Route("/agents", func(r chi.Router) {
			r.Get("/", a.listAgents)
			r.Get("/binaries", a.listAgentBinaries)
			r.Post("/binaries", a.uploadAgentBinary)
			r.Delete("/binaries/{id}", a.deleteAgentBinary)
			r.Post("/push", a.pushAgentUpdates)
			r.Get("/{id}", a.getAgent)
			r.Put("/{id}", a.updateAgent)
			r.Delete("/{id}", a.deleteAgent)
			r.Post("/{id}/update", a.pushAgentUpdate)
		})
		r.Route("/agent-tokens", func(r chi.Router) {
			r.Get("/", a.listAgentTokens)
			r.Post("/", a.createAgentToken)
			r.Put("/{id}", a.updateAgentToken)
			r.Delete("/{id}", a.deleteAgentToken)
		})
		r.Get("/audit", a.listAudit)
		r.Post("/audit", a.createAudit)
		r.Post("/audit/clear", a.clearAudit)

		r.Get("/visitors", a.listVisitors)
		r.Post("/visitors/heartbeat", a.visitorHeartbeat)

		r.Route("/spug", func(r chi.Router) {
			r.Get("/config", a.getSpugConfig)
			r.Put("/config", a.saveSpugConfig)
			r.Post("/test", a.testSpugConnection)
			r.Get("/apps", a.listSpugApps)
			r.Get("/deploys", a.listSpugDeploys)
			r.Get("/hosts", a.listSpugHosts)
			r.Get("/deploy-versions", a.listSpugVersions)
			r.Post("/release/preview", a.previewSpugRelease)
			r.Post("/release", a.createSpugRelease)
			r.Get("/release/batch/{batchId}", a.getSpugReleaseBatch)
			r.Get("/release/monitors", a.listSpugReleaseMonitors)
			r.Post("/release/monitors/clear", a.clearSpugReleaseMonitors)
			r.Get("/release/{requestId}/logs", a.getSpugReleaseLogs)
			r.Post("/release/{requestId}/retry", a.retrySpugRelease)
			r.Get("/release/{requestId}", a.getSpugRelease)
		})

		r.Route("/agent", func(r chi.Router) {
			r.Post("/heartbeat", a.agentHeartbeat)
			r.Get("/ws", a.agentWebSocket)
			r.Get("/download", a.agentDownload)
			r.Post("/tasks/{key}/result", a.agentTaskResult)
		})
	})

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "接口不存在")
	})
	return r
}

func (a *App) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Agent-Id, X-Agent-Token")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// guard 对控制台请求应用 ACCESS_ALLOWLIST 白名单，Agent 通道与下载不受影响。
func (a *App) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/agent/") || strings.HasPrefix(r.URL.Path, "/download/") {
			next.ServeHTTP(w, r)
			return
		}
		if len(a.cfg.AccessAllowlist) == 0 {
			next.ServeHTTP(w, r)
			return
		}
		addr, err := netip.ParseAddr(clientIP(r))
		if err != nil {
			writeError(w, http.StatusForbidden, "来源地址不在访问白名单内")
			return
		}
		for _, prefix := range a.cfg.AccessAllowlist {
			if prefix.Contains(addr) {
				next.ServeHTTP(w, r)
				return
			}
		}
		writeError(w, http.StatusForbidden, "来源地址不在访问白名单内")
	})
}
