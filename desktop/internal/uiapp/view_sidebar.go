package uiapp

import (
	"fmt"
	"math"
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"caca/internal/memos"
)

func (a *appModel) sidebarView(progress *ui.Animated) {
	c := ui.Current()
	bar := c.TitleBar()

	outer := ui.Row().Style(
		s.Width(func() s.Length {
			w := float32(math.Round(float64(progress.Get() * a.sidebarWidth.Get())))
			return s.Px(w)
		}),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Overflow(s.ClipX),
		s.Position(s.Relative),
	)

	outer.Children(func() {
		ui.Column().Style(
			s.Width(func() s.Length { return s.Px(a.sidebarWidth.Get()) }),
			s.Shrink(0),
			s.Height(s.Fill),
			s.Opacity(func() float32 { return 0.35 + 0.65*progress.Get() }),
		).Children(func() {
			// Sidebar top bar: ONLY collapse button (no duplicate '+' button!).
			ui.Row().DragWindow().Style(
				s.Height(topBar),
				s.Shrink(0),
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(6),
				s.Dynamic(func() s.Attr {
					tb := bar.Get()
					return s.Padding(0, 10, 0, leadX(tb))
				}),
			).Children(func() {
				if runtime.GOOS != "darwin" {
					if bmp := getLogoBitmap(); bmp != nil {
						ui.Image(bmp).Style(s.Size(22, 22), s.Radius(5), s.Shrink(0))
					}
					ui.Text("Caca").Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(colText))
				}
				ui.Spacer()
				ui.ButtonBase().Style(stIconBtn).
					Label(a.trFn("nav.refresh")).
					Tooltip(a.trFn("nav.refresh")).
					Disabled(func() bool { return a.s3Syncing.Get() || a.memosLoading.Get() }).
					OnClick(a.manualRefresh).
					Children(func() {
						ui.Show(
							func() bool { return a.s3Syncing.Get() || a.memosLoading.Get() },
							func() { a.pixelSpinner(2.5) },
							func() { ui.Icon(icRefresh).Style(s.Size(14, 14)) },
						)
					})
				iconButton(icSidebar, 15, a.trFn("nav.hideSidebar"), stIconBtn, a.toggleSidebar)
			})

			// Scrollable navigation body (Sunbeam proximity: 20px between groups, zero divider lines).
			ui.ScrollView().Style(
				s.Grow(1),
				s.MinHeight(0),
				s.Width(s.Fill),
			).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(2, 10, 12, 10),
					s.Gap(20),
				).Children(func() {
					// Group 1: Calendar (default) & Timeline.
					ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
						a.sidebarNavButton(navCalendar, "nav.calendar", icCalendar)
						a.sidebarNavButton(navTimeline, "nav.timeline", icTimeline)
					})

					// Group 2: Custom Views.
					ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(0, 4, 2, 10),
							s.Align(s.Center),
						).Children(func() {
							ui.Text(a.trFn("nav.views")).Style(
								s.FontSize(11.5),
								s.FontWeight(s.Medium),
								s.TextColor(colTextFaint),
							)
							ui.Spacer()
							iconButton(icPlus, 13, a.trFn("nav.newView"), stIconBtnSm, a.openCreateViewModal)
						})

						ui.For(a.memoViews, func(v memos.MemoView) string { return v.Name }, func(initial memos.MemoView) {
							a.sidebarViewRow(initial.Name)
						})
					})

					// Group 3: Tags (only shown when user has tags).
					ui.Show(func() bool { return len(a.tagStats.Get()) > 0 }, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
							ui.Text(a.trFn("nav.tags")).Style(
								s.FontSize(11.5),
								s.FontWeight(s.Medium),
								s.TextColor(colTextFaint),
								s.Padding(0, 4, 2, 10),
							)
							ui.For(a.tagStats, func(ts tagStat) string { return ts.Name }, func(initial tagStat) {
								a.sidebarTagRow(initial.Name)
							})
						})
					})
				})
			})

			// Minimal footer: dot-matrix Caca icon + username + optional update pill + Settings gear.
			ui.Row().Style(
				s.Height(40),
				s.Shrink(0),
				s.Width(s.Fill),
				s.Padding(0, 10, 8, 12),
				s.Align(s.Center),
				s.Gap(6),
			).Children(func() {
				if bmp := getLogoBitmap(); bmp != nil {
					ui.Image(bmp).Style(s.Size(20, 20), s.Radius(5), s.Shrink(0))
				}
				ui.Text(func() string { return a.currentUser.Get().DisplayLabel() }).Style(
					s.Grow(1),
					s.MinWidth(0),
					s.FontSize(12.5),
					s.TextColor(colTextMuted),
					s.SingleLine(true),
				)
				ui.Show(
					func() bool { return a.updateResult.Get().HasUpdate },
					func() {
						ui.ButtonBase().Style(
							s.Height(22),
							s.Padding(0, 7, 0, 5),
							s.Radius(999),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Gap(3),
							s.Shrink(0),
							s.Cursor(s.CursorPointer),
							s.Dynamic(func() s.Attr {
								return s.Of(
									s.Background(a.accentSoft()),
									s.TextColor(a.accentInk()),
									s.Hover(
										s.Background(a.accentColor()),
										s.TextColor(a.accentFG()),
									),
								)
							}),
						).
							Label(func() string {
								return a.trf("about.foundUpdate", a.updateResult.Get().LatestVersion)
							}).
							Tooltip(func() string {
								return a.trf("about.foundUpdate", a.updateResult.Get().LatestVersion)
							}).
							OnClick(func() {
								a.settingsTab.Set("about")
								a.settingsOpen.Set(true)
							}).
							Children(func() {
								ui.Icon(icArrowUp).Style(s.Size(10.5, 10.5), s.Shrink(0))
								ui.Text(func() string {
									return "v" + a.updateResult.Get().LatestVersion
								}).Style(
									s.Font(colMonoFont),
									s.FontSize(10.5),
									s.FontWeight(s.Semibold),
									s.SingleLine(true),
								)
							})
					},
				)
				iconButton(icSettings, 15, a.trFn("nav.settings"), stIconBtn, func() {
					a.settingsOpen.Set(true)
				})
			})
		})

		// Resizable right edge handle.
		var dragStartX float32
		var dragStartW float32
		dragging := false
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0),
			s.Bottom(0),
			s.Right(0),
			s.Width(5),
			s.Cursor(s.CursorResizeEW),
		).OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				if ev.Clicks >= 2 {
					a.persistSidebarWidth(224)
					return
				}
				dragging = true
				dragStartX = ev.Window.X
				dragStartW = a.sidebarWidth.Peek()
			case ui.PointerMove:
				if dragging {
					next := dragStartW + (ev.Window.X - dragStartX)
					next = min(max(next, 180), 320)
					a.sidebarWidth.Set(float32(math.Round(float64(next))))
				}
			case ui.PointerRelease, ui.PointerCancel:
				if dragging {
					dragging = false
					a.persistSidebarWidth(a.sidebarWidth.Peek())
				}
			}
		})
	})
}

