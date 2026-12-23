// Package client 管理单个 QQ 账号的鉴权、平台请求、错误脱敏和媒体下载。
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	apiURL     = "https://api.bot.qq.com"
	sandboxURL = "https://sandbox.api.sgroup.qq.com"
	tokenURL   = apiURL + "/app/getAppAccessToken"
)

// Client 独占一个账号的令牌；刷新锁避免并发请求分别刷新同一凭证。
type Client struct {
	HTTP          *http.Client
	appID, secret string
	BaseURL       string
	mu            sync.Mutex
	token         string
	expires       time.Time
}

// New 按账号的沙箱配置选择 QQ API 地址，并为该账号独立缓存令牌。
func New(appID, secret string, sandbox bool) *Client {
	baseURL := apiURL
	if sandbox {
		baseURL = sandboxURL
	}
	return &Client{HTTP: &http.Client{Transport: http.DefaultTransport}, appID: appID, secret: secret, BaseURL: baseURL}
}

// APIError 保留 QQ 原始错误体与 trace，发送层据此区分明确拒绝与结果未知。
type APIError struct {
	Status      int
	Code        int
	Body, Trace string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("QQ API HTTP %d code %d trace %s: %s", e.Status, e.Code, e.Trace, e.Body)
}

// Safe 过滤错误中的账号凭据。
func (c *Client) Safe(err error) error {
	if err == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	text := strings.ReplaceAll(err.Error(), c.secret, "[redacted]")
	if c.token != "" {
		text = strings.ReplaceAll(text, c.token, "[redacted]")
	}
	return errors.New(text)
}

// AccessToken 返回缓存的账号令牌，过期时串行刷新。
func (c *Client) AccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expires) {
		return c.token, nil
	}
	payload, err := json.Marshal(map[string]string{"appId": c.appID, "clientSecret": c.secret})
	if err != nil {
		return "", err
	}
	var response struct {
		AccessToken string      `json:"access_token"`
		ExpiresIn   json.Number `json:"expires_in"`
	}
	if err := c.Request(ctx, http.MethodPost, tokenURL, "", "application/json", bytes.NewReader(payload), &response); err != nil {
		return "", err
	}
	seconds, err := response.ExpiresIn.Int64()
	if err != nil || seconds <= 0 || response.AccessToken == "" {
		return "", errors.New("invalid QQ access token response")
	}
	c.token, c.expires = response.AccessToken, time.Now().Add(time.Duration(seconds)*time.Second)
	return c.token, nil
}

// Call 向 QQ API 发送 JSON 请求并解析响应。
func (c *Client) Call(ctx context.Context, method, path string, payload, out any) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	return c.upload(ctx, method, path, "application/json", body, out)
}

func (c *Client) upload(ctx context.Context, method, path, contentType string, body io.Reader, out any) error {
	token, err := c.AccessToken(ctx)
	if err != nil {
		return err
	}
	err = c.Request(ctx, method, c.BaseURL+path, token, contentType, body, out)
	if rejected, ok := errors.AsType[*APIError](err); ok && rejected.Status == http.StatusUnauthorized {
		// 令牌可能早于有效期失效，丢弃后由下次请求重新获取。
		c.mu.Lock()
		if c.token == token {
			c.token = ""
		}
		c.mu.Unlock()
	}
	return err
}

// Request 使用指定令牌和内容类型发送请求并解析 QQ 响应。
func (c *Client) Request(ctx context.Context, method, address, token, contentType string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.Header.Set("Authorization", "QQBot "+token)
		req.Header.Set("X-Union-Appid", c.appID)
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	encoded, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	var envelope struct {
		Code      int    `json:"code"`
		ErrorCode int    `json:"err_code"`
		Trace     string `json:"trace_id"`
	}
	if len(encoded) > 0 {
		if err := json.Unmarshal(encoded, &envelope); err != nil {
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				return fmt.Errorf("decode QQ response: %w", err)
			}
		}
	}
	if envelope.ErrorCode != 0 {
		envelope.Code = envelope.ErrorCode
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 || envelope.Code != 0 {
		trace := response.Header.Get("X-Tps-Trace-Id")
		if trace == "" {
			trace = envelope.Trace
		}
		return &APIError{Status: response.StatusCode, Code: envelope.Code, Body: string(encoded), Trace: trace}
	}
	if out != nil {
		if err := json.Unmarshal(encoded, out); err != nil {
			return fmt.Errorf("decode QQ response: %w", err)
		}
	}
	return nil
}

// Fetch 按可选字节范围抓取 HTTPS 媒体，调用方负责关闭响应体。
func (c *Client) Fetch(ctx context.Context, address, byteRange string) (*http.Response, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return nil, errors.New("media URL must be HTTPS without user credentials")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if byteRange != "" {
		request.Header.Set("Range", byteRange)
	}
	client := *c.HTTP
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.User != nil {
			return errors.New("media redirect must use HTTPS without user credentials")
		}
		// 保留标准 HTTP 客户端的重定向环限制。
		if len(via) >= 10 {
			return errors.New("too many media redirects")
		}
		return nil
	}
	response, err := client.Do(request)
	if err != nil {
		var addressError *url.Error
		if errors.As(err, &addressError) {
			return nil, fmt.Errorf("fetch QQ media: %w", addressError.Err)
		}
		return nil, err
	}
	return response, nil
}
