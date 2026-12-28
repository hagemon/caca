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
	"maps"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"caca/internal/memos"
)

const (
	indexFilename        = "index.json"
	legacyCloudZipName   = "caca-cloud-latest.zip"
	legacyBackupZipName  = "caca-backup-latest.zip"
	currentIndexVersion  = 2
)

var (
	errS3NotFound          = errors.New("s3 object not found")
	ErrServerEmptyProtected = errors.New("当前服务器没有笔记，但云端已有数据；为防止误清空已跳过同步，如需恢复请点击「从云端恢复」")
)

// CloudMemoMeta is the lightweight index entry for one memo object (memos/<syncId>.md).
type CloudMemoMeta struct {
	SyncID      string   `json:"syncId"`
	Name        string   `json:"name"`
	CreateTime  string   `json:"createTime"`
	UpdateTime  string   `json:"updateTime"`
	State       string   `json:"state"`
	ContentHash string   `json:"contentHash"`
	Attachments []string `json:"attachments,omitempty"`
}

// CloudViewMeta is the lightweight index entry for one custom view object (views/<syncId>.json).
type CloudViewMeta struct {
	SyncID string `json:"syncId"`
	Title  string `json:"title"`
	Filter string `json:"filter"`
}

// CloudIndex lives at <prefix>/index.json and enables fast incremental object diffing.
type CloudIndex struct {
	Version     int                      `json:"version"`
	UpdatedAt   string                   `json:"updatedAt"`
	Memos       map[string]CloudMemoMeta `json:"memos"`
	Views       map[string]CloudViewMeta `json:"views"`
	Attachments map[string]int           `json:"attachments"` // attKey -> byte size
}

type cloudAttachmentRef struct {
	Key      string `json:"key"`
	Filename string `json:"filename"`
	Type     string `json:"type"`
}

type cloudMemoObject struct {
	SyncID      string
	Name        string
	CreateTime  string
	UpdateTime  string
	Visibility  string
	State       string
	Pinned      bool
	Attachments []cloudAttachmentRef
	Content     string
}

// Result describes a completed full object-level cloud reconciliation.
type Result struct {
	MemoCount          int
	ArchivedCount      int
	ViewCount          int
	AttachmentCount    int
	UploadedCount      int
	RestoredCount      int
	UpdatedLocalCount  int
	DeletedRemoteCount int
	RestoredViews      int
	SyncedAt           time.Time
	SyncedMemos        map[string]string
	MemoSyncMap        map[string]string
	ViewSyncMap        map[string]string
	SyncedViews        map[string]bool
}

// DeltaResult carries updated local sync mappings after a single-object push/delete.
type DeltaResult struct {
	SyncID      string
	SyncedAt    time.Time
	MemoSyncMap map[string]string
	SyncedMemos map[string]string
	ViewSyncMap map[string]string
	SyncedViews map[string]bool
}

type s3Conn struct {
	endpoint  string
	bucket    string
	region    string
	prefix    string
	accessKey string
	secretKey string
}

func newS3Conn(cfg memos.S3BackupConfig) (s3Conn, error) {
	endpoint, bucket, region, err := validateS3Config(cfg)
	if err != nil {
		return s3Conn{}, err
	}
	return s3Conn{
		endpoint:  endpoint,
		bucket:    bucket,
		region:    region,
		prefix:    strings.Trim(strings.TrimSpace(cfg.Prefix), "/"),
		accessKey: strings.TrimSpace(cfg.AccessKeyID),
		secretKey: strings.TrimSpace(cfg.SecretAccessKey),
	}, nil
}

func (c s3Conn) key(parts ...string) string {
	joined := path.Join(parts...)
	if c.prefix == "" {
		return joined
	}
	return c.prefix + "/" + joined
}

func newEmptyIndex() *CloudIndex {
	return &CloudIndex{
		Version:     currentIndexVersion,
		Memos:       map[string]CloudMemoMeta{},
		Views:       map[string]CloudViewMeta{},
		Attachments: map[string]int{},
	}
}

func ensureIndexMaps(idx *CloudIndex) *CloudIndex {
	if idx == nil {
		return newEmptyIndex()
	}
	if idx.Version == 0 {
		idx.Version = currentIndexVersion
	}
	if idx.Memos == nil {
		idx.Memos = map[string]CloudMemoMeta{}
	}
	if idx.Views == nil {
		idx.Views = map[string]CloudViewMeta{}
	}
	if idx.Attachments == nil {
		idx.Attachments = map[string]int{}
	}
	return idx
}

