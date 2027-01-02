package uiapp

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"caca/internal/ai"
	arcmdmodel "caca/internal/arcmd/document"
	arcmdeditor "caca/internal/arcmd/editor"
	"caca/internal/memos"
)

func (a *appModel) resetArcEditor(initialMD string, placeCaretAtEnd bool) {
	syncArcMDLanguage(a.language.Peek())
	ed := arcmdeditor.New(initialMD)
	if placeCaretAtEnd {
		n := ed.Len()
		ed.SetSelection(n, n)
	}
	ed.Focus()
	a.arcEditor = ed
	a.arcEditorSyncedVer = ed.Version()
	a.editorContent.Set(initialMD)
	a.editorDocGen.Set(a.editorDocGen.Peek() + 1)
}

func (a *appModel) syncFromArcEditor(ed *arcmdeditor.Editor) string {
	if ed == nil || a.arcEditor != ed {
		return a.editorContent.Peek()
	}
	md := arcmdeditor.ExportMarkdownWithLineEnding(ed.Committed(), arcmdeditor.LineEndingLF)
	a.arcEditorSyncedVer = ed.Version()
	if a.editorContent.Peek() != md {
		a.editorContent.Set(md)
	}
	return md
}

func (a *appModel) currentEditorMarkdown() string {
	ed := a.arcEditor
	if ed != nil && (ed.Composing() || ed.Version() != a.arcEditorSyncedVer) {
		if ed.Composing() {
			ed.LeavePreedit()
		}
		return a.syncFromArcEditor(ed)
	}
	return a.editorContent.Peek()
}

func (a *appModel) openNewMemoEditor(dateHint string) {
	now := time.Now()
	today := now.Format("2006-01-02")
	dateHint = strings.TrimSpace(dateHint)
	if dateHint == "" {
		dateHint = today
	}
	initTime := now.Format("15:04")
	if dateHint != today {
		initTime = ai.DefaultTaskTime
	}
	a.editorMemoName.Set("")
	a.editorVisibility.Set("PRIVATE")
	a.editorPinned.Set(false)
	a.editorDate.Set(dateHint)
	a.editorTime.Set(initTime)
	a.editorOrigDate.Set("")
	a.editorOrigTimeStr.Set("")
	a.editorTimeTouched = false
	a.editorOrigTime = time.Time{}
	a.editorAttachments.Set([]memos.Attachment{})
	a.editorTagInput.Set("")
	a.editorError.Set("")
	a.editorSavedMsg.Set("")
	a.editorSaving.Set(false)
	a.editorUploading.Set(false)

	initial := ""
	if a.activeNav.Peek() == navTag {
		if t := strings.TrimSpace(a.activeTag.Peek()); t != "" {
			initial = "#" + t + " "
		}
	}
	a.resetArcEditor(initial, initial != "")
	a.editorOpen.Set(true)
}

func (a *appModel) openEditMemoEditor(m memos.Memo) {
	origTime := m.CreatedAt()
	if origTime.IsZero() {
		origTime = time.Now()
	}
	origDate := origTime.Format("2006-01-02")
	origHM := origTime.Format("15:04")
	a.editorMemoName.Set(m.Name)
	vis := m.Visibility
	if vis == "" {
		vis = "PRIVATE"
	}
	a.editorVisibility.Set(vis)
	a.editorPinned.Set(m.Pinned)
	a.editorDate.Set(origDate)
	a.editorTime.Set(origHM)
	a.editorOrigDate.Set(origDate)
	a.editorOrigTimeStr.Set(origHM)
	a.editorTimeTouched = false
	a.editorOrigTime = origTime
	a.editorAttachments.Set(slices.Clone(m.Attachments))
	a.editorTagInput.Set("")
	a.editorError.Set("")
	a.editorSavedMsg.Set("")
	a.editorSaving.Set(false)
	a.editorUploading.Set(false)
	// NOTE: calExpanded is intentionally preserved so returning from editor keeps expanded full-calendar state!
	a.resetArcEditor(m.Content, false)
	a.editorOpen.Set(true)
}

func (a *appModel) closeEditor() {
	a.editorOpen.Set(false)
	a.editorError.Set("")
	a.editorSavedMsg.Set("")
	a.arcEditor = nil
	a.arcEditorSyncedVer = 0
}

func (a *appModel) addEditorTag(raw string) {
	tag := memos.SanitizeTag(raw)
	if tag == "" {
		return
	}
	cur := a.currentEditorMarkdown()
	next := memos.AppendTag(cur, tag)
	a.resetArcEditor(next, true)
	a.editorTagInput.Set("")
}

func (a *appModel) removeEditorTag(tag string) {
	cur := a.currentEditorMarkdown()
	next := memos.RemoveTag(cur, tag)
	a.resetArcEditor(next, true)
}

func (a *appModel) toggleEditorStatus(target string) {
	todoT, doneT := a.normalizedStatusTags()
	cur := a.currentEditorMarkdown()
	tags := memos.ExtractTags(cur)
	isTodo := slices.Contains(tags, todoT)
	isDone := slices.Contains(tags, doneT)

	switch target {
	case "todo":
		cur = memos.RemoveTag(cur, doneT)
		if isTodo {
			cur = memos.RemoveTag(cur, todoT)
		} else {
			cur = memos.AppendTag(cur, todoT)
		}
	case "done":
		cur = memos.RemoveTag(cur, todoT)
		if isDone {
			cur = memos.RemoveTag(cur, doneT)
		} else {
			cur = memos.AppendTag(cur, doneT)
		}
	default:
		return
	}
	a.resetArcEditor(cur, true)
}

func (a *appModel) pickAndUploadImages() {
	if a.editorUploading.Peek() {
		return
	}
	a.mu.Lock()
	win := a.win
	a.mu.Unlock()

	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   win,
			Title:    a.trPeek("editor.image"),
			Multiple: true,
			Filters: []mygo.FileFilter{
				{
					Name:       "Images",
					Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "bmp"},
					MIMETypes:  []string{"image/*"},
				},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.uploadAttachmentFilesAt(paths, false, -1)
	}()
}

func isImageFilePath(p string) bool {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(p))) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg", ".avif":
		return true
	default:
		return false
	}
}

