package uiapp

import (
	"math"
	"runtime"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func mathFontFamily() string {
	if runtime.GOOS == "darwin" {
		return "Times New Roman"
	}
	if runtime.GOOS == "windows" {
		return "Cambria Math"
	}
	return "serif"
}

// compactMarkdownTheme builds a crisp, compact Sunbeam-aligned Markdown theme.
func compactMarkdownTheme(accent s.Color) *markdown.Theme {
	return &markdown.Theme{
		FontSize:         13.5,
		CodeFont:         colMonoFont,
		LineHeight:       1.42,
		CodeLineHeight:   1.36,
		Text:             colText,
		Muted:            colTextMuted,
		Link:             accent,
		Strong:           colText,
		StrongWeight:     s.Semibold,
		Code:             colText,
		CodeBackground:   colFlatFace,
		CodeSize:         0.86,
		InlineCodeSize:   0.85,
		InlineCodeMargin: 0.10,
		BlockSpacing:     0.42,
		ItemSpacing:      0.14,
		ListIndent:       1.45,
		QuoteBar:         colBorder,
		QuoteText:        colTextMuted,
		QuoteBarWidth:    2.5,
		Rule:             colBorder,
		CodeBlockBackground: colFlatFace,
		CodeBlockBorder:     colBorder,
		CodeBlockRadius:     7,
		CodeBlockPadding:    0.65,
		TableBorder:         colBorder,
		TableHeader:         colFlatFace,
		TableCellPadding:    [2]float32{0.50, 0.30},
		Checkbox:            colInkSelectedBG,
		Headings: [6]markdown.HeadingStyle{
			{Size: 1.24, Weight: s.Semibold, Top: 0.42, Bottom: 0.22, Rule: false},
			{Size: 1.13, Weight: s.Semibold, Top: 0.36, Bottom: 0.18, Rule: false},
			{Size: 1.05, Weight: s.Semibold, Top: 0.30, Bottom: 0.14, Rule: false},
			{Size: 1.00, Weight: s.Semibold, Top: 0.24, Bottom: 0.10, Rule: false},
			{Size: 0.96, Weight: s.Medium, Top: 0.20, Bottom: 0.08, Rule: false},
			{Size: 0.92, Weight: s.Medium, Top: 0.18, Bottom: 0.08, Rule: false},
		},
	}
}

func (a *appModel) newMarkdownOptions(onTask func(line int, checked bool)) *markdown.Options {
	return &markdown.Options{
		Theme:              compactMarkdownTheme(a.accentColor()),
		Extensions:         parser.Default | parser.ExtDollarMath,
		PreserveLineBreaks: true,
		WrapCode:           true,
		OnTask:             onTask,
		LoadImage: func(rawURL string) (ui.ImageSource, error) {
			return a.loadImageBitmap(rawURL)
		},
		Math: func(tex string) {
			renderBlockMath(tex)
		},
		InlineMath: func(tex string, size float32) (markdown.InlineObject, bool) {
			return renderInlineMath(tex, size)
		},
	}
}

// --- Pure-Go TeX Math AST, Layout & Native Vector Painter ---

type mathNodeKind int

const (
	mnSeq mathNodeKind = iota
	mnText
	mnScript // base with optional sup / sub
	mnFrac   // \frac{num}{den}
	mnSqrt   // \sqrt[index]{body}
	mnBigOp  // \sum, \int, \prod with optional sub/sup limits
	mnSpace
)

type mathNode struct {
	kind   mathNodeKind
	text   string
	italic bool
	bold   bool
	items  []*mathNode
	base   *mathNode
	sup    *mathNode
	sub    *mathNode
	num    *mathNode
	den    *mathNode
	space  float32 // in em
}

type mathBox struct {
	w, ascent, descent float32
	draw               func(p *ui.Painter, x, baselineY float32, col s.Color)
}

func renderBlockMath(tex string) {
	c := ui.Current()
	node := parseTeX(strings.TrimSpace(tex))
	box := layoutMathNode(c, node, 16.5, true)
	padX := float32(14)
	padY := float32(10)
	totalW := max(box.w+padX*2, 40)
	totalH := max(box.ascent+box.descent+padY*2, 28)

	ui.Box().Style(
		s.Width(s.Fill),
		s.Padding(2, 0),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.MinHeight(s.Px(totalH)),
			s.Radius(7),
			s.Background(colFlatFace),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Overflow(s.ClipX),
		).Children(func() {
			ui.Box().Style(
				s.Width(s.Px(totalW)),
				s.Height(s.Px(totalH)),
				s.Shrink(0),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				if box.draw != nil {
					ox := r.X + (r.W-box.w)*0.5
					baseY := r.Y + padY + box.ascent
					box.draw(p, ox, baseY, colText)
				}
			})
		})
	})
}

