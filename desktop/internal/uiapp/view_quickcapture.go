package uiapp

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"caca/internal/ai"
	"caca/internal/memos"
)

func (a *appModel) attachQuickContext(c *ui.Context) {
	a.mu.Lock()
	a.quickCtx = c
	a.mu.Unlock()
	if c != nil {
		switch a.themeMode.Peek() {
		case "dark":
			c.SetTheme(ui.DarkTheme())
		case "light":
			c.SetTheme(ui.LightTheme())
		default:
			c.SetTheme(nil)
		}
	}
}

func (a *appModel) postQuick(fn func()) {
	a.mu.Lock()
	qc := a.quickCtx
	qw := a.quickWin
	a.mu.Unlock()
	if qc != nil {
		qc.Post(fn)
		return
	}
	if qw != nil && !qw.IsDestroyed() {
		qw.Update(fn)
		return
	}
	a.post(fn)
}

func (a *appModel) openQuickCaptureWindow() {
	if !a.loggedIn.Peek() {
		a.mu.Lock()
		w := a.win
		a.mu.Unlock()
		if w != nil {
			mygo.App.Focus()
			w.Show()
			w.Focus()
		}
		return
	}

	a.quickError.Set("")
	if strings.TrimSpace(a.quickContent.Peek()) == "" {
		now := time.Now()
		a.quickDate.Set(now.Format("2006-01-02"))
		a.quickTime.Set(now.Format("15:04"))
		a.quickTimeTouched = false
		a.quickTasks.Set([]ai.DecomposedTask{})
	}

	a.mu.Lock()
	existing := a.quickWin
	a.mu.Unlock()
	if existing != nil && !existing.IsDestroyed() {
		existing.Show()
		existing.Focus()
		a.postQuick(func() {
			if a.quickAreaRef != nil && a.quickAreaRef.Valid() {
				a.quickAreaRef.Focus()
			}
		})
		return
	}

	opts := mygo.WindowOptions{
		Title:             "Caca",
		Width:             460,
		Height:            276,
		MinWidth:          360,
		MinHeight:         210,
		Panel:             true,
		AlwaysOnTop:       true,
		TitleBarStyle:     mygo.TitleBarHidden,
		TitleBarHeight:    36,
		HideWindowButtons: runtime.GOOS != "darwin",
		BackgroundColor:   "light-dark(#f8f6f1, #1c1a17)",
		StateKey:          "quickcapture",
		Content:           ui.View(a.quickCaptureView),
	}
	if runtime.GOOS == "darwin" {
		opts.TitleBarStyle = mygo.TitleBarHiddenInset
		opts.TitleBarHeight = 36
		opts.TrafficLightPosition = &mygo.Point{X: 12, Y: 11}
	}

	qw := mygo.NewWindow(opts)
	if len(logoPNG) > 0 && runtime.GOOS != "darwin" {
		_ = qw.SetIcon(logoPNG)
	}
	qw.OnClosed(func() {
		a.mu.Lock()
		if a.quickWin == qw {
			a.quickWin = nil
			a.quickCtx = nil
		}
		a.mu.Unlock()
		a.quickAreaRef = nil
	})

	a.mu.Lock()
	a.quickWin = qw
	a.mu.Unlock()

	qw.Show()
	qw.Focus()
}

func (a *appModel) closeQuickCaptureWindow() {
	a.mu.Lock()
	qw := a.quickWin
	a.mu.Unlock()
	if qw != nil && !qw.IsDestroyed() {
		qw.Close()
	}
}

func (a *appModel) addQuickTag(raw string) {
	tag := memos.SanitizeTag(raw)
	if tag == "" {
		return
	}
	a.quickContent.Set(memos.AppendTag(a.quickContent.Peek(), tag))
	a.quickTagInput.Set("")
}

func (a *appModel) removeQuickTag(tag string) {
	a.quickContent.Set(memos.RemoveTag(a.quickContent.Peek(), tag))
}

