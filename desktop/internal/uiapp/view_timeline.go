package uiapp

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"caca/internal/memos"
)

var quickReactionEmojis = []string{
	"👍", "❤️", "😄", "🎉",
	"🔥", "💡", "👀", "🙏",
	"🚀", "🦜", "✅", "🤔",
	"👏", "⭐", "😢", "💯",
}

func (a *appModel) isCompactStatusTagView() bool {
	if a.activeNav.Get() != navTag {
		return false
	}
	active := memos.SanitizeTag(a.activeTag.Get())
	if active == "" {
		return false
	}
	todoT := memos.SanitizeTag(a.todoTag.Get())
	if todoT == "" {
		todoT = "todo"
	}
	doneT := memos.SanitizeTag(a.doneTag.Get())
	if doneT == "" {
		doneT = "done"
	}
	return active == todoT || active == doneT
}

func (a *appModel) isCompactDoneTagView() bool {
	if a.activeNav.Get() != navTag {
		return false
	}
	active := memos.SanitizeTag(a.activeTag.Get())
	doneT := memos.SanitizeTag(a.doneTag.Get())
	if doneT == "" {
		doneT = "done"
	}
	return active != "" && active == doneT
}

// sortCompactStatusMemos orders #todo items earliest-to-latest (ascending)
// and #done items latest-to-earliest (descending).
func sortCompactStatusMemos(list []memos.Memo, isDone bool) []memos.Memo {
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(a, b memos.Memo) int {
		ta, tb := a.CreatedAt(), b.CreatedAt()
		if !ta.Equal(tb) {
			if isDone {
				if ta.After(tb) {
					return -1
				}
				return 1
			}
			if ta.Before(tb) {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}

func (a *appModel) timelinePageView() {
	a.memoFeedListView("feed.empty")
}

func (a *appModel) memoFeedListView(emptyKey string) {
	compactStatus := ui.NewMemo(a.isCompactStatusTagView)
	compactDone := ui.NewMemo(a.isCompactDoneTagView)
	compactMemos := ui.NewMemoFunc(func() []memos.Memo {
		if !compactStatus.Get() {
			return nil
		}
		return sortCompactStatusMemos(a.memosList.Get(), compactDone.Get())
	}, nil)

	ui.ScrollView().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
	).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 && a.activeNav.Peek() == navCalendar {
			if time.Since(a.lastCardDblClick) < 150*time.Millisecond {
				return
			}
			a.openNewMemoEditor(a.calDay.Peek())
		}
	}).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(6, 26, 36, 26),
			s.Align(s.Center),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Dynamic(func() s.Attr {
					if compactStatus.Get() {
						return s.Of(s.MaxWidth(680), s.Gap(2))
					}
					return s.Of(s.MaxWidth(640), s.Gap(10))
				}),
			).Children(func() {
				errorBanner(a.memosError)

				ui.Show(
					func() bool { return a.memosLoading.Get() && len(a.memosList.Get()) == 0 },
					func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(80, 0), s.Align(s.Center), s.Gap(10)).Children(func() {
							a.pixelSpinner(4.5)
						})
					},
					func() {
						ui.Show(
							func() bool { return len(a.memosList.Get()) == 0 },
							func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(120, 16), s.Align(s.Center)).Children(func() {
									ui.Text(a.trFn(emptyKey)).Style(s.FontSize(13.5), s.TextColor(colTextFaint))
								})
							},
							func() {
								ui.Show(
									compactStatus,
									func() {
										ui.For(compactMemos, func(m memos.Memo) string { return m.Name }, func(initial memos.Memo) {
											a.compactStatusMemoRow(initial.Name)
										})
									},
									func() {
										ui.For(a.memosList, func(m memos.Memo) string { return m.Name }, func(initial memos.Memo) {
											a.memoCardView(initial.Name)
										})
									},
								)

								ui.Show(func() bool { return a.nextPageTok.Get() != "" }, func() {
									ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.PaddingTop(8)).Children(func() {
										ui.ButtonBase().Style(stFlatBtn).
											Disabled(a.loadingMore).
											Label(a.trFn("feed.loadMore")).
											OnClick(func() { a.loadMemos(true) }).
											Children(func() {
												ui.Show(a.loadingMore, func() { a.pixelSpinner(3) })
												ui.Text(func() string {
													if a.loadingMore.Get() {
														return a.tr("feed.loading")
													}
													return a.tr("feed.loadMore")
												})
											})
									})
								})
							},
						)
					},
				)
			})
		})
	})
}

