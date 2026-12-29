package memos

import (
	"encoding/json"
	"strings"
	"time"
)

// S3BackupConfig stores S3-compatible object-level cloud sync settings and ID mappings.
type S3BackupConfig struct {
	Endpoint        string            `json:"endpoint"`
	Region          string            `json:"region"`
	Bucket          string            `json:"bucket"`
	Prefix          string            `json:"prefix"`
	AccessKeyID     string            `json:"accessKeyId"`
	SecretAccessKey string            `json:"secretAccessKey"`
	LastSyncTime    string            `json:"lastSyncTime,omitempty"`
	LastSyncSummary string            `json:"lastSyncSummary,omitempty"`
	SyncedMemos     map[string]string `json:"syncedMemos,omitempty"` // syncId -> updateTime from last sync
	MemoSyncMap     map[string]string `json:"memoSyncMap,omitempty"` // localMemoName -> syncId
	ViewSyncMap     map[string]string `json:"viewSyncMap,omitempty"` // localViewName -> syncId
	SyncedViews     map[string]bool   `json:"syncedViews,omitempty"` // syncId -> true
}

// IsConfigured reports whether minimum S3 endpoint credentials are present for cloud sync.
func (c S3BackupConfig) IsConfigured() bool {
	return strings.TrimSpace(c.Endpoint) != "" &&
		strings.TrimSpace(c.Bucket) != "" &&
		strings.TrimSpace(c.AccessKeyID) != "" &&
		strings.TrimSpace(c.SecretAccessKey) != ""
}

// InstanceS3Config matches s3Config inside GET /api/instance/settings/STORAGE.
type InstanceS3Config struct {
	Endpoint    string `json:"endpoint"`
	Region      string `json:"region"`
	Bucket      string `json:"bucket"`
	AccessKeyID string `json:"accessKeyId"`
}

// InstanceStorageEntry matches one entry in storageSetting.storages.
type InstanceStorageEntry struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Type     string           `json:"type"`
	S3Config InstanceS3Config `json:"s3Config"`
}

// InstanceStorageSetting matches GET /api/instance/settings/STORAGE.
type InstanceStorageSetting struct {
	Storages         []InstanceStorageEntry `json:"storages"`
	DefaultStorageID string                 `json:"defaultStorageId"`
	StorageType      string                 `json:"storageType"`
	S3Config         InstanceS3Config       `json:"s3Config"`
}

// AIConfig stores optional client-side LLM configuration for Quick Note task decomposition.
type AIConfig struct {
	ProviderType string `json:"providerType,omitempty"` // DEEPSEEK | OPENAI | ANTHROPIC | GEMINI | OPENROUTER | OLLAMA | OPENAI_COMPATIBLE | ANTHROPIC_COMPATIBLE
	Endpoint     string `json:"endpoint,omitempty"`
	Model        string `json:"model,omitempty"`
	APIKey       string `json:"apiKey,omitempty"`
}

// IsReady reports whether the client has an API key (and endpoint/model) configured.
func (c AIConfig) IsReady() bool {
	if strings.TrimSpace(c.Endpoint) == "" || strings.TrimSpace(c.Model) == "" {
		return false
	}
	return strings.TrimSpace(c.APIKey) != ""
}

// DefaultAIEndpoint returns the standard API base URL for known Memos AI provider types.
func DefaultAIEndpoint(providerType string) string {
	switch strings.ToUpper(strings.TrimSpace(providerType)) {
	case "DEEPSEEK":
		return "https://api.deepseek.com/v1"
	case "OPENAI":
		return "https://api.openai.com/v1"
	case "OPENROUTER":
		return "https://openrouter.ai/api/v1"
	case "GEMINI":
		return "https://generativelanguage.googleapis.com/v1beta/openai"
	case "ANTHROPIC":
		return "https://api.anthropic.com/v1"
	case "OLLAMA":
		return "http://localhost:11434/v1"
	default:
		return ""
	}
}

// AIProvider matches one provider entry from GET /api/instance/settings/AI.
type AIProvider struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Type       string `json:"type"`
	Endpoint   string `json:"endpoint"`
	APIKeySet  bool   `json:"apiKeySet"`
	APIKeyHint string `json:"apiKeyHint"`
}

