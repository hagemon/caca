package memos

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Store persists Caca's local configuration in the user data directory.
type Store struct {
	mu   sync.Mutex
	path string
}

// NewStore creates a Store backed by configDir/config.json.
func NewStore(configDir string) (*Store, error) {
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return nil, err
	}
	return &Store{path: filepath.Join(configDir, "config.json")}, nil
}

// Load reads Config from disk, returning sensible defaults when absent.
func (s *Store) Load() Config {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg := Config{
		ServerURL:    "",
		Theme:        "system",
		Accent:       "pine",
		Language:     "zh-CN",
		SidebarWidth: 224,
		TodoTag:      "todo",
		DoneTag:      "done",
		CloseAction:  "tray",
		Backup: S3BackupConfig{
			Region: "auto",
			Prefix: "caca-cloud",
		},
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	if cfg.CloseAction != "tray" && cfg.CloseAction != "dock" && cfg.CloseAction != "quit" {
		cfg.CloseAction = "tray"
	}
	if runtime.GOOS != "darwin" && cfg.CloseAction == "dock" {
		cfg.CloseAction = "tray"
	}
	if cfg.Theme == "" {
		cfg.Theme = "system"
	}
	if cfg.Accent == "" {
		cfg.Accent = "pine"
	}
	if cfg.Language == "" {
		cfg.Language = "zh-CN"
	}
	if cfg.SidebarWidth < 180 || cfg.SidebarWidth > 340 {
		cfg.SidebarWidth = 224
	}
	if cfg.TodoTag == "" {
		cfg.TodoTag = "todo"
	}
	if cfg.DoneTag == "" {
		cfg.DoneTag = "done"
	}
	if cfg.Backup.Region == "" {
		cfg.Backup.Region = "auto"
	}
	if cfg.Backup.Prefix == "" {
		cfg.Backup.Prefix = "caca-cloud"
	}
	return cfg
}

// Save atomically writes Config with 0600 permissions.
func (s *Store) Save(cfg Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
