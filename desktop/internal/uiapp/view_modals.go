package uiapp

import (
	"context"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"caca/internal/memos"
)

func (a *appModel) modalsView() {
	a.viewModal()
	a.settingsModal()
	a.lightboxModal()
	a.confirmModal()
}

func (a *appModel) modalShell(open *ui.Signal[bool], width float32, title func() string, body func(), footer func()) {
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(
			s.Background(colOverlay),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(20),
		)
		panel.Style(
			s.Width(s.Px(width)),
			s.MaxWidth(s.Percent(92)),
			s.Radius(14),
			s.Background(colCard),
			s.BorderWidth(1),
			s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 40, Color: colModalShadow}),
			s.Overflow(s.Clip),
		)

		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(14, 16, 10, 18),
			s.Align(s.Center),
		).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText))
			ui.Spacer()
			iconButton(icClose, 15, a.trFn("common.close"), stIconBtnSm, func() { open.Set(false) })
		})

		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 18, 16, 18), s.Gap(12)).Children(body)

		if footer != nil {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(10, 18, 16, 18),
				s.Justify(s.End),
				s.Gap(8),
			).Children(footer)
		}
	})
}

// --- Custom Views CRUD ---

func (a *appModel) openCreateViewModal() {
	a.viewModalName.Set("")
	a.viewModalTitle.Set("")
	a.viewModalFilter.Set("")
	a.viewModalError.Set("")
	a.viewModalBusy.Set(false)
	a.viewModalOpen.Set(true)
}

func (a *appModel) openEditViewModal(v memos.MemoView) {
	a.viewModalName.Set(v.Name)
	a.viewModalTitle.Set(v.Title)
	a.viewModalFilter.Set(v.Filter)
	a.viewModalError.Set("")
	a.viewModalBusy.Set(false)
	a.viewModalOpen.Set(true)
}

func (a *appModel) submitViewModal() {
	if a.viewModalBusy.Peek() {
		return
	}
	title := strings.TrimSpace(a.viewModalTitle.Peek())
	filter := strings.TrimSpace(a.viewModalFilter.Peek())
	if title == "" || filter == "" {
		a.viewModalError.Set("请填写名称与筛选条件")
		return
	}

	editName := a.viewModalName.Peek()
	userName := a.currentUser.Peek().Name
	a.viewModalBusy.Set(true)
	a.viewModalError.Set("")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		var savedView memos.MemoView
		var err error
		if editName == "" {
			savedView, err = a.client.CreateMemoView(ctx, userName, memos.MemoView{
				Title:  title,
				Filter: filter,
			})
		} else {
			savedView, err = a.client.UpdateMemoView(ctx, memos.MemoView{
				Name:   editName,
				Title:  title,
				Filter: filter,
			}, []string{"title", "filter"})
		}
		a.post(func() {
			a.viewModalBusy.Set(false)
			if err != nil {
				a.viewModalError.Set(err.Error())
				return
			}
			a.viewModalOpen.Set(false)
			a.toast(a.trPeek("view.saved"))
			a.refreshAll()
			a.cloudSyncViewAsync(savedView)
		})
	}()
}

func (a *appModel) confirmDeleteView(v memos.MemoView) {
	a.openConfirm(
		a.trPeek("view.delete"),
		a.trfPeek("view.deleteMsg", v.Title),
		a.trPeek("memo.delete"),
		true,
		func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				err := a.client.DeleteMemoView(ctx, v.Name)
				a.post(func() {
					if err != nil {
						a.toast(err.Error())
						return
					}
					if a.activeNav.Peek() == navView && a.activeViewName.Peek() == v.Name {
						a.selectNav(navCalendar)
					}
					a.toast(a.trPeek("view.deleted"))
					a.loadStatsAndViews()
					a.cloudDeleteViewAsync(v.Name)
				})
			}()
		},
	)
}

func (a *appModel) viewModal() {
	a.modalShell(a.viewModalOpen, 420, func() string {
		if a.viewModalName.Get() == "" {
			return a.tr("view.newTitle")
		}
		return a.tr("view.editTitle")
	}, func() {
		tableCard(func() {
			formRow(a.trFn("view.name"), false, func(setFocus func(bool)) {
				in := ui.TextInputBase(a.viewModalTitle).
					Placeholder(a.trFn("view.namePH")).
					OnSubmit(a.submitViewModal)
				in.Style(stBorderlessInput).AutoFocus().OnFocus(setFocus)
			})
			formRow(a.trFn("view.filter"), true, func(setFocus func(bool)) {
				in := ui.TextInputBase(a.viewModalFilter).
					Placeholder(`"personal" in tags`).
					OnSubmit(a.submitViewModal)
				in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12)).OnFocus(setFocus)
			})
		})
		errorBanner(a.viewModalError)
	}, func() {
		ui.ButtonBase().Style(stFlatBtn).Label(a.trFn("common.cancel")).
			OnClick(func() { a.viewModalOpen.Set(false) }).
			Children(func() { ui.Text(a.trFn("common.cancel")) })
		ui.ButtonBase().Style(a.primaryBtnStyle()).Disabled(a.viewModalBusy).Label(a.trFn("view.save")).
			OnClick(a.submitViewModal).
			Children(func() {
				ui.Show(a.viewModalBusy, func() { a.pixelSpinnerOnPrimary(3) })
				ui.Text(a.trFn("view.save"))
			})
	})
}