// TestConnection verifies credentials and bucket access using a SigV4-signed GET request.
func TestConnection(ctx context.Context, cfg memos.S3BackupConfig) error {
	conn, err := newS3Conn(cfg)
	if err != nil {
		return err
	}
	u := fmt.Sprintf("%s/%s?list-type=2&max-keys=1", conn.endpoint, escapePathSegment(conn.bucket))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	signRequestV4(req, nil, conn.region, conn.accessKey, conn.secretKey, time.Now().UTC())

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

// SyncSingleMemo incrementally uploads ONLY one modified memo object (<prefix>/memos/<syncId>.md),
// uploads any new attachments not yet present in cloud, and updates <prefix>/index.json.
func SyncSingleMemo(ctx context.Context, client *memos.Client, cfg memos.S3BackupConfig, m memos.Memo) (DeltaResult, error) {
	conn, err := newS3Conn(cfg)
	if err != nil {
		return DeltaResult{}, err
	}
	if strings.TrimSpace(m.Name) == "" {
		return DeltaResult{}, fmt.Errorf("empty memo name")
	}

	idx, _, err := fetchIndex(ctx, conn)
	if err != nil {
		return DeltaResult{}, err
	}

	memoMap := cloneStringMap(cfg.MemoSyncMap)
	syncedMemos := cloneStringMap(cfg.SyncedMemos)

	syncID := resolveMemoSyncID(m, memoMap)
	memoMap[m.Name] = syncID

	// Upload only new attachments missing from cloud index.
	attRefs := make([]cloudAttachmentRef, 0, len(m.Attachments))
	attKeys := make([]string, 0, len(m.Attachments))
	for _, att := range m.Attachments {
		k := attachmentObjectKey(att)
		attRefs = append(attRefs, cloudAttachmentRef{
			Key:      k,
			Filename: att.Filename,
			Type:     att.Type,
		})
		attKeys = append(attKeys, k)
		if _, exists := idx.Attachments[k]; !exists {
			raw, _, ferr := client.FetchBinary(ctx, client.AttachmentURL(att))
			if ferr == nil && len(raw) > 0 {
				ct := att.Type
				if ct == "" {
					ct = "application/octet-stream"
				}
				if perr := putS3Object(ctx, conn, conn.key("attachments", k), raw, ct); perr != nil {
					return DeltaResult{}, perr
				}
				idx.Attachments[k] = len(raw)
			}
		}
	}

	obj := memoToCloudObject(syncID, m, attRefs)
	mdBytes := encodeMemoMarkdown(obj)
	if err := putS3Object(ctx, conn, conn.key("memos", syncID+".md"), mdBytes, "text/markdown; charset=utf-8"); err != nil {
		return DeltaResult{}, err
	}

	now := time.Now()
	idx.Memos[syncID] = CloudMemoMeta{
		SyncID:      syncID,
		Name:        m.Name,
		CreateTime:  m.CreateTime,
		UpdateTime:  m.UpdateTime,
		State:       normalizedState(m.State),
		ContentHash: computeMemoHash(m, attKeys),
		Attachments: attKeys,
	}
	idx.UpdatedAt = now.UTC().Format(time.RFC3339)

	if err := putIndex(ctx, conn, idx); err != nil {
		return DeltaResult{}, err
	}

	syncedMemos[syncID] = m.UpdateTime
	return DeltaResult{
		SyncID:      syncID,
		SyncedAt:    now,
		MemoSyncMap: memoMap,
		SyncedMemos: syncedMemos,
		ViewSyncMap: cloneStringMap(cfg.ViewSyncMap),
		SyncedViews: cloneBoolMap(cfg.SyncedViews),
	}, nil
}

// DeleteSingleMemo deletes ONLY the removed memo object (<prefix>/memos/<syncId>.md) and updates index.json.
func DeleteSingleMemo(ctx context.Context, cfg memos.S3BackupConfig, memoName string) (DeltaResult, error) {
	conn, err := newS3Conn(cfg)
	if err != nil {
		return DeltaResult{}, err
	}

	memoMap := cloneStringMap(cfg.MemoSyncMap)
	syncedMemos := cloneStringMap(cfg.SyncedMemos)

	syncID := memoMap[memoName]
	if syncID == "" {
		syncID = sanitizeFile(strings.TrimPrefix(memoName, "memos/"))
	}
	delete(memoMap, memoName)
	delete(syncedMemos, syncID)

	if err := deleteS3Object(ctx, conn, conn.key("memos", syncID+".md")); err != nil && !errors.Is(err, errS3NotFound) {
		return DeltaResult{}, err
	}

	idx, existed, err := fetchIndex(ctx, conn)
	if err != nil {
		return DeltaResult{}, err
	}
	now := time.Now()
	if existed {
		if _, ok := idx.Memos[syncID]; ok {
			delete(idx.Memos, syncID)
			idx.UpdatedAt = now.UTC().Format(time.RFC3339)
			if err := putIndex(ctx, conn, idx); err != nil {
				return DeltaResult{}, err
			}
		}
	}

	return DeltaResult{
		SyncID:      syncID,
		SyncedAt:    now,
		MemoSyncMap: memoMap,
		SyncedMemos: syncedMemos,
		ViewSyncMap: cloneStringMap(cfg.ViewSyncMap),
		SyncedViews: cloneBoolMap(cfg.SyncedViews),
	}, nil
}

// SyncSingleView uploads ONLY one modified custom view object (<prefix>/views/<syncId>.json) and updates index.json.
func SyncSingleView(ctx context.Context, cfg memos.S3BackupConfig, v memos.MemoView) (DeltaResult, error) {
	conn, err := newS3Conn(cfg)
	if err != nil {
		return DeltaResult{}, err
	}

	idx, _, err := fetchIndex(ctx, conn)
	if err != nil {
		return DeltaResult{}, err
	}

	viewMap := cloneStringMap(cfg.ViewSyncMap)
	syncedViews := cloneBoolMap(cfg.SyncedViews)

	syncID := resolveViewSyncID(v, viewMap)
	if v.Name != "" {
		viewMap[v.Name] = syncID
	}

	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return DeltaResult{}, err
	}
	if err := putS3Object(ctx, conn, conn.key("views", syncID+".json"), raw, "application/json"); err != nil {
		return DeltaResult{}, err
	}

	now := time.Now()
	idx.Views[syncID] = CloudViewMeta{
		SyncID: syncID,
		Title:  v.Title,
		Filter: v.Filter,
	}
	idx.UpdatedAt = now.UTC().Format(time.RFC3339)
	if err := putIndex(ctx, conn, idx); err != nil {
		return DeltaResult{}, err
	}
	syncedViews[syncID] = true

	return DeltaResult{
		SyncID:      syncID,
		SyncedAt:    now,
		MemoSyncMap: cloneStringMap(cfg.MemoSyncMap),
		SyncedMemos: cloneStringMap(cfg.SyncedMemos),
		ViewSyncMap: viewMap,
		SyncedViews: syncedViews,
	}, nil
}

