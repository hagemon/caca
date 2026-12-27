package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"caca/internal/memos"
)

type mockMemosState struct {
	mu          sync.Mutex
	memos       []memos.Memo
	views       []memos.MemoView
	attachments map[string][]byte
	nextID      int
}

func newMockMemosServer(st *mockMemosState) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		defer st.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/memos":
			wantState := r.URL.Query().Get("state")
			var out []memos.Memo
			for _, m := range st.memos {
				if wantState == "" || m.State == wantState {
					out = append(out, m)
				}
			}
			_ = json.NewEncoder(w).Encode(memos.ListMemosResponse{Memos: out})

		case r.Method == http.MethodPost && r.URL.Path == "/api/memos":
			var req memos.Memo
			_ = json.NewDecoder(r.Body).Decode(&req)
			st.nextID++
			req.Name = fmt.Sprintf("memos/restored-%d", st.nextID)
			if req.State == "" {
				req.State = "NORMAL"
			}
			if req.UpdateTime == "" {
				req.UpdateTime = req.CreateTime
			}
			st.memos = append(st.memos, req)
			_ = json.NewEncoder(w).Encode(req)

		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/api/memos/") && strings.HasSuffix(r.URL.Path, "/attachments"):
			memoName := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/"), "/attachments")
			var body struct {
				Attachments []memos.Attachment `json:"attachments"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			for i := range st.memos {
				if st.memos[i].Name == memoName {
					st.memos[i].Attachments = body.Attachments
				}
			}
			_, _ = w.Write([]byte(`{}`))

		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/api/memos/"):
			memoName := strings.TrimPrefix(r.URL.Path, "/api/")
			var req memos.Memo
			_ = json.NewDecoder(r.Body).Decode(&req)
			for i := range st.memos {
				if st.memos[i].Name == memoName {
					if req.Content != "" {
						st.memos[i].Content = req.Content
					}
					if req.Visibility != "" {
						st.memos[i].Visibility = req.Visibility
					}
					if req.State != "" {
						st.memos[i].State = req.State
					}
					st.memos[i].Pinned = req.Pinned
					_ = json.NewEncoder(w).Encode(st.memos[i])
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)

		case r.Method == http.MethodPost && r.URL.Path == "/api/attachments":
			var req memos.Attachment
			_ = json.NewDecoder(r.Body).Decode(&req)
			st.nextID++
			attName := fmt.Sprintf("attachments/att-%d", st.nextID)
			raw, _ := base64.StdEncoding.DecodeString(req.Content)
			st.attachments[strings.TrimPrefix(attName, "attachments/")] = raw
			resp := memos.Attachment{Name: attName, Filename: req.Filename, Type: req.Type}
			_ = json.NewEncoder(w).Encode(resp)

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/file/attachments/"):
			parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/file/attachments/"), "/")
			if len(parts) > 0 {
				if raw, ok := st.attachments[parts[0]]; ok {
					w.Header().Set("Content-Type", "image/png")
					_, _ = w.Write(raw)
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)

		case r.Method == http.MethodGet && r.URL.Path == "/api/users/alice/views":
			_ = json.NewEncoder(w).Encode(map[string]any{"memoViews": st.views})

		case r.Method == http.MethodPost && r.URL.Path == "/api/users/alice/views":
			var v memos.MemoView
			_ = json.NewDecoder(r.Body).Decode(&v)
			st.nextID++
			v.Name = fmt.Sprintf("users/alice/views/v-%d", st.nextID)
			st.views = append(st.views, v)
			_ = json.NewEncoder(w).Encode(v)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func newMockS3Server(objects map[string][]byte, mu *sync.Mutex) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKTEST/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<ListBucketResult/>`))
			return
		}
		if r.Method == http.MethodGet {
			mu.Lock()
			data, ok := objects[r.URL.Path]
			mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(data)
			return
		}
		if r.Method == http.MethodPut {
			data, _ := io.ReadAll(r.Body)
			mu.Lock()
			objects[r.URL.Path] = data
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
}