func renderInlineMath(tex string, size float32) (markdown.InlineObject, bool) {
	tex = strings.TrimSpace(tex)
	if tex == "" {
		return markdown.InlineObject{}, false
	}
	c := ui.Current()
	if size <= 0 {
		size = 13.5
	}
	node := parseTeX(tex)
	box := layoutMathNode(c, node, size*1.02, false)
	if box.w <= 0 {
		return markdown.InlineObject{}, false
	}
	pad := float32(1.5)
	return markdown.InlineObject{
		Width:  box.w + pad*2,
		Height: max(box.ascent, size*0.72),
		Depth:  max(box.descent, size*0.18),
		Draw: func(p *ui.Painter, r ui.Rect) {
			if box.draw != nil {
				baseY := r.Y + max(box.ascent, size*0.72)
				box.draw(p, r.X+pad, baseY, colText)
			}
		},
	}, true
}

func layoutMathNode(c *ui.Context, n *mathNode, size float32, display bool) mathBox {
	if n == nil {
		return mathBox{}
	}
	switch n.kind {
	case mnSpace:
		return mathBox{w: n.space * size}

	case mnText:
		attrs := s.Of(
			s.Font(mathFontFamily()),
			s.FontSize(size),
			s.SingleLine(true),
		)
		if n.italic {
			attrs = s.Of(attrs, s.Italic(true))
		}
		if n.bold {
			attrs = s.Of(attrs, s.FontWeight(s.Bold))
		}
		tl := c.ShapeText(n.text, attrs, 0)
		w := tl.Width
		h := tl.Height
		if h <= 0 {
			h = size * 1.15
		}
		asc := h * 0.78
		desc := h - asc
		if len(tl.Lines) > 0 && tl.Lines[0].Ascent > 0 {
			asc = tl.Lines[0].Ascent
			desc = max(h-asc, 0)
		}
		return mathBox{
			w: w, ascent: asc, descent: desc,
			draw: func(p *ui.Painter, x, baseY float32, col s.Color) {
				p.Text(tl, x, baseY-asc, col)
			},
		}

	case mnSeq:
		if len(n.items) == 0 {
			return mathBox{}
		}
		boxes := make([]mathBox, len(n.items))
		var totalW, maxAsc, maxDesc float32
		for i, item := range n.items {
			b := layoutMathNode(c, item, size, display)
			boxes[i] = b
			totalW += b.w
			if b.ascent > maxAsc {
				maxAsc = b.ascent
			}
			if b.descent > maxDesc {
				maxDesc = b.descent
			}
		}
		return mathBox{
			w: totalW, ascent: maxAsc, descent: maxDesc,
			draw: func(p *ui.Painter, x, baseY float32, col s.Color) {
				cur := x
				for _, b := range boxes {
					if b.draw != nil {
						b.draw(p, cur, baseY, col)
					}
					cur += b.w
				}
			},
		}

	case mnScript:
		baseBox := layoutMathNode(c, n.base, size, display)
		scriptSize := max(size*0.70, 9)
		var supBox, subBox mathBox
		if n.sup != nil {
			supBox = layoutMathNode(c, n.sup, scriptSize, false)
		}
		if n.sub != nil {
			subBox = layoutMathNode(c, n.sub, scriptSize, false)
		}
		gap := size * 0.04
		supLift := max(baseBox.ascent*0.52, size*0.36)
		subDrop := max(baseBox.descent+size*0.20, size*0.24)
		scriptW := max(supBox.w, subBox.w)
		asc := baseBox.ascent
		if n.sup != nil {
			asc = max(asc, supLift+supBox.ascent)
		}
		desc := baseBox.descent
		if n.sub != nil {
			desc = max(desc, subDrop+subBox.descent)
		}
		return mathBox{
			w: baseBox.w + gap + scriptW, ascent: asc, descent: desc,
			draw: func(p *ui.Painter, x, baseY float32, col s.Color) {
				if baseBox.draw != nil {
					baseBox.draw(p, x, baseY, col)
				}
				sx := x + baseBox.w + gap
				if n.sup != nil && supBox.draw != nil {
					supBox.draw(p, sx, baseY-supLift, col)
				}
				if n.sub != nil && subBox.draw != nil {
					subBox.draw(p, sx, baseY+subDrop, col)
				}
			},
		}

	case mnBigOp:
		opScale := float32(1.22)
		if display {
			opScale = 1.48
		}
		opBox := layoutMathNode(c, &mathNode{kind: mnText, text: n.text}, size*opScale, false)
		scriptSize := max(size*0.66, 9)
		var supBox, subBox mathBox
		if n.sup != nil {
			supBox = layoutMathNode(c, n.sup, scriptSize, false)
		}
		if n.sub != nil {
			subBox = layoutMathNode(c, n.sub, scriptSize, false)
		}
		// Stacked limits above/below in display mode (for ∑/∏), or side limits for ∫ / inline.
		if display && n.text != "∫" && n.text != "∮" {
			totalW := max(opBox.w, max(supBox.w, subBox.w)) + size*0.18
			gap := size * 0.08
			asc := opBox.ascent
			if n.sup != nil {
				asc = opBox.ascent + gap + supBox.descent + supBox.ascent
			}
			desc := opBox.descent
			if n.sub != nil {
				desc = opBox.descent + gap + subBox.ascent + subBox.descent
			}
			return mathBox{
				w: totalW, ascent: asc, descent: desc,
				draw: func(p *ui.Painter, x, baseY float32, col s.Color) {
					if opBox.draw != nil {
						opBox.draw(p, x+(totalW-opBox.w)*0.5, baseY, col)
					}
					if n.sup != nil && supBox.draw != nil {
						supBox.draw(p, x+(totalW-supBox.w)*0.5, baseY-opBox.ascent-gap-supBox.descent, col)
					}
					if n.sub != nil && subBox.draw != nil {
						subBox.draw(p, x+(totalW-subBox.w)*0.5, baseY+opBox.descent+gap+subBox.ascent, col)
					}
				},
			}
		}
		// Side limits (integral or inline sum)
		gap := size * 0.06
		supLift := opBox.ascent * 0.62
		subDrop := max(opBox.descent*0.75, size*0.26)
		scriptW := max(supBox.w, subBox.w)
		asc := opBox.ascent
		if n.sup != nil {
			asc = max(asc, supLift+supBox.ascent)
		}
		desc := opBox.descent
		if n.sub != nil {
			desc = max(desc, subDrop+subBox.descent)
		}
		padRight := size * 0.12
		return mathBox{
			w: opBox.w + gap + scriptW + padRight, ascent: asc, descent: desc,
			draw: func(p *ui.Painter, x, baseY float32, col s.Color) {
				if opBox.draw != nil {
					opBox.draw(p, x, baseY, col)
				}
				sx := x + opBox.w + gap
				if n.sup != nil && supBox.draw != nil {
					supBox.draw(p, sx, baseY-supLift, col)
				}
				if n.sub != nil && subBox.draw != nil {
					subBox.draw(p, sx, baseY+subDrop, col)
				}
			},
		}

	case mnFrac:
		innerScale := float32(0.84)
		if !display {
			innerScale = 0.78
		}
		innerSize := max(size*innerScale, 9.5)
		numBox := layoutMathNode(c, n.num, innerSize, false)
		denBox := layoutMathNode(c, n.den, innerSize, false)
		axisY := size * 0.28 // math axis above baseline
		gap := size * 0.14
		barThick := max(float32(1.0), size*0.06)
		pad := size * 0.14
		barW := max(numBox.w, denBox.w) + pad*2
		asc := axisY + barThick*0.5 + gap + numBox.descent + numBox.ascent
		desc := max(denBox.ascent+denBox.descent+gap+barThick*0.5-axisY, size*0.2)
		margin := size * 0.10
		return mathBox{
			w: barW + margin*2, ascent: asc, descent: desc,
			draw: func(p *ui.Painter, x, baseY float32, col s.Color) {
				bx := x + margin
				barY := baseY - axisY
				p.Line(bx, barY, bx+barW, barY, barThick, col)
				if numBox.draw != nil {
					numBox.draw(p, bx+(barW-numBox.w)*0.5, barY-gap-numBox.descent, col)
				}
				if denBox.draw != nil {
					denBox.draw(p, bx+(barW-denBox.w)*0.5, barY+gap+denBox.ascent, col)
				}
			},
		}

	case mnSqrt:
		bodyBox := layoutMathNode(c, n.base, size, display)
		var idxBox mathBox
		if n.sup != nil {
			idxBox = layoutMathNode(c, n.sup, max(size*0.56, 8), false)
		}
		radW := size * 0.56
		topGap := size * 0.14
		barThick := max(float32(1.0), size*0.06)
		padR := size * 0.10
		leftExtra := float32(0)
		if idxBox.w > radW*0.5 {
			leftExtra = idxBox.w - radW*0.5
		}
		asc := bodyBox.ascent + topGap + barThick
		desc := max(bodyBox.descent, size*0.14)
		return mathBox{
			w: leftExtra + radW + bodyBox.w + padR, ascent: asc, descent: desc,
			draw: func(p *ui.Painter, x, baseY float32, col s.Color) {
				rx := x + leftExtra
				topY := baseY - asc + barThick*0.5
				botY := baseY + desc*0.75
				midY := baseY - bodyBox.ascent*0.35
				// Radical hook + downstroke + upstroke + overbar
				p.Line(rx, midY+size*0.08, rx+radW*0.24, midY, barThick, col)
				p.Line(rx+radW*0.24, midY, rx+radW*0.52, botY, barThick*1.2, col)
				p.Line(rx+radW*0.52, botY, rx+radW, topY, barThick, col)
				p.Line(rx+radW, topY, rx+radW+bodyBox.w+padR*0.6, topY, barThick, col)
				if n.sup != nil && idxBox.draw != nil {
					idxBox.draw(p, rx-leftExtra*0.6, midY-size*0.08, col)
				}
				if bodyBox.draw != nil {
					bodyBox.draw(p, rx+radW+padR*0.15, baseY, col)
				}
			},
		}
	}
	return mathBox{}
}

