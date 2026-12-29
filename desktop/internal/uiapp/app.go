package uiapp

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"caca/internal/memos"
)

type Assets struct {
	Version         string
	LogoPNG         []byte
	TrayTemplatePNG []byte
	TrayWindowsPNG  []byte
}

var (
	appVersion      = "0.1.0"
	logoPNG         []byte
	trayTemplatePNG []byte
	trayWindowsPNG  []byte
)

func applyAssets(assets Assets) {
	if v := strings.TrimPrefix(strings.TrimSpace(assets.Version), "v"); v != "" {
		appVersion = v
	}
	if len(assets.LogoPNG) > 0 {
		logoPNG = assets.LogoPNG
	}
	if len(assets.TrayTemplatePNG) > 0 {
		trayTemplatePNG = assets.TrayTemplatePNG
	}
	if len(assets.TrayWindowsPNG) > 0 {
		trayWindowsPNG = assets.TrayWindowsPNG
	}
}

// Ginkgo / Sunbeam chrome geometry: traffic lights, sidebar topbar, and floating card header
// all align on barMid = 30.
const (
	barMid  = 30
	topBar  = 2 * barMid             // 60
	cardGap = 6                      // concentric inset: 18 - 6 = 12
	headerH = 2 * (barMid - cardGap) // 48
)

func leadX(tb ui.TitleBar) float32 {
	if runtime.GOOS == "darwin" {
		if tb.Left > 0 {
			return tb.Left + cardGap
		}
		return 82
	}
	return 14
}

func (a *appModel) view() {
	c := ui.Current()
	a.attachContext(c)

	ui.Shortcut(ui.Cmd, ui.KeyB, func() {
		if a.loggedIn.Peek() {
			a.toggleSidebar()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyN, func() {
		if a.loggedIn.Peek() && !a.editorOpen.Peek() {
			dayHint := ""
			if a.activeNav.Peek() == navCalendar {
				dayHint = a.calDay.Peek()
			}
			a.openNewMemoEditor(dayHint)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, func() {
		if a.loggedIn.Peek() && !a.editorOpen.Peek() {
			a.manualRefresh()
		}
	})

	ui.Show(
		a.loggedIn,
		func() { a.mainWorkspaceView() },
		func() { a.loginView() },
	)

	ui.ToastViewport(func(v ui.Element) {
		v.Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Right(0),
			s.Bottom(32),
			s.Align(s.Center),
		)
	})

	a.modalsView()
}

func (a *appModel) mainWorkspaceView() {
	c := ui.Current()
	bar := c.TitleBar()

	progress := ui.AnimateTo(func() float32 {
		if a.sidebarHidden.Get() {
			return 0
		}
		return 1
	}, sidebarMotion)

	type chromeMetrics struct {
		shown       float32
		sideW       float32
		mainPad     float32
		buttonsLeft float32
		headerPad   float32
	}
	chrome := ui.NewMemo(func() chromeMetrics {
		width := a.sidebarWidth.Get()
		p := min(max(progress.Get(), 0), 1)
		sideW := float32(math.Round(float64(width * p)))
		shown := sideW / width
		mainPad := float32(math.Round(float64(cardGap * (1 - shown))))
		tb := bar.Get()
		lead := leadX(tb)
		buttonsLeft := lead - (sideW + mainPad)
		hiddenX := lead + 38 // room for single sidebar-toggle button
		shownX := width + 20
		titleX := float32(math.Round(float64(hiddenX + (shownX-hiddenX)*shown)))
		return chromeMetrics{
			shown:       shown,
			sideW:       sideW,
			mainPad:     mainPad,
			buttonsLeft: buttonsLeft,
			headerPad:   titleX - sideW - mainPad,
		}
	})

	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(colCanvas),
		s.Align(s.Stretch),
		s.Overflow(s.Clip),
	).Children(func() {
		a.sidebarView(progress)

		// Floating rounded right card (Sunbeam concentric corners).
		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr {
				return s.Padding(cardGap, cardGap, cardGap, chrome.Get().mainPad)
			}),
		).Children(func() {
			ui.Column().Style(
				s.Grow(1),
				s.MinHeight(0),
				s.Width(s.Fill),
				s.Radius(12),
				s.Background(colCard),
				s.BorderWidth(1),
				s.BorderColor(colBorder),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow1}),
				s.Overflow(s.Clip),
			).Children(func() {
				// Dedicated Editor Page OR Browse Page (each owns its single clean 48px header).
				ui.Show(
					a.editorOpen,
					func() {
						a.editorPageView(func() float32 { return chrome.Get().headerPad }, func() float32 { return chrome.Get().buttonsLeft }, func() float32 { return chrome.Get().shown })
					},
					func() {
						a.browseHeaderView(func() float32 { return chrome.Get().headerPad }, func() float32 { return chrome.Get().buttonsLeft }, func() float32 { return chrome.Get().shown })
						ui.Show(
							func() bool { return a.activeNav.Get() == navCalendar },
							func() {
								ui.Show(
									a.calExpanded,
									func() { a.fullCalendarPageView() },
									func() { a.splitCalendarPageView() },
								)
							},
							func() { a.timelinePageView() },
						)
					},
				)
			})
		})
	})
}

