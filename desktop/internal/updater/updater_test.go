package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	if compareSemver("0.2.0", "0.1.0") <= 0 {
		t.Fatal("expected 0.2.0 > 0.1.0")
	}
	if compareSemver("v1.0.0", "1.0.0") != 0 {
		t.Fatal("expected v1.0.0 == 1.0.0")
	}
	if compareSemver("0.1.0", "0.1.1") >= 0 {
		t.Fatal("expected 0.1.0 < 0.1.1")
	}
}

func TestCheckNoRelease404(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	prev := githubAPIBase
	githubAPIBase = srv.URL
	defer func() { githubAPIBase = prev }()

	res := Check(context.Background(), "0.1.0", "hagemon/caca")
	if !res.Checked || !res.IsLatest || res.HasUpdate || res.Error != "" {
		t.Fatalf("expected 404 to report up-to-date, got %+v", res)
	}
}

func TestCheckFindsUpdateAndAsset(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(githubRelease{
			TagName: "v0.3.0",
			HTMLURL: "https://github.com/hagemon/caca/releases/tag/v0.3.0",
			Assets: []githubAsset{
				{Name: "Caca-macos-arm64.dmg", BrowserDownloadURL: "https://example.com/Caca-macos-arm64.dmg", Size: 12345},
				{Name: "Caca-windows-amd64.exe", BrowserDownloadURL: "https://example.com/Caca-windows-amd64.exe", Size: 23456},
			},
		})
	}))
	defer srv.Close()

	prev := githubAPIBase
	githubAPIBase = srv.URL
	defer func() { githubAPIBase = prev }()

	res := Check(context.Background(), "0.1.0", "hagemon/caca")
	if !res.HasUpdate || res.LatestVersion != "0.3.0" {
		t.Fatalf("expected HasUpdate for 0.3.0, got %+v", res)
	}
	if runtime.GOOS == "darwin" && res.AssetName != "Caca-macos-arm64.dmg" {
		t.Fatalf("expected darwin arm64 dmg asset, got %q", res.AssetName)
	}
	if runtime.GOOS == "windows" && res.AssetName != "Caca-windows-amd64.exe" {
		t.Fatalf("expected windows exe asset, got %q", res.AssetName)
	}
}

func TestCheckWithETag304AndCache(t *testing.T) {
	var seenIfNoneMatch string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenIfNoneMatch = r.Header.Get("If-None-Match")
		if seenIfNoneMatch == `"etag-v030"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"etag-v030"`)
		_ = json.NewEncoder(w).Encode(githubRelease{
			TagName: "v0.3.0",
			HTMLURL: "https://github.com/hagemon/caca/releases/tag/v0.3.0",
		})
	}))
	defer srv.Close()

	prev := githubAPIBase
	githubAPIBase = srv.URL
	defer func() { githubAPIBase = prev }()

	first := CheckWithETag(context.Background(), "0.1.7", "hagemon/caca", "")
	if !first.HasUpdate || first.ETag != `"etag-v030"` {
		t.Fatalf("expected update with ETag, got %+v", first)
	}

	second := CheckWithETag(context.Background(), "0.1.7", "hagemon/caca", first.ETag)
	if seenIfNoneMatch != `"etag-v030"` {
		t.Fatalf("expected If-None-Match header, got %q", seenIfNoneMatch)
	}
	if !second.NotModified || second.Error != "" || second.ETag != `"etag-v030"` {
		t.Fatalf("expected 304 NotModified result, got %+v", second)
	}

	cachedNew := ResultFromCache("0.1.7", "0.3.0", first.ReleaseURL, "caca.dmg", "https://example.com/caca.dmg", 1024, first.ETag)
	if !cachedNew.HasUpdate || cachedNew.IsLatest || cachedNew.LatestVersion != "0.3.0" {
		t.Fatalf("expected cached update for 0.1.7 -> 0.3.0, got %+v", cachedNew)
	}

	cachedSame := ResultFromCache("0.3.0", "0.3.0", first.ReleaseURL, "caca.dmg", "https://example.com/caca.dmg", 1024, first.ETag)
	if cachedSame.HasUpdate || !cachedSame.IsLatest {
		t.Fatalf("expected up-to-date when already on 0.3.0, got %+v", cachedSame)
	}
}
