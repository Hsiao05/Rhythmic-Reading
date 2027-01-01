package doc

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// hasClassToken checks whether an HTML element's class attribute contains token (case-insensitive).
func hasClassToken(n *html.Node, token string) bool {
	cls := htmlAttr(n, "class")
	if cls == "" {
		return false
	}
	for _, f := range strings.Fields(cls) {
		if strings.EqualFold(f, token) {
			return true
		}
	}
	return false
}

// isMathContainer reports whether el represents a self-contained math formula node
// (Wikipedia MediaWiki math, native MathML <math>, KaTeX, MathJax, Zhihu/Notion data-tex).
func isMathContainer(el *html.Node) bool {
	if el == nil || el.Type != html.ElementNode {
		return false
	}
	switch el.Data {
	case "math", "mjx-container":
		return true
	case "script":
		typ := strings.ToLower(strings.TrimSpace(htmlAttr(el, "type")))
		return strings.HasPrefix(typ, "math/tex")
	case "img":
		cls := strings.ToLower(htmlAttr(el, "class"))
		if (strings.Contains(cls, "mwe-math-fallback-image") || hasClassToken(el, "tex")) &&
			strings.TrimSpace(htmlAttr(el, "alt")) != "" {
			return true
		}
		return false
	}
	for _, attr := range []string{"data-latex", "data-tex", "data-math", "data-formula"} {
		if strings.TrimSpace(htmlAttr(el, attr)) != "" {
			return true
		}
	}
	for _, tok := range []string{
		"mwe-math-element", "katex-display", "katex", "ztext-math",
		"math-inline", "math-display", "MathJax",
	} {
		if hasClassToken(el, tok) {
			if tok == "MathJax" {
				// Only intercept MathJax v2 span if it contains assistive MathML or LaTeX data.
				return findDescendantTag(el, "math") != nil
			}
			return true
		}
	}
	return false
}

// isDisplayMathNode reports whether a math container is explicitly block/display math.
func isDisplayMathNode(el *html.Node) bool {
	if el == nil || el.Type != html.ElementNode {
		return false
	}
	if el.Data == "math" && strings.EqualFold(htmlAttr(el, "display"), "block") {
		return true
	}
	if el.Data == "mjx-container" && strings.EqualFold(htmlAttr(el, "display"), "true") {
		return true
	}
	if el.Data == "script" && strings.Contains(strings.ToLower(htmlAttr(el, "type")), "mode=display") {
		return true
	}
	cls := strings.ToLower(htmlAttr(el, "class"))
	if strings.Contains(cls, "katex-display") ||
		strings.Contains(cls, "mwe-math-element-display") ||
		strings.Contains(cls, "mwe-math-fallback-image-display") ||
		strings.Contains(cls, "math-display") {
		return true
	}
	if el.Data == "div" && isMathContainer(el) {
		return true
	}
	return false
}

// extractMathNode extracts rendered math Inlines from a math HTML/MathML element.
// Priority:
//  1. Explicit TeX attributes (data-latex / data-tex / data-math / data-formula)
//  2. <script type="math/tex">
//  3. <img class="mwe-math-fallback-image-*" alt="...">
//  4. <annotation encoding="application/x-tex"> (Wikipedia, KaTeX, Pandoc, arXiv)
//  5. <math alttext="..."> (Wikipedia TeX annotation attribute)
//  6. Descendant fallback <img alt="...">
//  7. Native MathML DOM presentation renderer (<mtable>, <mfrac>, <msqrt>, <msup>, etc.)
func extractMathNode(el *html.Node) ([]Inline, string) {
	if el == nil || el.Type != html.ElementNode {
		return nil, ""
	}
	for _, attr := range []string{"data-latex", "data-tex", "data-math", "data-formula"} {
		if tex := strings.TrimSpace(htmlAttr(el, attr)); tex != "" {
			return RenderLatexToInlines(tex)
		}
	}
	if el.Data == "script" {
		if tex := strings.TrimSpace(nodeRawText(el)); tex != "" {
			return RenderLatexToInlines(tex)
		}
		return nil, ""
	}
	if el.Data == "img" {
		if alt := strings.TrimSpace(htmlAttr(el, "alt")); alt != "" {
			return RenderLatexToInlines(alt)
		}
		return nil, ""
	}
	// Search for <annotation encoding="...tex..."> inside the subtree
	if tex := findTexAnnotation(el); tex != "" {
		return RenderLatexToInlines(tex)
	}
	// Search for <math> (or el itself if it is <math>)
	mathNode := el
	if mathNode.Data != "math" {
		mathNode = findDescendantTag(el, "math")
	}
	if mathNode != nil {
		if alt := strings.TrimSpace(htmlAttr(mathNode, "alttext")); alt != "" {
			// Wikipedia puts full LaTeX (e.g. "{\displaystyle ...}") into alttext.
			if strings.ContainsAny(alt, `\^_{}`) || !hasMathMLPresentationChildren(mathNode) {
				return RenderLatexToInlines(alt)
			}
		}
	}
	// Check fallback image inside mwe-math-element
	if imgAlt := findMathFallbackImgAlt(el); imgAlt != "" {
		return RenderLatexToInlines(imgAlt)
	}
	// Fall back to direct MathML DOM tree rendering
	if mathNode != nil {
		return renderMathMLToInlines(mathNode)
	}
	return nil, ""
}

