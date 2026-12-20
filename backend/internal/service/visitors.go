package service

import (
	"sort"
	"strings"
	"sync"
	"time"
)

// Visitor 描述一个在线访客的最近活动。
type Visitor struct {
	IP        string    `json:"ip"`
	UserAgent string    `json:"userAgent"`
	LastPath  string    `json:"lastPath"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
	Requests  int       `json:"requests"`
}

// VisitorService 在内存中维护控制台访客的在线状态。
type VisitorService struct {
	mu       sync.Mutex
	window   time.Duration
	visitors map[string]*Visitor
}

// NewVisitorService 创建访客服务，window 为在线判定窗口。
func NewVisitorService(window time.Duration) *VisitorService {
	if window <= 0 {
		window = time.Minute
	}
	return &VisitorService{window: window, visitors: make(map[string]*Visitor)}
}

// Window 返回在线判定窗口。
func (s *VisitorService) Window() time.Duration {
	return s.window
}

// Touch 记录一次访客活动，pagePath 非空时同时更新最近访问页面。
func (s *VisitorService) Touch(ip, userAgent, pagePath string, now time.Time) {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return
	}
	userAgent = strings.TrimSpace(userAgent)
	pagePath = strings.TrimSpace(pagePath)

	s.mu.Lock()
	defer s.mu.Unlock()
	visitor, ok := s.visitors[ip]
	if !ok {
		visitor = &Visitor{IP: ip, FirstSeen: now}
		s.visitors[ip] = visitor
	}
	visitor.LastSeen = now
	visitor.Requests++
	if userAgent != "" {
		visitor.UserAgent = userAgent
	}
	if pagePath != "" {
		visitor.LastPath = pagePath
	}
}

// Snapshot 返回在线访客快照，清理过期记录并按最近活跃倒序排列。
func (s *VisitorService) Snapshot(now time.Time) []Visitor {
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := now.Add(-s.window)
	items := make([]Visitor, 0, len(s.visitors))
	for ip, visitor := range s.visitors {
		if visitor.LastSeen.Before(cutoff) {
			delete(s.visitors, ip)
			continue
		}
		items = append(items, *visitor)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].LastSeen.Equal(items[j].LastSeen) {
			return items[i].IP < items[j].IP
		}
		return items[i].LastSeen.After(items[j].LastSeen)
	})
	return items
}