// --- Settings Modal (Left Sidebar: 通用 / 语言 / 外观 / 备份 / 关于) ---

func (a *appModel) settingsModal() {
	ui.DialogBase(a.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(
			s.Background(colOverlay),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(20),
		)
		panel.Style(
			s.Width(600),
			s.Height(484),
			s.MaxWidth(s.Percent(92)),
			s.Radius(16),
			s.Background(colCard),
			s.BorderWidth(1),
			s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 16, Blur: 44, Color: colModalShadow}),
			s.Overflow(s.Clip),
		)

		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			// Left navigation sidebar.
			ui.Column().Style(
				s.Width(152),
				s.Shrink(0),
				s.Height(s.Fill),
				s.Background(colCanvas),
				s.BorderWidth(0, 1, 0, 0),
				s.BorderColor(colBorder),
				s.Padding(14, 10),
				s.Gap(8),
			).Children(func() {
				ui.Text(a.trFn("settings.title")).Style(
					s.FontSize(12),
					s.FontWeight(s.Semibold),
					s.TextColor(colTextFaint),
					s.PaddingLeft(8),
				)
				ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
					a.settingsNavItem("general", "settings.general", icSettings)
					a.settingsNavItem("language", "settings.language", icGlobe)
					a.settingsNavItem("appearance", "settings.appearance", icPalette)
					a.settingsNavItem("ai", "settings.ai", icSparkles)
					a.settingsNavItem("backup", "settings.backup", icCloud)
					a.settingsNavItem("about", "settings.about", icInfo)
				})
			})

			// Right content column.
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(colCard)).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Height(46),
					s.Shrink(0),
					s.Padding(0, 14, 0, 20),
					s.Align(s.Center),
				).Children(func() {
					ui.Text(func() string {
						switch a.settingsTab.Get() {
						case "language":
							return a.tr("settings.language")
						case "appearance":
							return a.tr("settings.appearance")
						case "ai":
							return a.tr("settings.ai")
						case "backup":
							return a.tr("settings.backup")
						case "about":
							return a.tr("settings.about")
						default:
							return a.tr("settings.general")
						}
					}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText))
					ui.Spacer()
					iconButton(icClose, 15, a.trFn("common.close"), stIconBtnSm, func() { a.settingsOpen.Set(false) })
				})

				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(6, 20, 20, 20), s.Gap(14)).Children(func() {
						ui.Show(func() bool { return a.settingsTab.Get() == "general" }, func() { a.settingsGeneralTab() })
						ui.Show(func() bool { return a.settingsTab.Get() == "language" }, func() { a.settingsLanguageTab() })
						ui.Show(func() bool { return a.settingsTab.Get() == "appearance" }, func() { a.settingsAppearanceTab() })
						ui.Show(func() bool { return a.settingsTab.Get() == "ai" }, func() { a.settingsAITab() })
						ui.Show(func() bool { return a.settingsTab.Get() == "backup" }, func() { a.settingsBackupTab() })
						ui.Show(func() bool { return a.settingsTab.Get() == "about" }, func() { a.settingsAboutTab() })
					})
				})
			})
		})
	})
}

func (a *appModel) settingsNavItem(id, labelKey string, icon *ui.SVG) {
	selected := ui.NewMemo(func() bool { return a.settingsTab.Get() == id })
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
	).Label(a.trFn(labelKey)).OnClick(func() { a.settingsTab.Set(id) }).Children(func() {
		ui.Icon(icon).Style(
			s.Size(14, 14),
			s.Shrink(0),
			s.TextColor(func() s.Color {
				if selected.Get() {
					return colText
				}
				return colTextMuted
			}),
		)
		ui.Text(a.trFn(labelKey)).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
	})
}

func maskToken(tok string) string {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return "—"
	}
	if len(tok) <= 12 {
		return "••••••"
	}
	return tok[:10] + "••••" + tok[len(tok)-4:]
}

