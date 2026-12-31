package readerui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"rhythmic-reading/internal/doc"
	"rhythmic-reading/internal/engine"
	"rhythmic-reading/internal/prefs"
)

func TestReaderUIV4Requirements(t *testing.T) {
	p := prefs.Default()
	p.Theme = "light"
	promoted := false
	app := NewApp(p, Callbacks{})

	tester := ui.NewTester(app.View, 760, 540)
	tester.Frame()

	// 1. Load rich Markdown + verify zero-shift top bar at BOTH scroll.Y=0 and scrolled!
	md := "# 节律阅读排版验证\n\n## 一、百科与断行对齐\n\n尽管此病症在儿童与青年的范围中被大量地诊断以及研究，然而在多数的范例中，研究人员仍然找不到精确的病因。他们认为基因的原因约占比 75%，与此同时，怀孕期间和尼古丁的接触可能是一个导致病因的外部因素，且似乎与自律与否以及家庭风格没有关系[16]。依照《[精神障碍诊断与统计手册](https://zh.wikipedia.org)》第四版（DSM-IV）的判据，约有 5–7% 的儿童确诊[12][17]，若依照《[国际疾病分类](https://zh.wikipedia.org)》第十版 ICD-10 的判据，则有 1–2% 确诊[18]。\n\n建议治疗的方法依国家不同而有所差异，一般包含心理辅导、生活方式的改变以及药物治疗。在这三种中的一种或多种方式来进行治疗[1]。\n\n- 无序列表项一：符号淡化不干扰阅读。\n- 无序列表项二：右侧锯齿大幅收紧。\n"
	d := doc.ParseMarkdown(md, "")
	d.SourcePath = "/tmp/wiki.md"
	app.SetDocument(d)

	tester.Move(500, 260)
	tester.Advance(600 * time.Millisecond)
	tester.Frame()
	if app.railShown || app.topBarShown {
		t.Fatalf("expected rail and top bar hidden while reading")
	}
	yBefore := app.textColBounds.Y
	saveShot(t, tester, "preview_v4_clean.png")

	// Hover top -> top URL bar appears with ZERO text Y shift!
	tester.Move(360, 14)
	tester.Advance(600 * time.Millisecond)
	tester.Frame()
	if !app.topBarShown {
		t.Fatalf("expected top bar shown")
	}
	yAfter := app.textColBounds.Y
	if yAfter != yBefore {
		t.Fatalf("top bar moved text! before=%.2f after=%.2f", yBefore, yAfter)
	}
	saveShot(t, tester, "preview_v4_topbar.png")

	// 2. Verify monotonic contrast progression (no weight zigzag!)
	var prevBodyW, prevLeadW int
	for lvl := 0; lvl <= 3; lvl++ {
		pr := prefs.Default()
		pr.Theme = "light"
		pr.Contrast = lvl
		pal := ResolvePalette(pr, false)
		if lvl > 0 {
			if pal.BodyWeight != prevBodyW {
				t.Fatalf("contrast level %d changed BodyWeight unexpectedly: %d -> %d", lvl, prevBodyW, pal.BodyWeight)
			}
			if pal.LeadWeight < prevLeadW {
				t.Fatalf("contrast level %d decreased LeadWeight: %d -> %d", lvl, prevLeadW, pal.LeadWeight)
			}
		}
		prevBodyW, prevLeadW = pal.BodyWeight, pal.LeadWeight
	}

	// 3. Verify custom weight setting in popover
	tester.Move(18, 220)
	tester.Advance(600 * time.Millisecond)
	tester.Frame()
	if err := tester.Click("设置"); err != nil {
		t.Fatalf("click gear failed: %v", err)
	}
	tester.Frame()
	if !tester.HasText("字重") || !tester.HasText("正文") || !tester.HasText("过渡") || !tester.HasText("强调") {
		t.Fatalf("missing manual weight controls in settings popover; texts=%v", tester.Texts())
	}
	saveShot(t, tester, "preview_v4_popover.png")

	// 4. Lookup popup with Wikipedia CF_HTML selection (must be 1 continuous paragraph + permanent top-left & top-right & bottom-right controls!)
	wikiCF := `Version:0.9
<!--StartFragment-->。依照《<a href="https://zh.wikipedia.org/wiki/DSM">精神障碍诊断与统计手册</a>》第四版（DSM-IV）的判据，约有 5-7% 的儿童确诊<sup><a href="https://zh.wikipedia.org/#cite_note-12">[12]</a></sup><sup><a href="https://zh.wikipedia.org/#cite_note-17">[17]</a></sup>，若依照《<a href="https://zh.wikipedia.org/wiki/ICD">国际疾病分类</a>》第十版 ICD-10 的判据，则有 1-2% 确诊<sup>[18]</sup>。2015 年估计全球有 5110 万人受到注意缺陷多动障碍影响，男孩确诊的比例明显高于女孩。<!--EndFragment-->`
	selDoc, err := doc.LoadPasted("", wikiCF, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(selDoc.Blocks) != 1 {
		t.Fatalf("expected 1 paragraph for wiki selection, got %d", len(selDoc.Blocks))
	}

	lookup := NewApp(prefs.Default(), Callbacks{
		OnPromoteToMain: func(*doc.Document) { promoted = true },
	})
	lookup.LookupMode = true
	lookup.SetDocument(selDoc)

	lt := ui.NewTester(lookup.View, 540, 250)
	lt.Frame()
	if !lt.HasText("在 Rhythmic Reading 中打开") {
		t.Fatalf("missing permanent top-left open-in-app button on Lookup popup")
	}
	saveShot(t, lt, "preview_v4_lookup.png")

	// Short Lookup popup with rail revealed -> scrollable rail works cleanly
	lt.Move(18, 120)
	lt.Advance(600 * time.Millisecond)
	lt.Frame()
	saveShot(t, lt, "preview_v4_lookup_rail.png")
	_ = promoted
}

func TestCitationsAndMonochromeLinks(t *testing.T) {
	md := "查看[维基百科](https://zh.wikipedia.org)条目[1][2]获取更多信息。"
	d := doc.ParseMarkdown(md, "")
	blk := d.Blocks[0]
	pr := prefs.Default()
	pr.Theme = "light"
	pal := ResolvePalette(pr, false)
	comp := engine.PrepareParagraphs([]string{blk.Text}).Compose(engine.ComposeOptions{Rapid: true, Density: 2, Columns: 32})[0]
	pieces := BuildRhythmicPieces(blk, comp, pal, true, 19)

	foundLink := false
	foundCit := false
	for _, pc := range pieces {
		if pc.Link == "https://zh.wikipedia.org" {
			foundLink = true
			for _, sp := range pc.Spans {
				if !sp.Underline {
					t.Fatalf("expected hyperlink span to be underlined")
				}
				if sp.Color != pal.Body && sp.Color != pal.Minor && sp.Color != pal.Lead {
					t.Fatalf("expected monochrome link color matching rhythmic palette, got %+v", sp.Color)
				}
			}
		}
		for _, sp := range pc.Spans {
			if sp.Text == "[1]" || sp.Text == "[2]" {
				foundCit = true
				if sp.Color != pal.CitationColor {
					t.Fatalf("expected citation %q to use muted CitationColor", sp.Text)
				}
			}
		}
	}
	if !foundLink || !foundCit {
		t.Fatalf("expected both link(%v) and citation(%v) in pieces", foundLink, foundCit)
	}
}

func TestReaderUIV5Features(t *testing.T) {
	p := prefs.Default()
	p.Theme = "light"
	app := NewApp(p, Callbacks{})
	tester := ui.NewTester(app.View, 780, 560)

	md := `# 十五五规划政策知识测试题

## 一、单选题 (total 10 questions, 20\.0 points)

1. \(单选题, 2\.0 points\)
在《中共中央关于制定国民经济和社会发展第十五个五年规划的建议》提出的“十五五”时期经济社会发展必须坚持的六个重大原则中，“坚持改革创新”被赋予了重要地位。其在发展全局中的具体定位是（ ）。
A 根本保证
B 根本立场
C 核心动力
D 内在要求

爱因斯坦质能方程 $E = mc^2$ 与线性关系 \(\alpha + \beta \leq \frac{1}{2}\) 均由内联公式渲染。

$$\sum_{i=1}^{n} x_i = \frac{n(n+1)}{2}$$
`
	d := doc.ParseMarkdown(md, "")
	d.SourcePath = "/tmp/exam.md"
	app.SetDocument(d)

	tester.Move(500, 260)
	tester.Advance(600 * time.Millisecond)
	tester.Frame()

	// Permanent top-right Clear + Open External pills
	if !tester.HasText("清空") || !tester.HasText("默认方式打开") {
		t.Fatalf("expected permanent '清空' and '默认方式打开' buttons; texts=%v", tester.Texts())
	}
	saveShot(t, tester, "preview_v5_exam_latex.png")

	// Click 清空 -> clears document cleanly
	if err := tester.Click("清空"); err != nil {
		t.Fatalf("click 清空 failed: %v", err)
	}
	tester.Frame()
	if app.Doc != nil && len(app.Doc.Blocks) > 0 {
		t.Fatalf("expected document cleared after clicking 清空, got %d blocks", len(app.Doc.Blocks))
	}
	saveShot(t, tester, "preview_v5_cleared.png")

	// DeepSeek selection in Lookup popup preserves all paragraphs, code block, and bullets
	cf := `Version:0.9
<!--StartFragment-->
<p>*不是斜体*</p>
<p>常见转义：</p>
<div class="md-code-block"><div class="banner"><span>markdown</span><button>复制</button><button>下载</button></div><pre><code>\*  显示 *
\_  显示 _
\#  显示 #
\\  显示一个反斜杠 \</code></pre></div>
<p>另外要区分：</p>
<ul>
  <li>在普通 Markdown 文本中：<code>\</code> 是转义符。</li>
  <li>在数学公式 <code>$...$</code> 中：<code>\</code> 是 LaTeX 命令前缀。</li>
</ul>
<p>所以你这个“斜杠”大概率就是 Markdown escape。</p>
<!--EndFragment-->`
	selDoc, err := doc.LoadPasted("", cf, "")
	if err != nil {
		t.Fatal(err)
	}
	lookup := NewApp(prefs.Default(), Callbacks{})
	lookup.LookupMode = true
	lookup.SetDocument(selDoc)
	lt := ui.NewTester(lookup.View, 580, 440)
	lt.Frame()
	saveShot(t, lt, "preview_v5_deepseek_lookup.png")
}

func TestZeroShiftSidebarAndWeightRange(t *testing.T) {
	p := prefs.Default()
	p.Theme = "light"
	p.Measure = "standard" // ~32 chars
	app := NewApp(p, Callbacks{})
	d := doc.ParseMarkdown("# 标题\n\n这是一段用于验证宽屏下左侧侧边栏显隐时文字左基线完全保持不动的测试段落。如果窗口足够宽，文字区域应当纹丝不动。", "")
	app.SetDocument(d)

	// 1. Wide window (980px): natural text left edge is well past 72px rail -> 0.00px shift!
	wide := ui.NewTester(app.View, 980, 560)
	wide.Move(500, 260)
	wide.Advance(600 * time.Millisecond)
	wide.Frame()
	if app.railShown {
		t.Fatalf("expected rail hidden at rest on wide window")
	}
	xHidden := app.textColBounds.X
	if xHidden < 72 {
		t.Fatalf("expected wide window text left >= 72, got %.2f", xHidden)
	}

	wide.Move(18, 220)
	wide.Advance(600 * time.Millisecond)
	wide.Frame()
	if !app.railShown {
		t.Fatalf("expected rail shown on left hover")
	}
	xShown := app.textColBounds.X
	if xShown != xHidden {
		t.Fatalf("wide window sidebar shifted text! hidden=%.2f shown=%.2f", xHidden, xShown)
	}

	// 2. Narrow window (540px): revealing rail pushes text just enough to clear 72px rail!
	narrow := ui.NewTester(app.View, 540, 440)
	narrow.Move(300, 220)
	narrow.Advance(600 * time.Millisecond)
	narrow.Frame()
	narrow.Move(18, 220)
	narrow.Advance(600 * time.Millisecond)
	narrow.Frame()
	if app.textColBounds.X < 71.5 {
		t.Fatalf("narrow window text covered by rail: x=%.2f", app.textColBounds.X)
	}

	// 3. Full 100..900 weight range, 25-unit precision, monotonic push, and no contrast-0 weight cap
	app.setWeight("body", 100)
	app.setWeight("minor", 225)
	app.setWeight("lead", 900)
	if app.Prefs.WeightBody != 100 || app.Prefs.WeightMinor != 225 || app.Prefs.WeightLead != 900 {
		t.Fatalf("unexpected weights: %d/%d/%d", app.Prefs.WeightBody, app.Prefs.WeightMinor, app.Prefs.WeightLead)
	}
	app.Prefs.Contrast = 0
	pal := ResolvePalette(app.Prefs, false)
	if pal.BodyWeight != 100 || pal.MinorWeight != 225 || pal.LeadWeight != 900 {
		t.Fatalf("contrast 0 must honor full manual weights, got %d/%d/%d", pal.BodyWeight, pal.MinorWeight, pal.LeadWeight)
	}
	// Monotonic push: raising body to 650 pushes minor to 650 while keeping lead 900
	app.setWeight("body", 650)
	if app.Prefs.WeightBody != 650 || app.Prefs.WeightMinor != 650 || app.Prefs.WeightLead != 900 {
		t.Fatalf("expected monotonic push 650/650/900, got %d/%d/%d", app.Prefs.WeightBody, app.Prefs.WeightMinor, app.Prefs.WeightLead)
	}

	// 4. Verify transient density/contrast level hint renders on top-most layer outside railScroller
	wide.Move(18, 220)
	wide.Advance(600 * time.Millisecond)
	wide.Frame()
	if err := wide.Click("密度"); err != nil {
		t.Fatalf("click 密度 failed: %v", err)
	}
	wide.Frame()
	if !wide.HasText("默认 3/5") {
		t.Fatalf("expected top-layer density badge '默认 3/5', texts=%v", wide.Texts())
	}
	saveShot(t, wide, "preview_v5_hint_overlay.png")
}

func TestTOCAndStartPageUpgrades(t *testing.T) {
	p := prefs.Default()
	p.Theme = "light"
	submitted := ""
	app := NewApp(p, Callbacks{
		OnPasteSubmit: func(text string) { submitted = text },
	})

	// 1. Start page: subtle gray hint, right-aligned "打开文件", SVG checkmark button, and auto-expanding multiline textarea
	tt := ui.NewTester(app.View, 820, 560)
	tt.Frame()
	if !tt.HasText("拖入文件，或在上方输入网址、粘贴文本开始阅读") {
		t.Fatalf("missing start page gray hint; texts=%v", tt.Texts())
	}
	openRect, ok := tt.Find("打开文件")
	if !ok {
		t.Fatalf("missing right-aligned '打开文件' button")
	}
	if openRect.X+openRect.W < 780 {
		t.Fatalf("expected '打开文件' right-aligned near 804, got rect=%+v", openRect)
	}
	if _, ok := tt.Find("目录"); ok {
		t.Fatalf("TOC button must NOT show on empty start page")
	}
	saveShot(t, tt, "preview_v6_start_page.png")

	// Auto-expand textarea for long multiline text + submit via SVG checkmark button without pressing Enter
	emptyInputRect, ok := tt.Find("输入网址或粘贴文本")
	if !ok {
		t.Fatalf("missing top textarea")
	}
	app.urlInput = "第一行测试文本，输入较长内容时输入框应当自动展开宽度与高度。\n第二行内容可以清晰看到换行。\n第三行继续输入更多文字，确认无需回车也能直接点击右侧对号按钮开始阅读。"
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	expandedRect, ok := tt.Find("输入网址或粘贴文本")
	if !ok {
		t.Fatalf("missing expanded textarea")
	}
	if expandedRect.H <= emptyInputRect.H*1.6 || expandedRect.W <= emptyInputRect.W+40 {
		t.Fatalf("expected textarea to auto-expand both height & width: empty=%+v expanded=%+v", emptyInputRect, expandedRect)
	}
	saveShot(t, tt, "preview_v6_start_expanded.png")

	if err := tt.Click("确认阅读"); err != nil {
		t.Fatalf("click SVG checkmark button failed: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	if submitted == "" {
		t.Fatalf("expected clicking SVG checkmark button to submit input")
	}

	// 2. Plain text (no headings) -> TOC button MUST stay hidden
	plainDoc := doc.ParsePlainText("这是一段纯文本内容，没有任何 Markdown 标题。\n\n第二段依然是普通纯文本。", "")
	app.SetDocument(plainDoc)
	tt.Move(18, 220)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("目录"); ok {
		t.Fatalf("TOC button must NOT show for plain text without headings")
	}

	// 3. Multi-level Markdown document -> TOC hover preview + click-to-pin Typora sidebar
	md := "# 节律阅读核心原理\n\n导言段落。\n\n## 一、稀疏逻辑回归词界校正\n\n正文一。\n\n### 1.1 系统增强与回退双模型（超长标题不换行截断验证示例）\n\n正文二。\n\n### 1.2 繁简归一化折叠\n\n正文三。\n\n## 二、加权区间调度与断行保护\n\n正文四。\n\n### 2.1 动态规划视觉节律锚点\n\n正文五。\n"
	mdDoc := doc.ParseMarkdown(md, "")
	app.SetDocument(mdDoc)
	tt.Move(18, 220)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()

	// 3a. Hovering TOC button opens floating hover-preview without pinning
	tocBtnRect, ok := tt.Find("目录")
	if !ok {
		t.Fatalf("expected TOC button on multi-level markdown")
	}
	tt.Move(tocBtnRect.X+tocBtnRect.W/2, tocBtnRect.Y+tocBtnRect.H/2)
	tt.Frame()
	if !app.tocHoverOpen || app.tocPinned {
		t.Fatalf("expected hover preview active & unpinned: hover=%v pinned=%v", app.tocHoverOpen, app.tocPinned)
	}
	saveShot(t, tt, "preview_v6_toc_panel.png")

	// Moving mouse across into the floating card and clicking a heading jumps & dismisses hover preview
	hItemRect, ok := tt.Find("一、稀疏逻辑回归词界校正")
	if !ok {
		t.Fatalf("missing heading inside hover TOC")
	}
	tt.Move(hItemRect.X+20, hItemRect.Y+hItemRect.H/2)
	tt.Frame()
	if !app.tocHoverOpen {
		t.Fatalf("expected floating TOC to stay open when pointer moves into it")
	}
	if err := tt.Click("一、稀疏逻辑回归词界校正"); err != nil {
		t.Fatalf("click heading in hover TOC failed: %v", err)
	}
	tt.Frame()
	if app.tocHoverOpen || app.tocPinned {
		t.Fatalf("expected floating TOC to close after clicking a heading in hover mode")
	}

	// Hover again then move elsewhere -> floating TOC disappears
	tt.Move(18, 220)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	tocBtnRect, _ = tt.Find("目录")
	tt.Move(tocBtnRect.X+tocBtnRect.W/2, tocBtnRect.Y+tocBtnRect.H/2)
	tt.Frame()
	if !app.tocHoverOpen {
		t.Fatalf("expected floating TOC to reopen on hover")
	}
	tt.Move(600, 300)
	tt.Frame()
	if app.tocHoverOpen {
		t.Fatalf("expected floating TOC to vanish when moving pointer elsewhere")
	}

	// 3b. Clicking TOC button pins Typora-style docked sidebar permanently until clicked again
	tt.Move(18, 220)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("目录"); err != nil {
		t.Fatalf("click TOC button to pin failed: %v", err)
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !app.tocPinned {
		t.Fatalf("expected tocPinned=true after clicking TOC button")
	}
	// Move mouse into reading area -> docked TOC stays pinned while rail auto-hides!
	tt.Move(600, 300)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !app.tocPinned {
		t.Fatalf("expected docked TOC to stay pinned when pointer moves to reading area")
	}
	tocRect, ok := tt.Find("目录面板")
	if !ok {
		t.Fatalf("missing docked TOC panel")
	}
	if app.textColBounds.X < tocRect.W-1 {
		t.Fatalf("docked TOC overlaps reading text! tocW=%.1f textX=%.1f", tocRect.W, app.textColBounds.X)
	}
	saveShot(t, tt, "preview_v7_toc_pinned.png")

	// Manual resize of pinned TOC panel width via right-edge drag handle
	origW := tocRect.W
	handleRect, ok := tt.Find("调整目录宽度")
	if !ok {
		t.Fatalf("missing TOC right-edge resize handle")
	}
	cx := handleRect.X + handleRect.W/2
	cy := handleRect.Y + handleRect.H/2
	tt.Press(cx, cy)
	tt.Move(cx+75, cy)
	tt.Release(cx+75, cy)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	resizedRect, _ := tt.Find("目录面板")
	if resizedRect.W < origW+50 {
		t.Fatalf("expected TOC panel width to grow after drag: before=%.1f after=%.1f", origW, resizedRect.W)
	}
	saveShot(t, tt, "preview_v6_toc_resized.png")

	// Reveal rail at far-left edge (x <= 10) and click TOC button again -> unpins & collapses!
	tt.Move(6, 260)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("目录"); err != nil {
		t.Fatalf("second click TOC button to unpin failed: %v", err)
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if app.tocPinned {
		t.Fatalf("expected tocPinned=false after second click")
	}
}

func TestWideScreenMeasureAndRightEdgeAlignment(t *testing.T) {
	// 1. Large-screen auto caps at 44 chars, xl = 48 chars, custom = 60 chars
	autoLay := engine.Layout(1400, 0, "auto")
	if autoLay.Columns != 44 {
		t.Fatalf("expected large-screen auto=44 columns, got %d", autoLay.Columns)
	}
	xlLay := engine.Layout(1400, 0, "xl")
	if xlLay.Columns != 48 {
		t.Fatalf("expected xl preset=48 columns, got %d", xlLay.Columns)
	}
	customLay := engine.Layout(1600, 0, "custom:60")
	if customLay.Columns != 60 {
		t.Fatalf("expected custom:60 columns, got %d", customLay.Columns)
	}

	// 2. Optical right-edge alignment strictly reduces right-edge variance without adding extra lines
	text := "尽管此病症在儿童与青年的范围中被大量地诊断以及研究，然而在多数的范例中，研究人员仍然找不到精确的病因。他们认为基因的原因约占比 75%，与此同时，怀孕期间和尼古丁的接触可能是一个导致病因的外部因素，且似乎与自律与否以及家庭风格没有关系[16]。依照《精神障碍诊断与统计手册》第四版（DSM-IV）的判据，约有 5–7% 的儿童确诊[12][17]，若依照《国际疾病分类》第十版 ICD-10 的判据，则有 1–2% 确诊[18]。"
	blk := doc.Block{Kind: doc.BlockParagraph, Text: text}
	comp := engine.PrepareParagraphs([]string{text}).Compose(engine.ComposeOptions{Rapid: true, Density: 2, Columns: 32})[0]
	p := prefs.Default()
	p.Theme = "light"
	pal := ResolvePalette(p, false)

	baseSize := float32(19)
	lineH := float32(1.8)
	track := float32(19 * 0.015)
	colW := float32(618)

	rawPieces := BuildRhythmicPieces(blk, comp, pal, true, baseSize)
	optPieces := OptimizePiecesAlignment(rawPieces, colW, baseSize, lineH, track, defaultSansStack)

	font := ui.Font{Family: defaultSansStack, Size: baseSize, LineHeight: lineH, Features: "chws"}
	rawLines := ui.ShapeRichTextWith(withDefaultTracking(flattenPieces(rawPieces), track), font, ui.TextShape{Width: colW, Pretty: true}).Lines()
	optLines := ui.ShapeRichTextWith(withDefaultTracking(flattenPieces(optPieces), track), font, ui.TextShape{Width: colW, Pretty: true}).Lines()

	if len(optLines) > len(rawLines) {
		t.Fatalf("alignment tuning increased line count: %d -> %d", len(rawLines), len(optLines))
	}
	rawSD := rightEdgeStdDev(rawLines, colW)
	optSD := rightEdgeStdDev(optLines, colW)
	t.Logf("right-edge shortfall RMSE: raw=%.2fpx -> opt=%.2fpx (lines=%d)", rawSD, optSD, len(optLines))
	if optSD > rawSD {
		t.Fatalf("expected optical alignment to tighten right edge: raw=%.2f opt=%.2f", rawSD, optSD)
	}
}

func saveShot(t *testing.T, tester *ui.Tester, name string) {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "tmp")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return
	}
	img := tester.Image()
	if img == nil {
		return
	}
	out := filepath.Join(dir, name)
	f, err := os.Create(out)
	if err != nil {
		return
	}
	defer f.Close()
	_ = png.Encode(f, img)
}