// DeleteSingleView removes ONLY one custom view object (<prefix>/views/<syncId>.json) and updates index.json.
func DeleteSingleView(ctx context.Context, cfg memos.S3BackupConfig, viewName string) (DeltaResult, error) {
	conn, err := newS3Conn(cfg)
	if err != nil {
		return DeltaResult{}, err
	}

	viewMap := cloneStringMap(cfg.ViewSyncMap)
	syncedViews := cloneBoolMap(cfg.SyncedViews)

	syncID := viewMap[viewName]
	if syncID == "" {
		parts := strings.Split(viewName, "/")
		syncID = sanitizeFile(parts[len(parts)-1])
	}
	delete(viewMap, viewName)
	delete(syncedViews, syncID)

	if err := deleteS3Object(ctx, conn, conn.key("views", syncID+".json")); err != nil && !errors.Is(err, errS3NotFound) {
		return DeltaResult{}, err
	}

	idx, existed, err := fetchIndex(ctx, conn)
	if err != nil {
		return DeltaResult{}, err
	}
	now := time.Now()
	if existed {
		if _, ok := idx.Views[syncID]; ok {
			delete(idx.Views, syncID)
			idx.UpdatedAt = now.UTC().Format(time.RFC3339)
			if err := putIndex(ctx, conn, idx); err != nil {
				return DeltaResult{}, err
			}
		}
	}

	return DeltaResult{
		SyncID:      syncID,
		SyncedAt:    now,
		MemoSyncMap: cloneStringMap(cfg.MemoSyncMap),
		SyncedMemos: cloneStringMap(cfg.SyncedMemos),
		ViewSyncMap: viewMap,
		SyncedViews: syncedViews,
	}, nil
}