func (a *appModel) removeQuickAttachment(attName string) {
	cur := a.quickAttachments.Peek()
	next := make([]memos.Attachment, 0, len(cur))
	for _, item := range cur {
		if item.Name != attName {
			next = append(next, item)
		}
	}
	a.quickAttachments.Set(next)
}

func (a *appModel) pickAndUploadQuickImages() {
	if a.quickUploading.Peek() {
		return
	}
	a.mu.Lock()
	win := a.quickWin
	if win == nil {
		win = a.win
	}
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
		a.uploadAttachmentFiles(paths, true)
	}()
}

func (a *appModel) submitQuickCapture() {
	if a.quickSaving.Peek() {
		return
	}
	content := strings.TrimSpace(a.quickContent.Peek())
	atts := slices.Clone(a.quickAttachments.Peek())
	if content == "" && len(atts) == 0 {
		a.quickError.Set(a.trPeek("editor.emptyErr"))
		return
	}
	vis := a.quickVisibility.Peek()
	if vis == "" {
		vis = "PRIVATE"
	}
	chosenDate := strings.TrimSpace(a.quickDate.Peek())
	chosenTime := strings.TrimSpace(a.quickTime.Peek())
	timeTouched := a.quickTimeTouched

	a.quickSaving.Set(true)
	a.quickError.Set("")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		payload := memos.Memo{
			Content:    content,
			Visibility: vis,
			State:      "NORMAL",
		}
		today := time.Now().Format("2006-01-02")
		if (chosenDate != "" && chosenDate != today) || timeTouched {
			if ts, ok := combineDateAndTime(chosenDate, chosenTime, time.Now()); ok {
				payload.CreateTime = ts.UTC().Format(time.RFC3339)
			}
		}

		created, err := a.client.CreateMemo(ctx, payload)
		if err == nil && len(atts) > 0 {
			err = a.client.SetMemoAttachments(ctx, created.Name, atts)
		}

		a.postQuick(func() {
			a.quickSaving.Set(false)
			if err != nil {
				a.quickError.Set(err.Error())
				return
			}
			now := time.Now()
			a.quickContent.Set("")
			a.quickDate.Set(now.Format("2006-01-02"))
			a.quickTime.Set(now.Format("15:04"))
			a.quickTimeTouched = false
			a.quickAttachments.Set([]memos.Attachment{})
			a.quickTagInput.Set("")
			a.quickError.Set("")
			a.closeQuickCaptureWindow()
		})
		if err == nil {
			createdName := created.Name
			a.post(func() {
				a.refreshAll()
				a.toast(a.trPeek("editor.published"))
				a.cloudSyncMemoAsync(createdName)
			})
		}
	}()
}

func (a *appModel) decomposeQuickNote() {
	if a.quickDecomposing.Peek() || a.quickSaving.Peek() {
		return
	}
	cfg := a.currentAIConfig()
	if !cfg.IsReady() {
		return
	}
	text := strings.TrimSpace(a.quickContent.Peek())
	if text == "" {
		a.quickError.Set(a.trPeek("editor.emptyErr"))
		return
	}
	baseDate := strings.TrimSpace(a.quickDate.Peek())
	if baseDate == "" {
		baseDate = time.Now().Format("2006-01-02")
	}
	todoT, _ := a.normalizedStatusTags()

	a.quickDecomposing.Set(true)
	a.quickError.Set("")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		tasks, err := ai.DecomposeTasks(ctx, cfg, text, baseDate, todoT)
		a.postQuick(func() {
			a.quickDecomposing.Set(false)
			if err != nil {
				a.quickError.Set(err.Error())
				return
			}
			a.quickTasks.Set(tasks)
		})
	}()
}

func (a *appModel) removeDecomposedTask(idx int) {
	cur := slices.Clone(a.quickTasks.Peek())
	if idx < 0 || idx >= len(cur) {
		return
	}
	cur = append(cur[:idx], cur[idx+1:]...)
	a.quickTasks.Set(cur)
}

