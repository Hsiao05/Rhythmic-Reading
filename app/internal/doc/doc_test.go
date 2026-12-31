package doc

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
)

func TestParseMarkdownRich(t *testing.T) {
	d := DemoDocument()
	if d.Title != "少等了四分钟，为什么还是赶不上车？" {
		t.Fatalf("unexpected title: %q", d.Title)
	}
	if len(d.Headings) < 4 {
		t.Fatalf("expected >= 4 headings in demo, got %d", len(d.Headings))
	}
	hasTable := false
	hasQuote := false
	hasList := false
	for _, b := range d.Blocks {
		if b.Kind == BlockTable && len(b.Headers) == 4 && len(b.Rows) == 3 {
			hasTable = true
		}
		if b.Kind == BlockQuote {
			hasQuote = true
		}
		if b.Kind == BlockListItem {
			hasList = true
		}
	}
	if !hasTable || !hasQuote || !hasList {
		t.Fatalf("missing rich blocks: table=%v quote=%v list=%v", hasTable, hasQuote, hasList)
	}
	// Check H1 / H2 / H3 breadcrumb generation
	foundCrumb := false
	for _, h := range d.Headings {
		if h.Level == 3 && h.Breadcrumb == "少等了四分钟，为什么还是赶不上车？  /  二、一次三分钟的调度实验  /  2.1 工作日与周末的差异" {
			foundCrumb = true
		}
	}
	if !foundCrumb {
		t.Fatalf("expected H1/H2/H3 breadcrumb, got %+v", d.Headings)
	}
}

