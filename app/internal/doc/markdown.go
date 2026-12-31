package doc

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

var mdParser = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM,
	),
)

// ParseMarkdown parses CommonMark + GFM (tables, strikethrough, task lists, autolinks)
// plus block/inline LaTeX math ($$...$$, \[...\], $...$, \(...\)) and proper Markdown
// backslash unescaping & soft-break preservation.
func ParseMarkdown(src string, title string) *Document {
	norm := strings.ReplaceAll(src, "\r\n", "\n")
	// Protect block math ($$...$$ and \[...\]) as fenced math blocks before goldmark parses
	// so goldmark does not eat backslashes or underscores inside equations.
	norm = protectBlockMath(norm)
	raw := []byte(norm)
	root := mdParser.Parser().Parse(text.NewReader(raw))

	d := &Document{
		Title:  title,
		Format: "markdown",
	}
	walkMDBlocks(root, raw, d, 0)

	if d.Title == "" {
		for _, b := range d.Blocks {
			if b.Kind == BlockHeading && b.Text != "" {
				d.Title = b.Text
				break
			}
		}
	}
	if d.Title == "" {
		d.Title = "Markdown 文档"
	}
	d.BuildOutline()
	return d
}

func protectBlockMath(src string) string {
	lines := strings.Split(src, "\n")
	var out []string
	inFence := false
	inMath := false
	mathEnd := ""
	var mathBuf []string

	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if !inMath && (strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~")) {
			inFence = !inFence
			out = append(out, line)
			continue
		}
		if inFence {
			out = append(out, line)
			continue
		}
		if inMath {
			if trim == mathEnd || strings.HasSuffix(trim, mathEnd) {
				body := strings.TrimSuffix(trim, mathEnd)
				if strings.TrimSpace(body) != "" {
					mathBuf = append(mathBuf, body)
				}
				out = append(out, "```__rr_math__", strings.Join(mathBuf, "\n"), "```")
				inMath = false
				mathBuf = nil
				continue
			}
			mathBuf = append(mathBuf, line)
			continue
		}
		// Single-line $$...$$ or \[...\]
		if strings.HasPrefix(trim, "$$") && strings.HasSuffix(trim, "$$") && len(trim) > 4 {
			inner := strings.TrimSpace(trim[2 : len(trim)-2])
			out = append(out, "```__rr_math__", inner, "```")
			continue
		}
		if strings.HasPrefix(trim, `\[`) && strings.HasSuffix(trim, `\]`) && len(trim) > 4 {
			inner := strings.TrimSpace(trim[2 : len(trim)-2])
			out = append(out, "```__rr_math__", inner, "```")
			continue
		}
		// Multi-line $$ or \[
		if trim == "$$" {
			inMath = true
			mathEnd = "$$"
			mathBuf = nil
			continue
		}
		if trim == `\[` {
			inMath = true
			mathEnd = `\]`
			mathBuf = nil
			continue
		}
		out = append(out, line)
	}
	if inMath && len(mathBuf) > 0 {
		out = append(out, "```__rr_math__", strings.Join(mathBuf, "\n"), "```")
	}
	return strings.Join(out, "\n")
}

