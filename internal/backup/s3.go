package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

// Result describes a completed backup upload to S3-compatible storage.
type Result struct {
	ObjectKey       string
	LatestKey       string
	MemoCount       int
	ArchivedCount   int
	ViewCount       int
	AttachmentCount int
	ArchiveBytes    int
	SyncedAt        time.Time
}

// TestConnection verifies credentials and bucket access using a SigV4-signed HEAD/GET request.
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

// SyncToS3 exports all memos (normal + archived), saved views, and attachment binaries
// into a portable ZIP archive and uploads it to the configured S3-compatible bucket.
func SyncToS3(ctx context.Context, client *memos.Client, userName string, cfg memos.S3BackupConfig) (Result, error) {
	endpoint, bucket, region, err := validateS3Config(cfg)
	if err != nil {
		return Result{}, err
	}

	normalMemos, err := fetchAllMemos(ctx, client, "NORMAL")
	if err != nil {
		return Result{}, fmt.Errorf("导出备忘录失败: %w", err)
	}
	archivedMemos, err := fetchAllMemos(ctx, client, "ARCHIVED")
	if err != nil {
		return Result{}, fmt.Errorf("导出归档备忘录失败: %w", err)
	}
	views, _ := client.ListMemoViews(ctx, userName)

	allMemos := make([]memos.Memo, 0, len(normalMemos)+len(archivedMemos))
	allMemos = append(allMemos, normalMemos...)
	allMemos = append(allMemos, archivedMemos...)

	now := time.Now()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// 1. Metadata & full JSON export
	meta := map[string]any{
		"exportedAt":    now.UTC().Format(time.RFC3339),
		"serverUrl":     client.BaseURL(),
		"user":          userName,
		"normalCount":   len(normalMemos),
		"archivedCount": len(archivedMemos),
		"viewCount":     len(views),
	}
	if err := writeJSONEntry(zw, "manifest.json", meta); err != nil {
		return Result{}, err
	}
	if err := writeJSONEntry(zw, "memos.json", allMemos); err != nil {
		return Result{}, err
	}
	if err := writeJSONEntry(zw, "views.json", views); err != nil {
		return Result{}, err
	}

	// 2. Human-readable Markdown files per memo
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
			return Result{}, err
		}

		for _, att := range m.Attachments {
			if att.Name != "" && !seenAtt[att.Name] {
				seenAtt[att.Name] = true
				attsToFetch = append(attsToFetch, att)
			}
		}
	}

	// 3. Attachment binaries
	attCount := 0
	for _, att := range attsToFetch {
		raw, _, err := client.FetchBinary(ctx, client.AttachmentURL(att))
		if err != nil || len(raw) == 0 {
			continue
		}
		entryName := fmt.Sprintf("attachments/%s_%s", sanitizeFile(att.UID()), sanitizeFile(att.Filename))
		if err := writeBytesEntry(zw, entryName, raw); err != nil {
			return Result{}, err
		}
		attCount++
	}

	if err := zw.Close(); err != nil {
		return Result{}, err
	}
	archive := buf.Bytes()

	prefix := strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	tsName := fmt.Sprintf("caca-backup-%s.zip", now.Format("20060102-150405"))
	latestName := "caca-backup-latest.zip"
	objectKey := tsName
	latestKey := latestName
	if prefix != "" {
		objectKey = prefix + "/" + tsName
		latestKey = prefix + "/" + latestName
	}

	if err := putS3Object(ctx, endpoint, bucket, region, cfg.AccessKeyID, cfg.SecretAccessKey, objectKey, archive, "application/zip"); err != nil {
		return Result{}, err
	}
	if err := putS3Object(ctx, endpoint, bucket, region, cfg.AccessKeyID, cfg.SecretAccessKey, latestKey, archive, "application/zip"); err != nil {
		return Result{}, err
	}

	return Result{
		ObjectKey:       objectKey,
		LatestKey:       latestKey,
		MemoCount:       len(normalMemos),
		ArchivedCount:   len(archivedMemos),
		ViewCount:       len(views),
		AttachmentCount: attCount,
		ArchiveBytes:    len(archive),
		SyncedAt:        now,
	}, nil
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
