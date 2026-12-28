package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"caca/internal/memos"
)

// DecomposedTask represents a single actionable todo memo parsed from free-form text.
type DecomposedTask struct {
	Date    string   `json:"date"`    // YYYY-MM-DD
	Content string   `json:"content"` // clean task description (without duplicate #todo)
	Tags    []string `json:"tags,omitempty"`
}

// FormattedMarkdown returns the final memo content containing the configured todo tag and extra tags.
func (t DecomposedTask) FormattedMarkdown(todoTag string) string {
	body := strings.TrimSpace(t.Content)
	tag := memos.SanitizeTag(todoTag)
	if tag == "" {
		tag = "todo"
	}
	body = memos.AppendTag(body, tag)
	for _, raw := range t.Tags {
		if extra := memos.SanitizeTag(raw); extra != "" && extra != tag {
			body = memos.AppendTag(body, extra)
		}
	}
	return body
}

// TestConnection verifies the configured endpoint, model, and API key with a minimal request.
func TestConnection(ctx context.Context, cfg memos.AIConfig) error {
	if !cfg.IsReady() {
		return errors.New("请完整填写 Endpoint、模型与 API Key")
	}
	_, err := chatComplete(ctx, cfg, "Reply with OK.", "ping")
	return err
}

// DecomposeTasks calls the configured LLM to split raw quick-note text into dated todo tasks.
func DecomposeTasks(ctx context.Context, cfg memos.AIConfig, inputText, baseDate, todoTag string) ([]DecomposedTask, error) {
	if !cfg.IsReady() {
		return nil, errors.New("未在客户端配置密钥")
	}
	inputText = strings.TrimSpace(inputText)
	if inputText == "" {
		return nil, errors.New("请先输入需要拆解的内容")
	}
	baseDate = strings.TrimSpace(baseDate)
	if baseDate == "" {
		baseDate = time.Now().Format("2006-01-02")
	}
	weekday := ""
	if d, err := time.ParseInLocation("2006-01-02", baseDate, time.Local); err == nil {
		weekday = d.Format("Monday")
	}

	systemPrompt := fmt.Sprintf(`You are a concise task planner assistant for a personal Memos client.
Reference date (base date): %s (%s).

Given the user's free-form note, extract and decompose it into concrete, independent actionable todo items, each assigned to the right calendar date (YYYY-MM-DD).
Rules:
1. Resolve relative dates ("今天/today", "明天/tomorrow", "后天", "周五/Friday", "下周一", "1月5日", etc.) strictly relative to the reference date %s.
2. If a task has no specific date mentioned, assign it to %s.
3. Keep each task's "content" concise, clear, and written in the same language as the user's input. Do NOT include "#%s" in content (it will be added automatically).
4. Optional "tags" array may contain 0-2 short relevant topic tags (without leading #).
5. Return ONLY a valid JSON array with no extra prose or explanation, formatted exactly as:
[{"date":"YYYY-MM-DD","content":"...","tags":["..."]}]`, baseDate, weekday, baseDate, baseDate, todoTag)

	raw, err := chatComplete(ctx, cfg, systemPrompt, inputText)
	if err != nil {
		return nil, err
	}
	tasks, err := parseDecomposedJSON(raw, baseDate)
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, errors.New("未从内容中识别出可拆解的任务")
	}
	return tasks, nil
}

func chatComplete(ctx context.Context, cfg memos.AIConfig, systemPrompt, userPrompt string) (string, error) {
	pType := strings.ToUpper(strings.TrimSpace(cfg.ProviderType))
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	model := strings.TrimSpace(cfg.Model)
	apiKey := strings.TrimSpace(cfg.APIKey)

	if pType == "ANTHROPIC" || pType == "ANTHROPIC_COMPATIBLE" || strings.Contains(strings.ToLower(endpoint), "anthropic.com") {
		return anthropicComplete(ctx, endpoint, model, apiKey, systemPrompt, userPrompt)
	}
	return openAICompatComplete(ctx, endpoint, model, apiKey, systemPrompt, userPrompt)
}

func openAICompatComplete(ctx context.Context, endpoint, model, apiKey, systemPrompt, userPrompt string) (string, error) {
	target := endpoint
	if !strings.HasSuffix(target, "/chat/completions") {
		target += "/chat/completions"
	}
	payload := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"temperature": 0.2,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	hc := &http.Client{Timeout: 45 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("AI HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("解析模型返回失败: %w", err)
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", errors.New("模型返回内容为空")
	}
	return out.Choices[0].Message.Content, nil
}

func anthropicComplete(ctx context.Context, endpoint, model, apiKey, systemPrompt, userPrompt string) (string, error) {
	target := endpoint
	if !strings.HasSuffix(target, "/messages") {
		if strings.HasSuffix(target, "/v1") {
			target += "/messages"
		} else {
			target += "/v1/messages"
		}
	}
	payload := map[string]any{
		"model":      model,
		"max_tokens": 1024,
		"system":     systemPrompt,
		"messages": []map[string]string{
			{"role": "user", "content": userPrompt},
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	hc := &http.Client{Timeout: 45 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("AI HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("解析模型返回失败: %w", err)
	}
	var sb strings.Builder
	for _, block := range out.Content {
		if block.Type == "text" {
			sb.WriteString(block.Text)
		}
	}
	if strings.TrimSpace(sb.String()) == "" {
		return "", errors.New("模型返回内容为空")
	}
	return sb.String(), nil
}

func parseDecomposedJSON(raw, fallbackDate string) ([]DecomposedTask, error) {
	s := strings.TrimSpace(raw)
	// Strip markdown fences if present.
	if idx := strings.Index(s, "```"); idx >= 0 {
		s = s[idx+3:]
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}

	var tasks []DecomposedTask
	if err := json.Unmarshal([]byte(s), &tasks); err != nil {
		// Try extracting first JSON array [...] inside prose.
		start := strings.IndexByte(s, '[')
		end := strings.LastIndexByte(s, ']')
		if start >= 0 && end > start {
			if err2 := json.Unmarshal([]byte(s[start:end+1]), &tasks); err2 != nil {
				// Also try {"tasks":[...]} wrapper.
				var wrap struct {
					Tasks []DecomposedTask `json:"tasks"`
				}
				if err3 := json.Unmarshal([]byte(s), &wrap); err3 != nil {
					return nil, fmt.Errorf("无法解析任务列表: %w", err)
				}
				tasks = wrap.Tasks
			}
		} else {
			return nil, fmt.Errorf("无法解析任务列表: %w", err)
		}
	}

	cleaned := make([]DecomposedTask, 0, len(tasks))
	for _, item := range tasks {
		content := strings.TrimSpace(item.Content)
		if content == "" {
			continue
		}
		dateStr := strings.TrimSpace(item.Date)
		if _, err := time.ParseInLocation("2006-01-02", dateStr, time.Local); err != nil {
			dateStr = fallbackDate
		}
		cleaned = append(cleaned, DecomposedTask{
			Date:    dateStr,
			Content: content,
			Tags:    item.Tags,
		})
	}
	return cleaned, nil
}