func (a *appModel) settingsGeneralTab() {
	tableCard(func() {
		staticInfoRow(a.trFn("login.url"), false, func() string { return a.serverURL.Get() }, true)
		staticInfoRow(a.trFn("login.token"), true, func() string { return maskToken(a.loginToken.Get()) }, true)
		staticInfoRow(a.trFn("login.user"), true, func() string { return a.currentUser.Get().DisplayLabel() }, false)
	})

	// Configurable status tags written when clicking Todo / Done icons on memos.
	tableCard(func() {
		formRow(a.trFn("settings.todoTag"), false, func(setFocus func(bool)) {
			in := ui.TextInputBase(a.todoTag).
				Placeholder("todo").
				OnSubmit(a.persistConfig)
			in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12.5)).OnFocus(func(f bool) {
				setFocus(f)
				if !f {
					a.persistConfig()
				}
			})
		})
		formRow(a.trFn("settings.doneTag"), true, func(setFocus func(bool)) {
			in := ui.TextInputBase(a.doneTag).
				Placeholder("done").
				OnSubmit(a.persistConfig)
			in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12.5)).OnFocus(func(f bool) {
				setFocus(f)
				if !f {
					a.persistConfig()
				}
			})
		})
	})

	// Global Quick Capture shortcut (disabled by default until configured).
	tableCard(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(40),
			s.Padding(0, 10, 0, 12),
			s.Align(s.Center),
			s.Gap(10),
		).Children(func() {
			ui.Text(a.trFn("settings.quickShortcut")).Style(s.Width(60), s.Shrink(0), s.FontSize(12.5), s.TextColor(colTextMuted), s.SingleLine(true))

			var recBtn ui.Element
			recBtn = ui.ButtonBase().Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Height(28),
				s.Padding(0, 9),
				s.Radius(6),
				s.Align(s.Center),
				s.Justify(s.Start),
				s.Cursor(s.CursorPointer),
				s.BorderWidth(1),
				s.Dynamic(func() s.Attr {
					if a.quickShortcutRecording.Get() {
						return s.Of(
							s.Background(a.accentSoft()),
							s.BorderColor(a.accentColor()),
						)
					}
					return s.Of(
						s.Background(colFlatFace),
						s.BorderColor(colTransparent),
						s.Hover(s.Background(colFlatHover)),
					)
				}),
			).
				Label(a.trFn("settings.quickShortcut")).
				OnClick(func() {
					a.quickShortcutErr.Set("")
					a.pauseGlobalShortcut()
					a.quickShortcutRecording.Set(true)
					recBtn.Focus()
				}).
				OnFocus(func(f bool) {
					if !f && a.quickShortcutRecording.Peek() {
						a.quickShortcutRecording.Set(false)
						a.resumeGlobalShortcut()
					}
				}).
				OnKey(func(ev ui.KeyEvent) bool {
					if !a.quickShortcutRecording.Peek() {
						return false
					}
					if ev.Key == ui.KeyEscape {
						a.quickShortcutRecording.Set(false)
						a.resumeGlobalShortcut()
						return true
					}
					if (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && ev.Mods == 0 {
						a.quickShortcutRecording.Set(false)
						_ = a.applyGlobalShortcut("")
						return true
					}
					if acc := keyEventToAccelerator(ev); acc != "" {
						a.quickShortcutRecording.Set(false)
						_ = a.applyGlobalShortcut(acc)
						return true
					}
					return true
				}).
				Children(func() {
					ui.Text(func() string {
						if a.quickShortcutRecording.Get() {
							return a.tr("settings.shortcutPress")
						}
						if acc := strings.TrimSpace(a.quickShortcut.Get()); acc != "" {
							return formatAcceleratorLabel(acc)
						}
						return a.tr("settings.shortcutOff")
					}).Style(
						s.SingleLine(true),
						s.Dynamic(func() s.Attr {
							if a.quickShortcutRecording.Get() {
								return s.Of(s.FontSize(12), s.TextColor(a.accentColor()), s.FontWeight(s.Medium))
							}
							if strings.TrimSpace(a.quickShortcut.Get()) != "" {
								return s.Of(s.Font(colMonoFont), s.FontSize(12), s.TextColor(colText), s.FontWeight(s.Medium))
							}
							return s.Of(s.FontSize(12), s.TextColor(colTextFaint))
						}),
					)
				})

			ui.Show(func() bool { return strings.TrimSpace(a.quickShortcut.Get()) != "" }, func() {
				iconButton(icClose, 12, a.trFn("settings.shortcutClear"), stIconBtnSm, func() {
					a.quickShortcutRecording.Set(false)
					_ = a.applyGlobalShortcut("")
				})
			})
		})
	})

	ui.Show(func() bool { return a.quickShortcutErr.Get() != "" }, func() {
		ui.Text(a.quickShortcutErr).Style(s.FontSize(11.5), s.TextColor(colDanger))
	})

	// Window close behavior radio group (macOS: 3-way menu bar / Dock / close; Windows: 2-way tray / close).
	tableCard(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(10, 12),
			s.Align(s.Start),
			s.Gap(10),
		).Children(func() {
			ui.Text(a.trFn("settings.closeTitle")).Style(
				s.Width(60),
				s.Shrink(0),
				s.PaddingTop(3),
				s.FontSize(12.5),
				s.TextColor(colTextMuted),
				s.SingleLine(true),
			)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				if runtime.GOOS == "darwin" {
					a.settingsRadioRow("settings.closeTrayMac", "tray")
					a.settingsRadioRow("settings.closeDockMac", "dock")
					a.settingsRadioRow("settings.closeQuitWin", "quit")
				} else {
					a.settingsRadioRow("settings.closeTrayWin", "tray")
					a.settingsRadioRow("settings.closeQuitWin", "quit")
				}
			})
		})
	})

	ui.Row().Style(s.Width(s.Fill), s.PaddingTop(2)).Children(func() {
		ui.ButtonBase().Style(stFlatBtn, s.Padding(0, 12, 0, 9)).
			Label(a.trFn("settings.logout")).
			OnClick(a.signOut).
			Children(func() {
				ui.Icon(icLogOut).Style(s.Size(14, 14), s.TextColor(colDanger))
				ui.Text(a.trFn("settings.logout"))
			})
	})
}