// SyncToS3 performs a strictly ONE-WAY incremental object mirror from Memos Server -> S3/R2:
//   - Reads lightweight index.json first.
//   - Safety guard: refuses to wipe non-empty cloud data if the Memos server is unexpectedly empty.
//   - Only PUTs memos/views that are new or changed on Memos (and never re-uploads existing attachments).
//   - DELETEs remote objects that no longer exist on Memos so S3 mirrors the server cleanly.
//   - NEVER modifies or writes back to the Memos server.
func SyncToS3(ctx context.Context, client *memos.Client, userName string, cfg memos.S3BackupConfig) (Result, error) {
	conn, err := newS3Conn(cfg)
	if err != nil {
		return Result{}, err
	}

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

	idx, idxExisted, err := fetchIndex(ctx, conn)
	if err != nil {
		return Result{}, fmt.Errorf("读取云端索引失败: %w", err)
	}

	// Safety guard: never wipe non-empty cloud mirror if server is empty (e.g. wiped DB).
	if len(localMemos) == 0 && len(idx.Memos) > 0 {
		return Result{}, ErrServerEmptyProtected
	}

	memoMap := cloneStringMap(cfg.MemoSyncMap)
	viewMap := cloneStringMap(cfg.ViewSyncMap)
	var res Result
	indexDirty := !idxExisted

	// Map each server memo to its stable syncId.
	localBySyncID := make(map[string]memos.Memo, len(localMemos))
	for _, lm := range localMemos {
		sid := resolveMemoSyncID(lm, memoMap)
		for k, meta := range idx.Memos {
			if meta.Name == lm.Name {
				sid = k
				break
			}
		}
		memoMap[lm.Name] = sid
		localBySyncID[sid] = lm
	}

	// 1. Delete remote memo objects no longer present on Memos server.
	cloudIDs := make([]string, 0, len(idx.Memos))
	for sid := range idx.Memos {
		cloudIDs = append(cloudIDs, sid)
	}
	sort.Strings(cloudIDs)
	for _, sid := range cloudIDs {
		if _, exists := localBySyncID[sid]; !exists {
			if derr := deleteS3Object(ctx, conn, conn.key("memos", sid+".md")); derr != nil && !errors.Is(derr, errS3NotFound) {
				return Result{}, fmt.Errorf("删除云端笔记失败: %w", derr)
			}
			delete(idx.Memos, sid)
			res.DeletedRemoteCount++
			indexDirty = true
		}
	}

	// 2. Upload ONLY new or modified server memos (and never re-upload existing attachments).
	for sid, lm := range localBySyncID {
		attKeys := memoAttachmentKeys(lm)
		localHash := computeMemoHash(lm, attKeys)
		if existing, ok := idx.Memos[sid]; ok && existing.ContentHash == localHash {
			continue
		}

		attRefs := make([]cloudAttachmentRef, 0, len(lm.Attachments))
		for _, att := range lm.Attachments {
			k := attachmentObjectKey(att)
			attRefs = append(attRefs, cloudAttachmentRef{
				Key:      k,
				Filename: att.Filename,
				Type:     att.Type,
			})
			if _, exists := idx.Attachments[k]; !exists {
				raw, _, ferr := client.FetchBinary(ctx, client.AttachmentURL(att))
				if ferr == nil && len(raw) > 0 {
					ct := att.Type
					if ct == "" {
						ct = "application/octet-stream"
					}
					if perr := putS3Object(ctx, conn, conn.key("attachments", k), raw, ct); perr != nil {
						return Result{}, fmt.Errorf("上传附件失败: %w", perr)
					}
					idx.Attachments[k] = len(raw)
					indexDirty = true
				}
			}
		}

		obj := memoToCloudObject(sid, lm, attRefs)
		if perr := putS3Object(ctx, conn, conn.key("memos", sid+".md"), encodeMemoMarkdown(obj), "text/markdown; charset=utf-8"); perr != nil {
			return Result{}, fmt.Errorf("上传笔记失败: %w", perr)
		}
		idx.Memos[sid] = CloudMemoMeta{
			SyncID:      sid,
			Name:        lm.Name,
			CreateTime:  lm.CreateTime,
			UpdateTime:  lm.UpdateTime,
			State:       normalizedState(lm.State),
			ContentHash: localHash,
			Attachments: attKeys,
		}
		res.UploadedCount++
		indexDirty = true
	}

	// 3. One-way mirror custom views (Memos -> S3).
	localViewBySyncID := make(map[string]memos.MemoView, len(localViews))
	for _, lv := range localViews {
		sid := resolveViewSyncID(lv, viewMap)
		for k, meta := range idx.Views {
			if viewKey(memos.MemoView{Title: meta.Title, Filter: meta.Filter}) == viewKey(lv) {
				sid = k
				break
			}
		}
		if lv.Name != "" {
			viewMap[lv.Name] = sid
		}
		localViewBySyncID[sid] = lv
	}

	for sid := range idx.Views {
		if _, exists := localViewBySyncID[sid]; !exists {
			_ = deleteS3Object(ctx, conn, conn.key("views", sid+".json"))
			delete(idx.Views, sid)
			indexDirty = true
		}
	}

	for sid, lv := range localViewBySyncID {
		if existing, ok := idx.Views[sid]; ok && existing.Title == lv.Title && existing.Filter == lv.Filter {
			continue
		}
		raw, _ := json.MarshalIndent(lv, "", "  ")
		if perr := putS3Object(ctx, conn, conn.key("views", sid+".json"), raw, "application/json"); perr != nil {
			return Result{}, fmt.Errorf("上传视图失败: %w", perr)
		}
		idx.Views[sid] = CloudViewMeta{
			SyncID: sid,
			Title:  lv.Title,
			Filter: lv.Filter,
		}
		indexDirty = true
	}

	// 4. Write index.json ONLY if anything changed.
	now := time.Now()
	if indexDirty {
		idx.UpdatedAt = now.UTC().Format(time.RFC3339)
		if err := putIndex(ctx, conn, idx); err != nil {
			return Result{}, fmt.Errorf("更新云端索引失败: %w", err)
		}
	}

	finalSyncedMemos := make(map[string]string, len(localBySyncID))
	finalMemoMap := make(map[string]string, len(localBySyncID))
	for sid, lm := range localBySyncID {
		finalSyncedMemos[sid] = lm.UpdateTime
		if lm.Name != "" {
			finalMemoMap[lm.Name] = sid
		}
	}
	finalSyncedViews := make(map[string]bool, len(localViewBySyncID))
	finalViewMap := make(map[string]string, len(localViewBySyncID))
	for sid, lv := range localViewBySyncID {
		finalSyncedViews[sid] = true
		if lv.Name != "" {
			finalViewMap[lv.Name] = sid
		}
	}

	res.MemoCount = len(normalMemos)
	res.ArchivedCount = len(archivedMemos)
	res.ViewCount = len(localViewBySyncID)
	res.AttachmentCount = len(idx.Attachments)
	res.SyncedAt = now
	res.SyncedMemos = finalSyncedMemos
	res.MemoSyncMap = finalMemoMap
	res.ViewSyncMap = finalViewMap
	res.SyncedViews = finalSyncedViews
	return res, nil
}