func (a *appModel) getClipboardImageBytes() []byte {
	if a.readClipboardImage != nil {
		return a.readClipboardImage()
	}
	a.mu.Lock()
	hasWin := a.win != nil || a.quickWin != nil
	a.mu.Unlock()
	if !hasWin {
		return nil
	}
	return mygo.Clipboard.ReadImage()
}

func (a *appModel) getClipboardFiles() []string {
	if a.readClipboardFiles != nil {
		files, _ := a.readClipboardFiles()
		return files
	}
	a.mu.Lock()
	hasWin := a.win != nil || a.quickWin != nil
	a.mu.Unlock()
	if !hasWin {
		return nil
	}
	files, err := mygo.Clipboard.ReadFiles()
	if err != nil {
		return nil
	}
	return files
}

func (a *appModel) handleEditorPaste(text string) bool {
	return a.handleClipboardImagePaste(false)
}

func (a *appModel) handleQuickPaste(text string) bool {
	return a.handleClipboardImagePaste(true)
}

// handleClipboardImagePaste intercepts clipboard paste when an image or copied image file is present,
// uploading it via Memos' official attachment endpoint (/api/attachments + memo attachments binding).
func (a *appModel) handleClipboardImagePaste(quick bool) bool {
	if imgBytes := a.getClipboardImageBytes(); len(imgBytes) > 0 {
		filename := fmt.Sprintf("pasted-%s.png", time.Now().Format("20060102-150405"))
		a.uploadAttachmentBytes(filename, "image/png", imgBytes, quick)
		return true
	}

	if files := a.getClipboardFiles(); len(files) > 0 {
		var imgFiles []string
		for _, f := range files {
			if isImageFilePath(f) {
				imgFiles = append(imgFiles, f)
			}
		}
		if len(imgFiles) > 0 {
			a.uploadAttachmentFilesAt(imgFiles, quick, -1)
			return true
		}
	}
	return false
}

func (a *appModel) handleArcPasteImage(data []byte) {
	if len(data) == 0 {
		return
	}
	ext := ".png"
	mimeType := "image/png"
	if len(data) >= 4 && string(data[:4]) == "GIF8" {
		ext = ".gif"
		mimeType = "image/gif"
	}
	filename := fmt.Sprintf("pasted-%s%s", time.Now().Format("20060102-150405"), ext)
	a.uploadAttachmentBytes(filename, mimeType, data, false)
}

func (a *appModel) handleArcDropFiles(paths []string, at int) {
	if len(paths) == 0 {
		return
	}
	var imgFiles []string
	for _, p := range paths {
		if isImageFilePath(p) {
			imgFiles = append(imgFiles, p)
		}
	}
	if len(imgFiles) == 0 {
		return
	}
	a.uploadAttachmentFilesAt(imgFiles, false, at)
}

