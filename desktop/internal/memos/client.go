package memos

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Client talks to a Memos v26.10+ server over its /api/... REST endpoints.
type Client struct {
	mu          sync.RWMutex
	baseURL     string
	token       string // PAT or short-lived JWT access token
	usingPAT    bool
	httpClient  *http.Client
	sseClient   *http.Client
	currentUser User
}

// NewClient constructs a Memos API client for baseURL and optional Bearer token.
func NewClient(baseURL, token string) *Client {
	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 12 * time.Second,
	}
	return &Client{
		baseURL:  NormalizeServerURL(baseURL),
		token:    strings.TrimSpace(token),
		usingPAT: strings.TrimSpace(token) != "",
		httpClient: &http.Client{
			Transport: transport,
			Jar:       jar,
			Timeout:   25 * time.Second,
		},
		sseClient: &http.Client{
			Transport: transport,
			Jar:       jar,
		},
	}
}

// NormalizeServerURL cleans user input like "memos.example.com/" into "https://memos.example.com".
func NormalizeServerURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		if strings.HasPrefix(s, "localhost") || strings.HasPrefix(s, "127.0.0.1") {
			s = "http://" + s
		} else {
			s = "https://" + s
		}
	}
	return strings.TrimRight(s, "/")
}

// BaseURL returns the normalized server base URL.
func (c *Client) BaseURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.baseURL
}

// Token returns the currently active Bearer token.
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

// SetCredentials updates baseURL and token.
func (c *Client) SetCredentials(baseURL, token string, usingPAT bool) {
	c.mu.Lock()
	c.baseURL = NormalizeServerURL(baseURL)
	c.token = strings.TrimSpace(token)
	c.usingPAT = usingPAT
	c.mu.Unlock()
}

// CurrentUser returns the last authenticated user cached on the client.
func (c *Client) CurrentUser() User {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.currentUser
}

// AttachmentURL returns the absolute HTTP URL to fetch an attachment binary.
func (c *Client) AttachmentURL(att Attachment) string {
	if strings.TrimSpace(att.ExternalLink) != "" {
		return att.ExternalLink
	}
	uid := att.UID()
	if uid == "" {
		return ""
	}
	base := c.BaseURL()
	if att.Filename != "" {
		return fmt.Sprintf("%s/file/attachments/%s/%s", base, url.PathEscape(uid), url.PathEscape(att.Filename))
	}
	return fmt.Sprintf("%s/file/attachments/%s", base, url.PathEscape(uid))
}

// ResolveURL resolves a server-relative path (e.g. /file/attachments/...) against BaseURL.
func (c *Client) ResolveURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	base := c.BaseURL()
	if strings.HasPrefix(raw, "/") {
		return base + raw
	}
	return base + "/" + raw
}

// APIError captures non-2xx responses from Memos.
type APIError struct {
	StatusCode int
	Code       int    `json:"code"`
	Message    string `json:"message"`
	Raw        string `json:"-"`
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Message)
	}
	if e.Raw != "" {
		return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Raw)
	}
	return fmt.Sprintf("HTTP %d", e.StatusCode)
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, reqBody any, out any, allowRefresh bool) error {
	base := c.BaseURL()
	if base == "" {
		return fmt.Errorf("未配置 Memos 服务器地址")
	}
	fullURL := base + endpoint

	var bodyBytes []byte
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyBytes = b
	}

	var bodyReader io.Reader
	if bodyBytes != nil {
		bodyReader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if bodyBytes != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if tok := c.Token(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}

	// If using a short-lived JWT from password SignIn, attempt one refresh on 401.
	if resp.StatusCode == http.StatusUnauthorized && allowRefresh {
		c.mu.RLock()
		isPAT := c.usingPAT
		c.mu.RUnlock()
		if !isPAT {
			if refreshErr := c.RefreshToken(ctx); refreshErr == nil {
				return c.doJSON(ctx, method, endpoint, reqBody, out, false)
			}
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{
			StatusCode: resp.StatusCode,
			Raw:        strings.TrimSpace(string(data)),
		}
		_ = json.Unmarshal(data, apiErr)
		return apiErr
	}

	if out != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("解析响应失败: %w", err)
		}
	}
	return nil
}

// GetInstanceProfile calls GET /api/instance/profile.
func (c *Client) GetInstanceProfile(ctx context.Context) (InstanceProfile, error) {
	var p InstanceProfile
	err := c.doJSON(ctx, http.MethodGet, "/api/instance/profile", nil, &p, false)
	return p, err
}

