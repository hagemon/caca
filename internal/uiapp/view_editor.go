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
	"github.com/egoist/mygo/ui/markdown"

	"caca/internal/memos"
)

func (a *appModel) openNewMemoEditor(dateHint string) {
	dateHint = strings.TrimSpace(dateHint)
	if dateHint == "" {
		dateHint = time.Now().Format("2006-01-02")
	}
	a.editorMemoName.Set("")
	a.editorContent.Set("")
	a.editorVisibility.Set("PRIVATE")
	a.editorPinned.Set(false)
	a.editorDate.Set(dateHint)
	a.editorOrigDate.Set("")
	a.editorOrigTime = time.Time{}
	a.editorAttachments.Set([]memos.Attachment{})
	a.editorTagInput.Set("")
	a.editorError.Set("")
	a.editorSavedMsg.Set("")
	a.editorSaving.Set(false)
	a.editorUploading.Set(false)
	if a.activeNav.Peek() == navTag {
		if t := strings.TrimSpace(a.activeTag.Peek()); t != "" {
			a.editorContent.Set("#" + t + " ")
		}
	}
	a.editorOpen.Set(true)
}

func (a *appModel) openEditMemoEditor(m memos.Memo) {
	origTime := m.CreatedAt()
	if origTime.IsZero() {
		origTime = time.Now()
	}
	origDate := origTime.Format("2006-01-02")
	a.editorMemoName.Set(m.Name)
	a.editorContent.Set(m.Content)
	vis := m.Visibility
	if vis == "" {
		vis = "PRIVATE"
	}
	a.editorVisibility.Set(vis)
	a.editorPinned.Set(m.Pinned)
	a.editorDate.Set(origDate)
	a.editorOrigDate.Set(origDate)
	a.editorOrigTime = origTime
	a.editorAttachments.Set(slices.Clone(m.Attachments))
	a.editorTagInput.Set("")
	a.editorError.Set("")
	a.editorSavedMsg.Set("")
	a.editorSaving.Set(false)
	a.editorUploading.Set(false)
	// NOTE: calExpanded is intentionally preserved so returning from editor keeps expanded full-calendar state!
	a.editorOpen.Set(true)
}

func (a *appModel) closeEditor() {
	a.editorOpen.Set(false)
	a.editorError.Set("")
	a.editorSavedMsg.Set("")
}

func (a *appModel) insertMarkdownSnippet(prefix, suffix, placeholder string) {
	el := a.editorAreaRef
	if el != nil && el.Valid() {
		start, end := el.TextSelection()
		cur := a.editorContent.Peek()
		runes := []rune(cur)
		if start < 0 {
			start = len(runes)
		}
		if end < start {
			end = start
		}
		if end > len(runes) {
			end = len(runes)
		}
		selected := string(runes[start:end])
		inner := selected
		if inner == "" {
			inner = placeholder
		}
		ins := prefix + inner + suffix
		el.ReplaceText(start, end, ins)
		cursorStart := start + len([]rune(prefix))
		cursorEnd := cursorStart + len([]rune(inner))
		el.SetTextSelection(cursorStart, cursorEnd)
		el.Focus()
		return
	}
	cur := a.editorContent.Peek()
	if cur != "" && !strings.HasSuffix(cur, "\n") {
		cur += "\n"
	}
	a.editorContent.Set(cur + prefix + placeholder + suffix)
}

func (a *appModel) addEditorTag(raw string) {
	tag := memos.SanitizeTag(raw)
	if tag == "" {
		return
	}
	a.editorContent.Set(memos.AppendTag(a.editorContent.Peek(), tag))
	a.editorTagInput.Set("")
}

func (a *appModel) removeEditorTag(tag string) {
	a.editorContent.Set(memos.RemoveTag(a.editorContent.Peek(), tag))
}

func (a *appModel) toggleEditorStatus(target string) {
	todoT, doneT := a.normalizedStatusTags()
	cur := a.editorContent.Peek()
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
	a.editorContent.Set(cur)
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
		a.uploadAttachmentFiles(paths, false)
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
			a.uploadAttachmentFiles(imgFiles, quick)
			return true
		}
	}
	return false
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

		postFn(func() {
			uploadingSig.Set(false)
			if err != nil {
				errSig.Set(err.Error())
				return
			}
			cur := slices.Clone(attsSig.Peek())
			cur = append(cur, att)
			attsSig.Set(cur)
			if !quick {
				a.toast(a.trPeek("editor.pastedImg"))
			}
		})
	}()
}

