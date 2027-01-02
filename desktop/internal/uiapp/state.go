package uiapp

import (
	"context"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"caca/internal/ai"
	arcmdeditor "caca/internal/arcmd/editor"
	arcmdi18n "caca/internal/arcmd/i18n"
	"caca/internal/backup"
	"caca/internal/memos"
	"caca/internal/updater"
)

type navKind string

const (
	navCalendar navKind = "calendar"
	navTimeline navKind = "timeline"
	navView     navKind = "view"
	navTag      navKind = "tag"
)

type tagStat struct {
	Name  string
	Count int
}

type appModel struct {
	store  *memos.Store
	client *memos.Client

	mu                 sync.Mutex
	appReady           bool
	win                *mygo.Window
	ctx                *ui.Context
	tray               *mygo.Tray
	quickWin           *mygo.Window
	quickCtx           *ui.Context
	registeredShortcut string
	s3SyncMu           sync.Mutex
	s3SyncedMemos      map[string]string
	s3MemoSyncMap      map[string]string
	s3ViewSyncMap      map[string]string
	s3SyncedViews      map[string]bool
	sseCancel          context.CancelFunc
	loadSeq            uint64
	monthSeq           uint64

	// Optional clipboard read hooks (defaults to mygo.Clipboard; injectable in unit tests).
	readClipboardImage func() []byte
	readClipboardFiles func() ([]string, error)

	// Guard so double-clicking a memo card does not also trigger empty-area double-click new memo.
	lastCardDblClick time.Time

	// Throttled automatic update check state (protected by mu).
	startedAt          time.Time
	lastUpdateAttempt  time.Time
	updateInFlight     bool
	updateCache        memos.UpdateCheckCache
	startupUpdateTimer *time.Timer
	updateNowFn        func() time.Time
	updateCheckFn      func(ctx context.Context, currentVersion, repo, etag string) updater.CheckResult

	// Image bitmap cache (keyed by resolved URL).
	imgMu         sync.Mutex
	imgCache      map[string]*ui.Bitmap
	arcImgPending map[string]bool
	arcImgFailed  map[string]bool

	// Persistent appearance / layout signals.
	themeMode     *ui.Signal[string]
	accentID      *ui.Signal[string]
	language      *ui.Signal[string]
	sidebarHidden *ui.Signal[bool]
	sidebarWidth  *ui.Signal[float32]
	winMaximized  *ui.Signal[bool]
	todoTag     *ui.Signal[string]
	doneTag     *ui.Signal[string]
	closeAction *ui.Signal[string] // tray | dock (macOS) | quit

	// Auth & Login form signals.
	loggedIn        *ui.Signal[bool]
	autoLoggingIn   *ui.Signal[bool]
	currentUser     *ui.Signal[memos.User]
	instanceVersion *ui.Signal[string]
	serverURL       *ui.Signal[string]

	loginURL      *ui.Signal[string]
	loginToken    *ui.Signal[string]
	loginUsername *ui.Signal[string]
	loginPassword *ui.Signal[string]
	loginShowTok  *ui.Signal[bool]
	loginShowPwd  *ui.Signal[bool]
	loginBusy     *ui.Signal[bool]
	loginError    *ui.Signal[string]

	// Navigation & Filter state.
	activeNav      *ui.Signal[navKind]
	activeViewName *ui.Signal[string]
	activeTag      *ui.Signal[string]
	searchQuery    *ui.Signal[string]

	// Calendar state (default nav; calExpanded is persisted across launches!).
	calYear     *ui.Signal[int]
	calMonth    *ui.Signal[int]    // 1..12
	calDay      *ui.Signal[string] // "YYYY-MM-DD" or "" for entire month
	calExpanded *ui.Signal[bool]
	calCounts   *ui.Signal[map[string]int]
	monthByDay  *ui.Signal[map[string][]memos.Memo]

	// Loaded server data.
	memosLoading *ui.Signal[bool]
	memosError   *ui.Signal[string]
	memosList    *ui.Signal[[]memos.Memo]
	nextPageTok  *ui.Signal[string]
	loadingMore  *ui.Signal[bool]
	memoViews    *ui.Signal[[]memos.MemoView]
	tagStats     *ui.Signal[[]tagStat]

	// Dedicated ArcMD Native Markdown Editor state.
	editorOpen         *ui.Signal[bool]
	editorMemoName     *ui.Signal[string]
	editorContent      *ui.Signal[string]
	editorVisibility   *ui.Signal[string]
	editorPinned       *ui.Signal[bool]
	editorDate         *ui.Signal[string] // "YYYY-MM-DD" selected in editor date picker
	editorTime         *ui.Signal[string] // "HH:mm" selected in editor time picker
	editorOrigDate     *ui.Signal[string] // original date when editing an existing memo
	editorOrigTimeStr  *ui.Signal[string] // original "HH:mm" when editing an existing memo
	editorTimeTouched  bool               // true if user explicitly edited time on a new memo
	editorOrigTime     time.Time          // original timestamp when editing an existing memo
	editorAttachments  *ui.Signal[[]memos.Attachment]
	editorTagInput     *ui.Signal[string]
	editorSaving       *ui.Signal[bool]
	editorSavedMsg     *ui.Signal[string]
	editorUploading    *ui.Signal[bool]
	editorError        *ui.Signal[string]
	editorDocGen       *ui.Signal[uint64]
	arcEditor          *arcmdeditor.Editor
	arcEditorSyncedVer uint64

	// Global Shortcut & Floating Quick Capture mini-window state.
	quickShortcut          *ui.Signal[string] // empty = disabled by default
	quickShortcutRecording *ui.Signal[bool]
	quickShortcutErr       *ui.Signal[string]
	quickContent           *ui.Signal[string]
	quickDate              *ui.Signal[string]
	quickTime              *ui.Signal[string]
	quickTimeTouched       bool
	quickVisibility        *ui.Signal[string]
	quickAttachments       *ui.Signal[[]memos.Attachment]
	quickTagInput          *ui.Signal[string]
	quickSaving            *ui.Signal[bool]
	quickUploading         *ui.Signal[bool]
	quickDecomposing       *ui.Signal[bool]
	quickTasks             *ui.Signal[[]ai.DecomposedTask]
	quickError             *ui.Signal[string]
	quickAreaRef           *ui.TextAreaElement

	// Settings -> AI configuration & Memos model auto-fill state.
	aiProviderType *ui.Signal[string]
	aiEndpoint     *ui.Signal[string]
	aiModel        *ui.Signal[string]
	aiAPIKey       *ui.Signal[string]
	aiKeyHint      *ui.Signal[string]
	aiShowKey      *ui.Signal[bool]
	aiTesting      *ui.Signal[bool]
	aiMsg          *ui.Signal[string]
	aiMsgOK        *ui.Signal[bool]

	// About tab GitHub release updater state.
	updateChecking   *ui.Signal[bool]
	updateInstalling *ui.Signal[bool]
	updateProgress   *ui.Signal[string]
	updateResult     *ui.Signal[updater.CheckResult]

	// Custom View create/edit modal signals.
	viewModalOpen   *ui.Signal[bool]
	viewModalName   *ui.Signal[string]
	viewModalTitle  *ui.Signal[string]
	viewModalFilter *ui.Signal[string]
	viewModalError  *ui.Signal[string]
	viewModalBusy   *ui.Signal[bool]

	// Settings modal signals.
	settingsOpen *ui.Signal[bool]
	settingsTab  *ui.Signal[string] // general | language | appearance | ai | backup | about

	// S3 Cloud Sync settings & state.
	s3Endpoint        *ui.Signal[string]
	s3Region          *ui.Signal[string]
	s3Bucket          *ui.Signal[string]
	s3Prefix          *ui.Signal[string]
	s3AccessKey       *ui.Signal[string]
	s3SecretKey       *ui.Signal[string]
	s3LastSyncTime    *ui.Signal[string]
	s3LastSyncSummary *ui.Signal[string]
	s3Testing         *ui.Signal[bool]
	s3Syncing         *ui.Signal[bool]
	s3Restoring       *ui.Signal[bool]
	s3Msg             *ui.Signal[string]
	s3MsgOK           *ui.Signal[bool]

	// Image lightbox preview modal signals.
	lightboxOpen *ui.Signal[bool]
	lightboxURL  *ui.Signal[string]
	lightboxName *ui.Signal[string]

	// Confirmation modal signals.
	confirmOpen     *ui.Signal[bool]
	confirmTitle    *ui.Signal[string]
	confirmMessage  *ui.Signal[string]
	confirmBtnLabel *ui.Signal[string]
	confirmDanger   *ui.Signal[bool]
	confirmAction   func()
}

