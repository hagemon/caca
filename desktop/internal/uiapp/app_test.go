package uiapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"caca/internal/ai"
	"caca/internal/memos"
	"caca/internal/updater"
)

func TestCacaSunbeamV2Flows(t *testing.T) {
	store, err := memos.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := newAppModel(store)

	tt := ui.NewTester(app.view, 1120, 740)
	defer tt.Close()
	tt.Frame()

	// 1. Login screen renders cleanly with NO pre-filled personal server URL!
	if app.loginURL.Peek() != "" {
		t.Fatalf("expected empty default loginURL on first launch, got %q", app.loginURL.Peek())
	}
	if _, ok := tt.Find("登录"); !ok {
		t.Fatal("expected Login button on initial screen")
	}

	// 2. Logged-in workspace on default Split Calendar.
	nowStr := time.Now().UTC().Format(time.RFC3339)
	todayKey := time.Now().Format("2006-01-02")
	sampleMemo := memos.Memo{
		Name:       "memos/m1",
		Content:    "# 高斯积分\n行内 $E = mc^2$ 与块级：\n\n$$\n\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}\n$$\n\n- [ ] 喂 Caca\n\n#鹦鹉",
		Visibility: "PRIVATE",
		State:      "NORMAL",
		Pinned:     true,
		CreateTime: nowStr,
		Property:   memos.MemoProperty{Title: "高斯积分"},
		Tags:       []string{"鹦鹉"},
	}
	app.loggedIn.Set(true)
	app.serverURL.Set("https://memos.example.com")
	app.currentUser.Set(memos.User{Name: "users/hagemon", Username: "hagemon"})
	app.calCounts.Set(map[string]int{todayKey: 1})
	app.monthByDay.Set(map[string][]memos.Memo{todayKey: {sampleMemo}})
	app.memoViews.Set([]memos.MemoView{
		{Name: "users/hagemon/views/v1", Title: "生活", Filter: `tag in ['personal']`},
	})
	app.tagStats.Set([]tagStat{{Name: "鹦鹉", Count: 1}})
	app.memosList.Set([]memos.Memo{sampleMemo})
	tt.Frame()

	if _, ok := tt.Find("日历"); !ok {
		t.Fatal("expected Calendar nav in sidebar")
	}
	if _, ok := tt.Find("刷新"); !ok {
		t.Fatal("expected manual Refresh button in sidebar top-right")
	}
	if _, ok := tt.Find("新建"); !ok {
		t.Fatal("expected single New button in header")
	}

	// 2b. Double-clicking the rendered memo card enters Editor directly!
	if box, ok := tt.Find("高斯积分"); ok {
		pt := ui.Point{X: box.X + 8, Y: box.Y + box.H/2}
		tt.ClickCount(pt, 2)
		tt.Frame()
		if !app.editorOpen.Peek() {
			t.Fatal("expected double-clicking memo card text to open editor")
		}
		app.closeEditor()
		tt.Frame()
	}

	// 3. Clicking the already-selected day toggles to whole month (calDay becomes "").
	app.toggleCalendarDay(todayKey)
	if app.calDay.Peek() != "" {
		t.Fatalf("expected clicking selected day again to clear calDay for whole month, got %q", app.calDay.Peek())
	}
	app.toggleCalendarDay(todayKey)
	if app.calDay.Peek() != todayKey {
		t.Fatalf("expected clicking day again to re-select %q, got %q", todayKey, app.calDay.Peek())
	}

	// 4. Expand Full Calendar -> hover delete icon opens confirm dialog -> enter Editor -> stays Expanded!
	app.calExpanded.Set(true)
	tt.Frame()
	if _, ok := tt.Find("高斯积分"); !ok {
		t.Fatal("expected inline memo title inside expanded full calendar cell")
	}
	if delBox, ok := tt.Find("删除"); ok {
		tt.ClickCount(ui.Point{X: delBox.X + delBox.W/2, Y: delBox.Y + delBox.H/2}, 1)
		tt.Frame()
		if app.confirmOpen.Peek() {
			t.Fatal("expected inline confirm pill rather than modal dialog on first click")
		}
		if _, ok := tt.Find("确认"); !ok {
			t.Fatal("expected calendar memo delete button to turn into inline '确认' pill")
		}
	} else {
		t.Fatal("expected hover close/delete icon button on calendar memo pill")
	}
	app.openEditMemoEditor(sampleMemo)
	tt.Frame()
	if _, ok := tt.Find("图片"); !ok {
		t.Fatal("expected Image button in dedicated split editor")
	}
	app.addEditorTag("数学")
	tt.Frame()
	if _, ok := tt.Find("#数学"); !ok {
		t.Fatal("expected custom tag chip '#数学' in editor")
	}
	app.closeEditor()
	tt.Frame()
	if !app.calExpanded.Peek() {
		t.Fatal("expected calExpanded to stay true when returning from editor")
	}

	// 5. Settings modal: General, Language (switch to English), Appearance (switch accent), Cloud, About.
	app.settingsOpen.Set(true)
	tt.Frame()
	if _, ok := tt.Find("退出登录"); !ok {
		t.Fatal("expected sign out button in General settings tab")
	}
	if _, ok := tt.Find("快速笔记"); !ok {
		t.Fatal("expected '快速笔记' label in General settings tab")
	}
	if _, ok := tt.Find("点击设置快捷键"); !ok {
		t.Fatal("expected '点击设置快捷键' default label in General settings tab")
	}
	if _, ok := tt.Find("云端"); !ok {
		t.Fatal("expected '云端' tab restored in Settings sidebar")
	}

	// 5a. Close window behavior radio defaults & switching.
	if app.closeAction.Peek() != "tray" {
		t.Fatalf("expected default closeAction 'tray', got %q", app.closeAction.Peek())
	}
	if runtime.GOOS == "darwin" {
		if _, ok := tt.Find("菜单栏显示"); !ok {
			t.Fatal("expected '菜单栏显示' radio option on macOS")
		}
		if _, ok := tt.Find("Dock 显示"); !ok {
			t.Fatal("expected 'Dock 显示' radio option on macOS")
		}
		app.setCloseAction("dock")
		if app.closeAction.Peek() != "dock" {
			t.Fatalf("expected closeAction 'dock', got %q", app.closeAction.Peek())
		}
	}
	app.setCloseAction("quit")
	if app.closeAction.Peek() != "quit" {
		t.Fatalf("expected closeAction 'quit', got %q", app.closeAction.Peek())
	}
	app.setCloseAction("tray")

	// 5a2. Settings -> AI tab renders Endpoint, Model, API Key, and Memos sync button.
	app.settingsTab.Set("ai")
	tt.Frame()
	if _, ok := tt.Find("从 Memos 读取"); !ok {
		t.Fatal("expected '从 Memos 读取' button in Settings -> AI tab")
	}
	app.settingsTab.Set("general")
	tt.Frame()

	// Verify Option/Alt+letter macOS dead-key physical fallback in accelerator recorder.
	if got := keyEventToAccelerator(ui.KeyEvent{Key: ui.KeyUnknown, Physical: ui.KeyN, Mods: ui.Alt}); got != "Alt+N" {
		t.Fatalf("expected Alt+N via Physical fallback, got %q", got)
	}

	app.settingsTab.Set("appearance")
	tt.Frame()
	app.setAccentID("sunbeam")
	app.setAccentID("pine")

	app.settingsTab.Set("language")
	tt.Frame()
	app.setLanguage("en")
	tt.Frame()
	if _, ok := tt.Find("Settings"); !ok {
		t.Fatal("expected English UI after switching language to en")
	}
	app.setLanguage("zh-CN")

	app.settingsTab.Set("backup")
	tt.Frame()
	if _, ok := tt.Find("S3兼容服务"); !ok {
		t.Fatal("expected 'S3兼容服务' subtitle in Cloud settings tab")
	}
	if _, ok := tt.Find("从 Memos 读取"); !ok {
		t.Fatal("expected '从 Memos 读取' button in Cloud settings tab")
	}
	if _, ok := tt.Find("立即同步"); !ok {
		t.Fatal("expected Sync now button in Cloud settings tab")
	}
	if _, ok := tt.Find("从云端恢复"); !ok {
		t.Fatal("expected Restore from cloud button in Cloud settings tab")
	}
	// Verify Restore button prompts with overwrite warning dialog.
	app.s3Endpoint.Set("https://r2.example.com")
	app.s3Bucket.Set("memos")
	app.s3AccessKey.Set("ak")
	app.s3SecretKey.Set("sk")
	app.confirmRestoreFromS3()
	tt.Frame()
	if !app.confirmOpen.Peek() || app.confirmMessage.Peek() != "建议数据丢失时使用，会从云端覆盖当前服务器数据。确定继续吗？" {
		t.Fatalf("expected overwrite warning dialog on restore, open=%v msg=%q", app.confirmOpen.Peek(), app.confirmMessage.Peek())
	}
	app.confirmOpen.Set(false)
	app.s3Endpoint.Set("")
	app.s3Bucket.Set("")
	app.s3AccessKey.Set("")
	app.s3SecretKey.Set("")
	tt.Frame()
	app.s3Syncing.Set(true)
	tt.Frame()
	if _, ok := tt.Find("同步中..."); !ok {
		t.Fatal("expected syncing label when s3Syncing is true")
	}
	app.s3Syncing.Set(false)
	tt.Frame()

	app.settingsTab.Set("about")
	tt.Frame()
	if _, ok := tt.Find("v" + appVersion); !ok {
		t.Fatal("expected version in About settings tab")
	}
	if _, ok := tt.Find("检查更新"); !ok {
		t.Fatal("expected Check for updates button in About settings tab")
	}
	app.settingsOpen.Set(false)

	// 5b. Global Quick Capture shortcut is DISABLED by default, and persists when configured.
	if app.quickShortcut.Peek() != "" {
		t.Fatalf("expected global shortcut disabled by default, got %q", app.quickShortcut.Peek())
	}
	if err := app.applyGlobalShortcut("Cmd+Shift+M"); err != nil {
		t.Fatalf("applyGlobalShortcut: %v", err)
	}
	if app.quickShortcut.Peek() != "Cmd+Shift+M" {
		t.Fatalf("expected quickShortcut 'Cmd+Shift+M', got %q", app.quickShortcut.Peek())
	}

	// 5c. Quick Capture mini window renders date+time picker & Task Decompose button (always visible, greyed out without key).
	app.quickDate.Set("2026-12-25")
	app.quickTime.Set("17:30")
	qtt := ui.NewTester(app.quickCaptureView, 460, 276)
	defer qtt.Close()
	qtt.Frame()
	if _, ok := qtt.Find("发布"); !ok {
		t.Fatal("expected Publish button in quick capture window")
	}
	if _, ok := qtt.Find("2026-12-25 17:30"); !ok {
		t.Fatal("expected date+time picker showing selected date and time in quick capture window")
	}
	if _, ok := qtt.Find("任务拆解"); !ok {
		t.Fatal("expected Task Decompose button always visible in quick capture window")
	}
	// Verify decomposed tasks preview UI renders cleanly with concise Title + supporting Content details + default 17:30 time.
	app.quickTasks.Set([]ai.DecomposedTask{
		{Date: "2027-01-05", Time: "10:00", Title: "提交专家考评表", Content: "交给综合部小张"},
		{Date: "2026-12-30", Title: "买鸟粮"},
	})
	qtt.Frame()
	if _, ok := qtt.Find("2027-01-05 10:00"); !ok {
		t.Fatal("expected explicit time in decomposed task preview")
	}
	if _, ok := qtt.Find("2026-12-30 17:30"); !ok {
		t.Fatal("expected default 17:30 time in decomposed task preview")
	}
	if _, ok := qtt.Find("提交专家考评表"); !ok {
		t.Fatal("expected concise task title in decomposed task preview")
	}
	if _, ok := qtt.Find("交给综合部小张"); !ok {
		t.Fatal("expected supporting detail content in decomposed task preview")
	}
	if _, ok := qtt.Find("发布全部 (2)"); !ok {
		t.Fatal("expected '发布全部 (2)' button in decomposed task preview")
	}
	app.quickTasks.Set([]ai.DecomposedTask{})
	qtt.Frame()

	// 5d. Editor top-right Date+Time Picker & Todo/Done toggles (default OFF for new note, default 17:30 for non-today date).
	app.openNewMemoEditor("2026-12-20")
	tt.Frame()
	if app.editorDate.Peek() != "2026-12-20" || app.editorTime.Peek() != "17:30" {
		t.Fatalf("expected editorDate '2026-12-20' and editorTime '17:30', got %q %q", app.editorDate.Peek(), app.editorTime.Peek())
	}
	if _, ok := tt.Find("2026-12-20 17:30"); !ok {
		t.Fatal("expected date+time picker button displaying '2026-12-20 17:30' in editor top-right")
	}
	if len(memos.ExtractTags(app.editorContent.Peek())) != 0 {
		t.Fatalf("expected todo/done off by default for new note, got content=%q", app.editorContent.Peek())
	}
	app.toggleEditorStatus("todo")
	if tags := memos.ExtractTags(app.editorContent.Peek()); len(tags) != 1 || tags[0] != "todo" {
		t.Fatalf("expected #todo after clicking todo in editor, got %v", tags)
	}
	app.toggleEditorStatus("done")
	if tags := memos.ExtractTags(app.editorContent.Peek()); len(tags) != 1 || tags[0] != "done" {
		t.Fatalf("expected #done (replacing #todo) in editor, got %v", tags)
	}
	app.toggleEditorStatus("done")
	if tags := memos.ExtractTags(app.editorContent.Peek()); len(tags) != 0 {
		t.Fatalf("expected status tags cleared on second click, got %v", tags)
	}
	app.closeEditor()
	tt.Frame()

	// 5e. Clipboard image paste uploads via Memos official /api/attachments endpoint.
	attSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/attachments" {
			_ = json.NewEncoder(w).Encode(memos.Attachment{
				Name:     "attachments/att-pasted-1",
				Filename: "pasted.png",
				Type:     "image/png",
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer attSrv.Close()
	app.client = memos.NewClient(attSrv.URL, "tok")
	app.openNewMemoEditor(todayKey)
	app.readClipboardImage = func() []byte { return []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a} }
	if !app.handleEditorPaste("") {
		t.Fatal("expected handleEditorPaste to consume pasted PNG image")
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(app.editorAttachments.Peek()) == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(15 * time.Millisecond)
	}
	if len(app.editorAttachments.Peek()) != 1 || app.editorAttachments.Peek()[0].Name != "attachments/att-pasted-1" {
		t.Fatalf("expected uploaded pasted attachment, got %+v", app.editorAttachments.Peek())
	}
	app.readClipboardImage = nil
	app.closeEditor()
	tt.Frame()

	// 5f. Calendar double-click on empty day opens new memo editor for that date.
	app.calExpanded.Set(true)
	app.monthByDay.Set(map[string][]memos.Memo{})
	tt.Frame()
	targetDay := time.Date(app.calYear.Peek(), time.Month(app.calMonth.Peek()), 15, 0, 0, 0, 0, time.Local).Format("2006-01-02")
	box, ok := tt.Find(targetDay)
	if !ok {
		t.Fatalf("expected calendar cell button for %s", targetDay)
	}
	pt := ui.Point{X: box.X + 40, Y: box.Y + 40}
	tt.ClickCount(pt, 1)
	tt.ClickCount(pt, 2)
	tt.Frame()
	if !app.editorOpen.Peek() {
		t.Fatal("expected double-clicking empty area of day cell in calendar to open new memo editor")
	}
	if app.editorMemoName.Peek() != "" || app.editorDate.Peek() != targetDay {
		t.Fatalf("expected new memo for %s, got name=%q date=%q", targetDay, app.editorMemoName.Peek(), app.editorDate.Peek())
	}
	app.closeEditor()
	tt.Frame()

	// 6. Mutually exclusive Todo / Done status tag toggling.
	app.toggleMemoStatus(sampleMemo, "todo")
	got1 := app.memosList.Peek()[0]
	if !memoHasTag(got1, "todo") || memoHasTag(got1, "done") {
		t.Fatalf("expected #todo set and #done unset, got tags=%v content=%q", got1.Tags, got1.Content)
	}
	app.toggleMemoStatus(got1, "done")
	got2 := app.memosList.Peek()[0]
	if memoHasTag(got2, "todo") || !memoHasTag(got2, "done") {
		t.Fatalf("expected #done set and #todo cleared, got tags=%v content=%q", got2.Tags, got2.Content)
	}
	app.toggleMemoStatus(got2, "done")
	got3 := app.memosList.Peek()[0]
	if memoHasTag(got3, "todo") || memoHasTag(got3, "done") {
		t.Fatalf("expected both status tags cleared on second click, got tags=%v content=%q", got3.Tags, got3.Content)
	}

	// 7. Calendar expanded state & global shortcut persist across restarts.
	app.setCalendarExpanded(true)
	time.Sleep(40 * time.Millisecond)
	reloaded := newAppModel(store)
	if !reloaded.calExpanded.Peek() {
		t.Fatal("expected calExpanded=true to be persisted and restored on next launch")
	}
	if reloaded.quickShortcut.Peek() != "Cmd+Shift+M" {
		t.Fatalf("expected quickShortcut persisted as 'Cmd+Shift+M', got %q", reloaded.quickShortcut.Peek())
	}
}

func TestArcMDEditorIntegration(t *testing.T) {
	store, err := memos.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := newAppModel(store)
	app.loggedIn.Set(true)
	app.currentUser.Set(memos.User{Name: "users/1", Username: "tester", DisplayName: "Tester"})

	tt := ui.NewTester(app.view, 1180, 760)
	defer tt.Close()
	tt.Frame()

	// 1. Open existing rich Markdown memo with heading, task list, inline & block math, and tags.
	richMD := "# 周报\n\n- [ ] 完成编辑器集成\n\n质能方程 $E = mc^2$\n\n$$\n\\int_0^1 x^2 \\, dx = \\frac{1}{3}\n$$\n\n#caca #arcmd"
	app.openEditMemoEditor(memos.Memo{
		Name:       "memos/rich-1",
		Content:    richMD,
		Visibility: "PRIVATE",
		CreateTime: time.Now().Format(time.RFC3339),
	})
	tt.Frame()

	if app.arcEditor == nil {
		t.Fatal("expected arcEditor instance to be created when opening editor")
	}
	if got := app.currentEditorMarkdown(); !strings.Contains(got, "完成编辑器集成") || !strings.Contains(got, "#arcmd") {
		t.Fatalf("expected rich markdown content preserved in ArcMD editor, got %q", got)
	}

	// 2. Typing via ArcMD ReplaceText syncs back to editorContent via OnDocumentChange.
	app.arcEditor.ReplaceText(nil, " 补充内容")
	tt.Frame()
	if got := app.editorContent.Peek(); !strings.Contains(got, "补充内容") {
		t.Fatalf("expected editorContent synced after ArcMD edit, got %q", got)
	}

	// 3. Emoji insertion inserts into ArcMD at caret.
	app.insertRawAtCursor("🎉")
	tt.Frame()
	if got := app.currentEditorMarkdown(); !strings.Contains(got, "🎉") {
		t.Fatalf("expected emoji inserted into ArcMD editor, got %q", got)
	}

	// 4. Add & remove tags update ArcMD document cleanly.
	app.addEditorTag("work")
	tt.Frame()
	if !strings.Contains(app.currentEditorMarkdown(), "#work") {
		t.Fatalf("expected #work tag appended in ArcMD editor, got %q", app.currentEditorMarkdown())
	}
	app.removeEditorTag("work")
	tt.Frame()
	if strings.Contains(app.currentEditorMarkdown(), "#work") {
		t.Fatalf("expected #work tag removed from ArcMD editor, got %q", app.currentEditorMarkdown())
	}

	// 5. Theme, accent, and language switches update ArcMD options reactively without panics.
	app.setThemeMode("dark")
	app.setAccentID("sunbeam")
	app.setLanguage("en")
	tt.Frame()
	app.setThemeMode("light")
	app.setAccentID("pine")
	app.setLanguage("zh-CN")
	tt.Frame()

	// 6. Pasting image bytes via ArcMD callback uploads to Memos and inserts an image block inline.
	attSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/attachments" {
			_ = json.NewEncoder(w).Encode(memos.Attachment{
				Name:     "attachments/arc-img-1",
				Filename: "arc-pasted.png",
				Type:     "image/png",
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer attSrv.Close()
	app.client = memos.NewClient(attSrv.URL, "tok")
	app.handleArcPasteImage([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	deadline := time.Now().Add(2 * time.Second)
	for len(app.editorAttachments.Peek()) == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(15 * time.Millisecond)
	}
	if len(app.editorAttachments.Peek()) != 1 {
		t.Fatalf("expected pasted image attachment uploaded, got %d", len(app.editorAttachments.Peek()))
	}
	if got := app.currentEditorMarkdown(); !strings.Contains(got, "/file/attachments/arc-img-1/arc-pasted.png") {
		t.Fatalf("expected pasted image inserted into ArcMD document, got %q", got)
	}

	app.closeEditor()
	tt.Frame()
	if app.arcEditor != nil {
		t.Fatal("expected arcEditor cleared on closeEditor")
	}
}

func TestCompactTodoDoneListView(t *testing.T) {
	// 1. Unit test title/body/tag splitting.
	title, body, extra := splitMemoTitleAndBody(memos.Memo{
		Content: "# 发布新版本\n- 检查 macOS DMG\n- 打包 Windows ZIP\n#todo #工作",
	}, "todo", "done")
	if title != "发布新版本" {
		t.Fatalf("expected title '发布新版本', got %q", title)
	}
	if !strings.Contains(body, "检查 macOS DMG") || !strings.Contains(body, "打包 Windows ZIP") {
		t.Fatalf("expected compact body lines, got %q", body)
	}
	if strings.Contains(body, "#todo") {
		t.Fatalf("expected status tag stripped from body, got %q", body)
	}
	if len(extra) != 1 || extra[0] != "工作" {
		t.Fatalf("expected extra tag ['工作'], got %v", extra)
	}

	singleTitle, singleBody, singleExtra := splitMemoTitleAndBody(memos.Memo{
		Content: "买鸟粮 #todo",
	}, "todo", "done")
	if singleTitle != "买鸟粮" || singleBody != "" || len(singleExtra) != 0 {
		t.Fatalf("unexpected single-line split: title=%q body=%q extra=%v", singleTitle, singleBody, singleExtra)
	}

	// 2. Render #todo and #done compact list views in ui.NewTester.
	store, err := memos.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := newAppModel(store)
	app.loggedIn.Set(true)
	app.currentUser.Set(memos.User{Name: "users/1", Username: "tester", DisplayName: "Tester"})
	nowStr := time.Now().UTC().Format(time.RFC3339)
	app.memosList.Set([]memos.Memo{
		{
			Name:       "memos/t1",
			Content:    "# 写周报\n整理本周进度并同步给团队\n#todo",
			Tags:       []string{"todo"},
			CreateTime: nowStr,
		},
		{
			Name:       "memos/t2",
			Content:    "买鸟粮 #todo",
			Tags:       []string{"todo"},
			CreateTime: nowStr,
		},
	})
	app.activeNav.Set(navTag)
	app.activeTag.Set("todo")

	tt := ui.NewTester(app.view, 1120, 740)
	defer tt.Close()
	tt.Frame()

	if !app.isCompactStatusTagView() {
		t.Fatal("expected #todo tag view to use compact status list")
	}
	if _, ok := tt.Find("写周报"); !ok {
		t.Fatal("expected compact row title '写周报'")
	}
	if _, ok := tt.Find("整理本周进度并同步给团队"); !ok {
		t.Fatal("expected compact row body below title")
	}
	if _, ok := tt.Find("买鸟粮"); !ok {
		t.Fatal("expected single-line todo title '买鸟粮'")
	}

	// Switch to #done tag — still uses compact list.
	app.activeTag.Set("done")
	tt.Frame()
	if !app.isCompactStatusTagView() {
		t.Fatal("expected #done tag view to use compact status list")
	}

	// Switch to normal tag — switches back to full card view.
	app.activeTag.Set("日记")
	tt.Frame()
	if app.isCompactStatusTagView() {
		t.Fatal("expected normal tag view NOT to use compact status list")
	}

	// 3. Sorting order: #todo earliest->latest, #done latest->earliest.
	early := memos.Memo{Name: "memos/early", Content: "Early #todo", CreateTime: "2026-12-01T08:00:00Z"}
	late := memos.Memo{Name: "memos/late", Content: "Late #todo", CreateTime: "2026-12-28T08:00:00Z"}
	todoSorted := sortCompactStatusMemos([]memos.Memo{late, early}, false)
	if todoSorted[0].Name != "memos/early" || todoSorted[1].Name != "memos/late" {
		t.Fatalf("expected #todo sorted earliest->latest, got %v, %v", todoSorted[0].Name, todoSorted[1].Name)
	}
	doneSorted := sortCompactStatusMemos([]memos.Memo{early, late}, true)
	if doneSorted[0].Name != "memos/late" || doneSorted[1].Name != "memos/early" {
		t.Fatalf("expected #done sorted latest->earliest, got %v, %v", doneSorted[0].Name, doneSorted[1].Name)
	}
}

func TestCardActionsCopyAndInlineDelete(t *testing.T) {
	deletedName := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/memos/") {
			deletedName = strings.TrimPrefix(r.URL.Path, "/api/")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_, _ = w.Write([]byte(`{"memos":[]}`))
	}))
	defer srv.Close()

	store, err := memos.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := newAppModel(store)
	app.client = memos.NewClient(srv.URL, "tok")
	app.loggedIn.Set(true)
	app.currentUser.Set(memos.User{Name: "users/1", Username: "tester", DisplayName: "Tester"})
	app.activeNav.Set(navTimeline)
	app.memosList.Set([]memos.Memo{
		{
			Name:       "memos/card-1",
			Content:    "测试卡片内容 #demo",
			Tags:       []string{"demo"},
			Reactions:  []memos.Reaction{{Name: "reactions/1", ReactionType: "👍", Creator: "users/1"}},
			CreateTime: time.Now().UTC().Format(time.RFC3339),
		},
	})

	tt := ui.NewTester(app.view, 1120, 740)
	defer tt.Close()
	tt.Frame()

	// Emoji reaction button & reaction pills are completely removed, and '...' More button is removed.
	if _, ok := tt.Find("添加表情"); ok {
		t.Fatal("expected Add reaction button removed from memo card")
	}
	if _, ok := tt.Find("👍"); ok {
		t.Fatal("expected emoji reaction pills removed from memo card footer")
	}

	// Copy, Pin, Edit, Todo, Done, Delete are all directly available on the card header.
	for _, want := range []string{"待办", "已完成", "复制 Markdown", "置顶", "编辑", "删除"} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("expected card header action %q", want)
		}
	}

	// Clicking Copy triggers in-place checkmark feedback.
	copyBox, _ := tt.Find("复制 Markdown")
	tt.ClickCount(ui.Point{X: copyBox.X + copyBox.W/2, Y: copyBox.Y + copyBox.H/2}, 1)
	tt.Frame()
	if _, ok := tt.Find("已复制 Markdown"); !ok {
		t.Fatal("expected Copy button to switch to copied checkmark state")
	}

	// Two-click inline Delete -> Confirm deletes immediately without modal and without opening editor.
	delBox, _ := tt.Find("删除")
	tt.ClickCount(ui.Point{X: delBox.X + delBox.W/2, Y: delBox.Y + delBox.H/2}, 1)
	tt.Frame()
	if app.confirmOpen.Peek() {
		t.Fatal("expected no modal dialog on inline delete")
	}
	confBox, ok := tt.Find("确认")
	if !ok {
		t.Fatal("expected Delete button to expand into '确认' pill")
	}
	if confBox.W <= delBox.W {
		t.Fatalf("expected '确认' pill wider than icon button (before=%.1f after=%.1f)", delBox.W, confBox.W)
	}
	tt.ClickCount(ui.Point{X: confBox.X + confBox.W/2, Y: confBox.Y + confBox.H/2}, 1)
	deadline := time.Now().Add(2 * time.Second)
	for deletedName == "" && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(15 * time.Millisecond)
	}
	if deletedName != "memos/card-1" {
		t.Fatalf("expected memos/card-1 deleted via inline confirm, got %q", deletedName)
	}
	if app.editorOpen.Peek() {
		t.Fatal("expected rapid two-click inline delete NOT to open editor")
	}
}