func (a *appModel) settingsRadioRow(labelKey, value string) {
	selected := ui.NewMemo(func() bool { return a.closeAction.Get() == value })
	ui.ButtonBase().Style(
		s.Width(s.Fill),
		s.Height(26),
		s.Padding(0, 6),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Gap(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colFlatFace)),
	).
		Label(a.trFn(labelKey)).
		OnClick(func() { a.setCloseAction(value) }).
		Children(func() {
			ui.Box().Style(
				s.Size(15, 15),
				s.Radius(8),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.BorderWidth(1.4),
				s.Shrink(0),
				s.Dynamic(func() s.Attr {
					if selected.Get() {
						return s.Of(s.Background(colCard), s.BorderColor(a.accentColor()))
					}
					return s.Of(s.Background(colCard), s.BorderColor(colBorderHover))
				}),
			).Children(func() {
				ui.Show(selected, func() {
					ui.Box().Style(s.Size(7, 7), s.Radius(4), s.Background(a.accentColor))
				})
			})
			ui.Text(a.trFn(labelKey)).Style(s.FontSize(12.5), s.TextColor(colText), s.SingleLine(true))
		})
}

func (a *appModel) settingsAITab() {
	tableCard(func() {
		formRow(a.trFn("ai.endpoint"), false, func(setFocus func(bool)) {
			in := ui.TextInputBase(a.aiEndpoint).
				Placeholder("https://api.deepseek.com/v1").
				OnSubmit(a.persistConfig)
			in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12)).OnFocus(func(f bool) {
				setFocus(f)
				if !f {
					a.persistConfig()
				}
			})
		})
		formRow(a.trFn("ai.model"), true, func(setFocus func(bool)) {
			in := ui.TextInputBase(a.aiModel).
				Placeholder("deepseek-flash").
				OnSubmit(a.persistConfig)
			in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12)).OnFocus(func(f bool) {
				setFocus(f)
				if !f {
					a.persistConfig()
				}
			})
		})
		formRow(a.trFn("ai.apiKey"), true, func(setFocus func(bool)) {
			in := ui.TextInputBase(a.aiAPIKey).
				Password(func() bool { return !a.aiShowKey.Get() }).
				Placeholder(func() string {
					if h := strings.TrimSpace(a.aiKeyHint.Get()); h != "" {
						return h
					}
					return "sk-..."
				}).
				OnSubmit(a.persistConfig)
			in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12)).OnFocus(func(f bool) {
				setFocus(f)
				if !f {
					a.persistConfig()
				}
			})
			ui.ButtonBase().Style(stIconBtnSm).
				Label("toggle").
				OnClick(func() { a.aiShowKey.Set(!a.aiShowKey.Peek()) }).
				Children(func() {
					ui.Show(
						a.aiShowKey,
						func() { ui.Icon(icEyeOff).Style(s.Size(14, 14)) },
						func() { ui.Icon(icEye).Style(s.Size(14, 14)) },
					)
				})
		})
	})

	ui.Show(func() bool { return a.aiMsg.Get() != "" }, func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Padding(7, 10),
			s.Radius(8),
			s.Dynamic(func() s.Attr {
				if a.aiMsgOK.Get() {
					return s.Background(colStatusDoneBG)
				}
				return s.Background(colDangerSoft)
			}),
		).Children(func() {
			ui.Text(a.aiMsg).Style(
				s.FontSize(12),
				s.LineHeight(1.45),
				s.TextColor(func() s.Color {
					if a.aiMsgOK.Get() {
						return colStatusDone
					}
					return colDanger
				}),
			)
		})
	})

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.ButtonBase().Style(stFlatBtn).
			Label(a.trFn("ai.syncMemos")).
			OnClick(func() { a.loadMemosAISetting(true) }).
			Children(func() {
				ui.Icon(icRefresh).Style(s.Size(13, 13), s.TextColor(colTextMuted))
				ui.Text(a.trFn("ai.syncMemos"))
			})

		ui.Spacer()

		ui.ButtonBase().Style(stFlatBtn).
			Disabled(a.aiTesting).
			Label(a.trFn("ai.test")).
			OnClick(a.testAIConnection).
			Children(func() {
				ui.Show(a.aiTesting, func() { a.pixelSpinner(3) })
				ui.Text(func() string {
					if a.aiTesting.Get() {
						return a.tr("ai.testing")
					}
					return a.tr("ai.test")
				})
			})
	})
}