func (a *appModel) browseHeaderView(headerPad, buttonsLeft, shown func() float32) {
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.Height(headerH),
		s.Shrink(0),
		s.Align(s.Center),
		s.Gap(10),
		s.Position(s.Relative),
		s.Dynamic(func() s.Attr {
			right := float32(14)
			if runtime.GOOS != "darwin" {
				right = 8
			}
			return s.Padding(0, right, 0, headerPad())
		}),
	).Children(func() {
		// Reveal single sidebar toggle when sidebar is hidden.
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

		// Say it once: single concise title for the active screen.
		ui.Text(func() string {
			switch a.activeNav.Get() {
			case navCalendar:
				if a.calExpanded.Get() || a.calDay.Get() == "" {
					return a.trf("cal.monthFmt", a.calYear.Get(), a.calMonth.Get())
				}
				if d, err := time.ParseInLocation("2006-01-02", a.calDay.Get(), time.Local); err == nil {
					return a.trf("cal.dayFmt", int(d.Month()), d.Day())
				}
				return a.calDay.Get()
			case navTimeline:
				return a.tr("nav.timeline")
			case navTag:
				return "#" + a.activeTag.Get()
			case navView:
				vName := a.activeViewName.Get()
				for _, v := range a.memoViews.Get() {
					if v.Name == vName {
						return v.Title
					}
				}
				return a.tr("nav.views")
			default:
				return "Caca"
			}
		}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.SingleLine(true), s.Shrink(0))

		// Quiet count (hidden in expanded full-calendar mode).
		ui.Show(func() bool {
			if a.activeNav.Get() == navCalendar && a.calExpanded.Get() {
				return false
			}
			return len(a.memosList.Get()) > 0
		}, func() {
			ui.Text(func() string {
				return a.trf("feed.countFmt", len(a.memosList.Get()))
			}).Style(s.FontSize(12), s.TextColor(colTextFaint), s.SingleLine(true), s.Shrink(0))
		})

		// Month navigation controls when in Expanded Full Calendar mode.
		ui.Show(func() bool { return a.activeNav.Get() == navCalendar && a.calExpanded.Get() }, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(2), s.MarginLeft(4), s.Shrink(0)).Children(func() {
				ui.ButtonBase().Style(
					s.Height(24),
					s.Padding(0, 7),
					s.Radius(6),
					s.Align(s.Center),
					s.TextColor(colTextMuted),
					s.FontSize(12),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(colFlatFace), s.TextColor(colText)),
				).Label(a.trFn("cal.today")).OnClick(a.jumpCalendarToday).Children(func() {
					ui.Text(a.trFn("cal.today"))
				})
				iconButton(icChevLeft, 14, a.trFn("cal.prevMonth"), stIconBtnSm, func() { a.shiftCalendarMonth(-1) })
				iconButton(icChevRight, 14, a.trFn("cal.nextMonth"), stIconBtnSm, func() { a.shiftCalendarMonth(1) })
			})
		})

		ui.Spacer()

		// Collapse full-calendar button when expanded.
		ui.Show(func() bool { return a.activeNav.Get() == navCalendar && a.calExpanded.Get() }, func() {
			iconButton(icCollapse, 15, a.trFn("cal.collapse"), stIconBtn, func() {
				a.setCalendarExpanded(false)
			})
		})

		// Subtle flat search input.
		ui.Row().Style(
			s.Width(168),
			s.Height(29),
			s.Padding(0, 8),
			s.Radius(7),
			s.Background(colFlatFace),
			s.Align(s.Center),
			s.Gap(6),
			s.Shrink(0),
		).Children(func() {
			ui.Icon(icSearch).Style(s.Size(13, 13), s.TextColor(colTextFaint), s.Shrink(0))
			in := ui.TextInputBase(a.searchQuery).
				Placeholder(a.trFn("header.search")).
				OnSubmit(func() {
					if a.activeNav.Peek() == navCalendar && a.calExpanded.Peek() {
						a.loadMonthMemos()
					} else {
						a.loadMemos(false)
					}
				})
			in.Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Height(26),
				s.Padding(0),
				s.Background(colTransparent),
				s.BorderWidth(0),
				s.FontSize(12.5),
				s.TextColor(colText),
			)
			ui.Show(func() bool { return a.searchQuery.Get() != "" }, func() {
				iconButton(icClose, 12, a.trFn("header.clearSearch"), stIconBtnSm, func() {
					a.searchQuery.Set("")
					if a.activeNav.Peek() == navCalendar && a.calExpanded.Peek() {
						a.loadMonthMemos()
					} else {
						a.loadMemos(false)
					}
				})
			})
		})

		// THE SINGLE PRIMARY ACTION ON THE ENTIRE SCREEN (Sunbeam optical icon spacing: 8px left, 12px right).
		ui.ButtonBase().Style(a.primaryBtnStyle(), s.Padding(0, 12, 0, 8), s.Shrink(0)).
			Label(a.trFn("header.new")).
			OnClick(func() {
				dayHint := ""
				if a.activeNav.Peek() == navCalendar {
					dayHint = a.calDay.Peek()
				}
				a.openNewMemoEditor(dayHint)
			}).
			Children(func() {
				ui.Icon(icPlus).Style(s.Size(14, 14), s.TextColor(a.accentFG))
				ui.Text(a.trFn("header.new"))
			})

		if runtime.GOOS != "darwin" {
			a.windowControlButtons()
		}
	})
}

