package doc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ParseDocx extracts headings, paragraphs (with bold/italic runs), list items, and tables
// from a .docx Word file using only Go's standard library (zero CGO).
func ParseDocx(data []byte, title string) (*Document, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("无法打开 Word 文件（仅支持 .docx 格式）: %w", err)
	}

	var docXML, stylesXML, relsXML []byte
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
		switch f.Name {
		case "word/document.xml":
			docXML, err = readZipFile(f)
			if err != nil {
				return nil, err
			}
		case "word/styles.xml":
			stylesXML, _ = readZipFile(f)
		case "word/_rels/document.xml.rels":
			relsXML, _ = readZipFile(f)
		}
	}
	if len(docXML) == 0 {
		return nil, fmt.Errorf("无效的 .docx 文件：缺少 word/document.xml")
	}

	headingStyles := parseDocxHeadingStyles(stylesXML)
	rels := map[string]string{}
	if len(relsXML) > 0 {
		rels = parseGenericOOXMLRels(relsXML, "word")
	}

	d := &Document{
		Title:  title,
		Format: "docx",
	}

	const maxDocxImages = 60
	imageCount := 0

	dec := xml.NewDecoder(bytes.NewReader(docXML))
	inBody := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("解析 Word XML 失败: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local == "body" {
			inBody = true
			continue
		}
		if !inBody {
			continue
		}
		switch se.Name.Local {
		case "p":
			blk, imgRids, ok := parseDocxParagraph(dec, headingStyles, rels)
			if ok {
				d.Blocks = append(d.Blocks, blk)
			}
			for _, rid := range imgRids {
				if imageCount >= maxDocxImages {
					break
				}
				target, exists := rels[rid]
				if !exists || !isSupportedImageExt(target) {
					continue
				}
				if mf, exists := files[target]; exists {
					if imgBytes, err := readZipFile(mf); err == nil && len(imgBytes) > 32 && len(imgBytes) <= 12<<20 {
						d.Blocks = append(d.Blocks, Block{Kind: BlockImage, ImageData: imgBytes})
						imageCount++
					}
				}
			}
		case "tbl":
			blk, ok := parseDocxTable(dec)
			if ok {
				d.Blocks = append(d.Blocks, blk)
			}
		}
	}

	if d.Title == "" {
		for _, b := range d.Blocks {
			if b.Kind == BlockHeading && b.Text != "" {
				d.Title = b.Text
				break
			}
		}
	}
	if d.Title == "" {
		d.Title = "Word 文档"
	}
	d.BuildOutline()
	return d, nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func parseDocxHeadingStyles(stylesXML []byte) map[string]int {
	res := map[string]int{
		"Title": 1, "Heading1": 1, "Heading2": 2, "Heading3": 3, "Heading4": 4, "Heading5": 5, "Heading6": 6,
		"1": 1, "2": 2, "3": 3,
	}
	if len(stylesXML) == 0 {
		return res
	}
	dec := xml.NewDecoder(bytes.NewReader(stylesXML))
	var curID string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "style":
				curID = attrVal(t.Attr, "styleId")
			case "name":
				if curID != "" {
					val := strings.ToLower(attrVal(t.Attr, "val"))
					if lvl := headingLevelFromName(val); lvl > 0 {
						res[curID] = lvl
					}
				}
			case "outlineLvl":
				if curID != "" {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil && v >= 0 && v < 6 {
						res[curID] = v + 1
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "style" {
				curID = ""
			}
		}
	}
	return res
}

func headingLevelFromName(lower string) int {
	lower = strings.TrimSpace(lower)
	if lower == "title" || lower == "标题" {
		return 1
	}
	for _, prefix := range []string{"heading ", "heading", "标题 ", "标题"} {
		if strings.HasPrefix(lower, prefix) {
			rest := strings.TrimSpace(strings.TrimPrefix(lower, prefix))
			if n, err := strconv.Atoi(rest); err == nil && n >= 1 && n <= 6 {
				return n
			}
		}
	}
	return 0
}

