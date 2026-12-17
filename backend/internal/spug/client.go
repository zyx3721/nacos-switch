package spug

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HTTPError 表示 Spug 返回的非 2xx 响应。
type HTTPError struct {
	Status  int
	Message string
}

func (e *HTTPError) Error() string {
	if strings.TrimSpace(e.Message) == "" {
		return fmt.Sprintf("Spug 返回 HTTP %d", e.Status)
	}
	return fmt.Sprintf("Spug 返回 HTTP %d: %s", e.Status, e.Message)
}

// DefaultRequestTimeoutSeconds 是单次 Spug HTTP 请求的默认超时秒数；版本列表需实时执行 git 操作，首次加载可能较慢。
const DefaultRequestTimeoutSeconds = 60

// Client 绑定一个 Spug 连接配置，缓存登录 Token 与版本能力。
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex

	token    string
	endpoint string
	version  string
	caps     Capabilities
	detected bool
}

// NewClient 创建 Spug 客户端。
func NewClient(cfg Config) *Client {
	cfg = NormalizeConfig(cfg)
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: time.Duration(cfg.TimeoutSec) * time.Second},
	}
}

// RequestTimeoutSeconds 返回当前客户端使用的单次请求超时秒数。
func (c *Client) RequestTimeoutSeconds() int {
	return c.cfg.TimeoutSec
}

// VersionInfo 返回当前探测到的版本与能力。
func (c *Client) VersionInfo() VersionInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return VersionInfo{Family: c.version, Endpoint: c.endpoint, Capabilities: c.caps}
}

// Ping 登录并探测发布申请端点，缓存版本与能力。
func (c *Client) Ping(ctx context.Context) (VersionInfo, error) {
	if err := c.ensureToken(ctx); err != nil {
		return VersionInfo{}, err
	}
	endpoint := "/api/deploy/request/"
	raw, err := c.do(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		var httpErr *HTTPError
		if errors.As(err, &httpErr) && httpErr.Status == http.StatusNotFound {
			endpoint = "/api/app/release/"
			raw, err = c.do(ctx, http.MethodGet, endpoint, nil)
		}
	}
	if err != nil {
		return VersionInfo{}, err
	}
	detected, known := detectFamily(raw, endpoint)
	family := c.cfg.Version
	if family != "3.x" && family != "4.x" {
		family = "3.x"
		if known {
			family = detected
		}
	} else if known && detected != family {
		return VersionInfo{}, fmt.Errorf("Spug 实际为 %s，与版本策略 %s 不一致", detected, family)
	}
	c.mu.Lock()
	c.endpoint = endpoint
	c.version = family
	c.caps = capabilitiesFor(family)
	c.detected = true
	c.mu.Unlock()
	return VersionInfo{Family: family, Endpoint: endpoint, Capabilities: c.caps}, nil
}