func (a *appModel) windowControlButtons() {
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Shrink(0), s.MarginLeft(4)).Children(func() {
		winCtrlBtn := s.Of(
			s.Width(26),
			s.Height(24),
			s.Radius(6),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.TextColor(colTextMuted),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(colFlatHover), s.TextColor(colText)),
			s.Pressed(s.Background(colFlatPressed)),
		)
		winCloseBtn := s.Of(
			s.Width(26),
			s.Height(24),
			s.Radius(6),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.TextColor(colTextMuted),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(colDanger), s.TextColor(colWhite)),
			s.Pressed(s.Background(colDanger), s.TextColor(colWhite), s.Opacity(0.88)),
		)
		iconButton(icWinMin, 12, a.trFn("win.minimize"), winCtrlBtn, func() {
			a.mu.Lock()
			w := a.win
			a.mu.Unlock()
			if w != nil {
				w.Minimize()
			}
		})
		ui.ButtonBase().Style(winCtrlBtn).
			Label(func() string {
				if a.winMaximized.Get() {
					return a.tr("win.restore")
				}
				return a.tr("win.maximize")
			}).
			OnClick(func() {
				a.mu.Lock()
				w := a.win
				a.mu.Unlock()
				if w != nil {
					w.ToggleMaximize()
				}
			}).
			Children(func() {
				ui.Show(
					a.winMaximized,
					func() { ui.Icon(icWinRestore).Style(s.Size(11, 11)) },
					func() { ui.Icon(icWinMax).Style(s.Size(11, 11)) },
				)
			})
		iconButton(icClose, 12, a.trFn("common.close"), winCloseBtn, func() {
			a.mu.Lock()
			w := a.win
			a.mu.Unlock()
			if w != nil {
				w.Close()
			}
		})
	})
}