func syncArcMDLanguage(lang string) {
	switch lang {
	case "zh-TW":
		arcmdi18n.SetLanguage("zh-Hant")
	case "en":
		arcmdi18n.SetLanguage("en")
	default:
		arcmdi18n.SetLanguage("zh-Hans")
	}
}

func newAppModel(store *memos.Store) *appModel {
	cfg := store.Load()
	syncArcMDLanguage(cfg.Language)
	now := time.Now()
	today := now.Format("2006-01-02")

	var lastCheckedAt time.Time
	if ts := strings.TrimSpace(cfg.UpdateCache.LastCheckedAt); ts != "" {
		if parsed, err := time.Parse(time.RFC3339, ts); err == nil {
			lastCheckedAt = parsed
		}
	}
	initialUpdateResult := updater.ResultFromCache(
		appVersion,
		cfg.UpdateCache.LatestVersion,
		cfg.UpdateCache.ReleaseURL,
		cfg.UpdateCache.AssetName,
		cfg.UpdateCache.DownloadURL,
		cfg.UpdateCache.AssetSize,
		cfg.UpdateCache.ETag,
	)

	return &appModel{
		store:             store,
		client:            memos.NewClient(cfg.ServerURL, cfg.AccessToken),
		startedAt:         now,
		lastUpdateAttempt: lastCheckedAt,
		updateCache:       cfg.UpdateCache,
		imgCache:          map[string]*ui.Bitmap{},
		arcImgPending:     map[string]bool{},
		arcImgFailed:      map[string]bool{},
		s3SyncedMemos:     maps.Clone(cfg.Backup.SyncedMemos),
		s3MemoSyncMap:     maps.Clone(cfg.Backup.MemoSyncMap),
		s3ViewSyncMap:     maps.Clone(cfg.Backup.ViewSyncMap),
		s3SyncedViews:     maps.Clone(cfg.Backup.SyncedViews),

		themeMode:     ui.NewSignal(cfg.Theme),
		accentID:      ui.NewSignal(cfg.Accent),
		language:      ui.NewSignal(cfg.Language),
		sidebarHidden: ui.NewSignal(cfg.SidebarHidden),
		sidebarWidth:  ui.NewSignal(float32(cfg.SidebarWidth)),
		winMaximized:  ui.NewSignal(false),
		todoTag:     ui.NewSignal(cfg.TodoTag),
		doneTag:     ui.NewSignal(cfg.DoneTag),
		closeAction: ui.NewSignal(cfg.CloseAction),

		loggedIn:        ui.NewSignal(false),
		autoLoggingIn:   ui.NewSignal(false),
		currentUser:     ui.NewSignal(memos.User{}),
		instanceVersion: ui.NewSignal(""),
		serverURL:       ui.NewSignal(cfg.ServerURL),

		loginURL:      ui.NewSignal(cfg.ServerURL),
		loginToken:    ui.NewSignal(cfg.AccessToken),
		loginUsername: ui.NewSignal(cfg.Username),
		loginPassword: ui.NewSignal(cfg.Password),
		loginShowTok:  ui.NewSignal(false),
		loginShowPwd:  ui.NewSignal(false),
		loginBusy:     ui.NewSignal(false),
		loginError:    ui.NewSignal(""),

		activeNav:      ui.NewSignal(navCalendar),
		activeViewName: ui.NewSignal(""),
		activeTag:      ui.NewSignal(""),
		searchQuery:    ui.NewSignal(""),

		calYear:     ui.NewSignal(now.Year()),
		calMonth:    ui.NewSignal(int(now.Month())),
		calDay:      ui.NewSignal(today),
		calExpanded: ui.NewSignal(cfg.CalendarExpanded),
		calCounts:   ui.NewSignalFunc(map[string]int{}, maps.Equal),
		monthByDay:  ui.NewSignalFunc(map[string][]memos.Memo{}, nil),

		memosLoading: ui.NewSignal(false),
		memosError:   ui.NewSignal(""),
		memosList:    ui.NewSignalFunc([]memos.Memo{}, nil),
		nextPageTok:  ui.NewSignal(""),
		loadingMore:  ui.NewSignal(false),
		memoViews:    ui.NewSignalFunc([]memos.MemoView{}, nil),
		tagStats:     ui.NewSignalFunc([]tagStat{}, nil),

		editorOpen:        ui.NewSignal(false),
		editorMemoName:    ui.NewSignal(""),
		editorContent:     ui.NewSignal(""),
		editorVisibility:  ui.NewSignal("PRIVATE"),
		editorPinned:      ui.NewSignal(false),
		editorDate:        ui.NewSignal(today),
		editorTime:        ui.NewSignal(now.Format("15:04")),
		editorOrigDate:    ui.NewSignal(""),
		editorOrigTimeStr: ui.NewSignal(""),
		editorAttachments: ui.NewSignalFunc([]memos.Attachment{}, nil),
		editorTagInput:    ui.NewSignal(""),
		editorSaving:      ui.NewSignal(false),
		editorSavedMsg:    ui.NewSignal(""),
		editorUploading:   ui.NewSignal(false),
		editorError:       ui.NewSignal(""),
		editorDocGen:      ui.NewSignal(uint64(0)),

		quickShortcut:          ui.NewSignal(strings.TrimSpace(cfg.QuickCaptureShortcut)),
		quickShortcutRecording: ui.NewSignal(false),
		quickShortcutErr:       ui.NewSignal(""),
		quickContent:           ui.NewSignal(""),
		quickDate:              ui.NewSignal(today),
		quickTime:              ui.NewSignal(now.Format("15:04")),
		quickVisibility:        ui.NewSignal("PRIVATE"),
		quickAttachments:       ui.NewSignalFunc([]memos.Attachment{}, nil),
		quickTagInput:          ui.NewSignal(""),
		quickSaving:            ui.NewSignal(false),
		quickUploading:         ui.NewSignal(false),
		quickDecomposing:       ui.NewSignal(false),
		quickTasks:             ui.NewSignalFunc([]ai.DecomposedTask{}, nil),
		quickError:             ui.NewSignal(""),

		aiProviderType: ui.NewSignal(cfg.AI.ProviderType),
		aiEndpoint:     ui.NewSignal(cfg.AI.Endpoint),
		aiModel:        ui.NewSignal(cfg.AI.Model),
		aiAPIKey:       ui.NewSignal(cfg.AI.APIKey),
		aiKeyHint:      ui.NewSignal(""),
		aiShowKey:      ui.NewSignal(false),
		aiTesting:      ui.NewSignal(false),
		aiMsg:          ui.NewSignal(""),
		aiMsgOK:        ui.NewSignal(false),

		updateChecking:   ui.NewSignal(false),
		updateInstalling: ui.NewSignal(false),
		updateProgress:   ui.NewSignal(""),
		updateResult:     ui.NewSignal(initialUpdateResult),

		viewModalOpen:   ui.NewSignal(false),
		viewModalName:   ui.NewSignal(""),
		viewModalTitle:  ui.NewSignal(""),
		viewModalFilter: ui.NewSignal(""),
		viewModalError:  ui.NewSignal(""),
		viewModalBusy:   ui.NewSignal(false),

		settingsOpen: ui.NewSignal(false),
		settingsTab:  ui.NewSignal("general"),

		s3Endpoint:        ui.NewSignal(cfg.Backup.Endpoint),
		s3Region:          ui.NewSignal(cfg.Backup.Region),
		s3Bucket:          ui.NewSignal(cfg.Backup.Bucket),
		s3Prefix:          ui.NewSignal(cfg.Backup.Prefix),
		s3AccessKey:       ui.NewSignal(cfg.Backup.AccessKeyID),
		s3SecretKey:       ui.NewSignal(cfg.Backup.SecretAccessKey),
		s3LastSyncTime:    ui.NewSignal(cfg.Backup.LastSyncTime),
		s3LastSyncSummary: ui.NewSignal(cfg.Backup.LastSyncSummary),
		s3Testing:         ui.NewSignal(false),
		s3Syncing:         ui.NewSignal(false),
		s3Restoring:       ui.NewSignal(false),
		s3Msg:             ui.NewSignal(""),
		s3MsgOK:           ui.NewSignal(false),

		lightboxOpen: ui.NewSignal(false),
		lightboxURL:  ui.NewSignal(""),
		lightboxName: ui.NewSignal(""),

		confirmOpen:     ui.NewSignal(false),
		confirmTitle:    ui.NewSignal(""),
		confirmMessage:  ui.NewSignal(""),
		confirmBtnLabel: ui.NewSignal("确定"),
		confirmDanger:   ui.NewSignal(true),
	}
}

func (a *appModel) setAppReady() {
	a.mu.Lock()
	a.appReady = true
	a.mu.Unlock()
}