// RestoreFromS3 explicitly overwrites the current Memos server with the dataset stored on S3/R2.
// Intended for disaster recovery when Memos server data is lost.
func RestoreFromS3(ctx context.Context, client *memos.Client, userName string, cfg memos.S3BackupConfig) (Result, error) {
	conn, err := newS3Conn(cfg)
	if err != nil {
		return Result{}, err
	}

	idx, idxExisted, err := fetchIndex(ctx, conn)
	if err != nil {
		return Result{}, fmt.Errorf("读取云端索引失败: %w", err)
	}

	// Fallback to legacy ZIP if no object-level index exists yet.
	if !idxExisted {
		if err := clearServerData(ctx, client, userName); err != nil {
			return Result{}, err
		}
		mCnt, vCnt, zerr := tryRestoreFromLegacyZip(ctx, conn, client, userName)
		if zerr != nil {
			return Result{}, fmt.Errorf("云端暂无可恢复的数据")
		}
		return Result{
			RestoredCount: mCnt,
			RestoredViews: vCnt,
			MemoCount:     mCnt,
			ViewCount:     vCnt,
			SyncedAt:      time.Now(),
		}, nil
	}

	if len(idx.Memos) == 0 && len(idx.Views) == 0 {
		return Result{}, fmt.Errorf("云端暂无可恢复的数据")
	}

	// 1. Download all cloud objects FIRST (fail fast before touching server data!).
	cloudIDs := make([]string, 0, len(idx.Memos))
	for sid := range idx.Memos {
		cloudIDs = append(cloudIDs, sid)
	}
	sort.Strings(cloudIDs)

	memoObjs := make([]cloudMemoObject, 0, len(cloudIDs))
	for _, sid := range cloudIDs {
		rawMD, gerr := getS3Object(ctx, conn, conn.key("memos", sid+".md"))
		if errors.Is(gerr, errS3NotFound) {
			continue
		}
		if gerr != nil {
			return Result{}, fmt.Errorf("读取云端笔记 %s 失败: %w", sid, gerr)
		}
		memoObjs = append(memoObjs, decodeMemoMarkdown(sid, rawMD))
	}

	viewIDs := make([]string, 0, len(idx.Views))
	for sid := range idx.Views {
		viewIDs = append(viewIDs, sid)
	}
	sort.Strings(viewIDs)

	type cloudViewPair struct {
		sid  string
		view memos.MemoView
	}
	viewObjs := make([]cloudViewPair, 0, len(viewIDs))
	for _, sid := range viewIDs {
		meta := idx.Views[sid]
		var cv memos.MemoView
		if rawV, gerr := getS3Object(ctx, conn, conn.key("views", sid+".json")); gerr == nil {
			_ = json.Unmarshal(rawV, &cv)
		}
		if cv.Title == "" {
			cv.Title = meta.Title
			cv.Filter = meta.Filter
		}
		if strings.TrimSpace(cv.Title) != "" && strings.TrimSpace(cv.Filter) != "" {
			viewObjs = append(viewObjs, cloudViewPair{sid: sid, view: cv})
		}
	}

	// 2. Overwrite: clear current server memos & views so no duplicates or stale records remain.
	if err := clearServerData(ctx, client, userName); err != nil {
		return Result{}, err
	}

	// 3. Re-create every memo (with original date, visibility, pinned, archived state, and attachments).
	memoMap := map[string]string{}
	syncedMemos := map[string]string{}
	restoredNormal := 0
	restoredArchived := 0
	for _, obj := range memoObjs {
		created, rerr := restoreCloudObjectToServer(ctx, conn, client, obj)
		if rerr != nil {
			return Result{}, fmt.Errorf("恢复笔记失败: %w", rerr)
		}
		memoMap[created.Name] = obj.SyncID
		syncedMemos[obj.SyncID] = created.UpdateTime
		if meta, ok := idx.Memos[obj.SyncID]; ok {
			meta.Name = created.Name
			idx.Memos[obj.SyncID] = meta
		}
		if obj.State == "ARCHIVED" {
			restoredArchived++
		} else {
			restoredNormal++
		}
	}

	// 4. Re-create every custom view.
	viewMap := map[string]string{}
	syncedViews := map[string]bool{}
	restoredViews := 0
	if userName != "" {
		for _, pair := range viewObjs {
			if createdV, cerr := client.CreateMemoView(ctx, userName, memos.MemoView{
				Title:  pair.view.Title,
				Filter: pair.view.Filter,
				Icon:   pair.view.Icon,
			}); cerr == nil {
				if createdV.Name != "" {
					viewMap[createdV.Name] = pair.sid
				}
				syncedViews[pair.sid] = true
				restoredViews++
			}
		}
	}

	now := time.Now()
	idx.UpdatedAt = now.UTC().Format(time.RFC3339)
	_ = putIndex(ctx, conn, idx)

	return Result{
		MemoCount:       restoredNormal,
		ArchivedCount:   restoredArchived,
		ViewCount:       restoredViews,
		AttachmentCount: len(idx.Attachments),
		RestoredCount:   restoredNormal + restoredArchived,
		RestoredViews:   restoredViews,
		SyncedAt:        now,
		SyncedMemos:     syncedMemos,
		MemoSyncMap:     memoMap,
		ViewSyncMap:     viewMap,
		SyncedViews:     syncedViews,
	}, nil
}

