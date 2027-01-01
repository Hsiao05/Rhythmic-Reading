package doc

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

var (
	noiseTagSet = map[string]bool{
		"script": true, "style": true, "noscript": true, "svg": true,
		"canvas": true, "iframe": true, "nav": true, "footer": true,
		"aside": true, "form": true, "button": true, "input": true,
		"select": true, "textarea": true, "template": true, "dialog": true,
	}
	noiseClassRe = regexp.MustCompile(`(?i)\b(nav|navbar|sidebar|footer|header|comment|comments|breadcrumb|toc|menu|ad|ads|advert|banner|cookie|popup|modal|share|social|related|recommend|toolbar|pagination)\b`)
	goodClassRe  = regexp.MustCompile(`(?i)\b(article|content|post|entry|main|story|markdown|prose|body|reader|doc|text)\b`)
)

// UnwrapCFHTML extracts the HTML fragment from a Windows CF_HTML clipboard payload if present.
func UnwrapCFHTML(raw string) string {
	const startMarker = "<!--StartFragment-->"
	const endMarker = "<!--EndFragment-->"
	if i := strings.Index(raw, startMarker); i >= 0 {
		rest := raw[i+len(startMarker):]
		if j := strings.Index(rest, endMarker); j >= 0 {
			return strings.TrimSpace(rest[:j])
		}
		return strings.TrimSpace(rest)
	}
	// Strip CF_HTML metadata header lines if present without markers
	if strings.HasPrefix(raw, "Version:") {
		if idx := strings.Index(raw, "<"); idx >= 0 {
			return strings.TrimSpace(raw[idx:])
		}
	}
	return raw
}

// ParseHTML parses a full web page with Readability-style main content extraction.
func ParseHTML(rawHTML string, title string) *Document {
	return parseHTMLMode(rawHTML, title, true)
}

// ParseHTMLFragment parses a user-selected HTML clipboard fragment (CF_HTML) faithfully
// WITHOUT running Readability main-content pruning or class-name noise dropping, so
// 100% of what the user selected is preserved (while still stripping <script>/<style>/<button>).
func ParseHTMLFragment(rawHTML string, title string) *Document {
	return parseHTMLMode(rawHTML, title, false)
}

func parseHTMLMode(rawHTML string, title string, fullPage bool) *Document {
	rawHTML = UnwrapCFHTML(rawHTML)
	root, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return ParsePlainText(rawHTML, title)
	}

	d := &Document{
		Title:  title,
		Format: "html",
	}

	if fullPage && d.Title == "" {
		d.Title = extractHTMLTitle(root)
	}

	contentRoot := root
	if fullPage {
		if main := selectMainContent(root); main != nil {
			contentRoot = main
		}
	} else {
		if body := findBodyNode(root); body != nil {
			contentRoot = body
		}
	}
	walkHTMLBlocks(contentRoot, d, 0, fullPage)

	if fullPage && len(d.Blocks) == 0 && contentRoot != root {
		walkHTMLBlocks(root, d, 0, true)
	}
	if fullPage && d.Title == "" {
		for _, b := range d.Blocks {
			if b.Kind == BlockHeading && b.Text != "" {
				d.Title = b.Text
				break
			}
		}
	}
	if fullPage && d.Title == "" {
		d.Title = "网页文档"
	}
	d.BuildOutline()
	return d
}

func findBodyNode(n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.Data == "body" {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if b := findBodyNode(c); b != nil {
			return b
		}
	}
	return nil
}

