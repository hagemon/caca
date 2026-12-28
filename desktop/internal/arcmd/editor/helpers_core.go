package editor

import (
	"net/url"
	"path"
	"strings"

	"caca/internal/arcmd/document"
	"github.com/egoist/mygo/ui"
)

const (
	mapCellX      float32 = 6
	mapCellY      float32 = 3
	mapCellMinRow float32 = 21
	mapCellFont   float32 = 12

	sectionInsetX = 16
	sectionInsetY = 8

	dbDefaultInlineH = float32(380)
	coverGalleryID   = "__doc_cover__"
	comparedYAML     = "frontmatter"
)

func hoverSignal(el ui.Element) *ui.Signal[bool] {
	in := ui.NewSignal(false)
	el.OnHover(in.Set)
	return in
}

func dragBy(el ui.Element, move func(float32, float32), finish func(bool)) {
	var last ui.Point
	var held bool
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 && ev.Kind != ui.PointerCancel {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			last, held = ev.Window, true
		case ui.PointerMove, ui.PointerRelease, ui.PointerCancel:
			if !held {
				return
			}
			if ev.Kind != ui.PointerCancel && last != ev.Window {
				dx, dy := ev.Window.X-last.X, ev.Window.Y-last.Y
				last = ev.Window
				move(dx, dy)
			}
			if ev.Kind != ui.PointerMove {
				held = false
				if finish != nil {
					finish(ev.Kind == ui.PointerCancel)
				}
			}
		}
	})
}

func hasURLControlChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func extractURIScheme(s string) (string, bool) {
	if len(s) == 0 {
		return "", false
	}
	c0 := s[0]
	if !((c0 >= 'a' && c0 <= 'z') || (c0 >= 'A' && c0 <= 'Z')) {
		return "", false
	}
	i := 1
	for i < len(s) {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.' {
			i++
			continue
		}
		if c == ':' {
			return strings.ToLower(s[:i]), true
		}
		return "", false
	}
	return "", false
}

func safeHTMLURL(s string) bool {
	trimmed := strings.TrimSpace(s)
	if hasURLControlChars(trimmed) {
		return false
	}
	if trimmed == "" {
		return true
	}
	scheme, hasScheme := extractURIScheme(trimmed)
	if !hasScheme {
		return true
	}
	switch scheme {
	case "http", "https", "mailto", "tel":
		return true
	}
	return false
}

func safeLinkURL(s string) bool {
	trimmed := strings.TrimSpace(s)
	return trimmed != "" && safeHTMLURL(trimmed)
}

func safeImageURL(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || hasURLControlChars(trimmed) {
		return false
	}
	scheme, hasScheme := extractURIScheme(trimmed)
	if !hasScheme {
		return true
	}
	return scheme == "http" || scheme == "https"
}

func isWindowsDrivePath(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
		return false
	}
	return s[1] == ':' && (s[2] == '/' || s[2] == '\\')
}

func hasImageFileExt(p string) bool {
	p = strings.ReplaceAll(p, `\`, "/")
	base := path.Base(p)
	ext := strings.ToLower(path.Ext(base))
	if base == "" || base == "." || base == ".." || len(base) <= len(ext) {
		return false
	}
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg", ".ico", ".tif", ".tiff", ".avif":
		return true
	default:
		return false
	}
}

func isImageFileExt(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if hasImageFileExt(trimmed) {
		return true
	}
	if decoded, err := url.PathUnescape(trimmed); err == nil && hasImageFileExt(decoded) {
		return true
	}
	clean, _, _ := strings.Cut(trimmed, "#")
	clean, _, _ = strings.Cut(clean, "?")
	if hasImageFileExt(clean) {
		return true
	}
	if decoded, err := url.PathUnescape(clean); err == nil && hasImageFileExt(decoded) {
		return true
	}
	return false
}

func isLocalFileImageURL(s string) bool {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) < 8 || !strings.EqualFold(trimmed[:8], "file:///") || hasURLControlChars(trimmed) {
		return false
	}
	rest := trimmed[7:]
	if strings.HasPrefix(rest, "//") || strings.HasPrefix(rest, `/\`) {
		return false
	}
	if decoded, err := url.PathUnescape(rest); err == nil {
		if hasURLControlChars(decoded) || strings.HasPrefix(decoded, "//") || strings.HasPrefix(decoded, `\\`) || strings.HasPrefix(decoded, `/\`) {
			return false
		}
	}
	return isImageFileExt(rest)
}

func isWindowsImagePath(s string) bool {
	trimmed := strings.TrimSpace(s)
	if !isWindowsDrivePath(trimmed) || hasURLControlChars(trimmed) {
		return false
	}
	if strings.Contains(trimmed[2:], ":") {
		return false
	}
	return isImageFileExt(trimmed)
}

func validImportedImageSrc(src string) bool {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" || hasURLControlChars(trimmed) {
		return false
	}
	if strings.HasPrefix(trimmed, `\`) || strings.HasPrefix(trimmed, "//") {
		return false
	}
	if isWindowsImagePath(trimmed) || isLocalFileImageURL(trimmed) {
		return true
	}
	return safeImageURL(trimmed)
}

func hasOddPrecedingBackslashes(s string, idx int) bool {
	n := 0
	for k := idx - 1; k >= 0 && s[k] == '\\'; k-- {
		n++
	}
	return n%2 == 1
}

func subtractRanges(a, b int, holes [][2]int) [][2]int {
	if a >= b {
		return nil
	}
	cur := [][2]int{{a, b}}
	for _, h := range holes {
		var next [][2]int
		for _, seg := range cur {
			if h[1] <= seg[0] || h[0] >= seg[1] {
				next = append(next, seg)
				continue
			}
			if h[0] > seg[0] {
				next = append(next, [2]int{seg[0], h[0]})
			}
			if h[1] < seg[1] {
				next = append(next, [2]int{h[1], seg[1]})
			}
		}
		cur = next
	}
	return cur
}

func isAtomicVisualBlock(b *document.Block) bool {
	return isWebCard(b)
}

func (e *Editor) deleteAtomicBlock(id string, backward bool) {
	if e.ReadOnly || id == "" {
		return
	}
	if e.imageCaptionID == id {
		e.imageCaptionID = ""
	}
	e.clearBlocks()
	e.Engine.RemoveBlock(id, backward)
	e.sync()
	e.ready = false
	e.reveal = true
	e.vertical = false
}

func (e *Editor) copySingleBlock(b *document.Block, write func(string)) {
	if b == nil {
		return
	}
	doc := document.New()
	doc.Blocks = []*document.Block{b.Clone()}
	e.writeFragment(doc, "", write)
}
