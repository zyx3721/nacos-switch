// Package service 承载服务端业务编排。
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// ErrAgentOffline 表示目标 Agent 没有可用的 WebSocket 连接。
var ErrAgentOffline = errors.New("Agent 不在线")

// AgentHub 维护 Agent WebSocket 连接与任务请求响应。
type AgentHub struct {
	mu      sync.RWMutex
	conns   map[int64]*agentConn
	waiters map[string]chan taskReply
}

type agentConn struct {
	conn *websocket.Conn
	send chan []byte
	done chan struct{}
	once sync.Once
}

func (c *agentConn) close() {
	c.once.Do(func() { close(c.done) })
}

type taskReply struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  string          `json:"error"`
}

// NewAgentHub 创建 Agent 连接中心。
func NewAgentHub() *AgentHub {
	return &AgentHub{
		conns:   make(map[int64]*agentConn),
		waiters: make(map[string]chan taskReply),
	}
}

// ServeWS 接管一条已认证的 Agent 长连接，直到断开。
func (h *AgentHub) ServeWS(agentID int64, conn *websocket.Conn) {
	client := &agentConn{conn: conn, send: make(chan []byte, 32), done: make(chan struct{})}
	h.mu.Lock()
	if existing := h.conns[agentID]; existing != nil {
		log.Printf("agent %d reconnected, closing previous websocket connection", agentID)
		existing.close()
		_ = existing.conn.Close()
	}
	h.conns[agentID] = client
	h.mu.Unlock()

	go client.writeLoop()
	defer h.remove(agentID, client)

	conn.SetReadLimit(4 << 20)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		h.handleMessage(data)
	}
}

// Deliver 用于 HTTP 兜底回执，把结果投递给等待中的调用方。
func (h *AgentHub) Deliver(taskKey string, ok bool, result json.RawMessage, message string) {
	h.mu.RLock()
	waiter := h.waiters[taskKey]
	h.mu.RUnlock()
	if waiter == nil {
		return
	}
	select {
	case waiter <- taskReply{OK: ok, Result: result, Error: message}:
	default:
	}
}

// Online 判断 Agent 是否存在活动连接。
func (h *AgentHub) Online(agentID int64) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.conns[agentID] != nil
}

// Disconnect 关闭指定 Agent 的长连接，触发其重新注册并绑定新的 Agent ID。
func (h *AgentHub) Disconnect(agentID int64) {
	h.mu.Lock()
	client := h.conns[agentID]
	h.mu.Unlock()
	if client == nil {
		return
	}
	h.remove(agentID, client)
}

// Call 下发任务并等待 Agent 回执。
func (h *AgentHub) Call(ctx context.Context, agentID int64, taskKey, taskType string, payload any, timeout time.Duration) (json.RawMessage, error) {
	h.mu.RLock()
	client := h.conns[agentID]
	h.mu.RUnlock()
	if client == nil {
		return nil, ErrAgentOffline
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	waiter := make(chan taskReply, 1)
	h.mu.Lock()
	h.waiters[taskKey] = waiter
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.waiters, taskKey)
		h.mu.Unlock()
	}()

	message := map[string]any{
		"type":       "task",
		"taskId":     taskKey,
		"taskType":   taskType,
		"payload":    payload,
		"timeoutSec": int(timeout.Seconds()),
	}
	raw, err := json.Marshal(message)
	if err != nil {
		return nil, err
	}

	select {
	case client.send <- raw:
	case <-client.done:
		return nil, ErrAgentOffline
	case <-time.After(5 * time.Second):
		return nil, errors.New("发送任务超时")
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case reply := <-waiter:
		if !reply.OK {
			if reply.Error == "" {
				reply.Error = "Agent 任务执行失败"
			}
			return nil, errors.New(reply.Error)
		}
		return reply.Result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, fmt.Errorf("等待 Agent 回执超时（%s）", timeout)
	}
}

func (c *agentConn) writeLoop() {
	for {
		select {
		case message := <-c.send:
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-c.done:
			return
		}
	}
}

func (h *AgentHub) remove(agentID int64, client *agentConn) {
	h.mu.Lock()
	if h.conns[agentID] == client {
		delete(h.conns, agentID)
	}
	h.mu.Unlock()
	client.close()
	_ = client.conn.Close()
}

func (h *AgentHub) handleMessage(data []byte) {
	var message struct {
		Type   string          `json:"type"`
		TaskID string          `json:"taskId"`
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	if err := json.Unmarshal(data, &message); err != nil {
		return
	}
	if message.Type != "task_result" && message.Type != "update_result" {
		return
	}
	h.mu.RLock()
	waiter := h.waiters[message.TaskID]
	h.mu.RUnlock()
	if waiter == nil {
		return
	}
	select {
	case waiter <- taskReply{OK: message.OK, Result: message.Result, Error: message.Error}:
	default:
	}
}