func staticInfoRow[L, V ui.StringValue](label L, topDivider bool, val V, mono bool) {
	if topDivider {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colBorder))
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Padding(0, 12), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(label).Style(s.Width(60), s.Shrink(0), s.FontSize(12.5), s.TextColor(colTextMuted), s.SingleLine(true))
		txt := ui.Text(val).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.TextColor(colText), s.SingleLine(true))
		if mono {
			txt.Style(s.Font(colMonoFont), s.FontSize(12))
		}
	})
}

func (a *appModel) settingsLanguageTab() {
	langs := []struct {
		code  string
		label string
	}{
		{"zh-CN", "简体中文"},
		{"zh-TW", "繁體中文"},
		{"en", "English"},
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for _, item := range langs {
			l := item
			selected := ui.NewMemo(func() bool { return a.language.Get() == l.code })
			ui.ButtonBase().Style(
				s.Width(s.Fill),
				s.Height(38),
				s.Padding(0, 12),
				s.Radius(9),
				s.Align(s.Center),
				s.Justify(s.Start),
				s.Cursor(s.CursorPointer),
				s.Dynamic(func() s.Attr {
					if selected.Get() {
						return s.Background(colFlatFace)
					}
					return s.Of(s.Background(colTransparent), s.Hover(s.Background(colFlatFace)))
				}),
			).Label(l.label).OnClick(func() { a.setLanguage(l.code) }).Children(func() {
				ui.Text(l.label).Style(
					s.Grow(1),
					s.FontSize(13),
					s.TextColor(colText),
					s.Dynamic(func() s.Attr {
						if selected.Get() {
							return s.FontWeight(s.Semibold)
						}
						return s.FontWeight(s.Regular)
					}),
				)
				ui.Show(selected, func() {
					ui.Icon(icCheck).Style(s.Size(15, 15), s.TextColor(colText))
				})
			})
		}
	})
}

func (a *appModel) settingsAppearanceTab() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(4, 0)).Children(func() {
		ui.Text(a.trFn("settings.theme")).Style(s.FontSize(13), s.TextColor(colText), s.Shrink(0))
		ui.Spacer()
		ui.Row().Style(s.Padding(3), s.Radius(8), s.Background(colFlatFace), s.Gap(2), s.Shrink(0)).Children(func() {
			a.themeSegBtn("system", "settings.system")
			a.themeSegBtn("dark", "settings.dark")
			a.themeSegBtn("light", "settings.light")
		})
	})

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(8, 0)).Children(func() {
		ui.Text(a.trFn("settings.accent")).Style(s.FontSize(13), s.TextColor(colText), s.Shrink(0))
		ui.Spacer()
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Shrink(0)).Children(func() {
			for _, sp := range accentPalette {
				spec := sp
				selected := ui.NewMemo(func() bool { return a.accentID.Get() == spec.ID })
				ui.ButtonBase().Style(
					s.Size(26, 26),
					s.Radius(13),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.BorderWidth(2),
					s.Dynamic(func() s.Attr {
						if selected.Get() {
							return s.BorderColor(colText)
						}
						return s.BorderColor(colTransparent)
					}),
				).
					Label(a.trFn(spec.LabelKey)).
					Tooltip(a.trFn(spec.LabelKey)).
					OnClick(func() { a.setAccentID(spec.ID) }).
					Children(func() {
						ui.Box().Style(
							s.Size(18, 18),
							s.Radius(9),
							s.Background(spec.Swatch),
						)
					})
			}
		})
	})
}

