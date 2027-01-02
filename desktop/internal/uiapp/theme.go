package uiapp

import (
	"runtime"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	arcmdeditor "caca/internal/arcmd/editor"
)

// Sunbeam warm-ink light/dark palette tokens.
var (
	colCanvas        = s.LightDark(s.Hex("#f3f0e9"), s.Hex("#141210"))
	colBackground    = s.LightDark(s.Hex("#faf8f4"), s.Hex("#090807"))
	colCard          = s.LightDark(s.Hex("#ffffff"), s.Hex("#23201d"))
	colText          = s.LightDark(s.Hex("#161412"), s.Hex("#faf8f4"))
	colTextMuted     = s.LightDark(s.Hex("#6b6661"), s.Hex("#bfb9b0"))
	colTextFaint     = s.LightDark(s.Hex("#96918b"), s.Hex("#8e8880"))
	colBorder        = s.LightDark(s.Hex("#ded9d0"), s.Hex("#322e2a"))
	colBorderHover   = s.LightDark(s.Hex("#c4bdb2"), s.Hex("#49433d"))
	colFlatFace      = s.LightDark(s.RGBA(20, 18, 14, 0.05), s.RGBA(255, 255, 255, 0.07))
	colFlatHover     = s.LightDark(s.RGBA(20, 18, 14, 0.085), s.RGBA(255, 255, 255, 0.105))
	colFlatPressed   = s.LightDark(s.RGBA(20, 18, 14, 0.12), s.RGBA(255, 255, 255, 0.14))
	colFlatThumb     = s.LightDark(s.Hex("#ffffff"), s.Hex("#3d3935"))
	colInkSelectedBG = s.LightDark(s.Hex("#161412"), s.Hex("#faf8f4"))
	colInkSelectedFG = s.LightDark(s.Hex("#faf8f4"), s.Hex("#161412"))
	colShadow1       = s.LightDark(s.RGBA(20, 18, 14, 0.06), s.RGBA(0, 0, 0, 0.36))
	colModalShadow   = s.LightDark(s.RGBA(20, 18, 14, 0.18), s.RGBA(0, 0, 0, 0.58))
	colOverlay       = s.LightDark(s.RGBA(22, 20, 18, 0.28), s.RGBA(0, 0, 0, 0.58))
	colDanger        = s.LightDark(s.Hex("#d43c24"), s.Hex("#ef6f5c"))
	colDangerSoft    = s.LightDark(s.RGBA(212, 60, 36, 0.10), s.RGBA(239, 111, 92, 0.15))
	// Sunbeam semantic status colors (distinct from primary theme accent):
	// Todo = Sunbeam yellow (--yellow-700 / --yellow-300 on --yellow-500 soft fill)
	// Done = Sunbeam --success hsl(150 67% 37%)
	colStatusTodo   = s.LightDark(s.Hex("#996e00"), s.Hex("#ffd43b"))
	colStatusTodoBG = s.LightDark(s.RGBA(255, 204, 0, 0.24), s.RGBA(255, 204, 0, 0.18))
	colStatusDone   = s.LightDark(s.Hex("#1f9d5a"), s.Hex("#34d37c"))
	colStatusDoneBG = s.LightDark(s.RGBA(31, 157, 90, 0.15), s.RGBA(52, 211, 124, 0.18))
	colWhite        = s.Hex("#ffffff")
	colTransparent   = s.RGBA(0, 0, 0, 0)
	colMonoFont      = monoFontName()
)

type accentSpec struct {
	ID       string
	LabelKey string
	Color    s.Color
	FG       s.Color
	Soft     s.Color
	Swatch   s.Color // solid preview dot color
}

