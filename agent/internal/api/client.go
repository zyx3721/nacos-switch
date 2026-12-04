// Package api 实现 Agent 心跳与文件下载请求。
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Client 是带超时的服务端 HTTP 客户端。
type Client struct {
	base   *url.URL
	client *http.Client
}

// New 创建客户端。
func New(serverURL string, timeout time.Duration) (*Client, error) {
	parsed, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil {
		return nil, fmt.Errorf("解析服务端地址失败: %w", err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("服务端地址必须是 http 或 https 绝对地址")
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{base: parsed, client: &http.Client{Timeout: timeout}}, nil
}

// BaseURL 返回服务端根地址。
func (c *Client) BaseURL() string {
	return strings.TrimRight(c.base.String(), "/")
}

// Heartbeat 上报主机与版本信息，返回服务端 Agent ID。
func (c *Client) Heartbeat(ctx context.Context, token string, payload map[string]any) (int64, error) {
	var response struct {
		Code int `json:"code"`
		Data struct {
			AgentID int64 `json:"agentId"`
		} `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/agent/heartbeat", token, payload, &response); err != nil {
		return 0, err
	}
	return response.Data.AgentID, nil
}

// Download 下载文件到目标路径。
func (c *Client) Download(ctx context.Context, path, token, destination string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL()+path, nil)
	if err != nil {
		return err
	}
	if token != "" {
		request.Header.Set("X-Agent-Token", token)
	}
	response, err := c.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("下载失败: HTTP %d %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	target, err := os.Create(destination)
	if err != nil {
		return err
	}
	if _, err := io.Copy(target, response.Body); err != nil {
		_ = target.Close()
		_ = os.Remove(destination)
		return err
	}
	return target.Close()
}

func (c *Client) doJSON(ctx context.Context, method, path, token string, payload any, target any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, method, c.BaseURL()+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("X-Agent-Token", token)
	}
	response, err := c.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("服务端返回 HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	if target != nil {
		if err := json.Unmarshal(body, target); err != nil {
			return fmt.Errorf("解析服务端响应失败: %w", err)
		}
	}
	return nil
}