func findDescendantTag(n *html.Node, tag string) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			if c.Data == tag {
				return c
			}
			if found := findDescendantTag(c, tag); found != nil {
				return found
			}
		}
	}
	return nil
}

func findTexAnnotation(n *html.Node) string {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			if c.Data == "annotation" {
				enc := strings.ToLower(htmlAttr(c, "encoding"))
				if enc == "" || strings.Contains(enc, "tex") {
					if tex := strings.TrimSpace(nodeRawText(c)); tex != "" {
						return tex
					}
				}
			}
			if found := findTexAnnotation(c); found != "" {
				return found
			}
		}
	}
	return ""
}

func findMathFallbackImgAlt(n *html.Node) string {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			if c.Data == "img" {
				cls := strings.ToLower(htmlAttr(c, "class"))
				if strings.Contains(cls, "mwe-math-fallback-image") || hasClassToken(c, "tex") {
					if alt := strings.TrimSpace(htmlAttr(c, "alt")); alt != "" {
						return alt
					}
				}
			}
			if found := findMathFallbackImgAlt(c); found != "" {
				return found
			}
		}
	}
	return ""
}

func hasMathMLPresentationChildren(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			switch c.Data {
			case "mrow", "mi", "mn", "mo", "mfrac", "msqrt", "mroot", "msup", "msub", "msubsup", "mtable", "mtr", "mtd", "mstyle", "semantics":
				return true
			}
		}
	}
	return false
}

// mathElementChildren returns only direct element children (ignoring whitespace text nodes).
func mathElementChildren(n *html.Node) []*html.Node {
	var kids []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			kids = append(kids, c)
		}
	}
	return kids
}