func (a *appModel) memoCardView(memoName string) {
	findMemo := func() memos.Memo {
		for _, m := range a.memosList.Get() {
			if m.Name == memoName {
				return m
			}
		}
		return memos.Memo{}
	}
	peekMemo := func() memos.Memo {
		for _, m := range a.memosList.Peek() {
			if m.Name == memoName {
				return m
			}
		}
		return memos.Memo{}
	}

	contentMemo := ui.NewMemo(func() string { return findMemo().Content })
	isTodoMemo := ui.NewMemo(func() bool {
		t := memos.SanitizeTag(a.todoTag.Get())
		if t == "" {
			t = "todo"
		}
		return memoHasTag(findMemo(), t)
	})
	isDoneMemo := ui.NewMemo(func() bool {
		t := memos.SanitizeTag(a.doneTag.Get())
		if t == "" {
			t = "done"
		}
		return memoHasTag(findMemo(), t)
	})

	copiedSig := ui.NewSignal(false)
	confirmDeleteSig := ui.NewSignal(false)
	var actionClickedAt time.Time
	markAction := func() { actionClickedAt = time.Now() }

	cardMDOpts := a.newMarkdownOptions(func(line int, checked bool) {
		if m := peekMemo(); m.Name != "" {
			a.toggleMemoTask(m, line, checked)
		}
	})
	cardMDOpts.ShareSelection = true

	buildCardMenu := func(menu *ui.Menu) {
		m := peekMemo()
		if m.Name == "" {
			return
		}
		if m.Pinned {
			menu.Item(a.trPeek("memo.unpin")).OnClick(func() { a.toggleMemoPin(m) })
		} else {
			menu.Item(a.trPeek("memo.pin")).OnClick(func() { a.toggleMemoPin(m) })
		}
		menu.Item(a.trPeek("memo.copy")).OnClick(func() { a.copyMemoMarkdown(m) })
		if m.State == "ARCHIVED" {
			menu.Item(a.trPeek("memo.restore")).OnClick(func() { a.toggleMemoArchive(m) })
		} else {
			menu.Item(a.trPeek("memo.archive")).OnClick(func() { a.toggleMemoArchive(m) })
		}
		menu.Separator()
		menu.Item(a.trPeek("memo.delete")).Danger().OnClick(func() { a.confirmDeleteMemo(m) })
	}

	// Double-click anywhere on the card enters editing directly (in addition to the edit pen icon!).
	// Right-click exposes secondary actions (Archive/Restore) without cluttering the card header.
	ui.Column().Group().Style(
		s.Width(s.Fill),
		s.Radius(10),
		s.Background(colCard),
		s.BorderWidth(1),
		s.BorderColor(colBorder),
		s.Padding(13, 16),
		s.Gap(6),
		s.Hover(s.BorderColor(colBorderHover)),
		stCalFade,
	).ContextMenu(buildCardMenu).OnHover(func(inside bool) {
		if !inside && confirmDeleteSig.Peek() {
			confirmDeleteSig.Set(false)
		}
	}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
			if time.Since(actionClickedAt) < 350*time.Millisecond {
				return
			}
			a.lastCardDblClick = time.Now()
			if m := peekMemo(); m.Name != "" {
				a.openEditMemoEditor(m)
			}
		}
	}).Children(func() {
		// Card Header: Pin badge + Timestamp | [Todo][Done]  [Copy][Pin][Edit]  [Delete->Confirm]
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Show(func() bool { return findMemo().Pinned }, func() {
				ui.Icon(icPin).Style(s.Size(11.5, 11.5), s.TextColor(a.accentColor), s.Shrink(0))
			})

			ui.Text(func() string {
				return a.formatMemoTime(findMemo().CreatedAt())
			}).Style(s.FontSize(12), s.TextColor(colTextFaint), s.SingleLine(true))

			ui.Spacer()

			keepVisible := func() bool { return confirmDeleteSig.Get() || copiedSig.Get() }

			// Grouped actions separated by subtle 1px hairlines: [Todo][Done] | [Copy][Pin][Edit] | [Delete->Confirm].
			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Shrink(0)).Children(func() {
				// Group 1: Dual mutually-exclusive Todo / Done toggles.
				ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
					ui.ButtonBase().Style(
						s.Size(24, 24),
						s.Radius(6),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						stCalFade,
						s.Dynamic(func() s.Attr {
							vis := s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
							if keepVisible() {
								vis = s.Opacity(1)
							}
							if isTodoMemo.Get() {
								return s.Of(vis, s.Background(colStatusTodoBG), s.TextColor(colStatusTodo))
							}
							return s.Of(vis, s.Background(colTransparent), s.TextColor(colTextMuted), s.Hover(s.Background(colStatusTodoBG), s.TextColor(colStatusTodo)))
						}),
					).
						Label(a.trFn("memo.todo")).
						Tooltip(a.trFn("memo.todo")).
						OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerPress {
								markAction()
							}
						}).
						OnClick(func() {
							markAction()
							if m := peekMemo(); m.Name != "" {
								a.toggleMemoStatus(m, "todo")
							}
						}).
						Children(func() { ui.Icon(icTodoCircle).Style(s.Size(14, 14)) })

					ui.ButtonBase().Style(
						s.Size(24, 24),
						s.Radius(6),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						stCalFade,
						s.Dynamic(func() s.Attr {
							vis := s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
							if keepVisible() {
								vis = s.Opacity(1)
							}
							if isDoneMemo.Get() {
								return s.Of(vis, s.Background(colStatusDoneBG), s.TextColor(colStatusDone))
							}
							return s.Of(vis, s.Background(colTransparent), s.TextColor(colTextMuted), s.Hover(s.Background(colStatusDoneBG), s.TextColor(colStatusDone)))
						}),
					).
						Label(a.trFn("memo.done")).
						Tooltip(a.trFn("memo.done")).
						OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerPress {
								markAction()
							}
						}).
						OnClick(func() {
							markAction()
							if m := peekMemo(); m.Name != "" {
								a.toggleMemoStatus(m, "done")
							}
						}).
						Children(func() { ui.Icon(icCheckCircle).Style(s.Size(14, 14)) })
				})

				a.cardActionDivider(keepVisible)

				// Group 2: Copy, Pin, Edit.
				ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
					a.inlineCopyButton(copiedSig, keepVisible, markAction, func() {
						if m := peekMemo(); m.Name != "" {
							a.copyMemoText(m)
						}
					})

					ui.ButtonBase().Style(
						stIconBtnSm,
						stCalFade,
						s.Dynamic(func() s.Attr {
							vis := s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
							if keepVisible() {
								vis = s.Opacity(1)
							}
							if findMemo().Pinned {
								return s.Of(vis, s.Background(a.accentSoft()), s.TextColor(a.accentColor()))
							}
							return vis
						}),
					).
						Label(func() string {
							if findMemo().Pinned {
								return a.tr("memo.unpin")
							}
							return a.tr("memo.pin")
						}).
						Tooltip(func() string {
							if findMemo().Pinned {
								return a.tr("memo.unpin")
							}
							return a.tr("memo.pin")
						}).
						OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerPress {
								markAction()
							}
						}).
						OnClick(func() {
							markAction()
							if m := peekMemo(); m.Name != "" {
								a.toggleMemoPin(m)
							}
						}).
						Children(func() { ui.Icon(icPin).Style(s.Size(13, 13)) })

					ui.ButtonBase().Style(
						stIconBtnSm,
						stCalFade,
						s.Dynamic(func() s.Attr {
							if keepVisible() {
								return s.Opacity(1)
							}
							return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
						}),
					).
						Label(a.trFn("memo.edit")).
						Tooltip(a.trFn("memo.edit")).
						OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerPress {
								markAction()
							}
						}).
						OnClick(func() {
							markAction()
							if m := peekMemo(); m.Name != "" {
								a.openEditMemoEditor(m)
							}
						}).
						Children(func() { ui.Icon(icEdit).Style(s.Size(13, 13)) })
				})

				a.cardActionDivider(keepVisible)

				// Group 3: Inline two-click Delete -> Confirm button (no modal!).
				a.inlineDeleteButton(icTrash, 13, false, confirmDeleteSig, keepVisible, markAction, func() {
					if m := peekMemo(); m.Name != "" {
						a.deleteMemo(m)
					}
				})
			})
		})

		// Compact Native Markdown + Math body.
		ui.Box().Style(s.Width(s.Fill)).Children(func() {
			markdown.View(contentMemo, cardMDOpts).Style(s.Width(s.Fill))
		})

		// Attachments gallery (images + files).
		ui.Show(func() bool { return len(findMemo().Attachments) > 0 }, func() {
			ui.Dynamic(func() {
				atts := findMemo().Attachments
				var imgAtts, fileAtts []memos.Attachment
				for _, att := range atts {
					if att.IsImage() {
						imgAtts = append(imgAtts, att)
					} else {
						fileAtts = append(fileAtts, att)
					}
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.PaddingTop(4)).Children(func() {
					if len(imgAtts) > 0 {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
							for _, att := range imgAtts {
								item := att
								a.attachmentThumbView(item)
							}
						})
					}
					if len(fileAtts) > 0 {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
							for _, att := range fileAtts {
								item := att
								ui.ButtonBase().Style(
									s.Height(26),
									s.Padding(0, 9),
									s.Radius(6),
									s.Background(colFlatFace),
									s.Align(s.Center),
									s.Gap(5),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(colFlatHover)),
								).Label(item.Filename).OnClick(func() {
									a.openURL(a.client.AttachmentURL(item))
								}).Children(func() {
									ui.Icon(icPaperclip).Style(s.Size(12, 12), s.TextColor(colTextMuted))
									ui.Text(item.Filename).Style(s.FontSize(11.5), s.TextColor(colText), s.SingleLine(true))
								})
							}
						})
					}
				})
			})
		})

		// Footer row: Tags (clean inline pills; emoji reactions streamlined out).
		ui.Show(func() bool {
			m := findMemo()
			return len(m.Tags) > 0 || len(memos.ExtractTags(m.Content)) > 0
		}, func() {
			ui.Dynamic(func() {
				m := findMemo()
				tags := m.Tags
				if len(tags) == 0 {
					tags = memos.ExtractTags(m.Content)
				}
				todoT := memos.SanitizeTag(a.todoTag.Get())
				doneT := memos.SanitizeTag(a.doneTag.Get())

				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.PaddingTop(4)).Children(func() {
					// Tag pills (Todo & Done tags carry their Sunbeam semantic tint!).
					for _, t := range tags {
						tagName := t
						bg := colFlatFace
						fg := colTextMuted
						if tagName == todoT {
							bg = colStatusTodoBG
							fg = colStatusTodo
						} else if tagName == doneT {
							bg = colStatusDoneBG
							fg = colStatusDone
						}
						ui.ButtonBase().Style(
							s.Height(22),
							s.Padding(0, 8),
							s.Radius(11),
							s.Background(bg),
							s.Align(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Opacity(0.84)),
						).Label("#" + tagName).OnClick(func() {
							a.selectTag(tagName)
						}).Children(func() {
							ui.Text("#" + tagName).Style(s.FontSize(11.5), s.TextColor(fg))
						})
					}
				})
			})
		})
	})
}