func (a *appModel) uploadAttachmentFiles(paths []string, quick bool) {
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
			}
			if uploadErr != nil {
				errSig.Set(uploadErr.Error())
			}
		})
	}()
}

func attachmentMarkdownLink(att memos.Attachment) string {
	path := fmt.Sprintf("/file/attachments/%s/%s", url.PathEscape(att.UID()), url.PathEscape(att.Filename))
	if strings.TrimSpace(att.ExternalLink) != "" {
		path = att.ExternalLink
	}
	if att.IsImage() {
		return fmt.Sprintf("![%s](%s)", att.Filename, path)
	}
	return fmt.Sprintf("[%s](%s)", att.Filename, path)
}

func (a *appModel) insertRawAtCursor(text string) {
	el := a.editorAreaRef
	if el != nil && el.Valid() {
		start, end := el.TextSelection()
		el.ReplaceText(start, end, text)
		pos := start + len([]rune(text))
		el.SetTextSelection(pos, pos)
		el.Focus()
		return
	}
	a.editorContent.Set(a.editorContent.Peek() + text)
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
	content := strings.TrimSpace(a.editorContent.Peek())
	atts := slices.Clone(a.editorAttachments.Peek())
	if content == "" && len(atts) == 0 {
		a.editorError.Set(a.trPeek("editor.emptyErr"))
		return
	}

	memoName := a.editorMemoName.Peek()
	vis := a.editorVisibility.Peek()
	pinned := a.editorPinned.Peek()
	chosenDate := strings.TrimSpace(a.editorDate.Peek())
	origDate := strings.TrimSpace(a.editorOrigDate.Peek())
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
			if chosenDate != "" && chosenDate != time.Now().Format("2006-01-02") {
				if d, parseErr := time.ParseInLocation("2006-01-02", chosenDate, time.Local); parseErr == nil {
					now := time.Now()
					ts := time.Date(d.Year(), d.Month(), d.Day(), now.Hour(), now.Minute(), now.Second(), 0, time.Local)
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
			if chosenDate != "" && chosenDate != origDate {
				if d, parseErr := time.ParseInLocation("2006-01-02", chosenDate, time.Local); parseErr == nil {
					ref := origTime
					if ref.IsZero() {
						ref = time.Now()
					}
					ts := time.Date(d.Year(), d.Month(), d.Day(), ref.Hour(), ref.Minute(), ref.Second(), 0, time.Local)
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
			// Bind created memo name & date so subsequent Cmd/Ctrl+S saves update the SAME memo cleanly!
			if savedName != "" {
				a.editorMemoName.Set(savedName)
			}
			if chosenDate != "" {
				a.editorOrigDate.Set(chosenDate)
			}
			if !savedTime.IsZero() {
				a.editorOrigTime = savedTime
			}
			a.refreshAll()
			if savedName != "" {
				a.cloudSyncMemoAsync(savedName)
			}
			if closeAfter {
				a.editorOpen.Set(false)
				a.editorSavedMsg.Set("")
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

	// Responsive split: show right preview when window is wide enough, auto-hide when narrowed.
	showPreview := ui.NewMemo(func() bool {
		w := winSize.Get().Width
		if !a.sidebarHidden.Get() {
			w -= a.sidebarWidth.Get()
		}
		return w >= 620
	})

	editorMDOpts := a.newMarkdownOptions(nil)

	ui.Column().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Background(colCard),
	).Children(func() {
		// 1. Minimal 48px Editor Header: Back | spacer | saved hint | visibility | pin | Publish/Done.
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

		// 2. Single slim Formatting + Inline Tags Row.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Shrink(0),
			s.Padding(2, 20, 9, 20),
			s.Align(s.Center),
			s.Wrap(true),
			s.Gap(4),
		).Children(func() {
			a.toolbarTextBtn("H", "H", func() { a.insertMarkdownSnippet("# ", "", "") })
			a.toolbarTextBtn("B", "Bold", func() { a.insertMarkdownSnippet("**", "**", "") })
			iconButton(icCode, 14, "Code", stIconBtnSm, func() { a.insertMarkdownSnippet("```\n", "\n```", "") })
			iconButton(icListTodo, 14, "Task", stIconBtnSm, func() { a.insertMarkdownSnippet("- [ ] ", "", "") })
			a.toolbarTextBtn("∑", "Math", func() { a.insertMarkdownSnippet("$$\n", "\n$$", "E = mc^2") })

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

			// Emoji insert popover button in editor toolbar.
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

		// 3. Split Editor Body (left write, right live preview — hides preview automatically on narrow windows).
		ui.Row().Style(
			s.Grow(1),
			s.MinHeight(0),
			s.Width(s.Fill),
			s.Align(s.Stretch),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(colBorder),
		).Children(func() {
			// Left write pane
			ui.Column().Style(
				s.Grow(1),
				s.Basis(0),
				s.MinWidth(0),
				s.Height(s.Fill),
				s.Padding(16, 22),
			).Children(func() {
				ta := ui.TextAreaBase(a.editorContent).
					Placeholder(a.trFn("editor.bodyPH")).
					OnPaste(a.handleEditorPaste).
					OnSubmit(func() { a.saveEditorMemo(true) })
				ta.Style(
					s.Width(s.Fill),
					s.Grow(1),
					s.MinHeight(0),
					s.Padding(2),
					s.Background(colTransparent),
					s.BorderWidth(0),
					s.FontSize(14),
					s.LineHeight(1.55),
					s.TextColor(colText),
				).AutoFocus()
				a.editorAreaRef = ta
			})

			// Right live preview pane (automatically hidden when window shrinks)
			ui.Show(showPreview, func() {
				ui.ScrollView().Style(
					s.Grow(1),
					s.Basis(0),
					s.MinWidth(0),
					s.Height(s.Fill),
					s.Background(colBackground),
					s.BorderWidth(0, 0, 0, 1),
					s.BorderColor(colBorder),
				).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(16, 24), s.Gap(12)).Children(func() {
						ui.Show(
							func() bool {
								return strings.TrimSpace(a.editorContent.Get()) == "" && len(a.editorAttachments.Get()) == 0
							},
							func() {
								ui.Text(a.trFn("editor.previewPH")).Style(s.FontSize(13), s.TextColor(colTextFaint))
							},
							func() {
								ui.Show(func() bool { return strings.TrimSpace(a.editorContent.Get()) != "" }, func() {
									markdown.View(a.editorContent, editorMDOpts).Style(s.Width(s.Fill))
								})
								// Render pasted/uploaded image attachments right inside live preview!
								ui.Show(func() bool { return len(a.editorAttachments.Get()) > 0 }, func() {
									ui.Dynamic(func() {
										atts := a.editorAttachments.Get()
										var imgs []memos.Attachment
										for _, att := range atts {
											if att.IsImage() {
												imgs = append(imgs, att)
											}
										}
										if len(imgs) == 0 {
											return
										}
										ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
											for _, img := range imgs {
												a.attachmentThumbView(img)
											}
										})
									})
								})
							},
						)
					})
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
							a.insertRawAtCursor(attachmentMarkdownLink(att))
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

func (a *appModel) editorDatePickerView() {
	a.datePickerView(a.editorDate, false, s.End)
}

func (a *appModel) datePickerView(dateSig *ui.Signal[string], compact bool, align s.Alignment) {
	pickerOpen := ui.NewSignal(false)
	now := time.Now()
	pickerYear := ui.NewSignal(now.Year())
	pickerMonth := ui.NewSignal(int(now.Month()))

	syncPickerMonth := func() {
		if d, err := time.ParseInLocation("2006-01-02", dateSig.Peek(), time.Local); err == nil {
			pickerYear.Set(d.Year())
			pickerMonth.Set(int(d.Month()))
		} else {
			t := time.Now()
			pickerYear.Set(t.Year())
			pickerMonth.Set(int(t.Month()))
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
				syncPickerMonth()
			}
			pickerOpen.Set(next)
		}).
		Children(func() {
			ui.Icon(icCalendar).Style(s.Size(12.5, 12.5))
			ui.Text(func() string {
				if d := strings.TrimSpace(dateSig.Get()); d != "" {
					return d
				}
				return time.Now().Format("2006-01-02")
			}).Style(s.Font(colMonoFont), s.FontSize(fontSz), s.SingleLine(true))
		})

	panelW := float32(246)
	panelPad := float32(12)
	cellH := float32(28)
	if compact {
		panelW = 228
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
			).Label(a.trFn("cal.today")).OnClick(func() {
				t := time.Now()
				pickerYear.Set(t.Year())
				pickerMonth.Set(int(t.Month()))
				dateSig.Set(t.Format("2006-01-02"))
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
								pickerOpen.Set(false)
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

func (a *appModel) toolbarTextBtn(label, tooltip string, fn func()) {
	ui.ButtonBase().Style(
		s.Height(24),
		s.MinWidth(24),
		s.Padding(0, 6),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.TextColor(colTextMuted),
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colFlatFace), s.TextColor(colText)),
		s.Pressed(s.Background(colFlatPressed)),
	).Label(tooltip).Tooltip(tooltip).OnClick(fn).Children(func() {
		ui.Text(label)
	})
}