// renderMathMLToInlines renders a native MathML DOM tree directly into styled Math Inlines
// with proper fractions, square roots, superscripts/subscripts, multi-row tables, and spacing.
func renderMathMLToInlines(root *html.Node) ([]Inline, string) {
	var out []Inline
	var plain strings.Builder

	lastChar := func() byte {
		s := plain.String()
		if len(s) == 0 {
			return 0
		}
		return s[len(s)-1]
	}

	lastRune := func() rune {
		s := plain.String()
		if s == "" {
			return 0
		}
		var r rune
		for _, ch := range s {
			r = ch
		}
		return r
	}

	trimTrailingSpace := func() {
		for len(out) > 0 && strings.HasSuffix(out[len(out)-1].Text, " ") {
			out[len(out)-1].Text = strings.TrimSuffix(out[len(out)-1].Text, " ")
			if out[len(out)-1].Text == "" {
				out = out[:len(out)-1]
			}
		}
		s := plain.String()
		trimmed := strings.TrimRight(s, " ")
		if len(trimmed) != len(s) {
			plain.Reset()
			plain.WriteString(trimmed)
		}
	}

	emit := func(txt string, sup, sub bool) {
		if txt == "" {
			return
		}
		if txt == " " {
			lc := lastChar()
			if lc == 0 || lc == ' ' || lc == '\n' || lc == '(' || lc == '[' || lc == '{' {
				return
			}
		}
		if len(out) > 0 && out[len(out)-1].Math && out[len(out)-1].Super == sup && out[len(out)-1].Sub == sub {
			out[len(out)-1].Text += txt
		} else {
			out = append(out, Inline{Text: txt, Math: true, Super: sup, Sub: sub})
		}
		plain.WriteString(txt)
	}

	isUnaryContext := func() bool {
		s := strings.TrimRight(plain.String(), " ")
		if s == "" {
			return true
		}
		var prev rune
		for _, ch := range s {
			prev = ch
		}
		switch prev {
		case '\n', '(', '[', '{', ',', ';', '=', '+', '−', '-', '±', '∓', '×', '·', '÷', '/', '≤', '≥', '≠', '≈', '≡', '→', '←', '↔', '⇒', '⇔':
			return true
		}
		return false
	}

	emitSpacedOp := func(sym string, sup, sub bool) {
		if sup || sub {
			emit(sym, sup, sub)
			return
		}
		lc := lastChar()
		if lc != 0 && lc != ' ' && lc != '\n' && lc != '(' && lc != '[' {
			emit(" ", false, false)
		}
		emit(sym, false, false)
		emit(" ", false, false)
	}

	var walk func(n *html.Node, sup, sub bool)
	walk = func(n *html.Node, sup, sub bool) {
		if n == nil {
			return
		}
		if n.Type == html.TextNode {
			t := cleanMathMLText(n.Data)
			if t != "" {
				emit(t, sup, sub)
			}
			return
		}
		if n.Type != html.ElementNode {
			return
		}

		switch n.Data {
		case "annotation", "annotation-xml", "mphantom":
			return

		case "semantics":
			kids := mathElementChildren(n)
			for _, k := range kids {
				if k.Data != "annotation" && k.Data != "annotation-xml" {
					walk(k, sup, sub)
					break
				}
			}

		case "mtable":
			rows := mathElementChildren(n)
			first := true
			for _, r := range rows {
				if r.Data != "mtr" && r.Data != "mlabeledtr" {
					continue
				}
				if !first {
					trimTrailingSpace()
					emit("\n", sup, sub)
				}
				first = false
				walk(r, sup, sub)
			}

		case "mtr", "mlabeledtr":
			cells := mathElementChildren(n)
			for ci, cell := range cells {
				if n.Data == "mlabeledtr" && ci == 0 {
					continue // skip equation label cell
				}
				walk(cell, sup, sub)
			}

		case "mtd":
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, sup, sub)
			}

		case "mfrac":
			kids := mathElementChildren(n)
			if len(kids) >= 2 {
				wrapWhole := !sup && !sub && endsWithFuncName(out)
				if wrapWhole {
					trimTrailingSpace()
					emit("(", false, false)
				} else if !sup && !sub && unicode.IsLetter(lastRune()) {
					emit(" ", false, false)
				}
				wrapNum := mathMLNeedsFracParens(kids[0])
				wrapDen := mathMLNeedsFracParens(kids[1])
				if wrapNum {
					emit("(", sup, sub)
				}
				walk(kids[0], sup, sub)
				if wrapNum {
					emit(")", sup, sub)
				}
				if sup || sub {
					emit("/", sup, sub)
				} else {
					emit(" / ", sup, sub)
				}
				if wrapDen {
					emit("(", sup, sub)
				}
				walk(kids[1], sup, sub)
				if wrapDen {
					emit(")", sup, sub)
				}
				if wrapWhole {
					emit(")", false, false)
				}
			}

		case "msqrt":
			emit("√(", sup, sub)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, sup, sub)
			}
			emit(")", sup, sub)

		case "mroot":
			kids := mathElementChildren(n)
			if len(kids) >= 2 {
				walk(kids[1], true, false)
				emit("√(", sup, sub)
				walk(kids[0], sup, sub)
				emit(")", sup, sub)
			} else if len(kids) == 1 {
				emit("√(", sup, sub)
				walk(kids[0], sup, sub)
				emit(")", sup, sub)
			}

		case "msup":
			kids := mathElementChildren(n)
			if len(kids) >= 2 {
				walk(kids[0], sup, sub)
				walk(kids[1], true, false)
				if !sup && !sub && endsWithFuncSup(out) && hasNextMathSiblingIdentifier(n) {
					emit(" ", false, false)
				}
			}

		case "msub":
			kids := mathElementChildren(n)
			if len(kids) >= 2 {
				walk(kids[0], sup, sub)
				walk(kids[1], false, true)
			}

		case "msubsup":
			kids := mathElementChildren(n)
			if len(kids) >= 3 {
				walk(kids[0], sup, sub)
				walk(kids[1], false, true)
				walk(kids[2], true, false)
			}

		case "munder":
			kids := mathElementChildren(n)
			if len(kids) >= 2 {
				walk(kids[0], sup, sub)
				walk(kids[1], false, true)
			}

		case "mover":
			kids := mathElementChildren(n)
			if len(kids) >= 2 {
				walk(kids[0], sup, sub)
				overTxt := strings.TrimSpace(cleanMathMLText(nodeRawText(kids[1])))
				switch overTxt {
				case "¯", "‾", "−", "-":
					emit("\u0304", sup, sub)
				case "^", "ˆ":
					emit("\u0302", sup, sub)
				case "~", "˜":
					emit("\u0303", sup, sub)
				case "→", "⃗":
					emit("\u20D7", sup, sub)
				default:
					walk(kids[1], true, false)
				}
			}

		case "munderover":
			kids := mathElementChildren(n)
			if len(kids) >= 3 {
				walk(kids[0], sup, sub)
				walk(kids[1], false, true)
				walk(kids[2], true, false)
			}

		case "mfenced":
			open := htmlAttr(n, "open")
			if open == "" {
				open = "("
			}
			closeDelim := htmlAttr(n, "close")
			if closeDelim == "" {
				closeDelim = ")"
			}
			sep := htmlAttr(n, "separators")
			if sep == "" {
				sep = ","
			}
			emit(open, sup, sub)
			kids := mathElementChildren(n)
			for i, k := range kids {
				if i > 0 {
					emit(sep+" ", sup, sub)
				}
				walk(k, sup, sub)
			}
			emit(closeDelim, sup, sub)

		case "mspace":
			emit(" ", sup, sub)

		case "mi":
			t := strings.TrimSpace(cleanMathMLText(nodeRawText(n)))
			if t == "" {
				return
			}
			if latexFuncNames[t] {
				if !sup && !sub {
					lr := lastRune()
					if unicode.IsLetter(lr) || unicode.IsDigit(lr) || lr == ')' || lr == ']' {
						emit(" ", false, false)
					}
				}
				emit(t, sup, sub)
				if !sup && !sub && hasNextMathSiblingArg(n) {
					emit(" ", false, false)
				}
			} else {
				emit(t, sup, sub)
			}

		case "mn":
			t := strings.TrimSpace(cleanMathMLText(nodeRawText(n)))
			if t != "" {
				emit(t, sup, sub)
			}

		case "mtext":
			t := cleanMathMLText(nodeRawText(n))
			if t != "" {
				emit(t, sup, sub)
			}

		case "mo":
			raw := strings.TrimSpace(nodeRawText(n))
			// Handle invisible MathML operators explicitly
			if raw == "\u2061" { // Function Application (e.g. sin ⁡ x)
				if !sup && !sub && hasNextMathSiblingIdentifier(n) {
					emit(" ", false, false)
				}
				return
			}
			if raw == "\u2062" || raw == "\u2063" || raw == "\u2064" || raw == "" {
				return
			}
			t := cleanMathMLText(raw)
			if t == "" {
				return
			}
			if t == "-" {
				t = "−"
			}
			switch t {
			case "=", "≠", "≤", "≥", "≈", "≡", "∼", "≃", "∝", "→", "←", "↔", "⇒", "⇐", "⇔", "∈", "∉", "⊂", "⊃", "⊆", "⊇", "∪", "∩", "×", "·", "÷":
				emitSpacedOp(t, sup, sub)
			case "+", "−", "±", "∓":
				if isUnaryContext() {
					emit(t, sup, sub)
				} else {
					emitSpacedOp(t, sup, sub)
				}
			case ",", ";":
				emit(t, sup, sub)
				if !sup && !sub {
					emit(" ", false, false)
				}
			default:
				emit(t, sup, sub)
			}

		default:
			// <math>, <mrow>, <mstyle>, <mpadded>, <menclose>, etc.
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, sup, sub)
			}
		}
	}

	walk(root, false, false)
	trimTrailingSpace()
	return out, plain.String()
}