func (a *appModel) sidebarNavButton(kind navKind, labelKey string, icon *ui.SVG) {
	selected := ui.NewMemo(func() bool {
		return !a.editorOpen.Get() && a.activeNav.Get() == kind
	})

	ui.ButtonBase().Style(
		s.Width(s.Fill),
		s.Height(32),
		s.Padding(0, 10, 0, 8),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Gap(7),
		s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if selected.Get() {
				return s.Of(
					s.Background(colFlatThumb),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadow1}),
					s.TextColor(colText),
				)
			}
			return s.Of(
				s.Background(colTransparent),
				s.TextColor(colTextMuted),
				s.Hover(s.Background(colFlatFace), s.TextColor(colText)),
			)
		}),
	).Label(a.trFn(labelKey)).OnClick(func() { a.selectNav(kind) }).Children(func() {
		ui.Icon(icon).Style(
			s.Size(15, 15),
			s.Shrink(0),
			s.TextColor(func() s.Color {
				if selected.Get() {
					return colText
				}
				return colTextMuted
			}),
		)
		ui.Text(a.trFn(labelKey)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
	})
}

func (a *appModel) sidebarViewRow(viewName string) {
	findView := func() memos.MemoView {
		for _, v := range a.memoViews.Get() {
			if v.Name == viewName {
				return v
			}
		}
		return memos.MemoView{}
	}
	peekView := func() memos.MemoView {
		for _, v := range a.memoViews.Peek() {
			if v.Name == viewName {
				return v
			}
		}
		return memos.MemoView{}
	}
	selected := ui.NewMemo(func() bool {
		return !a.editorOpen.Get() && a.activeNav.Get() == navView && a.activeViewName.Get() == viewName
	})
	menuOpen := ui.NewSignal(false)

	buildMenu := func(menu *ui.Menu) {
		v := peekView()
		if v.Name == "" {
			return
		}
		menu.Item(a.trPeek("memo.edit")).OnClick(func() { a.openEditViewModal(v) })
		menu.Separator()
		menu.Item(a.trPeek("memo.delete")).Danger().OnClick(func() { a.confirmDeleteView(v) })
	}

	ui.Row().Group().Style(
		s.Width(s.Fill),
		s.Height(32),
		s.Padding(0, 4, 0, 8),
		s.Radius(8),
		s.Align(s.Center),
		s.Gap(7),
		s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if selected.Get() {
				return s.Of(
					s.Background(colFlatThumb),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadow1}),
				)
			}
			if menuOpen.Get() {
				return s.Background(colFlatFace)
			}
			return s.Of(s.Background(colTransparent), s.Hover(s.Background(colFlatFace)))
		}),
	).
		Tooltip(func() string { return findView().Filter }).
		OnClick(func() {
			if v := peekView(); v.Name != "" {
				a.selectView(v)
			}
		}).
		Children(func() {
			ui.Icon(icFilter).Style(
				s.Size(14, 14),
				s.Shrink(0),
				s.TextColor(func() s.Color {
					if selected.Get() {
						return colText
					}
					return colTextMuted
				}),
			)
			ui.Text(func() string { return findView().Title }).Style(
				s.Grow(1),
				s.MinWidth(0),
				s.FontSize(13),
				s.FontWeight(s.Medium),
				s.SingleLine(true),
				s.TextColor(func() s.Color {
					if selected.Get() {
						return colText
					}
					return colTextMuted
				}),
			)
			ui.ButtonBase().Style(
				stIconBtnSm,
				s.Shrink(0),
				s.Dynamic(func() s.Attr {
					if menuOpen.Get() {
						return s.Opacity(1)
					}
					return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
				}),
			).
				Label(a.trFn("memo.more")).
				PopoverMenuButton(buildMenu, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.End, Offset: 4},
					Open:      menuOpen,
				}).
				Children(func() { ui.Icon(icMore).Style(s.Size(13, 13)) })
		})
}

