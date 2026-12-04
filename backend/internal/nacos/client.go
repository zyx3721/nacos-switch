// Package nacos 封装 Nacos 1.x / 2.x / 3.x 的服务、实例与上下线接口差异。
package nacos

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"nacos-switch-backend/internal/domain"
)

const pageSize = 500

// Service 是服务列表中的一项。
type Service struct {
	Name    string `json:"name"`
	Group   string `json:"group"`
	IPCount int    `json:"ipCount"`
}

// Instance 是跨服务的实例视图。
type Instance struct {
	ServiceName string            `json:"serviceName"`
	Cluster     string            `json:"cluster"`
	IP          string            `json:"ip"`
	Port        int               `json:"port"`
	Weight      float64           `json:"weight"`
	App         string            `json:"app"`
	Metadata    map[string]string `json:"metadata"`
	Enabled     bool              `json:"enabled"`
	Healthy     bool              `json:"healthy"`
	Ephemeral   bool              `json:"ephemeral"`
}

// Client 绑定一个环境配置，内部缓存登录 Token。
type Client struct {
	env    domain.Environment
	http   *http.Client
	mu     sync.Mutex
	token  string
	loaded bool
}

// New 创建 Nacos 客户端。
func New(env domain.Environment, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		env:   env,
		http:  &http.Client{Timeout: timeout},
		token: env.AccessToken,
	}
}

// Probe 登录并拉取一页服务列表，用于连通性测试。
func (c *Client) Probe(ctx context.Context) (string, error) {
	if strings.TrimSpace(c.env.Username) != "" && strings.TrimSpace(c.env.Password) != "" {
		if err := c.Login(ctx); err != nil {
			return "", err
		}
	}
	path := "/nacos/v1/ns/catalog/services"
	if c.isV3() {
		path = "/nacos/v3/admin/ns/service/list"
	}
	query := url.Values{}
	query.Set("namespaceId", c.namespace())
	query.Set("pageNo", "1")
	query.Set("pageSize", "1")
	status, body, err := c.do(ctx, http.MethodGet, path, query, nil)
	if err != nil {
		return "", err
	}
	if err := c.checkResponse(status, body, "连通性测试"); err != nil {
		return "", err
	}
	total := 0
	if c.isV3() {
		var response struct {
			Data struct {
				TotalCount int `json:"totalCount"`
			} `json:"data"`
		}
		_ = json.Unmarshal(body, &response)
		total = response.Data.TotalCount
	} else {
		var response struct {
			Count int `json:"count"`
		}
		_ = json.Unmarshal(body, &response)
		total = response.Count
	}
	return fmt.Sprintf("连接成功，版本 %s，服务数 %d", c.env.Version, total), nil
}

