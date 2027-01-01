package doc

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	txtChapterRe   = regexp.MustCompile(`^(?:第[零〇一二三四五六七八九十百千\d]+[章回卷篇部节]|Chapter\s+\d+|CHAPTER\s+\d+|Part\s+\d+)(?:[\s:：—\-].*)?$`)
	txtSectionRe   = regexp.MustCompile(`^(?:[一二三四五六七八九十]+[、.]\s*\S|\d+\.\d+(?:\.\d+)?\s+\S)`)
	mdLikeHeading  = regexp.MustCompile(`(?m)^#{1,6}\s+\S`)
	mdLikeFence    = regexp.MustCompile("(?m)^```")
	mdLikeList     = regexp.MustCompile(`(?m)^(?:[-*+]\s+\S|\d+\.\s+\S)`)
	mdLikeQuote    = regexp.MustCompile(`(?m)^>\s+\S`)
	mdLikeTable    = regexp.MustCompile(`(?m)^\|.+\|\s*\n\|[\s:|-]+\|`)
	mdLikeEmphasis = regexp.MustCompile(`\*\*[^*\n]+\*\*|\[[^\]\n]+\]\(https?://`)
	mdLikeInlineCd = regexp.MustCompile("`[^`\n]+`")
	mdLikeMath     = regexp.MustCompile(`\$\$[^$\n]+\$\$|\\\[[^\]]+\\\]|\\\([^\)]+\\\)`)
)

// LooksLikeMarkdown detects whether pasted or plain text contains Markdown or LaTeX syntax.
func LooksLikeMarkdown(s string) bool {
	score := 0
	if mdLikeHeading.MatchString(s) {
		score += 2
	}
	if mdLikeFence.MatchString(s) {
		score += 2
	}
	if mdLikeTable.MatchString(s) {
		score += 2
	}
	if mdLikeMath.MatchString(s) || hasValidSingleDollarMath(s) {
		score += 2
	}
	if mdLikeEmphasis.MatchString(s) {
		score += 2
	}
	if mdLikeQuote.MatchString(s) {
		score++
	}
	if mdLikeList.MatchString(s) {
		score++
	}
	if mdLikeInlineCd.MatchString(s) {
		score++
	}
	return score >= 2
}

func hasValidSingleDollarMath(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == '$' && (i+1 >= len(s) || s[i+1] != '$') {
			if end := findClosingDollar(s, i+1); end > i+1 {
				if LooksLikeLatexMath(s[i+1 : end]) {
					return true
				}
				i = end
			}
		}
	}
	return false
}

// ParsePlainText parses plain text into paragraphs and heuristically detects chapter/section headings.
func ParsePlainText(src string, title string) *Document {
	norm := strings.ReplaceAll(src, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	d := &Document{
		Title:  title,
		Format: "txt",
	}

	lines := strings.Split(norm, "\n")
	var paraBuf []string
	flush := func() {
		if len(paraBuf) == 0 {
			return
		}
		text := strings.TrimSpace(strings.Join(paraBuf, "\n"))
		paraBuf = nil
		if text == "" {
			return
		}
		d.Blocks = append(d.Blocks, Block{
			Kind: BlockParagraph,
			Text: text,
		})
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			flush()
			continue
		}
		rl := utf8.RuneCountInString(line)
		if rl <= 42 && !strings.HasSuffix(line, "。") && !strings.HasSuffix(line, ".") && !strings.HasSuffix(line, "，") && !strings.HasSuffix(line, ",") {
			if txtChapterRe.MatchString(line) {
				flush()
				d.Blocks = append(d.Blocks, Block{Kind: BlockHeading, Level: 1, Text: line})
				continue
			}
			if txtSectionRe.MatchString(line) {
				flush()
				lvl := 2
				if strings.Count(strings.Fields(line)[0], ".") >= 2 {
					lvl = 3
				}
				d.Blocks = append(d.Blocks, Block{Kind: BlockHeading, Level: lvl, Text: line})
				continue
			}
		}
		// Each non-empty line in standard Chinese TXT is often its own paragraph;
		// flush immediately to preserve paragraph boundaries cleanly.
		flush()
		d.Blocks = append(d.Blocks, Block{
			Kind: BlockParagraph,
			Text: line,
		})
	}
	flush()

	if d.Title == "" {
		for _, b := range d.Blocks {
			if b.Kind == BlockHeading {
				d.Title = b.Text
				break
			}
		}
	}
	if d.Title == "" && len(d.Blocks) > 0 {
		first := []rune(d.Blocks[0].Text)
		if len(first) > 28 {
			d.Title = string(first[:28]) + "…"
		} else {
			d.Title = string(first)
		}
	}
	if d.Title == "" {
		d.Title = "文本文档"
	}
	d.BuildOutline()
	return d
}