func TestAutoUpdateThrottleAndSidebarPill(t *testing.T) {
	store, err := memos.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	prevVer := appVersion
	appVersion = "0.1.7"
	defer func() { appVersion = prevVer }()

	app := newAppModel(store)
	curNow := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	app.startedAt = curNow.Add(-10 * time.Second)
	app.updateNowFn = func() time.Time { return curNow }

	var calls atomic.Int32
	var lastETag atomic.Value
	app.updateCheckFn = func(_ context.Context, currentVersion, _ string, etag string) updater.CheckResult {
		n := calls.Add(1)
		lastETag.Store(etag)
		switch n {
		case 1:
			return updater.CheckResult{
				Checked:        true,
				HasUpdate:      true,
				CurrentVersion: currentVersion,
				LatestVersion:  "0.1.8",
				ReleaseURL:     "https://github.com/hagemon/caca/releases/tag/v0.1.8",
				AssetName:      "caca-0.1.8-arm64.dmg",
				DownloadURL:    "https://example.com/caca-0.1.8-arm64.dmg",
				AssetSize:      1024,
				ETag:           `"etag-018"`,
			}
		case 2:
			return updater.CheckResult{
				Checked:        true,
				NotModified:    true,
				CurrentVersion: currentVersion,
				ETag:           etag,
			}
		default:
			return updater.CheckResult{
				Checked:        true,
				CurrentVersion: currentVersion,
				LatestVersion:  currentVersion,
				Error:          "network offline",
			}
		}
	}

	tt := ui.NewTester(app.view, 1120, 740)
	defer tt.Close()
	app.loggedIn.Set(true)
	app.currentUser.Set(memos.User{Name: "users/hagemon", Username: "hagemon"})
	tt.Frame()

	// 1. Before any update is found, sidebar update pill is absent.
	if _, ok := tt.Find("发现新版本 v0.1.8"); ok {
		t.Fatal("did not expect sidebar update pill before update check")
	}

	// 2. First auto-check finds v0.1.8 and shows the compact pill immediately to the left of Settings.
	app.maybeAutoCheckUpdates()
	deadline := time.Now().Add(2 * time.Second)
	for !app.updateResult.Peek().HasUpdate && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if calls.Load() != 1 {
		t.Fatalf("expected 1 check call, got %d", calls.Load())
	}
	pillBox, ok := tt.Find("发现新版本 v0.1.8")
	if !ok {
		t.Fatal("expected sidebar update pill to appear when update is found")
	}
	settingsBox, ok := tt.Find("设置")
	if !ok {
		t.Fatal("expected Settings button in sidebar footer")
	}
	if pillBox.X+pillBox.W > settingsBox.X+1 {
		t.Fatalf("expected update pill to sit to the left of Settings (pill right=%.1f, settings left=%.1f)", pillBox.X+pillBox.W, settingsBox.X)
	}

	// Clicking the update pill jumps straight into Settings -> About.
	tt.ClickCount(ui.Point{X: pillBox.X + pillBox.W/2, Y: pillBox.Y + pillBox.H/2}, 1)
	tt.Frame()
	if !app.settingsOpen.Peek() || app.settingsTab.Peek() != "about" {
		t.Fatalf("expected clicking update pill to open Settings -> about, got open=%v tab=%q", app.settingsOpen.Peek(), app.settingsTab.Peek())
	}

	// 3. Within 1 hour, wake/focus auto-check is throttled (no extra network call).
	curNow = curNow.Add(59 * time.Minute)
	app.maybeAutoCheckUpdates()
	time.Sleep(30 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("expected auto-check to stay throttled within 1h, got %d calls", calls.Load())
	}

	// 4. After 1 hour, wake triggers conditional ETag check (304 Not Modified) and preserves update state.
	curNow = curNow.Add(2 * time.Minute)
	app.maybeAutoCheckUpdates()
	deadline = time.Now().Add(2 * time.Second)
	for calls.Load() < 2 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(40 * time.Millisecond)
	tt.Frame()
	if got, _ := lastETag.Load().(string); got != `"etag-018"` {
		t.Fatalf("expected conditional request with ETag \"etag-018\", got %q", got)
	}
	if !app.updateResult.Peek().HasUpdate || app.updateResult.Peek().LatestVersion != "0.1.8" {
		t.Fatalf("expected 304 to preserve cached update v0.1.8, got %+v", app.updateResult.Peek())
	}

	// 5. Silent auto-check network error after another hour must NOT clear existing update or show error text.
	curNow = curNow.Add(61 * time.Minute)
	app.maybeAutoCheckUpdates()
	deadline = time.Now().Add(2 * time.Second)
	for calls.Load() < 3 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(40 * time.Millisecond)
	tt.Frame()
	if !app.updateResult.Peek().HasUpdate || app.updateResult.Peek().Error != "" {
		t.Fatalf("expected silent auto-check error to leave existing update untouched, got %+v", app.updateResult.Peek())
	}

	// 6. Restarting app within 1 hour hydrates cached update immediately from config.json.
	restarted := newAppModel(store)
	if !restarted.updateResult.Peek().HasUpdate || restarted.updateResult.Peek().LatestVersion != "0.1.8" {
		t.Fatalf("expected restarted app to hydrate cached update v0.1.8, got %+v", restarted.updateResult.Peek())
	}
}
