package readerui

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"rhythmic-reading/internal/doc"
	"rhythmic-reading/internal/engine"
)

// citationRe matches Wikipedia/encyclopedia/academic inline citation markers like
// [1], [23], [1-3], [1,2], [a], [注 1], [註 2], [来源请求], [citation needed].
var citationRe = regexp.MustCompile(`(?i)\[(?:\d+(?:\s*[-–,，]\s*\d+)*|[a-z]|(?:注|註|note|ref)\s*\d+|citation needed|来源请求|來源請求|需要引用)\]`)

// StyledPiece is a renderable piece of a paragraph: either plain styled spans or a
// clickable monochrome underlined hyperlink whose internal text carries rhythmic weights.
type StyledPiece struct {
	Link  string
	Spans []ui.Span
}

// BuildRhythmicPieces builds monochrome rhythmic spans (ignoring source bold AND source link colors),
// softening inline wiki citations [1][2] into quiet light gray, and grouping clickable links.
func BuildRhythmicPieces(blk doc.Block, comp engine.ComposedParagraph, pal Palette, rapid bool, fontSize float32) []StyledPiece {
	// Precompute citation byte intervals in comp.Text
	citLocs := citationRe.FindAllStringIndex(comp.Text, -1)
	inCitation := func(bytePos int) bool {
		for _, loc := range citLocs {
			if bytePos >= loc[0] && bytePos < loc[1] {
				return true
			}
			if loc[0] > bytePos {
				break
			}
		}
		return false
	}
	nextBoundary := func(pos, limit int) int {
		for _, loc := range citLocs {
			if loc[0] > pos && loc[0] < limit {
				return loc[0]
			}
			if loc[1] > pos && loc[1] < limit {
				return loc[1]
			}
		}
		return limit
	}

	inKeep := func(bytePos int) bool {
		for _, k := range comp.Keeps {
			if bytePos >= k.Start && bytePos < k.End {
				return true
			}
			if k.Start > bytePos {
				break
			}
		}
		return false
	}

	decorateKeep := func(startByte, endByte int) string {
		if len(comp.Keeps) == 0 {
			return comp.Text[startByte:endByte]
		}
		seg := comp.Text[startByte:endByte]
		var b strings.Builder
		b.Grow(len(seg) + 8)
		for rel, ch := range seg {
			abs := startByte + rel
			nextAbs := abs + utf8.RuneLen(ch)
			if ch == ' ' && inKeep(abs) {
				b.WriteRune('\u00A0')
			} else {
				b.WriteRune(ch)
			}
			if inKeep(abs) && inKeep(nextAbs) && ch != ' ' && ch != '\u00A0' {
				b.WriteRune('\u2060')
			}
		}
		return b.String()
	}

	// Build inline intervals aligned with comp.Text, merging adjacent inlines with identical style
	// (e.g. goldmark splits "[" and "1]" into separate Text nodes).
	type inlineInterval struct {
		start, end int
		style      doc.Inline
	}
	var inl []inlineInterval
	if len(blk.Inlines) > 0 {
		cursor := 0
		for _, item := range blk.Inlines {
			if item.Text == "" {
				continue
			}
			end := cursor + len(item.Text)
			sameStyle := func(a, b doc.Inline) bool {
				return a.Italic == b.Italic && a.Code == b.Code && a.Math == b.Math && a.Super == b.Super && a.Sub == b.Sub && a.Strike == b.Strike && a.Link == b.Link
			}
			if len(inl) > 0 && sameStyle(inl[len(inl)-1].style, item) {
				inl[len(inl)-1].end = end
			} else {
				inl = append(inl, inlineInterval{start: cursor, end: end, style: item})
			}
			cursor = end
		}
		if cursor != len(comp.Text) {
			inl = nil
		}
	}
	if len(inl) == 0 {
		inl = []inlineInterval{{start: 0, end: len(comp.Text)}}
	}

	var pieces []StyledPiece
	appendSpan := func(link string, sp ui.Span) {
		if sp.Text == "" {
			return
		}
		if len(pieces) > 0 && pieces[len(pieces)-1].Link == link {
			pieces[len(pieces)-1].Spans = append(pieces[len(pieces)-1].Spans, sp)
			return
		}
		pieces = append(pieces, StyledPiece{Link: link, Spans: []ui.Span{sp}})
	}

	ri := 0
	for _, iv := range inl {
		if iv.style.Math {
			sp := ui.Span{
				Text:            comp.Text[iv.start:iv.end],
				Font:            "Cambria Math, Noto Serif SC, Georgia, serif",
				Weight:          400,
				Italic:          !iv.style.Super && !iv.style.Sub,
				Color:           pal.Heading,
				NoLetterSpacing: true,
			}
			if iv.style.Super {
				sp.Size = fontSize * 0.74
				sp.BaselineShift = fontSize * 0.30
			} else if iv.style.Sub {
				sp.Size = fontSize * 0.74
				sp.BaselineShift = -fontSize * 0.22
			}
			appendSpan(iv.style.Link, sp)
			continue
		}
		if iv.style.Code {
			appendSpan(iv.style.Link, ui.Span{
				Text:            comp.Text[iv.start:iv.end],
				Font:            "monospace",
				Size:            fontSize * 0.86,
				Weight:          400,
				Color:           pal.CodeText,
				Background:      pal.CodeBg,
				Radius:          4,
				PaddingX:        5,
				PaddingY:        1,
				NoLetterSpacing: true,
			})
			continue
		}

		pos := iv.start
		for ri < len(comp.Runs) && comp.Runs[ri].End <= pos {
			ri++
		}
		j := ri
		for pos < iv.end {
			strength := 0.0
			segEnd := iv.end
			if j < len(comp.Runs) {
				r := comp.Runs[j]
				if r.Start > pos {
					segEnd = min(iv.end, r.Start)
				} else {
					strength = r.Strength
					segEnd = min(iv.end, r.End)
					if r.End <= iv.end {
						j++
					}
				}
			}
			// Split further on inline citation boundaries [1][2]
			subPos := pos
			for subPos < segEnd {
				subEnd := nextBoundary(subPos, segEnd)
				isCit := inCitation(subPos)
				var txt string
				if isCit {
					txt = comp.Text[subPos:subEnd]
				} else {
					txt = decorateKeep(subPos, subEnd)
				}
				if txt != "" {
					var sp ui.Span
					if isCit {
						// Quiet, non-intrusive citation marker ([1], [2], [注 1], etc.)
						sp = ui.Span{
							Text:            txt,
							Size:            fontSize * 0.78,
							Weight:          400,
							Color:           pal.CitationColor,
							BaselineShift:   fontSize * 0.16,
							NoLetterSpacing: true,
						}
					} else {
						sp = ui.Span{
							Text:          txt,
							Italic:        iv.style.Italic,
							Strikethrough: iv.style.Strike,
						}
						// Strict monochrome Rhythmic Reading weight & color (ignores source bold AND source link colors)
						applyStrength(&sp, strength, pal, rapid)
						if iv.style.Link != "" {
							sp.Underline = true
							sp.DecorationColor = pal.LinkUnderline
							sp.DecorationThickness = 1
							sp.UnderlineOffset = 3
						}
					}
					appendSpan(iv.style.Link, sp)
				}
				subPos = subEnd
			}
			pos = segEnd
		}
	}
	return pieces
}

// BuildRhythmicSpans flattens BuildRhythmicPieces into a single []ui.Span slice (used when no links exist or in tests).
func BuildRhythmicSpans(blk doc.Block, comp engine.ComposedParagraph, pal Palette, rapid bool, fontSize float32) []ui.Span {
	pieces := BuildRhythmicPieces(blk, comp, pal, rapid, fontSize)
	var out []ui.Span
	for _, pc := range pieces {
		out = append(out, pc.Spans...)
	}
	return out
}

func applyStrength(sp *ui.Span, strength float64, pal Palette, rapid bool) {
	if !rapid {
		sp.Color = pal.Body
		sp.Weight = pal.BodyWeight
		return
	}
	switch {
	case strength >= 0.9:
		sp.Color = pal.Lead
		sp.Weight = pal.LeadWeight
	case strength >= 0.4:
		sp.Color = pal.Minor
		sp.Weight = pal.MinorWeight
	default:
		sp.Color = pal.Body
		sp.Weight = pal.BodyWeight
	}
}
