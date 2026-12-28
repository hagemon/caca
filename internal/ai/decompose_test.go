package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"caca/internal/memos"
)

func TestDecomposeTasksOpenAICompat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": "```json\n[\n  {\"date\":\"2026-12-29\",\"content\":\"写年度总结\",\"tags\":[\"工作\"]},\n  {\"date\":\"2026-12-30\",\"content\":\"带鹦鹉体检\",\"tags\":[\"生活\"]}\n]\n```",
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
	tasks, err := DecomposeTasks(context.Background(), cfg, "明天写年度总结，后天带鹦鹉体检", "2026-12-28", "todo")
	if err != nil {
		t.Fatalf("DecomposeTasks failed: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("expected 2 tasks, got %d", len(tasks))
	}
	if tasks[0].Date != "2026-12-29" || !strings.Contains(tasks[0].FormattedMarkdown("todo"), "#todo") || !strings.Contains(tasks[0].FormattedMarkdown("todo"), "#工作") {
		t.Fatalf("unexpected task[0]: %+v -> %q", tasks[0], tasks[0].FormattedMarkdown("todo"))
	}
	if tasks[1].Date != "2026-12-30" {
		t.Fatalf("unexpected task[1]: %+v", tasks[1])
	}
}
