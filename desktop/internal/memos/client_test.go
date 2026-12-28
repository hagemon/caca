package memos

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestClientLoginAndCRUDMock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/instance/profile":
			_, _ = w.Write([]byte(`{"version":"26.11.3","accessMode":"INSTANCE_ACCESS_MODE_PRIVATE"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/auth/signin":
			_, _ = w.Write([]byte(`{"user":{"name":"users/alice","username":"alice"},"accessToken":"jwt_123"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/auth/me":
			if r.Header.Get("Authorization") != "Bearer pat_abc" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"user":{"name":"users/alice","username":"alice","displayName":"Alice"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/users/alice:getStats":
			_, _ = w.Write([]byte(`{"name":"users/alice/stats","totalMemoCount":2,"tagCounts":{"work":1},"memoCreatedTimestamps":["2026-12-26T08:00:00Z"]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/memos":
			var m Memo
			_ = json.NewDecoder(r.Body).Decode(&m)
			m.Name = "memos/m1"
			_ = json.NewEncoder(w).Encode(m)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient("", "")
	ctx := context.Background()
	u, prof, err := c.Login(ctx, srv.URL, "pat_abc", "alice", "secret")
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if u.Username != "alice" || prof.Version != "26.11.3" {
		t.Fatalf("unexpected login result: user=%+v prof=%+v", u, prof)
	}
	st, err := c.GetUserStats(ctx, u.Name)
	if err != nil || st.TotalMemoCount != 2 || st.TagCounts["work"] != 1 {
		t.Fatalf("unexpected stats: %+v err=%v", st, err)
	}
	created, err := c.CreateMemo(ctx, Memo{Content: "hello #work", Visibility: "PRIVATE"})
	if err != nil || created.Name != "memos/m1" {
		t.Fatalf("CreateMemo = %+v err=%v", created, err)
	}
}

func TestClientLiveServer(t *testing.T) {
	liveURL := strings.TrimSpace(os.Getenv("MEMOS_LIVE_URL"))
	liveTok := strings.TrimSpace(os.Getenv("MEMOS_LIVE_TOKEN"))
	if liveURL == "" || liveTok == "" {
		t.Skip("MEMOS_LIVE_URL / MEMOS_LIVE_TOKEN not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	c := NewClient("", "")
	u, prof, err := c.Login(ctx, liveURL, liveTok, "", "")
	if err != nil {
		t.Fatalf("live Login failed: %v", err)
	}
	t.Logf("Connected to Memos v%s as %s", prof.Version, u.Name)

	// 1. Stats & Views
	st, err := c.GetUserStats(ctx, u.Name)
	if err != nil {
		t.Fatalf("GetUserStats: %v", err)
	}
	t.Logf("UserStats: total=%d timestamps=%d tags=%d", st.TotalMemoCount, len(st.MemoCreatedTimestamps), len(st.TagCounts))

	views, err := c.ListMemoViews(ctx, u.Name)
	if err != nil {
		t.Fatalf("ListMemoViews: %v", err)
	}
	t.Logf("Views count=%d", len(views))

	// 2. Upload tiny 1x1 PNG attachment
	tinyPNG := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
		0x42, 0x60, 0x82,
	}
	att, err := c.CreateAttachmentBytes(ctx, "caca-smoke.png", "image/png", tinyPNG)
	if err != nil {
		t.Fatalf("CreateAttachmentBytes: %v", err)
	}
	defer func() { _ = c.DeleteAttachment(context.Background(), att.Name) }()

	// 3. Create memo + bind attachment + update + fetch attachment binary + delete
	created, err := c.CreateMemo(ctx, Memo{
		Content:    "# Caca Smoke Test\n- [ ] task\n\n#caca-test",
		Visibility: "PRIVATE",
	})
	if err != nil {
		t.Fatalf("CreateMemo: %v", err)
	}
	defer func() { _ = c.DeleteMemo(context.Background(), created.Name) }()

	if err := c.SetMemoAttachments(ctx, created.Name, []Attachment{att}); err != nil {
		t.Fatalf("SetMemoAttachments: %v", err)
	}

	raw, ct, err := c.FetchBinary(ctx, c.AttachmentURL(att))
	if err != nil || len(raw) == 0 {
		t.Fatalf("FetchBinary failed: err=%v len=%d ct=%s", err, len(raw), ct)
	}

	updated, err := c.UpdateMemo(ctx, Memo{
		Name:    created.Name,
		Content: "# Caca Smoke Test Updated\n- [x] task\n\n#caca-test",
		Pinned:  true,
	}, []string{"content", "pinned"})
	if err != nil || !updated.Pinned {
		t.Fatalf("UpdateMemo failed: updated=%+v err=%v", updated, err)
	}

	// 4. Emoji reaction upsert & delete
	react, err := c.UpsertMemoReaction(ctx, created.Name, "🦜")
	if err != nil || react.ReactionType != "🦜" {
		t.Fatalf("UpsertMemoReaction failed: react=%+v err=%v", react, err)
	}
	if err := c.DeleteMemoReaction(ctx, react.Name); err != nil {
		t.Fatalf("DeleteMemoReaction failed: %v", err)
	}
}