func (a *appModel) attachmentThumbView(att memos.Attachment) {
	urlStr := a.client.AttachmentURL(att)
	bmpSig := ui.NewSignal[*ui.Bitmap](nil)
	failedSig := ui.NewSignal(false)

	go func() {
		bmp, err := a.loadImageBitmap(urlStr)
		a.post(func() {
			if err != nil {
				failedSig.Set(true)
				return
			}
			bmpSig.Set(bmp)
		})
	}()

	ui.ButtonBase().Style(
		s.Size(108, 108),
		s.Radius(8),
		s.Background(colFlatFace),
		s.BorderWidth(1),
		s.BorderColor(colBorder),
		s.Overflow(s.Clip),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(colBorderHover)),
	).
		Label(att.Filename).
		OnClick(func() { a.openLightbox(urlStr, att.Filename) }).
		Children(func() {
			ui.Show(
				func() bool { return bmpSig.Get() != nil },
				func() {
					ui.Image(func() ui.ImageSource { return bmpSig.Get() }).
						Fit(ui.Cover).
						Style(s.Width(s.Fill), s.Height(s.Fill))
				},
				func() {
					ui.Show(
						failedSig,
						func() {
							ui.Icon(icImage).Style(s.Size(18, 18), s.TextColor(colTextFaint))
						},
						func() { a.pixelSpinner(3) },
					)
				},
			)
		})
}