func (a *appModel) attachWindow(win *mygo.Window) {
	a.mu.Lock()
	a.win = win
	a.mu.Unlock()
}

func (a *appModel) attachContext(c *ui.Context) {
	a.mu.Lock()
	a.ctx = c
	a.mu.Unlock()
	a.applyContextTheme(a.themeMode.Peek())
}

func (a *appModel) post(fn func()) {
	a.mu.Lock()
	c := a.ctx
	win := a.win
	a.mu.Unlock()
	if c != nil {
		c.Post(fn)
		return
	}
	if win != nil {
		win.Update(fn)
	}
}

func (a *appModel) toast(msg string) {
	a.mu.Lock()
	c := a.ctx
	a.mu.Unlock()
	if c != nil && msg != "" {
		c.Toast(msg)
	}
}

func (a *appModel) openURL(u string) {
	a.mu.Lock()
	c := a.ctx
	a.mu.Unlock()
	if c != nil && u != "" {
		c.OpenURL(u)
	}
}

func (a *appModel) applyContextTheme(mode string) {
	a.mu.Lock()
	c := a.ctx
	qc := a.quickCtx
	hasWin := a.win != nil
	a.mu.Unlock()

	if hasWin {
		switch mode {
		case "dark":
			mygo.Theme.SetSource(mygo.ThemeDark)
		case "light":
			mygo.Theme.SetSource(mygo.ThemeLight)
		default:
			mygo.Theme.SetSource(mygo.ThemeSystem)
		}
	}
	apply := func(target *ui.Context) {
		if target == nil {
			return
		}
		switch mode {
		case "dark":
			target.SetTheme(ui.DarkTheme())
		case "light":
			target.SetTheme(ui.LightTheme())
		default:
			target.SetTheme(nil)
		}
	}
	apply(c)
	apply(qc)
}

func (a *appModel) setThemeMode(mode string) {
	if mode != "dark" && mode != "light" {
		mode = "system"
	}
	a.themeMode.Set(mode)
	a.applyContextTheme(mode)
	a.persistConfig()
}

func (a *appModel) setAccentID(id string) {
	a.accentID.Set(findAccent(id).ID)
	a.persistConfig()
}

func (a *appModel) setLanguage(lang string) {
	if lang != "zh-TW" && lang != "en" {
		lang = "zh-CN"
	}
	syncArcMDLanguage(lang)
	a.language.Set(lang)
	a.rebuildTrayMenu()
	a.persistConfig()
}

func (a *appModel) setCloseAction(action string) {
	if action != "tray" && action != "dock" && action != "quit" {
		action = "tray"
	}
	if runtime.GOOS != "darwin" && action == "dock" {
		action = "tray"
	}
	a.closeAction.Set(action)
	a.syncTrayVisibility()
	a.persistConfig()
}

func (a *appModel) currentAIConfig() memos.AIConfig {
	return memos.AIConfig{
		ProviderType: strings.TrimSpace(a.aiProviderType.Peek()),
		Endpoint:     strings.TrimSpace(a.aiEndpoint.Peek()),
		Model:        strings.TrimSpace(a.aiModel.Peek()),
		APIKey:       strings.TrimSpace(a.aiAPIKey.Peek()),
	}
}

func (a *appModel) aiIsConfigured() bool {
	return memos.AIConfig{
		ProviderType: strings.TrimSpace(a.aiProviderType.Get()),
		Endpoint:     strings.TrimSpace(a.aiEndpoint.Get()),
		Model:        strings.TrimSpace(a.aiModel.Get()),
		APIKey:       strings.TrimSpace(a.aiAPIKey.Get()),
	}.IsReady()
}

func (a *appModel) toggleSidebar() {
	a.sidebarHidden.Set(!a.sidebarHidden.Peek())
	a.persistConfig()
}

func (a *appModel) persistSidebarWidth(w float32) {
	a.sidebarWidth.Set(w)
	a.persistConfig()
}

func (a *appModel) normalizedStatusTags() (todo, done string) {
	todo = memos.SanitizeTag(a.todoTag.Peek())
	if todo == "" {
		todo = "todo"
	}
	done = memos.SanitizeTag(a.doneTag.Peek())
	if done == "" {
		done = "done"
	}
	return todo, done
}

func (a *appModel) currentS3Config() memos.S3BackupConfig {
	a.mu.Lock()
	syncedM := maps.Clone(a.s3SyncedMemos)
	memoMap := maps.Clone(a.s3MemoSyncMap)
	viewMap := maps.Clone(a.s3ViewSyncMap)
	syncedV := maps.Clone(a.s3SyncedViews)
	a.mu.Unlock()
	return memos.S3BackupConfig{
		Endpoint:        strings.TrimSpace(a.s3Endpoint.Peek()),
		Region:          strings.TrimSpace(a.s3Region.Peek()),
		Bucket:          strings.TrimSpace(a.s3Bucket.Peek()),
		Prefix:          strings.TrimSpace(a.s3Prefix.Peek()),
		AccessKeyID:     strings.TrimSpace(a.s3AccessKey.Peek()),
		SecretAccessKey: strings.TrimSpace(a.s3SecretKey.Peek()),
		LastSyncTime:    a.s3LastSyncTime.Peek(),
		LastSyncSummary: a.s3LastSyncSummary.Peek(),
		SyncedMemos:     syncedM,
		MemoSyncMap:     memoMap,
		ViewSyncMap:     viewMap,
		SyncedViews:     syncedV,
	}
}

func (a *appModel) persistConfig() {
	todo, done := a.normalizedStatusTags()
	a.mu.Lock()
	updateCache := a.updateCache
	a.mu.Unlock()
	cfg := memos.Config{
		ServerURL:            strings.TrimSpace(a.serverURL.Peek()),
		AccessToken:          strings.TrimSpace(a.loginToken.Peek()),
		Username:             strings.TrimSpace(a.loginUsername.Peek()),
		Password:             a.loginPassword.Peek(),
		Theme:                a.themeMode.Peek(),
		Accent:               a.accentID.Peek(),
		Language:             a.language.Peek(),
		SidebarHidden:        a.sidebarHidden.Peek(),
		SidebarWidth:         int(a.sidebarWidth.Peek()),
		CalendarExpanded:     a.calExpanded.Peek(),
		TodoTag:              todo,
		DoneTag:              done,
		QuickCaptureShortcut: strings.TrimSpace(a.quickShortcut.Peek()),
		CloseAction:          a.closeAction.Peek(),
		AI:                   a.currentAIConfig(),
		Backup:               a.currentS3Config(),
		UpdateCache:          updateCache,
	}
	go func() {
		_ = a.store.Save(cfg)
	}()
}

func (a *appModel) tryAutoLogin() {
	urlStr := strings.TrimSpace(a.loginURL.Peek())
	tok := strings.TrimSpace(a.loginToken.Peek())
	user := strings.TrimSpace(a.loginUsername.Peek())
	pwd := a.loginPassword.Peek()
	if urlStr == "" || (tok == "" && (user == "" || pwd == "")) {
		return
	}
	a.autoLoggingIn.Set(true)
	a.loginBusy.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		u, prof, err := a.client.Login(ctx, urlStr, tok, user, pwd)
		a.post(func() {
			a.autoLoggingIn.Set(false)
			a.loginBusy.Set(false)
			if err != nil {
				a.loginError.Set(err.Error())
				return
			}
			a.onLoginSuccess(urlStr, u, prof)
		})
	}()
}

func (a *appModel) submitLogin() {
	if a.loginBusy.Peek() {
		return
	}
	urlStr := strings.TrimSpace(a.loginURL.Peek())
	tok := strings.TrimSpace(a.loginToken.Peek())
	user := strings.TrimSpace(a.loginUsername.Peek())
	pwd := a.loginPassword.Peek()

	if urlStr == "" {
		a.loginError.Set("URL 不能为空")
		return
	}
	if tok == "" && (user == "" || pwd == "") {
		a.loginError.Set("请填写密钥或用户名与密码")
		return
	}

	a.loginError.Set("")
	a.loginBusy.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		u, prof, err := a.client.Login(ctx, urlStr, tok, user, pwd)
		a.post(func() {
			a.loginBusy.Set(false)
			if err != nil {
				a.loginError.Set(err.Error())
				return
			}
			a.onLoginSuccess(urlStr, u, prof)
		})
	}()
}

func (a *appModel) onLoginSuccess(urlStr string, u memos.User, prof memos.InstanceProfile) {
	norm := memos.NormalizeServerURL(urlStr)
	a.serverURL.Set(norm)
	a.loginURL.Set(norm)
	a.currentUser.Set(u)
	a.instanceVersion.Set(prof.Version)
	a.loginError.Set("")
	a.loggedIn.Set(true)
	a.editorOpen.Set(false)
	a.persistConfig()

	a.refreshAll()
	a.startSSE()
	a.loadMemosAISetting(false)
	a.loadMemosStorageSetting(false)
	if a.currentS3Config().IsConfigured() {
		a.syncCloudFull(false)
	}
}

