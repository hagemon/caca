package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"caca/internal/memos"
)

func TestDecomposeTasksOpenAICompat(t *testing.T) {
	var capturedSysPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var reqBody struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err == nil && len(reqBody.Messages) > 0 {
			capturedSysPrompt = reqBody.Messages[0].Content
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": "```json\n[\n  {\"date\":\"2027-01-05\",\"time\":\"10:00\",\"title\":\"提交专家考评表 #工作\",\"content\":\"交给综合部小张\",\"tags\":[\"工作\"]},\n  {\"date\":\"2026-12-30\",\"title\":\"带鹦鹉体检\",\"content\":\"\"}\n]\n```",
					},
				},
			},
		})
	}))
	defer srv.Close()

	cfg := memos.AIConfig{
		ProviderType: "DEEPSEEK",
		Endpoint:     srv.URL + "/v1",
		Model:        "deepseek-flash",
		APIKey:       "sk-test",
	}
	now := time.Date(2026, 12, 28, 14, 20, 0, 0, time.Local)
	tasks, err := DecomposeTasksAt(context.Background(), cfg, "1月5日上午10点前将专家考评表交给综合部小张，后天带鹦鹉体检", "2026-12-28", now, "todo")
	if err != nil {
		t.Fatalf("DecomposeTasks failed: %v", err)
	}
	if !strings.Contains(capturedSysPrompt, "2026-12-28 14:20") || !strings.Contains(capturedSysPrompt, "17:30") {
		t.Fatalf("expected current timestamp and default 17:30 in system prompt, got: %s", capturedSysPrompt)
	}
	if len(tasks) != 2 {
		t.Fatalf("expected 2 tasks, got %d", len(tasks))
	}

	if tasks[0].Date != "2027-01-05" || tasks[0].Time != "10:00" || tasks[0].Title != "提交专家考评表" || tasks[0].Content != "交给综合部小张" {
		t.Fatalf("unexpected task[0]: %+v", tasks[0])
	}
	got0 := tasks[0].FormattedMarkdown("todo")
	if got0 != "提交专家考评表\n交给综合部小张\n#todo" {
		t.Fatalf("unexpected formatted markdown for task[0]: %q", got0)
	}
	tags0 := memos.ExtractTags(got0)
	if len(tags0) != 1 || tags0[0] != "todo" || strings.Contains(got0, "#工作") {
		t.Fatalf("expected ONLY #todo tag on task[0], got %q (tags=%v)", got0, tags0)
	}

	if tasks[1].Date != "2026-12-30" || tasks[1].Time != DefaultTaskTime || tasks[1].Title != "带鹦鹉体检" || tasks[1].Content != "" {
		t.Fatalf("expected task[1] to default to %s, got %+v", DefaultTaskTime, tasks[1])
	}
	got1 := tasks[1].FormattedMarkdown("todo")
	tags1 := memos.ExtractTags(got1)
	if !strings.HasPrefix(got1, "带鹦鹉体检") || len(tags1) != 1 || tags1[0] != "todo" {
		t.Fatalf("expected single-line #todo on task[1], got %q (tags=%v)", got1, tags1)
	}
}
