package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const DefaultRepo = "hagemon/caca"

var githubAPIBase = "https://api.github.com"

type CheckResult struct {
	Checked        bool
	IsLatest       bool
	HasUpdate      bool
	NotModified    bool
	CurrentVersion string
	LatestVersion  string
	ReleaseURL     string
	AssetName      string
	DownloadURL    string
	AssetSize      int64
	ETag           string
	Error          string
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type githubRelease struct {
	TagName string        `json:"tag_name"`
	HTMLURL string        `json:"html_url"`
	Draft   bool          `json:"draft"`
	Assets  []githubAsset `json:"assets"`
}

// Check queries GitHub Releases for the latest version of repo.
func Check(ctx context.Context, currentVersion, repo string) CheckResult {
	return CheckWithETag(ctx, currentVersion, repo, "")
}

// CheckWithETag queries GitHub Releases with an optional ETag for conditional requests.
// When GitHub responds with 304 Not Modified, NotModified is true and no rate-limit quota is consumed.
func CheckWithETag(ctx context.Context, currentVersion, repo, etag string) CheckResult {
	cur := strings.TrimPrefix(strings.TrimSpace(currentVersion), "v")
	if cur == "" {
		cur = "0.1.0"
	}
	repo = strings.TrimSpace(repo)
	if repo == "" {
		repo = DefaultRepo
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	apiURL := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(githubAPIBase, "/"), repo)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return CheckResult{Checked: true, CurrentVersion: cur, LatestVersion: cur, Error: err.Error()}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Caca/"+cur)
	if tag := strings.TrimSpace(etag); tag != "" {
		req.Header.Set("If-None-Match", tag)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return CheckResult{Checked: true, CurrentVersion: cur, LatestVersion: cur, Error: err.Error()}
	}
	defer resp.Body.Close()

	respETag := strings.TrimSpace(resp.Header.Get("ETag"))
	if respETag == "" {
		respETag = strings.TrimSpace(etag)
	}

	if resp.StatusCode == http.StatusNotModified {
		return CheckResult{
			Checked:        true,
			NotModified:    true,
			CurrentVersion: cur,
			ETag:           respETag,
		}
	}

	// 404 means no published releases yet -> treat as up to date.
	if resp.StatusCode == http.StatusNotFound {
		return CheckResult{Checked: true, IsLatest: true, CurrentVersion: cur, LatestVersion: cur, ETag: respETag}
	}
	if resp.StatusCode != http.StatusOK {
		return CheckResult{Checked: true, CurrentVersion: cur, LatestVersion: cur, Error: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return CheckResult{Checked: true, CurrentVersion: cur, LatestVersion: cur, Error: err.Error()}
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if latest == "" || compareSemver(latest, cur) <= 0 {
		shown := latest
		if shown == "" {
			shown = cur
		}
		return CheckResult{
			Checked:        true,
			IsLatest:       true,
			CurrentVersion: cur,
			LatestVersion:  shown,
			ReleaseURL:     rel.HTMLURL,
			ETag:           respETag,
		}
	}

	res := CheckResult{
		Checked:        true,
		HasUpdate:      true,
		CurrentVersion: cur,
		LatestVersion:  latest,
		ReleaseURL:     rel.HTMLURL,
		ETag:           respETag,
	}
	if asset := selectAsset(rel.Assets, runtime.GOOS, runtime.GOARCH); asset != nil {
		res.AssetName = asset.Name
		res.DownloadURL = asset.BrowserDownloadURL
		res.AssetSize = asset.Size
	}
	return res
}

// ResultFromCache builds a CheckResult from cached release metadata against currentVersion.
// Returns Checked=false when latestVersion is empty.
func ResultFromCache(currentVersion, latestVersion, releaseURL, assetName, downloadURL string, assetSize int64, etag string) CheckResult {
	cur := strings.TrimPrefix(strings.TrimSpace(currentVersion), "v")
	if cur == "" {
		cur = "0.1.0"
	}
	latest := strings.TrimPrefix(strings.TrimSpace(latestVersion), "v")
	if latest == "" {
		return CheckResult{}
	}
	if compareSemver(latest, cur) <= 0 {
		return CheckResult{
			Checked:        true,
			IsLatest:       true,
			CurrentVersion: cur,
			LatestVersion:  latest,
			ReleaseURL:     releaseURL,
			ETag:           etag,
		}
	}
	return CheckResult{
		Checked:        true,
		HasUpdate:      true,
		CurrentVersion: cur,
		LatestVersion:  latest,
		ReleaseURL:     releaseURL,
		AssetName:      assetName,
		DownloadURL:    downloadURL,
		AssetSize:      assetSize,
		ETag:           etag,
	}
}

func selectAsset(assets []githubAsset, goos, goarch string) *githubAsset {
	var wantExt string
	var prefer []string
	switch goos {
	case "darwin":
		wantExt = ".dmg"
		if goarch == "arm64" {
			prefer = []string{"arm64", "macos-arm64"}
		} else {
			prefer = []string{"amd64", "x64"}
		}
	case "windows":
		wantExt = ".exe"
		prefer = []string{"windows-amd64", "amd64", "windows"}
	default:
		return nil
	}
	var fallback *githubAsset
	for i := range assets {
		name := strings.ToLower(assets[i].Name)
		if !strings.HasSuffix(name, wantExt) {
			continue
		}
		if fallback == nil {
			fallback = &assets[i]
		}
		for _, tok := range prefer {
			if strings.Contains(name, tok) {
				return &assets[i]
			}
		}
	}
	return fallback
}

func compareSemver(a, b string) int {
	pa := parseVer(a)
	pb := parseVer(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] > pb[i] {
				return 1
			}
			return -1
		}
	}
	return 0
}

func parseVer(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		out[i], _ = strconv.Atoi(parts[i])
	}
	return out
}