func TestParseCSVAndDocxAndHTML(t *testing.T) {
	// 1. CSV
	csvDoc, err := ParseCSV([]byte("姓名,分数,备注\n张三,95,表现优秀\n李四,88,稳定\n"), "成绩单", false)
	if err != nil {
		t.Fatal(err)
	}
	foundTable := false
	for _, b := range csvDoc.Blocks {
		if b.Kind == BlockTable && len(b.Headers) == 3 && len(b.Rows) == 2 {
			foundTable = true
		}
	}
	if !foundTable {
		t.Fatalf("csv table not parsed: %+v", csvDoc.Blocks)
	}

	// 2. Minimal DOCX in memory
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>项目总结</w:t></w:r></w:p>
    <w:p><w:r><w:t>这是第一段正文，包含</w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>加粗内容</w:t></w:r><w:r><w:t>。</w:t></w:r></w:p>
    <w:tbl><w:tr><w:tc><w:p><w:r><w:t>指标</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>数值</w:t></w:r></w:p></w:tc></w:tr>
           <w:tr><w:tc><w:p><w:r><w:t>延迟</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>12ms</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
  </w:body>
</w:document>`))
	_ = zw.Close()

	docxDoc, err := ParseDocx(buf.Bytes(), "")
	if err != nil {
		t.Fatal(err)
	}
	if docxDoc.Title != "项目总结" || len(docxDoc.Blocks) != 3 {
		t.Fatalf("unexpected docx parse: title=%q blocks=%d", docxDoc.Title, len(docxDoc.Blocks))
	}

	// 3. HTML with noise + article + CF_HTML wrapper
	cf := "Version:0.9\r\nStartHTML:000000\r\n<!--StartFragment--><html><body><nav>首页 导航 菜单</nav><article><h1>网页主标题</h1><p>这是一段正文内容，用来测试 Readability 主体提取是否准确保留核心段落并剔除导航栏。</p><p>第二段继续补充说明。</p></article><footer>版权所有</footer></body></html><!--EndFragment-->"
	htmlDoc := ParseHTML(cf, "")
	if htmlDoc.Title != "网页主标题" {
		t.Fatalf("expected html title '网页主标题', got %q", htmlDoc.Title)
	}
	if len(htmlDoc.Blocks) < 2 {
		t.Fatalf("expected >= 2 html blocks, got %+v", htmlDoc.Blocks)
	}
	for _, b := range htmlDoc.Blocks {
		if b.Text == "版权所有" || b.Text == "首页 导航 菜单" {
			t.Fatalf("noise leaked into extracted html: %q", b.Text)
		}
	}

	// 4. Wikipedia bare inline CF_HTML selection (regression for SnowShot_2026-12-31_20-36-27.png)
	wikiCF := `Version:0.9
StartHTML:000000
<!--StartFragment-->。依照《<a href="https://zh.wikipedia.org/wiki/DSM">精神障碍诊断与统计手册</a>》第四版（DSM-IV）的判据，约有5-7%的儿童确诊<sup><a href="https://zh.wikipedia.org/#cite_note-12">[12]</a></sup><sup><a href="https://zh.wikipedia.org/#cite_note-17">[17]</a></sup>，若依照《<a href="https://zh.wikipedia.org/wiki/ICD">国际疾病分类</a>》第十版ICD-10的判据，则有1-2%确诊<sup>[18]</sup>。<!--EndFragment-->`
	wikiDoc := ParseHTML(wikiCF, "")
	if len(wikiDoc.Blocks) != 1 {
		t.Fatalf("expected Wikipedia inline selection to stay as 1 continuous paragraph, got %d blocks: %+v", len(wikiDoc.Blocks), wikiDoc.Blocks)
	}
	if wikiDoc.Blocks[0].Kind != BlockParagraph {
		t.Fatalf("expected BlockParagraph, got %d", wikiDoc.Blocks[0].Kind)
	}
}

func TestParseRealPDF(t *testing.T) {
	pdfPath := os.Getenv("RR_TEST_PDF")
	if pdfPath == "" {
		t.Skip("set RR_TEST_PDF to run external PDF fixture test")
	}
	if _, err := os.Stat(pdfPath); err != nil {
		t.Skip("test pdf not present")
	}
	d, err := LoadFile(pdfPath)
	if err != nil {
		t.Fatalf("LoadFile PDF failed: %v", err)
	}
	if len(d.Blocks) == 0 {
		t.Fatalf("expected non-empty PDF blocks")
	}
	t.Logf("PDF title=%q blocks=%d first=%q", d.Title, len(d.Blocks), d.Blocks[0].Text)
	for i := 0; i < len(d.Blocks) && i < 4; i++ {
		rs := []rune(d.Blocks[i].Text)
		if len(rs) > 50 {
			rs = rs[:50]
		}
		t.Logf("  block[%d] kind=%d: %s", i, d.Blocks[i].Kind, string(rs))
	}
}

func TestParsePPTXWithNotesTableAndImage(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	addZip := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	addZip("ppt/presentation.xml", `<?xml version="1.0"?><p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst></p:presentation>`)
	addZip("ppt/_rels/presentation.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/></Relationships>`)
	addZip("ppt/slides/_rels/slide1.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rImg1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/image1.png"/><Relationship Id="rNote1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide" Target="../notesSlides/notesSlide1.xml"/></Relationships>`)
	addZip("ppt/slides/slide1.xml", `<?xml version="1.0"?><p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:cSld><p:spTree><p:sp><p:nvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:txBody><a:p><a:r><a:t>季度研发总结</a:t></a:r></a:p></p:txBody></p:sp><p:sp><p:txBody><a:p><a:pPr lvl="0"/><a:buChar char="•"/><a:r><a:t>流畅度提升 200%</a:t></a:r></a:p></p:txBody></p:sp><p:pic><p:blipFill><a:blip r:embed="rImg1"/></p:blipFill></p:pic></p:spTree></p:cSld></p:sld>`)
	addZip("ppt/notesSlides/notesSlide1.xml", `<?xml version="1.0"?><p:notes xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>重点演示虚拟化滚动性能</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:notes>`)

	// Create a valid 64x64 PNG inside ppt/media/image1.png
	pngImg := make([]byte, 0, 512)
	{
		var pb bytes.Buffer
		im := image.NewRGBA(image.Rect(0, 0, 64, 64))
		_ = png.Encode(&pb, im)
		pngImg = pb.Bytes()
	}
	w, _ := zw.Create("ppt/media/image1.png")
	_, _ = w.Write(pngImg)
	_ = zw.Close()

	d, err := ParsePPTX(buf.Bytes(), "")
	if err != nil {
		t.Fatalf("ParsePPTX failed: %v", err)
	}
	if d.Title != "季度研发总结" {
		t.Fatalf("unexpected PPTX title %q", d.Title)
	}
	foundHeading, foundBullet, foundImg, foundNote := false, false, false, false
	for _, b := range d.Blocks {
		switch b.Kind {
		case BlockHeading:
			foundHeading = true
		case BlockListItem:
			if strings.Contains(b.Text, "流畅度") {
				foundBullet = true
			}
		case BlockImage:
			if len(b.ImageData) > 0 {
				foundImg = true
			}
		case BlockQuote:
			if strings.Contains(b.Text, "备注：") {
				foundNote = true
			}
		}
	}
	if !foundHeading || !foundBullet || !foundImg || !foundNote {
		t.Fatalf("missing pptx blocks: heading=%v bullet=%v img=%v note=%v", foundHeading, foundBullet, foundImg, foundNote)
	}
}

func TestMarkdownEscapesSoftBreaksAndLatex(t *testing.T) {
	md := `# 十五五规划政策知识测试题

# 一、单选题 (total 10 questions, 20\.0 points)

1. \(单选题, 2\.0 points\)
在《中共中央关于制定国民经济和社会发展第十五个五年规划的建议》提出的“十五五”时期经济社会发展必须坚持的六个重大原则中，“坚持改革创新”被赋予了重要地位。其在发展全局中的具体定位是（ ）。
A 根本保证
B 根本立场
C 核心动力
D 内在要求

爱因斯坦质能方程为 $E = mc^2$，且满足 \(\alpha + \beta \leq \frac{1}{2}\)。

$$\sum_{i=1}^{n} x_i = \frac{n(n+1)}{2}$$
`
	d := ParseMarkdown(md, "")

	// 1. Heading backslash escape unescaped cleanly: 20\.0 -> 20.0
	foundHeading := false
	for _, b := range d.Blocks {
		if b.Kind == BlockHeading && strings.Contains(b.Text, "20.0 points") && !strings.Contains(b.Text, `\.`) {
			foundHeading = true
		}
	}
	if !foundHeading {
		t.Fatalf("expected unescaped heading '20.0 points', got blocks=%+v", d.Blocks)
	}

	// 2. List item unescapes \(单选题, 2\.0 points\) AND preserves soft line breaks for A/B/C/D!
	foundList := false
	for _, b := range d.Blocks {
		if b.Kind == BlockListItem {
			foundList = true
			if strings.Contains(b.Text, `\(`) || strings.Contains(b.Text, `\.`) {
				t.Fatalf("raw backslash leaked in list item: %q", b.Text)
			}
			if !strings.Contains(b.Text, "(单选题, 2.0 points)") {
				t.Fatalf("expected '(单选题, 2.0 points)', got %q", b.Text)
			}
			if !strings.Contains(b.Text, "\nA 根本保证\nB 根本立场\nC 核心动力\nD 内在要求") {
				t.Fatalf("soft line breaks collapsed in list item: %q", b.Text)
			}
		}
	}
	if !foundList {
		t.Fatalf("expected BlockListItem")
	}

	// 3. Inline LaTeX math ($...$ and \(...\)) parsed into Math inlines with superscripts & Greek
	foundInlineMath := false
	foundSuper := false
	for _, b := range d.Blocks {
		if b.Kind == BlockParagraph && strings.Contains(b.Text, "质能方程") {
			for _, in := range b.Inlines {
				if in.Math {
					foundInlineMath = true
				}
				if in.Super && in.Text == "2" {
					foundSuper = true
				}
			}
			if !strings.Contains(b.Text, "α") || !strings.Contains(b.Text, "≤") {
				t.Fatalf("expected rendered Greek/operator in inline LaTeX, got %q", b.Text)
			}
		}
	}
	if !foundInlineMath || !foundSuper {
		t.Fatalf("inline LaTeX failed: math=%v super=%v", foundInlineMath, foundSuper)
	}

	// 4. Display LaTeX block math $$...$$
	foundBlockMath := false
	for _, b := range d.Blocks {
		if b.Kind == BlockMath {
			foundBlockMath = true
			if !strings.Contains(b.Text, "∑") {
				t.Fatalf("expected rendered ∑ in BlockMath, got %q", b.Text)
			}
		}
	}
	if !foundBlockMath {
		t.Fatalf("expected BlockMath block for $$...$$")
	}
}

func TestParseHTMLFragmentDeepSeek(t *testing.T) {
	cf := `Version:0.9
StartHTML:000000
<!--StartFragment-->
<p>*不是斜体*</p>
<p>常见转义：</p>
<div class="md-code-block">
  <div class="md-code-block-banner"><span>markdown</span><button>复制</button><button>下载</button></div>
  <pre><code>\*  显示 *
\_  显示 _
\#  显示 #
\[  显示 [
\\  显示一个反斜杠 \
\|  在表格中显示 |</code></pre>
</div>
<p>另外要区分：</p>
<ul>
  <li>在普通 Markdown 文本中：<code>\</code> 是转义符。</li>
  <li>想显示一个反斜杠本身：通常写 <code>\\</code>，或放进代码里。</li>
  <li>在数学公式 <code>$...$</code> 中：<code>\</code> 是 LaTeX 命令前缀。</li>
</ul>
<p>所以你这个“斜杠”大概率就是 Markdown escape。</p>
<!--EndFragment-->`

	d, err := LoadPasted("", cf, "")
	if err != nil {
		t.Fatalf("LoadPasted failed: %v", err)
	}
	var allText strings.Builder
	hasCode := false
	listCount := 0
	for _, b := range d.Blocks {
		allText.WriteString(b.Text)
		allText.WriteByte('\n')
		if b.Kind == BlockCode {
			hasCode = true
		}
		if b.Kind == BlockListItem {
			listCount++
		}
	}
	full := allText.String()
	for _, must := range []string{"*不是斜体*", "常见转义：", "显示一个反斜杠", "另外要区分：", "是转义符", "LaTeX 命令前缀", "Markdown escape"} {
		if !strings.Contains(full, must) {
			t.Fatalf("DeepSeek selection dropped %q! Full parsed text:\n%s", must, full)
		}
	}
	if strings.Contains(full, "复制") || strings.Contains(full, "下载") {
		t.Fatalf("UI button noise leaked into DeepSeek selection:\n%s", full)
	}
	if !hasCode || listCount != 3 {
		t.Fatalf("expected code block (%v) and 3 list items (%d), blocks=%+v", hasCode, listCount, d.Blocks)
	}
}