func (a *appModel) signOut() {
	a.stopSSE()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		a.client.SignOut(ctx)
	}()
	a.settingsOpen.Set(false)
	a.editorOpen.Set(false)
	a.loggedIn.Set(false)
	a.currentUser.Set(memos.User{})
	a.memosList.Set([]memos.Memo{})
	a.memoViews.Set([]memos.MemoView{})
	a.tagStats.Set([]tagStat{})
	a.calCounts.Set(map[string]int{})
	a.monthByDay.Set(map[string][]memos.Memo{})
	a.loginToken.Set("")
	a.loginPassword.Set("")
	a.persistConfig()
}

func (a *appModel) startSSE() {
	a.stopSSE()
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.sseCancel = cancel
	a.mu.Unlock()

	go func() {
		for {
			if ctx.Err() != nil {
				return
			}
			var lastRefresh time.Time
			_ = a.client.WatchSSE(ctx, func() {
				if time.Since(lastRefresh) < 1200*time.Millisecond {
					return
				}
				lastRefresh = time.Now()
				a.post(func() {
					if a.loggedIn.Peek() && !a.editorOpen.Peek() {
						a.refreshAll()
					}
				})
			})
			select {
			case <-ctx.Done():
				return
			case <-time.After(6 * time.Second):
			}
		}
	}()
}

func (a *appModel) stopSSE() {
	a.mu.Lock()
	cancel := a.sseCancel
	a.sseCancel = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *appModel) close() {
	a.mu.Lock()
	t := a.startupUpdateTimer
	a.startupUpdateTimer = nil
	a.mu.Unlock()
	if t != nil {
		t.Stop()
	}
	a.stopSSE()
}

func (a *appModel) refreshAll() {
	a.loadStatsAndViews()
	a.loadMemos(false)
	if a.activeNav.Peek() == navCalendar && a.calExpanded.Peek() {
		a.loadMonthMemos()
	}
}

func (a *appModel) loadStatsAndViews() {
	u := a.currentUser.Peek()
	if u.Name == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		st, stErr := a.client.GetUserStats(ctx, u.Name)
		views, vErr := a.client.ListMemoViews(ctx, u.Name)

		dayCounts := make(map[string]int)
		if stErr == nil {
			for _, ts := range st.MemoCreatedTimestamps {
				if t, err := time.Parse(time.RFC3339, ts); err == nil {
					k := t.Local().Format("2006-01-02")
					dayCounts[k]++
				}
			}
		}
		var tags []tagStat
		if stErr == nil && len(st.TagCounts) > 0 {
			tags = make([]tagStat, 0, len(st.TagCounts))
			for k, v := range st.TagCounts {
				tags = append(tags, tagStat{Name: k, Count: v})
			}
			sort.Slice(tags, func(i, j int) bool {
				if tags[i].Count != tags[j].Count {
					return tags[i].Count > tags[j].Count
				}
				return tags[i].Name < tags[j].Name
			})
		}

		a.post(func() {
			if stErr == nil {
				a.calCounts.Set(dayCounts)
				a.tagStats.Set(tags)
			}
			if vErr == nil {
				a.memoViews.Set(views)
			}
		})
	}()
}

func (a *appModel) loadMonthMemos() {
	if !a.loggedIn.Peek() {
		return
	}
	yr := a.calYear.Peek()
	mo := a.calMonth.Peek()
	startLocal := time.Date(yr, time.Month(mo), 1, 0, 0, 0, 0, time.Local)
	endLocal := startLocal.AddDate(0, 1, 0)
	filter := fmt.Sprintf(
		`parent == null && created_ts >= timestamp("%s") && created_ts < timestamp("%s")`,
		startLocal.UTC().Format(time.RFC3339),
		endLocal.UTC().Format(time.RFC3339),
	)
	if q := strings.TrimSpace(a.searchQuery.Peek()); q != "" {
		filter += fmt.Sprintf(` && content.contains("%s")`, strings.ReplaceAll(q, `"`, `\"`))
	}

	a.mu.Lock()
	a.monthSeq++
	seq := a.monthSeq
	a.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resp, err := a.client.ListMemos(ctx, memos.ListMemosOptions{
			PageSize: 200,
			Filter:   filter,
			OrderBy:  "pinned desc, create_time desc",
			State:    "NORMAL",
		})
		if err != nil {
			return
		}
		grouped := make(map[string][]memos.Memo)
		for _, m := range resp.Memos {
			k := m.CreatedAt().Format("2006-01-02")
			grouped[k] = append(grouped[k], m)
		}
		a.post(func() {
			a.mu.Lock()
			stale := seq != a.monthSeq
			a.mu.Unlock()
			if stale {
				return
			}
			a.monthByDay.Set(grouped)
		})
	}()
}

func (a *appModel) buildCurrentListOptions(pageToken string) memos.ListMemosOptions {
	nav := a.activeNav.Peek()
	search := strings.TrimSpace(a.searchQuery.Peek())
	var parts []string
	parts = append(parts, "parent == null")

	orderBy := "pinned desc, create_time desc"

	switch nav {
	case navCalendar:
		dayStr := strings.TrimSpace(a.calDay.Peek())
		if dayStr != "" {
			if d, err := time.ParseInLocation("2006-01-02", dayStr, time.Local); err == nil {
				start := d.UTC().Format(time.RFC3339)
				end := d.AddDate(0, 0, 1).UTC().Format(time.RFC3339)
				parts = append(parts, fmt.Sprintf(`created_ts >= timestamp("%s") && created_ts < timestamp("%s")`, start, end))
			}
		} else {
			yr := a.calYear.Peek()
			mo := a.calMonth.Peek()
			startLocal := time.Date(yr, time.Month(mo), 1, 0, 0, 0, 0, time.Local)
			endLocal := startLocal.AddDate(0, 1, 0)
			parts = append(parts, fmt.Sprintf(`created_ts >= timestamp("%s") && created_ts < timestamp("%s")`, startLocal.UTC().Format(time.RFC3339), endLocal.UTC().Format(time.RFC3339)))
		}
		orderBy = "pinned desc, create_time desc"

	case navView:
		vName := a.activeViewName.Peek()
		for _, v := range a.memoViews.Peek() {
			if v.Name == vName && strings.TrimSpace(v.Filter) != "" {
				parts = append(parts, "("+strings.TrimSpace(v.Filter)+")")
				break
			}
		}

	case navTag:
		if tag := strings.TrimSpace(a.activeTag.Peek()); tag != "" {
			escaped := strings.ReplaceAll(tag, `"`, `\"`)
			parts = append(parts, fmt.Sprintf(`"%s" in tags`, escaped))
		}
	}

	if search != "" {
		escaped := strings.ReplaceAll(search, `"`, `\"`)
		parts = append(parts, fmt.Sprintf(`content.contains("%s")`, escaped))
	}

	return memos.ListMemosOptions{
		PageSize:  50,
		PageToken: pageToken,
		Filter:    strings.Join(parts, " && "),
		OrderBy:   orderBy,
		State:     "NORMAL",
	}
}

func (a *appModel) loadMemos(appendPage bool) {
	if !a.loggedIn.Peek() {
		return
	}
	pageTok := ""
	if appendPage {
		pageTok = a.nextPageTok.Peek()
		if pageTok == "" || a.loadingMore.Peek() {
			return
		}
		a.loadingMore.Set(true)
	} else {
		a.memosLoading.Set(true)
		a.memosError.Set("")
	}

	a.mu.Lock()
	a.loadSeq++
	seq := a.loadSeq
	a.mu.Unlock()

	opts := a.buildCurrentListOptions(pageTok)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resp, err := a.client.ListMemos(ctx, opts)
		a.post(func() {
			a.mu.Lock()
			stale := seq != a.loadSeq
			a.mu.Unlock()
			if stale {
				return
			}
			a.memosLoading.Set(false)
			a.loadingMore.Set(false)
			if err != nil {
				a.memosError.Set(err.Error())
				return
			}
			a.memosError.Set("")
			a.nextPageTok.Set(resp.NextPageToken)
			if appendPage {
				cur := slices.Clone(a.memosList.Peek())
				cur = append(cur, resp.Memos...)
				a.memosList.Set(cur)
			} else {
				a.memosList.Set(resp.Memos)
			}
		})
	}()
}

// Navigation helpers.
func (a *appModel) selectNav(kind navKind) {
	a.editorOpen.Set(false)
	a.activeNav.Set(kind)
	if kind != navView {
		a.activeViewName.Set("")
	}
	if kind != navTag {
		a.activeTag.Set("")
	}
	a.loadMemos(false)
	if kind == navCalendar && a.calExpanded.Peek() {
		a.loadMonthMemos()
	}
}

