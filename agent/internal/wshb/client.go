// Package wshb 维护 Agent 的 WebSocket 长连接、任务回执与重连。
package wshb

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// TaskHandler 执行服务端下发的任务。
type TaskHandler func(taskType string, payload json.RawMessage) (any, error)

// Options 是 WebSocket 客户端参数。
type Options struct {
	ServerURL  string
	UUID       string
	Hostname   string
	Token      string
	Logger     *log.Logger
	Handler    TaskHandler
	OnTaskDone func(taskType string, err error)
}

// Client 是可自动重连的 Agent 长连接客户端。
type Client struct {
	options Options
}

// New 创建客户端。
func New(options Options) *Client {
	return &Client{options: options}
}

// Run 持续连接服务端，直到上下文取消。
func (c *Client) Run(ctx context.Context) {
	backoff := 2 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		started := time.Now()
		err := c.connect(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > 60*time.Second {
			backoff = 2 * time.Second
		}
		if err != nil {
			c.logf("WebSocket 断开: %v（%s 后重连）", err, backoff)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 30*time.Second {
			backoff = 30 * time.Second
		}
	}
}

type taskMessage struct {
	TaskID     string          `json:"taskId"`
	TaskType   string          `json:"taskType"`
	Payload    json.RawMessage `json:"payload"`
	TimeoutSec int             `json:"timeoutSec"`
}

func (c *Client) connect(ctx context.Context) error {
	target, err := websocketTarget(c.options.ServerURL, c.options.UUID, c.options.Hostname)
	if err != nil {
		return err
	}
	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second}
	header := http.Header{}
	header.Set("X-Agent-Token", c.options.Token)
	connection, response, err := dialer.DialContext(ctx, target, header)
	if err != nil {
		if response != nil {
			_ = response.Body.Close()
			return fmt.Errorf("连接 %s 失败（HTTP %d）: %w", target, response.StatusCode, err)
		}
		return fmt.Errorf("连接 %s 失败: %w", target, err)
	}
	defer connection.Close()
	connection.SetReadLimit(4 << 20)
	connection.SetReadDeadline(time.Now().Add(90 * time.Second))
	connection.SetPongHandler(func(string) error {
		return connection.SetReadDeadline(time.Now().Add(90 * time.Second))
	})
	c.logf("WebSocket 已连接")

	var writeMu sync.Mutex
	send := func(payload any) error {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = connection.SetWriteDeadline(time.Now().Add(15 * time.Second))
		return connection.WriteMessage(websocket.TextMessage, raw)
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				writeMu.Lock()
				_ = connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
				_ = connection.WriteMessage(websocket.PingMessage, nil)
				writeMu.Unlock()
			}
		}
	}()

	tasks := make(chan taskMessage, 8)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		for task := range tasks {
			result, taskErr := c.execute(task)
			reply := map[string]any{
				"type":   "task_result",
				"taskId": task.TaskID,
				"ok":     taskErr == nil,
				"result": result,
			}
			if taskErr != nil {
				reply["error"] = taskErr.Error()
			}
			_ = send(reply)
			if c.options.OnTaskDone != nil {
				c.options.OnTaskDone(task.TaskType, taskErr)
			}
		}
	}()
	defer func() {
		close(tasks)
		<-workerDone
	}()

	for {
		_, data, err := connection.ReadMessage()
		if err != nil {
			return err
		}
		var message struct {
			Type     string          `json:"type"`
			TaskID   string          `json:"taskId"`
			TaskType string          `json:"taskType"`
			Payload  json.RawMessage `json:"payload"`
			Timeout  int             `json:"timeoutSec"`
		}
		if err := json.Unmarshal(data, &message); err != nil {
			continue
		}
		if message.Type != "task" && message.Type != "update" {
			continue
		}
		taskType := message.TaskType
		if taskType == "" {
			taskType = message.Type
		}
		tasks <- taskMessage{TaskID: message.TaskID, TaskType: taskType, Payload: message.Payload, TimeoutSec: message.Timeout}
	}
}

func (c *Client) execute(task taskMessage) (any, error) {
	if c.options.Handler == nil {
		return nil, fmt.Errorf("Agent 未配置任务处理器")
	}
	type outcome struct {
		result any
		err    error
	}
	channel := make(chan outcome, 1)
	go func() {
		result, err := c.options.Handler(task.TaskType, task.Payload)
		channel <- outcome{result: result, err: err}
	}()
	timeout := time.Duration(task.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	select {
	case value := <-channel:
		return value.result, value.err
	case <-time.After(timeout):
		return nil, fmt.Errorf("任务执行超时")
	}
}

func (c *Client) logf(format string, args ...any) {
	if c.options.Logger != nil {
		c.options.Logger.Printf(format, args...)
	}
}

func websocketTarget(serverURL, uuid, hostname string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil {
		return "", err
	}
	switch parsed.Scheme {
	case "http":
		parsed.Scheme = "ws"
	case "https":
		parsed.Scheme = "wss"
	default:
		return "", fmt.Errorf("服务端地址协议无效")
	}
	parsed.Path = "/api/agent/ws"
	query := parsed.Query()
	query.Set("uuid", uuid)
	query.Set("hostname", hostname)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}