func cleanMathMLText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\u2061', '\u2062', '\u2063', '\u2064', '\u200B', '\uFEFF':
			continue
		case '\u00A0', '\u2009', '\u200A', '\u202F':
			b.WriteByte(' ')
		case '\r', '\n', '\t':
			// Ignore formatting whitespace in MathML XML source
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func nextMathElementSibling(n *html.Node) *html.Node {
	for s := n.NextSibling; s != nil; s = s.NextSibling {
		if s.Type == html.ElementNode {
			return s
		}
	}
	return nil
}

func hasNextMathSiblingIdentifier(n *html.Node) bool {
	nx := nextMathElementSibling(n)
	if nx == nil {
		return false
	}
	// Skip invisible operators
	if nx.Data == "mo" {
		raw := strings.TrimSpace(nodeRawText(nx))
		if raw == "\u2061" || raw == "\u2062" {
			nx = nextMathElementSibling(nx)
			if nx == nil {
				return false
			}
		}
	}
	switch nx.Data {
	case "mi", "mn", "mfrac", "msqrt", "mroot", "msup", "msub", "msubsup", "mrow":
		first := strings.TrimSpace(cleanMathMLText(nodeRawText(nx)))
		if first != "" && first[0] != '(' && first[0] != '[' && first[0] != ')' && first[0] != ']' {
			return true
		}
	}
	return false
}