func extractHTMLTitle(root *html.Node) string {
	var ogTitle, docTitle, h1Title string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "meta":
				if htmlAttr(n, "property") == "og:title" || htmlAttr(n, "name") == "twitter:title" {
					if c := strings.TrimSpace(htmlAttr(n, "content")); c != "" && ogTitle == "" {
						ogTitle = c
					}
				}
			case "title":
				if docTitle == "" {
					docTitle = cleanSpaces(nodePlainText(n))
				}
			case "h1":
				if h1Title == "" {
					h1Title = cleanSpaces(nodePlainText(n))
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	if h1Title != "" {
		return h1Title
	}
	if ogTitle != "" {
		return ogTitle
	}
	return docTitle
}

func selectMainContent(root *html.Node) *html.Node {
	var best *html.Node
	bestScore := 0.0

	var body *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "body" {
				body = n
			}
			if noiseTagSet[n.Data] || isNoiseNode(n) {
				return
			}
			switch n.Data {
			case "article", "main", "section", "div":
				sc := scoreContentNode(n)
				if sc > bestScore {
					bestScore = sc
					best = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	if best != nil && bestScore >= 40 {
		return best
	}
	if body != nil {
		return body
	}
	return root
}

func scoreContentNode(n *html.Node) float64 {
	var pChars, linkChars, pCount int
	var walk func(*html.Node, bool)
	walk = func(cur *html.Node, inLink bool) {
		if cur.Type == html.ElementNode {
			if noiseTagSet[cur.Data] || isNoiseNode(cur) {
				return
			}
			if cur.Data == "a" {
				inLink = true
			}
			if cur.Data == "p" || cur.Data == "li" || cur.Data == "blockquote" {
				pCount++
			}
		}
		if cur.Type == html.TextNode {
			t := strings.TrimSpace(cur.Data)
			if t != "" {
				rl := utf8.RuneCountInString(t)
				pChars += rl
				if inLink {
					linkChars += rl
				}
			}
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inLink)
		}
	}
	walk(n, false)
	if pChars < 40 {
		return 0
	}
	linkDensity := float64(linkChars) / float64(pChars)
	score := float64(pChars)*(1.0-linkDensity*0.85) + float64(pCount)*18
	if n.Data == "article" {
		score *= 1.45
	} else if n.Data == "main" {
		score *= 1.25
	}
	ident := htmlAttr(n, "class") + " " + htmlAttr(n, "id")
	if goodClassRe.MatchString(ident) {
		score *= 1.2
	}
	return score
}

func isNoiseNode(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	if htmlAttr(n, "aria-hidden") == "true" || htmlAttr(n, "hidden") != "" {
		return true
	}
	style := strings.ToLower(htmlAttr(n, "style"))
	if strings.Contains(style, "display:none") || strings.Contains(style, "display: none") {
		return true
	}
	if n.Data == "body" || n.Data == "html" || n.Data == "article" || n.Data == "main" {
		return false
	}
	ident := htmlAttr(n, "class") + " " + htmlAttr(n, "id")
	if ident != " " && noiseClassRe.MatchString(ident) && !goodClassRe.MatchString(ident) {
		return true
	}
	return false
}

func isBlockTag(tag string) bool {
	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6", "p", "div", "section", "article", "main",
		"blockquote", "pre", "ul", "ol", "li", "table", "hr", "header", "footer",
		"figure", "figcaption", "dl", "dt", "dd", "address", "details", "summary":
		return true
	}
	return false
}

func walkHTMLBlocks(n *html.Node, d *Document, listDepth int, filterNoise bool) {
	var inlineBuf []Inline
	var plainBuf strings.Builder

	flushInline := func() {
		inls := trimInlines(inlineBuf)
		if isPureMathInlines(inls) {
			plain := strings.TrimSpace(plainBuf.String())
			if plain != "" {
				d.Blocks = append(d.Blocks, Block{
					Kind:    BlockMath,
					Text:    plain,
					Inlines: inls,
				})
			}
		} else {
			plain := cleanSpaces(plainBuf.String())
			if plain != "" {
				d.Blocks = append(d.Blocks, Block{
					Kind:    BlockParagraph,
					Text:    plain,
					Inlines: inls,
				})
			}
		}
		inlineBuf = nil
		plainBuf.Reset()
	}

	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			txt := collapseSpace(c.Data)
			if txt != "" {
				inlineBuf = append(inlineBuf, Inline{Text: txt})
				plainBuf.WriteString(txt)
			}
			continue
		}
		if c.Type != html.ElementNode {
			continue
		}
		// Intercept math containers BEFORE noiseTagSet / isNoiseNode so Wikipedia
		// <span class="mwe-math-element">, <math>, KaTeX, MathJax, and <script type="math/tex">
		// are never dropped as hidden/script noise!
		if isMathContainer(c) {
			inls, pl := extractMathNode(c)
			if strings.TrimSpace(pl) != "" {
				if isDisplayMathNode(c) || strings.Contains(pl, "\n") {
					flushInline()
					d.Blocks = append(d.Blocks, Block{
						Kind:    BlockMath,
						Text:    strings.TrimSpace(pl),
						Inlines: trimInlines(inls),
					})
				} else {
					inlineBuf = append(inlineBuf, inls...)
					plainBuf.WriteString(pl)
				}
			}
			continue
		}
		if noiseTagSet[c.Data] || (filterNoise && isNoiseNode(c)) {
			continue
		}
		// Keep inline elements (<a>, <sup>, <span>, <b>, <i>, <code>, etc.) in the SAME paragraph!
		if !isBlockTag(c.Data) {
			inls, pl := collectSingleInlineNode(c, Inline{})
			if pl != "" {
				inlineBuf = append(inlineBuf, inls...)
				plainBuf.WriteString(pl)
			}
			continue
		}

		flushInline()
		switch c.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			lvl := int(c.Data[1] - '0')
			inlines, plain := collectHTMLInlines(c, Inline{})
			plain = cleanSpaces(plain)
			if plain != "" {
				d.Blocks = append(d.Blocks, Block{Kind: BlockHeading, Level: lvl, Text: plain, Inlines: inlines})
			}
		case "p":
			inlines, plain := collectHTMLInlines(c, Inline{})
			if isPureMathInlines(inlines) {
				plain = strings.TrimSpace(plain)
				if plain != "" {
					d.Blocks = append(d.Blocks, Block{Kind: BlockMath, Text: plain, Inlines: inlines})
				}
			} else {
				plain = cleanSpaces(plain)
				if plain != "" {
					d.Blocks = append(d.Blocks, Block{Kind: BlockParagraph, Text: plain, Inlines: inlines})
				}
			}
		case "blockquote":
			inlines, plain := collectHTMLInlines(c, Inline{})
			plain = cleanSpaces(plain)
			if plain != "" {
				d.Blocks = append(d.Blocks, Block{Kind: BlockQuote, Text: plain, Inlines: inlines})
			}
		case "pre":
			code := strings.TrimRight(nodeRawText(c), "\n")
			if strings.TrimSpace(code) != "" {
				d.Blocks = append(d.Blocks, Block{Kind: BlockCode, Text: code})
			}
		case "ul", "ol":
			ordered := c.Data == "ol"
			idx := 1
			for li := c.FirstChild; li != nil; li = li.NextSibling {
				if li.Type == html.ElementNode && li.Data == "li" {
					inlines, plain := collectHTMLInlines(li, Inline{})
					plain = cleanSpaces(plain)
					if plain != "" {
						d.Blocks = append(d.Blocks, Block{
							Kind:       BlockListItem,
							Level:      listDepth,
							Ordered:    ordered,
							OrderIndex: idx,
							Text:       plain,
							Inlines:    inlines,
						})
						idx++
					}
				}
			}
		case "table":
			if tb, ok := parseHTMLTable(c); ok {
				d.Blocks = append(d.Blocks, tb)
			}
		case "hr":
			d.Blocks = append(d.Blocks, Block{Kind: BlockRule})
		default:
			if hasBlockChildren(c) {
				walkHTMLBlocks(c, d, listDepth, filterNoise)
			} else {
				inlines, plain := collectHTMLInlines(c, Inline{})
				if isPureMathInlines(inlines) {
					plain = strings.TrimSpace(plain)
					if plain != "" {
						d.Blocks = append(d.Blocks, Block{Kind: BlockMath, Text: plain, Inlines: inlines})
					}
				} else {
					plain = cleanSpaces(plain)
					if plain != "" {
						d.Blocks = append(d.Blocks, Block{Kind: BlockParagraph, Text: plain, Inlines: inlines})
					}
				}
			}
		}
	}
	flushInline()
}