func attrVal(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func parseDocxParagraph(dec *xml.Decoder, headingStyles map[string]int, rels map[string]string) (Block, []string, bool) {
	depth := 1
	var (
		headingLevel int
		isQuote      bool
		isList       bool
		listDepth    int
		inRun        bool
		inRunPr      bool
		curBold      bool
		curItalic    bool
		curLink      string
		inlines      []Inline
		imgRids      []string
		plain        strings.Builder
	)

	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "pStyle":
				val := attrVal(t.Attr, "val")
				lower := strings.ToLower(val)
				if lvl, ok := headingStyles[val]; ok {
					headingLevel = lvl
				} else if lvl := headingLevelFromName(lower); lvl > 0 {
					headingLevel = lvl
				} else if strings.Contains(lower, "quote") || strings.Contains(lower, "引文") {
					isQuote = true
				}
			case "outlineLvl":
				if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil && v >= 0 && v < 6 && headingLevel == 0 {
					headingLevel = v + 1
				}
			case "numPr":
				isList = true
			case "ilvl":
				if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil && v >= 0 {
					listDepth = v
				}
			case "hyperlink":
				if rid := attrVal(t.Attr, "id"); rid != "" {
					if u, ok := rels[rid]; ok && (strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) {
						curLink = u
					}
				}
			case "blip":
				if rid := attrVal(t.Attr, "embed"); rid != "" {
					imgRids = append(imgRids, rid)
				}
			case "r":
				inRun = true
				curBold, curItalic = false, false
			case "rPr":
				if inRun {
					inRunPr = true
				}
			case "b":
				if inRunPr && attrVal(t.Attr, "val") != "0" && attrVal(t.Attr, "val") != "false" {
					curBold = true
				}
			case "i":
				if inRunPr && attrVal(t.Attr, "val") != "0" && attrVal(t.Attr, "val") != "false" {
					curItalic = true
				}
			case "t":
				if inRun {
					var s string
					if err := dec.DecodeElement(&s, &t); err == nil {
						depth-- // DecodeElement consumed matching EndElement
						if s != "" {
							inlines = append(inlines, Inline{Text: s, Bold: curBold, Italic: curItalic, Link: curLink})
							plain.WriteString(s)
						}
					}
				}
			case "tab":
				if inRun {
					inlines = append(inlines, Inline{Text: "    "})
					plain.WriteString("    ")
				}
			case "br":
				if inRun {
					inlines = append(inlines, Inline{Text: "\n"})
					plain.WriteByte('\n')
				}
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "hyperlink":
				curLink = ""
			case "r":
				inRun = false
				inRunPr = false
			case "rPr":
				inRunPr = false
			}
		}
	}

	txt := strings.TrimSpace(plain.String())
	if txt == "" {
		return Block{}, imgRids, false
	}
	inlines = trimInlines(inlines)
	if headingLevel > 0 {
		return Block{Kind: BlockHeading, Level: headingLevel, Text: txt, Inlines: inlines}, imgRids, true
	}
	if isQuote {
		return Block{Kind: BlockQuote, Text: txt, Inlines: inlines}, imgRids, true
	}
	if isList {
		return Block{Kind: BlockListItem, Level: listDepth, Text: txt, Inlines: inlines}, imgRids, true
	}
	return Block{Kind: BlockParagraph, Text: txt, Inlines: inlines}, imgRids, true
}

func parseDocxTable(dec *xml.Decoder) (Block, bool) {
	depth := 1
	var rows [][]string
	var curRow []string
	var curCell strings.Builder
	inCell := false
	inText := false

	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "tr":
				curRow = nil
			case "tc":
				inCell = true
				curCell.Reset()
			case "p":
				if inCell && curCell.Len() > 0 {
					curCell.WriteByte(' ')
				}
			case "t":
				if inCell {
					inText = true
				}
			}
		case xml.CharData:
			if inCell && inText {
				curCell.Write(t)
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "t":
				inText = false
			case "tc":
				curRow = append(curRow, strings.TrimSpace(curCell.String()))
				inCell = false
			case "tr":
				if len(curRow) > 0 {
					rows = append(rows, curRow)
				}
			}
		}
	}
	if len(rows) == 0 {
		return Block{}, false
	}
	b := Block{
		Kind:    BlockTable,
		Headers: rows[0],
	}
	if len(rows) > 1 {
		b.Rows = rows[1:]
	}
	return b, true
}