func Run(assets Assets) {
	applyAssets(assets)
	debug.SetGCPercent(50)

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	configDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || configDir == "" {
		home, _ := os.UserHomeDir()
		configDir = filepath.Join(home, ".caca")
	}
	store, err := memos.NewStore(configDir)
	if err != nil {
		log.Fatal(err)
	}

	app := newAppModel(store)
	defer app.close()

	// mygo dispatches OnSecondInstance via App.WhenReady on the main UI thread.
	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		app.showMainWindow()
	})

	mygo.App.WhenReady(func() {
		switch app.themeMode.Peek() {
		case "dark":
			mygo.Theme.SetSource(mygo.ThemeDark)
		case "light":
			mygo.Theme.SetSource(mygo.ThemeLight)
		default:
			mygo.Theme.SetSource(mygo.ThemeSystem)
		}

		opts := mygo.WindowOptions{
			Title:             "Caca",
			Width:             1120,
			Height:            740,
			MinWidth:          760,
			MinHeight:         500,
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    headerH,
			HideWindowButtons: runtime.GOOS != "darwin",
			BackgroundColor:   "light-dark(#f3f0e9, #141210)",
			StateKey:          "main",
			Content:           ui.View(app.view),
		}
		if runtime.GOOS == "darwin" {
			opts.TitleBarStyle = mygo.TitleBarHiddenInset
			opts.TitleBarHeight = topBar
			opts.TrafficLightPosition = &mygo.Point{X: 18, Y: barMid - 7}
		}
		win := mygo.NewWindow(opts)
		app.setAppReady()
		app.attachWindow(win)
		app.rebuildTrayMenu()
		app.syncTrayVisibility()

		win.OnClose(func(e *mygo.CloseEvent) {
			app.handleMainWindowClose(e)
		})
		win.OnFocus(func() {
			app.maybeAutoCheckUpdates()
		})
		mygo.App.OnActivate(func(visible bool) {
			if !visible {
				app.showMainWindow()
				return
			}
			app.maybeAutoCheckUpdates()
		})

		if len(logoPNG) > 0 && runtime.GOOS != "darwin" {
			_ = win.SetIcon(logoPNG)
		}

		if runtime.GOOS != "darwin" {
			app.winMaximized.Set(win.IsMaximized())
			win.OnMaximize(func() { app.post(func() { app.winMaximized.Set(true) }) })
			win.OnUnmaximize(func() { app.post(func() { app.winMaximized.Set(false) }) })
			win.OnRestore(func() { app.post(func() { app.winMaximized.Set(win.IsMaximized()) }) })
		}

		// Register global Quick Capture shortcut ONLY if the user has configured one (disabled by default).
		if acc := strings.TrimSpace(app.quickShortcut.Peek()); acc != "" {
			_ = app.applyGlobalShortcut(acc)
		}
		mygo.App.OnQuit(func() {
			mygo.GlobalShortcut.UnregisterAll()
			app.mu.Lock()
			tr := app.tray
			app.tray = nil
			app.mu.Unlock()
			if tr != nil {
				tr.Destroy()
			}
		})

		app.tryAutoLogin()
		app.scheduleStartupUpdateCheck()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// suppress unused fmt import if not hit directly
var _ = fmt.Sprintf