func clearServerData(ctx context.Context, client *memos.Client, userName string) error {
	normal, err := fetchAllMemos(ctx, client, "NORMAL")
	if err != nil {
		return fmt.Errorf("读取当前服务器数据失败: %w", err)
	}
	archived, err := fetchAllMemos(ctx, client, "ARCHIVED")
	if err != nil {
		return fmt.Errorf("读取当前归档数据失败: %w", err)
	}
	for _, m := range append(normal, archived...) {
		if m.Name != "" {
			if derr := client.DeleteMemo(ctx, m.Name); derr != nil {
				return fmt.Errorf("清空当前服务器数据失败: %w", derr)
			}
		}
	}
	if userName != "" {
		if views, verr := client.ListMemoViews(ctx, userName); verr == nil {
			for _, v := range views {
				if v.Name != "" {
					_ = client.DeleteMemoView(ctx, v.Name)
				}
			}
		}
	}
	return nil
}

func fetchIndex(ctx context.Context, conn s3Conn) (*CloudIndex, bool, error) {
	raw, err := getS3Object(ctx, conn, conn.key(indexFilename))
	if errors.Is(err, errS3NotFound) {
		return newEmptyIndex(), false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var idx CloudIndex
	if uerr := json.Unmarshal(raw, &idx); uerr != nil {
		return newEmptyIndex(), false, nil
	}
	return ensureIndexMaps(&idx), true, nil
}

func putIndex(ctx context.Context, conn s3Conn, idx *CloudIndex) error {
	raw, err := json.MarshalIndent(ensureIndexMaps(idx), "", "  ")
	if err != nil {
		return err
	}
	return putS3Object(ctx, conn, conn.key(indexFilename), raw, "application/json")
}

func memoToCloudObject(syncID string, m memos.Memo, attRefs []cloudAttachmentRef) cloudMemoObject {
	vis := m.Visibility
	if vis == "" {
		vis = "PRIVATE"
	}
	return cloudMemoObject{
		SyncID:      syncID,
		Name:        m.Name,
		CreateTime:  m.CreateTime,
		UpdateTime:  m.UpdateTime,
		Visibility:  vis,
		State:       normalizedState(m.State),
		Pinned:      m.Pinned,
		Attachments: attRefs,
		Content:     m.Content,
	}
}

// encodeMemoMarkdown encodes a single memo into a human-readable Markdown file with exact frontmatter.
func encodeMemoMarkdown(o cloudMemoObject) []byte {
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.WriteString("syncId: " + o.SyncID + "\n")
	sb.WriteString("name: " + o.Name + "\n")
	sb.WriteString("created: " + o.CreateTime + "\n")
	sb.WriteString("updated: " + o.UpdateTime + "\n")
	sb.WriteString("visibility: " + o.Visibility + "\n")
	sb.WriteString("state: " + normalizedState(o.State) + "\n")
	sb.WriteString("pinned: " + strconv.FormatBool(o.Pinned) + "\n")
	if len(o.Attachments) > 0 {
		if b, err := json.Marshal(o.Attachments); err == nil {
			sb.WriteString("attachments: " + string(b) + "\n")
		}
	}
	sb.WriteString("---\n\n")
	sb.WriteString(o.Content)
	if !strings.HasSuffix(o.Content, "\n") {
		sb.WriteByte('\n')
	}
	return []byte(sb.String())
}

// decodeMemoMarkdown parses a single memo Markdown object back into exact fields + body.
func decodeMemoMarkdown(fallbackSyncID string, raw []byte) cloudMemoObject {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	obj := cloudMemoObject{
		SyncID:     fallbackSyncID,
		Visibility: "PRIVATE",
		State:      "NORMAL",
	}
	if !strings.HasPrefix(text, "---\n") {
		obj.Content = strings.TrimSuffix(text, "\n")
		return obj
	}
	rest := text[4:]
	endIdx := strings.Index(rest, "\n---\n")
	if endIdx < 0 {
		obj.Content = strings.TrimSuffix(text, "\n")
		return obj
	}
	header := rest[:endIdx]
	body := rest[endIdx+5:]
	body = strings.TrimPrefix(body, "\n")
	body = strings.TrimSuffix(body, "\n")
	obj.Content = body

	for _, line := range strings.Split(header, "\n") {
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:colon])
		v := strings.TrimSpace(line[colon+1:])
		switch k {
		case "syncId":
			if v != "" {
				obj.SyncID = v
			}
		case "name":
			obj.Name = v
		case "created":
			obj.CreateTime = v
		case "updated":
			obj.UpdateTime = v
		case "visibility":
			if v != "" {
				obj.Visibility = v
			}
		case "state":
			if v != "" {
				obj.State = v
			}
		case "pinned":
			obj.Pinned = v == "true"
		case "attachments":
			var refs []cloudAttachmentRef
			if err := json.Unmarshal([]byte(v), &refs); err == nil {
				obj.Attachments = refs
			}
		}
	}
	return obj
}