func collectSingleInlineNode(el *html.Node, st Inline) ([]Inline, string) {
	if el.Type != html.ElementNode {
		return nil, ""
	}
	if isMathContainer(el) {
		return extractMathNode(el)
	}
	if noiseTagSet[el.Data] {
		return nil, ""
	}
	if el.Data == "br" {
		return []Inline{{Text: "\n"}}, "\n"
	}
	next := st
	switch el.Data {
	case "strong", "b":
		next.Bold = true
	case "em", "i":
		next.Italic = true
	case "code", "kbd", "samp":
		next.Code = true
	case "del", "s", "strike":
		next.Strike = true
	case "a":
		if href := strings.TrimSpace(htmlAttr(el, "href")); strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
			next.Link = href
		}
	}
	return collectHTMLInlines(el, next)
}

func hasBlockChildren(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			switch c.Data {
			case "div", "section", "article", "main", "p", "h1", "h2", "h3", "h4", "h5", "h6",
				"ul", "ol", "blockquote", "pre", "table", "hr", "header", "figure", "dl", "dt", "dd":
				return true
			}
			if hasBlockChildren(c) {
				return true
			}
		}
	}
	return false
}

func parseHTMLTable(tbl *html.Node) (Block, bool) {
	var headers []string
	var rows [][]string
	var walkRows func(*html.Node, bool)
	walkRows = func(n *html.Node, inThead bool) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			switch c.Data {
			case "thead":
				walkRows(c, true)
			case "tbody", "tfoot":
				walkRows(c, false)
			case "tr":
				var cells []string
				allTH := true
				for cell := c.FirstChild; cell != nil; cell = cell.NextSibling {
					if cell.Type == html.ElementNode && (cell.Data == "td" || cell.Data == "th") {
						if cell.Data != "th" {
							allTH = false
						}
						cells = append(cells, cleanSpaces(nodePlainText(cell)))
					}
				}
				if len(cells) > 0 {
					if len(headers) == 0 && (inThead || allTH) {
						headers = cells
					} else {
						rows = append(rows, cells)
					}
				}
			}
		}
	}
	walkRows(tbl, false)
	if len(headers) == 0 && len(rows) > 0 {
		headers = rows[0]
		rows = rows[1:]
	}
	if len(headers) == 0 && len(rows) == 0 {
		return Block{}, false
	}
	return Block{Kind: BlockTable, Headers: headers, Rows: rows}, true
}