func isMathScriptContainer(n *html.Node) bool {
	if n == nil || n.Type != html.ElementNode {
		return false
	}
	switch n.Data {
	case "msup", "msub", "msubsup", "munder", "mover", "munderover", "mfrac", "mroot":
		return true
	}
	return false
}

func hasNextMathSiblingArg(n *html.Node) bool {
	if isMathScriptContainer(n.Parent) {
		return false
	}
	nx := nextMathElementSibling(n)
	if nx == nil {
		return false
	}
	if nx.Data == "mo" {
		raw := strings.TrimSpace(nodeRawText(nx))
		if raw == "\u2061" || raw == "\u2062" {
			return hasNextMathSiblingIdentifier(nx)
		}
		return false
	}
	return hasNextMathSiblingIdentifier(n)
}

func mathMLNeedsFracParens(n *html.Node) bool {
	if n == nil {
		return false
	}
	switch n.Data {
	case "mi", "mn", "mtext":
		return false
	case "mfrac":
		return true
	case "msup", "msub", "msubsup":
		return false
	}
	// Check if an <mrow> / <mstyle> contains multiple operands or binary operators (+, -, ±, etc.)
	kids := mathElementChildren(n)
	if len(kids) == 1 {
		return mathMLNeedsFracParens(kids[0])
	}
	if len(kids) >= 2 {
		// Check if it's already wrapped in parentheses (...)
		if kids[0].Data == "mo" && strings.TrimSpace(nodeRawText(kids[0])) == "(" &&
			kids[len(kids)-1].Data == "mo" && strings.TrimSpace(nodeRawText(kids[len(kids)-1])) == ")" {
			return false
		}
		// Count non-invisible children
		vis := 0
		for _, k := range kids {
			if k.Data == "mo" {
				raw := strings.TrimSpace(nodeRawText(k))
				if raw == "\u2061" || raw == "\u2062" || raw == "\u2063" {
					continue
				}
				if strings.ContainsAny(raw, "+-−±∓=×·") {
					return true
				}
			}
			if k.Data == "mfrac" {
				return true
			}
			vis++
		}
		if vis >= 2 {
			return true
		}
	}
	return false
}
