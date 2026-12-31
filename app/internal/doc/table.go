package doc

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

const maxDisplayTableRows = 400

// ParseCSV parses CSV or TSV bytes (UTF-8 or GB18030) into a table Document.
func ParseCSV(raw []byte, title string, forceTab bool) (*Document, error) {
	text := DecodeTextBytes(raw)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	comma := ','
	if forceTab {
		comma = '\t'
	} else {
		firstLine := text
		if nl := strings.IndexByte(firstLine, '\n'); nl >= 0 {
			firstLine = firstLine[:nl]
		}
		tabs := strings.Count(firstLine, "\t")
		commas := strings.Count(firstLine, ",")
		semis := strings.Count(firstLine, ";")
		if tabs > commas && tabs >= semis {
			comma = '\t'
		} else if semis > commas && semis > tabs {
			comma = ';'
		}
	}

	r := csv.NewReader(strings.NewReader(text))
	r.Comma = comma
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("解析表格失败: %w", err)
	}

	d := &Document{
		Title:  title,
		Format: "csv",
	}
	if forceTab || comma == '\t' {
		d.Format = "tsv"
	}
	if d.Title == "" {
		d.Title = "表格数据"
	}

	// Filter completely empty trailing rows
	var rows [][]string
	for _, rec := range records {
		empty := true
		for _, cell := range rec {
			if strings.TrimSpace(cell) != "" {
				empty = false
				break
			}
		}
		if !empty {
			rows = append(rows, rec)
		}
	}
	if len(rows) == 0 {
		d.Blocks = append(d.Blocks, Block{Kind: BlockParagraph, Text: "（空表格）"})
		return d, nil
	}

	d.Blocks = append(d.Blocks, Block{
		Kind:  BlockHeading,
		Level: 1,
		Text:  d.Title,
	})
	totalData := len(rows) - 1
	if totalData > 0 {
		d.Blocks = append(d.Blocks, Block{
			Kind: BlockParagraph,
			Text: fmt.Sprintf("共 %d 行、%d 列数据。", totalData, len(rows[0])),
		})
	}

	body := rows[1:]
	truncated := false
	if len(body) > maxDisplayTableRows {
		body = body[:maxDisplayTableRows]
		truncated = true
	}
	d.Blocks = append(d.Blocks, Block{
		Kind:    BlockTable,
		Headers: rows[0],
		Rows:    body,
	})
	if truncated {
		d.Blocks = append(d.Blocks, Block{
			Kind: BlockQuote,
			Text: fmt.Sprintf("为保证阅读流畅度，当前仅展示前 %d 行（全文共 %d 行）。", maxDisplayTableRows, totalData),
		})
	}
	d.BuildOutline()
	return d, nil
}

type xlsxSheetRef struct {
	name string
	path string
}

// ParseXLSX parses a simple Excel .xlsx workbook using pure Go stdlib.
func ParseXLSX(data []byte, title string) (*Document, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("无法打开 XLSX 文件: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}

	var shared []string
	if sf, ok := files["xl/sharedStrings.xml"]; ok {
		if raw, err := readZipFile(sf); err == nil {
			shared = parseXLSXSharedStrings(raw)
		}
	}

	var sheets []xlsxSheetRef
	if wb, ok := files["xl/workbook.xml"]; ok {
		rels := map[string]string{}
		if rf, ok := files["xl/_rels/workbook.xml.rels"]; ok {
			if raw, err := readZipFile(rf); err == nil {
				rels = parseXLSXRels(raw)
			}
		}
		if raw, err := readZipFile(wb); err == nil {
			sheets = parseXLSXSheets(raw, rels)
		}
	}
	if len(sheets) == 0 {
		for name := range files {
			if strings.HasPrefix(name, "xl/worksheets/sheet") && strings.HasSuffix(name, ".xml") {
				sheets = append(sheets, xlsxSheetRef{name: strings.TrimSuffix(path.Base(name), ".xml"), path: name})
			}
		}
	}

	d := &Document{
		Title:  title,
		Format: "xlsx",
	}
	if d.Title == "" {
		d.Title = "Excel 表格"
	}

	for _, sh := range sheets {
		f, ok := files[sh.path]
		if !ok {
			continue
		}
		raw, err := readZipFile(f)
		if err != nil {
			continue
		}
		rows := parseXLSXWorksheet(raw, shared)
		if len(rows) == 0 {
			continue
		}
		d.Blocks = append(d.Blocks, Block{Kind: BlockHeading, Level: 2, Text: sh.name})
		body := rows[1:]
		if len(body) > maxDisplayTableRows {
			body = body[:maxDisplayTableRows]
		}
		d.Blocks = append(d.Blocks, Block{
			Kind:    BlockTable,
			Headers: rows[0],
			Rows:    body,
		})
	}
	if len(d.Blocks) == 0 {
		d.Blocks = append(d.Blocks, Block{Kind: BlockParagraph, Text: "（未在工作簿中读取到表格数据）"})
	}
	d.BuildOutline()
	return d, nil
}

func parseXLSXSharedStrings(raw []byte) []string {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var out []string
	var cur strings.Builder
	inSI, inT := false, false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "si" {
				inSI = true
				cur.Reset()
			} else if t.Name.Local == "t" && inSI {
				inT = true
			}
		case xml.CharData:
			if inSI && inT {
				cur.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inT = false
			} else if t.Name.Local == "si" {
				out = append(out, cur.String())
				inSI = false
			}
		}
	}
	return out
}