func cleanCompactMarkdownLine(raw string) string {
	line := strings.TrimSpace(raw)
	if line == "" {
		return ""
	}
	// Strip heading markers.
	line = strings.TrimLeft(line, "#")
	line = strings.TrimSpace(line)
	// Strip blockquote markers.
	for strings.HasPrefix(line, ">") {
		line = strings.TrimSpace(strings.TrimPrefix(line, ">"))
	}
	// Strip task list checkboxes and bullet prefixes.
	for _, pfx := range []string{"- [ ] ", "- [x] ", "- [X] ", "* [ ] ", "* [x] ", "* [X] ", "- ", "* ", "+ "} {
		if strings.HasPrefix(line, pfx) {
			line = strings.TrimSpace(strings.TrimPrefix(line, pfx))
			break
		}
	}
	return line
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:maxRunes])) + "…"
}

// splitMemoTitleAndBody extracts a concise title, optional compact body preview,
// and any extra non-status tags for the Sunbeam compact Todo/Done list view.
func splitMemoTitleAndBody(m memos.Memo, todoTag, doneTag string) (title, body string, extraTags []string) {
	todoT := memos.SanitizeTag(todoTag)
	if todoT == "" {
		todoT = "todo"
	}
	doneT := memos.SanitizeTag(doneTag)
	if doneT == "" {
		doneT = "done"
	}

	allTags := m.Tags
	if len(allTags) == 0 {
		allTags = memos.ExtractTags(m.Content)
	}
	for _, t := range allTags {
		if t != "" && t != todoT && t != doneT {
			extraTags = append(extraTags, t)
		}
	}

	// Strip status tags (#todo / #done) so compact rows stay clean and don't repeat the active list tag.
	cleaned := memos.RemoveTag(m.Content, todoT)
	cleaned = memos.RemoveTag(cleaned, doneT)

	var lines []string
	for _, raw := range strings.Split(cleaned, "\n") {
		line := cleanCompactMarkdownLine(raw)
		if line == "" {
			continue
		}
		// Skip lines that consist solely of extra #tags (shown subtly inline if needed).
		withoutTags := line
		for _, t := range extraTags {
			withoutTags = memos.RemoveTag(withoutTags, t)
		}
		if strings.TrimSpace(withoutTags) == "" {
			continue
		}
		lines = append(lines, line)
	}

	if len(lines) > 0 {
		title = truncateRunes(lines[0], 90)
		if len(lines) > 1 {
			bodyLines := lines[1:]
			if len(bodyLines) > 2 {
				bodyLines = bodyLines[:2]
			}
			for i := range bodyLines {
				bodyLines[i] = truncateRunes(bodyLines[i], 120)
			}
			body = strings.Join(bodyLines, "\n")
		}
		return title, body, extraTags
	}

	if t := strings.TrimSpace(m.Property.Title); t != "" {
		return truncateRunes(t, 90), "", extraTags
	}
	if len(m.Attachments) > 0 && strings.TrimSpace(m.Attachments[0].Filename) != "" {
		return m.Attachments[0].Filename, "", extraTags
	}
	return "...", "", extraTags
}

