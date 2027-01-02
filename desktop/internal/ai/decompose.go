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

// DefaultTaskTime is the default deadline time (5:30 PM) when a task does not specify an explicit time.
const DefaultTaskTime = "17:30"

// DecomposedTask represents a single actionable todo memo parsed from free-form text.
type DecomposedTask struct {
	Date    string `json:"date"`              // YYYY-MM-DD
	Time    string `json:"time,omitempty"`    // HH:mm (24h, defaults to "17:30")
	Title   string `json:"title"`             // ultra-concise core action title (e.g. "提交专家考评表")
	Content string `json:"content,omitempty"` // remaining details/recipient/notes (e.g. "交给综合部小张")
}

// EffectiveTime returns a valid 24-hour "HH:mm" string, falling back to DefaultTaskTime ("17:30").
func (t DecomposedTask) EffectiveTime() string {
	if norm, ok := NormalizeTime(t.Time); ok {
		return norm
	}
	return DefaultTaskTime
}

// NormalizeTime parses common 24-hour clock strings ("9:30", "17:30", "17:30:00", "17：30") into "HH:mm".
func NormalizeTime(raw string) (string, bool) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "：", ":"))
	if s == "" {
		return "", false
	}
	for _, layout := range []string{"15:04", "3:04", "15:04:05", "3:04:05"} {
		if parsed, err := time.Parse(layout, s); err == nil {
			return parsed.Format("15:04"), true
		}
	}
	return "", false
}

// DisplayTitle returns the concise task title (falling back to the first line of Content if Title is empty).
func (t DecomposedTask) DisplayTitle() string {
	if title := stripAllTags(t.Title); title != "" {
		return title
	}
	if body := stripAllTags(t.Content); body != "" {
		if nl := strings.IndexByte(body, '\n'); nl >= 0 {
			return strings.TrimSpace(body[:nl])
		}
		return body
	}
	return ""
}

// DisplayDetail returns the optional supporting details below the title.
func (t DecomposedTask) DisplayDetail() string {
	title := stripAllTags(t.Title)
	body := stripAllTags(t.Content)
	if title == "" {
		if nl := strings.IndexByte(body, '\n'); nl >= 0 {
			return strings.TrimSpace(body[nl+1:])
		}
		return ""
	}
	if body == title {
		return ""
	}
	return body
}

// FormattedMarkdown returns the final memo content containing Title, optional Content details,
// and ONLY the configured todo tag.
func (t DecomposedTask) FormattedMarkdown(todoTag string) string {
	tag := memos.SanitizeTag(todoTag)
	if tag == "" {
		tag = "todo"
	}
	title := t.DisplayTitle()
	detail := t.DisplayDetail()
	if title == "" {
		return "#" + tag
	}
	if detail == "" {
		return memos.AppendTag(title, tag)
	}
	return title + "\n" + detail + "\n#" + tag
}

func stripAllTags(content string) string {
	cleaned := strings.TrimSpace(content)
	for _, tag := range memos.ExtractTags(cleaned) {
		cleaned = memos.RemoveTag(cleaned, tag)
	}
	return strings.TrimSpace(cleaned)
}

// TestConnection verifies the configured endpoint, model, and API key with a minimal request.
func TestConnection(ctx context.Context, cfg memos.AIConfig) error {
	if !cfg.IsReady() {
		return errors.New("请完整填写 Endpoint、模型与 API Key")
	}
	_, err := chatComplete(ctx, cfg, "Reply with OK.", "ping")
	return err
}

// DecomposeTasks calls the configured LLM to split raw quick-note text into dated & timed todo tasks.
func DecomposeTasks(ctx context.Context, cfg memos.AIConfig, inputText, baseDate, todoTag string) ([]DecomposedTask, error) {
	return DecomposeTasksAt(ctx, cfg, inputText, baseDate, time.Now(), todoTag)
}

// DecomposeTasksAt is like DecomposeTasks with an explicit current local timestamp for deterministic prompt resolution.
func DecomposeTasksAt(ctx context.Context, cfg memos.AIConfig, inputText, baseDate string, now time.Time, todoTag string) ([]DecomposedTask, error) {
	if !cfg.IsReady() {
		return nil, errors.New("未在客户端配置密钥")
	}
	inputText = strings.TrimSpace(inputText)
	if inputText == "" {
		return nil, errors.New("请先输入需要拆解的内容")
	}
	if now.IsZero() {
		now = time.Now()
	}
	baseDate = strings.TrimSpace(baseDate)
	if baseDate == "" {
		baseDate = now.Format("2006-01-02")
	}
	weekday := ""
	if d, err := time.ParseInLocation("2006-01-02", baseDate, time.Local); err == nil {
		weekday = d.Format("Monday")
	}
	currentDateTime := now.Format("2006-01-02 15:04")
	currentWeekday := now.Format("Monday")

	systemPrompt := fmt.Sprintf(`You are a concise task planner assistant for a personal Memos client.
Current local date and time: %s (%s).
Reference base date: %s (%s).

Given the user's free-form note, extract and decompose it into concrete, independent actionable todo items, each assigned to the right calendar date (YYYY-MM-DD) and 24-hour time (HH:mm).
Rules:
1. Resolve relative dates ("今天/today", "明天/tomorrow", "后天", "周五/Friday", "下周一", "1月5日", etc.) strictly relative to the reference base date %s and current time %s.
2. Resolve explicit or relative times ("上午10点" -> "10:00", "下午3点半" -> "15:30", "中午12点前" -> "12:00", "两小时后" -> compute from %s, "今晚8点" -> "20:00", "下班前" -> "17:30", etc.) in 24-hour HH:mm format.
3. If a task has no specific date mentioned, assign "date" to %s.
4. If a task has no specific time mentioned, ALWAYS default "time" to "%s" (5:30 PM).
5. Split each task into concise fields in the same language as the user's input:
   - "title": Keep ONLY the most essential, ultra-concise core action (verb + core object, e.g., 4-10 Chinese characters or 2-5 English words). Strip out dates, times, recipients, departments, locations, and secondary details from "title".
   - "content": Put the remaining details (who to hand it to, department, location, requirements, notes, etc.) here. If there are no extra details beyond the title, set "content" to "".
   Example: Input "1月5日下午3点前将专家考评表交给综合部小张" -> {"date":"YYYY-01-05","time":"15:00","title":"提交专家考评表","content":"交给综合部小张"}
6. Do NOT include any hashtags or #tags (not even "#%s") in "title" or "content"; the todo tag will be added automatically.
7. Return ONLY a valid JSON array with no extra prose or explanation, formatted exactly as:
[{"date":"YYYY-MM-DD","time":"HH:mm","title":"...","content":"..."}]`,
		currentDateTime, currentWeekday, baseDate, weekday, baseDate, currentDateTime, currentDateTime, baseDate, DefaultTaskTime, todoTag)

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
		title := item.DisplayTitle()
		detail := item.DisplayDetail()
		if title == "" {
			continue
		}
		dateStr := strings.TrimSpace(item.Date)
		if _, err := time.ParseInLocation("2006-01-02", dateStr, time.Local); err != nil {
			dateStr = fallbackDate
		}
		timeStr := item.EffectiveTime()
		cleaned = append(cleaned, DecomposedTask{
			Date:    dateStr,
			Time:    timeStr,
			Title:   title,
			Content: detail,
		})
	}
	return cleaned, nil
}