// --- Lightweight Recursive-Descent TeX Parser ---

type texParser struct {
	s   string
	pos int
}

func parseTeX(src string) *mathNode {
	p := &texParser{s: src}
	return p.parseSeq(0)
}

func (p *texParser) parseSeq(stop byte) *mathNode {
	var items []*mathNode
	for p.pos < len(p.s) {
		ch := p.s[p.pos]
		if stop != 0 && ch == stop {
			p.pos++
			break
		}
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			p.pos++
			continue
		}
		if ch == '^' || ch == '_' {
			if len(items) == 0 {
				items = append(items, &mathNode{kind: mnText, text: ""})
			}
			last := items[len(items)-1]
			isSup := ch == '^'
			p.pos++
			arg := p.parseAtom()
			if last.kind == mnBigOp {
				if isSup {
					last.sup = arg
				} else {
					last.sub = arg
				}
			} else if last.kind == mnScript {
				if isSup {
					last.sup = arg
				} else {
					last.sub = arg
				}
			} else {
				sc := &mathNode{kind: mnScript, base: last}
				if isSup {
					sc.sup = arg
				} else {
					sc.sub = arg
				}
				items[len(items)-1] = sc
			}
			continue
		}
		atom := p.parseAtom()
		if atom != nil {
			items = append(items, atom)
		}
	}
	if len(items) == 1 {
		return items[0]
	}
	return &mathNode{kind: mnSeq, items: items}
}