func (a *appModel) uploadAttachmentBytes(filename, mimeType string, data []byte, quick bool) {
	postFn := a.post
	uploadingSig := a.editorUploading
	errSig := a.editorError
	attsSig := a.editorAttachments
	if quick {
		postFn = a.postQuick
		uploadingSig = a.quickUploading
		errSig = a.quickError
		attsSig = a.quickAttachments
	}

	postFn(func() {
		uploadingSig.Set(true)
		errSig.Set("")
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		att, err := a.client.CreateAttachmentBytes(ctx, filename, mimeType, data)
		cancel()

		var predecoded *ui.Bitmap
		if err == nil && !quick && att.IsImage() {
			if bmp, decErr := ui.DecodeBitmapScaled(data, 1600); decErr == nil {
				predecoded = bmp
			}
		}

		postFn(func() {
			uploadingSig.Set(false)
			if err != nil {
				errSig.Set(err.Error())
				return
			}
			if predecoded != nil {
				resolved := a.client.ResolveURL(attachmentURL(att))
				if resolved != "" {
					a.imgMu.Lock()
					a.imgCache[resolved] = predecoded
					delete(a.arcImgFailed, resolved)
					delete(a.arcImgPending, resolved)
					a.imgMu.Unlock()
				}
			}
			cur := slices.Clone(attsSig.Peek())
			cur = append(cur, att)
			attsSig.Set(cur)
			if !quick {
				a.insertAttachmentIntoArcEditor(att, -1)
				a.toast(a.trPeek("editor.pastedImg"))
			}
		})
	}()
}

func (a *appModel) uploadAttachmentFiles(paths []string, quick bool) {
	a.uploadAttachmentFilesAt(paths, quick, -1)
}

func (a *appModel) uploadAttachmentFilesAt(paths []string, quick bool, at int) {
	postFn := a.post
	uploadingSig := a.editorUploading
	errSig := a.editorError
	attsSig := a.editorAttachments
	if quick {
		postFn = a.postQuick
		uploadingSig = a.quickUploading
		errSig = a.quickError
		attsSig = a.quickAttachments
	}

	postFn(func() {
		uploadingSig.Set(true)
		errSig.Set("")
	})

	go func() {
		var uploaded []memos.Attachment
		var uploadErr error
		for _, p := range paths {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			att, err := a.client.CreateAttachmentFromFile(ctx, p)
			cancel()
			if err != nil {
				uploadErr = err
				break
			}
			uploaded = append(uploaded, att)
		}

		postFn(func() {
			uploadingSig.Set(false)
			if len(uploaded) > 0 {
				cur := slices.Clone(attsSig.Peek())
				cur = append(cur, uploaded...)
				attsSig.Set(cur)
				if !quick {
					a.insertAttachmentsIntoArcEditor(uploaded, at)
				}
			}
			if uploadErr != nil {
				errSig.Set(uploadErr.Error())
			}
		})
	}()
}

func attachmentURL(att memos.Attachment) string {
	if strings.TrimSpace(att.ExternalLink) != "" {
		return strings.TrimSpace(att.ExternalLink)
	}
	return fmt.Sprintf("/file/attachments/%s/%s", url.PathEscape(att.UID()), url.PathEscape(att.Filename))
}

func attachmentMarkdownLink(att memos.Attachment) string {
	u := attachmentURL(att)
	if att.IsImage() {
		return fmt.Sprintf("![%s](%s)", att.Filename, u)
	}
	return fmt.Sprintf("[%s](%s)", att.Filename, u)
}

func (a *appModel) insertAttachmentIntoArcEditor(att memos.Attachment, at int) {
	a.insertAttachmentsIntoArcEditor([]memos.Attachment{att}, at)
}

func (a *appModel) insertAttachmentsIntoArcEditor(atts []memos.Attachment, at int) {
	if len(atts) == 0 {
		return
	}
	ed := a.arcEditor
	if ed == nil {
		cur := a.editorContent.Peek()
		for _, att := range atts {
			if cur != "" && !strings.HasSuffix(cur, "\n") {
				cur += "\n"
			}
			cur += attachmentMarkdownLink(att)
		}
		a.editorContent.Set(cur)
		return
	}

	var blocks []*arcmdmodel.Block
	for _, att := range atts {
		if att.IsImage() {
			blk := arcmdmodel.NewBlock("image", att.Filename)
			blk.URL = attachmentURL(att)
			blocks = append(blocks, blk)
		} else {
			ed.ReplaceText(nil, attachmentMarkdownLink(att))
		}
	}
	if len(blocks) > 0 {
		if at >= 0 {
			ed.Engine.InsertAt(at, blocks...)
		} else {
			ed.Engine.Edit(func() {
				for _, blk := range blocks {
					ed.Engine.Insert(blk)
				}
			})
		}
		ed.RefreshResources()
	}
	ed.Focus()
	a.syncFromArcEditor(ed)
}

func (a *appModel) insertRawAtCursor(text string) {
	if ed := a.arcEditor; ed != nil {
		ed.ReplaceText(nil, text)
		ed.Focus()
		a.syncFromArcEditor(ed)
		return
	}
	a.editorContent.Set(a.editorContent.Peek() + text)
}

func (a *appModel) arcLoadImage(rawURL string) arcmdeditor.ImageResource {
	resolved := a.client.ResolveURL(rawURL)
	if resolved == "" {
		return arcmdeditor.ImageResource{Problem: arcmdeditor.ImageInvalid}
	}

	a.imgMu.Lock()
	if bmp, ok := a.imgCache[resolved]; ok && bmp != nil {
		a.imgMu.Unlock()
		w, h := bmp.Size()
		return arcmdeditor.ImageResource{
			Bitmap: bmp,
			Width:  w,
			Height: h,
		}
	}
	if a.arcImgFailed[resolved] {
		a.imgMu.Unlock()
		return arcmdeditor.ImageResource{Problem: arcmdeditor.ImageUnreadable}
	}
	alreadyPending := a.arcImgPending[resolved]
	if !alreadyPending {
		a.arcImgPending[resolved] = true
	}
	a.imgMu.Unlock()

	if !alreadyPending {
		urlCopy := rawURL
		resolvedCopy := resolved
		go func() {
			_, err := a.loadImageBitmap(urlCopy)
			a.imgMu.Lock()
			delete(a.arcImgPending, resolvedCopy)
			if err != nil {
				a.arcImgFailed[resolvedCopy] = true
			}
			a.imgMu.Unlock()

			a.post(func() {
				if ed := a.arcEditor; ed != nil {
					ed.RefreshResources()
				}
			})
		}()
	}
	return arcmdeditor.ImageResource{Loading: true}
}

func (a *appModel) removeEditorAttachment(attName string) {
	cur := a.editorAttachments.Peek()
	next := make([]memos.Attachment, 0, len(cur))
	for _, item := range cur {
		if item.Name != attName {
			next = append(next, item)
		}
	}
	a.editorAttachments.Set(next)
}

// saveEditorMemo persists changes.
// - closeAfter == false (Cmd/Ctrl+S): saves in place and STAYS in the editor!
// - closeAfter == true (Publish/Done button or Cmd/Ctrl+Enter): saves and returns to the previous view.
func (a *appModel) saveEditorMemo(closeAfter bool) {
	if a.editorSaving.Peek() {
		return
	}
	content := strings.TrimSpace(a.currentEditorMarkdown())
	atts := slices.Clone(a.editorAttachments.Peek())
	if content == "" && len(atts) == 0 {
		a.editorError.Set(a.trPeek("editor.emptyErr"))
		return
	}

	memoName := a.editorMemoName.Peek()
	vis := a.editorVisibility.Peek()
	pinned := a.editorPinned.Peek()
	chosenDate := strings.TrimSpace(a.editorDate.Peek())
	chosenTime := strings.TrimSpace(a.editorTime.Peek())
	origDate := strings.TrimSpace(a.editorOrigDate.Peek())
	origTimeStr := strings.TrimSpace(a.editorOrigTimeStr.Peek())
	timeTouched := a.editorTimeTouched
	origTime := a.editorOrigTime

	a.editorSaving.Set(true)
	a.editorError.Set("")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		var err error
		savedName := memoName
		savedTime := origTime
		if memoName == "" {
			payload := memos.Memo{
				Content:    content,
				Visibility: vis,
				State:      "NORMAL",
			}
			today := time.Now().Format("2006-01-02")
			if (chosenDate != "" && chosenDate != today) || timeTouched {
				if ts, ok := combineDateAndTime(chosenDate, chosenTime, time.Now()); ok {
					payload.CreateTime = ts.UTC().Format(time.RFC3339)
					savedTime = ts
				}
			}
			var created memos.Memo
			created, err = a.client.CreateMemo(ctx, payload)
			if err == nil {
				savedName = created.Name
				if !created.CreatedAt().IsZero() {
					savedTime = created.CreatedAt()
				}
				if len(atts) > 0 {
					err = a.client.SetMemoAttachments(ctx, created.Name, atts)
				}
				if err == nil && pinned {
					_, err = a.client.UpdateMemo(ctx, memos.Memo{
						Name:   created.Name,
						Pinned: true,
					}, []string{"pinned"})
				}
			}
		} else {
			payload := memos.Memo{
				Name:       memoName,
				Content:    content,
				Visibility: vis,
				Pinned:     pinned,
			}
			mask := []string{"content", "visibility", "pinned"}
			if (chosenDate != "" && chosenDate != origDate) || (chosenTime != "" && chosenTime != origTimeStr) {
				ref := origTime
				if ref.IsZero() {
					ref = time.Now()
				}
				if ts, ok := combineDateAndTime(chosenDate, chosenTime, ref); ok {
					payload.CreateTime = ts.UTC().Format(time.RFC3339)
					mask = append(mask, "create_time")
					savedTime = ts
				}
			}
			_, err = a.client.UpdateMemo(ctx, payload, mask)
			if err == nil {
				err = a.client.SetMemoAttachments(ctx, memoName, atts)
			}
		}

		a.post(func() {
			a.editorSaving.Set(false)
			if err != nil {
				a.editorError.Set(err.Error())
				return
			}
			// Bind created memo name & date/time so subsequent Cmd/Ctrl+S saves update the SAME memo cleanly!
			if savedName != "" {
				a.editorMemoName.Set(savedName)
			}
			if chosenDate != "" {
				a.editorOrigDate.Set(chosenDate)
			}
			if normHM, ok := ai.NormalizeTime(chosenTime); ok {
				a.editorOrigTimeStr.Set(normHM)
				a.editorTime.Set(normHM)
			}
			a.editorTimeTouched = false
			if !savedTime.IsZero() {
				a.editorOrigTime = savedTime
			}
			a.refreshAll()
			if savedName != "" {
				a.cloudSyncMemoAsync(savedName)
			}
			if closeAfter {
				a.closeEditor()
				if memoName == "" {
					a.toast(a.trPeek("editor.published"))
				} else {
					a.toast(a.trPeek("editor.saved"))
				}
			} else {
				a.editorSavedMsg.Set(a.trfPeek("editor.savedAt", time.Now().Format("15:04")))
				a.toast(a.trPeek("editor.saved"))
			}
		})
	}()
}

