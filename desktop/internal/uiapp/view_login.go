package uiapp

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *appModel) loginView() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(colCanvas),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().DragWindow().Style(
			s.Width(s.Fill),
			s.Height(46),
			s.Shrink(0),
			s.Align(s.Center),
			s.Padding(0, 10),
		).Children(func() {
			ui.Spacer()
			if runtime.GOOS != "darwin" {
				a.windowControlButtons()
			}
		})

		ui.Column().Style(
			s.Grow(1),
			s.MinHeight(0),
			s.Width(s.Fill),
			s.Padding(0, 20, 42, 20),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(
				s.Width(404),
				s.MaxWidth(s.Percent(94)),
				s.Radius(16),
				s.Background(colCard),
				s.BorderWidth(1),
				s.BorderColor(colBorder),
				s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: colModalShadow}),
				s.Padding(28, 26, 24, 26),
				s.Gap(18),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					if bmp := getLogoBitmap(); bmp != nil {
						ui.Image(bmp).Style(s.Size(56, 56), s.Radius(14))
					}
					ui.Text("Caca").Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(colText))
				})

				tableCard(func() {
					formRow(a.trFn("login.url"), false, func(setFocus func(bool)) {
						in := ui.TextInputBase(a.loginURL).
							Placeholder("https://memos.example.com").
							OnSubmit(a.submitLogin)
						in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12.5)).AutoFocus().OnFocus(setFocus)
					})

					formRow(a.trFn("login.token"), true, func(setFocus func(bool)) {
						in := ui.TextInputBase(a.loginToken).
							Password(func() bool { return !a.loginShowTok.Get() }).
							Placeholder("memos_pat_...").
							OnSubmit(a.submitLogin)
						in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12.5)).OnFocus(setFocus)
						ui.ButtonBase().Style(stIconBtnSm).
							Label("toggle").
							OnClick(func() { a.loginShowTok.Set(!a.loginShowTok.Peek()) }).
							Children(func() {
								ui.Show(
									a.loginShowTok,
									func() { ui.Icon(icEyeOff).Style(s.Size(14, 14)) },
									func() { ui.Icon(icEye).Style(s.Size(14, 14)) },
								)
							})
					})

					formRow(a.trFn("login.user"), true, func(setFocus func(bool)) {
						in := ui.TextInputBase(a.loginUsername).
							Placeholder("username").
							OnSubmit(a.submitLogin)
						in.Style(stBorderlessInput).OnFocus(setFocus)
					})

					formRow(a.trFn("login.password"), true, func(setFocus func(bool)) {
						in := ui.TextInputBase(a.loginPassword).
							Password(func() bool { return !a.loginShowPwd.Get() }).
							Placeholder("••••••••").
							OnSubmit(a.submitLogin)
						in.Style(stBorderlessInput).OnFocus(setFocus)
						ui.ButtonBase().Style(stIconBtnSm).
							Label("toggle").
							OnClick(func() { a.loginShowPwd.Set(!a.loginShowPwd.Peek()) }).
							Children(func() {
								ui.Show(
									a.loginShowPwd,
									func() { ui.Icon(icEyeOff).Style(s.Size(14, 14)) },
									func() { ui.Icon(icEye).Style(s.Size(14, 14)) },
								)
							})
					})
				})

				errorBanner(a.loginError)

				ui.ButtonBase().Style(a.primaryBtnStyle(), s.Width(s.Fill), s.Height(36), s.Radius(9), s.FontSize(13)).
					Disabled(a.loginBusy).
					Label(a.trFn("login.submit")).
					OnClick(a.submitLogin).
					Children(func() {
						ui.Show(a.loginBusy, func() {
							a.pixelSpinnerOnPrimary(3.5)
						})
						ui.Text(func() string {
							if a.loginBusy.Get() {
								return a.tr("login.signingIn")
							}
							return a.tr("login.submit")
						})
					})
			})
		})
	})
}

func tableCard(content func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(10),
		s.Background(colBackground),
		s.BorderWidth(1),
		s.BorderColor(colBorder),
		s.Overflow(s.Clip),
	).Children(content)
}

func formRow[V ui.StringValue](label V, topDivider bool, field func(setFocus func(bool))) {
	focused := ui.NewSignal(false)
	if topDivider {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(1),
			s.Background(colBorder),
		)
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(40),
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
		ui.Text(label).Style(
			s.Width(60),
			s.Shrink(0),
			s.FontSize(12.5),
			s.TextColor(colTextMuted),
			s.SingleLine(true),
		)
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(4)).Children(func() {
			field(focused.Set)
		})
	})
}

func errorBanner(msg *ui.Signal[string]) {
	ui.Show(func() bool { return msg.Get() != "" }, func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Padding(8, 11),
			s.Radius(8),
			s.Background(colDangerSoft),
		).Children(func() {
			ui.Text(msg).Style(s.FontSize(12), s.TextColor(colDanger), s.LineHeight(1.45))
		})
	})
}