// AITextGeneration matches textGeneration inside GET /api/instance/settings/AI.
type AITextGeneration struct {
	ProviderID string `json:"providerId"`
	Model      string `json:"model"`
}

// InstanceAISetting matches GET /api/instance/settings/AI.
type InstanceAISetting struct {
	Providers      []AIProvider     `json:"providers"`
	TextGeneration AITextGeneration `json:"textGeneration"`
}

// UpdateCheckCache persists the last update check timestamp, ETag, and latest release metadata
// so throttled launches and HTTP 304 responses still know whether a newer release is available.
type UpdateCheckCache struct {
	LastCheckedAt string `json:"lastCheckedAt,omitempty"` // RFC3339
	ETag          string `json:"etag,omitempty"`
	LatestVersion string `json:"latestVersion,omitempty"`
	ReleaseURL    string `json:"releaseUrl,omitempty"`
	AssetName     string `json:"assetName,omitempty"`
	DownloadURL   string `json:"downloadUrl,omitempty"`
	AssetSize     int64  `json:"assetSize,omitempty"`
}

// Config persists local desktop client settings and credentials.
type Config struct {
	ServerURL            string           `json:"serverUrl"`
	AccessToken          string           `json:"accessToken"`
	Username             string           `json:"username"`
	Password             string           `json:"password,omitempty"`
	Theme                string           `json:"theme"`    // system | dark | light
	Accent               string           `json:"accent"`   // pine | sunbeam | cobalt | iris | vermilion
	Language             string           `json:"language"` // zh-CN | zh-TW | en
	SidebarHidden        bool             `json:"sidebarHidden"`
	SidebarWidth         int              `json:"sidebarWidth"`
	CalendarExpanded     bool             `json:"calendarExpanded"`
	TodoTag              string           `json:"todoTag"`
	DoneTag              string           `json:"doneTag"`
	QuickCaptureShortcut string           `json:"quickCaptureShortcut,omitempty"`
	CloseAction          string           `json:"closeAction,omitempty"` // tray | dock (macOS only) | quit
	AI                   AIConfig         `json:"ai"`
	Backup               S3BackupConfig   `json:"backup"`
	UpdateCache          UpdateCheckCache `json:"updateCache,omitempty"`
}

// InstanceProfile matches GET /api/instance/profile.
type InstanceProfile struct {
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	Demo        bool   `json:"demo"`
	InstanceURL string `json:"instanceUrl"`
	AccessMode  string `json:"accessMode"`
	NeedsSetup  bool   `json:"needsSetup"`
}

// User matches memos.api.User.
type User struct {
	Name        string `json:"name"` // users/{username}
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	AvatarURL   string `json:"avatarUrl"`
	Description string `json:"description"`
	Role        string `json:"role"`
	State       string `json:"state"`
	CreateTime  string `json:"createTime"`
	UpdateTime  string `json:"updateTime"`
}

// DisplayLabel returns the best human-readable label for a user.
func (u User) DisplayLabel() string {
	if s := strings.TrimSpace(u.DisplayName); s != "" {
		return s
	}
	if s := strings.TrimSpace(u.Username); s != "" {
		return s
	}
	return strings.TrimPrefix(u.Name, "users/")
}

// MemoTypeStats holds memo category counts inside UserStats.
type MemoTypeStats struct {
	LinkCount int `json:"linkCount"`
	CodeCount int `json:"codeCount"`
	TodoCount int `json:"todoCount"`
	UndoCount int `json:"undoCount"`
}

// UserStats matches GET /api/users/{user}:getStats.
type UserStats struct {
	Name                   string         `json:"name"`
	TotalMemoCount         int            `json:"totalMemoCount"`
	MemoTypeStats          MemoTypeStats  `json:"memoTypeStats"`
	TagCounts              map[string]int `json:"tagCounts"`
	PinnedMemos            []string       `json:"pinnedMemos"`
	MemoCreatedTimestamps  []string       `json:"memoCreatedTimestamps"`
	MemoUpdatedTimestamps  []string       `json:"memoUpdatedTimestamps"`
	AttachmentStorageBytes json.Number    `json:"attachmentStorageBytes"`
}