// settingsBackupTab configures S3-compatible object-level cloud sync (auto-prefills from Memos).
func (a *appModel) settingsBackupTab() {
	s3Row := func(labelKey string, topDiv bool, sig *ui.Signal[string], ph string, secret bool) {
		focused := ui.NewSignal(false)
		if topDiv {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colBorder))
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(38),
			s.Padding(0, 12),
			s.Align(s.Center),
			s.Gap(10),
			s.Dynamic(func() s.Attr {
				if focused.Get() {
					return s.Background(colFlatFace)
				}
				return s.Background(colTransparent)
			}),
		).Children(func() {
			ui.Text(a.trFn(labelKey)).Style(s.Width(76), s.Shrink(0), s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true))
			in := ui.TextInputBase(sig).
				Placeholder(ph).
				Password(secret).
				OnSubmit(a.persistConfig)
			in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12)).OnFocus(func(f bool) {
				focused.Set(f)
				if !f {
					a.persistConfig()
				}
			})
		})
	}

	ui.Text(a.trFn("backup.s3Title")).Style(
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.TextColor(colTextMuted),
		s.PaddingLeft(2),
	)

	tableCard(func() {
		s3Row("backup.endpoint", false, a.s3Endpoint, "https://xxx.r2.cloudflarestorage.com", false)
		s3Row("backup.region", true, a.s3Region, "auto", false)
		s3Row("backup.bucket", true, a.s3Bucket, "memos-cloud", false)
		s3Row("backup.prefix", true, a.s3Prefix, "caca-cloud", false)
		s3Row("backup.accessKey", true, a.s3AccessKey, "AKIA...", false)
		s3Row("backup.secretKey", true, a.s3SecretKey, "••••••••", true)
	})

	ui.Show(func() bool { return a.s3Msg.Get() != "" }, func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Padding(7, 10),
			s.Radius(8),
			s.Dynamic(func() s.Attr {
				if a.s3MsgOK.Get() {
					return s.Background(colStatusDoneBG)
				}
				return s.Background(colDangerSoft)
			}),
		).Children(func() {
			ui.Text(a.s3Msg).Style(
				s.FontSize(12),
				s.LineHeight(1.45),
				s.TextColor(func() s.Color {
					if a.s3MsgOK.Get() {
						return colStatusDone
					}
					return colDanger
				}),
			)
		})
	})

	ui.Show(func() bool { return a.s3LastSyncTime.Get() != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(a.trFn("backup.lastSync")).Style(s.FontSize(11.5), s.TextColor(colTextFaint))
			ui.Text(func() string {
				if sum := a.s3LastSyncSummary.Get(); sum != "" {
					return a.s3LastSyncTime.Get() + " · " + sum
				}
				return a.s3LastSyncTime.Get()
			}).Style(s.Font(colMonoFont), s.FontSize(11.5), s.TextColor(colTextMuted), s.SingleLine(true))
		})
	})

	s3Busy := func() bool { return a.s3Testing.Get() || a.s3Syncing.Get() || a.s3Restoring.Get() }

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(6)).Children(func() {
		ui.ButtonBase().Style(stFlatBtn, s.Padding(0, 9)).
			Disabled(s3Busy).
			Label(a.trFn("backup.syncMemos")).
			OnClick(func() { a.loadMemosStorageSetting(true) }).
			Children(func() {
				ui.Icon(icRefresh).Style(s.Size(12.5, 12.5), s.TextColor(colTextMuted))
				ui.Text(a.trFn("backup.syncMemos"))
			})

		ui.ButtonBase().Style(stFlatBtn, s.Padding(0, 9)).
			Disabled(s3Busy).
			Label(a.trFn("backup.test")).
			OnClick(a.testS3Backup).
			Children(func() {
				ui.Show(a.s3Testing, func() { a.pixelSpinner(3) })
				ui.Text(func() string {
					if a.s3Testing.Get() {
						return a.tr("backup.testing")
					}
					return a.tr("backup.test")
				})
			})

		ui.Spacer()

		ui.ButtonBase().Style(
			stFlatBtn,
			s.Padding(0, 10),
			s.Hover(s.Background(colDangerSoft), s.TextColor(colDanger)),
		).
			Disabled(s3Busy).
			Label(a.trFn("backup.restore")).
			Tooltip(a.trFn("backup.restoreMsg")).
			OnClick(a.confirmRestoreFromS3).
			Children(func() {
				ui.Show(a.s3Restoring, func() { a.pixelSpinner(3) })
				ui.Text(func() string {
					if a.s3Restoring.Get() {
						return a.tr("backup.restoring")
					}
					return a.tr("backup.restore")
				})
			})

		ui.ButtonBase().Style(a.primaryBtnStyle(), s.Padding(0, 13)).
			Disabled(s3Busy).
			Label(a.trFn("backup.syncNow")).
			OnClick(a.syncS3BackupNow).
			Children(func() {
				ui.Show(a.s3Syncing, func() { a.pixelSpinnerOnPrimary(3) })
				ui.Text(func() string {
					if a.s3Syncing.Get() {
						return a.tr("backup.syncing")
					}
					return a.tr("backup.syncNow")
				})
			})
	})
}