func (p *texParser) skipSpaces() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t' || p.s[p.pos] == '\n' || p.s[p.pos] == '\r') {
		p.pos++
	}
}

func (p *texParser) parseGroup() *mathNode {
	p.skipSpaces()
	if p.pos < len(p.s) && p.s[p.pos] == '{' {
		p.pos++
		return p.parseSeq('}')
	}
	return p.parseAtom()
}

func (p *texParser) parseAtom() *mathNode {
	p.skipSpaces()
	if p.pos >= len(p.s) {
		return nil
	}
	ch := p.s[p.pos]
	if ch == '{' {
		p.pos++
		return p.parseSeq('}')
	}
	if ch == '\\' {
		return p.parseCommand()
	}
	// Operators with breathing space around them.
	if ch == '+' || ch == '-' || ch == '=' || ch == '<' || ch == '>' {
		p.pos++
		sym := string(ch)
		if ch == '-' {
			sym = "−"
		}
		return &mathNode{kind: mnSeq, items: []*mathNode{
			{kind: mnSpace, space: 0.16},
			{kind: mnText, text: sym},
			{kind: mnSpace, space: 0.16},
		}}
	}
	if ch == ',' || ch == ';' {
		p.pos++
		return &mathNode{kind: mnSeq, items: []*mathNode{
			{kind: mnText, text: string(ch)},
			{kind: mnSpace, space: 0.16},
		}}
	}
	// Read numbers as upright run
	if ch >= '0' && ch <= '9' {
		start := p.pos
		for p.pos < len(p.s) && ((p.s[p.pos] >= '0' && p.s[p.pos] <= '9') || p.s[p.pos] == '.') {
			p.pos++
		}
		return &mathNode{kind: mnText, text: p.s[start:p.pos]}
	}
	// Single Latin variable -> italic math letter
	if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') {
		p.pos++
		return &mathNode{kind: mnText, text: string(ch), italic: true}
	}
	// Decode UTF-8 rune
	r := rune(ch)
	size := 1
	if ch >= 0x80 {
		for _, rr := range p.s[p.pos:] {
			r = rr
			size = len(string(rr))
			break
		}
	}
	p.pos += size
	return &mathNode{kind: mnText, text: string(r)}
}