// GetInstanceAISetting calls GET /api/instance/settings/AI to read configured providers & text model.
func (c *Client) GetInstanceAISetting(ctx context.Context) (InstanceAISetting, error) {
	var resp struct {
		AISetting InstanceAISetting `json:"aiSetting"`
	}
	err := c.doJSON(ctx, http.MethodGet, "/api/instance/settings/AI", nil, &resp, true)
	return resp.AISetting, err
}

// GetInstanceStorageSetting calls GET /api/instance/settings/STORAGE to read configured S3 endpoint/bucket/key ID.
func (c *Client) GetInstanceStorageSetting(ctx context.Context) (InstanceStorageSetting, error) {
	var resp struct {
		StorageSetting InstanceStorageSetting `json:"storageSetting"`
	}
	err := c.doJSON(ctx, http.MethodGet, "/api/instance/settings/STORAGE", nil, &resp, true)
	return resp.StorageSetting, err
}

// SignInPassword authenticates using POST /api/auth/signin with passwordCredentials.
func (c *Client) SignInPassword(ctx context.Context, username, password string) (User, string, error) {
	payload := map[string]any{
		"passwordCredentials": map[string]string{
			"username": strings.TrimSpace(username),
			"password": password,
		},
	}
	var resp struct {
		User        User   `json:"user"`
		AccessToken string `json:"accessToken"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/auth/signin", payload, &resp, false); err != nil {
		return User{}, "", err
	}
	c.mu.Lock()
	c.token = resp.AccessToken
	c.usingPAT = false
	c.currentUser = resp.User
	c.mu.Unlock()
	return resp.User, resp.AccessToken, nil
}

// RefreshToken calls POST /api/auth/refresh using the cookie jar.
func (c *Client) RefreshToken(ctx context.Context) error {
	var resp struct {
		AccessToken string `json:"accessToken"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/auth/refresh", map[string]any{}, &resp, false); err != nil {
		return err
	}
	if resp.AccessToken != "" {
		c.mu.Lock()
		c.token = resp.AccessToken
		c.mu.Unlock()
	}
	return nil
}