func (a *appModel) publishDecomposedTasks() {
	if a.quickSaving.Peek() {
		return
	}
	tasks := slices.Clone(a.quickTasks.Peek())
	if len(tasks) == 0 {
		return
	}
	vis := a.quickVisibility.Peek()
	if vis == "" {
		vis = "PRIVATE"
	}
	todoT, _ := a.normalizedStatusTags()

	a.quickSaving.Set(true)
	a.quickError.Set("")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		now := time.Now()

		var createdNames []string
		var firstErr error
		for i, t := range tasks {
			payload := memos.Memo{
				Content:    t.FormattedMarkdown(todoT),
				Visibility: vis,
				State:      "NORMAL",
			}
			taskDate := strings.TrimSpace(t.Date)
			if taskDate == "" {
				taskDate = now.Format("2006-01-02")
			}
			if ts, ok := combineDateAndTime(taskDate, t.EffectiveTime(), now); ok {
				payload.CreateTime = ts.Add(time.Duration(i) * time.Second).UTC().Format(time.RFC3339)
			}
			createdMemo, err := a.client.CreateMemo(ctx, payload)
			if err != nil {
				firstErr = err
				break
			}
			createdNames = append(createdNames, createdMemo.Name)
		}

		a.postQuick(func() {
			a.quickSaving.Set(false)
			if firstErr != nil {
				a.quickError.Set(firstErr.Error())
				return
			}
			n := time.Now()
			a.quickContent.Set("")
			a.quickTasks.Set([]ai.DecomposedTask{})
			a.quickDate.Set(n.Format("2006-01-02"))
			a.quickTime.Set(n.Format("15:04"))
			a.quickTimeTouched = false
			a.quickAttachments.Set([]memos.Attachment{})
			a.quickTagInput.Set("")
			a.quickError.Set("")
			a.closeQuickCaptureWindow()
		})
		if firstErr == nil {
			a.post(func() {
				a.refreshAll()
				a.toast(a.trfPeek("quick.publishedMany", len(createdNames)))
				for _, name := range createdNames {
					a.cloudSyncMemoAsync(name)
				}
			})
		}
	}()
}

