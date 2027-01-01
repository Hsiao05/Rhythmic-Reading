package engine

import (
	"strings"
	"testing"
)

func TestEngineDemoAndBilingual(t *testing.T) {
	text := "一座城市的三条公交线路都换上了新时刻表。试运行一个月后，平均候车时间从 12 分钟降至 8 分钟。乘客却没有觉得等车更轻松。\r\n\r\n容量为 128 GB，A shorter average wait can hide a missed connection."
	doc := Prepare(text)
	lay := Layout(618, 0, "auto")
	if lay.Columns != 28 {
		t.Fatalf("expected 28 columns at width 618, got %d", lay.Columns)
	}
	parts := doc.Compose(ComposeOptions{Rapid: true, Density: 2, Columns: lay.Columns})
	if len(parts) != 2 {
		t.Fatalf("expected 2 paragraphs, got %d", len(parts))
	}

	// Verify runs partition the exact paragraph text seamlessly
	for pi, p := range parts {
		var rebuilt strings.Builder
		pos := 0
		majorCount := 0
		for _, r := range p.Runs {
			if r.Start != pos {
				t.Fatalf("para %d run gap: expected start %d, got %d", pi, pos, r.Start)
			}
			rebuilt.WriteString(p.Text[r.Start:r.End])
			pos = r.End
			if r.Strength == 1.0 {
				majorCount++
			}
		}
		if rebuilt.String() != p.Text {
			t.Fatalf("para %d rebuilt mismatch", pi)
		}
		if majorCount == 0 {
			t.Fatalf("para %d expected at least one major emphasis run", pi)
		}
	}

	// Verify "128 GB" is protected as a keep unit
	foundUnit := false
	for _, k := range parts[1].Keeps {
		if parts[1].Text[k.Start:k.End] == "128 GB" && k.Kind == "unit" {
			foundUnit = true
		}
	}
	if !foundUnit {
		t.Fatalf("expected '128 GB' keep unit in paragraph 2, got %+v", parts[1].Keeps)
	}

	// Verify density monotonicity (higher density -> >= coverage)
	cov := func(density int) int {
		ps := doc.Compose(ComposeOptions{Rapid: true, Density: density, Columns: 32})
		n := 0
		for _, p := range ps {
			for _, r := range p.Runs {
				if r.Strength > 0 {
					n += len([]rune(p.Text[r.Start:r.End]))
				}
			}
		}
		return n
	}
	c0, c2, c4 := cov(0), cov(2), cov(4)
	if !(c0 <= c2 && c2 <= c4 && c4 > c0) {
		t.Fatalf("expected density coverage c0(%d) <= c2(%d) <= c4(%d) with c4 > c0", c0, c2, c4)
	}
}

func TestRapidOffProducesSinglePlainRun(t *testing.T) {
	doc := Prepare("测试关闭快速阅读模式时的输出。")
	parts := doc.Compose(ComposeOptions{Rapid: false, Density: 2, Columns: 32})
	if len(parts) != 1 || len(parts[0].Runs) != 1 || parts[0].Runs[0].Strength != 0 {
		t.Fatalf("unexpected runs when rapid=false: %+v", parts)
	}
}

func TestCore061MetadataTraditionalProtectedAndTerms(t *testing.T) {
	if CoreName != "Rhythmic Reading Core" || CoreVersion != "0.6.1" {
		t.Fatalf("unexpected core metadata: %q %q", CoreName, CoreVersion)
	}

	// Traditional Chinese text must remain Traditional in output while receiving accurate segmentation & keeps
	trad := "人工智慧與自然語言處理正在改變閱讀體驗，圖書館裡的讀者也能流暢瀏覽。"
	td := Prepare(trad)
	if td.ParagraphCount() != 1 {
		t.Fatalf("expected 1 paragraph, got %d", td.ParagraphCount())
	}
	p0, ok := td.ComposeParagraph(0, ComposeOptions{Rapid: true, Density: 2, Columns: 28})
	if !ok || p0.Text != trad {
		t.Fatalf("traditional text altered: got %q", p0.Text)
	}
	foundCompound := false
	for _, k := range p0.Keeps {
		if p0.Text[k.Start:k.End] == "圖書館" && k.Kind == "compound" {
			foundCompound = true
		}
	}
	if !foundCompound {
		t.Fatalf("expected Traditional Chinese compound '圖書館' in keeps, got %+v", p0.Keeps)
	}

	// ProtectedRanges + Terms test
	src := "今天讨论工作记忆与阅读理解。\nRead the field notes at 08:30 AM with [12] citation."
	citStart := strings.Index(src, "[12]")
	citEnd := citStart + len("[12]")
	doc := PrepareWithOptions(src, PrepareOptions{
		Terms:           []string{"field notes"},
		ProtectedRanges: []Interval{{Start: citStart, End: citEnd}},
	})
	if doc.ParagraphCount() != 2 {
		t.Fatalf("expected 2 paragraphs, got %d", doc.ParagraphCount())
	}
	p1, ok := doc.ComposeParagraph(1, ComposeOptions{Rapid: true, Density: 2, Columns: 32})
	if !ok {
		t.Fatalf("ComposeParagraph(1) failed")
	}
	foundTerm := false
	for _, k := range p1.Keeps {
		if p1.Text[k.Start:k.End] == "field notes" && k.Kind == "term" {
			foundTerm = true
		}
	}
	if !foundTerm {
		t.Fatalf("expected custom term 'field notes' in keeps, got %+v", p1.Keeps)
	}
	// Protected "[12]" must NEVER receive strength > 0
	localCitStart := strings.Index(p1.Text, "[12]")
	localCitEnd := localCitStart + len("[12]")
	for _, r := range p1.Runs {
		if r.Strength > 0 && r.Start < localCitEnd && r.End > localCitStart {
			t.Fatalf("protected range [12] was emphasized by run %+v", r)
		}
	}
}

func TestAllCapsProseVsAcronyms(t *testing.T) {
	mitUpper := `THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.`
	mitLower := strings.ToLower(mitUpper)

	upRuns := Prepare(mitUpper).Compose(ComposeOptions{Rapid: true, Density: 2, Columns: 38})[0].Runs
	loRuns := Prepare(mitLower).Compose(ComposeOptions{Rapid: true, Density: 2, Columns: 38})[0].Runs
	if len(upRuns) != len(loRuns) {
		t.Fatalf("ALL-CAPS MIT prose run count mismatch: upper=%d lower=%d", len(upRuns), len(loRuns))
	}
	for i := range upRuns {
		if upRuns[i] != loRuns[i] {
			t.Fatalf("ALL-CAPS MIT prose run[%d] mismatch: upper=%+v lower=%+v", i, upRuns[i], loRuns[i])
		}
	}

	// Short acronyms inside mixed-case or Chinese sentences must remain unemphasized
	for _, sample := range []string{
		"The HTTP API uses JSON over TCP.",
		"使用 HTTP 和 JSON 接口连接 API。",
		"The NASA NATO summit discussed UNESCO reports.",
	} {
		comp := Prepare(sample).Compose(ComposeOptions{Rapid: true, Density: 4, Columns: 38})[0]
		for _, acr := range []string{"HTTP", "API", "JSON", "TCP", "NASA", "NATO", "UNESCO"} {
			idx := strings.Index(comp.Text, acr)
			if idx < 0 {
				continue
			}
			for _, r := range comp.Runs {
				if r.Strength > 0 && r.Start < idx+len(acr) && r.End > idx {
					t.Fatalf("acronym %q in %q should stay unemphasized, got run %+v", acr, sample, r)
				}
			}
		}
	}
}
