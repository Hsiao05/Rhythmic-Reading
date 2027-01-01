package engine

import (
	"reflect"
	"strings"
	"testing"
)

func TestAttentionAndPaging(t *testing.T) {
	text := "  \r\n报告显示，损失下降。\n\n阅读理解比阅读速度更重要。\r\n不要删除。\n最后一段。"
	opts := ComposeOptions{Rapid: true, Density: 2, Columns: 44}
	d := Prepare(text)
	p, ok := d.View(0, 3, opts)
	if !ok || !reflect.DeepEqual(p, d.Compose(opts)[:3]) {
		t.Fatal("view must match Compose")
	}
	q, ok := d.View(1, 4, opts)
	if !ok || &p[1].Runs[0] != &q[0].Runs[0] {
		t.Fatal("overlap did not reuse paragraph")
	}
	if _, ok := d.View(0, 5, opts); ok {
		t.Fatal("out of bounds")
	}
	major := func(row ComposedParagraph) string {
		var s strings.Builder
		for _, r := range row.Runs {
			if r.Strength == 1 {
				s.WriteString(row.Text[r.Start:r.End])
			}
		}
		return s.String()
	}
	if strings.ContainsAny(major(p[0]), "报显") || !strings.Contains(major(p[1]), "理速") || !strings.Contains(major(p[2]), "不要") {
		t.Fatal(major(p[0]), major(p[1]), major(p[2]))
	}
	a, z := strings.Index(text, "阅读理解"), strings.Index(text, "删除")+len("删除")
	var rows []ComposedParagraph
	for pg := range Pages(text, PrepareOptions{ProtectedRanges: []Interval{{a, z}}}, 2) {
		if pg.ParagraphCount() != 2 {
			t.Fatal("incorrect page size")
		}
		rows = append(rows, pg.Compose(opts)...)
	}
	if len(rows) != 4 || major(rows[1]) != "" || major(rows[2]) != "" {
		t.Fatal("page protection lost")
	}
	for _, r := range rows {
		if r.Text != text[r.Offset:r.Offset+len(r.Text)] {
			t.Fatal("offset drift")
		}
	}
	for _, s := range []string{"并不是这样。", "不得不重新申请。", "运行时不允许中断。", "不要覆盖原文件。", "只有一次机会。", "不是成本，而是时间。", "至少等待三分钟。", "必须提交订单。"} {
		d := Prepare(s)
		for i := range 5 {
			opts.Density = i
			if !strings.ContainsAny(major(d.Compose(opts)[0]), "不只至必") {
				t.Fatal(i, s)
			}
		}
	}
}
