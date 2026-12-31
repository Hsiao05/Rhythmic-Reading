package doc

import (
	"bytes"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// BlockKind identifies a semantic block in a parsed document.
type BlockKind int

const (
	BlockHeading BlockKind = iota
	BlockParagraph
	BlockQuote
	BlockListItem
	BlockCode
	BlockMath
	BlockTable
	BlockRule
	BlockImage
)

// Inline represents a formatted inline fragment inside a paragraph, heading, quote, or list item.
type Inline struct {
	Text   string
	Bold   bool
	Italic bool
	Code   bool
	Math   bool
	Super  bool
	Sub    bool
	Strike bool
	Link   string
}

// Block is one top-level structural element of a Document.
type Block struct {
	Kind       BlockKind
	Level      int        // Heading level 1..6, or list nesting depth
	Ordered    bool       // ListItem: numbered vs bullet
	OrderIndex int        // ListItem: 1-based number
	Task       int        // ListItem: 0=none, 1=unchecked, 2=checked
	Language   string     // Code block language
	Text       string     // Plain text content (for engine analysis & headings)
	Inlines    []Inline   // Optional inline formatting spans whose concatenated Text equals Text
	Headers    []string   // Table header cells
	Rows       [][]string // Table body rows
	Aligns     []string   // Table column alignments: "left", "center", "right"
	ImageData  []byte     // BlockImage: encoded PNG/JPEG/GIF/WebP/SVG bytes
	ImageAlt   string     // BlockImage: optional caption / alt text
	HeadingID  int        // Non-zero index in Document.Headings for heading blocks
}

// HeadingRef records a heading in the document outline.
type HeadingRef struct {
	BlockIndex int
	Level      int
	Title      string
	Breadcrumb string // e.g. "一、引言 / 1.2 机制"
}

// Document is the unified semantic representation rendered by Rhythmic Reading.
type Document struct {
	Title      string
	SourcePath string
	Format     string // "markdown", "txt", "docx", "csv", "tsv", "xlsx", "pdf", "html", "selection"
	Blocks     []Block
	Headings   []HeadingRef
}

// BuildOutline indexes H1..H3 (and deeper) headings and computes breadcrumb strings
// matching "当前的一/二/三级标题".
func (d *Document) BuildOutline() {
	d.Headings = nil
	var h1, h2, h3 string
	for i := range d.Blocks {
		b := &d.Blocks[i]
		if b.Kind != BlockHeading {
			continue
		}
		title := b.Text
		switch b.Level {
		case 1:
			h1, h2, h3 = title, "", ""
		case 2:
			h2, h3 = title, ""
		case 3:
			h3 = title
		}
		var parts []string
		if h1 != "" {
			parts = append(parts, h1)
		}
		if h2 != "" {
			parts = append(parts, h2)
		}
		if h3 != "" {
			parts = append(parts, h3)
		}
		if len(parts) == 0 {
			parts = append(parts, title)
		}
		crumb := joinCrumb(parts)
		d.Headings = append(d.Headings, HeadingRef{
			BlockIndex: i,
			Level:      b.Level,
			Title:      title,
			Breadcrumb: crumb,
		})
		b.HeadingID = len(d.Headings)
	}
}

func joinCrumb(parts []string) string {
	var buf bytes.Buffer
	for i, p := range parts {
		if i > 0 {
			buf.WriteString("  /  ")
		}
		buf.WriteString(p)
	}
	return buf.String()
}

// DecodeTextBytes decodes UTF-8 (with optional BOM), UTF-16 LE/BE, or falls back to GB18030.
func DecodeTextBytes(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	// UTF-8 BOM
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		raw = raw[3:]
		if utf8.Valid(raw) {
			return string(raw)
		}
	}
	// UTF-16 LE BOM
	if bytes.HasPrefix(raw, []byte{0xFF, 0xFE}) && len(raw)%2 == 0 {
		u16 := make([]uint16, (len(raw)-2)/2)
		for i := range u16 {
			u16[i] = uint16(raw[2+i*2]) | uint16(raw[2+i*2+1])<<8
		}
		return string(utf16.Decode(u16))
	}
	// UTF-16 BE BOM
	if bytes.HasPrefix(raw, []byte{0xFE, 0xFF}) && len(raw)%2 == 0 {
		u16 := make([]uint16, (len(raw)-2)/2)
		for i := range u16 {
			u16[i] = uint16(raw[2+i*2])<<8 | uint16(raw[2+i*2+1])
		}
		return string(utf16.Decode(u16))
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(raw)
	if err == nil && utf8.Valid(decoded) {
		return string(decoded)
	}
	return string(bytes.ToValidUTF8(raw, []byte("\uFFFD")))
}