func (a *appModel) selectView(v memos.MemoView) {
	a.editorOpen.Set(false)
	a.activeNav.Set(navView)
	a.activeViewName.Set(v.Name)
	a.activeTag.Set("")
	a.loadMemos(false)
}

func (a *appModel) selectTag(tag string) {
	a.editorOpen.Set(false)
	a.activeNav.Set(navTag)
	a.activeTag.Set(tag)
	a.activeViewName.Set("")
	a.loadMemos(false)
}

func (a *appModel) toggleCalendarDay(dayKey string) {
	if a.calDay.Peek() == dayKey {
		a.calDay.Set("")
	} else {
		a.calDay.Set(dayKey)
	}
	if a.activeNav.Peek() != navCalendar {
		a.activeNav.Set(navCalendar)
	}
	a.editorOpen.Set(false)
	a.loadMemos(false)
}

// setCalendarExpanded toggles split vs full calendar and persists the state across launches!
func (a *appModel) setCalendarExpanded(expanded bool) {
	a.calExpanded.Set(expanded)
	a.persistConfig()
	if expanded {
		a.loadMonthMemos()
	} else {
		a.loadMemos(false)
	}
}

func (a *appModel) shiftCalendarMonth(delta int) {
	y := a.calYear.Peek()
	m := a.calMonth.Peek()
	next := time.Date(y, time.Month(m+delta), 1, 0, 0, 0, 0, time.Local)
	a.calYear.Set(next.Year())
	a.calMonth.Set(int(next.Month()))
	a.calDay.Set("")
	if a.calExpanded.Peek() {
		a.loadMonthMemos()
	} else {
		a.loadMemos(false)
	}
}

func (a *appModel) jumpCalendarToday() {
	now := time.Now()
	a.calYear.Set(now.Year())
	a.calMonth.Set(int(now.Month()))
	a.calDay.Set(now.Format("2006-01-02"))
	if a.calExpanded.Peek() {
		a.loadMonthMemos()
	} else {
		a.loadMemos(false)
	}
}

// Memo status tag helpers (mutually exclusive Todo / Done tags).
func memoHasTag(m memos.Memo, tag string) bool {
	if tag == "" {
		return false
	}
	if slices.Contains(m.Tags, tag) {
		return true
	}
	return slices.Contains(memos.ExtractTags(m.Content), tag)
}

// toggleMemoStatus toggles "todo" or "done" mutually exclusively by updating the memo's tags in Markdown content.
func (a *appModel) toggleMemoStatus(m memos.Memo, target string) {
	todoT, doneT := a.normalizedStatusTags()
	isTodo := memoHasTag(m, todoT)
	isDone := memoHasTag(m, doneT)

	nextContent := m.Content
	switch target {
	case "todo":
		nextContent = memos.RemoveTag(nextContent, doneT)
		if isTodo {
			nextContent = memos.RemoveTag(nextContent, todoT)
		} else {
			nextContent = memos.AppendTag(nextContent, todoT)
		}
	case "done":
		nextContent = memos.RemoveTag(nextContent, todoT)
		if isDone {
			nextContent = memos.RemoveTag(nextContent, doneT)
		} else {
			nextContent = memos.AppendTag(nextContent, doneT)
		}
	default:
		return
	}

	nextTags := memos.ExtractTags(nextContent)
	// Optimistic local update for immediate highlight feedback.
	cur := slices.Clone(a.memosList.Peek())
	for i := range cur {
		if cur[i].Name == m.Name {
			cur[i].Content = nextContent
			cur[i].Tags = nextTags
			break
		}
	}
	a.memosList.Set(cur)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		updated, err := a.client.UpdateMemo(ctx, memos.Memo{
			Name:    m.Name,
			Content: nextContent,
		}, []string{"content"})
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				a.loadMemos(false)
				return
			}
			cur := slices.Clone(a.memosList.Peek())
			for i := range cur {
				if cur[i].Name == updated.Name {
					cur[i] = updated
					break
				}
			}
			a.memosList.Set(cur)
			a.loadStatsAndViews()
			a.cloudSyncMemoAsync(updated.Name)
		})
	}()
}

// toggleMemoReaction adds or removes the current user's emoji reaction on a memo (matching Memos Web).
func (a *appModel) toggleMemoReaction(m memos.Memo, emoji string) {
	me := a.currentUser.Peek().Name
	var existing *memos.Reaction
	for i := range m.Reactions {
		r := m.Reactions[i]
		if r.ReactionType == emoji && (me == "" || r.Creator == me) {
			existing = &r
			break
		}
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if existing != nil && existing.Name != "" {
			if err := a.client.DeleteMemoReaction(ctx, existing.Name); err != nil {
				a.post(func() { a.toast(err.Error()) })
				return
			}
		} else {
			if _, err := a.client.UpsertMemoReaction(ctx, m.Name, emoji); err != nil {
				a.post(func() { a.toast(err.Error()) })
				return
			}
		}
		refreshed, err := a.client.GetMemo(ctx, m.Name)
		a.post(func() {
			if err != nil {
				a.loadMemos(false)
				return
			}
			cur := slices.Clone(a.memosList.Peek())
			for i := range cur {
				if cur[i].Name == refreshed.Name {
					cur[i] = refreshed
					break
				}
			}
			a.memosList.Set(cur)
		})
	}()
}

// S3 Cloud Sync actions (object-level incremental sync on edits + once on launch + manual refresh).
func (a *appModel) loadMemosStorageSetting(force bool) {
	if !a.loggedIn.Peek() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		st, err := a.client.GetInstanceStorageSetting(ctx)
		a.post(func() {
			if err != nil {
				if force {
					a.s3MsgOK.Set(false)
					a.s3Msg.Set(err.Error())
				}
				return
			}
			var s3 memos.InstanceS3Config
			for _, entry := range st.Storages {
				if strings.EqualFold(entry.Type, "S3") && strings.TrimSpace(entry.S3Config.Endpoint) != "" {
					s3 = entry.S3Config
					if entry.ID == st.DefaultStorageID {
						break
					}
				}
			}
			if s3.Endpoint == "" && strings.TrimSpace(st.S3Config.Endpoint) != "" {
				s3 = st.S3Config
			}
			if s3.Endpoint == "" {
				if force {
					a.s3MsgOK.Set(false)
					a.s3Msg.Set(a.trPeek("backup.noMemosS3"))
				}
				return
			}

			changed := false
			if force || strings.TrimSpace(a.s3Endpoint.Peek()) == "" {
				a.s3Endpoint.Set(strings.TrimSpace(s3.Endpoint))
				changed = true
			}
			if force || strings.TrimSpace(a.s3Region.Peek()) == "" {
				if r := strings.TrimSpace(s3.Region); r != "" {
					a.s3Region.Set(r)
					changed = true
				}
			}
			if force || strings.TrimSpace(a.s3Bucket.Peek()) == "" {
				if b := strings.TrimSpace(s3.Bucket); b != "" {
					a.s3Bucket.Set(b)
					changed = true
				}
			}
			if force || strings.TrimSpace(a.s3AccessKey.Peek()) == "" {
				if ak := strings.TrimSpace(s3.AccessKeyID); ak != "" {
					a.s3AccessKey.Set(ak)
					changed = true
				}
			}
			if changed {
				a.persistConfig()
			}
			if force {
				a.s3MsgOK.Set(true)
				a.s3Msg.Set(a.trPeek("backup.loadedMemos"))
			}
		})
	}()
}

func (a *appModel) testS3Backup() {
	if a.s3Testing.Peek() || a.s3Syncing.Peek() || a.s3Restoring.Peek() {
		return
	}
	a.persistConfig()
	cfg := a.currentS3Config()
	a.s3Testing.Set(true)
	a.s3Msg.Set("")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := backup.TestConnection(ctx, cfg)
		a.post(func() {
			a.s3Testing.Set(false)
			if err != nil {
				a.s3MsgOK.Set(false)
				a.s3Msg.Set(err.Error())
				return
			}
			a.s3MsgOK.Set(true)
			a.s3Msg.Set(a.trPeek("backup.testOK"))
		})
	}()
}

func (a *appModel) syncS3BackupNow() {
	a.syncCloudFull(true)
}

// manualRefresh refreshes local Memos data and reconciles with S3 cloud storage when configured.
func (a *appModel) manualRefresh() {
	a.refreshAll()
	if a.currentS3Config().IsConfigured() {
		a.syncCloudFull(true)
	}
}