// MemoProperty holds server-extracted metadata from a memo's Markdown content.
type MemoProperty struct {
	Title              string `json:"title"`
	HasLink            bool   `json:"hasLink"`
	HasCode            bool   `json:"hasCode"`
	HasTaskList        bool   `json:"hasTaskList"`
	HasIncompleteTasks bool   `json:"hasIncompleteTasks"`
	HasInlineImage     bool   `json:"hasInlineImage"`
}

// Attachment matches memos.api.Attachment.
type Attachment struct {
	Name         string      `json:"name,omitempty"` // attachments/{uid}
	Creator      string      `json:"creator,omitempty"`
	Filename     string      `json:"filename"`
	Type         string      `json:"type"`
	Content      string      `json:"content,omitempty"` // base64 on create
	ExternalLink string      `json:"externalLink,omitempty"`
	Size         json.Number `json:"size,omitempty"`
	Memo         string      `json:"memo,omitempty"`
	CreateTime   string      `json:"createTime,omitempty"`
}

// UID returns the identifier suffix from attachments/{uid}.
func (a Attachment) UID() string {
	return strings.TrimPrefix(a.Name, "attachments/")
}

// IsImage reports whether the attachment has an image MIME type or extension.
func (a Attachment) IsImage() bool {
	if strings.HasPrefix(strings.ToLower(a.Type), "image/") {
		return true
	}
	lower := strings.ToLower(a.Filename)
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// Reaction matches memos.api.Reaction.
type Reaction struct {
	Name         string `json:"name,omitempty"` // memos/{memo}/reactions/{reaction}
	Creator      string `json:"creator,omitempty"`
	ReactionType string `json:"reactionType"`
	CreateTime   string `json:"createTime,omitempty"`
}

// Memo matches memos.api.Memo.
type Memo struct {
	Name         string       `json:"name,omitempty"` // memos/{uid}
	Creator      string       `json:"creator,omitempty"`
	Space        string       `json:"space,omitempty"`
	Content      string       `json:"content"`
	Visibility   string       `json:"visibility,omitempty"` // PRIVATE | PROTECTED | PUBLIC | SPACE
	State        string       `json:"state,omitempty"`      // NORMAL | ARCHIVED
	Pinned       bool         `json:"pinned,omitempty"`
	Attachments  []Attachment `json:"attachments,omitempty"`
	Reactions    []Reaction   `json:"reactions,omitempty"`
	Tags         []string     `json:"tags,omitempty"`
	Property     MemoProperty `json:"property,omitempty"`
	Snippet      string       `json:"snippet,omitempty"`
	CreateTime   string       `json:"createTime,omitempty"`
	UpdateTime   string       `json:"updateTime,omitempty"`
	CommentCount int          `json:"commentCount,omitempty"`
}

// CreatedAt parses CreateTime into local time.
func (m Memo) CreatedAt() time.Time {
	t, err := time.Parse(time.RFC3339, m.CreateTime)
	if err != nil {
		return time.Time{}
	}
	return t.Local()
}

// UpdatedAt parses UpdateTime into local time.
func (m Memo) UpdatedAt() time.Time {
	t, err := time.Parse(time.RFC3339, m.UpdateTime)
	if err != nil {
		return time.Time{}
	}
	return t.Local()
}

// MemoViewIcon represents MemoView.Icon oneof.
type MemoViewIcon struct {
	Emoji  string `json:"emoji,omitempty"`
	Lucide string `json:"lucide,omitempty"`
}

// MemoView matches memos.api.MemoView.
type MemoView struct {
	Name   string        `json:"name,omitempty"` // users/{user}/views/{id}
	Title  string        `json:"title"`
	Filter string        `json:"filter"`
	Icon   *MemoViewIcon `json:"icon,omitempty"`
}

// ListMemosOptions configures GET /api/memos.
type ListMemosOptions struct {
	PageSize  int
	PageToken string
	Filter    string
	OrderBy   string
	State     string // NORMAL | ARCHIVED
}

// ListMemosResponse matches ListMemosResponse.
type ListMemosResponse struct {
	Memos         []Memo `json:"memos"`
	NextPageToken string `json:"nextPageToken"`
}