// compactStatusMemoRow renders a quiet, borderless Sunbeam list row for #todo and #done tag views:
// [status toggle] [Left: Title]          [Hover actions] [Right: Time]
//                 [Below: compact body preview + subtle extra tags/attachments]
func (a *appModel) compactStatusMemoRow(memoName string) {
	findMemo := func() memos.Memo {
		for _, m := range a.memosList.Get() {
			if m.Name == memoName {
				return m
			}
		}
		return memos.Memo{}
	}
	peekMemo := func() memos.Memo {
		for _, m := range a.memosList.Peek() {
			if m.Name == memoName {
				return m
			}
		}
		return memos.Memo{}
	}

	isDoneMemo := ui.NewMemo(func() bool {
		t := memos.SanitizeTag(a.doneTag.Get())
		if t == "" {
			t = "done"
		}
		return memoHasTag(findMemo(), t)
	})

	type compactData struct {
		Title     string
		Body      string
		ExtraTags []string
		Pinned    bool
		AttCount  int
		TimeLabel string
	}
	rowData := ui.NewMemoFunc(func() compactData {
		m := findMemo()
		title, body, extra := splitMemoTitleAndBody(m, a.todoTag.Get(), a.doneTag.Get())
		return compactData{
			Title:     title,
			Body:      body,
			ExtraTags: extra,
			Pinned:    m.Pinned,
			AttCount:  len(m.Attachments),
			TimeLabel: a.formatMemoTime(m.CreatedAt()),
		}
	}, nil)

	copiedSig := ui.NewSignal(false)
	confirmDeleteSig := ui.NewSignal(false)
	var actionClickedAt time.Time
	markAction := func() { actionClickedAt = time.Now() }

	buildRowMenu := func(menu *ui.Menu) {
		m := peekMemo()
		if m.Name == "" {
			return
		}
		if m.Pinned {
			menu.Item(a.trPeek("memo.unpin")).OnClick(func() { a.toggleMemoPin(m) })
		} else {
			menu.Item(a.trPeek("memo.pin")).OnClick(func() { a.toggleMemoPin(m) })
		}
		menu.Item(a.trPeek("memo.copy")).OnClick(func() { a.copyMemoMarkdown(m) })
		if m.State == "ARCHIVED" {
			menu.Item(a.trPeek("memo.restore")).OnClick(func() { a.toggleMemoArchive(m) })
		} else {
			menu.Item(a.trPeek("memo.archive")).OnClick(func() { a.toggleMemoArchive(m) })
		}
		menu.Separator()
		menu.Item(a.trPeek("memo.delete")).Danger().OnClick(func() { a.confirmDeleteMemo(m) })
	}

	statusHovered := ui.NewSignal(false)
	showDoneIcon := ui.NewMemo(func() bool {
		// Rest: todo -> yellow circle, done -> green check.
		// Hover: todo -> green check (preview completing), done -> yellow circle (preview reopening).
		return isDoneMemo.Get() != statusHovered.Get()
	})

	// Quiet borderless flat row (Sunbeam proximity & flat chrome — no per-item card box!).
	ui.Column().Group().Style(
		s.Width(s.Fill),
		s.Radius(8),
		s.Padding(7, 12),
		s.Gap(2),
		s.Background(colTransparent),
		s.Hover(s.Background(colFlatFace)),
		stCalFade,
	).ContextMenu(buildRowMenu).OnHover(func(inside bool) {
		if !inside && confirmDeleteSig.Peek() {
			confirmDeleteSig.Set(false)
		}
	}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
			if time.Since(actionClickedAt) < 350*time.Millisecond {
				return
			}
			a.lastCardDblClick = time.Now()
			if m := peekMemo(); m.Name != "" {
				a.openEditMemoEditor(m)
			}
		}
	}).Children(func() {
		// Row 1: Leading status icon + Pin + Title | Hover actions + Right-aligned Time (all vertically centered!).
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Gap(8),
		).Children(func() {
			// Leading quick status toggle (todo <-> done): swaps both color AND icon on hover!
			ui.ButtonBase().Style(
				s.Size(22, 22),
				s.Radius(6),
				s.Shrink(0),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				stCalFade,
				s.Dynamic(func() s.Attr {
					hov := statusHovered.Get()
					if showDoneIcon.Get() {
						if hov {
							return s.Of(s.Background(colStatusDoneBG), s.TextColor(colStatusDone))
						}
						return s.Of(s.Background(colTransparent), s.TextColor(colStatusDone))
					}
					if hov {
						return s.Of(s.Background(colStatusTodoBG), s.TextColor(colStatusTodo))
					}
					return s.Of(s.Background(colTransparent), s.TextColor(colStatusTodo))
				}),
			).
				Label(func() string {
					if isDoneMemo.Get() {
						return a.tr("memo.todo")
					}
					return a.tr("memo.done")
				}).
				Tooltip(func() string {
					if isDoneMemo.Get() {
						return a.tr("memo.todo")
					}
					return a.tr("memo.done")
				}).
				OnHover(statusHovered.Set).
				OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress {
						markAction()
					}
				}).
				OnClick(func() {
					markAction()
					if m := peekMemo(); m.Name != "" {
						if isDoneMemo.Peek() {
							a.toggleMemoStatus(m, "todo")
						} else {
							a.toggleMemoStatus(m, "done")
						}
					}
				}).
				Children(func() {
					ui.Show(
						showDoneIcon,
						func() { ui.Icon(icCheckCircle).Style(s.Size(15, 15)) },
						func() { ui.Icon(icTodoCircle).Style(s.Size(15, 15)) },
					)
				})

			ui.Show(func() bool { return rowData.Get().Pinned }, func() {
				ui.Icon(icPin).Style(s.Size(11.5, 11.5), s.TextColor(a.accentColor), s.Shrink(0))
			})

			ui.Text(func() string { return rowData.Get().Title }).Style(
				s.Grow(1),
				s.MinWidth(0),
				s.FontSize(13.5),
				s.FontWeight(s.Medium),
				s.SingleLine(true),
				s.Dynamic(func() s.Attr {
					if isDoneMemo.Get() {
						return s.TextColor(colTextMuted)
					}
					return s.TextColor(colText)
				}),
			)

			keepVisible := func() bool { return confirmDeleteSig.Get() || copiedSig.Get() }

			// Unified hover actions: [Copy][Pin][Edit] | [Delete->Confirm] (no '...').
			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Shrink(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
					a.inlineCopyButton(copiedSig, keepVisible, markAction, func() {
						if m := peekMemo(); m.Name != "" {
							a.copyMemoText(m)
						}
					})

					ui.ButtonBase().Style(
						stIconBtnSm,
						stCalFade,
						s.Dynamic(func() s.Attr {
							vis := s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
							if keepVisible() {
								vis = s.Opacity(1)
							}
							if rowData.Get().Pinned {
								return s.Of(vis, s.Background(a.accentSoft()), s.TextColor(a.accentColor()))
							}
							return vis
						}),
					).
						Label(func() string {
							if rowData.Get().Pinned {
								return a.tr("memo.unpin")
							}
							return a.tr("memo.pin")
						}).
						Tooltip(func() string {
							if rowData.Get().Pinned {
								return a.tr("memo.unpin")
							}
							return a.tr("memo.pin")
						}).
						OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerPress {
								markAction()
							}
						}).
						OnClick(func() {
							markAction()
							if m := peekMemo(); m.Name != "" {
								a.toggleMemoPin(m)
							}
						}).
						Children(func() { ui.Icon(icPin).Style(s.Size(12.5, 12.5)) })

					ui.ButtonBase().Style(
						stIconBtnSm,
						stCalFade,
						s.Dynamic(func() s.Attr {
							if keepVisible() {
								return s.Opacity(1)
							}
							return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
						}),
					).
						Label(a.trFn("memo.edit")).
						Tooltip(a.trFn("memo.edit")).
						OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerPress {
								markAction()
							}
						}).
						OnClick(func() {
							markAction()
							if m := peekMemo(); m.Name != "" {
								a.openEditMemoEditor(m)
							}
						}).
						Children(func() { ui.Icon(icEdit).Style(s.Size(12.5, 12.5)) })
				})

				a.cardActionDivider(keepVisible)

				a.inlineDeleteButton(icTrash, 12.5, false, confirmDeleteSig, keepVisible, markAction, func() {
					if m := peekMemo(); m.Name != "" {
						a.deleteMemo(m)
					}
				})
			})

			// Right-aligned tabular time label.
			ui.Text(func() string { return rowData.Get().TimeLabel }).Style(
				s.Font(colMonoFont),
				s.FontSize(11.5),
				s.TextColor(colTextFaint),
				s.SingleLine(true),
				s.Shrink(0),
			)
		})

		// Row 2+: Body preview & subtle extra metadata indented 30px (22px icon + 8px gap) to align cleanly with Title.
		ui.Show(func() bool {
			d := rowData.Get()
			return d.Body != "" || len(d.ExtraTags) > 0 || d.AttCount > 0
		}, func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.PaddingLeft(30),
				s.Gap(3),
			).Children(func() {
				ui.Show(func() bool { return rowData.Get().Body != "" }, func() {
					ui.Text(func() string { return rowData.Get().Body }).Style(
						s.Width(s.Fill),
						s.FontSize(12.5),
						s.LineHeight(1.45),
						s.TextColor(colTextMuted),
					)
				})

				ui.Show(func() bool {
					d := rowData.Get()
					return len(d.ExtraTags) > 0 || d.AttCount > 0
				}, func() {
					ui.Dynamic(func() {
						d := rowData.Get()
						ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(6), s.PaddingTop(1)).Children(func() {
							for _, t := range d.ExtraTags {
								tagName := t
								ui.ButtonBase().Style(
									s.Height(19),
									s.Padding(0, 6),
									s.Radius(9),
									s.Background(colFlatFace),
									s.Align(s.Center),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(colFlatHover)),
									stCalFade,
								).Label("#" + tagName).OnClick(func() {
									a.selectTag(tagName)
								}).Children(func() {
									ui.Text("#" + tagName).Style(s.FontSize(11), s.TextColor(colTextFaint))
								})
							}
							if d.AttCount > 0 {
								ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
									ui.Icon(icPaperclip).Style(s.Size(11, 11), s.TextColor(colTextFaint))
									ui.Text(fmt.Sprintf("%d", d.AttCount)).Style(s.FontSize(11), s.TextColor(colTextFaint))
								})
							}
						})
					})
				})
			})
		})
	})
}

