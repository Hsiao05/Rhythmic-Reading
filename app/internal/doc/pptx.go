package doc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
)

// ParsePPTX extracts ordered slides, titles, body paragraphs, nested bullet lists,
// tables, speaker notes, and embedded images from a PowerPoint .pptx file in pure Go.
func ParsePPTX(data []byte, title string) (*Document, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("无法打开 PowerPoint 文件（仅支持 .pptx 格式）: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}

	slidePaths := resolvePPTXSlideOrder(files)
	if len(slidePaths) == 0 {
		return nil, fmt.Errorf("无效的 .pptx 文件：未找到幻灯片内容")
	}

	d := &Document{
		Title:  title,
		Format: "pptx",
	}

	const maxPPTXImages = 60
	imageCount := 0

	for idx, sp := range slidePaths {
		sf, ok := files[sp]
		if !ok {
			continue
		}
		raw, err := readZipFile(sf)
		if err != nil {
			continue
		}

		// Load slide relationships (embedded images + notes slide)
		relsPath := path.Join(path.Dir(sp), "_rels", path.Base(sp)+".rels")
		rels := map[string]string{}
		notesPath := ""
		if rf, ok := files[relsPath]; ok {
			if rraw, err := readZipFile(rf); err == nil {
				rels, notesPath = parsePPTXSlideRels(rraw, path.Dir(sp))
			}
		}

		slideTitle, blocks, imgRids := parsePPTXSlideXML(raw)
		headingText := fmt.Sprintf("第 %d 页", idx+1)
		if slideTitle != "" {
			headingText = fmt.Sprintf("%d. %s", idx+1, slideTitle)
			if d.Title == "" && idx == 0 {
				d.Title = slideTitle
			}
		}
		d.Blocks = append(d.Blocks, Block{
			Kind:  BlockHeading,
			Level: 2,
			Text:  headingText,
		})
		d.Blocks = append(d.Blocks, blocks...)

		// Append embedded slide images (PNG/JPEG/GIF/WebP/BMP)
		seenImg := map[string]bool{}
		for _, rid := range imgRids {
			if imageCount >= maxPPTXImages {
				break
			}
			target, ok := rels[rid]
			if !ok || seenImg[target] || !isSupportedImageExt(target) {
				continue
			}
			seenImg[target] = true
			if mf, ok := files[target]; ok {
				if imgBytes, err := readZipFile(mf); err == nil && len(imgBytes) > 32 && len(imgBytes) <= 12<<20 {
					d.Blocks = append(d.Blocks, Block{
						Kind:      BlockImage,
						ImageData: imgBytes,
					})
					imageCount++
				}
			}
		}

		// Append speaker notes (if non-empty) as a subtle blockquote
		if notesPath != "" {
			if nf, ok := files[notesPath]; ok {
				if nraw, err := readZipFile(nf); err == nil {
					if noteText := parsePPTXNotesXML(nraw); noteText != "" {
						d.Blocks = append(d.Blocks, Block{
							Kind: BlockQuote,
							Text: "备注：" + noteText,
						})
					}
				}
			}
		}
	}

	if d.Title == "" {
		d.Title = "PowerPoint 演示文稿"
	}
	d.BuildOutline()
	return d, nil
}

func resolvePPTXSlideOrder(files map[string]*zip.File) []string {
	// Preferred: ppt/presentation.xml + ppt/_rels/presentation.xml.rels
	if pf, ok := files["ppt/presentation.xml"]; ok {
		if rf, ok := files["ppt/_rels/presentation.xml.rels"]; ok {
			praw, err1 := readZipFile(pf)
			rraw, err2 := readZipFile(rf)
			if err1 == nil && err2 == nil {
				rels := parseGenericOOXMLRels(rraw, "ppt")
				var ordered []string
				dec := xml.NewDecoder(bytes.NewReader(praw))
				for {
					tok, err := dec.Token()
					if err != nil {
						break
					}
					if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sldId" {
						rid := attrVal(se.Attr, "id")
						if rid == "" {
							continue
						}
						if target, ok := rels[rid]; ok {
							ordered = append(ordered, target)
						}
					}
				}
				if len(ordered) > 0 {
					return ordered
				}
			}
		}
	}

	// Fallback: numeric sort of ppt/slides/slideN.xml
	type slideEntry struct {
		num  int
		path string
	}
	var list []slideEntry
	for name := range files {
		if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
			numStr := strings.TrimSuffix(strings.TrimPrefix(name, "ppt/slides/slide"), ".xml")
			n, _ := strconv.Atoi(numStr)
			list = append(list, slideEntry{num: n, path: name})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].num != list[j].num {
			return list[i].num < list[j].num
		}
		return list[i].path < list[j].path
	})
	out := make([]string, len(list))
	for i, it := range list {
		out[i] = it.path
	}
	return out
}

func parseGenericOOXMLRels(raw []byte, baseDir string) map[string]string {
	rels := map[string]string{}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Relationship" {
			id := attrVal(se.Attr, "Id")
			target := attrVal(se.Attr, "Target")
			mode := attrVal(se.Attr, "TargetMode")
			if id == "" || target == "" {
				continue
			}
			if strings.EqualFold(mode, "External") {
				rels[id] = target
				continue
			}
			if strings.HasPrefix(target, "/") {
				rels[id] = strings.TrimPrefix(path.Clean(target), "/")
			} else {
				rels[id] = path.Clean(path.Join(baseDir, target))
			}
		}
	}
	return rels
}