func restoreCloudObjectToServer(ctx context.Context, conn s3Conn, client *memos.Client, obj cloudMemoObject) (memos.Memo, error) {
	vis := obj.Visibility
	if vis == "" {
		vis = "PRIVATE"
	}
	created, err := client.CreateMemo(ctx, memos.Memo{
		Content:    obj.Content,
		Visibility: vis,
		State:      "NORMAL",
		CreateTime: obj.CreateTime,
	})
	if err != nil {
		return memos.Memo{}, err
	}

	var uploaded []memos.Attachment
	for _, ref := range obj.Attachments {
		raw, gerr := getS3Object(ctx, conn, conn.key("attachments", ref.Key))
		if gerr != nil || len(raw) == 0 {
			continue
		}
		ct := ref.Type
		if ct == "" {
			ct = "application/octet-stream"
		}
		if up, uerr := client.CreateAttachmentBytes(ctx, ref.Filename, ct, raw); uerr == nil {
			uploaded = append(uploaded, up)
		}
	}
	if len(uploaded) > 0 {
		_ = client.SetMemoAttachments(ctx, created.Name, uploaded)
		created.Attachments = uploaded
	}

	var mask []string
	upd := memos.Memo{Name: created.Name}
	if obj.Pinned {
		upd.Pinned = true
		created.Pinned = true
		mask = append(mask, "pinned")
	}
	if obj.State == "ARCHIVED" {
		upd.State = "ARCHIVED"
		created.State = "ARCHIVED"
		mask = append(mask, "state")
	}
	if len(mask) > 0 {
		if u, uerr := client.UpdateMemo(ctx, upd, mask); uerr == nil && u.Name != "" {
			u.Attachments = created.Attachments
			created = u
		}
	}
	return created, nil
}

func updateLocalMemoFromCloudObj(ctx context.Context, conn s3Conn, client *memos.Client, lm memos.Memo, obj cloudMemoObject) (memos.Memo, error) {
	vis := obj.Visibility
	if vis == "" {
		vis = lm.Visibility
	}
	state := normalizedState(obj.State)
	updated, err := client.UpdateMemo(ctx, memos.Memo{
		Name:       lm.Name,
		Content:    obj.Content,
		Visibility: vis,
		Pinned:     obj.Pinned,
		State:      state,
	}, []string{"content", "visibility", "pinned", "state"})
	if err != nil {
		return memos.Memo{}, err
	}

	if len(obj.Attachments) > 0 {
		existingFiles := map[string]bool{}
		for _, a := range lm.Attachments {
			existingFiles[a.Filename] = true
		}
		finalAtts := append([]memos.Attachment(nil), lm.Attachments...)
		changed := false
		for _, ref := range obj.Attachments {
			if existingFiles[ref.Filename] {
				continue
			}
			raw, gerr := getS3Object(ctx, conn, conn.key("attachments", ref.Key))
			if gerr != nil || len(raw) == 0 {
				continue
			}
			ct := ref.Type
			if ct == "" {
				ct = "application/octet-stream"
			}
			if up, uerr := client.CreateAttachmentBytes(ctx, ref.Filename, ct, raw); uerr == nil {
				finalAtts = append(finalAtts, up)
				changed = true
			}
		}
		if changed {
			_ = client.SetMemoAttachments(ctx, lm.Name, finalAtts)
		}
		updated.Attachments = finalAtts
	}
	return updated, nil
}

// tryRestoreFromLegacyZip seamlessly recovers data from older ZIP-based backups when upgrading to object-level sync.
func tryRestoreFromLegacyZip(ctx context.Context, conn s3Conn, client *memos.Client, userName string) (int, int, error) {
	rawZip, err := getS3Object(ctx, conn, conn.key(legacyCloudZipName))
	if errors.Is(err, errS3NotFound) {
		rawZip, err = getS3Object(ctx, conn, conn.key(legacyBackupZipName))
	}
	if err != nil || len(rawZip) == 0 {
		return 0, 0, err
	}
	zr, err := zip.NewReader(bytes.NewReader(rawZip), int64(len(rawZip)))
	if err != nil {
		return 0, 0, err
	}
	var oldMemos []memos.Memo
	var oldViews []memos.MemoView
	attMap := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		switch {
		case f.Name == "memos.json":
			_ = json.Unmarshal(data, &oldMemos)
		case f.Name == "views.json":
			_ = json.Unmarshal(data, &oldViews)
		case strings.HasPrefix(f.Name, "attachments/"):
			attMap[strings.TrimPrefix(f.Name, "attachments/")] = data
		}
	}

	restoredM := 0
	for _, cm := range oldMemos {
		vis := cm.Visibility
		if vis == "" {
			vis = "PRIVATE"
		}
		created, cerr := client.CreateMemo(ctx, memos.Memo{
			Content:    cm.Content,
			Visibility: vis,
			State:      "NORMAL",
			CreateTime: cm.CreateTime,
		})
		if cerr != nil {
			continue
		}
		var uploaded []memos.Attachment
		for _, att := range cm.Attachments {
			k := attachmentObjectKey(att)
			if raw, ok := attMap[k]; ok && len(raw) > 0 {
				ct := att.Type
				if ct == "" {
					ct = "application/octet-stream"
				}
				if up, uerr := client.CreateAttachmentBytes(ctx, att.Filename, ct, raw); uerr == nil {
					uploaded = append(uploaded, up)
				}
			}
		}
		if len(uploaded) > 0 {
			_ = client.SetMemoAttachments(ctx, created.Name, uploaded)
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
		restoredM++
	}

	restoredV := 0
	if userName != "" {
		for _, cv := range oldViews {
			if strings.TrimSpace(cv.Title) == "" || strings.TrimSpace(cv.Filter) == "" {
				continue
			}
			if _, cerr := client.CreateMemoView(ctx, userName, memos.MemoView{
				Title:  cv.Title,
				Filter: cv.Filter,
				Icon:   cv.Icon,
			}); cerr == nil {
				restoredV++
			}
		}
	}
	return restoredM, restoredV, nil
}