func (p *texParser) parseCommand() *mathNode {
	p.pos++ // skip '\'
	if p.pos >= len(p.s) {
		return &mathNode{kind: mnText, text: `\`}
	}
	ch := p.s[p.pos]
	// Single-symbol spacing / escape commands
	if !unicode.IsLetter(rune(ch)) {
		p.pos++
		switch ch {
		case ',':
			return &mathNode{kind: mnSpace, space: 0.16}
		case ';':
			return &mathNode{kind: mnSpace, space: 0.25}
		case ':':
			return &mathNode{kind: mnSpace, space: 0.20}
		case '!':
			return &mathNode{kind: mnSpace, space: 0}
		case ' ':
			return &mathNode{kind: mnSpace, space: 0.25}
		case '{', '}', '%', '_', '&', '#', '$':
			return &mathNode{kind: mnText, text: string(ch)}
		case '\\':
			return &mathNode{kind: mnSpace, space: 0.4}
		default:
			return &mathNode{kind: mnText, text: string(ch)}
		}
	}
	start := p.pos
	for p.pos < len(p.s) && unicode.IsLetter(rune(p.s[p.pos])) {
		p.pos++
	}
	cmd := p.s[start:p.pos]

	switch cmd {
	case "frac", "dfrac", "tfrac":
		num := p.parseGroup()
		den := p.parseGroup()
		return &mathNode{kind: mnFrac, num: num, den: den}
	case "sqrt":
		p.skipSpaces()
		var idx *mathNode
		if p.pos < len(p.s) && p.s[p.pos] == '[' {
			p.pos++
			idx = p.parseSeq(']')
		}
		body := p.parseGroup()
		return &mathNode{kind: mnSqrt, base: body, sup: idx}
	case "sum":
		return &mathNode{kind: mnBigOp, text: "∑"}
	case "prod":
		return &mathNode{kind: mnBigOp, text: "∏"}
	case "int":
		return &mathNode{kind: mnBigOp, text: "∫"}
	case "oint":
		return &mathNode{kind: mnBigOp, text: "∮"}
	case "lim":
		return &mathNode{kind: mnBigOp, text: "lim"}
	case "left", "right", "big", "Big", "bigg", "Bigg":
		p.skipSpaces()
		if p.pos < len(p.s) {
			if p.s[p.pos] == '.' {
				p.pos++
				return &mathNode{kind: mnSpace, space: 0}
			}
			return p.parseAtom()
		}
		return nil
	case "text", "mathrm", "operatorname", "textrm":
		return p.parsePlainTextGroup(false, false)
	case "mathbf", "textbf", "boldsymbol":
		return p.parsePlainTextGroup(false, true)
	case "mathit", "textit":
		return p.parsePlainTextGroup(true, false)
	case "mathbb":
		return p.parseStyledAlphabet(blackboardMap)
	case "mathcal":
		return p.parseStyledAlphabet(calligraphicMap)
	case "quad":
		return &mathNode{kind: mnSpace, space: 0.9}
	case "qquad":
		return &mathNode{kind: mnSpace, space: 1.6}
	case "sin", "cos", "tan", "cot", "sec", "csc", "arcsin", "arccos", "arctan", "sinh", "cosh", "tanh", "log", "ln", "exp", "max", "min", "sup", "inf", "det", "dim", "ker", "arg", "gcd", "mod", "Pr":
		return &mathNode{kind: mnSeq, items: []*mathNode{
			{kind: mnText, text: cmd},
			{kind: mnSpace, space: 0.14},
		}}
	}

	if sym, ok := texSymbols[cmd]; ok {
		if texSpacedOps[cmd] {
			return &mathNode{kind: mnSeq, items: []*mathNode{
				{kind: mnSpace, space: 0.16},
				{kind: mnText, text: sym},
				{kind: mnSpace, space: 0.16},
			}}
		}
		return &mathNode{kind: mnText, text: sym}
	}
	return &mathNode{kind: mnText, text: cmd}
}

func (p *texParser) parsePlainTextGroup(italic, bold bool) *mathNode {
	p.skipSpaces()
	if p.pos < len(p.s) && p.s[p.pos] == '{' {
		p.pos++
		depth := 1
		start := p.pos
		for p.pos < len(p.s) && depth > 0 {
			switch p.s[p.pos] {
			case '{':
				depth++
			case '}':
				depth--
			}
			p.pos++
		}
		end := p.pos
		if depth == 0 && end > start {
			end--
		}
		return &mathNode{kind: mnText, text: p.s[start:end], italic: italic, bold: bold}
	}
	return p.parseAtom()
}

func (p *texParser) parseStyledAlphabet(table map[byte]string) *mathNode {
	inner := p.parsePlainTextGroup(false, false)
	if inner == nil {
		return nil
	}
	var b strings.Builder
	for i := 0; i < len(inner.text); i++ {
		if mapped, ok := table[inner.text[i]]; ok {
			b.WriteString(mapped)
		} else {
			b.WriteByte(inner.text[i])
		}
	}
	return &mathNode{kind: mnText, text: b.String()}
}

var blackboardMap = map[byte]string{
	'C': "ℂ", 'H': "ℍ", 'N': "ℕ", 'P': "ℙ", 'Q': "ℚ", 'R': "ℝ", 'Z': "ℤ", 'E': "𝔼",
}

var calligraphicMap = map[byte]string{
	'A': "𝒜", 'B': "ℬ", 'C': "𝒞", 'D': "𝒟", 'E': "ℰ", 'F': "ℱ", 'G': "𝒢",
	'H': "ℋ", 'I': "ℐ", 'J': "𝒥", 'K': "𝒦", 'L': "ℒ", 'M': "ℳ", 'N': "𝒩",
	'O': "𝒪", 'P': "𝒫", 'Q': "𝒬", 'R': "ℛ", 'S': "𝒮", 'T': "𝒯", 'U': "𝒰",
	'V': "𝒱", 'W': "𝒲", 'X': "𝒳", 'Y': "𝒴", 'Z': "𝒵",
}

var texSpacedOps = map[string]bool{
	"pm": true, "mp": true, "times": true, "cdot": true, "div": true,
	"le": true, "leq": true, "ge": true, "geq": true, "ne": true, "neq": true,
	"approx": true, "equiv": true, "sim": true, "simeq": true, "propto": true,
	"to": true, "rightarrow": true, "leftarrow": true, "Rightarrow": true, "Leftarrow": true, "iff": true, "leftrightarrow": true,
	"in": true, "notin": true, "subset": true, "subseteq": true, "supset": true, "cup": true, "cap": true,
	"land": true, "lor": true, "oplus": true, "otimes": true,
}

var texSymbols = map[string]string{
	// Greek lowercase
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ϵ", "varepsilon": "ε",
	"zeta": "ζ", "eta": "η", "theta": "θ", "vartheta": "ϑ", "iota": "ι", "kappa": "κ",
	"lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ", "pi": "π", "varpi": "ϖ",
	"rho": "ρ", "varrho": "ϱ", "sigma": "σ", "varsigma": "ς", "tau": "τ", "upsilon": "υ",
	"phi": "ϕ", "varphi": "φ", "chi": "χ", "psi": "ψ", "omega": "ω",
	// Greek uppercase
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ",
	"Pi": "Π", "Sigma": "Σ", "Upsilon": "Υ", "Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
	// Operators & relations
	"infty": "∞", "pm": "±", "mp": "∓", "times": "×", "cdot": "·", "div": "÷",
	"le": "≤", "leq": "≤", "ge": "≥", "geq": "≥", "ne": "≠", "neq": "≠",
	"approx": "≈", "equiv": "≡", "sim": "∼", "simeq": "≃", "propto": "∝",
	"to": "→", "rightarrow": "→", "leftarrow": "←", "Rightarrow": "⇒", "Leftarrow": "⇐",
	"leftrightarrow": "↔", "iff": "⇔", "mapsto": "↦",
	"in": "∈", "notin": "∉", "subset": "⊂", "subseteq": "⊆", "supset": "⊃", "supseteq": "⊇",
	"cup": "∪", "cap": "∩", "emptyset": "∅", "varnothing": "∅",
	"forall": "∀", "exists": "∃", "neg": "¬", "land": "∧", "lor": "∨",
	"partial": "∂", "nabla": "∇", "angle": "∠", "perp": "⊥", "parallel": "∥",
	"dots": "…", "ldots": "…", "cdots": "⋯", "vdots": "⋮", "ddots": "⋱",
	"oplus": "⊕", "otimes": "⊗", "circ": "∘", "star": "⋆", "dagger": "†",
	"langle": "⟨", "rangle": "⟩", "lceil": "⌈", "rceil": "⌉", "lfloor": "⌊", "rfloor": "⌋",
	"hbar": "ℏ", "ell": "ℓ", "Re": "ℜ", "Im": "ℑ", "aleph": "ℵ",
}

// suppress unused math import check if needed
var _ = math.Floor