// GetCurrentUser calls GET /api/auth/me to verify credentials and return the authenticated user.
func (c *Client) GetCurrentUser(ctx context.Context) (User, error) {
	var resp struct {
		User User `json:"user"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/auth/me", nil, &resp, true); err != nil {
		return User{}, err
	}
	c.mu.Lock()
	c.currentUser = resp.User
	c.mu.Unlock()
	return resp.User, nil
}

// Login validates credentials according to what the user provided:
//   - If username & password are provided, verifies via POST /api/auth/signin.
//   - If PAT token is also (or solely) provided, verifies via GET /api/auth/me and keeps PAT for long-lived access.
func (c *Client) Login(ctx context.Context, serverURL, token, username, password string) (User, InstanceProfile, error) {
	norm := NormalizeServerURL(serverURL)
	if norm == "" {
		return User{}, InstanceProfile{}, fmt.Errorf("请输入 Memos 服务器地址")
	}
	token = strings.TrimSpace(token)
	username = strings.TrimSpace(username)

	c.SetCredentials(norm, "", false)

	profile, err := c.GetInstanceProfile(ctx)
	if err != nil {
		return User{}, InstanceProfile{}, fmt.Errorf("连接服务器失败: %w", err)
	}

	var signedInUser User
	if username != "" && password != "" {
		u, _, err := c.SignInPassword(ctx, username, password)
		if err != nil {
			return User{}, profile, fmt.Errorf("账号密码登录失败: %w", err)
		}
		signedInUser = u
	}

	if token != "" {
		c.SetCredentials(norm, token, true)
		u, err := c.GetCurrentUser(ctx)
		if err != nil {
			return User{}, profile, fmt.Errorf("鉴权令牌验证失败: %w", err)
		}
		if signedInUser.Username != "" && u.Username != "" && signedInUser.Username != u.Username {
			return User{}, profile, fmt.Errorf("令牌所属用户 (%s) 与登录账号 (%s) 不一致", u.Username, signedInUser.Username)
		}
		return u, profile, nil
	}

	if signedInUser.Name != "" {
		return signedInUser, profile, nil
	}
	return User{}, profile, fmt.Errorf("请输入鉴权令牌，或填写用户名和密码")
}

// SignOut calls POST /api/auth/signout (best effort) and clears in-memory auth state.
func (c *Client) SignOut(ctx context.Context) {
	_ = c.doJSON(ctx, http.MethodPost, "/api/auth/signout", map[string]any{}, nil, false)
	c.mu.Lock()
	c.token = ""
	c.usingPAT = false
	c.currentUser = User{}
	c.mu.Unlock()
}

// GetUserStats calls GET /api/{userName}:getStats.
func (c *Client) GetUserStats(ctx context.Context, userName string) (UserStats, error) {
	if !strings.HasPrefix(userName, "users/") {
		userName = "users/" + userName
	}
	var st UserStats
	err := c.doJSON(ctx, http.MethodGet, "/api/"+userName+":getStats", nil, &st, true)
	return st, err
}

// ListMemos calls GET /api/memos with optional filter, order_by, pagination, and state.
func (c *Client) ListMemos(ctx context.Context, opts ListMemosOptions) (ListMemosResponse, error) {
	q := url.Values{}
	if opts.PageSize > 0 {
		q.Set("pageSize", strconv.Itoa(opts.PageSize))
	}
	if opts.PageToken != "" {
		q.Set("pageToken", opts.PageToken)
	}
	if opts.Filter != "" {
		q.Set("filter", opts.Filter)
	}
	if opts.OrderBy != "" {
		q.Set("orderBy", opts.OrderBy)
	}
	if opts.State != "" {
		q.Set("state", opts.State)
	}
	ep := "/api/memos"
	if encoded := q.Encode(); encoded != "" {
		ep += "?" + encoded
	}
	var resp ListMemosResponse
	err := c.doJSON(ctx, http.MethodGet, ep, nil, &resp, true)
	return resp, err
}

// GetMemo calls GET /api/{name}.
func (c *Client) GetMemo(ctx context.Context, name string) (Memo, error) {
	var m Memo
	err := c.doJSON(ctx, http.MethodGet, "/api/"+strings.TrimPrefix(name, "/"), nil, &m, true)
	return m, err
}

// CreateMemo calls POST /api/memos.
func (c *Client) CreateMemo(ctx context.Context, memo Memo) (Memo, error) {
	if memo.Visibility == "" {
		memo.Visibility = "PRIVATE"
	}
	if memo.State == "" {
		memo.State = "NORMAL"
	}
	var created Memo
	err := c.doJSON(ctx, http.MethodPost, "/api/memos", memo, &created, true)
	return created, err
}

// UpdateMemo calls PATCH /api/{memo.Name}?updateMask=...
func (c *Client) UpdateMemo(ctx context.Context, memo Memo, updateMask []string) (Memo, error) {
	q := url.Values{}
	if len(updateMask) > 0 {
		q.Set("updateMask", strings.Join(updateMask, ","))
	}
	ep := "/api/" + strings.TrimPrefix(memo.Name, "/")
	if encoded := q.Encode(); encoded != "" {
		ep += "?" + encoded
	}
	var updated Memo
	err := c.doJSON(ctx, http.MethodPatch, ep, memo, &updated, true)
	return updated, err
}

// DeleteMemo calls DELETE /api/{name}.
func (c *Client) DeleteMemo(ctx context.Context, name string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/"+strings.TrimPrefix(name, "/"), nil, nil, true)
}

// UpsertMemoReaction calls POST /api/{memoName}/reactions.
func (c *Client) UpsertMemoReaction(ctx context.Context, memoName, reactionType string) (Reaction, error) {
	body := map[string]any{
		"parent": memoName,
		"reaction": map[string]string{
			"reactionType": reactionType,
		},
	}
	var r Reaction
	err := c.doJSON(ctx, http.MethodPost, "/api/"+strings.TrimPrefix(memoName, "/")+"/reactions", body, &r, true)
	return r, err
}

// DeleteMemoReaction calls DELETE /api/{reactionName}.
func (c *Client) DeleteMemoReaction(ctx context.Context, reactionName string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/"+strings.TrimPrefix(reactionName, "/"), nil, nil, true)
}

// SetMemoAttachments calls PATCH /api/{memoName}/attachments to replace a memo's attachment list.
func (c *Client) SetMemoAttachments(ctx context.Context, memoName string, attachments []Attachment) error {
	refs := make([]map[string]string, 0, len(attachments))
	for _, a := range attachments {
		if a.Name != "" {
			refs = append(refs, map[string]string{"name": a.Name})
		}
	}
	body := map[string]any{
		"name":        memoName,
		"attachments": refs,
	}
	return c.doJSON(ctx, http.MethodPatch, "/api/"+strings.TrimPrefix(memoName, "/")+"/attachments", body, nil, true)
}

// CreateAttachmentFromFile reads a local file and uploads it via POST /api/attachments.
func (c *Client) CreateAttachmentFromFile(ctx context.Context, localPath string) (Attachment, error) {
	data, err := os.ReadFile(localPath)
	if err != nil {
		return Attachment{}, err
	}
	filename := filepath.Base(localPath)
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(filename)))
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	return c.CreateAttachmentBytes(ctx, filename, mimeType, data)
}

// CreateAttachmentBytes uploads inline bytes via POST /api/attachments.
func (c *Client) CreateAttachmentBytes(ctx context.Context, filename, mimeType string, data []byte) (Attachment, error) {
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	payload := Attachment{
		Filename: filename,
		Type:     mimeType,
		Content:  base64.StdEncoding.EncodeToString(data),
	}
	var created Attachment
	err := c.doJSON(ctx, http.MethodPost, "/api/attachments", payload, &created, true)
	return created, err
}

// DeleteAttachment calls DELETE /api/{name}.
func (c *Client) DeleteAttachment(ctx context.Context, name string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/"+strings.TrimPrefix(name, "/"), nil, nil, true)
}

// FetchBinary downloads a URL (relative to server or absolute) with Bearer auth if it points to the Memos host.
func (c *Client) FetchBinary(ctx context.Context, rawURL string) ([]byte, string, error) {
	target := c.ResolveURL(rawURL)
	if target == "" {
		return nil, "", fmt.Errorf("empty url")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", err
	}
	if base := c.BaseURL(); base != "" && strings.HasPrefix(target, base) {
		if tok := c.Token(); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 24<<20))
	if err != nil {
		return nil, "", err
	}
	return data, resp.Header.Get("Content-Type"), nil
}

// ListMemoViews calls GET /api/{userName}/views.
func (c *Client) ListMemoViews(ctx context.Context, userName string) ([]MemoView, error) {
	if !strings.HasPrefix(userName, "users/") {
		userName = "users/" + userName
	}
	var resp struct {
		MemoViews []MemoView `json:"memoViews"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/"+userName+"/views", nil, &resp, true); err != nil {
		return nil, err
	}
	return resp.MemoViews, nil
}