var accentPalette = []accentSpec{
	{
		ID:       "pine",
		LabelKey: "accent.pine",
		Color:    s.LightDark(s.Hex("#2d5e4c"), s.Hex("#4c9277")),
		FG:       s.Hex("#faf8f4"),
		Soft:     s.LightDark(s.RGBA(45, 94, 76, 0.11), s.RGBA(76, 146, 119, 0.18)),
		Swatch:   s.Hex("#2d5e4c"),
	},
	{
		ID:       "sunbeam",
		LabelKey: "accent.sunbeam",
		Color:    s.Hex("#ffcc00"),
		FG:       s.Hex("#161412"),
		Soft:     s.LightDark(s.RGBA(255, 204, 0, 0.20), s.RGBA(255, 204, 0, 0.18)),
		Swatch:   s.Hex("#ffcc00"),
	},
	{
		ID:       "cobalt",
		LabelKey: "accent.cobalt",
		Color:    s.LightDark(s.Hex("#3a66b0"), s.Hex("#5e8dd6")),
		FG:       s.Hex("#faf8f4"),
		Soft:     s.LightDark(s.RGBA(58, 102, 176, 0.12), s.RGBA(94, 141, 214, 0.18)),
		Swatch:   s.Hex("#3a66b0"),
	},
	{
		ID:       "iris",
		LabelKey: "accent.iris",
		Color:    s.LightDark(s.Hex("#6e54a3"), s.Hex("#977bce")),
		FG:       s.LightDark(s.Hex("#faf8f4"), s.Hex("#161412")),
		Soft:     s.LightDark(s.RGBA(110, 84, 163, 0.12), s.RGBA(151, 123, 206, 0.18)),
		Swatch:   s.Hex("#6e54a3"),
	},
	{
		ID:       "vermilion",
		LabelKey: "accent.vermilion",
		Color:    s.LightDark(s.Hex("#c2483e"), s.Hex("#df6b61")),
		FG:       s.Hex("#faf8f4"),
		Soft:     s.LightDark(s.RGBA(194, 72, 62, 0.12), s.RGBA(223, 107, 97, 0.18)),
		Swatch:   s.Hex("#c2483e"),
	},
}

func findAccent(id string) accentSpec {
	for _, sp := range accentPalette {
		if sp.ID == id {
			return sp
		}
	}
	return accentPalette[0]
}

func (a *appModel) accentColor() s.Color { return findAccent(a.accentID.Get()).Color }
func (a *appModel) accentFG() s.Color    { return findAccent(a.accentID.Get()).FG }
func (a *appModel) accentSoft() s.Color  { return findAccent(a.accentID.Get()).Soft }
func (a *appModel) accentInk() s.Color {
	if a.accentID.Get() == "sunbeam" {
		return colStatusTodo
	}
	return a.accentColor()
}

func accentSolidColor(id string, dark bool) s.Color {
	switch id {
	case "sunbeam":
		return s.Hex("#ffcc00")
	case "cobalt":
		if dark {
			return s.Hex("#5e8dd6")
		}
		return s.Hex("#3a66b0")
	case "iris":
		if dark {
			return s.Hex("#977bce")
		}
		return s.Hex("#6e54a3")
	case "vermilion":
		if dark {
			return s.Hex("#df6b61")
		}
		return s.Hex("#c2483e")
	default: // pine
		if dark {
			return s.Hex("#4c9277")
		}
		return s.Hex("#2d5e4c")
	}
}

