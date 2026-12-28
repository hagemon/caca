package backup

import (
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

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/memos/"):
			memoName := strings.TrimPrefix(r.URL.Path, "/api/")
			next := st.memos[:0]
			for _, m := range st.memos {
				if m.Name != memoName {
					next = append(next, m)
				}
			}
			st.memos = next
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))

		case r.Method == http.MethodGet && r.URL.Path == "/api/users/alice/views":
			_ = json.NewEncoder(w).Encode(map[string]any{"memoViews": st.views})

		case r.Method == http.MethodPost && r.URL.Path == "/api/users/alice/views":
			var v memos.MemoView
			_ = json.NewDecoder(r.Body).Decode(&v)
			st.nextID++
			v.Name = fmt.Sprintf("users/alice/views/v-%d", st.nextID)
			st.views = append(st.views, v)
			_ = json.NewEncoder(w).Encode(v)

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/users/alice/views/"):
			viewName := strings.TrimPrefix(r.URL.Path, "/api/")
			next := st.views[:0]
			for _, v := range st.views {
				if v.Name != viewName {
					next = append(next, v)
				}
			}
			st.views = next
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

type mockS3Store struct {
	mu       sync.Mutex
	objects  map[string][]byte
	putCount map[string]int
}

func newMockS3Server(store *mockS3Store) *httptest.Server {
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
		switch r.Method {
		case http.MethodGet:
			store.mu.Lock()
			data, ok := store.objects[r.URL.Path]
			store.mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(data)
		case http.MethodPut:
			data, _ := io.ReadAll(r.Body)
			store.mu.Lock()
			store.objects[r.URL.Path] = data
			store.putCount[r.URL.Path]++
			store.mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			store.mu.Lock()
			delete(store.objects, r.URL.Path)
			store.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
}

func TestObjectLevelCloudSyncIncrementalAndRestore(t *testing.T) {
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

	s3 := &mockS3Store{
		objects:  map[string][]byte{},
		putCount: map[string]int{},
	}
	s3Srv := newMockS3Server(s3)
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

	// 1. Initial full sync creates per-object files: index.json, memos/m1.md, views/v1.json, attachments/a1_pic.png.
	res1, err := SyncToS3(ctx, client, "users/alice", cfg)
	if err != nil {
		t.Fatalf("SyncToS3 failed: %v", err)
	}
	if res1.UploadedCount != 1 || res1.MemoCount != 1 || res1.AttachmentCount != 1 || res1.ViewCount != 1 {
		t.Fatalf("unexpected res1: %+v", res1)
	}
	for _, wantKey := range []string{
		"/my-bucket/caca-cloud/index.json",
		"/my-bucket/caca-cloud/memos/m1.md",
		"/my-bucket/caca-cloud/views/v1.json",
		"/my-bucket/caca-cloud/attachments/a1_pic.png",
	} {
		if _, ok := s3.objects[wantKey]; !ok {
			t.Fatalf("expected object %s in S3 store, got keys %v", wantKey, s3.objects)
		}
	}

	cfg.MemoSyncMap = res1.MemoSyncMap
	cfg.SyncedMemos = res1.SyncedMemos
	cfg.ViewSyncMap = res1.ViewSyncMap
	cfg.SyncedViews = res1.SyncedViews

	// 2. Second full sync with NO changes transfers ZERO memo/attachment objects!
	prevAttPuts := s3.putCount["/my-bucket/caca-cloud/attachments/a1_pic.png"]
	prevMemoPuts := s3.putCount["/my-bucket/caca-cloud/memos/m1.md"]
	resNoop, err := SyncToS3(ctx, client, "users/alice", cfg)
	if err != nil {
		t.Fatalf("noop SyncToS3 failed: %v", err)
	}
	if resNoop.UploadedCount != 0 || s3.putCount["/my-bucket/caca-cloud/attachments/a1_pic.png"] != prevAttPuts || s3.putCount["/my-bucket/caca-cloud/memos/m1.md"] != prevMemoPuts {
		t.Fatalf("expected zero uploads when unchanged, got uploaded=%d", resNoop.UploadedCount)
	}

	// 3. Single-memo incremental update pushes ONLY memos/m1.md and NEVER re-uploads attachment!
	edited := st.memos[0]
	edited.Content = "hello updated #done"
	edited.UpdateTime = "2026-12-27T10:10:00Z"
	st.memos[0] = edited
	delta, err := SyncSingleMemo(ctx, client, cfg, edited)
	if err != nil {
		t.Fatalf("SyncSingleMemo failed: %v", err)
	}
	if s3.putCount["/my-bucket/caca-cloud/memos/m1.md"] != prevMemoPuts+1 {
		t.Fatalf("expected memos/m1.md to be uploaded once")
	}
	if s3.putCount["/my-bucket/caca-cloud/attachments/a1_pic.png"] != prevAttPuts {
		t.Fatalf("expected existing attachment NOT to be re-uploaded")
	}
	if !strings.Contains(string(s3.objects["/my-bucket/caca-cloud/memos/m1.md"]), "hello updated #done") {
		t.Fatalf("expected updated markdown content in memos/m1.md")
	}
	cfg.MemoSyncMap = delta.MemoSyncMap
	cfg.SyncedMemos = delta.SyncedMemos

	// 4. Simulate TOTAL LOCAL DATA LOSS -> one-way SyncToS3 REFUSES to wipe non-empty cloud (safety guard!),
	// and explicit RestoreFromS3 overwrites server data cleanly and maps new UID back to syncId "m1"!
	st.mu.Lock()
	st.memos = nil
	st.views = nil
	st.attachments = map[string][]byte{}
	st.mu.Unlock()

	if _, err := SyncToS3(ctx, client, "users/alice", cfg); err != ErrServerEmptyProtected {
		t.Fatalf("expected ErrServerEmptyProtected when server is empty and cloud has data, got %v", err)
	}

	// Put a stale memo on server to verify RestoreFromS3 overwrites server data cleanly!
	st.mu.Lock()
	st.memos = []memos.Memo{{Name: "memos/stale", Content: "stale data", State: "NORMAL"}}
	st.mu.Unlock()

	resRestore, err := RestoreFromS3(ctx, client, "users/alice", cfg)
	if err != nil {
		t.Fatalf("RestoreFromS3 failed: %v", err)
	}
	if resRestore.RestoredCount != 1 || resRestore.RestoredViews != 1 {
		t.Fatalf("expected 1 memo + 1 view restored, got %+v", resRestore)
	}
	st.mu.Lock()
	if len(st.memos) != 1 || st.memos[0].Content != "hello updated #done" || !st.memos[0].Pinned || len(st.memos[0].Attachments) != 1 {
		t.Fatalf("unexpected restored memo: %+v", st.memos)
	}
	restoredName := st.memos[0].Name
	st.mu.Unlock()
	if resRestore.MemoSyncMap[restoredName] != "m1" {
		t.Fatalf("expected restored memo %q to map back to syncId 'm1', got %q", restoredName, resRestore.MemoSyncMap[restoredName])
	}

	// 5. Deleting a single memo deletes ONLY memos/m1.md on cloud!
	cfg.MemoSyncMap = resRestore.MemoSyncMap
	cfg.SyncedMemos = resRestore.SyncedMemos
	if _, err := DeleteSingleMemo(ctx, cfg, restoredName); err != nil {
		t.Fatalf("DeleteSingleMemo failed: %v", err)
	}
	if _, stillThere := s3.objects["/my-bucket/caca-cloud/memos/m1.md"]; stillThere {
		t.Fatal("expected memos/m1.md to be deleted from cloud")
	}
}