func (a *appModel) arcEditorOptions(c *ui.Context, ed *arcmdeditor.Editor, width float32) arcmdeditor.Options {
	dark := false
	if c != nil && c.Theme() != nil {
		dark = c.Theme().Dark
	}
	th, page := arcEditorTheme(a.accentID.Get(), dark)
	if width <= 0 {
		width = 760
	}
	return arcmdeditor.Options{
		Placeholder:        a.tr("editor.bodyPH"),
		OnDocumentChange:   func() { a.syncFromArcEditor(ed) },
		FontSize:           15,
		LineHeight:         1.65,
		Column:             780,
		Width:              width,
		Theme:              th,
		Page:               page,
		HideHeader:         true,
		HideFrontmatter:    true,
		CompactMargins:     true,
		HideReadOnlyNotice: true,
		Attach:             func() { a.pickAndUploadImages() },
		PasteImage:         func(png []byte) { a.handleArcPasteImage(png) },
		DropFiles:          func(paths []string, at int) { a.handleArcDropFiles(paths, at) },
		LoadImage:          a.arcLoadImage,
		OpenLink: func(u string) {
			u = strings.TrimSpace(u)
			if u == "" {
				return
			}
			if strings.HasPrefix(u, "/") {
				u = a.client.ResolveURL(u)
			}
			a.openURL(u)
		},
		Reserved: []arcmdeditor.Combo{
			{Mods: ui.Cmd, Key: ui.KeyS},
			{Mods: ui.Cmd, Key: ui.KeyEnter},
		},
		Bindings: map[string]arcmdeditor.Combo{
			"newline": {},
		},
	}
}