func parsePPTXSlideRels(raw []byte, slideDir string) (map[string]string, string) {
	rels := map[string]string{}
	notesPath := ""
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Relationship" {
			id := attrVal(se.Attr, "Id")
			target := attrVal(se.Attr, "Target")
			rType := attrVal(se.Attr, "Type")
			if id == "" || target == "" || strings.EqualFold(attrVal(se.Attr, "TargetMode"), "External") {
				continue
			}
			resolved := path.Clean(path.Join(slideDir, target))
			if strings.HasPrefix(target, "/") {
				resolved = strings.TrimPrefix(path.Clean(target), "/")
			}
			rels[id] = resolved
			if strings.Contains(rType, "notesSlide") {
				notesPath = resolved
			}
		}
	}
	return rels, notesPath
}

func parsePPTXSlideXML(raw []byte) (slideTitle string, blocks []Block, imgRids []string) {
	dec := xml.NewDecoder(bytes.NewReader(raw))

	inShape := false
	isTitleShape := false
	inTable := false
	inTxBody := false
	inPara := false
	inText := false

	paraLevel := 0
	paraHasBullet := false
	var paraBuf strings.Builder

	// Table state
	var tableRows [][]string
	var curRow []string
	var curCell strings.Builder
	inCell := false

	flushPara := func() {
		txt := strings.TrimSpace(paraBuf.String())
		paraBuf.Reset()
		if txt == "" {
			return
		}
		if isTitleShape && slideTitle == "" {
			slideTitle = txt
			return
		}
		if paraHasBullet || paraLevel > 0 {
			blocks = append(blocks, Block{
				Kind:  BlockListItem,
				Level: paraLevel,
				Text:  txt,
			})
		} else {
			blocks = append(blocks, Block{
				Kind: BlockParagraph,
				Text: txt,
			})
		}
	}

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sp":
				inShape = true
				isTitleShape = false
			case "ph":
				if inShape {
					phType := strings.ToLower(attrVal(t.Attr, "type"))
					if phType == "title" || phType == "ctrtitle" || phType == "subtitle" {
						if phType != "subtitle" || slideTitle == "" {
							isTitleShape = true
						}
					}
				}
			case "txBody":
				if inShape {
					inTxBody = true
				}
			case "tbl":
				inTable = true
				tableRows = nil
			case "tr":
				if inTable {
					curRow = nil
				}
			case "tc":
				if inTable {
					inCell = true
					curCell.Reset()
				}
			case "p":
				if inTable && inCell {
					if curCell.Len() > 0 {
						curCell.WriteByte(' ')
					}
				} else if inTxBody {
					inPara = true
					paraLevel = 0
					paraHasBullet = false
					paraBuf.Reset()
				}
			case "pPr":
				if inPara {
					if lvlStr := attrVal(t.Attr, "lvl"); lvlStr != "" {
						if v, err := strconv.Atoi(lvlStr); err == nil && v >= 0 {
							paraLevel = v
						}
					}
				}
			case "buChar", "buAutoNum":
				if inPara {
					paraHasBullet = true
				}
			case "buNone":
				if inPara {
					paraHasBullet = false
				}
			case "t":
				if inPara || (inTable && inCell) {
					inText = true
				}
			case "br":
				if inPara {
					paraBuf.WriteByte('\n')
				}
			case "blip":
				if rid := attrVal(t.Attr, "embed"); rid != "" {
					imgRids = append(imgRids, rid)
				}
			}
		case xml.CharData:
			if inText {
				if inTable && inCell {
					curCell.Write(t)
				} else if inPara {
					paraBuf.Write(t)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				if inPara {
					flushPara()
					inPara = false
				}
			case "txBody":
				inTxBody = false
			case "sp":
				inShape = false
				isTitleShape = false
			case "tc":
				if inTable && inCell {
					curRow = append(curRow, strings.TrimSpace(curCell.String()))
					inCell = false
				}
			case "tr":
				if inTable && len(curRow) > 0 {
					tableRows = append(tableRows, curRow)
				}
			case "tbl":
				if inTable && len(tableRows) > 0 {
					b := Block{Kind: BlockTable, Headers: tableRows[0]}
					if len(tableRows) > 1 {
						b.Rows = tableRows[1:]
					}
					blocks = append(blocks, b)
				}
				inTable = false
			}
		}
	}
	return slideTitle, blocks, imgRids
}

func parsePPTXNotesXML(raw []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var paras []string
	var cur strings.Builder
	inPara, inT, isSlideNum := false, false, false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "fld":
				if strings.Contains(strings.ToLower(attrVal(t.Attr, "type")), "slidenum") {
					isSlideNum = true
				}
			case "p":
				inPara = true
				cur.Reset()
			case "t":
				if inPara && !isSlideNum {
					inT = true
				}
			}
		case xml.CharData:
			if inT {
				cur.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "fld":
				isSlideNum = false
			case "t":
				inT = false
			case "p":
				if inPara {
					if s := strings.TrimSpace(cur.String()); s != "" {
						paras = append(paras, s)
					}
					inPara = false
				}
			}
		}
	}
	return strings.Join(paras, " ")
}

func isSupportedImageExt(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	}
	return false
}