func walkMDBlocks(parent ast.Node, src []byte, d *Document, listDepth int) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch node := n.(type) {
		case *ast.Heading:
			inlines, plain := collectInlines(node, src, Inline{})
			plain = strings.TrimSpace(plain)
			if plain != "" {
				d.Blocks = append(d.Blocks, Block{
					Kind:    BlockHeading,
					Level:   node.Level,
					Text:    plain,
					Inlines: inlines,
				})
			}
		case *ast.Paragraph:
			inlines, plain := collectInlines(node, src, Inline{})
			plain = strings.TrimSpace(plain)
			if plain != "" {
				d.Blocks = append(d.Blocks, Block{
					Kind:    BlockParagraph,
					Text:    plain,
					Inlines: inlines,
				})
			}
		case *ast.TextBlock:
			inlines, plain := collectInlines(node, src, Inline{})
			plain = strings.TrimSpace(plain)
			if plain != "" {
				d.Blocks = append(d.Blocks, Block{
					Kind:    BlockParagraph,
					Text:    plain,
					Inlines: inlines,
				})
			}
		case *ast.Blockquote:
			var parts []string
			var allInlines []Inline
			collectQuote(node, src, &parts, &allInlines)
			plain := strings.TrimSpace(strings.Join(parts, "\n"))
			if plain != "" {
				d.Blocks = append(d.Blocks, Block{
					Kind:    BlockQuote,
					Text:    plain,
					Inlines: allInlines,
				})
			}
		case *ast.FencedCodeBlock:
			lang := string(node.Language(src))
			code := strings.TrimRight(readBlockLines(node, src), "\n")
			if lang == "__rr_math__" || lang == "math" || lang == "latex" {
				inls, plain := RenderLatexToInlines(code)
				if plain != "" {
					d.Blocks = append(d.Blocks, Block{
						Kind:    BlockMath,
						Text:    plain,
						Inlines: inls,
					})
				}
			} else {
				d.Blocks = append(d.Blocks, Block{
					Kind:     BlockCode,
					Language: lang,
					Text:     code,
				})
			}
		case *ast.CodeBlock:
			code := readBlockLines(node, src)
			d.Blocks = append(d.Blocks, Block{
				Kind: BlockCode,
				Text: strings.TrimRight(code, "\n"),
			})
		case *ast.List:
			idx := node.Start
			if idx <= 0 {
				idx = 1
			}
			for li := node.FirstChild(); li != nil; li = li.NextSibling() {
				item, ok := li.(*ast.ListItem)
				if !ok {
					continue
				}
				walkListItem(item, src, d, listDepth, node.IsOrdered(), idx)
				idx++
			}
		case *ast.ThematicBreak:
			d.Blocks = append(d.Blocks, Block{Kind: BlockRule})
		case *extast.Table:
			tb := parseMDTable(node, src)
			if len(tb.Headers) > 0 || len(tb.Rows) > 0 {
				d.Blocks = append(d.Blocks, tb)
			}
		case *ast.HTMLBlock:
			rawHTML := readBlockLines(node, src)
			sub := ParseHTML(rawHTML, "")
			d.Blocks = append(d.Blocks, sub.Blocks...)
		default:
			if n.HasChildren() {
				walkMDBlocks(n, src, d, listDepth)
			}
		}
	}
}

func walkListItem(item *ast.ListItem, src []byte, d *Document, depth int, ordered bool, orderIdx int) {
	firstText := true
	for c := item.FirstChild(); c != nil; c = c.NextSibling() {
		switch cn := c.(type) {
		case *ast.Paragraph, *ast.TextBlock:
			task := 0
			if fc := cn.FirstChild(); fc != nil {
				if cb, ok := fc.(*extast.TaskCheckBox); ok {
					if cb.IsChecked {
						task = 2
					} else {
						task = 1
					}
				}
			}
			inlines, plain := collectInlines(cn, src, Inline{})
			plain = strings.TrimSpace(plain)
			if plain != "" {
				if firstText {
					d.Blocks = append(d.Blocks, Block{
						Kind:       BlockListItem,
						Level:      depth,
						Ordered:    ordered,
						OrderIndex: orderIdx,
						Task:       task,
						Text:       plain,
						Inlines:    inlines,
					})
					firstText = false
				} else {
					d.Blocks = append(d.Blocks, Block{
						Kind:    BlockParagraph,
						Text:    plain,
						Inlines: inlines,
					})
				}
			}
		case *ast.List:
			idx := cn.Start
			if idx <= 0 {
				idx = 1
			}
			for sub := cn.FirstChild(); sub != nil; sub = sub.NextSibling() {
				if subItem, ok := sub.(*ast.ListItem); ok {
					walkListItem(subItem, src, d, depth+1, cn.IsOrdered(), idx)
					idx++
				}
			}
		default:
			walkMDBlocks(c, src, d, depth+1)
		}
	}
}

func collectQuote(parent ast.Node, src []byte, parts *[]string, allInlines *[]Inline) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch cn := n.(type) {
		case *ast.Paragraph, *ast.TextBlock:
			inlines, plain := collectInlines(cn, src, Inline{})
			plain = strings.TrimSpace(plain)
			if plain != "" {
				if len(*parts) > 0 {
					*allInlines = append(*allInlines, Inline{Text: "\n"})
				}
				*parts = append(*parts, plain)
				*allInlines = append(*allInlines, inlines...)
			}
		default:
			if n.HasChildren() {
				collectQuote(n, src, parts, allInlines)
			}
		}
	}
}

