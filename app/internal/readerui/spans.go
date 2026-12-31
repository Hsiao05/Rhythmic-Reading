package readerui

import (
	"math"
	"regexp"
	"strings"
	"unicode/utf16"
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

// isCJKTightPunct reports trailing CJK punctuation whose glyph advance contains ~0.45em
// right-side whitespace and benefits from optical right-edge alignment.
func isCJKClosingPunct(r rune) bool {
	switch r {
	case '，', '。', '、', '；', '：', '！', '？', '》', '」', '』', '）', '】', '”', '’', '〉', '〕':
		return true
	}
	return false
}

// BuildRhythmicPieces builds monochrome rhythmic spans (ignoring source bold AND source link colors),
// softening inline wiki citations [1][2] into quiet light gray, and grouping clickable links.
//
// Keep calibration for cleaner right-edge alignment:
//   - Compact semantic units (unit, tail, opening, term, hyphen, and <=3-rune words) stay indivisible.
//   - Longer 4+ rune compounds/idioms/phrases protect only their leading & trailing 2-rune pairs so
//     single-character orphans never occur while avoiding giant 4-6 char ragged holes on the right edge.
func BuildRhythmicPieces(blk doc.Block, comp engine.ComposedParagraph, pal Palette, rapid bool, fontSize float32) []StyledPiece {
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

	// Precompute smart word-joiner byte boundaries from comp.Keeps.
	// joinAfter[byteOffsetAfterRune] == true means do not break right after this rune.
	var joinAfter map[int]bool
	var nbspAt map[int]bool
	if len(comp.Keeps) > 0 {
		joinAfter = make(map[int]bool, len(comp.Keeps)*3)
		nbspAt = make(map[int]bool)
		for _, k := range comp.Keeps {
			if k.Start < 0 || k.End > len(comp.Text) || k.End <= k.Start {
				continue
			}
			seg := comp.Text[k.Start:k.End]
			// Collect rune start/end byte offsets within this keep span.
			var rStarts []int
			for rel := range seg {
				rStarts = append(rStarts, k.Start+rel)
			}
			n := len(rStarts)
			if n <= 1 {
				continue
			}
			fullProtect := k.Kind == "unit" || k.Kind == "tail" || k.Kind == "opening" ||
				k.Kind == "term" || k.Kind == "hyphen" || n <= 3
			if fullProtect {
				for i := 0; i < n-1; i++ {
					r, sz := utf8.DecodeRuneInString(comp.Text[rStarts[i]:])
					if r == ' ' {
						nbspAt[rStarts[i]] = true
					} else {
						joinAfter[rStarts[i]+sz] = true
					}
				}
			} else {
				// 4+ rune compound/idiom/phrase/word: bind leading pair + trailing pair so no 1-char
				// orphan forms, while allowing natural 2+2 / 2+3 breaks to eliminate wide right-edge dents.
				if r, sz := utf8.DecodeRuneInString(comp.Text[rStarts[0]:]); r != ' ' {
					joinAfter[rStarts[0]+sz] = true
				}
				if r, sz := utf8.DecodeRuneInString(comp.Text[rStarts[n-2]:]); r != ' ' {
					joinAfter[rStarts[n-2]+sz] = true
				}
			}
		}
	}

	decorateKeep := func(startByte, endByte int) string {
		if len(joinAfter) == 0 && len(nbspAt) == 0 {
			return comp.Text[startByte:endByte]
		}
		seg := comp.Text[startByte:endByte]
		var b strings.Builder
		b.Grow(len(seg) + 8)
		for rel, ch := range seg {
			abs := startByte + rel
			nextAbs := abs + utf8.RuneLen(ch)
			if ch == ' ' && nbspAt[abs] {
				b.WriteRune('\u00A0')
			} else {
				b.WriteRune(ch)
			}
			if joinAfter[nextAbs] && ch != ' ' && ch != '\u00A0' {
				b.WriteRune('\u2060')
			}
		}
		return b.String()
	}

	// Build inline intervals aligned with comp.Text, merging adjacent inlines with identical style.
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

// OptimizePiecesAlignment applies gentle, readability-first optical right-edge alignment:
//   - Measures exact system-shaped line widths with Pretty wrapping and OpenType `chws`.
//   - For non-final lines with moderate right-edge shortfall, distributes imperceptible
//     per-line micro-tracking (strictly capped at <= 0.052em per glyph, or <= 0.032em on
//     wide gaps) while keeping the final glyph of each line un-tracked.
//   - Allows a tiny optical overhang allowance when a line ends in CJK closing punctuation
//     (whose right half-em is empty whitespace), and verifies via re-shaping that total line
//     count NEVER increases. Falls back untouched if any check fails.
func OptimizePiecesAlignment(pieces []StyledPiece, colW, baseSize, lineH, baseTrack float32, fontStack string) []StyledPiece {
	if len(pieces) == 0 || colW < baseSize*12 || baseSize <= 0 {
		return pieces
	}
	flat := flattenPieces(pieces)
	if len(flat) == 0 {
		return pieces
	}

	font := ui.Font{
		Family:     fontStack,
		Size:       baseSize,
		LineHeight: lineH,
		Features:   "chws",
	}
	baseSpans := withDefaultTracking(flat, baseTrack)
	baseLayout := ui.ShapeRichTextWith(baseSpans, font, ui.TextShape{Width: colW, Pretty: true})
	lines := baseLayout.Lines()
	if len(lines) <= 1 {
		return pieces
	}

	// Build UTF-16 offset -> rune map across the concatenated span text.
	var fullText strings.Builder
	for _, sp := range flat {
		fullText.WriteString(sp.Text)
	}
	raw := fullText.String()

	type runeSpan struct {
		u16Start int
		u16End   int
		r        rune
	}
	var rmap []runeSpan
	u16Pos := 0
	for _, r := range raw {
		n := utf16.RuneLen(r)
		if n < 0 {
			n = 1
		}
		rmap = append(rmap, runeSpan{u16Start: u16Pos, u16End: u16Pos + n, r: r})
		u16Pos += n
	}

	// Compute desired per-line tracking (absolute LetterSpacing in DIPs) for non-final lines.
	// lineLastU16[i] marks the UTF-16 start of the final visible rune on line i (kept un-tracked).
	lineTrack := make([]float32, len(lines))
	lineHasAdj := make([]bool, len(lines))
	lineLastVis := make([]int, len(lines))
	anyAdj := false

	for i := 0; i < len(lines); i++ {
		lineTrack[i] = baseTrack
		lineLastVis[i] = -1
	}

	for i := 0; i < len(lines)-1; i++ {
		ln := lines[i]
		gap := colW - ln.Rect.W
		if gap <= 2.0 {
			continue
		}

		// Count all runes on line i (conservative upper bound on shaped glyph count so
		// LetterSpacing NEVER overflows colW due to subpixel/cluster rounding).
		runeCount := 0
		visCount := 0
		lastVisU16 := -1
		var lastRune rune
		for _, rs := range rmap {
			if rs.u16End <= ln.Start {
				continue
			}
			if rs.u16Start >= ln.End {
				break
			}
			runeCount++
			if rs.r == '\u2060' || rs.r == '\u00AD' || rs.r == '\n' || rs.r == '\r' {
				continue
			}
			visCount++
			lastVisU16 = rs.u16Start
			lastRune = rs.r
		}
		if visCount < 10 || lastVisU16 < 0 {
			continue
		}

		// Gentle micro-tracking ceiling: imperceptible per-character (< 1px at 20px font),
		// never stretches narrow/short lines awkwardly, keeps natural reading cadence intact.
		maxDelta := baseSize * 0.052
		if gap > baseSize*2.8 {
			maxDelta = baseSize * 0.032
		}
		safety := float32(2.2)
		if isCJKClosingPunct(lastRune) {
			safety = 1.4
		}
		avail := (gap - safety) * 0.90
		if avail <= 1.0 {
			continue
		}
		denom := float32(max(runeCount, visCount))
		delta := avail / denom
		if delta > maxDelta {
			delta = maxDelta
		}
		if delta < 0.05 {
			continue
		}
		lineTrack[i] = baseTrack + delta
		lineHasAdj[i] = true
		lineLastVis[i] = lastVisU16
		anyAdj = true
	}

	if !anyAdj {
		return pieces
	}

	// Apply per-line LetterSpacing; if any single line slightly overflows due to font hinting,
	// scale down gracefully once (0.72x) before falling back, guaranteeing zero extra lines.
	for _, scale := range []float32{1.0, 0.72} {
		if scale < 1.0 {
			for i := range lineTrack {
				if lineHasAdj[i] {
					lineTrack[i] = baseTrack + (lineTrack[i]-baseTrack)*scale
				}
			}
		}
		adjusted := applyPerLineTracking(pieces, lines, lineTrack, lineHasAdj, lineLastVis)
		adjFlat := withDefaultTracking(flattenPieces(adjusted), baseTrack)
		checkLayout := ui.ShapeRichTextWith(adjFlat, font, ui.TextShape{Width: colW, Pretty: true})
		checkLines := checkLayout.Lines()
		if len(checkLines) <= len(lines) && rightEdgeStdDev(checkLines, colW) <= rightEdgeStdDev(lines, colW) {
			return adjusted
		}
	}
	return pieces
}

func withDefaultTracking(spans []ui.Span, baseTrack float32) []ui.Span {
	if baseTrack == 0 {
		return spans
	}
	out := make([]ui.Span, len(spans))
	for i, sp := range spans {
		if !sp.NoLetterSpacing && sp.LetterSpacing == 0 {
			sp.LetterSpacing = baseTrack
		}
		out[i] = sp
	}
	return out
}

func rightEdgeStdDev(lines []ui.TextLine, colW float32) float64 {
	if len(lines) <= 1 {
		return 0
	}
	var sum float64
	n := len(lines) - 1
	for i := 0; i < n; i++ {
		d := float64(colW - lines[i].Rect.W)
		if d < 0 {
			d = 0
		}
		sum += d * d
	}
	return math.Sqrt(sum / float64(n))
}

func flattenPieces(pieces []StyledPiece) []ui.Span {
	var out []ui.Span
	for _, pc := range pieces {
		out = append(out, pc.Spans...)
	}
	return out
}

func applyPerLineTracking(pieces []StyledPiece, lines []ui.TextLine, lineTrack []float32, lineHasAdj []bool, lineLastVis []int) []StyledPiece {
	// Collect ordered UTF-16 split points from line boundaries and last-visible-rune positions.
	type intervalTrack struct {
		start, end int
		track      float32
		noTrack    bool
		override   bool
	}
	var intervals []intervalTrack
	for i, ln := range lines {
		if !lineHasAdj[i] {
			intervals = append(intervals, intervalTrack{start: ln.Start, end: ln.End, override: false})
			continue
		}
		lastU16 := lineLastVis[i]
		if lastU16 > ln.Start && lastU16 < ln.End {
			intervals = append(intervals,
				intervalTrack{start: ln.Start, end: lastU16, track: lineTrack[i], override: true},
				intervalTrack{start: lastU16, end: ln.End, noTrack: true, override: true},
			)
		} else {
			intervals = append(intervals, intervalTrack{start: ln.Start, end: ln.End, track: lineTrack[i], override: true})
		}
	}

	out := make([]StyledPiece, 0, len(pieces))
	u16Cursor := 0
	ivIdx := 0

	for _, pc := range pieces {
		var newSpans []ui.Span
		for _, sp := range pc.Spans {
			spLenU16 := utf16Len(sp.Text)
			spStart := u16Cursor
			spEnd := spStart + spLenU16
			u16Cursor = spEnd

			// Leave special spans (inline code, math, citations) untouched.
			if sp.NoLetterSpacing || spLenU16 == 0 {
				newSpans = append(newSpans, sp)
				continue
			}

			for ivIdx < len(intervals) && intervals[ivIdx].end <= spStart {
				ivIdx++
			}
			pos := spStart
			j := ivIdx
			for pos < spEnd {
				for j < len(intervals) && intervals[j].end <= pos {
					j++
				}
				if j >= len(intervals) || intervals[j].start >= spEnd {
					sub := sliceByUTF16(sp.Text, pos-spStart, spEnd-spStart)
					if sub != "" {
						cp := sp
						cp.Text = sub
						newSpans = append(newSpans, cp)
					}
					break
				}
				iv := intervals[j]
				if iv.start > pos {
					cut := min(iv.start, spEnd)
					sub := sliceByUTF16(sp.Text, pos-spStart, cut-spStart)
					if sub != "" {
						cp := sp
						cp.Text = sub
						newSpans = append(newSpans, cp)
					}
					pos = cut
					continue
				}
				cut := min(iv.end, spEnd)
				sub := sliceByUTF16(sp.Text, pos-spStart, cut-spStart)
				if sub != "" {
					cp := sp
					cp.Text = sub
					if iv.override {
						if iv.noTrack {
							cp.LetterSpacing = 0
							cp.NoLetterSpacing = true
						} else {
							cp.LetterSpacing = iv.track
							cp.NoLetterSpacing = false
						}
					}
					newSpans = append(newSpans, cp)
				}
				pos = cut
			}
		}
		out = append(out, StyledPiece{Link: pc.Link, Spans: newSpans})
	}
	return out
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		rl := utf16.RuneLen(r)
		if rl < 0 {
			rl = 1
		}
		n += rl
	}
	return n
}

func sliceByUTF16(s string, startU16, endU16 int) string {
	if startU16 >= endU16 || s == "" {
		return ""
	}
	u := 0
	byteStart := -1
	byteEnd := len(s)
	for bi, r := range s {
		if byteStart < 0 && u >= startU16 {
			byteStart = bi
		}
		if u >= endU16 {
			byteEnd = bi
			break
		}
		rl := utf16.RuneLen(r)
		if rl < 0 {
			rl = 1
		}
		u += rl
	}
	if byteStart < 0 {
		return ""
	}
	if byteEnd < byteStart {
		byteEnd = byteStart
	}
	return s[byteStart:byteEnd]
}

// BuildRhythmicSpans flattens BuildRhythmicPieces into a single []ui.Span slice (used when no links exist or in tests).
func BuildRhythmicSpans(blk doc.Block, comp engine.ComposedParagraph, pal Palette, rapid bool, fontSize float32) []ui.Span {
	return flattenPieces(BuildRhythmicPieces(blk, comp, pal, rapid, fontSize))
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