func (a *appModel) settingsAboutTab() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(40, 0, 20, 0),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(10),
	).Children(func() {
		if bmp := getLogoBitmap(); bmp != nil {
			ui.Image(bmp).Style(s.Size(74, 74), s.Radius(18))
		}
		ui.Text("Caca").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(colText))
		ui.Text("v"+appVersion).Style(s.Font(colMonoFont), s.FontSize(12.5), s.TextColor(colTextFaint))

		// Check for Updates & Self-Update controls.
		ui.Column().Style(s.PaddingTop(12), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(
				func() bool { return a.updateResult.Get().HasUpdate },
				func() {
					ui.Text(func() string {
						return a.trf("about.foundUpdate", a.updateResult.Get().LatestVersion)
					}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(a.accentColor))

					ui.ButtonBase().Style(a.primaryBtnStyle(), s.MinWidth(148), s.Padding(0, 14, 0, 12)).
						Disabled(a.updateInstalling).
						Label(a.trFn("about.updateNow")).
						OnClick(a.installUpdateAndRestart).
						Children(func() {
							ui.Show(
								a.updateInstalling,
								func() { a.pixelSpinnerOnPrimary(3) },
								func() { ui.Icon(icDownload).Style(s.Size(13.5, 13.5), s.TextColor(a.accentFG)) },
							)
							ui.Show(
								func() bool { return a.updateInstalling.Get() && a.updateProgress.Get() != "" },
								func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
										ui.Text(func() string {
											return strings.TrimSpace(strings.ReplaceAll(a.tr("about.updatingPct"), "%s", ""))
										}).Style(s.SingleLine(true))
										ui.Box().Style(s.Width(36), s.Justify(s.End), s.Align(s.Center), s.Shrink(0)).Children(func() {
											ui.Text(a.updateProgress).Style(
												s.Font(colMonoFont),
												s.FontSize(12),
												s.SingleLine(true),
											)
										})
									})
								},
								func() {
									ui.Text(func() string {
										if a.updateInstalling.Get() {
											return a.tr("about.updating")
										}
										if a.updateResult.Get().DownloadURL == "" {
											return a.tr("about.openRelease")
										}
										return a.tr("about.updateNow")
									}).Style(s.SingleLine(true))
								},
							)
						})
				},
				func() {
					ui.ButtonBase().Style(stFlatBtn, s.Padding(0, 12, 0, 9)).
						Disabled(a.updateChecking).
						Label(a.trFn("about.checkUpdate")).
						OnClick(a.checkUpdates).
						Children(func() {
							ui.Show(
								a.updateChecking,
								func() { a.pixelSpinner(3) },
								func() { ui.Icon(icRefresh).Style(s.Size(13.5, 13.5), s.TextColor(colTextMuted)) },
							)
							ui.Text(func() string {
								if a.updateChecking.Get() {
									return a.tr("about.checking")
								}
								return a.tr("about.checkUpdate")
							})
						})
				},
			)

			ui.Show(func() bool {
				r := a.updateResult.Get()
				return r.Checked && r.IsLatest && r.Error == "" && !a.updateChecking.Get()
			}, func() {
				ui.Text(a.trFn("about.latest")).Style(s.FontSize(12), s.TextColor(colTextFaint))
			})

			ui.Show(func() bool {
				return a.updateResult.Get().Error != "" && !a.updateChecking.Get()
			}, func() {
				ui.Text(func() string { return a.updateResult.Get().Error }).Style(s.FontSize(11.5), s.TextColor(colDanger))
			})
		})
	})
}

func keyEventToAccelerator(ev ui.KeyEvent) string {
	// Require at least one non-Shift modifier (Cmd/Ctrl/Alt/Super) for a safe global hotkey.
	if ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) == 0 {
		return ""
	}
	keyName := uiKeyToAccelToken(ev.Key)
	if keyName == "" {
		// On macOS, Option/Alt+letter produces dead-keys/symbols in ev.Key; fall back to ev.Physical!
		keyName = uiKeyToAccelToken(ev.Physical)
	}
	if keyName == "" {
		return ""
	}
	var parts []string
	if runtime.GOOS == "darwin" {
		if ev.Mods&ui.Super != 0 {
			parts = append(parts, "Cmd")
		}
		if ev.Mods&ui.Ctrl != 0 {
			parts = append(parts, "Ctrl")
		}
		if ev.Mods&ui.Alt != 0 {
			parts = append(parts, "Alt")
		}
		if ev.Mods&ui.Shift != 0 {
			parts = append(parts, "Shift")
		}
	} else {
		if ev.Mods&ui.Ctrl != 0 {
			parts = append(parts, "Ctrl")
		}
		if ev.Mods&ui.Alt != 0 {
			parts = append(parts, "Alt")
		}
		if ev.Mods&ui.Shift != 0 {
			parts = append(parts, "Shift")
		}
		if ev.Mods&ui.Super != 0 {
			parts = append(parts, "Super")
		}
	}
	parts = append(parts, keyName)
	return strings.Join(parts, "+")
}