// ApplyAndRelaunch downloads the platform release asset and stages an in-place update + relaunch.
func ApplyAndRelaunch(ctx context.Context, downloadURL, assetName string, onProgress func(downloaded, total int64)) error {
	if strings.TrimSpace(downloadURL) == "" {
		return errors.New("未找到当前平台的安装包")
	}
	tmpDir, err := os.MkdirTemp("", "caca-update-*")
	if err != nil {
		return err
	}
	keepTmp := false
	defer func() {
		if !keepTmp {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	name := filepath.Base(strings.TrimSpace(assetName))
	if name == "" || name == "." || name == "/" {
		name = "caca-update.bin"
	}
	dlPath := filepath.Join(tmpDir, name)
	if err := downloadFile(ctx, downloadURL, dlPath, onProgress); err != nil {
		return err
	}

	switch runtime.GOOS {
	case "darwin":
		if err := stageDarwin(tmpDir, dlPath); err != nil {
			return err
		}
		keepTmp = true
		return nil
	case "windows":
		if err := stageWindows(tmpDir, dlPath); err != nil {
			return err
		}
		keepTmp = true
		return nil
	default:
		return errors.New("当前系统请前往 GitHub Release 页面手动更新")
	}
}

func downloadFile(ctx context.Context, rawURL, dstPath string, onProgress func(downloaded, total int64)) error {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Caca-Updater")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 32*1024)
	var lastEmit time.Time
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = f.Close()
				return werr
			}
			downloaded += int64(n)
			if onProgress != nil && (lastEmit.IsZero() || time.Since(lastEmit) >= 80*time.Millisecond) {
				onProgress(downloaded, total)
				lastEmit = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = f.Close()
			return rerr
		}
	}
	if onProgress != nil {
		onProgress(downloaded, total)
	}
	return f.Close()
}

func stageDarwin(tmpDir, dmgPath string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	const marker = ".app/Contents/MacOS/"
	idx := strings.Index(exe, marker)
	if idx < 0 {
		return errors.New("当前不是从 .app 应用包运行")
	}
	bundle := exe[:idx+4]

	mntDir := filepath.Join(tmpDir, "mnt")
	if err := os.MkdirAll(mntDir, 0o755); err != nil {
		return err
	}
	if out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-quiet", "-mountpoint", mntDir, dmgPath).CombinedOutput(); err != nil {
		return fmt.Errorf("hdiutil: %s", strings.TrimSpace(string(out)))
	}
	srcApp := filepath.Join(mntDir, "Caca.app")
	if st, err := os.Stat(srcApp); err != nil || !st.IsDir() {
		_ = exec.Command("hdiutil", "detach", "-quiet", mntDir).Run()
		return errors.New("更新镜像中未找到 Caca.app")
	}

	scriptPath := filepath.Join(tmpDir, "apply.sh")
	script := fmt.Sprintf(`#!/bin/sh
PID=%d
BUNDLE=%s
SRC=%s
MNT=%s
TMPDIR=%s
i=0
while kill -0 "$PID" 2>/dev/null && [ "$i" -lt 150 ]; do
  sleep 0.1
  i=$((i + 1))
done
BAK="${BUNDLE}.old.$$"
if mv "$BUNDLE" "$BAK"; then
  if ditto "$SRC" "$BUNDLE"; then
    rm -rf "$BAK"
  else
    rm -rf "$BUNDLE"
    mv "$BAK" "$BUNDLE"
  fi
fi
hdiutil detach -quiet "$MNT" 2>/dev/null || true
rm -rf "$TMPDIR"
open -n "$BUNDLE"
`, os.Getpid(), shQuote(bundle), shQuote(srcApp), shQuote(mntDir), shQuote(tmpDir))

	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		_ = exec.Command("hdiutil", "detach", "-quiet", mntDir).Run()
		return err
	}
	cmd := exec.Command("/bin/sh", scriptPath)
	if err := cmd.Start(); err != nil {
		_ = exec.Command("hdiutil", "detach", "-quiet", mntDir).Run()
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func stageWindows(tmpDir, downloadedExe string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	staged := exe + ".new"
	data, err := os.ReadFile(downloadedExe)
	if err != nil {
		return err
	}
	if err := os.WriteFile(staged, data, 0o755); err != nil {
		return err
	}
	psPath := filepath.Join(tmpDir, "apply.ps1")
	ps := fmt.Sprintf(`$pidToWait = %d
$exe = %q
$staged = %q
$tmp = %q
try { Wait-Process -Id $pidToWait -Timeout 15 -ErrorAction SilentlyContinue } catch {}
Start-Sleep -Milliseconds 300
$bak = "$exe.old"
try {
  if (Test-Path $bak) { Remove-Item -Force $bak -ErrorAction SilentlyContinue }
  Move-Item -Force $exe $bak
  Move-Item -Force $staged $exe
  Remove-Item -Force $bak -ErrorAction SilentlyContinue
} catch {
  if ((Test-Path $bak) -and -not (Test-Path $exe)) { Move-Item -Force $bak $exe }
}
Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
Start-Process -FilePath $exe
`, os.Getpid(), exe, staged, tmpDir)
	if err := os.WriteFile(psPath, []byte(ps), 0o644); err != nil {
		_ = os.Remove(staged)
		return err
	}
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-File", psPath)
	hideCmdWindow(cmd)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(staged)
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}