func collectHTMLInlines(n *html.Node, st Inline) ([]Inline, string) {
	var out []Inline
	var plain strings.Builder
	var walk func(*html.Node, Inline)
	walk = func(cur *html.Node, s Inline) {
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			switch c.Type {
			case html.TextNode:
				txt := collapseSpace(c.Data)
				if txt != "" {
					frag := s
					frag.Text = txt
					out = append(out, frag)
					plain.WriteString(txt)
				}
			case html.ElementNode:
				if isMathContainer(c) {
					inls, pl := extractMathNode(c)
					if pl != "" {
						out = append(out, inls...)
						plain.WriteString(pl)
					}
					continue
				}
				if noiseTagSet[c.Data] {
					continue
				}
				next := s
				switch c.Data {
				case "strong", "b":
					next.Bold = true
				case "em", "i":
					next.Italic = true
				case "code", "kbd", "samp":
					next.Code = true
				case "del", "s", "strike":
					next.Strike = true
				case "a":
					if href := strings.TrimSpace(htmlAttr(c, "href")); strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
						next.Link = href
					}
				case "br":
					frag := s
					frag.Text = "\n"
					out = append(out, frag)
					plain.WriteByte('\n')
					continue
				}
				walk(c, next)
			}
		}
	}
	walk(n, st)
	return trimInlines(out), plain.String()
}

func htmlAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func nodePlainText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
		} else if cur.Type == html.ElementNode {
			if isMathContainer(cur) {
				_, pl := extractMathNode(cur)
				b.WriteString(pl)
				return
			}
			if !noiseTagSet[cur.Data] {
				for c := cur.FirstChild; c != nil; c = c.NextSibling {
					walk(c)
				}
			}
		}
	}
	walk(n)
	return b.String()
}

func nodeRawText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func collapseSpace(s string) string {
	var b strings.Builder
	prevSpace := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
		} else {
			b.WriteRune(r)
			prevSpace = false
		}
	}
	return b.String()
}

func cleanSpaces(s string) string {
	return strings.TrimSpace(collapseSpace(s))
}
