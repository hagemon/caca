package uiapp

import (
	"fmt"
	"time"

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

type reactionGroup struct {
	Emoji string
	Count int
	Mine  bool
}

func groupReactions(list []memos.Reaction, myUserName string) []reactionGroup {
	if len(list) == 0 {
		return nil
	}
	var out []reactionGroup
	index := map[string]int{}
	for _, r := range list {
		if r.ReactionType == "" {
			continue
		}
		idx, ok := index[r.ReactionType]
		if !ok {
			idx = len(out)
			index[r.ReactionType] = idx
			out = append(out, reactionGroup{Emoji: r.ReactionType})
		}
		out[idx].Count++
		if myUserName != "" && r.Creator == myUserName {
			out[idx].Mine = true
		}
	}
	return out
}

func (a *appModel) timelinePageView() {
	a.memoFeedListView("feed.empty")
}

func (a *appModel) memoFeedListView(emptyKey string) {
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
				s.MaxWidth(640),
				s.Gap(10),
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
								ui.For(a.memosList, func(m memos.Memo) string { return m.Name }, func(initial memos.Memo) {
									a.memoCardView(initial.Name)
								})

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

	menuOpen := ui.NewSignal(false)
	emojiOpen := ui.NewSignal(false)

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
	ui.Column().Group().Style(
		s.Width(s.Fill),
		s.Radius(10),
		s.Background(colCard),
		s.BorderWidth(1),
		s.BorderColor(colBorder),
		s.Padding(13, 16),
		s.Gap(6),
		s.Hover(s.BorderColor(colBorderHover)),
	).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
			a.lastCardDblClick = time.Now()
			if m := peekMemo(); m.Name != "" {
				a.openEditMemoEditor(m)
			}
		}
	}).Children(func() {
		// Card Header: Pin + Timestamp | Todo + Done + Emoji + Edit + More
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Show(func() bool { return findMemo().Pinned }, func() {
				ui.Icon(icPin).Style(s.Size(11.5, 11.5), s.TextColor(a.accentColor), s.Shrink(0))
			})

			ui.Text(func() string {
				return a.formatMemoTime(findMemo().CreatedAt())
			}).Style(s.FontSize(12), s.TextColor(colTextFaint), s.SingleLine(true))

			ui.Spacer()

			ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Shrink(0)).Children(func() {
				// 1. Todo status button (hidden at rest so it doesn't duplicate bottom tags; shows yellow highlight on hover!).
				ui.ButtonBase().Style(
					s.Size(24, 24),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						if isTodoMemo.Get() {
							return s.Of(
								s.Opacity(0),
								s.GroupHover(s.Opacity(1)),
								s.Background(colStatusTodoBG),
								s.TextColor(colStatusTodo),
							)
						}
						return s.Of(
							s.Opacity(0),
							s.GroupHover(s.Opacity(1)),
							s.TextColor(colTextMuted),
							s.Hover(s.Background(colStatusTodoBG), s.TextColor(colStatusTodo)),
						)
					}),
				).
					Label(a.trFn("memo.todo")).
					Tooltip(a.trFn("memo.todo")).
					OnClick(func() {
						if m := peekMemo(); m.Name != "" {
							a.toggleMemoStatus(m, "todo")
						}
					}).
					Children(func() { ui.Icon(icTodoCircle).Style(s.Size(14, 14)) })

				// 2. Done status button (hidden at rest; shows green highlight on hover!).
				ui.ButtonBase().Style(
					s.Size(24, 24),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						if isDoneMemo.Get() {
							return s.Of(
								s.Opacity(0),
								s.GroupHover(s.Opacity(1)),
								s.Background(colStatusDoneBG),
								s.TextColor(colStatusDone),
							)
						}
						return s.Of(
							s.Opacity(0),
							s.GroupHover(s.Opacity(1)),
							s.TextColor(colTextMuted),
							s.Hover(s.Background(colStatusDoneBG), s.TextColor(colStatusDone)),
						)
					}),
				).
					Label(a.trFn("memo.done")).
					Tooltip(a.trFn("memo.done")).
					OnClick(func() {
						if m := peekMemo(); m.Name != "" {
							a.toggleMemoStatus(m, "done")
						}
					}).
					Children(func() { ui.Icon(icCheckCircle).Style(s.Size(14, 14)) })

				// 3. Emoji reaction picker button (Memos Web parity!).
				emojiAnchor := ui.ButtonBase().Style(
					stIconBtnSm,
					s.Dynamic(func() s.Attr {
						if emojiOpen.Get() {
							return s.Of(s.Opacity(1), s.Background(colFlatHover), s.TextColor(colText))
						}
						return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
					}),
				).
					Label(a.trFn("memo.react")).
					Tooltip(a.trFn("memo.react")).
					OnClick(func() { emojiOpen.Set(!emojiOpen.Peek()) }).
					Children(func() { ui.Icon(icSmilePlus).Style(s.Size(13.5, 13.5)) })

				ui.PopoverBase(emojiAnchor, emojiOpen, func(panel ui.Element) {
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
										emojiOpen.Set(false)
										if m := peekMemo(); m.Name != "" {
											a.toggleMemoReaction(m, em)
										}
									}).Children(func() {
										ui.Text(em).Style(s.FontSize(15))
									})
								}
							})
						}
					})
				}, ui.Placement{Align: s.End, Offset: 4})

				// 4. Edit pen button (kept alongside double-click!).
				ui.ButtonBase().Style(
					stIconBtnSm,
					s.Dynamic(func() s.Attr {
						if menuOpen.Get() || emojiOpen.Get() {
							return s.Opacity(1)
						}
						return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
					}),
				).
					Label(a.trFn("memo.edit")).
					Tooltip(a.trFn("memo.edit")).
					OnClick(func() {
						if m := peekMemo(); m.Name != "" {
							a.openEditMemoEditor(m)
						}
					}).
					Children(func() { ui.Icon(icEdit).Style(s.Size(13.5, 13.5)) })

				// 4b. Delete icon on hover in Calendar view (asks for confirmation).
				ui.Show(func() bool { return a.activeNav.Get() == navCalendar }, func() {
					ui.ButtonBase().Style(
						stIconBtnSm,
						s.Dynamic(func() s.Attr {
							if menuOpen.Get() || emojiOpen.Get() {
								return s.Of(s.Opacity(1), s.Hover(s.Background(colDangerSoft), s.TextColor(colDanger)))
							}
							return s.Of(
								s.Opacity(0),
								s.GroupHover(s.Opacity(1)),
								s.Hover(s.Background(colDangerSoft), s.TextColor(colDanger)),
							)
						}),
					).
						Label(a.trFn("memo.delete")).
						Tooltip(a.trFn("memo.delete")).
						OnClick(func() {
							if m := peekMemo(); m.Name != "" {
								a.confirmDeleteMemo(m)
							}
						}).
						Children(func() { ui.Icon(icTrash).Style(s.Size(13, 13)) })
				})

				// 5. More '...' popover menu.
				ui.ButtonBase().Style(
					stIconBtnSm,
					s.Dynamic(func() s.Attr {
						if menuOpen.Get() || emojiOpen.Get() {
							return s.Opacity(1)
						}
						return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
					}),
				).
					Label(a.trFn("memo.more")).
					PopoverMenuButton(buildCardMenu, ui.PopoverMenuButtonOptions{
						Placement: ui.Placement{Align: s.End, Offset: 4},
						Open:      menuOpen,
					}).
					Children(func() { ui.Icon(icMore).Style(s.Size(13, 13)) })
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

		// Footer row: Emoji Reactions + Tags (clean inline pills).
		ui.Show(func() bool {
			m := findMemo()
			return len(m.Reactions) > 0 || len(m.Tags) > 0 || len(memos.ExtractTags(m.Content)) > 0
		}, func() {
			ui.Dynamic(func() {
				m := findMemo()
				groups := groupReactions(m.Reactions, a.currentUser.Get().Name)
				tags := m.Tags
				if len(tags) == 0 {
					tags = memos.ExtractTags(m.Content)
				}
				todoT := memos.SanitizeTag(a.todoTag.Get())
				doneT := memos.SanitizeTag(a.doneTag.Get())

				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.PaddingTop(4)).Children(func() {
					// Emoji reaction pills (click to toggle!).
					for _, g := range groups {
						grp := g
						ui.ButtonBase().Style(
							s.Height(24),
							s.Padding(0, 8),
							s.Radius(12),
							s.Align(s.Center),
							s.Gap(4),
							s.Cursor(s.CursorPointer),
							s.BorderWidth(1),
							s.Dynamic(func() s.Attr {
								if grp.Mine {
									return s.Of(s.Background(colFlatHover), s.BorderColor(colBorderHover))
								}
								return s.Of(s.Background(colFlatFace), s.BorderColor(colTransparent), s.Hover(s.Background(colFlatHover)))
							}),
						).Label(grp.Emoji).OnClick(func() {
							if cur := peekMemo(); cur.Name != "" {
								a.toggleMemoReaction(cur, grp.Emoji)
							}
						}).Children(func() {
							ui.Text(grp.Emoji).Style(s.FontSize(12.5))
							ui.Text(fmt.Sprintf("%d", grp.Count)).Style(s.FontSize(11), s.TextColor(colTextMuted))
						})
					}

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