func (a *appModel) applyCloudMaps(memoMap, syncedMemos, viewMap map[string]string, syncedViews map[string]bool) {
	a.mu.Lock()
	if memoMap != nil {
		a.s3MemoSyncMap = maps.Clone(memoMap)
	}
	if syncedMemos != nil {
		a.s3SyncedMemos = maps.Clone(syncedMemos)
	}
	if viewMap != nil {
		a.s3ViewSyncMap = maps.Clone(viewMap)
	}
	if syncedViews != nil {
		a.s3SyncedViews = maps.Clone(syncedViews)
	}
	a.mu.Unlock()
}

func (a *appModel) syncCloudFull(interactive bool) {
	if a.s3Syncing.Peek() || a.s3Testing.Peek() || a.s3Restoring.Peek() {
		return
	}
	if interactive {
		a.persistConfig()
	}
	cfg := a.currentS3Config()
	if !cfg.IsConfigured() {
		if interactive {
			a.s3MsgOK.Set(false)
			a.s3Msg.Set("请先完整填写 S3 Endpoint、Bucket、Access Key 与 Secret Key")
		}
		return
	}
	userName := a.currentUser.Peek().Name
	a.s3Syncing.Set(true)
	if interactive {
		a.s3Msg.Set("")
	}

	go func() {
		a.s3SyncMu.Lock()
		defer a.s3SyncMu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		res, err := backup.SyncToS3(ctx, a.client, userName, a.currentS3Config())
		a.post(func() {
			a.s3Syncing.Set(false)
			if err != nil {
				if interactive || err == backup.ErrServerEmptyProtected {
					a.s3MsgOK.Set(false)
					a.s3Msg.Set(err.Error())
				}
				return
			}
			ts := res.SyncedAt.Format("2006-01-02 15:04")
			summary := fmt.Sprintf("%d memos · %d files", res.MemoCount+res.ArchivedCount, res.AttachmentCount)
			a.applyCloudMaps(res.MemoSyncMap, res.SyncedMemos, res.ViewSyncMap, res.SyncedViews)
			a.s3LastSyncTime.Set(ts)
			a.s3LastSyncSummary.Set(summary)
			a.s3MsgOK.Set(true)
			msg := a.trPeek("backup.synced")
			a.s3Msg.Set(msg)
			a.persistConfig()
			if interactive {
				a.toast(msg)
			}
		})
	}()
}

// confirmRestoreFromS3 prompts with a strong data-overwrite warning before restoring S3 -> Memos Server.
func (a *appModel) confirmRestoreFromS3() {
	if a.s3Restoring.Peek() || a.s3Syncing.Peek() || a.s3Testing.Peek() {
		return
	}
	a.persistConfig()
	cfg := a.currentS3Config()
	if !cfg.IsConfigured() {
		a.s3MsgOK.Set(false)
		a.s3Msg.Set("请先完整填写 S3 Endpoint、Bucket、Access Key 与 Secret Key")
		return
	}
	a.openConfirm(
		a.trPeek("backup.restoreTitle"),
		a.trPeek("backup.restoreMsg"),
		a.trPeek("backup.restoreConfirm"),
		true,
		a.runRestoreFromS3,
	)
}

func (a *appModel) runRestoreFromS3() {
	if a.s3Restoring.Peek() || a.s3Syncing.Peek() || a.s3Testing.Peek() {
		return
	}
	userName := a.currentUser.Peek().Name
	a.s3Restoring.Set(true)
	a.s3Msg.Set("")

	go func() {
		a.s3SyncMu.Lock()
		defer a.s3SyncMu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		res, err := backup.RestoreFromS3(ctx, a.client, userName, a.currentS3Config())
		a.post(func() {
			a.s3Restoring.Set(false)
			if err != nil {
				a.s3MsgOK.Set(false)
				a.s3Msg.Set(err.Error())
				return
			}
			ts := res.SyncedAt.Format("2006-01-02 15:04")
			summary := fmt.Sprintf("%d memos · %d files", res.MemoCount+res.ArchivedCount, res.AttachmentCount)
			a.applyCloudMaps(res.MemoSyncMap, res.SyncedMemos, res.ViewSyncMap, res.SyncedViews)
			a.s3LastSyncTime.Set(ts)
			a.s3LastSyncSummary.Set(summary)
			msg := a.trfPeek("backup.restoredOK", res.RestoredCount)
			a.s3MsgOK.Set(true)
			a.s3Msg.Set(msg)
			a.persistConfig()
			a.refreshAll()
			a.toast(msg)
		})
	}()
}

func (a *appModel) cloudSyncMemoAsync(memoName string) {
	memoName = strings.TrimSpace(memoName)
	if memoName == "" || !a.currentS3Config().IsConfigured() {
		return
	}
	go func() {
		a.s3SyncMu.Lock()
		defer a.s3SyncMu.Unlock()

		cfg := a.currentS3Config()
		if !cfg.IsConfigured() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		m, err := a.client.GetMemo(ctx, memoName)
		if err != nil {
			return
		}
		delta, err := backup.SyncSingleMemo(ctx, a.client, cfg, m)
		if err != nil {
			a.post(func() {
				a.s3MsgOK.Set(false)
				a.s3Msg.Set(err.Error())
			})
			return
		}
		a.post(func() {
			a.applyCloudMaps(delta.MemoSyncMap, delta.SyncedMemos, delta.ViewSyncMap, delta.SyncedViews)
			a.s3LastSyncTime.Set(delta.SyncedAt.Format("2006-01-02 15:04"))
			a.s3MsgOK.Set(true)
			a.s3Msg.Set(a.trPeek("backup.synced"))
			a.persistConfig()
		})
	}()
}

func (a *appModel) cloudDeleteMemoAsync(memoName string) {
	memoName = strings.TrimSpace(memoName)
	if memoName == "" || !a.currentS3Config().IsConfigured() {
		return
	}
	go func() {
		a.s3SyncMu.Lock()
		defer a.s3SyncMu.Unlock()

		cfg := a.currentS3Config()
		if !cfg.IsConfigured() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		delta, err := backup.DeleteSingleMemo(ctx, cfg, memoName)
		if err != nil {
			return
		}
		a.post(func() {
			a.applyCloudMaps(delta.MemoSyncMap, delta.SyncedMemos, delta.ViewSyncMap, delta.SyncedViews)
			a.s3LastSyncTime.Set(delta.SyncedAt.Format("2006-01-02 15:04"))
			a.persistConfig()
		})
	}()
}

func (a *appModel) cloudSyncViewAsync(v memos.MemoView) {
	if !a.currentS3Config().IsConfigured() {
		return
	}
	go func() {
		a.s3SyncMu.Lock()
		defer a.s3SyncMu.Unlock()

		cfg := a.currentS3Config()
		if !cfg.IsConfigured() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		delta, err := backup.SyncSingleView(ctx, cfg, v)
		if err != nil {
			return
		}
		a.post(func() {
			a.applyCloudMaps(delta.MemoSyncMap, delta.SyncedMemos, delta.ViewSyncMap, delta.SyncedViews)
			a.s3LastSyncTime.Set(delta.SyncedAt.Format("2006-01-02 15:04"))
			a.persistConfig()
		})
	}()
}

func (a *appModel) cloudDeleteViewAsync(viewName string) {
	if strings.TrimSpace(viewName) == "" || !a.currentS3Config().IsConfigured() {
		return
	}
	go func() {
		a.s3SyncMu.Lock()
		defer a.s3SyncMu.Unlock()

		cfg := a.currentS3Config()
		if !cfg.IsConfigured() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		delta, err := backup.DeleteSingleView(ctx, cfg, viewName)
		if err != nil {
			return
		}
		a.post(func() {
			a.applyCloudMaps(delta.MemoSyncMap, delta.SyncedMemos, delta.ViewSyncMap, delta.SyncedViews)
			a.s3LastSyncTime.Set(delta.SyncedAt.Format("2006-01-02 15:04"))
			a.persistConfig()
		})
	}()
}

// Memo actions.
func (a *appModel) toggleMemoPin(m memos.Memo) {
	nextPinned := !m.Pinned
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := a.client.UpdateMemo(ctx, memos.Memo{
			Name:   m.Name,
			Pinned: nextPinned,
		}, []string{"pinned"})
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.refreshAll()
			a.cloudSyncMemoAsync(m.Name)
		})
	}()
}

func (a *appModel) toggleMemoArchive(m memos.Memo) {
	nextState := "ARCHIVED"
	toastKey := "memo.archived"
	if m.State == "ARCHIVED" {
		nextState = "NORMAL"
		toastKey = "memo.restored"
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := a.client.UpdateMemo(ctx, memos.Memo{
			Name:  m.Name,
			State: nextState,
		}, []string{"state"})
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.toast(a.trPeek(toastKey))
			a.refreshAll()
			a.cloudSyncMemoAsync(m.Name)
		})
	}()
}