// CreateMemoView calls POST /api/{userName}/views.
func (c *Client) CreateMemoView(ctx context.Context, userName string, v MemoView) (MemoView, error) {
	if !strings.HasPrefix(userName, "users/") {
		userName = "users/" + userName
	}
	var created MemoView
	err := c.doJSON(ctx, http.MethodPost, "/api/"+userName+"/views", v, &created, true)
	return created, err
}

// UpdateMemoView calls PATCH /api/{v.Name}?updateMask=title,filter.
func (c *Client) UpdateMemoView(ctx context.Context, v MemoView, mask []string) (MemoView, error) {
	q := url.Values{}
	if len(mask) > 0 {
		q.Set("updateMask", strings.Join(mask, ","))
	}
	ep := "/api/" + strings.TrimPrefix(v.Name, "/")
	if encoded := q.Encode(); encoded != "" {
		ep += "?" + encoded
	}
	var updated MemoView
	err := c.doJSON(ctx, http.MethodPatch, ep, v, &updated, true)
	return updated, err
}

// DeleteMemoView calls DELETE /api/{name}.
func (c *Client) DeleteMemoView(ctx context.Context, name string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/"+strings.TrimPrefix(name, "/"), nil, nil, true)
}

// WatchSSE subscribes to GET /api/sse and calls onEvent whenever a server event arrives.
// It returns when ctx is cancelled or the stream ends.
func (c *Client) WatchSSE(ctx context.Context, onEvent func()) error {
	base := c.BaseURL()
	tok := c.Token()
	if base == "" || tok == "" {
		return fmt.Errorf("missing credentials")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/sse", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.sseClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("SSE HTTP %d", resp.StatusCode)
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 16*1024), 256*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data:") {
			if onEvent != nil {
				onEvent()
			}
		}
	}
	return sc.Err()
}