func parseMDTable(tbl *extast.Table, src []byte) Block {
	b := Block{Kind: BlockTable}
	for _, al := range tbl.Alignments {
		switch al {
		case extast.AlignCenter:
			b.Aligns = append(b.Aligns, "center")
		case extast.AlignRight:
			b.Aligns = append(b.Aligns, "right")
		default:
			b.Aligns = append(b.Aligns, "left")
		}
	}
	for row := tbl.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []string
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			_, plain := collectInlines(cell, src, Inline{})
			cells = append(cells, strings.TrimSpace(plain))
		}
		switch row.(type) {
		case *extast.TableHeader:
			b.Headers = cells
		case *extast.TableRow:
			b.Rows = append(b.Rows, cells)
		}
	}
	return b
}

func readBlockLines(node ast.Node, src []byte) string {
	var buf bytes.Buffer
	lines := node.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		buf.Write(seg.Value(src))
	}
	return buf.String()
}

func collectInlines(node ast.Node, src []byte, cur Inline) ([]Inline, string) {
	var out []Inline
	var plain strings.Builder

	var walk func(n ast.Node, st Inline)
	walk = func(n ast.Node, st Inline) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch cn := c.(type) {
			case *extast.TaskCheckBox:
				// Handled at block level
			case *ast.Text:
				// Coalesce consecutive ast.Text siblings so inline $...$ or \(...\) spanning
				// multiple goldmark text nodes is parsed intact, and preserve soft line breaks as \n!
				var rawBuf strings.Builder
				for {
					rawBuf.Write(cn.Segment.Value(src))
					if cn.HardLineBreak() || cn.SoftLineBreak() {
						rawBuf.WriteByte('\n')
					}
					nxt := c.NextSibling()
					nxtTxt, ok := nxt.(*ast.Text)
					if !ok {
						break
					}
					c = nxt
					cn = nxtTxt
				}
				val := rawBuf.String()
				if val != "" {
					inls, pl := ExpandInlineMath(val, st)
					out = append(out, inls...)
					plain.WriteString(pl)
				}
			case *ast.String:
				val := string(cn.Value)
				if val != "" {
					inls, pl := ExpandInlineMath(val, st)
					out = append(out, inls...)
					plain.WriteString(pl)
				}
			case *ast.CodeSpan:
				var cb strings.Builder
				for t := cn.FirstChild(); t != nil; t = t.NextSibling() {
					if tx, ok := t.(*ast.Text); ok {
						cb.Write(tx.Segment.Value(src))
					} else if stx, ok := t.(*ast.String); ok {
						cb.Write(stx.Value)
					}
				}
				val := cb.String()
				if val != "" {
					frag := st
					frag.Code = true
					frag.Text = val
					out = append(out, frag)
					plain.WriteString(val)
				}
			case *ast.Emphasis:
				next := st
				if cn.Level >= 2 {
					next.Bold = true
				} else {
					next.Italic = true
				}
				walk(cn, next)
			case *extast.Strikethrough:
				next := st
				next.Strike = true
				walk(cn, next)
			case *ast.Link:
				next := st
				next.Link = string(cn.Destination)
				walk(cn, next)
			case *ast.AutoLink:
				url := string(cn.URL(src))
				label := string(cn.Label(src))
				if label == "" {
					label = url
				}
				frag := st
				frag.Link = url
				frag.Text = label
				out = append(out, frag)
				plain.WriteString(label)
			case *ast.Image:
				// Render image alt text cleanly in lightweight text reader
				_, alt := collectInlines(cn, src, Inline{})
				alt = strings.TrimSpace(alt)
				if alt != "" {
					frag := st
					frag.Italic = true
					frag.Text = "[" + alt + "]"
					out = append(out, frag)
					plain.WriteString(frag.Text)
				}
			default:
				if c.HasChildren() {
					walk(c, st)
				}
			}
		}
	}
	walk(node, cur)
	return trimInlines(out), plain.String()
}

func trimInlines(in []Inline) []Inline {
	// Trim leading/trailing whitespace on the boundary inlines so plain matches.
	for len(in) > 0 {
		trimmed := strings.TrimLeft(in[0].Text, " \t\n")
		if trimmed == "" {
			in = in[1:]
		} else {
			in[0].Text = trimmed
			break
		}
	}
	for len(in) > 0 {
		last := len(in) - 1
		trimmed := strings.TrimRight(in[last].Text, " \t\n")
		if trimmed == "" {
			in = in[:last]
		} else {
			in[last].Text = trimmed
			break
		}
	}
	return in
}
