package lookup

import (
	"testing"

	"github.com/egoist/mygo"

	"rhythmic-reading/internal/doc"
	"rhythmic-reading/internal/platform"
	"rhythmic-reading/internal/prefs"
)

func TestComputeBoundsMatchesUIASelectionExactly(t *testing.T) {
	wa := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1032}
	fg := mygo.Rectangle{X: 120, Y: 40, Width: 1400, Height: 960}
	// Simulated Wikipedia / DeepSeek paragraph selected on screen at (480, 260, 620x150)
	sel := mygo.Rectangle{X: 480, Y: 260, Width: 620, Height: 150}
	d := doc.ParseMarkdown("在《中共中央关于制定国民经济和社会发展第十五个五年规划的建议》提出的“十五五”时期经济社会发展必须坚持的六个重大原则中，“坚持改革创新”被赋予了重要地位。\n\n其在发展全局中的具体定位是核心动力。", "")

	geo := platform.SelectionGeometry{
		SelRect:    sel,
		HasSelRect: true,
		SelSource:  "uia",
		FGWindow:   fg,
		HasFG:      true,
		Cursor:     mygo.Point{X: 900, Y: 400},
	}
	b := ComputeBounds(d, geo, wa, prefs.Default())

	// Popup MUST completely blanket the original UIA selected region!
	if b.X > sel.X || b.X+b.Width < sel.X+sel.Width {
		t.Fatalf("popup X range [%d, %d] does not blanket selection X [%d, %d]", b.X, b.X+b.Width, sel.X, sel.X+sel.Width)
	}
	if b.Y > sel.Y || b.Y+b.Height < sel.Y+sel.Height {
		t.Fatalf("popup Y range [%d, %d] does not blanket selection Y [%d, %d]", b.Y, b.Y+b.Height, sel.Y, sel.Y+sel.Height)
	}
	// Width should closely track selection width (not wildly bloated)
	if b.Width < sel.Width || b.Width > sel.Width+140 {
		t.Fatalf("popup width %d does not closely match selection width %d", b.Width, sel.Width)
	}
}

func TestComputeBoundsReverseMouseDragAndEdgeClamp(t *testing.T) {
	wa := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1032}
	// Near bottom-right edge of screen: must clamp cleanly inside WorkArea
	sel := mygo.Rectangle{X: 1520, Y: 880, Width: 320, Height: 90}
	d := doc.ParseMarkdown("这是一段靠屏幕右下角被反向拖拽选中的测试语料，验证弹窗是否完整落在屏幕工作区内。", "")

	geo := platform.SelectionGeometry{
		SelRect:    sel,
		HasSelRect: true,
		SelSource:  "drag",
		Cursor:     mygo.Point{X: 1520, Y: 880}, // reverse drag ended at top-left!
	}
	b := ComputeBounds(d, geo, wa, prefs.Default())

	if b.X < wa.X+screenMargin || b.X+b.Width > wa.X+wa.Width-screenMargin {
		t.Fatalf("popup X out of work area: %+v", b)
	}
	if b.Y < wa.Y+screenMargin || b.Y+b.Height > wa.Y+wa.Height-screenMargin {
		t.Fatalf("popup Y out of work area: %+v", b)
	}
}
