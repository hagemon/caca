package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"caca/internal/memos"
)

func TestSyncToS3AndVerifyZip(t *testing.T) {
	// Mock Memos server
	memosSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/memos" && r.URL.Query().Get("state") == "NORMAL":
			_, _ = w.Write([]byte(`{"memos":[{"name":"memos/m1","content":"hello #todo","visibility":"PRIVATE","state":"NORMAL","createTime":"2026-12-27T10:00:00Z","attachments":[{"name":"attachments/a1","filename":"pic.png","type":"image/png"}]}]}`))
		case r.URL.Path == "/api/memos" && r.URL.Query().Get("state") == "ARCHIVED":
			_, _ = w.Write([]byte(`{"memos":[]}`))
		case r.URL.Path == "/api/users/alice/views":
			_, _ = w.Write([]byte(`{"memoViews":[{"name":"users/alice/views/v1","title":"工作","filter":"\"work\" in tags"}]}`))
		case strings.HasPrefix(r.URL.Path, "/file/attachments/a1"):
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("fake-png-bytes"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer memosSrv.Close()

	// Mock S3 endpoint checking SigV4 headers and capturing uploaded ZIP bytes
	var mu sync.Mutex
	uploads := map[string][]byte{}
	s3Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKTEST/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<ListBucketResult/>`))
			return
		}
		if r.Method == http.MethodPut {
			data, _ := io.ReadAll(r.Body)
			mu.Lock()
			uploads[r.URL.Path] = data
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
	defer s3Srv.Close()

	cfg := memos.S3BackupConfig{
		Endpoint:        s3Srv.URL,
		Region:          "auto",
		Bucket:          "my-bucket",
		Prefix:          "caca-backups",
		AccessKeyID:     "AKTEST",
		SecretAccessKey: "SKTEST",
	}

	ctx := context.Background()
	if err := TestConnection(ctx, cfg); err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}

	client := memos.NewClient(memosSrv.URL, "pat_test")
	res, err := SyncToS3(ctx, client, "users/alice", cfg)
	if err != nil {
		t.Fatalf("SyncToS3 failed: %v", err)
	}
	if res.MemoCount != 1 || res.AttachmentCount != 1 || res.ViewCount != 1 {
		t.Fatalf("unexpected backup result: %+v", res)
	}

	latestPath := "/my-bucket/caca-backups/caca-backup-latest.zip"
	mu.Lock()
	zipBytes := uploads[latestPath]
	mu.Unlock()
	if len(zipBytes) == 0 {
		t.Fatalf("expected upload at %s, got keys %v", latestPath, uploads)
	}

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("invalid backup zip: %v", err)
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
}