func uiKeyToAccelToken(k ui.Key) string {
	if k >= ui.KeyA && k <= ui.KeyZ {
		return string(rune('A' + int(k-ui.KeyA)))
	}
	if k >= ui.Key0 && k <= ui.Key9 {
		return string(rune('0' + int(k-ui.Key0)))
	}
	switch k {
	case ui.KeySpace:
		return "Space"
	case ui.KeyF1:
		return "F1"
	case ui.KeyF2:
		return "F2"
	case ui.KeyF3:
		return "F3"
	case ui.KeyF4:
		return "F4"
	case ui.KeyF5:
		return "F5"
	case ui.KeyF6:
		return "F6"
	case ui.KeyF7:
		return "F7"
	case ui.KeyF8:
		return "F8"
	case ui.KeyF9:
		return "F9"
	case ui.KeyF10:
		return "F10"
	case ui.KeyF11:
		return "F11"
	case ui.KeyF12:
		return "F12"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	case ui.KeyBackquote:
		return "`"
	default:
		return ""
	}
}

func formatAcceleratorLabel(acc string) string {
	if runtime.GOOS != "darwin" {
		return acc
	}
	parts := strings.Split(acc, "+")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "cmd", "command", "cmdorctrl", "commandorcontrol", "super":
			out = append(out, "⌘")
		case "ctrl", "control":
			out = append(out, "⌃")
		case "alt", "option":
			out = append(out, "⌥")
		case "shift":
			out = append(out, "⇧")
		case "space":
			out = append(out, "Space")
		default:
			out = append(out, strings.ToUpper(strings.TrimSpace(p)))
		}
	}
	return strings.Join(out, " ")
}

func (a *appModel) themeSegBtn(mode, labelKey string) {
	selected := ui.NewMemo(func() bool { return a.themeMode.Get() == mode })
	ui.ButtonBase().Style(
		s.Width(72),
		s.Height(26),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if selected.Get() {
				return s.Of(
					s.Background(colFlatThumb),
					s.TextColor(colText),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadow1}),
				)
			}
			return s.Of(
				s.Background(colTransparent),
				s.TextColor(colTextMuted),
				s.Hover(s.TextColor(colText)),
			)
		}),
	).Label(a.trFn(labelKey)).OnClick(func() { a.setThemeMode(mode) }).Children(func() {
		ui.Text(a.trFn(labelKey))
	})
}

// --- Image Lightbox Modal ---

func (a *appModel) lightboxModal() {
	ui.DialogBase(a.lightboxOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(
			s.Background(colOverlay),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(28),
		)
		panel.Style(
			s.Width(s.Percent(82)),
			s.Height(s.Percent(82)),
			s.MaxWidth(960),
			s.MaxHeight(720),
			s.Radius(14),
			s.Background(colCard),
			s.BorderWidth(1),
			s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 16, Blur: 48, Color: colModalShadow}),
			s.Overflow(s.Clip),
		)

		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(42),
				s.Shrink(0),
				s.Padding(0, 14),
				s.Align(s.Center),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(colBorder),
			).Children(func() {
				ui.Text(a.lightboxName).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				iconButton(icClose, 15, a.trFn("common.close"), stIconBtnSm, func() { a.lightboxOpen.Set(false) })
			})

			ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(16), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Dynamic(func() {
					urlStr := a.lightboxURL.Get()
					if urlStr == "" {
						return
					}
					bmpSig := ui.NewSignal[*ui.Bitmap](nil)
					go func() {
						if bmp, err := a.loadImageBitmap(urlStr); err == nil {
							a.post(func() { bmpSig.Set(bmp) })
						}
					}()
					ui.Show(
						func() bool { return bmpSig.Get() != nil },
						func() {
							ui.Image(func() ui.ImageSource { return bmpSig.Get() }).
								Fit(ui.Contain).
								Style(s.Width(s.Fill), s.Height(s.Fill))
						},
						func() { a.pixelSpinner(5) },
					)
				})
			})
		})
	})
}

// --- Confirm Modal ---

func (a *appModel) confirmModal() {
	a.modalShell(a.confirmOpen, 380, func() string { return a.confirmTitle.Get() }, func() {
		ui.Text(a.confirmMessage).Style(s.FontSize(13), s.TextColor(colTextMuted), s.LineHeight(1.5))
	}, func() {
		ui.ButtonBase().Style(stFlatBtn).Label(a.trFn("common.cancel")).
			OnClick(func() { a.confirmOpen.Set(false) }).
			Children(func() { ui.Text(a.trFn("common.cancel")) })
		ui.ButtonBase().Style(
			stFlatBtn,
			s.Dynamic(func() s.Attr {
				if a.confirmDanger.Get() {
					return s.Of(s.Background(colDangerSoft), s.TextColor(colDanger), s.FontWeight(s.Semibold))
				}
				return a.primaryBtnStyle()
			}),
		).Label(a.confirmBtnLabel).OnClick(a.runConfirmAction).Children(func() {
			ui.Text(a.confirmBtnLabel)
		})
	})
}