func (a *appModel) sidebarTagRow(tagName string) {
	selected := ui.NewMemo(func() bool {
		return !a.editorOpen.Get() && a.activeNav.Get() == navTag && a.activeTag.Get() == tagName
	})
	countMemo := ui.NewMemo(func() int {
		for _, ts := range a.tagStats.Get() {
			if ts.Name == tagName {
				return ts.Count
			}
		}
		return 0
	})

	ui.ButtonBase().Style(
		s.Width(s.Fill),
		s.Height(30),
		s.Padding(0, 10, 0, 8),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Gap(7),
		s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if selected.Get() {
				return s.Of(
					s.Background(colFlatThumb),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadow1}),
				)
			}
			return s.Of(s.Background(colTransparent), s.Hover(s.Background(colFlatFace)))
		}),
	).Label("#" + tagName).OnClick(func() { a.selectTag(tagName) }).Children(func() {
		ui.Icon(icHash).Style(
			s.Size(13, 13),
			s.Shrink(0),
			s.TextColor(func() s.Color {
				if selected.Get() {
					return colText
				}
				return colTextFaint
			}),
		)
		ui.Text(tagName).Style(
			s.Grow(1),
			s.MinWidth(0),
			s.FontSize(13),
			s.SingleLine(true),
			s.TextColor(func() s.Color {
				if selected.Get() {
					return colText
				}
				return colTextMuted
			}),
		)
		ui.Text(func() string {
			if n := countMemo.Get(); n > 0 {
				return fmt.Sprintf("%d", n)
			}
			return ""
		}).Style(s.FontSize(11.5), s.TextColor(colTextFaint), s.Shrink(0))
	})
}