func (a *appModel) editorPageView(headerPad, buttonsLeft, shown func() float32) {
	c := ui.Current()
	winSize := c.Size()

	// Cmd/Ctrl+S ONLY saves without closing the editor!
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if a.editorOpen.Peek() {
			a.saveEditorMemo(false)
		}
	})
	// Cmd+Enter (macOS) / Ctrl+Enter (Windows) publishes & closes the editor.
	ui.Shortcut(ui.Cmd, ui.KeyEnter, func() {
		if a.editorOpen.Peek() {
			a.saveEditorMemo(true)
		}
	})

	ui.Column().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Background(colCard),
	).Children(func() {
		// 1. Minimal 48px Editor Header: Back | spacer | saved hint | date | todo/done | visibility | pin | Publish/Done.
		ui.Row().DragWindow().Style(
			s.Width(s.Fill),
			s.Height(headerH),
			s.Shrink(0),
			s.Align(s.Center),
			s.Gap(8),
			s.Position(s.Relative),
			s.Dynamic(func() s.Attr {
				right := float32(14)
				if runtime.GOOS != "darwin" {
					right = 8
				}
				return s.Padding(0, right, 0, headerPad())
			}),
		).Children(func() {
			ui.Show(func() bool { return shown() < 0.5 }, func() {
				ui.Row().Style(
					s.Position(s.Absolute),
					s.Top(0),
					s.Bottom(0),
					s.Align(s.Center),
					s.Left(func() s.Length { return s.Offset(buttonsLeft()) }),
					s.Opacity(func() float32 { return max(0, 1-2*shown()) }),
				).Children(func() {
					iconButton(icSidebar, 15, a.trFn("nav.showSidebar"), stIconBtn, a.toggleSidebar)
				})
			})

			ui.ButtonBase().Style(stFlatBtn, s.Padding(0, 10, 0, 7)).
				Label(a.trFn("editor.back")).
				OnClick(a.closeEditor).
				Children(func() {
					ui.Icon(icArrowLeft).Style(s.Size(14, 14), s.TextColor(colTextMuted))
					ui.Text(a.trFn("editor.back"))
				})

			ui.Spacer()

			// Subtle saved timestamp feedback after Cmd/Ctrl+S.
			ui.Show(func() bool { return a.editorSavedMsg.Get() != "" }, func() {
				ui.Text(a.editorSavedMsg).Style(s.FontSize(12), s.TextColor(colTextFaint), s.MarginRight(4))
			})

			// Top-right Date Picker button + calendar popover (defaults to selected calendar day or today).
			a.editorDatePickerView()

			// Top-right mutually exclusive Todo / Done status tag toggles (both OFF by default for new notes).
			editorIsTodo := ui.NewMemo(func() bool {
				t := memos.SanitizeTag(a.todoTag.Get())
				if t == "" {
					t = "todo"
				}
				return slices.Contains(memos.ExtractTags(a.editorContent.Get()), t)
			})
			editorIsDone := ui.NewMemo(func() bool {
				t := memos.SanitizeTag(a.doneTag.Get())
				if t == "" {
					t = "done"
				}
				return slices.Contains(memos.ExtractTags(a.editorContent.Get()), t)
			})

			ui.ButtonBase().Style(
				stIconBtn,
				s.Dynamic(func() s.Attr {
					if editorIsTodo.Get() {
						return s.Of(s.Background(colStatusTodoBG), s.TextColor(colStatusTodo))
					}
					return s.Of(s.Background(colTransparent), s.Hover(s.Background(colStatusTodoBG), s.TextColor(colStatusTodo)))
				}),
			).
				Label(a.trFn("memo.todo")).
				Tooltip(a.trFn("memo.todo")).
				OnClick(func() { a.toggleEditorStatus("todo") }).
				Children(func() { ui.Icon(icTodoCircle).Style(s.Size(15, 15)) })

			ui.ButtonBase().Style(
				stIconBtn,
				s.Dynamic(func() s.Attr {
					if editorIsDone.Get() {
						return s.Of(s.Background(colStatusDoneBG), s.TextColor(colStatusDone))
					}
					return s.Of(s.Background(colTransparent), s.Hover(s.Background(colStatusDoneBG), s.TextColor(colStatusDone)))
				}),
			).
				Label(a.trFn("memo.done")).
				Tooltip(a.trFn("memo.done")).
				OnClick(func() { a.toggleEditorStatus("done") }).
				Children(func() { ui.Icon(icCheckCircle).Style(s.Size(15, 15)) })

			// Visibility icon popover.
			visMenuOpen := ui.NewSignal(false)
			ui.ButtonBase().Style(stIconBtn).
				Label(a.trFn("editor.visPrivate")).
				Tooltip(func() string {
					switch a.editorVisibility.Get() {
					case "PUBLIC":
						return a.tr("editor.visPublic")
					case "PROTECTED":
						return a.tr("editor.visProtect")
					default:
						return a.tr("editor.visPrivate")
					}
				}).
				PopoverMenuButton(func(m *ui.Menu) {
					cur := a.editorVisibility.Peek()
					for _, opt := range []struct{ val, key string }{
						{"PRIVATE", "editor.visPrivate"},
						{"PROTECTED", "editor.visProtect"},
						{"PUBLIC", "editor.visPublic"},
					} {
						v := opt.val
						m.Item(a.trPeek(opt.key)).Checked(cur == v).OnClick(func() {
							a.editorVisibility.Set(v)
						})
					}
				}, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.End, Offset: 4},
					Open:      visMenuOpen,
				}).
				Children(func() {
					ui.Dynamic(func() {
						switch a.editorVisibility.Get() {
						case "PUBLIC":
							ui.Icon(icGlobe).Style(s.Size(15, 15))
						case "PROTECTED":
							ui.Icon(icUsers).Style(s.Size(15, 15))
						default:
							ui.Icon(icLock).Style(s.Size(15, 15))
						}
					})
				})

			// Pin toggle icon.
			ui.ButtonBase().Style(
				stIconBtn,
				s.Dynamic(func() s.Attr {
					if a.editorPinned.Get() {
						return s.Of(s.Background(a.accentSoft()), s.TextColor(a.accentColor()))
					}
					return s.Background(colTransparent)
				}),
			).
				Label(a.trFn("memo.pin")).
				Tooltip(a.trFn("memo.pin")).
				OnClick(func() { a.editorPinned.Set(!a.editorPinned.Peek()) }).
				Children(func() { ui.Icon(icPin).Style(s.Size(14, 14)) })

			// Primary Save & Close button (Publish / Done) with compact shortcut icon hint on the right.
			ui.ButtonBase().Style(a.primaryBtnStyle(), s.Padding(0, 10, 0, 12), s.Gap(6)).
				Disabled(a.editorSaving).
				Label(a.trFn("editor.publish")).
				Tooltip(publishShortcutTooltip()).
				OnClick(func() { a.saveEditorMemo(true) }).
				Children(func() {
					ui.Show(a.editorSaving, func() { a.pixelSpinnerOnPrimary(3) })
					ui.Text(func() string {
						if a.editorSaving.Get() {
							return a.tr("editor.saving")
						}
						if a.editorMemoName.Get() == "" {
							return a.tr("editor.publish")
						}
						return a.tr("editor.done")
					})
					ui.Show(func() bool { return !a.editorSaving.Get() }, func() {
						a.publishShortcutIcons()
					})
				})

			if runtime.GOOS != "darwin" {
				a.windowControlButtons()
			}
		})

		// 2. Clean slim utility bar: Image upload + Emoji insert on left, inline #tags on right.
		// (All Markdown formatting, math, tables, callouts, and slash commands are handled natively by ArcMD.)
		ui.Row().Style(
			s.Width(s.Fill),
			s.Shrink(0),
			s.Padding(2, 20, 9, 20),
			s.Align(s.Center),
			s.Wrap(true),
			s.Gap(6),
		).Children(func() {
			// Upload & insert image button.
			ui.ButtonBase().Style(
				s.Height(24),
				s.Padding(0, 8, 0, 6),
				s.Radius(6),
				s.Align(s.Center),
				s.Gap(4),
				s.TextColor(colTextMuted),
				s.FontSize(12),
				s.FontWeight(s.Medium),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(colFlatFace), s.TextColor(colText)),
			).
				Disabled(a.editorUploading).
				Label(a.trFn("editor.image")).
				OnClick(a.pickAndUploadImages).
				Children(func() {
					ui.Show(
						a.editorUploading,
						func() { a.pixelSpinner(2.5) },
						func() { ui.Icon(icImage).Style(s.Size(13.5, 13.5)) },
					)
					ui.Text(func() string {
						if a.editorUploading.Get() {
							return a.tr("editor.uploading")
						}
						return a.tr("editor.image")
					})
				})

			// Emoji insert popover button.
			edEmojiOpen := ui.NewSignal(false)
			edEmojiAnchor := ui.ButtonBase().Style(stIconBtnSm).
				Label(a.trFn("memo.react")).
				Tooltip(a.trFn("memo.react")).
				OnClick(func() { edEmojiOpen.Set(!edEmojiOpen.Peek()) }).
				Children(func() { ui.Icon(icSmilePlus).Style(s.Size(14, 14)) })
			ui.PopoverBase(edEmojiAnchor, edEmojiOpen, func(panel ui.Element) {
				panel.Style(
					s.Padding(8),
					s.Radius(10),
					s.Background(colCard),
					s.BorderWidth(1),
					s.BorderColor(colBorder),
					s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: colModalShadow}),
				)
				ui.Column().Style(s.Gap(4)).Children(func() {
					for row := 0; row < 4; row++ {
						rIdx := row
						ui.Row().Style(s.Gap(4)).Children(func() {
							for col := 0; col < 4; col++ {
								em := quickReactionEmojis[rIdx*4+col]
								ui.ButtonBase().Style(
									s.Size(30, 30),
									s.Radius(7),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(colFlatFace)),
									s.Pressed(s.Background(colFlatPressed)),
								).Label(em).OnClick(func() {
									edEmojiOpen.Set(false)
									a.insertRawAtCursor(em)
								}).Children(func() {
									ui.Text(em).Style(s.FontSize(15))
								})
							}
						})
					}
				})
			}, ui.Placement{Align: s.Start, Offset: 4})

			ui.Spacer()

			// Inline custom tag chips + quick input.
			ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(5)).Children(func() {
				ui.Dynamic(func() {
					tags := memos.ExtractTags(a.editorContent.Get())
					for _, t := range tags {
						tagName := t
						ui.Row().Style(
							s.Height(22),
							s.Padding(0, 4, 0, 8),
							s.Radius(11),
							s.Background(colFlatFace),
							s.Align(s.Center),
							s.Gap(3),
						).Children(func() {
							ui.Text("#" + tagName).Style(s.FontSize(11.5), s.TextColor(colTextMuted))
							ui.ButtonBase().Style(
								s.Size(15, 15),
								s.Radius(8),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.TextColor(colTextFaint),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(colFlatHover), s.TextColor(colText)),
							).Label("remove").OnClick(func() {
								a.removeEditorTag(tagName)
							}).Children(func() {
								ui.Icon(icClose).Style(s.Size(9.5, 9.5))
							})
						})
					}
				})

				ui.Box().Style(
					s.Height(24),
					s.Width(96),
					s.Padding(0, 8),
					s.Radius(12),
					s.BorderWidth(1),
					s.BorderColor(colBorder),
					s.Align(s.Center),
				).Children(func() {
					in := ui.TextInputBase(a.editorTagInput).
						Placeholder(a.trFn("editor.tagPH")).
						OnSubmit(func() { a.addEditorTag(a.editorTagInput.Peek()) })
					in.Style(
						s.Width(s.Fill),
						s.Height(22),
						s.Padding(0),
						s.Background(colTransparent),
						s.BorderWidth(0),
						s.FontSize(11.5),
						s.TextColor(colText),
					)
				})
			})
		})

		ui.Show(func() bool { return a.editorError.Get() != "" }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 20, 8, 20)).Children(func() {
				errorBanner(a.editorError)
			})
		})

		// 3. Single-Pane ArcMD Native WYSIWYG Markdown Editor Body (replaces split preview).
		bodyHost := ui.Column().Style(
			s.Grow(1),
			s.MinHeight(0),
			s.MinWidth(0),
			s.Width(s.Fill),
			s.Background(colCard),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(colBorder),
			s.Overflow(s.Clip),
		)
		bodySize := bodyHost.Size()
		bodyHost.Children(func() {
			ui.Dynamic(func() {
				_ = a.editorDocGen.Get()
				ed := a.arcEditor
				if ed == nil {
					ed = arcmdeditor.New(a.editorContent.Peek())
					a.arcEditor = ed
					a.arcEditorSyncedVer = ed.Version()
				}

				computeWidth := func() float32 {
					if w := bodySize.Get().Width; w > 0 {
						return w
					}
					w := winSize.Get().Width
					if !a.sidebarHidden.Get() {
						w -= a.sidebarWidth.Get()
					}
					if w < 320 {
						w = 760
					}
					return w
				}

				initialOpts := ui.Untrack(func() arcmdeditor.Options {
					return a.arcEditorOptions(c, ed, computeWidth())
				})
				arcmdeditor.View(ed, initialOpts)

				// Reactively keep ArcMD's theme, accent, language, and width in sync without remounting!
				ui.Effect(func() {
					_ = a.accentID.Get()
					_ = a.themeMode.Get()
					_ = a.language.Get()
					w := computeWidth()
					opts := a.arcEditorOptions(c, ed, w)
					ed.SetOptions(opts)
				})
			})
		})

		// 4. Bottom attachments strip (shown only when attachments exist).
		ui.Show(func() bool { return len(a.editorAttachments.Get()) > 0 }, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Shrink(0),
				s.Padding(8, 20),
				s.Gap(8),
				s.Wrap(true),
				s.Align(s.Center),
				s.Background(colBackground),
				s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(colBorder),
			).Children(func() {
				ui.Text(a.trFn("editor.attached")).Style(s.FontSize(11.5), s.TextColor(colTextFaint), s.Shrink(0))
				ui.For(a.editorAttachments, func(att memos.Attachment) string { return att.Name }, func(att memos.Attachment) {
					ui.Row().Style(
						s.Height(26),
						s.Padding(0, 5, 0, 8),
						s.Radius(6),
						s.Background(colCard),
						s.BorderWidth(1),
						s.BorderColor(colBorder),
						s.Align(s.Center),
						s.Gap(6),
					).Children(func() {
						if att.IsImage() {
							ui.Icon(icImage).Style(s.Size(12.5, 12.5), s.TextColor(a.accentColor))
						} else {
							ui.Icon(icPaperclip).Style(s.Size(12.5, 12.5), s.TextColor(colTextMuted))
						}
						ui.Text(att.Filename).Style(s.FontSize(11.5), s.TextColor(colText), s.SingleLine(true))
						ui.ButtonBase().Style(
							s.Padding(1, 5),
							s.Radius(4),
							s.Background(colFlatFace),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(colFlatHover)),
						).Label(a.trFn("editor.insert")).OnClick(func() {
							a.insertAttachmentIntoArcEditor(att, -1)
						}).Children(func() {
							ui.Text(a.trFn("editor.insert")).Style(s.FontSize(10.5), s.TextColor(colTextMuted))
						})
						iconButton(icClose, 11, a.trFn("common.close"), stIconBtnSm, func() {
							a.removeEditorAttachment(att.Name)
						})
					})
				})
			})
		})
	})
}