// ListApps 返回当前账号可见的 Spug 应用。
func (c *Client) ListApps(ctx context.Context) ([]App, error) {
	if err := c.ensureReady(ctx); err != nil {
		return nil, err
	}
	raw, err := c.do(ctx, http.MethodGet, "/api/app/", nil)
	if err != nil {
		return nil, err
	}
	var result []App
	if err := decodeData(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// ListEnvironments 返回 Spug 发布环境。
func (c *Client) ListEnvironments(ctx context.Context) ([]Environment, error) {
	if err := c.ensureReady(ctx); err != nil {
		return nil, err
	}
	raw, err := c.do(ctx, http.MethodGet, "/api/config/environment/", nil)
	if err != nil {
		return nil, err
	}
	var result []Environment
	if err := decodeData(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// ListDeploys 返回指定应用的发布配置。
func (c *Client) ListDeploys(ctx context.Context, appID int64) ([]Deploy, error) {
	if err := c.ensureReady(ctx); err != nil {
		return nil, err
	}
	path := "/api/app/deploy/"
	if appID > 0 {
		path += "?app_id=" + strconv.FormatInt(appID, 10)
	}
	raw, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	var result []Deploy
	if err := decodeData(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// ListHosts 返回当前账号可见的 Spug 主机。
func (c *Client) ListHosts(ctx context.Context) ([]Host, error) {
	if err := c.ensureReady(ctx); err != nil {
		return nil, err
	}
	raw, err := c.do(ctx, http.MethodGet, "/api/host/", nil)
	if err != nil {
		return nil, err
	}
	var result []Host
	if err := decodeData(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// ListVersions 返回常规发布配置的分支与标签。
func (c *Client) ListVersions(ctx context.Context, deployID int64) (Versions, error) {
	if err := c.ensureReady(ctx); err != nil {
		return Versions{}, err
	}
	path := fmt.Sprintf("/api/app/deploy/%d/versions/", deployID)
	raw, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return Versions{}, err
	}
	var result Versions
	if err := decodeData(raw, &result); err != nil {
		return Versions{}, err
	}
	return result, nil
}

// ListRequests 返回当前账号可见的发布申请。
func (c *Client) ListRequests(ctx context.Context) ([]Request, error) {
	if err := c.ensureReady(ctx); err != nil {
		return nil, err
	}
	raw, err := c.do(ctx, http.MethodGet, c.endpointPath(), nil)
	if err != nil {
		return nil, err
	}
	var result []Request
	if err := decodeData(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// CreateRequest 创建发布申请并返回从列表确认到的申请单号。
func (c *Client) CreateRequest(ctx context.Context, input CreateRequestInput) (int64, error) {
	if err := c.ensureReady(ctx); err != nil {
		return 0, err
	}
	if input.DeployID <= 0 {
		return 0, errors.New("Spug 发布配置不能为空")
	}
	if strings.TrimSpace(input.Name) == "" {
		return 0, errors.New("发布申请标题不能为空")
	}
	if len(input.HostIDs) == 0 {
		return 0, errors.New("发布申请目标主机不能为空")
	}
	body := map[string]any{
		"deploy_id": input.DeployID,
		"name":      strings.TrimSpace(input.Name),
		"host_ids":  input.HostIDs,
	}
	if strings.TrimSpace(input.Desc) != "" {
		body["desc"] = strings.TrimSpace(input.Desc)
	}
	path := c.endpointPath() + "ext2/"
	if input.Kind == "regular" {
		extra, err := regularExtra(input)
		if err != nil {
			return 0, err
		}
		body["extra"] = extra
		path = c.endpointPath() + "ext1/"
	} else if len(input.Extra) > 0 {
		body["extra"] = input.Extra
	}
	if input.Kind != "regular" && strings.TrimSpace(input.Version) != "" {
		body["version"] = strings.TrimSpace(input.Version)
	}
	if _, err := c.do(ctx, http.MethodPost, path, body); err != nil {
		return 0, err
	}
	requests, err := c.ListRequests(ctx)
	if err != nil {
		return 0, nil
	}
	var found int64
	for _, item := range requests {
		if item.DeployID == input.DeployID && item.Name == strings.TrimSpace(input.Name) && item.ID > found {
			found = item.ID
		}
	}
	return found, nil
}

// ApproveRequest 审核发布申请。
func (c *Client) ApproveRequest(ctx context.Context, requestID int64, pass bool, reason string) error {
	if err := c.ensureReady(ctx); err != nil {
		return err
	}
	body := map[string]any{"is_pass": pass}
	if strings.TrimSpace(reason) != "" {
		body["reason"] = strings.TrimSpace(reason)
	}
	_, err := c.do(ctx, http.MethodPatch, c.requestPath(requestID), body)
	return err
}

// ExecuteRequest 执行发布申请。
func (c *Client) ExecuteRequest(ctx context.Context, requestID int64, mode string) error {
	if err := c.ensureReady(ctx); err != nil {
		return err
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "all"
	}
	if mode != "all" && mode != "fail" && mode != "gray" {
		return fmt.Errorf("不支持的发布模式 %s", mode)
	}
	if mode == "gray" && !c.capabilities().SupportsGray {
		return errors.New("当前 Spug 版本不支持灰度发布")
	}
	_, err := c.do(ctx, http.MethodPost, c.requestPath(requestID), map[string]any{"mode": mode})
	return err
}

// GetRequest 返回发布申请状态。
func (c *Client) GetRequest(ctx context.Context, requestID int64) (Request, error) {
	if err := c.ensureReady(ctx); err != nil {
		return Request{}, err
	}
	raw, err := c.do(ctx, http.MethodGet, c.requestPath(requestID), nil)
	if err != nil {
		return Request{}, err
	}
	var result Request
	if err := decodeData(raw, &result); err != nil {
		return Request{}, err
	}
	return result, nil
}

func (c *Client) ensureReady(ctx context.Context) error {
	c.mu.Lock()
	detected := c.detected
	c.mu.Unlock()
	if detected {
		return nil
	}
	_, err := c.Ping(ctx)
	return err
}

func (c *Client) ensureToken(ctx context.Context) error {
	c.mu.Lock()
	token := c.token
	c.mu.Unlock()
	if token != "" {
		return nil
	}
	return c.login(ctx)
}

func (c *Client) login(ctx context.Context) error {
	if strings.TrimSpace(c.cfg.Username) == "" || c.cfg.Password == "" {
		return errors.New("Spug 用户名和密码不能为空")
	}
	body := map[string]string{
		"username": c.cfg.Username,
		"password": c.cfg.Password,
		"type":     "default",
	}
	raw, status, err := c.send(ctx, http.MethodPost, "/api/account/login/", body, "")
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return &HTTPError{Status: status, Message: envelopeMessage(raw)}
	}
	data, err := decodeEnvelope(raw)
	if err != nil {
		return err
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		RequiredMFA bool   `json:"required_mfa"`
	}
	if err := decodeData(data, &payload); err != nil {
		return err
	}
	if payload.RequiredMFA {
		return errors.New("Spug 启用了登录双重认证，请改用 Token 模式")
	}
	if strings.TrimSpace(payload.AccessToken) == "" {
		return errors.New("Spug 登录未返回 access_token")
	}
	c.mu.Lock()
	c.token = payload.AccessToken
	c.mu.Unlock()
	return nil
}

func (c *Client) do(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	if err := c.ensureToken(ctx); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		c.mu.Lock()
		token := c.token
		c.mu.Unlock()
		raw, status, err := c.send(ctx, method, path, body, token)
		if err != nil {
			return nil, err
		}
		if status == http.StatusUnauthorized && attempt == 0 {
			c.mu.Lock()
			c.token = ""
			c.mu.Unlock()
			if err := c.login(ctx); err != nil {
				return nil, err
			}
			continue
		}
		if status < 200 || status >= 300 {
			return nil, &HTTPError{Status: status, Message: envelopeMessage(raw)}
		}
		return decodeEnvelope(raw)
	}
	return nil, errors.New("Spug 认证失败")
}

func (c *Client) send(ctx context.Context, method, path string, body any, token string) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, reader)
	if err != nil {
		return nil, 0, err
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("X-Token", token)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, 0, fmt.Errorf("请求 Spug 失败: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 32<<20))
	if err != nil {
		return nil, response.StatusCode, err
	}
	return raw, response.StatusCode, nil
}

func (c *Client) endpointPath() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.endpoint == "" {
		return "/api/deploy/request/"
	}
	return c.endpoint
}

func (c *Client) capabilities() Capabilities {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.caps
}

func (c *Client) requestPath(requestID int64) string {
	return c.endpointPath() + strconv.FormatInt(requestID, 10) + "/"
}

func regularExtra(input CreateRequestInput) ([]any, error) {
	if strings.TrimSpace(input.Tag) != "" {
		return []any{"tag", strings.TrimSpace(input.Tag)}, nil
	}
	if strings.TrimSpace(input.Branch) != "" {
		if strings.TrimSpace(input.Commit) == "" {
			return nil, errors.New("常规发布必须选择提交记录")
		}
		return []any{"branch", strings.TrimSpace(input.Branch), strings.TrimSpace(input.Commit)}, nil
	}
	if input.RepositoryID > 0 {
		return []any{"repository", input.RepositoryID}, nil
	}
	return nil, errors.New("常规发布必须选择分支、标签或构建版本")
}

type envelope struct {
	Error json.RawMessage `json:"error"`
	Data  json.RawMessage `json:"data"`
}

func decodeEnvelope(raw []byte) (json.RawMessage, error) {
	var payload envelope
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("解析 Spug 响应失败: %w", err)
	}
	if message := rawMessageString(payload.Error); message != "" {
		return nil, errors.New(message)
	}
	return payload.Data, nil
}

func envelopeMessage(raw []byte) string {
	var payload envelope
	if err := json.Unmarshal(raw, &payload); err == nil {
		if message := rawMessageString(payload.Error); message != "" {
			return message
		}
	}
	text := strings.TrimSpace(string(raw))
	if len(text) > 200 {
		text = text[:200]
	}
	return text
}

func rawMessageString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return ""
	}
	return strings.TrimSpace(text)
}

func decodeData(raw json.RawMessage, target any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, target)
}

func detectFamily(raw json.RawMessage, endpoint string) (string, bool) {
	if endpoint == "/api/app/release/" {
		return "3.x", true
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || len(items) == 0 {
		return "", false
	}
	for _, item := range items {
		if _, ok := item["deploy_status"]; ok {
			return "4.x", true
		}
	}
	return "3.x", true
}