func TestCloudSyncPushRestoreAndMerge(t *testing.T) {
	// 1. Initial local Memos state with 1 memo, 1 attachment, 1 view.
	st := &mockMemosState{
		memos: []memos.Memo{
			{
				Name:        "memos/m1",
				Content:     "hello #todo",
				Visibility:  "PRIVATE",
				State:       "NORMAL",
				Pinned:      true,
				CreateTime:  "2026-12-27T10:00:00Z",
				UpdateTime:  "2026-12-27T10:05:00Z",
				Attachments: []memos.Attachment{{Name: "attachments/a1", Filename: "pic.png", Type: "image/png"}},
			},
		},
		views: []memos.MemoView{
			{Name: "users/alice/views/v1", Title: "工作", Filter: `"work" in tags`},
		},
		attachments: map[string][]byte{
			"a1": []byte("fake-png-bytes"),
		},
	}
	memosSrv := newMockMemosServer(st)
	defer memosSrv.Close()

	var s3Mu sync.Mutex
	s3Objects := map[string][]byte{}
	s3Srv := newMockS3Server(s3Objects, &s3Mu)
	defer s3Srv.Close()

	cfg := memos.S3BackupConfig{
		Endpoint:        s3Srv.URL,
		Region:          "auto",
		Bucket:          "my-bucket",
		Prefix:          "caca-cloud",
		AccessKeyID:     "AKTEST",
		SecretAccessKey: "SKTEST",
	}

	ctx := context.Background()
	if err := TestConnection(ctx, cfg); err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}

	client := memos.NewClient(memosSrv.URL, "pat_test")
	res1, err := SyncToS3(ctx, client, "users/alice", cfg)
	if err != nil {
		t.Fatalf("initial SyncToS3 failed: %v", err)
	}
	if res1.MemoCount != 1 || res1.AttachmentCount != 1 || res1.ViewCount != 1 {
		t.Fatalf("unexpected sync result: %+v", res1)
	}

	// Verify ONLY the single canonical caca-cloud-latest.zip object exists!
	latestPath := "/my-bucket/caca-cloud/caca-cloud-latest.zip"
	s3Mu.Lock()
	if len(s3Objects) != 1 || len(s3Objects[latestPath]) == 0 {
		t.Fatalf("expected single canonical object at %s, got %d objects", latestPath, len(s3Objects))
	}
	zipBytes := s3Objects[latestPath]
	s3Mu.Unlock()

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("invalid cloud zip: %v", err)
	}
	found := map[string]bool{}
	for _, f := range zr.File {
		found[f.Name] = true
	}
	for _, want := range []string{"manifest.json", "memos.json", "views.json", "attachments/a1_pic.png"} {
		if !found[want] {
			t.Fatalf("missing %s in zip entries %v", want, found)
		}
	}

	// 2. Simulate TOTAL LOCAL DATA LOSS (local Memos wiped!) -> clicking Sync restores everything!
	st.mu.Lock()
	st.memos = nil
	st.views = nil
	st.attachments = map[string][]byte{}
	st.mu.Unlock()

	cfg.SyncedMemos = res1.SyncedMemos
	res2, err := SyncToS3(ctx, client, "users/alice", cfg)
	if err != nil {
		t.Fatalf("restore SyncToS3 failed: %v", err)
	}
	if res2.RestoredCount != 1 || res2.RestoredViews != 1 || res2.MemoCount != 1 || res2.AttachmentCount != 1 {
		t.Fatalf("expected full restore of 1 memo + 1 attachment + 1 view, got %+v", res2)
	}
	st.mu.Lock()
	if len(st.memos) != 1 || st.memos[0].Content != "hello #todo" || !st.memos[0].Pinned || len(st.memos[0].Attachments) != 1 {
		t.Fatalf("unexpected restored local memo: %+v", st.memos)
	}
	if len(st.views) != 1 || st.views[0].Title != "工作" {
		t.Fatalf("unexpected restored local views: %+v", st.views)
	}
	st.mu.Unlock()

	// 3. Simulate intentional deletion of 1 memo when another memo still exists -> propagates to cloud.
	st.mu.Lock()
	st.memos = append(st.memos, memos.Memo{
		Name:       "memos/m2",
		Content:    "keep me",
		Visibility: "PRIVATE",
		State:      "NORMAL",
		CreateTime: "2026-12-27T11:00:00Z",
		UpdateTime: "2026-12-27T11:00:00Z",
	})
	st.mu.Unlock()

	cfg.SyncedMemos = res2.SyncedMemos
	res3, err := SyncToS3(ctx, client, "users/alice", cfg)
	if err != nil || res3.MemoCount != 2 {
		t.Fatalf("expected 2 memos synced, got res=%+v err=%v", res3, err)
	}

	// Delete the first memo intentionally on local server.
	st.mu.Lock()
	st.memos = st.memos[1:]
	st.mu.Unlock()

	cfg.SyncedMemos = res3.SyncedMemos
	res4, err := SyncToS3(ctx, client, "users/alice", cfg)
	if err != nil {
		t.Fatalf("delete-propagation SyncToS3 failed: %v", err)
	}
	if res4.RestoredCount != 0 || res4.MemoCount != 1 {
		t.Fatalf("expected intentional delete to propagate (1 memo left, 0 restored), got %+v", res4)
	}
}