func combineDateAndTime(dateStr, timeStr string, fallback time.Time) (time.Time, bool) {
	dateStr = strings.TrimSpace(dateStr)
	if dateStr == "" {
		dateStr = fallback.Format("2006-01-02")
	}
	d, err := time.ParseInLocation("2006-01-02", dateStr, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	hh, mm := fallback.Hour(), fallback.Minute()
	if norm, ok := ai.NormalizeTime(timeStr); ok {
		if parsedT, tErr := time.Parse("15:04", norm); tErr == nil {
			hh, mm = parsedT.Hour(), parsedT.Minute()
		}
	}
	return time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, time.Local), true
}

func (a *appModel) editorDatePickerView() {
	a.datePickerView(
		a.editorDate,
		a.editorTime,
		func(pickedDate string) {
			if a.editorMemoName.Peek() == "" && !a.editorTimeTouched && pickedDate != time.Now().Format("2006-01-02") {
				a.editorTime.Set(ai.DefaultTaskTime)
			}
		},
		func() { a.editorTimeTouched = true },
		false,
		s.End,
	)
}

func (a *appModel) datePickerView(
	dateSig *ui.Signal[string],
	timeSig *ui.Signal[string],
	onDatePicked func(string),
	onTimeChanged func(),
	compact bool,
	align s.Alignment,
) {
	pickerOpen := ui.NewSignal(false)
	now := time.Now()
	pickerYear := ui.NewSignal(now.Year())
	pickerMonth := ui.NewSignal(int(now.Month()))
	timeInput := ui.NewSignal(timeSig.Peek())

	syncPickerState := func() {
		if d, err := time.ParseInLocation("2006-01-02", dateSig.Peek(), time.Local); err == nil {
			pickerYear.Set(d.Year())
			pickerMonth.Set(int(d.Month()))
		} else {
			t := time.Now()
			pickerYear.Set(t.Year())
			pickerMonth.Set(int(t.Month()))
		}
		curT := strings.TrimSpace(timeSig.Peek())
		if curT == "" {
			curT = ai.DefaultTaskTime
		}
		timeInput.Set(curT)
	}

	commitTimeInput := func() {
		if norm, ok := ai.NormalizeTime(timeInput.Peek()); ok {
			timeInput.Set(norm)
			if timeSig.Peek() != norm {
				timeSig.Set(norm)
				if onTimeChanged != nil {
					onTimeChanged()
				}
			}
		} else {
			timeInput.Set(timeSig.Peek())
		}
	}

	btnH := float32(28)
	fontSz := float32(11.5)
	if compact {
		btnH = 24
		fontSz = 11
	}

	anchor := ui.ButtonBase().Style(
		s.Height(s.Px(btnH)),
		s.Padding(0, 8, 0, 7),
		s.Radius(6),
		s.Align(s.Center),
		s.Gap(5),
		s.Cursor(s.CursorPointer),
		s.TextColor(colTextMuted),
		s.Dynamic(func() s.Attr {
			if pickerOpen.Get() {
				return s.Of(s.Background(colFlatHover), s.TextColor(colText))
			}
			return s.Of(s.Background(colFlatFace), s.Hover(s.Background(colFlatHover), s.TextColor(colText)))
		}),
	).
		Label(a.trFn("editor.changeDate")).
		Tooltip(a.trFn("editor.changeDate")).
		OnClick(func() {
			next := !pickerOpen.Peek()
			if next {
				syncPickerState()
			} else {
				commitTimeInput()
			}
			pickerOpen.Set(next)
		}).
		Children(func() {
			ui.Icon(icCalendar).Style(s.Size(12.5, 12.5))
			ui.Text(func() string {
				d := strings.TrimSpace(dateSig.Get())
				if d == "" {
					d = time.Now().Format("2006-01-02")
				}
				tm := strings.TrimSpace(timeSig.Get())
				if tm == "" {
					return d
				}
				return d + " " + tm
			}).Style(s.Font(colMonoFont), s.FontSize(fontSz), s.SingleLine(true))
		})

	panelW := float32(252)
	panelPad := float32(12)
	cellH := float32(28)
	if compact {
		panelW = 236
		panelPad = 10
		cellH = 24
	}

	ui.PopoverBase(anchor, pickerOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(s.Px(panelW)),
			s.Padding(panelPad),
			s.Radius(12),
			s.Background(colCard),
			s.BorderWidth(1),
			s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: colModalShadow}),
			s.Gap(6),
		)

		// Header: YYYY 年 M 月 + Today + < >
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2)).Children(func() {
			ui.Text(func() string {
				return a.trf("cal.monthFmt", pickerYear.Get(), pickerMonth.Get())
			}).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(colText))

			ui.Spacer()

			ui.ButtonBase().Style(
				s.Height(22),
				s.Padding(0, 6),
				s.Radius(5),
				s.Align(s.Center),
				s.TextColor(colTextMuted),
				s.FontSize(11.5),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(colFlatFace), s.TextColor(colText)),
				stCalFade,
			).Label(a.trFn("cal.today")).OnClick(func() {
				t := time.Now()
				pickerYear.Set(t.Year())
				pickerMonth.Set(int(t.Month()))
				todayKey := t.Format("2006-01-02")
				nowHM := t.Format("15:04")
				dateSig.Set(todayKey)
				timeSig.Set(nowHM)
				timeInput.Set(nowHM)
				if onTimeChanged != nil {
					onTimeChanged()
				}
				pickerOpen.Set(false)
			}).Children(func() {
				ui.Text(a.trFn("cal.today"))
			})

			iconButton(icChevLeft, 13, a.trFn("cal.prevMonth"), stIconBtnSm, func() {
				next := time.Date(pickerYear.Peek(), time.Month(pickerMonth.Peek()-1), 1, 0, 0, 0, 0, time.Local)
				pickerYear.Set(next.Year())
				pickerMonth.Set(int(next.Month()))
			})
			iconButton(icChevRight, 13, a.trFn("cal.nextMonth"), stIconBtnSm, func() {
				next := time.Date(pickerYear.Peek(), time.Month(pickerMonth.Peek()+1), 1, 0, 0, 0, 0, time.Local)
				pickerYear.Set(next.Year())
				pickerMonth.Set(int(next.Month()))
			})
		})

		// Weekday labels
		ui.Dynamic(func() {
			wds := a.weekdayLabels()
			ui.Row().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for _, wd := range wds {
					w := wd
					ui.Box().Style(s.Grow(1), s.Basis(0), s.Height(18), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(w).Style(s.FontSize(11), s.TextColor(colTextFaint))
					})
				}
			})
		})

		// Day grid
		ui.Dynamic(func() {
			cells, rows := buildCalendarGrid(pickerYear.Get(), pickerMonth.Get())
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for r := 0; r < rows; r++ {
					rowIdx := r
					ui.Row().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						for c := 0; c < 7; c++ {
							cell := cells[rowIdx*7+c]
							selected := ui.NewMemo(func() bool { return dateSig.Get() == cell.Key })
							ui.ButtonBase().Style(
								s.Grow(1),
								s.Basis(0),
								s.Height(s.Px(cellH)),
								s.Radius(6),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Cursor(s.CursorPointer),
								s.BorderWidth(1),
								stCalFade,
								s.Dynamic(func() s.Attr {
									if selected.Get() {
										return s.Of(
											s.Background(a.accentColor()),
											s.BorderColor(a.accentColor()),
											s.TextColor(a.accentFG()),
										)
									}
									border := colTransparent
									if cell.IsToday {
										border = colBorderHover
									}
									txt := colText
									if !cell.InMonth {
										txt = colTextFaint
									}
									return s.Of(
										s.Background(colTransparent),
										s.BorderColor(border),
										s.TextColor(txt),
										s.Hover(s.Background(colFlatFace)),
									)
								}),
							).Label(cell.Key).OnClick(func() {
								dateSig.Set(cell.Key)
								if onDatePicked != nil {
									onDatePicked(cell.Key)
								}
								timeInput.Set(timeSig.Peek())
							}).Children(func() {
								ui.Text(fmt.Sprintf("%d", cell.Day)).Style(
									s.FontSize(12),
									s.Dynamic(func() s.Attr {
										if selected.Get() || cell.IsToday {
											return s.FontWeight(s.Semibold)
										}
										return s.FontWeight(s.Regular)
									}),
								)
							})
						}
					})
				}
			})
		})

		// Specific Time row (editable HH:mm + quick presets + Done)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(6, 0, 0, 0),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(colBorder),
			s.Gap(5),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(a.trFn("editor.time")).Style(s.FontSize(11.5), s.TextColor(colTextMuted), s.Shrink(0))
				ui.Box().Style(
					s.Width(64),
					s.Height(24),
					s.Padding(0, 7),
					s.Radius(6),
					s.Background(colFlatFace),
					s.BorderWidth(1),
					s.BorderColor(colBorder),
					s.Align(s.Center),
				).Children(func() {
					in := ui.TextInputBase(timeInput).
						Placeholder("17:30").
						OnSubmit(func() {
							commitTimeInput()
							pickerOpen.Set(false)
						})
					in.Style(
						s.Width(s.Fill),
						s.Height(22),
						s.Padding(0),
						s.Background(colTransparent),
						s.BorderWidth(0),
						s.Font(colMonoFont),
						s.FontSize(11.5),
						s.TextColor(colText),
					).OnFocus(func(focused bool) {
						if !focused {
							commitTimeInput()
						}
					})
				})
				ui.Spacer()
				ui.ButtonBase().Style(
					a.primaryBtnStyle(),
					s.Height(24),
					s.Padding(0, 10),
					s.Radius(6),
					s.FontSize(11.5),
				).Label(a.trFn("editor.done")).OnClick(func() {
					commitTimeInput()
					pickerOpen.Set(false)
				}).Children(func() {
					ui.Text(a.trFn("editor.done"))
				})
			})

			// Quick time presets (09:00 / 12:00 / 17:30 / 20:00)
			ui.Row().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for _, preset := range []string{"09:00", "12:00", "17:30", "20:00"} {
					pt := preset
					ui.ButtonBase().Style(
						s.Grow(1),
						s.Basis(0),
						s.Height(21),
						s.Radius(5),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.Dynamic(func() s.Attr {
							if timeSig.Get() == pt {
								return s.Of(s.Background(a.accentSoft()), s.TextColor(a.accentColor()))
							}
							return s.Of(s.Background(colFlatFace), s.TextColor(colTextMuted), s.Hover(s.Background(colFlatHover), s.TextColor(colText)))
						}),
					).Label(pt).OnClick(func() {
						timeSig.Set(pt)
						timeInput.Set(pt)
						if onTimeChanged != nil {
							onTimeChanged()
						}
					}).Children(func() {
						ui.Text(pt).Style(s.Font(colMonoFont), s.FontSize(10.5))
					})
				}
			})
		})
	}, ui.Placement{Align: align, Offset: 4})
}

func publishShortcutTooltip() string {
	if runtime.GOOS == "darwin" {
		return "⌘↵"
	}
	return "Ctrl+Enter"
}

// publishShortcutIcons renders compact modifier+return vector icons on the right of the Publish button.
func (a *appModel) publishShortcutIcons() {
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Opacity(0.76), s.Shrink(0)).Children(func() {
		if runtime.GOOS == "darwin" {
			ui.Icon(icKeyCmd).Style(s.Size(11, 11), s.TextColor(a.accentFG))
		} else {
			ui.Icon(icKeyCtrl).Style(s.Size(10.5, 10.5), s.TextColor(a.accentFG))
		}
		ui.Icon(icKeyReturn).Style(s.Size(11, 11), s.TextColor(a.accentFG))
	})
}