func resolveMemoSyncID(m memos.Memo, memoMap map[string]string) string {
	if sid := strings.TrimSpace(memoMap[m.Name]); sid != "" {
		return sid
	}
	uid := sanitizeFile(strings.TrimPrefix(m.Name, "memos/"))
	if uid != "" && uid != "file" {
		return uid
	}
	return sha256Hex([]byte(memoFingerprint(m)))[:16]
}

func resolveViewSyncID(v memos.MemoView, viewMap map[string]string) string {
	if v.Name != "" {
		if sid := strings.TrimSpace(viewMap[v.Name]); sid != "" {
			return sid
		}
		parts := strings.Split(v.Name, "/")
		if last := sanitizeFile(parts[len(parts)-1]); last != "" && last != "file" {
			return last
		}
	}
	return sha256Hex([]byte(viewKey(v)))[:16]
}

func attachmentObjectKey(att memos.Attachment) string {
	return fmt.Sprintf("%s_%s", sanitizeFile(att.UID()), sanitizeFile(att.Filename))
}

func memoAttachmentKeys(m memos.Memo) []string {
	if len(m.Attachments) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m.Attachments))
	for _, att := range m.Attachments {
		keys = append(keys, attachmentObjectKey(att))
	}
	sort.Strings(keys)
	return keys
}

func computeMemoHash(m memos.Memo, attKeys []string) string {
	sortedAtts := append([]string(nil), attKeys...)
	sort.Strings(sortedAtts)
	payload := fmt.Sprintf("%s|%s|%s|%v|%s|%s",
		strings.TrimSpace(m.Content),
		m.Visibility,
		normalizedState(m.State),
		m.Pinned,
		m.CreateTime,
		strings.Join(sortedAtts, ","),
	)
	return sha256Hex([]byte(payload))[:24]
}

func normalizedState(st string) string {
	if st == "ARCHIVED" {
		return "ARCHIVED"
	}
	return "NORMAL"
}

func memoFingerprint(m memos.Memo) string {
	ts := m.CreateTime
	if t := m.CreatedAt(); !t.IsZero() {
		ts = t.UTC().Truncate(time.Second).Format(time.RFC3339)
	}
	return ts + "|" + strings.TrimSpace(m.Content)
}

func isTimestampNewer(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)
	if errA != nil {
		return false
	}
	if errB != nil {
		return true
	}
	return ta.After(tb.Add(time.Second))
}

func viewKey(v memos.MemoView) string {
	return strings.TrimSpace(v.Title) + "||" + strings.TrimSpace(v.Filter)
}

func cloneStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return map[string]string{}
	}
	return maps.Clone(m)
}

func cloneBoolMap(m map[string]bool) map[string]bool {
	if len(m) == 0 {
		return map[string]bool{}
	}
	return maps.Clone(m)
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

func getS3Object(ctx context.Context, conn s3Conn, key string) ([]byte, error) {
	keyPath := escapeS3Key(key)
	target := fmt.Sprintf("%s/%s/%s", conn.endpoint, escapePathSegment(conn.bucket), keyPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	signRequestV4(req, nil, conn.region, conn.accessKey, conn.secretKey, time.Now().UTC())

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

func putS3Object(ctx context.Context, conn s3Conn, key string, data []byte, contentType string) error {
	keyPath := escapeS3Key(key)
	target := fmt.Sprintf("%s/%s/%s", conn.endpoint, escapePathSegment(conn.bucket), keyPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(data))
	req.Header.Set("Content-Type", contentType)
	signRequestV4(req, data, conn.region, conn.accessKey, conn.secretKey, time.Now().UTC())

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

func deleteS3Object(ctx context.Context, conn s3Conn, key string) error {
	keyPath := escapeS3Key(key)
	target := fmt.Sprintf("%s/%s/%s", conn.endpoint, escapePathSegment(conn.bucket), keyPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, target, nil)
	if err != nil {
		return err
	}
	signRequestV4(req, nil, conn.region, conn.accessKey, conn.secretKey, time.Now().UTC())

	hc := &http.Client{Timeout: 30 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errS3NotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("S3 DELETE HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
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