func parseXLSXRels(raw []byte) map[string]string {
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
			if id != "" && target != "" {
				target = strings.TrimPrefix(target, "/")
				if !strings.HasPrefix(target, "xl/") {
					target = "xl/" + target
				}
				rels[id] = path.Clean(target)
			}
		}
	}
	return rels
}

func parseXLSXSheets(raw []byte, rels map[string]string) []xlsxSheetRef {
	var out []xlsxSheetRef
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sheet" {
			name := attrVal(se.Attr, "name")
			rid := attrVal(se.Attr, "id")
			if p, ok := rels[rid]; ok {
				out = append(out, xlsxSheetRef{name: name, path: p})
			}
		}
	}
	return out
}

func colIndexFromRef(ref string) int {
	col := 0
	for i := 0; i < len(ref); i++ {
		ch := ref[i]
		if ch >= 'A' && ch <= 'Z' {
			col = col*26 + int(ch-'A'+1)
		} else if ch >= 'a' && ch <= 'z' {
			col = col*26 + int(ch-'a'+1)
		} else {
			break
		}
	}
	if col > 0 {
		return col - 1
	}
	return -1
}

func parseXLSXWorksheet(raw []byte, shared []string) [][]string {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var rows [][]string
	var curRow []string
	var cellType, cellRef string
	var valBuf strings.Builder
	inCell, inVal, inInlineT := false, false, false

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				curRow = nil
			case "c":
				inCell = true
				cellType = attrVal(t.Attr, "t")
				cellRef = attrVal(t.Attr, "r")
				valBuf.Reset()
			case "v":
				if inCell {
					inVal = true
				}
			case "t":
				if inCell && cellType == "inlineStr" {
					inInlineT = true
				}
			}
		case xml.CharData:
			if inCell && (inVal || inInlineT) {
				valBuf.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inVal = false
			case "t":
				inInlineT = false
			case "c":
				inCell = false
				v := strings.TrimSpace(valBuf.String())
				switch cellType {
				case "s":
					if idx, err := strconv.Atoi(v); err == nil && idx >= 0 && idx < len(shared) {
						v = shared[idx]
					}
				case "b":
					if v == "1" {
						v = "TRUE"
					} else if v == "0" {
						v = "FALSE"
					}
				default:
					// Clean floating-point noise like 12.300000000000001
					if cellType == "" && strings.Contains(v, ".") && len(v) > 12 {
						if fv, err := strconv.ParseFloat(v, 64); err == nil {
							v = strconv.FormatFloat(fv, 'f', -1, 64)
						}
					}
				}
				colIdx := colIndexFromRef(cellRef)
				if colIdx < 0 {
					curRow = append(curRow, strings.TrimSpace(v))
				} else {
					for len(curRow) <= colIdx {
						curRow = append(curRow, "")
					}
					curRow[colIdx] = strings.TrimSpace(v)
				}
			case "row":
				nonEmpty := false
				for _, c := range curRow {
					if c != "" {
						nonEmpty = true
						break
					}
				}
				if nonEmpty {
					rows = append(rows, curRow)
				}
			}
		}
	}
	return rows
}

var _ = io.EOF