// cardActionDivider renders a subtle 1px vertical hairline between semantic action groups on hover.
func (a *appModel) cardActionDivider(keepVisible func() bool) {
	ui.Box().Style(
		s.Width(1),
		s.Height(12),
		s.Margin(0, 1),
		s.Radius(0.5),
		s.Background(colBorder),
		s.Shrink(0),
		stCalFade,
		s.Dynamic(func() s.Attr {
			if keepVisible != nil && keepVisible() {
				return s.Opacity(0.75)
			}
			return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(0.75)))
		}),
	)
}

// inlineCopyButton copies memo Markdown and switches to a green checkmark for 1.2s as quiet in-place feedback.
func (a *appModel) inlineCopyButton(copied *ui.Signal[bool], keepVisible func() bool, onMarkAction func(), onCopy func()) {
	ui.ButtonBase().Style(
		stIconBtnSm,
		stCalFade,
		s.Dynamic(func() s.Attr {
			if copied.Get() {
				return s.Of(s.Opacity(1), s.Background(colStatusDoneBG), s.TextColor(colStatusDone))
			}
			if keepVisible != nil && keepVisible() {
				return s.Opacity(1)
			}
			return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
		}),
	).
		Label(func() string {
			if copied.Get() {
				return a.tr("memo.copied")
			}
			return a.tr("memo.copy")
		}).
		Tooltip(func() string {
			if copied.Get() {
				return a.tr("memo.copied")
			}
			return a.tr("memo.copy")
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && onMarkAction != nil {
				onMarkAction()
			}
		}).
		OnClick(func() {
			if onMarkAction != nil {
				onMarkAction()
			}
			if onCopy != nil {
				onCopy()
			}
			copied.Set(true)
			time.AfterFunc(1200*time.Millisecond, func() {
				a.post(func() { copied.Set(false) })
			})
		}).
		Children(func() {
			ui.Show(
				copied,
				func() { ui.Icon(icCheck).Style(s.Size(13, 13)) },
				func() { ui.Icon(icCopy).Style(s.Size(12.5, 12.5)) },
			)
		})
}

