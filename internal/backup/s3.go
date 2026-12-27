package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"caca/internal/memos"
)

const (
	cloudLatestFilename  = "caca-cloud-latest.zip"
	legacyLatestFilename = "caca-backup-latest.zip"
)

var errS3NotFound = errors.New("s3 object not found")

// Result describes a completed two-way cloud sync with S3-compatible storage.
type Result struct {
	ObjectKey         string
	LatestKey         string
	MemoCount         int
	ArchivedCount     int
	ViewCount         int
	AttachmentCount   int
	RestoredCount     int
	UpdatedLocalCount int
	RestoredViews     int
	ArchiveBytes      int
	SyncedAt          time.Time
	SyncedMemos       map[string]string
}

type cloudSnapshot struct {
	Memos       []memos.Memo
	Views       []memos.MemoView
	Attachments map[string][]byte // entry basename "uid_filename" -> raw bytes
}

// TestConnection verifies credentials and bucket access using a SigV4-signed GET request.
func TestConnection(ctx context.Context, cfg memos.S3BackupConfig) error {
	endpoint, bucket, region, err := validateS3Config(cfg)
	if err != nil {
		return err
	}
	u := fmt.Sprintf("%s/%s?list-type=2&max-keys=1", endpoint, escapePathSegment(bucket))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	signRequestV4(req, nil, region, cfg.AccessKeyID, cfg.SecretAccessKey, time.Now().UTC())

	hc := &http.Client{Timeout: 15 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("S3 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// SyncToS3 performs a 3-way cloud sync between the Memos server and a single canonical
// latest dataset (<prefix>/caca-cloud-latest.zip) stored in S3-compatible storage:
//   - If local Memos data is empty/lost or missing memos from cloud, restores them (including attachments & views).
//   - If both sides have a memo, keeps the version with the newer UpdateTime.
//   - Propagates intentional local deletions when local DB is non-empty and cloud has not changed since last sync.
//   - Writes back the single canonical latest dataset so cloud always holds one up-to-date source of truth.
func SyncToS3(ctx context.Context, client *memos.Client, userName string, cfg memos.S3BackupConfig) (Result, error) {
	endpoint, bucket, region, err := validateS3Config(cfg)
	if err != nil {
		return Result{}, err
	}

	// 1. Read current local state from Memos server.
	normalMemos, err := fetchAllMemos(ctx, client, "NORMAL")
	if err != nil {
		return Result{}, fmt.Errorf("读取备忘录失败: %w", err)
	}
	archivedMemos, err := fetchAllMemos(ctx, client, "ARCHIVED")
	if err != nil {
		return Result{}, fmt.Errorf("读取归档备忘录失败: %w", err)
	}
	localViews, _ := client.ListMemoViews(ctx, userName)

	localMemos := make([]memos.Memo, 0, len(normalMemos)+len(archivedMemos))
	localMemos = append(localMemos, normalMemos...)
	localMemos = append(localMemos, archivedMemos...)

	prefix := strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	latestKey := joinS3Key(prefix, cloudLatestFilename)
	legacyKey := joinS3Key(prefix, legacyLatestFilename)

	// 2. Fetch existing canonical cloud snapshot (fallback to legacy backup key if present).
	var remote *cloudSnapshot
	rawCloud, getErr := getS3Object(ctx, endpoint, bucket, region, cfg.AccessKeyID, cfg.SecretAccessKey, latestKey)
	if errors.Is(getErr, errS3NotFound) {
		rawCloud, getErr = getS3Object(ctx, endpoint, bucket, region, cfg.AccessKeyID, cfg.SecretAccessKey, legacyKey)
	}
	if getErr != nil && !errors.Is(getErr, errS3NotFound) {
		return Result{}, fmt.Errorf("读取云端数据失败: %w", getErr)
	}
	if len(rawCloud) > 0 {
		snap, parseErr := parseCloudZip(rawCloud)
		if parseErr != nil {
			return Result{}, fmt.Errorf("解析云端数据失败: %w", parseErr)
		}
		remote = snap
	}

	// 3. Reconcile remote -> local (restore missing & pull newer updates).
	restoredCount := 0
	updatedLocalCount := 0
	restoredViews := 0

	if remote != nil {
		localByName := make(map[string]memos.Memo, len(localMemos))
		localByFP := make(map[string]memos.Memo, len(localMemos))
		for _, m := range localMemos {
			if m.Name != "" {
				localByName[m.Name] = m
			}
			localByFP[memoFingerprint(m)] = m
		}

		localWasEmpty := len(localMemos) == 0
		prevSynced := cfg.SyncedMemos

		for _, cm := range remote.Memos {
			lm, exists := localByName[cm.Name]
			if !exists {
				lm, exists = localByFP[memoFingerprint(cm)]
			}

			if !exists {
				// Decide restore vs intentional local delete.
				shouldRestore := localWasEmpty || len(prevSynced) == 0
				if !shouldRestore {
					prevUpdated, wasSynced := prevSynced[cm.Name]
					if !wasSynced {
						shouldRestore = true
					} else if cm.UpdateTime != "" && prevUpdated != "" && cm.UpdateTime != prevUpdated {
						// Cloud was updated after our last sync -> restore newer cloud version.
						shouldRestore = true
					}
				}
				if !shouldRestore {
					continue
				}

				if err := restoreMemoToServer(ctx, client, cm, remote.Attachments); err != nil {
					return Result{}, fmt.Errorf("从云端恢复备忘录失败: %w", err)
				}
				restoredCount++
				continue
			}

			// Both local and cloud have this memo -> if cloud is strictly newer and differs, update local.
			if isCloudMemoNewer(cm, lm) && memoDiffers(cm, lm) {
				if err := updateLocalMemoFromCloud(ctx, client, lm, cm, remote.Attachments); err != nil {
					return Result{}, fmt.Errorf("从云端更新备忘录失败: %w", err)
				}
				updatedLocalCount++
			}
		}

		// Restore missing custom views from cloud.
		if userName != "" && len(remote.Views) > 0 {
			existingViews := make(map[string]bool, len(localViews))
			for _, v := range localViews {
				existingViews[viewKey(v)] = true
			}
			for _, cv := range remote.Views {
				if strings.TrimSpace(cv.Title) == "" || strings.TrimSpace(cv.Filter) == "" {
					continue
				}
				if existingViews[viewKey(cv)] {
					continue
				}
				if _, err := client.CreateMemoView(ctx, userName, memos.MemoView{
					Title:  cv.Title,
					Filter: cv.Filter,
					Icon:   cv.Icon,
				}); err == nil {
					restoredViews++
					existingViews[viewKey(cv)] = true
				}
			}
		}
	}

	// 4. If we restored or updated local data, re-fetch canonical local state before writing back to cloud.
	if restoredCount > 0 || updatedLocalCount > 0 || restoredViews > 0 {
		normalMemos, err = fetchAllMemos(ctx, client, "NORMAL")
		if err != nil {
			return Result{}, fmt.Errorf("刷新备忘录失败: %w", err)
		}
		archivedMemos, err = fetchAllMemos(ctx, client, "ARCHIVED")
		if err != nil {
			return Result{}, fmt.Errorf("刷新归档备忘录失败: %w", err)
		}
		localViews, _ = client.ListMemoViews(ctx, userName)
		localMemos = make([]memos.Memo, 0, len(normalMemos)+len(archivedMemos))
		localMemos = append(localMemos, normalMemos...)
		localMemos = append(localMemos, archivedMemos...)
	}

	// 5. Build and upload the single canonical latest cloud snapshot.
	now := time.Now()
	archive, attCount, err := buildCloudZip(ctx, client, userName, now, normalMemos, archivedMemos, localMemos, localViews)
	if err != nil {
		return Result{}, err
	}

	if err := putS3Object(ctx, endpoint, bucket, region, cfg.AccessKeyID, cfg.SecretAccessKey, latestKey, archive, "application/zip"); err != nil {
		return Result{}, err
	}

	syncedMap := make(map[string]string, len(localMemos))
	for _, m := range localMemos {
		if m.Name != "" {
			syncedMap[m.Name] = m.UpdateTime
		}
	}

	return Result{
		ObjectKey:         latestKey,
		LatestKey:         latestKey,
		MemoCount:         len(normalMemos),
		ArchivedCount:     len(archivedMemos),
		ViewCount:         len(localViews),
		AttachmentCount:   attCount,
		RestoredCount:     restoredCount,
		UpdatedLocalCount: updatedLocalCount,
		RestoredViews:     restoredViews,
		ArchiveBytes:      len(archive),
		SyncedAt:          now,
		SyncedMemos:       syncedMap,
	}, nil
}

func buildCloudZip(
	ctx context.Context,
	client *memos.Client,
	userName string,
	now time.Time,
	normalMemos, archivedMemos, allMemos []memos.Memo,
	views []memos.MemoView,
) ([]byte, int, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	meta := map[string]any{
		"syncedAt":      now.UTC().Format(time.RFC3339),
		"serverUrl":     client.BaseURL(),
		"user":          userName,
		"normalCount":   len(normalMemos),
		"archivedCount": len(archivedMemos),
		"viewCount":     len(views),
	}
	if err := writeJSONEntry(zw, "manifest.json", meta); err != nil {
		return nil, 0, err
	}
	if err := writeJSONEntry(zw, "memos.json", allMemos); err != nil {
		return nil, 0, err
	}
	if err := writeJSONEntry(zw, "views.json", views); err != nil {
		return nil, 0, err
	}

	seenAtt := map[string]bool{}
	var attsToFetch []memos.Attachment
	for _, m := range allMemos {
		uid := strings.TrimPrefix(m.Name, "memos/")
		datePrefix := "undated"
		if t := m.CreatedAt(); !t.IsZero() {
			datePrefix = t.Format("2006-01-02")
		}
		dir := "markdown"
		if m.State == "ARCHIVED" {
			dir = "markdown-archived"
		}
		mdName := fmt.Sprintf("%s/%s_%s.md", dir, datePrefix, sanitizeFile(uid))
		var sb strings.Builder
		sb.WriteString("---\n")
		sb.WriteString(fmt.Sprintf("name: %s\n", m.Name))
		sb.WriteString(fmt.Sprintf("created: %s\n", m.CreateTime))
		sb.WriteString(fmt.Sprintf("updated: %s\n", m.UpdateTime))
		sb.WriteString(fmt.Sprintf("visibility: %s\n", m.Visibility))
		sb.WriteString(fmt.Sprintf("pinned: %v\n", m.Pinned))
		sb.WriteString("---\n\n")
		sb.WriteString(m.Content)
		sb.WriteString("\n")
		if err := writeBytesEntry(zw, mdName, []byte(sb.String())); err != nil {
			return nil, 0, err
		}

		for _, att := range m.Attachments {
			if att.Name != "" && !seenAtt[att.Name] {
				seenAtt[att.Name] = true
				attsToFetch = append(attsToFetch, att)
			}
		}
	}

	attCount := 0
	for _, att := range attsToFetch {
		raw, _, err := client.FetchBinary(ctx, client.AttachmentURL(att))
		if err != nil || len(raw) == 0 {
			continue
		}
		entryName := attachmentZipEntry(att)
		if err := writeBytesEntry(zw, entryName, raw); err != nil {
			return nil, 0, err
		}
		attCount++
	}

	if err := zw.Close(); err != nil {
		return nil, 0, err
	}
	return buf.Bytes(), attCount, nil
}

func attachmentZipEntry(att memos.Attachment) string {
	return fmt.Sprintf("attachments/%s_%s", sanitizeFile(att.UID()), sanitizeFile(att.Filename))
}

func parseCloudZip(raw []byte) (*cloudSnapshot, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	snap := &cloudSnapshot{
		Attachments: map[string][]byte{},
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, rerr := io.ReadAll(rc)
		_ = rc.Close()
		if rerr != nil {
			return nil, rerr
		}
		switch {
		case f.Name == "memos.json":
			_ = json.Unmarshal(data, &snap.Memos)
		case f.Name == "views.json":
			_ = json.Unmarshal(data, &snap.Views)
		case strings.HasPrefix(f.Name, "attachments/"):
			snap.Attachments[f.Name] = data
		}
	}
	return snap, nil
}

func restoreMemoToServer(ctx context.Context, client *memos.Client, cm memos.Memo, attBytes map[string][]byte) error {
	vis := cm.Visibility
	if vis == "" {
		vis = "PRIVATE"
	}
	payload := memos.Memo{
		Content:    cm.Content,
		Visibility: vis,
		State:      "NORMAL",
		CreateTime: cm.CreateTime,
	}
	created, err := client.CreateMemo(ctx, payload)
	if err != nil {
		return err
	}

	if len(cm.Attachments) > 0 {
		var uploaded []memos.Attachment
		for _, att := range cm.Attachments {
			if raw, ok := attBytes[attachmentZipEntry(att)]; ok && len(raw) > 0 {
				ct := att.Type
				if ct == "" {
					ct = "application/octet-stream"
				}
				up, uerr := client.CreateAttachmentBytes(ctx, att.Filename, ct, raw)
				if uerr == nil {
					uploaded = append(uploaded, up)
				}
			}
		}
		if len(uploaded) > 0 {
			_ = client.SetMemoAttachments(ctx, created.Name, uploaded)
		}
	}

	var mask []string
	upd := memos.Memo{Name: created.Name}
	if cm.Pinned {
		upd.Pinned = true
		mask = append(mask, "pinned")
	}
	if cm.State == "ARCHIVED" {
		upd.State = "ARCHIVED"
		mask = append(mask, "state")
	}
	if len(mask) > 0 {
		_, _ = client.UpdateMemo(ctx, upd, mask)
	}
	return nil
}

func updateLocalMemoFromCloud(ctx context.Context, client *memos.Client, lm, cm memos.Memo, attBytes map[string][]byte) error {
	vis := cm.Visibility
	if vis == "" {
		vis = lm.Visibility
	}
	state := cm.State
	if state == "" {
		state = lm.State
	}
	_, err := client.UpdateMemo(ctx, memos.Memo{
		Name:       lm.Name,
		Content:    cm.Content,
		Visibility: vis,
		Pinned:     cm.Pinned,
		State:      state,
	}, []string{"content", "visibility", "pinned", "state"})
	if err != nil {
		return err
	}

	// Re-upload any cloud attachments missing on local memo.
	if len(cm.Attachments) > 0 {
		localAttNames := map[string]bool{}
		for _, a := range lm.Attachments {
			localAttNames[a.Filename] = true
		}
		finalAtts := append([]memos.Attachment(nil), lm.Attachments...)
		changed := false
		for _, att := range cm.Attachments {
			if localAttNames[att.Filename] {
				continue
			}
			if raw, ok := attBytes[attachmentZipEntry(att)]; ok && len(raw) > 0 {
				ct := att.Type
				if ct == "" {
					ct = "application/octet-stream"
				}
				if up, uerr := client.CreateAttachmentBytes(ctx, att.Filename, ct, raw); uerr == nil {
					finalAtts = append(finalAtts, up)
					changed = true
				}
			}
		}
		if changed {
			_ = client.SetMemoAttachments(ctx, lm.Name, finalAtts)
		}
	}
	return nil
}

func memoFingerprint(m memos.Memo) string {
	ts := m.CreateTime
	if t := m.CreatedAt(); !t.IsZero() {
		ts = t.UTC().Truncate(time.Second).Format(time.RFC3339)
	}
	return ts + "|" + strings.TrimSpace(m.Content)
}

func isCloudMemoNewer(cm, lm memos.Memo) bool {
	ct := cm.UpdatedAt()
	lt := lm.UpdatedAt()
	if ct.IsZero() {
		return false
	}
	if lt.IsZero() {
		return true
	}
	return ct.After(lt.Add(time.Second))
}

func memoDiffers(a, b memos.Memo) bool {
	return strings.TrimSpace(a.Content) != strings.TrimSpace(b.Content) ||
		a.Visibility != b.Visibility ||
		a.Pinned != b.Pinned ||
		a.State != b.State
}

func viewKey(v memos.MemoView) string {
	return strings.TrimSpace(v.Title) + "||" + strings.TrimSpace(v.Filter)
}

func joinS3Key(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "/" + name
}

func fetchAllMemos(ctx context.Context, client *memos.Client, state string) ([]memos.Memo, error) {
	var all []memos.Memo
	tok := ""
	for page := 0; page < 100; page++ {
		resp, err := client.ListMemos(ctx, memos.ListMemosOptions{
			PageSize:  200,
			PageToken: tok,
			Filter:    "parent == null",
			OrderBy:   "create_time desc",
			State:     state,
		})
		if err != nil {
			return nil, err
		}
		all = append(all, resp.Memos...)
		if resp.NextPageToken == "" {
			break
		}
		tok = resp.NextPageToken
	}
	return all, nil
}

func writeJSONEntry(zw *zip.Writer, name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeBytesEntry(zw, name, b)
}

func writeBytesEntry(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func sanitizeFile(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "/", "_")
	s = strings.ReplaceAll(s, "\\", "_")
	s = strings.ReplaceAll(s, "..", "_")
	if s == "" {
		return "file"
	}
	return s
}

func validateS3Config(cfg memos.S3BackupConfig) (endpoint, bucket, region string, err error) {
	endpoint = memos.NormalizeServerURL(cfg.Endpoint)
	bucket = strings.Trim(strings.TrimSpace(cfg.Bucket), "/")
	region = strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "auto"
	}
	if endpoint == "" {
		return "", "", "", fmt.Errorf("请填写 S3 Endpoint")
	}
	if bucket == "" {
		return "", "", "", fmt.Errorf("请填写 Bucket 名称")
	}
	if strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretAccessKey) == "" {
		return "", "", "", fmt.Errorf("请填写 Access Key 与 Secret Key")
	}
	return endpoint, bucket, region, nil
}

func getS3Object(ctx context.Context, endpoint, bucket, region, accessKey, secretKey, key string) ([]byte, error) {
	keyPath := escapeS3Key(key)
	target := fmt.Sprintf("%s/%s/%s", endpoint, escapePathSegment(bucket), keyPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	signRequestV4(req, nil, region, accessKey, secretKey, time.Now().UTC())

	hc := &http.Client{Timeout: 60 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errS3NotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("S3 GET HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return io.ReadAll(resp.Body)
}

func putS3Object(ctx context.Context, endpoint, bucket, region, accessKey, secretKey, key string, data []byte, contentType string) error {
	keyPath := escapeS3Key(key)
	target := fmt.Sprintf("%s/%s/%s", endpoint, escapePathSegment(bucket), keyPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(data))
	req.Header.Set("Content-Type", contentType)
	signRequestV4(req, data, region, accessKey, secretKey, time.Now().UTC())

	hc := &http.Client{Timeout: 60 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("S3 PUT HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// signRequestV4 applies standard AWS Signature Version 4 signing (works with AWS S3, R2, MinIO, OSS, B2, etc.).
func signRequestV4(req *http.Request, payload []byte, region, accessKey, secretKey string, now time.Time) {
	amzDate := now.UTC().Format("20060102T150405Z")
	dateStamp := now.UTC().Format("20060102")
	payloadHash := sha256Hex(payload)

	req.Header.Set("Host", req.URL.Host)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	canonicalURI := req.URL.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalQuery := canonicalizeQuery(req.URL.Query())

	headerKeys := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	if ct := req.Header.Get("Content-Type"); ct != "" {
		headerKeys = append(headerKeys, "content-type")
	}
	sort.Strings(headerKeys)

	var canonHeaders strings.Builder
	for _, k := range headerKeys {
		val := req.Header.Get(k)
		if k == "host" {
			val = req.URL.Host
		}
		canonHeaders.WriteString(k)
		canonHeaders.WriteByte(':')
		canonHeaders.WriteString(strings.TrimSpace(val))
		canonHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(headerKeys, ";")

	canonicalReq := strings.Join([]string{
		req.Method,
		canonicalURI,
		canonicalQuery,
		canonHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		sha256Hex([]byte(canonicalReq)),
	}, "\n")

	signingKey := deriveSigningKey(secretKey, dateStamp, region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	authHeader := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		strings.TrimSpace(accessKey),
		credentialScope,
		signedHeaders,
		signature,
	)
	req.Header.Set("Authorization", authHeader)
}

func deriveSigningKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+strings.TrimSpace(secret)), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func canonicalizeQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vals := append([]string(nil), q[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			parts = append(parts, awsURIEncode(k)+"="+awsURIEncode(v))
		}
	}
	return strings.Join(parts, "&")
}

func escapeS3Key(key string) string {
	cleaned := strings.TrimLeft(path.Clean("/"+key), "/")
	segs := strings.Split(cleaned, "/")
	for i, seg := range segs {
		segs[i] = escapePathSegment(seg)
	}
	return strings.Join(segs, "/")
}

func escapePathSegment(s string) string {
	return awsURIEncode(s)
}

func awsURIEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteString(fmt.Sprintf("%%%02X", c))
		}
	}
	return b.String()
}