func (a *appModel) toggleMemoTask(m memos.Memo, line int, checked bool) {
	updatedContent := memos.ToggleTaskLine(m.Content, line, checked)
	if updatedContent == m.Content {
		return
	}
	cur := slices.Clone(a.memosList.Peek())
	for i := range cur {
		if cur[i].Name == m.Name {
			cur[i].Content = updatedContent
			break
		}
	}
	a.memosList.Set(cur)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := a.client.UpdateMemo(ctx, memos.Memo{
			Name:    m.Name,
			Content: updatedContent,
		}, []string{"content"})
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				a.loadMemos(false)
				return
			}
			a.cloudSyncMemoAsync(m.Name)
		})
	}()
}

func (a *appModel) deleteMemo(m memos.Memo) {
	if strings.TrimSpace(m.Name) == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := a.client.DeleteMemo(ctx, m.Name)
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.toast(a.trPeek("memo.deleted"))
			a.refreshAll()
			a.cloudDeleteMemoAsync(m.Name)
		})
	}()
}

func (a *appModel) confirmDeleteMemo(m memos.Memo) {
	a.openConfirm(
		a.trPeek("memo.deleteTitle"),
		a.trPeek("memo.deleteMsg"),
		a.trPeek("memo.delete"),
		true,
		func() { a.deleteMemo(m) },
	)
}

func (a *appModel) copyMemoText(m memos.Memo) {
	a.mu.Lock()
	c := a.ctx
	a.mu.Unlock()
	if c != nil {
		c.Clipboard().SetText(m.Content)
	}
}

func (a *appModel) copyMemoMarkdown(m memos.Memo) {
	a.mu.Lock()
	c := a.ctx
	a.mu.Unlock()
	if c != nil {
		c.Clipboard().SetText(m.Content)
		a.toast(a.trPeek("memo.copied"))
	}
}

func (a *appModel) openConfirm(title, message, btnLabel string, danger bool, onConfirm func()) {
	a.confirmTitle.Set(title)
	a.confirmMessage.Set(message)
	a.confirmBtnLabel.Set(btnLabel)
	a.confirmDanger.Set(danger)
	a.confirmAction = onConfirm
	a.confirmOpen.Set(true)
}

func (a *appModel) runConfirmAction() {
	fn := a.confirmAction
	a.confirmAction = nil
	a.confirmOpen.Set(false)
	if fn != nil {
		fn()
	}
}

func (a *appModel) loadImageBitmap(rawURL string) (*ui.Bitmap, error) {
	resolved := a.client.ResolveURL(rawURL)
	if resolved == "" {
		return nil, fmt.Errorf("empty image url")
	}
	a.imgMu.Lock()
	if bmp, ok := a.imgCache[resolved]; ok {
		a.imgMu.Unlock()
		return bmp, nil
	}
	a.imgMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	data, _, err := a.client.FetchBinary(ctx, resolved)
	if err != nil {
		return nil, err
	}
	bmp, err := ui.DecodeBitmapScaled(data, 1600)
	if err != nil {
		return nil, err
	}

	a.imgMu.Lock()
	if len(a.imgCache) > 120 {
		clear(a.imgCache)
	}
	a.imgCache[resolved] = bmp
	a.imgMu.Unlock()
	return bmp, nil
}

func (a *appModel) openLightbox(urlStr, filename string) {
	a.lightboxURL.Set(urlStr)
	a.lightboxName.Set(filename)
	a.lightboxOpen.Set(true)
}

func (a *appModel) buildTrayMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: a.trPeek("tray.show"),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.showMainWindow()
			},
		},
		{
			Label: a.trPeek("tray.quickNote"),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.openQuickCaptureWindow()
			},
		},
		{Type: mygo.MenuItemSeparator},
		{
			Label: a.trPeek("tray.quit"),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				mygo.App.Quit()
			},
		},
	})
}

func (a *appModel) rebuildTrayMenu() {
	a.mu.Lock()
	tr := a.tray
	ready := a.appReady
	a.mu.Unlock()
	if !ready {
		return
	}
	menu := a.buildTrayMenu()
	if runtime.GOOS == "darwin" {
		mygo.App.Dock.SetMenu(menu)
	}
	if tr != nil {
		tr.SetMenu(a.buildTrayMenu())
	}
}

func (a *appModel) syncTrayVisibility() {
	a.mu.Lock()
	ready := a.appReady
	existing := a.tray
	a.mu.Unlock()
	if !ready {
		return
	}

	wantTray := a.closeAction.Peek() == "tray"
	if !wantTray {
		if existing != nil {
			existing.Destroy()
			a.mu.Lock()
			if a.tray == existing {
				a.tray = nil
			}
			a.mu.Unlock()
		}
		return
	}
	if existing != nil {
		existing.SetMenu(a.buildTrayMenu())
		return
	}

	trayIcon := logoPNG
	isTemplate := false
	if runtime.GOOS == "darwin" && len(trayTemplatePNG) > 0 {
		trayIcon = trayTemplatePNG
		isTemplate = true
	} else if runtime.GOOS != "darwin" && len(trayWindowsPNG) > 0 {
		trayIcon = trayWindowsPNG
	}

	tr, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "caca-tray",
		Icon:           trayIcon,
		IconIsTemplate: isTemplate,
		ToolTip:        "Caca",
		Menu:           a.buildTrayMenu(),
	})
	if err != nil {
		return
	}
	if runtime.GOOS != "darwin" {
		tr.OnClick(func() {
			a.showMainWindow()
		})
	}
	a.mu.Lock()
	a.tray = tr
	a.mu.Unlock()
}

func (a *appModel) showMainWindow() {
	a.mu.Lock()
	ready := a.appReady
	w := a.win
	a.mu.Unlock()
	if !ready || w == nil {
		return
	}
	if runtime.GOOS == "darwin" {
		mygo.App.Dock.Show()
	}
	mygo.App.Focus()
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	w.Focus()
	a.maybeAutoCheckUpdates()
}

func (a *appModel) handleMainWindowClose(e *mygo.CloseEvent) {
	if e.Quitting {
		return
	}
	action := a.closeAction.Peek()
	if action == "quit" {
		mygo.App.Quit()
		return
	}
	e.PreventDefault()
	a.mu.Lock()
	w := a.win
	a.mu.Unlock()
	if w != nil {
		w.Hide()
	}
	if runtime.GOOS == "darwin" {
		if action == "tray" {
			mygo.App.Dock.Hide()
		} else {
			mygo.App.Dock.Show()
		}
	}
	a.syncTrayVisibility()
}

// loadMemosAISetting queries GET /api/instance/settings/AI and prefills the latest configured model & endpoint.
func (a *appModel) loadMemosAISetting(force bool) {
	if !a.loggedIn.Peek() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		setting, err := a.client.GetInstanceAISetting(ctx)
		a.post(func() {
			if err != nil {
				if force {
					a.aiMsgOK.Set(false)
					a.aiMsg.Set(err.Error())
				}
				return
			}
			var chosen *memos.AIProvider
			model := strings.TrimSpace(setting.TextGeneration.Model)
			if len(setting.Providers) > 0 {
				// Prefer the provider bound to textGeneration; otherwise pick the latest added provider.
				if pid := strings.TrimSpace(setting.TextGeneration.ProviderID); pid != "" {
					for i := range setting.Providers {
						if setting.Providers[i].ID == pid {
							chosen = &setting.Providers[i]
							break
						}
					}
				}
				if chosen == nil {
					chosen = &setting.Providers[len(setting.Providers)-1]
				}
			}
			if chosen == nil && model == "" {
				if force {
					a.aiMsgOK.Set(false)
					a.aiMsg.Set(a.trPeek("ai.noMemosModel"))
				}
				return
			}

			endpoint := ""
			pType := ""
			hint := ""
			if chosen != nil {
				pType = chosen.Type
				endpoint = strings.TrimSpace(chosen.Endpoint)
				if endpoint == "" {
					endpoint = memos.DefaultAIEndpoint(chosen.Type)
				}
				hint = strings.TrimSpace(chosen.APIKeyHint)
			}
			if hint != "" {
				a.aiKeyHint.Set(hint)
			}

			changed := false
			if force || strings.TrimSpace(a.aiProviderType.Peek()) == "" {
				if pType != "" {
					a.aiProviderType.Set(pType)
					changed = true
				}
			}
			if force || strings.TrimSpace(a.aiEndpoint.Peek()) == "" {
				if endpoint != "" {
					a.aiEndpoint.Set(endpoint)
					changed = true
				}
			}
			if force || strings.TrimSpace(a.aiModel.Peek()) == "" {
				if model != "" {
					a.aiModel.Set(model)
					changed = true
				}
			}
			if changed {
				a.persistConfig()
			}
			if force {
				a.aiMsgOK.Set(true)
				a.aiMsg.Set(a.trPeek("ai.loadedMemos"))
			}
		})
	}()
}

