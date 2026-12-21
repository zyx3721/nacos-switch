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

// visitorHeartbeat 更新当前访客的在线状态，并按交互标记刷新真人活跃时间。
func (a *App) visitorHeartbeat(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Path   string `json:"path"`
		Active *bool  `json:"active"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	pagePath := strings.TrimSpace(request.Path)
	if pagePath != "" && (!strings.HasPrefix(pagePath, "/") || len(pagePath) > 200) {
		pagePath = ""
	}
	a.visitors.Touch(clientIP(r), r.UserAgent(), pagePath, heartbeatActive(request.Active), time.Now())
	writeOK(w, a.visitorSnapshot(r))
}

// heartbeatActive 解析心跳交互标记，旧客户端未传时按交互处理。
func heartbeatActive(flag *bool) bool {
	if flag == nil {
		return true
	}
	return *flag
}

func (a *App) visitorSnapshot(r *http.Request) map[string]any {
	return map[string]any{
		"items":           a.visitors.Snapshot(time.Now()),
		"selfIp":          clientIP(r),
		"onlineWindowSec": int(a.visitors.Window() / time.Second),
	}
}
