package doc

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/dslipak/pdf"
	"golang.org/x/text/unicode/norm"
)

// ParsePDF extracts plain text from a text-based PDF in pure Go (with proper
// ToUnicode-first CMap decoding for CJK fonts) and reflows hard line breaks into
// natural readable paragraphs.
func ParsePDF(data []byte, title string) (res *Document, retErr error) {
	defer func() {
		if r := recover(); r != nil {
			retErr = fmt.Errorf("PDF 解析异常（该 PDF 可能使用了特殊压缩或加密）: %v", r)
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("无法读取 PDF 文件: %w", err)
	}

	d := &Document{
		Title:  title,
		Format: "pdf",
	}
	if d.Title == "" {
		d.Title = "PDF 文档"
	}

	numPages := r.NumPage()
	extractedChars := 0
	extractedImgs := 0
	const maxPDFImages = 48

	for p := 1; p <= numPages; p++ {
		page := r.Page(p)
		if page.V.IsNull() {
			continue
		}
		txt := normalizePDFRadicals(extractPageText(page))
		txt = strings.TrimSpace(txt)
		var pageImgs [][]byte
		if extractedImgs < maxPDFImages {
			pageImgs = extractPageImages(page, maxPDFImages-extractedImgs)
		}
		if txt == "" && len(pageImgs) == 0 {
			continue
		}
		extractedChars += utf8.RuneCountInString(txt)
		if numPages > 1 {
			d.Blocks = append(d.Blocks, Block{
				Kind:  BlockHeading,
				Level: 2,
				Text:  fmt.Sprintf("第 %d 页", p),
			})
		}
		if txt != "" {
			paras := reflowPDFText(txt)
			for _, para := range paras {
				rl := utf8.RuneCountInString(para)
				if rl <= 36 && (txtChapterRe.MatchString(para) || txtSectionRe.MatchString(para)) {
					d.Blocks = append(d.Blocks, Block{Kind: BlockHeading, Level: 1, Text: para})
				} else {
					d.Blocks = append(d.Blocks, Block{Kind: BlockParagraph, Text: para})
				}
			}
		}
		for _, imgBytes := range pageImgs {
			d.Blocks = append(d.Blocks, Block{
				Kind:      BlockImage,
				ImageData: imgBytes,
			})
			extractedImgs++
		}
	}

	if extractedChars == 0 && extractedImgs == 0 {
		d.Blocks = append(d.Blocks, Block{
			Kind: BlockQuote,
			Text: "此 PDF 未包含可提取的文本或兼容图像。建议先使用 OCR 转为 Markdown 或 TXT 后再导入阅读。",
		})
	}
	d.BuildOutline()
	return d, nil
}

// extractPageImages extracts embedded JPEG (/DCTDecode) and Flate/raw RGB/Grayscale
// XObject images directly from a PDF page in pure Go, skipping tiny masks/icons.
func extractPageImages(page pdf.Page, limit int) [][]byte {
	if limit <= 0 {
		return nil
	}
	xobjs := page.V.Key("Resources").Key("XObject")
	if xobjs.Kind() != pdf.Dict {
		return nil
	}
	keys := xobjs.Keys()
	sort.Strings(keys)

	var out [][]byte
	for _, name := range keys {
		if len(out) >= limit {
			break
		}
		obj := xobjs.Key(name)
		if obj.Kind() != pdf.Stream {
			continue
		}
		if obj.Key("Subtype").Name() != "Image" {
			continue
		}
		// Skip transparency masks (SMask / ImageMask)
		if obj.Key("ImageMask").Bool() {
			continue
		}
		w := int(obj.Key("Width").Int64())
		h := int(obj.Key("Height").Int64())
		if w < 48 || h < 48 || w > 6000 || h > 6000 {
			continue
		}
		if encoded := decodePDFImageStream(obj, w, h); len(encoded) > 0 {
			out = append(out, encoded)
		}
	}
	return out
}

func pdfStreamFilters(obj pdf.Value) []string {
	f := obj.Key("Filter")
	switch f.Kind() {
	case pdf.Name:
		return []string{f.Name()}
	case pdf.Array:
		out := make([]string, 0, f.Len())
		for i := 0; i < f.Len(); i++ {
			if n := f.Index(i).Name(); n != "" {
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}

func decodePDFImageStream(obj pdf.Value, w, h int) []byte {
	filters := pdfStreamFilters(obj)
	rd := obj.Reader()
	if rd == nil {
		return nil
	}
	defer rd.Close()
	raw, err := io.ReadAll(io.LimitReader(rd, 16<<20))
	if err != nil || len(raw) == 0 {
		return nil
	}

	// Case 1: JPEG (/DCTDecode) — raw bytes are directly valid JPEG
	for _, flt := range filters {
		if flt == "DCTDecode" {
			if _, err := jpeg.DecodeConfig(bytes.NewReader(raw)); err == nil {
				return raw
			}
			return nil
		}
	}

	// Case 2: Raw or Flate-decompressed 8-bit RGB / Grayscale / CMYK pixel buffer
	bpc := int(obj.Key("BitsPerComponent").Int64())
	if bpc == 0 {
		bpc = 8
	}
	if bpc != 8 {
		return nil
	}

	cs := obj.Key("ColorSpace")
	csName := cs.Name()
	if csName == "" && cs.Kind() == pdf.Array && cs.Len() > 0 {
		csName = cs.Index(0).Name()
	}

	var img image.Image
	switch {
	case (csName == "DeviceRGB" || csName == "ICCBased") && len(raw) >= w*h*3:
		rgba := image.NewRGBA(image.Rect(0, 0, w, h))
		p := 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				rgba.SetRGBA(x, y, color.RGBA{R: raw[p], G: raw[p+1], B: raw[p+2], A: 255})
				p += 3
			}
		}
		img = rgba
	case csName == "DeviceGray" && len(raw) >= w*h:
		gray := image.NewGray(image.Rect(0, 0, w, h))
		copy(gray.Pix, raw[:w*h])
		img = gray
	case csName == "DeviceCMYK" && len(raw) >= w*h*4:
		rgba := image.NewRGBA(image.Rect(0, 0, w, h))
		p := 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, g, b := color.CMYKToRGB(raw[p], raw[p+1], raw[p+2], raw[p+3])
				rgba.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
				p += 4
			}
		}
		img = rgba
	default:
		return nil
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

type pdfSpan struct {
	x, y float64
	text string
	size float64
}

type pdfCMap struct {
	codeLenMin int
	codeLenMax int
	bfchar     map[string]string
	bfrange    []pdfBFRange
}

type pdfBFRange struct {
	lo, hi []byte
	start  []byte   // single start UTF-16BE string
	arr    []string // or explicit array of decoded strings
}

func (m *pdfCMap) decode(raw string) string {
	if m == nil {
		return raw
	}
	b := []byte(raw)
	var out strings.Builder
	for i := 0; i < len(b); {
		matched := false
		maxL := m.codeLenMax
		if maxL <= 0 {
			maxL = 2
		}
		minL := m.codeLenMin
		if minL <= 0 {
			minL = 1
		}
		for n := maxL; n >= minL; n-- {
			if i+n > len(b) {
				continue
			}
			key := string(b[i : i+n])
			if repl, ok := m.bfchar[key]; ok {
				out.WriteString(repl)
				i += n
				matched = true
				break
			}
			for _, rg := range m.bfrange {
				if len(rg.lo) != n {
					continue
				}
				if bytes.Compare(b[i:i+n], rg.lo) >= 0 && bytes.Compare(b[i:i+n], rg.hi) <= 0 {
					diff := bytesDiff(b[i:i+n], rg.lo)
					if len(rg.arr) > 0 {
						if diff >= 0 && diff < len(rg.arr) {
							out.WriteString(rg.arr[diff])
						}
					} else if len(rg.start) > 0 {
						dst := make([]byte, len(rg.start))
						copy(dst, rg.start)
						addBigEndian(dst, diff)
						out.WriteString(decodeUTF16BE(dst))
					}
					i += n
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			if b[i] >= 0x20 && b[i] < 0x7F {
				out.WriteByte(b[i])
			}
			i++
		}
	}
	return out.String()
}

func bytesDiff(a, lo []byte) int {
	var va, vl uint64
	for i := range a {
		va = (va << 8) | uint64(a[i])
		vl = (vl << 8) | uint64(lo[i])
	}
	return int(va - vl)
}

func addBigEndian(dst []byte, delta int) {
	carry := delta
	for i := len(dst) - 1; i >= 0 && carry > 0; i-- {
		sum := int(dst[i]) + carry
		dst[i] = byte(sum & 0xFF)
		carry = sum >> 8
	}
}

func decodeUTF16BE(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if len(b) == 1 {
		return string(rune(b[0]))
	}
	u16 := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u16 = append(u16, uint16(b[i])<<8|uint16(b[i+1]))
	}
	return string(utf16.Decode(u16))
}

func parseToUnicodeStream(v pdf.Value) *pdfCMap {
	if v.Kind() != pdf.Stream {
		return nil
	}
	rd := v.Reader()
	if rd == nil {
		return nil
	}
	defer rd.Close()
	raw, err := io.ReadAll(rd)
	if err != nil || len(raw) == 0 {
		return nil
	}
	m := &pdfCMap{
		codeLenMin: 4,
		codeLenMax: 0,
		bfchar:     make(map[string]string),
	}
	tokens := tokenizeCMap(string(raw))
	for i := 0; i < len(tokens); i++ {
		switch tokens[i] {
		case "begincodespacerange":
			i++
			for i+1 < len(tokens) && tokens[i] != "endcodespacerange" {
				lo := parseHexToken(tokens[i])
				hi := parseHexToken(tokens[i+1])
				if len(lo) > 0 && len(hi) == len(lo) {
					if len(lo) < m.codeLenMin {
						m.codeLenMin = len(lo)
					}
					if len(lo) > m.codeLenMax {
						m.codeLenMax = len(lo)
					}
				}
				i += 2
			}
		case "beginbfchar":
			i++
			for i+1 < len(tokens) && tokens[i] != "endbfchar" {
				src := parseHexToken(tokens[i])
				dst := parseHexToken(tokens[i+1])
				if len(src) > 0 && len(dst) > 0 {
					if len(src) < m.codeLenMin {
						m.codeLenMin = len(src)
					}
					if len(src) > m.codeLenMax {
						m.codeLenMax = len(src)
					}
					m.bfchar[string(src)] = decodeUTF16BE(dst)
				}
				i += 2
			}
		case "beginbfrange":
			i++
			for i+2 < len(tokens) && tokens[i] != "endbfrange" {
				lo := parseHexToken(tokens[i])
				hi := parseHexToken(tokens[i+1])
				if len(lo) > 0 && len(hi) == len(lo) {
					if len(lo) < m.codeLenMin {
						m.codeLenMin = len(lo)
					}
					if len(lo) > m.codeLenMax {
						m.codeLenMax = len(lo)
					}
				}
				if tokens[i+2] == "[" {
					var arr []string
					j := i + 3
					for j < len(tokens) && tokens[j] != "]" {
						if b := parseHexToken(tokens[j]); len(b) > 0 {
							arr = append(arr, decodeUTF16BE(b))
						}
						j++
					}
					if len(lo) > 0 && len(hi) == len(lo) && len(arr) > 0 {
						m.bfrange = append(m.bfrange, pdfBFRange{lo: lo, hi: hi, arr: arr})
					}
					i = j + 1
				} else {
					dst := parseHexToken(tokens[i+2])
					if len(lo) > 0 && len(hi) == len(lo) && len(dst) > 0 {
						m.bfrange = append(m.bfrange, pdfBFRange{lo: lo, hi: hi, start: dst})
					}
					i += 3
				}
			}
		}
	}
	if len(m.bfchar) == 0 && len(m.bfrange) == 0 {
		return nil
	}
	if m.codeLenMin > m.codeLenMax {
		m.codeLenMin, m.codeLenMax = 1, 2
	}
	return m
}

func tokenizeCMap(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		if c == '%' {
			for i < len(s) && s[i] != '\n' && s[i] != '\r' {
				i++
			}
			continue
		}
		if c == '<' {
			if i+1 < len(s) && s[i+1] == '<' {
				out = append(out, "<<")
				i += 2
				continue
			}
			j := i + 1
			for j < len(s) && s[j] != '>' {
				j++
			}
			if j < len(s) {
				j++
			}
			out = append(out, s[i:j])
			i = j
			continue
		}
		if c == '>' && i+1 < len(s) && s[i+1] == '>' {
			out = append(out, ">>")
			i += 2
			continue
		}
		if c == '[' || c == ']' {
			out = append(out, string(c))
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] != ' ' && s[j] != '\t' && s[j] != '\r' && s[j] != '\n' && s[j] != '<' && s[j] != '>' && s[j] != '[' && s[j] != ']' {
			j++
		}
		out = append(out, s[i:j])
		i = j
	}
	return out
}

func parseHexToken(tok string) []byte {
	if len(tok) < 2 || tok[0] != '<' || tok[len(tok)-1] != '>' {
		return nil
	}
	h := strings.ReplaceAll(tok[1:len(tok)-1], " ", "")
	if len(h)%2 == 1 {
		h += "0"
	}
	b, err := hex.DecodeString(h)
	if err != nil {
		return nil
	}
	return b
}

// extractPageText interprets the page content stream directly, giving ToUnicode CMaps
// strict priority over font encodings (fixing CJK Type3 / CIDFont PDFs).
func extractPageText(page pdf.Page) string {
	// Preload font ToUnicode CMaps and fallback encoders from page resources.
	cmaps := map[string]*pdfCMap{}
	encoders := map[string]pdf.TextEncoding{}
	fontDict := page.V.Key("Resources").Key("Font")
	if fontDict.Kind() == pdf.Dict {
		for _, name := range fontDict.Keys() {
			fv := fontDict.Key(name)
			if cm := parseToUnicodeStream(fv.Key("ToUnicode")); cm != nil {
				cmaps[name] = cm
			}
			f := page.Font(name)
			encoders[name] = f.Encoder()
		}
	}

	type mat [6]float64
	mul := func(a, b mat) mat {
		return mat{
			a[0]*b[0] + a[1]*b[2],
			a[0]*b[1] + a[1]*b[3],
			a[2]*b[0] + a[3]*b[2],
			a[2]*b[1] + a[3]*b[3],
			a[4]*b[0] + a[5]*b[2] + b[4],
			a[4]*b[1] + a[5]*b[3] + b[5],
		}
	}
	ident := mat{1, 0, 0, 1, 0, 0}

	type gState struct {
		ctm      mat
		font     string
		fontSize float64
		leading  float64
	}
	gs := gState{ctm: ident, fontSize: 12}
	var gstack []gState
	tm := ident
	tlm := ident
	var spans []pdfSpan

	decodeStr := func(raw string) string {
		if cm := cmaps[gs.font]; cm != nil {
			return cm.decode(raw)
		}
		if enc := encoders[gs.font]; enc != nil {
			return enc.Decode(raw)
		}
		return raw
	}

	emit := func(raw string) {
		txt := decodeStr(raw)
		if txt == "" {
			return
		}
		cur := mul(tm, gs.ctm)
		spans = append(spans, pdfSpan{
			x:    cur[4],
			y:    cur[5],
			text: txt,
			size: math.Abs(gs.fontSize * math.Hypot(cur[0], cur[1])),
		})
	}

	contents := page.V.Key("Contents")
	pdf.Interpret(contents, func(stk *pdf.Stack, op string) {
		n := stk.Len()
		args := make([]pdf.Value, n)
		for i := n - 1; i >= 0; i-- {
			args[i] = stk.Pop()
		}
		switch op {
		case "q":
			gstack = append(gstack, gs)
		case "Q":
			if len(gstack) > 0 {
				gs = gstack[len(gstack)-1]
				gstack = gstack[:len(gstack)-1]
			}
		case "cm":
			if len(args) == 6 {
				m := mat{args[0].Float64(), args[1].Float64(), args[2].Float64(), args[3].Float64(), args[4].Float64(), args[5].Float64()}
				gs.ctm = mul(m, gs.ctm)
			}
		case "BT":
			tm, tlm = ident, ident
		case "Tf":
			if len(args) == 2 {
				gs.font = args[0].Name()
				gs.fontSize = args[1].Float64()
			}
		case "TL":
			if len(args) == 1 {
				gs.leading = args[0].Float64()
			}
		case "Td":
			if len(args) == 2 {
				tlm = mul(mat{1, 0, 0, 1, args[0].Float64(), args[1].Float64()}, tlm)
				tm = tlm
			}
		case "TD":
			if len(args) == 2 {
				gs.leading = -args[1].Float64()
				tlm = mul(mat{1, 0, 0, 1, args[0].Float64(), args[1].Float64()}, tlm)
				tm = tlm
			}
		case "Tm":
			if len(args) == 6 {
				tm = mat{args[0].Float64(), args[1].Float64(), args[2].Float64(), args[3].Float64(), args[4].Float64(), args[5].Float64()}
				tlm = tm
			}
		case "T*":
			tlm = mul(mat{1, 0, 0, 1, 0, -gs.leading}, tlm)
			tm = tlm
		case "Tj":
			if len(args) == 1 && args[0].Kind() == pdf.String {
				emit(args[0].RawString())
			}
		case "'":
			tlm = mul(mat{1, 0, 0, 1, 0, -gs.leading}, tlm)
			tm = tlm
			if len(args) == 1 && args[0].Kind() == pdf.String {
				emit(args[0].RawString())
			}
		case `"`:
			tlm = mul(mat{1, 0, 0, 1, 0, -gs.leading}, tlm)
			tm = tlm
			if len(args) == 3 && args[2].Kind() == pdf.String {
				emit(args[2].RawString())
			}
		case "TJ":
			if len(args) == 1 && args[0].Kind() == pdf.Array {
				var buf strings.Builder
				for i := 0; i < args[0].Len(); i++ {
					elem := args[0].Index(i)
					if elem.Kind() == pdf.String {
						buf.WriteString(decodeStr(elem.RawString()))
					} else if (elem.Kind() == pdf.Integer || elem.Kind() == pdf.Real) && elem.Float64() < -180 {
						if buf.Len() > 0 && !strings.HasSuffix(buf.String(), " ") {
							buf.WriteByte(' ')
						}
					}
				}
				if buf.Len() > 0 {
					cur := mul(tm, gs.ctm)
					spans = append(spans, pdfSpan{
						x:    cur[4],
						y:    cur[5],
						text: buf.String(),
						size: math.Abs(gs.fontSize * math.Hypot(cur[0], cur[1])),
					})
				}
			}
		}
	})

	if len(spans) == 0 {
		plain, _ := page.GetPlainText(nil)
		return plain
	}

	// Group spans into visual lines (descending Y, then ascending X).
	sort.SliceStable(spans, func(i, j int) bool {
		if math.Abs(spans[i].y-spans[j].y) > 3.5 {
			return spans[i].y > spans[j].y
		}
		return spans[i].x < spans[j].x
	})

	var lines []string
	var curLine strings.Builder
	curY := spans[0].y
	for _, sp := range spans {
		if math.Abs(sp.y-curY) > 4.0 {
			line := strings.TrimSpace(curLine.String())
			curLine.Reset()
			if line != "" {
				lines = append(lines, line)
			}
			// Large vertical gap -> blank paragraph separator
			if curY-sp.y > 22.0 && len(lines) > 0 && lines[len(lines)-1] != "" {
				lines = append(lines, "")
			}
			curY = sp.y
		}
		if curLine.Len() > 0 && needsSpaceBetween(curLine.String(), sp.text) {
			curLine.WriteByte(' ')
		}
		curLine.WriteString(sp.text)
	}
	if line := strings.TrimSpace(curLine.String()); line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func needsSpaceBetween(left, right string) bool {
	if left == "" || right == "" {
		return false
	}
	lr, _ := utf8.DecodeLastRuneInString(left)
	rr, _ := utf8.DecodeRuneInString(right)
	if unicode.IsSpace(lr) || unicode.IsSpace(rr) {
		return false
	}
	if isCJK(lr) && isCJK(rr) {
		return false
	}
	if unicode.IsPunct(rr) {
		return false
	}
	return (unicode.IsLetter(lr) || unicode.IsDigit(lr)) && (unicode.IsLetter(rr) || unicode.IsDigit(rr))
}

func isCJK(r rune) bool {
	return (r >= 0x3000 && r <= 0x9FFF) || (r >= 0xF900 && r <= 0xFAFF)
}

// normalizePDFRadicals maps CJK/Kangxi radicals (U+2E80..U+2FDF) emitted by macOS
// PDF generators back to standard unified CJK ideographs via NFKC, leaving normal
// fullwidth punctuation untouched.
func normalizePDFRadicals(s string) string {
	hasRad := false
	for _, r := range s {
		if r >= 0x2E80 && r <= 0x2FDF {
			hasRad = true
			break
		}
	}
	if !hasRad {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= 0x2E80 && r <= 0x2FDF {
			b.WriteString(norm.NFKC.String(string(r)))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// reflowPDFText merges hard-wrapped lines inside sentences into smooth paragraphs.
func reflowPDFText(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	var paras []string
	var cur strings.Builder

	flush := func() {
		s := strings.TrimSpace(cur.String())
		cur.Reset()
		if s != "" {
			paras = append(paras, s)
		}
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			flush()
			continue
		}
		if cur.Len() == 0 {
			cur.WriteString(line)
			continue
		}
		prev := cur.String()
		lastR, _ := utf8.DecodeLastRuneInString(prev)
		endsSentence := lastR == '。' || lastR == '！' || lastR == '？' || lastR == '：' || lastR == '.' || lastR == '!' || lastR == '?'
		if endsSentence && utf8.RuneCountInString(prev) > 15 {
			flush()
			cur.WriteString(line)
			continue
		}
		if strings.HasSuffix(prev, "-") && len(prev) >= 2 {
			cur.Reset()
			cur.WriteString(strings.TrimSuffix(prev, "-"))
			cur.WriteString(line)
			continue
		}
		if needsSpaceBetween(prev, line) {
			cur.WriteByte(' ')
		}
		cur.WriteString(line)
	}
	flush()
	return paras
}