func (a *appModel) testAIConnection() {
	if a.aiTesting.Peek() {
		return
	}
	a.persistConfig()
	cfg := a.currentAIConfig()
	a.aiTesting.Set(true)
	a.aiMsg.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := ai.TestConnection(ctx, cfg)
		a.post(func() {
			a.aiTesting.Set(false)
			if err != nil {
				a.aiMsgOK.Set(false)
				a.aiMsg.Set(err.Error())
				return
			}
			a.aiMsgOK.Set(true)
			a.aiMsg.Set(a.trPeek("ai.testOK"))
		})
	}()
}

// pauseGlobalShortcut temporarily unregisters the OS hotkey while the user is recording a new one.
func (a *appModel) pauseGlobalShortcut() {
	a.mu.Lock()
	prev := a.registeredShortcut
	ready := a.appReady
	a.registeredShortcut = ""
	a.mu.Unlock()
	if ready && prev != "" {
		mygo.GlobalShortcut.Unregister(prev)
	}
}

// resumeGlobalShortcut re-registers the saved OS hotkey if recording was cancelled.
func (a *appModel) resumeGlobalShortcut() {
	acc := strings.TrimSpace(a.quickShortcut.Peek())
	if acc == "" {
		return
	}
	a.mu.Lock()
	already := a.registeredShortcut
	ready := a.appReady
	a.mu.Unlock()
	if !ready || already == acc {
		return
	}
	if err := mygo.GlobalShortcut.Register(acc, func() {
		a.openQuickCaptureWindow()
	}); err == nil {
		a.mu.Lock()
		a.registeredShortcut = acc
		a.mu.Unlock()
	}
}

// applyGlobalShortcut registers or unregisters the OS-wide global Quick Note hotkey.
// Disabled by default (empty acc); only registers when the user configures a shortcut.
func (a *appModel) applyGlobalShortcut(acc string) error {
	acc = strings.TrimSpace(acc)

	a.mu.Lock()
	prev := a.registeredShortcut
	ready := a.appReady
	a.mu.Unlock()

	if ready && prev != "" {
		mygo.GlobalShortcut.Unregister(prev)
		a.mu.Lock()
		a.registeredShortcut = ""
		a.mu.Unlock()
	}

	if acc == "" {
		a.quickShortcut.Set("")
		a.quickShortcutErr.Set("")
		a.persistConfig()
		return nil
	}

	if ready {
		if err := mygo.GlobalShortcut.Register(acc, func() {
			a.openQuickCaptureWindow()
		}); err != nil {
			a.quickShortcutErr.Set(err.Error())
			return err
		}
		a.mu.Lock()
		a.registeredShortcut = acc
		a.mu.Unlock()
	}

	a.quickShortcut.Set(acc)
	a.quickShortcutErr.Set("")
	a.persistConfig()
	return nil
}

const (
	autoUpdateCheckInterval = time.Hour
	startupUpdateDelay      = 3 * time.Second
)

func (a *appModel) now() time.Time {
	if a.updateNowFn != nil {
		return a.updateNowFn()
	}
	return time.Now()
}

// scheduleStartupUpdateCheck runs a single delayed silent update check after cold start
// so it never competes with initial rendering, login, or memo syncing.
func (a *appModel) scheduleStartupUpdateCheck() {
	a.mu.Lock()
	if a.startupUpdateTimer != nil {
		a.startupUpdateTimer.Stop()
	}
	a.startupUpdateTimer = time.AfterFunc(startupUpdateDelay, func() {
		a.maybeAutoCheckUpdates()
	})
	a.mu.Unlock()
}

// maybeAutoCheckUpdates performs a silent GitHub Releases check if at least 1 hour has
// elapsed since the last check attempt. Triggered after cold launch and on window wake/focus.
func (a *appModel) maybeAutoCheckUpdates() {
	if a.updateInstalling.Peek() {
		return
	}
	now := a.now()
	a.mu.Lock()
	if !a.startedAt.IsZero() && now.Sub(a.startedAt) < startupUpdateDelay-500*time.Millisecond {
		a.mu.Unlock()
		return
	}
	if a.updateInFlight || (!a.lastUpdateAttempt.IsZero() && now.Sub(a.lastUpdateAttempt) < autoUpdateCheckInterval) {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	a.runUpdateCheck(true)
}

// checkUpdates manually queries GitHub Releases for the latest version of hagemon/caca,
// always bypassing the automatic 1-hour throttle.
func (a *appModel) checkUpdates() {
	a.runUpdateCheck(false)
}

func (a *appModel) runUpdateCheck(silent bool) {
	if a.updateInstalling.Peek() {
		return
	}
	now := a.now()
	a.mu.Lock()
	if a.updateInFlight {
		a.mu.Unlock()
		return
	}
	a.updateInFlight = true
	a.lastUpdateAttempt = now
	cached := a.updateCache
	checkFn := a.updateCheckFn
	a.mu.Unlock()

	if checkFn == nil {
		checkFn = updater.CheckWithETag
	}

	etag := ""
	if strings.TrimSpace(cached.ETag) != "" && strings.TrimSpace(cached.LatestVersion) != "" {
		// Only reuse ETag if we have usable cached metadata (and asset URL when an update exists).
		preview := updater.ResultFromCache(
			appVersion,
			cached.LatestVersion,
			cached.ReleaseURL,
			cached.AssetName,
			cached.DownloadURL,
			cached.AssetSize,
			cached.ETag,
		)
		if !preview.HasUpdate || strings.TrimSpace(preview.DownloadURL) != "" {
			etag = cached.ETag
		}
	}

	if !silent {
		a.updateChecking.Set(true)
	}

	go func() {
		res := checkFn(context.Background(), appVersion, updater.DefaultRepo, etag)
		checkedAt := a.now().UTC().Format(time.RFC3339)

		a.mu.Lock()
		a.updateInFlight = false
		if res.NotModified {
			a.updateCache.LastCheckedAt = checkedAt
			if res.ETag != "" {
				a.updateCache.ETag = res.ETag
			}
			curCache := a.updateCache
			a.mu.Unlock()

			resolved := updater.ResultFromCache(
				appVersion,
				curCache.LatestVersion,
				curCache.ReleaseURL,
				curCache.AssetName,
				curCache.DownloadURL,
				curCache.AssetSize,
				curCache.ETag,
			)
			a.persistConfig()
			a.post(func() {
				if !silent {
					a.updateChecking.Set(false)
				}
				if resolved.Checked {
					a.updateResult.Set(resolved)
				}
			})
			return
		}

		if res.Error != "" {
			a.mu.Unlock()
			a.post(func() {
				if !silent {
					a.updateChecking.Set(false)
					a.updateResult.Set(res)
				}
			})
			return
		}

		a.updateCache = memos.UpdateCheckCache{
			LastCheckedAt: checkedAt,
			ETag:          res.ETag,
			LatestVersion: res.LatestVersion,
			ReleaseURL:    res.ReleaseURL,
			AssetName:     res.AssetName,
			DownloadURL:   res.DownloadURL,
			AssetSize:     res.AssetSize,
		}
		a.mu.Unlock()

		a.persistConfig()
		a.post(func() {
			if !silent {
				a.updateChecking.Set(false)
			}
			a.updateResult.Set(res)
		})
	}()
}

// installUpdateAndRestart downloads and stages the update, then quits so the helper swaps & relaunches.
func (a *appModel) installUpdateAndRestart() {
	if a.updateInstalling.Peek() {
		return
	}
	res := a.updateResult.Peek()
	if !res.HasUpdate {
		return
	}
	if strings.TrimSpace(res.DownloadURL) == "" {
		if res.ReleaseURL != "" {
			a.openURL(res.ReleaseURL)
		}
		return
	}

	a.updateInstalling.Set(true)
	a.updateProgress.Set("")
	go func() {
		err := updater.ApplyAndRelaunch(context.Background(), res.DownloadURL, res.AssetName, func(downloaded, total int64) {
			if total > 0 {
				pct := fmt.Sprintf("%d%%", downloaded*100/total)
				a.post(func() { a.updateProgress.Set(pct) })
			}
		})
		a.post(func() {
			if err != nil {
				a.updateInstalling.Set(false)
				a.updateProgress.Set("")
				cur := a.updateResult.Peek()
				cur.Error = err.Error()
				a.updateResult.Set(cur)
				return
			}
			a.mu.Lock()
			hasWin := a.win != nil
			a.mu.Unlock()
			if hasWin {
				mygo.App.Quit()
			}
		})
	}()
}
