package router

import (
	"net/http"
	"strings"
	"time"
)

// listVisitors 返回当前在线访客。
func (a *App) listVisitors(w http.ResponseWriter, r *http.Request) {
	writeOK(w, a.visitorSnapshot(r))
}

// visitorHeartbeat 更新当前访客的在线状态与页面路径。
func (a *App) visitorHeartbeat(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Path string `json:"path"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	pagePath := strings.TrimSpace(request.Path)
	if pagePath != "" && (!strings.HasPrefix(pagePath, "/") || len(pagePath) > 200) {
		pagePath = ""
	}
	a.visitors.Touch(clientIP(r), r.UserAgent(), pagePath, time.Now())
	writeOK(w, a.visitorSnapshot(r))
}

// trackVisitors 记录控制台接口请求的访客活跃时间。
func (a *App) trackVisitors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.visitors != nil && shouldTrackVisitor(r) {
			a.visitors.Touch(clientIP(r), r.UserAgent(), "", time.Now())
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) visitorSnapshot(r *http.Request) map[string]any {
	return map[string]any{
		"items":           a.visitors.Snapshot(time.Now()),
		"selfIp":          clientIP(r),
		"onlineWindowSec": int(a.visitors.Window() / time.Second),
	}
}

func shouldTrackVisitor(r *http.Request) bool {
	path := r.URL.Path
	if r.Method == http.MethodOptions || !strings.HasPrefix(path, "/api/") {
		return false
	}
	if path == "/api/health" || path == "/api/visitors" || path == "/api/visitors/heartbeat" {
		return false
	}
	return !strings.HasPrefix(path, "/api/agent/")
}