// quickCaptureView renders the compact floating memo-card editor window.
// Top bar layout:
// - macOS: native traffic lights on the LEFT, dot-matrix Caca icon on the FAR RIGHT.
// - Windows: dot-matrix Caca icon on the FAR LEFT, close button on the FAR RIGHT.
func (a *appModel) quickCaptureView() {
	c := ui.Current()
	a.attachQuickContext(c)

	ui.Shortcut(0, ui.KeyEscape, func() {
		if len(a.quickTasks.Peek()) > 0 {
			a.quickTasks.Set([]ai.DecomposedTask{})
			return
		}
		a.closeQuickCaptureWindow()
	})
	ui.Shortcut(ui.Cmd, ui.KeyEnter, func() {
		if len(a.quickTasks.Peek()) > 0 {
			a.publishDecomposedTasks()
		} else {
			a.submitQuickCapture()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyT, func() {
		if len(a.quickTasks.Peek()) == 0 {
			a.decomposeQuickNote()
		}
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(colCard),
		s.Overflow(s.Clip),
	).Children(func() {
		// 1. Compact 36px draggable top bar with date picker.
		ui.Row().DragWindow().Style(
			s.Width(s.Fill),
			s.Height(36),
			s.Shrink(0),
			s.Align(s.Center),
			s.Gap(8),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(colBorder),
			s.Dynamic(func() s.Attr {
				if runtime.GOOS == "darwin" {
					return s.Padding(0, 12, 0, 74)
				}
				return s.Padding(0, 6, 0, 12)
			}),
		).Children(func() {
			quickPicker := func() {
				a.datePickerView(
					a.quickDate,
					a.quickTime,
					func(pickedDate string) {
						if !a.quickTimeTouched && pickedDate != time.Now().Format("2006-01-02") {
							a.quickTime.Set(ai.DefaultTaskTime)
						}
					},
					func() { a.quickTimeTouched = true },
					true,
					s.Start,
				)
			}
			if runtime.GOOS == "darwin" {
				// macOS: traffic lights on LEFT, compact date+time picker next to them, dot-matrix Caca icon on FAR RIGHT.
				quickPicker()
				ui.Spacer()
				if bmp := getLogoBitmap(); bmp != nil {
					ui.Image(bmp).Style(s.Size(20, 20), s.Radius(5), s.Shrink(0))
				}
			} else {
				// Windows: dot-matrix Caca icon on FAR LEFT, compact date+time picker next to it, close button on FAR RIGHT.
				if bmp := getLogoBitmap(); bmp != nil {
					ui.Image(bmp).Style(s.Size(22, 22), s.Radius(5), s.Shrink(0))
				}
				quickPicker()
				ui.Spacer()
				ui.ButtonBase().Style(
					s.Size(26, 24),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.TextColor(colTextMuted),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(colDanger), s.TextColor(colWhite)),
					s.Pressed(s.Background(colDanger), s.TextColor(colWhite), s.Opacity(0.88)),
				).Label(a.trFn("common.close")).OnClick(a.closeQuickCaptureWindow).Children(func() {
					ui.Icon(icClose).Style(s.Size(12, 12))
				})
			}
		})

		// 2. Memo-like Markdown editor body OR AI Decomposed Tasks preview list.
		ui.Column().Style(
			s.Grow(1),
			s.MinHeight(0),
			s.Width(s.Fill),
			s.Padding(10, 14, 6, 14),
			s.Gap(6),
		).Children(func() {
			ui.Show(
				func() bool { return len(a.quickTasks.Get()) > 0 },
				func() {
					ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
						ui.Dynamic(func() {
							tasks := a.quickTasks.Get()
							todoT := memos.SanitizeTag(a.todoTag.Get())
							if todoT == "" {
								todoT = "todo"
							}
							ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
								for idx, item := range tasks {
									i := idx
									task := item
									title := task.DisplayTitle()
									detail := task.DisplayDetail()
									ui.Column().Style(
										s.Width(s.Fill),
										s.Padding(7, 9),
										s.Radius(8),
										s.Background(colBackground),
										s.BorderWidth(1),
										s.BorderColor(colBorder),
										s.Gap(3),
									).Children(func() {
										ui.Row().Style(
											s.Width(s.Fill),
											s.Align(s.Center),
											s.Gap(7),
										).Children(func() {
											ui.Box().Style(
												s.Padding(2, 6),
												s.Radius(5),
												s.Background(colFlatFace),
												s.Shrink(0),
											).Children(func() {
												ui.Text(task.Date + " " + task.EffectiveTime()).Style(s.Font(colMonoFont), s.FontSize(10.5), s.TextColor(colTextMuted))
											})
											ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colText), s.SingleLine(true))
											ui.Box().Style(
												s.Padding(1, 6),
												s.Radius(9),
												s.Background(colStatusTodoBG),
												s.Shrink(0),
											).Children(func() {
												ui.Text("#" + todoT).Style(s.FontSize(10.5), s.TextColor(colStatusTodo))
											})
											iconButton(icClose, 11, a.trFn("common.close"), stIconBtnSm, func() {
												a.removeDecomposedTask(i)
											})
										})
										if detail != "" {
											ui.Text(detail).Style(
												s.Width(s.Fill),
												s.FontSize(11.5),
												s.LineHeight(1.4),
												s.TextColor(colTextMuted),
											)
										}
									})
								}
							})
						})
					})
				},
				func() {
					ta := ui.TextAreaBase(a.quickContent).
						Placeholder(a.trFn("quick.placeholder")).
						OnPaste(a.handleQuickPaste).
						OnSubmit(a.submitQuickCapture)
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
					a.quickAreaRef = ta
				},
			)

			errorBanner(a.quickError)

			// Compact pasted/uploaded attachment strip.
			ui.Show(func() bool { return len(a.quickTasks.Get()) == 0 && len(a.quickAttachments.Get()) > 0 }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.For(a.quickAttachments, func(att memos.Attachment) string { return att.Name }, func(att memos.Attachment) {
						ui.Row().Style(
							s.Height(24),
							s.Padding(0, 4, 0, 7),
							s.Radius(6),
							s.Background(colFlatFace),
							s.Align(s.Center),
							s.Gap(4),
						).Children(func() {
							ui.Icon(icImage).Style(s.Size(12, 12), s.TextColor(a.accentColor))
							ui.Text(att.Filename).Style(s.FontSize(11), s.TextColor(colText), s.SingleLine(true))
							iconButton(icClose, 10, a.trFn("common.close"), stIconBtnSm, func() {
								a.removeQuickAttachment(att.Name)
							})
						})
					})
				})
			})
		})

		// 3. Minimal bottom bar.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(42),
			s.Shrink(0),
			s.Padding(0, 12),
			s.Align(s.Center),
			s.Gap(6),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(colBorder),
		).Children(func() {
			ui.Show(
				func() bool { return len(a.quickTasks.Get()) > 0 },
				func() {
					ui.ButtonBase().Style(stFlatBtn, s.Height(28), s.Padding(0, 10)).
						Label(a.trFn("quick.backEdit")).
						OnClick(func() { a.quickTasks.Set([]ai.DecomposedTask{}) }).
						Children(func() { ui.Text(a.trFn("quick.backEdit")) })

					ui.Spacer()

					ui.ButtonBase().Style(a.primaryBtnStyle(), s.Height(28), s.Padding(0, 9, 0, 11), s.Gap(5), s.Shrink(0)).
						Disabled(a.quickSaving).
						Label(func() string { return a.trf("quick.publishAll", len(a.quickTasks.Get())) }).
						Tooltip(publishShortcutTooltip()).
						OnClick(a.publishDecomposedTasks).
						Children(func() {
							ui.Show(a.quickSaving, func() { a.pixelSpinnerOnPrimary(2.5) })
							ui.Text(func() string {
								if a.quickSaving.Get() {
									return a.tr("editor.saving")
								}
								return a.trf("quick.publishAll", len(a.quickTasks.Get()))
							})
							ui.Show(func() bool { return !a.quickSaving.Get() }, func() {
								a.publishShortcutIcons()
							})
						})
				},
				func() {
					ui.ButtonBase().Style(stIconBtnSm).
						Disabled(a.quickUploading).
						Label(a.trFn("editor.image")).
						Tooltip(a.trFn("editor.image")).
						OnClick(a.pickAndUploadQuickImages).
						Children(func() {
							ui.Show(
								a.quickUploading,
								func() { a.pixelSpinner(2.5) },
								func() { ui.Icon(icImage).Style(s.Size(14, 14)) },
							)
						})

					// Quick tag chips + compact input.
					ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
						ui.Dynamic(func() {
							tags := memos.ExtractTags(a.quickContent.Get())
							limit := min(len(tags), 2)
							for i := 0; i < limit; i++ {
								tagName := tags[i]
								ui.Row().Style(
									s.Height(21),
									s.Padding(0, 3, 0, 7),
									s.Radius(10),
									s.Background(colFlatFace),
									s.Align(s.Center),
									s.Gap(2),
									s.Shrink(0),
								).Children(func() {
									ui.Text("#" + tagName).Style(s.FontSize(11), s.TextColor(colTextMuted), s.SingleLine(true))
									iconButton(icClose, 9, "remove", stIconBtnSm, func() { a.removeQuickTag(tagName) })
								})
							}
						})

						ui.Box().Style(
							s.Height(23),
							s.Width(72),
							s.Padding(0, 7),
							s.Radius(11),
							s.BorderWidth(1),
							s.BorderColor(colBorder),
							s.Align(s.Center),
							s.Shrink(0),
						).Children(func() {
							in := ui.TextInputBase(a.quickTagInput).
								Placeholder(a.trFn("editor.tagPH")).
								OnSubmit(func() { a.addQuickTag(a.quickTagInput.Peek()) })
							in.Style(
								s.Width(s.Fill),
								s.Height(21),
								s.Padding(0),
								s.Background(colTransparent),
								s.BorderWidth(0),
								s.FontSize(11),
								s.TextColor(colText),
							)
						})
					})

					// Visibility selector.
					visMenuOpen := ui.NewSignal(false)
					ui.ButtonBase().Style(stIconBtnSm).
						Label(a.trFn("editor.visPrivate")).
						PopoverMenuButton(func(m *ui.Menu) {
							cur := a.quickVisibility.Peek()
							for _, opt := range []struct{ val, key string }{
								{"PRIVATE", "editor.visPrivate"},
								{"PROTECTED", "editor.visProtect"},
								{"PUBLIC", "editor.visPublic"},
							} {
								v := opt.val
								m.Item(a.trPeek(opt.key)).Checked(cur == v).OnClick(func() {
									a.quickVisibility.Set(v)
								})
							}
						}, ui.PopoverMenuButtonOptions{
							Placement: ui.Placement{Align: s.End, Offset: 4},
							Open:      visMenuOpen,
						}).
						Children(func() {
							ui.Dynamic(func() {
								switch a.quickVisibility.Get() {
								case "PUBLIC":
									ui.Icon(icGlobe).Style(s.Size(14, 14))
								case "PROTECTED":
									ui.Icon(icUsers).Style(s.Size(14, 14))
								default:
									ui.Icon(icLock).Style(s.Size(14, 14))
								}
							})
						})

					// AI Task Decompose button (always visible; greyed out with tooltip when AI key is not configured).
					decomposeBtn := ui.ButtonBase().Style(
						s.Height(28),
						s.Padding(0, 8, 0, 7),
						s.Radius(7),
						s.Align(s.Center),
						s.Gap(4),
						s.FontSize(12),
						s.FontWeight(s.Medium),
						s.Shrink(0),
						s.Dynamic(func() s.Attr {
							if !a.aiIsConfigured() {
								return s.Of(
									s.Background(colFlatFace),
									s.TextColor(colTextFaint),
									s.Opacity(0.5),
									s.Cursor(s.CursorDefault),
								)
							}
							return s.Of(
								s.Background(colFlatFace),
								s.TextColor(colText),
								s.Opacity(1),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(colFlatHover)),
								s.Pressed(s.Background(colFlatPressed)),
							)
						}),
					).
						Label(a.trFn("quick.decompose")).
						Tooltip(func() string {
							if !a.aiIsConfigured() {
								return a.tr("quick.noAIKey")
							}
							if runtime.GOOS == "darwin" {
								return fmt.Sprintf("%s (⌘T)", a.tr("quick.decompose"))
							}
							return fmt.Sprintf("%s (Ctrl+T)", a.tr("quick.decompose"))
						}).
						OnClick(func() {
							if a.aiIsConfigured() {
								a.decomposeQuickNote()
							}
						})
					decomposeBtn.Children(func() {
						ui.Show(
							a.quickDecomposing,
							func() { a.pixelSpinner(2.5) },
							func() { ui.Icon(icSparkles).Style(s.Size(13, 13)) },
						)
						ui.Text(func() string {
							if a.quickDecomposing.Get() {
								return a.tr("quick.decomposing")
							}
							return a.tr("quick.decompose")
						})
					})

					// Primary Publish button with compact shortcut icon hint on the right.
					ui.ButtonBase().Style(a.primaryBtnStyle(), s.Height(28), s.Padding(0, 9, 0, 11), s.Gap(5), s.Shrink(0)).
						Disabled(func() bool { return a.quickSaving.Get() || a.quickDecomposing.Get() }).
						Label(a.trFn("quick.publish")).
						Tooltip(publishShortcutTooltip()).
						OnClick(a.submitQuickCapture).
						Children(func() {
							ui.Show(a.quickSaving, func() { a.pixelSpinnerOnPrimary(2.5) })
							ui.Text(func() string {
								if a.quickSaving.Get() {
									return a.tr("editor.saving")
								}
								return a.tr("quick.publish")
							})
							ui.Show(func() bool { return !a.quickSaving.Get() }, func() {
								a.publishShortcutIcons()
							})
						})
				},
			)
		})
	})
}