// arcEditorTheme derives an ArcMD ui.Theme + Page palette directly from Caca's Sunbeam tokens
// so the embedded native editor blends seamlessly with light/dark mode and the user's accent color.
func arcEditorTheme(accentID string, dark bool) (*ui.Theme, arcmdeditor.Page) {
	accent := accentSolidColor(accentID, dark)
	menuAccent := accent
	if accentID == "sunbeam" {
		// Ensure white menu highlight text remains crisp when Sunbeam yellow is selected.
		menuAccent = s.Hex("#b38600")
	}
	if dark {
		t := *ui.DarkTheme()
		t.Font = "system-ui"
		t.Background = s.Hex("#23201d")
		t.Surface = s.Hex("#2c2824")
		t.Text = s.Hex("#faf8f4")
		t.TextMuted = s.Hex("#bfb9b0")
		t.Border = s.Hex("#322e2a")
		t.Accent = accent
		t.AccentHover = accent.Mix(s.Hex("#ffffff"), 0.12)
		t.AccentPressed = accent.Mix(s.Hex("#000000"), 0.15)
		t.Selection = accent.Alpha(0.28)
		t.Focus = accent.Alpha(0.55)
		t.Danger = s.Hex("#ef6f5c")
		return &t, arcmdeditor.Page{
			MenuAccent:    menuAccent,
			Popover:       s.Hex("#2c2824"),
			HeadingWeight: 600,
		}
	}
	t := *ui.LightTheme()
	t.Font = "system-ui"
	t.Background = s.Hex("#ffffff")
	t.Surface = s.Hex("#faf8f4")
	t.Text = s.Hex("#161412")
	t.TextMuted = s.Hex("#6b6661")
	t.Border = s.Hex("#ded9d0")
	t.Accent = accent
	t.AccentHover = accent.Mix(s.Hex("#ffffff"), 0.12)
	t.AccentPressed = accent.Mix(s.Hex("#000000"), 0.15)
	t.Selection = accent.Alpha(0.18)
	t.Focus = accent.Alpha(0.55)
	t.Danger = s.Hex("#d43c24")
	return &t, arcmdeditor.Page{
		MenuAccent:    menuAccent,
		Popover:       s.Hex("#ffffff"),
		HeadingWeight: 600,
	}
}

func monoFontName() string {
	if runtime.GOOS == "darwin" {
		return "SF Mono"
	}
	if runtime.GOOS == "windows" {
		return "Consolas"
	}
	return "monospace"
}

var (
	sidebarMotion = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(0.22, 1, 0.36, 1)}
	// Sunbeam --ease-out (cubic-bezier(.22, 1, .36, 1)) soft color/opacity fade for calendar hover & selection highlights.
	calHoverMotion     = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.CubicBezier(0.22, 1, 0.36, 1), Oklab: true}
	stCalFade          = ui.Animate(&ui.Transition{Colors: true, Opacity: true, Animation: calHoverMotion})
	stInlineDeleteFade = ui.Animate(&ui.Transition{Colors: true, Opacity: true, Width: true, Animation: calHoverMotion})
)

var (
	stIconBtn = s.Of(
		s.Width(28),
		s.Height(26),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.TextColor(colTextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colFlatHover), s.TextColor(colText)),
		s.Pressed(s.Background(colFlatPressed)),
		s.Disabled(s.Opacity(0.35), s.Cursor(s.CursorDefault)),
	)

	stIconBtnSm = s.Of(
		s.Width(24),
		s.Height(24),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.TextColor(colTextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colFlatHover), s.TextColor(colText)),
		s.Pressed(s.Background(colFlatPressed)),
		s.Disabled(s.Opacity(0.35), s.Cursor(s.CursorDefault)),
	)

	stFlatBtn = s.Of(
		s.Height(30),
		s.Padding(0, 12),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
		s.Background(colFlatFace),
		s.TextColor(colText),
		s.FontSize(12.5),
		s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colFlatHover)),
		s.Pressed(s.Background(colFlatPressed)),
		s.Disabled(s.Opacity(0.45)),
	)

	stBorderlessInput = s.Of(
		s.Height(34),
		s.Grow(1),
		s.MinWidth(0),
		s.Padding(0),
		s.Background(colTransparent),
		s.BorderWidth(0),
		s.FontSize(13),
		s.TextColor(colText),
	)
)

// primaryBtnStyle returns a dynamic style bound to the user's selected Sunbeam accent color.
func (a *appModel) primaryBtnStyle() s.Attr {
	return s.Of(
		s.Height(30),
		s.Padding(0, 12),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(5),
		s.FontSize(12.5),
		s.FontWeight(s.Semibold),
		s.Cursor(s.CursorPointer),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colShadow1}),
		s.Dynamic(func() s.Attr {
			sp := findAccent(a.accentID.Get())
			return s.Of(s.Background(sp.Color), s.TextColor(sp.FG))
		}),
		s.Hover(s.Opacity(0.92)),
		s.Pressed(s.Opacity(0.84)),
		s.Disabled(s.Opacity(0.45)),
	)
}