// inlineDeleteButton turns in-place into a slightly wider red "Confirm" pill on first click,
// so a quick second click without moving the mouse deletes immediately with no modal interruption.
func (a *appModel) inlineDeleteButton(icon *ui.SVG, iconSize float32, compact bool, confirming *ui.Signal[bool], keepVisible func() bool, onMarkAction func(), onConfirm func()) {
	restSize := float32(24)
	radius := float32(6)
	fontSize := float32(11)
	if compact {
		restSize = 18
		radius = 4
		fontSize = 10
	}

	ui.ButtonBase().Style(
		s.Height(s.Px(restSize)),
		s.Radius(radius),
		s.Shrink(0),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		stInlineDeleteFade,
		s.Dynamic(func() s.Attr {
			if confirming.Get() {
				confirmW := float32(44)
				if compact {
					confirmW = 36
				}
				if a.language.Get() == "en" {
					confirmW = 58
					if compact {
						confirmW = 50
					}
				}
				return s.Of(
					s.Width(s.Px(confirmW)),
					s.Background(colDanger),
					s.TextColor(colWhite),
					s.Opacity(1),
					s.Hover(s.Opacity(0.9)),
				)
			}
			vis := s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
			if keepVisible != nil && keepVisible() {
				vis = s.Opacity(1)
			}
			fg := colTextMuted
			if compact {
				fg = colTextFaint
			}
			return s.Of(
				vis,
				s.Width(s.Px(restSize)),
				s.Background(colTransparent),
				s.TextColor(fg),
				s.Hover(s.Background(colDangerSoft), s.TextColor(colDanger)),
			)
		}),
	).
		Label(func() string {
			if confirming.Get() {
				return a.tr("memo.confirmDelete")
			}
			return a.tr("memo.delete")
		}).
		Tooltip(func() string {
			if confirming.Get() {
				return a.tr("memo.confirmDelete")
			}
			return a.tr("memo.delete")
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && onMarkAction != nil {
				onMarkAction()
			}
		}).
		OnClick(func() {
			if onMarkAction != nil {
				onMarkAction()
			}
			if !confirming.Peek() {
				confirming.Set(true)
				return
			}
			confirming.Set(false)
			if onConfirm != nil {
				onConfirm()
			}
		}).
		Children(func() {
			ui.Show(
				confirming,
				func() {
					ui.Text(a.trFn("memo.confirmDelete")).Style(
						s.FontSize(fontSize),
						s.FontWeight(s.Medium),
						s.SingleLine(true),
					)
				},
				func() {
					ui.Icon(icon).Style(s.Size(s.Px(iconSize), s.Px(iconSize)))
				},
			)
		})
}

func (a *appModel) formatMemoTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	if t.Year() == now.Year() {
		return t.Format("01-02 15:04")
	}
	return t.Format("2006-01-02 15:04")
}