// Login 使用账号密码登录并缓存 accessToken。
func (c *Client) Login(ctx context.Context) error {
	path := "/nacos/v1/auth/login"
	if c.isV3() {
		path = "/nacos/v3/auth/user/login"
	}
	form := url.Values{}
	form.Set("username", c.env.Username)
	form.Set("password", c.env.Password)
	status, body, err := c.raw(ctx, http.MethodPost, path, nil, form)
	if err != nil {
		return fmt.Errorf("登录 Nacos 失败: %w", err)
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("登录 Nacos 失败: HTTP %d %s", status, truncate(body))
	}
	var response struct {
		AccessToken string `json:"accessToken"`
		Token       string `json:"token"`
		Data        struct {
			AccessToken string `json:"accessToken"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("解析登录响应失败: %w", err)
	}
	token := response.AccessToken
	if token == "" {
		token = response.Data.AccessToken
	}
	if token == "" {
		token = response.Token
	}
	if token == "" {
		return fmt.Errorf("登录响应缺少 accessToken: %s", truncate(body))
	}
	c.mu.Lock()
	c.token = token
	c.loaded = true
	c.mu.Unlock()
	return nil
}

// ListServices 拉取指定分组下的全部服务。
func (c *Client) ListServices(ctx context.Context) ([]Service, error) {
	path := "/nacos/v1/ns/catalog/services"
	if c.isV3() {
		path = "/nacos/v3/admin/ns/service/list"
	}
	result := make([]Service, 0)
	pageNo := 1
	accumulated := 0
	for pageNo <= 50 {
		query := url.Values{}
		query.Set("namespaceId", c.namespace())
		query.Set("pageNo", strconv.Itoa(pageNo))
		query.Set("pageSize", strconv.Itoa(pageSize))
		status, body, err := c.do(ctx, http.MethodGet, path, query, nil)
		if err != nil {
			return nil, err
		}
		if err := c.checkResponse(status, body, "查询服务列表"); err != nil {
			return nil, err
		}
		items, total, err := parseServicePage(body, c.isV3())
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.Name == "" || item.Group != c.env.Group {
				continue
			}
			result = append(result, item)
		}
		accumulated += len(items)
		if len(items) < pageSize {
			break
		}
		if total > 0 && accumulated >= total {
			break
		}
		pageNo++
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

// ListInstances 拉取单个服务下的全部实例。
func (c *Client) ListInstances(ctx context.Context, serviceName string) ([]Instance, error) {
	if c.isV3() {
		return c.listInstancesV3(ctx, serviceName)
	}
	result := make([]Instance, 0)
	pageNo := 1
	accumulated := 0
	for pageNo <= 50 {
		query := url.Values{}
		query.Set("clusterName", c.env.Cluster)
		query.Set("namespaceId", c.namespace())
		query.Set("groupName", c.env.Group)
		query.Set("serviceName", serviceName)
		query.Set("pageNo", strconv.Itoa(pageNo))
		query.Set("pageSize", strconv.Itoa(pageSize))
		status, body, err := c.do(ctx, http.MethodGet, "/nacos/v1/ns/catalog/instances", query, nil)
		if err != nil {
			return nil, err
		}
		if status == http.StatusNotFound && strings.Contains(string(body), "cluster "+c.env.Cluster+" is not found") {
			return []Instance{}, nil
		}
		if err := c.checkResponse(status, body, "查询实例列表"); err != nil {
			return nil, err
		}
		items, total, err := parseInstancePage(body)
		if err != nil {
			return nil, err
		}
		for index := range items {
			items[index].ServiceName = serviceName
		}
		result = append(result, items...)
		accumulated += len(items)
		if len(items) < pageSize {
			break
		}
		if total > 0 && accumulated >= total {
			break
		}
		pageNo++
	}
	return result, nil
}

// Toggle 上线或下线实例，并按版本回传原有属性。
func (c *Client) Toggle(ctx context.Context, instance Instance, enabled bool) error {
	path := "/nacos/v1/ns/instance"
	form := url.Values{}
	form.Set("namespaceId", c.namespace())
	form.Set("groupName", c.env.Group)
	form.Set("serviceName", instance.ServiceName)
	form.Set("ip", instance.IP)
	form.Set("port", strconv.Itoa(instance.Port))
	form.Set("clusterName", instance.Cluster)
	form.Set("enabled", strconv.FormatBool(enabled))
	form.Set("weight", strconv.FormatFloat(instance.Weight, 'f', -1, 64))

	switch c.version() {
	case "v1":
		form.Set("app", instance.App)
		form.Set("healthy", strconv.FormatBool(instance.Healthy))
		form.Set("ephemeral", strconv.FormatBool(instance.Ephemeral))
		form.Set("metadata", marshalMetadata(instance.Metadata))
	case "v2":
		path = "/nacos/v2/ns/instance"
		form.Set("healthy", strconv.FormatBool(instance.Healthy))
		form.Set("ephemeral", strconv.FormatBool(instance.Ephemeral))
		form.Set("metadata", marshalMetadata(instance.Metadata))
	case "v3":
		path = "/nacos/v3/admin/ns/instance/partial"
	}

	status, body, err := c.do(ctx, http.MethodPut, path, nil, form)
	if err != nil {
		return err
	}
	return c.checkResponse(status, body, "实例上下线")
}

func (c *Client) listInstancesV3(ctx context.Context, serviceName string) ([]Instance, error) {
	query := url.Values{}
	query.Set("namespaceId", c.namespace())
	query.Set("groupName", c.env.Group)
	query.Set("serviceName", serviceName)
	query.Set("clusterName", c.env.Cluster)
	query.Set("healthyOnly", "false")
	status, body, err := c.do(ctx, http.MethodGet, "/nacos/v3/admin/ns/instance/list", query, nil)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound && strings.Contains(string(body), "cluster "+c.env.Cluster+" is not found") {
		return []Instance{}, nil
	}
	if err := c.checkResponse(status, body, "查询实例列表"); err != nil {
		return nil, err
	}
	var response struct {
		Data []struct {
			IP          string            `json:"ip"`
			Port        int               `json:"port"`
			ClusterName string            `json:"clusterName"`
			Weight      *float64          `json:"weight"`
			Metadata    map[string]string `json:"metadata"`
			Enabled     *bool             `json:"enabled"`
			Healthy     *bool             `json:"healthy"`
			Ephemeral   *bool             `json:"ephemeral"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("解析实例列表失败: %w", err)
	}
	result := make([]Instance, 0, len(response.Data))
	for _, item := range response.Data {
		instance := Instance{
			ServiceName: serviceName,
			Cluster:     item.ClusterName,
			IP:          item.IP,
			Port:        item.Port,
			Weight:      1,
			Metadata:    item.Metadata,
			Enabled:     true,
			Healthy:     false,
			Ephemeral:   false,
		}
		if instance.Cluster == "" {
			instance.Cluster = "DEFAULT"
		}
		if item.Weight != nil {
			instance.Weight = *item.Weight
		}
		if item.Enabled != nil {
			instance.Enabled = *item.Enabled
		}
		if item.Healthy != nil {
			instance.Healthy = *item.Healthy
		}
		if item.Ephemeral != nil {
			instance.Ephemeral = *item.Ephemeral
		}
		if instance.Metadata == nil {
			instance.Metadata = map[string]string{}
		}
		result = append(result, instance)
	}
	return result, nil
}

func (c *Client) do(ctx context.Context, method, path string, query, form url.Values) (int, []byte, error) {
	if err := c.ensureToken(ctx); err != nil {
		return 0, nil, err
	}
	status, body, err := c.withToken(ctx, method, path, query, form)
	if err != nil {
		return status, body, err
	}
	if status == http.StatusForbidden && strings.TrimSpace(c.env.Username) != "" && strings.TrimSpace(c.env.Password) != "" {
		if err := c.Login(ctx); err != nil {
			return status, body, err
		}
		return c.withToken(ctx, method, path, query, form)
	}
	return status, body, nil
}

func (c *Client) ensureToken(ctx context.Context) error {
	c.mu.Lock()
	hasToken := c.token != ""
	alreadyLoaded := c.loaded
	c.mu.Unlock()
	if hasToken || alreadyLoaded {
		return nil
	}
	if strings.TrimSpace(c.env.Username) == "" || strings.TrimSpace(c.env.Password) == "" {
		return nil
	}
	return c.Login(ctx)
}

func (c *Client) withToken(ctx context.Context, method, path string, query, form url.Values) (int, []byte, error) {
	c.mu.Lock()
	token := c.token
	c.mu.Unlock()

	if query == nil {
		query = url.Values{}
	}
	if form == nil {
		form = url.Values{}
	}
	if method == http.MethodGet {
		if token != "" {
			query.Set("accessToken", token)
		}
	} else if token != "" {
		form.Set("accessToken", token)
	}
	return c.raw(ctx, method, path, query, form)
}

func (c *Client) raw(ctx context.Context, method, path string, query, form url.Values) (int, []byte, error) {
	target := strings.TrimRight(c.env.ServerURL, "/") + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	var bodyReader io.Reader
	if method != http.MethodGet && form != nil {
		bodyReader = strings.NewReader(form.Encode())
	}
	request, err := http.NewRequestWithContext(ctx, method, target, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	if bodyReader != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return 0, nil, fmt.Errorf("请求 Nacos 失败: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return response.StatusCode, nil, fmt.Errorf("读取 Nacos 响应失败: %w", err)
	}
	return response.StatusCode, body, nil
}

func (c *Client) checkResponse(status int, body []byte, action string) error {
	if status < 200 || status >= 300 {
		return fmt.Errorf("%s失败: HTTP %d %s", action, status, truncate(body))
	}
	if len(body) == 0 {
		return nil
	}
	if json.Valid(body) {
		var payload struct {
			Code    *int   `json:"code"`
			Message string `json:"message"`
			Msg     string `json:"msg"`
		}
		if err := json.Unmarshal(body, &payload); err == nil && payload.Code != nil {
			if *payload.Code != 0 && *payload.Code != 200 {
				message := payload.Message
				if message == "" {
					message = payload.Msg
				}
				return fmt.Errorf("%s失败: code=%d %s", action, *payload.Code, message)
			}
		}
	}
	return nil
}

func parseServicePage(body []byte, v3 bool) ([]Service, int, error) {
	if v3 {
		var response struct {
			Data struct {
				TotalCount int `json:"totalCount"`
				PageItems  []struct {
					Name      string `json:"name"`
					GroupName string `json:"groupName"`
					IPCount   int    `json:"ipCount"`
				} `json:"pageItems"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, 0, fmt.Errorf("解析服务列表失败: %w", err)
		}
		result := make([]Service, 0, len(response.Data.PageItems))
		for _, item := range response.Data.PageItems {
			group := item.GroupName
			if group == "" {
				group = "DEFAULT_GROUP"
			}
			result = append(result, Service{Name: item.Name, Group: group, IPCount: item.IPCount})
		}
		return result, response.Data.TotalCount, nil
	}
	var response struct {
		Count       int `json:"count"`
		ServiceList []struct {
			Name      string `json:"name"`
			GroupName string `json:"groupName"`
			IPCount   int    `json:"ipCount"`
		} `json:"serviceList"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, 0, fmt.Errorf("解析服务列表失败: %w", err)
	}
	result := make([]Service, 0, len(response.ServiceList))
	for _, item := range response.ServiceList {
		group := item.GroupName
		if group == "" {
			group = "DEFAULT_GROUP"
		}
		result = append(result, Service{Name: item.Name, Group: group, IPCount: item.IPCount})
	}
	return result, response.Count, nil
}

func parseInstancePage(body []byte) ([]Instance, int, error) {
	var response struct {
		Count int `json:"count"`
		List  []struct {
			IP          string            `json:"ip"`
			Port        int               `json:"port"`
			ClusterName string            `json:"clusterName"`
			Weight      *float64          `json:"weight"`
			App         string            `json:"app"`
			Metadata    map[string]string `json:"metadata"`
			Enabled     *bool             `json:"enabled"`
			Healthy     *bool             `json:"healthy"`
			Ephemeral   *bool             `json:"ephemeral"`
		} `json:"list"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, 0, fmt.Errorf("解析实例列表失败: %w", err)
	}
	result := make([]Instance, 0, len(response.List))
	for _, item := range response.List {
		instance := Instance{
			Cluster:   item.ClusterName,
			IP:        item.IP,
			Port:      item.Port,
			Weight:    1,
			App:       item.App,
			Metadata:  item.Metadata,
			Enabled:   true,
			Healthy:   false,
			Ephemeral: false,
		}
		if instance.Cluster == "" {
			instance.Cluster = "DEFAULT"
		}
		if item.Weight != nil {
			instance.Weight = *item.Weight
		}
		if item.Enabled != nil {
			instance.Enabled = *item.Enabled
		}
		if item.Healthy != nil {
			instance.Healthy = *item.Healthy
		}
		if item.Ephemeral != nil {
			instance.Ephemeral = *item.Ephemeral
		}
		if instance.Metadata == nil {
			instance.Metadata = map[string]string{}
		}
		result = append(result, instance)
	}
	return result, response.Count, nil
}

func marshalMetadata(metadata map[string]string) string {
	if len(metadata) == 0 {
		return "{}"
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func (c *Client) version() string {
	value := strings.ToLower(strings.TrimSpace(c.env.Version))
	switch {
	case strings.HasPrefix(value, "1"):
		return "v1"
	case strings.HasPrefix(value, "3"):
		return "v3"
	default:
		return "v2"
	}
}

func (c *Client) isV3() bool {
	return c.version() == "v3"
}

func (c *Client) namespace() string {
	value := strings.TrimSpace(c.env.Namespace)
	if value == "" || value == "public" || value == "null" {
		return ""
	}
	return value
}

func truncate(body []byte) string {
	text := strings.TrimSpace(string(body))
	if len(text) > 300 {
		return text[:300] + "..."
	}
	return text
}
