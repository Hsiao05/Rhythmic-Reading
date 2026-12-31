// Package lookup computes precision size and screen placement for the macOS-style
// Lookup popup so it cleanly blankets the original selected text region without
// requiring manual dragging or excessive resizing.
package lookup

import (
	"math"
	"strings"

	"github.com/egoist/mygo"

	"rhythmic-reading/internal/doc"
	"rhythmic-reading/internal/engine"
	"rhythmic-reading/internal/platform"
	"rhythmic-reading/internal/prefs"
)

const (
	// Chrome geometry matching readerui/view.go in LookupMode
	chromePadTop    = 52 // top bar ("在 Rhythmic Reading 中打开" + drag handle)
	chromePadBottom = 34 // bottom breathing room + corner resize grip
	chromePadLeft   = 28 // left margin inside scroll viewport
	chromePadRight  = 28 // right margin inside scroll viewport
	minPopupW       = 390
	minPopupH       = 196
	screenMargin    = 14
)

// AnchorPoint returns the best reference screen point to pick the target monitor.
func AnchorPoint(geo platform.SelectionGeometry) mygo.Point {
	if geo.HasSelRect {
		return mygo.Point{
			X: geo.SelRect.X + geo.SelRect.Width/2,
			Y: geo.SelRect.Y + geo.SelRect.Height/2,
		}
	}
	if geo.HasCaret {
		return geo.Caret
	}
	return geo.Cursor
}

// ComputeBounds computes the ideal Lookup popup rectangle in DIPs for doc d given
// the captured SelectionGeometry, target monitor WorkArea, and user Preferences.
func ComputeBounds(d *doc.Document, geo platform.SelectionGeometry, wa mygo.Rectangle, p prefs.Preferences) mygo.Rectangle {
	maxW := min(840, int(float64(wa.Width)*0.72))
	if maxW < minPopupW {
		maxW = minPopupW
	}
	maxH := min(740, int(float64(wa.Height)*0.84))
	if maxH < minPopupH {
		maxH = minPopupH
	}

	// Measure intrinsic document shape (longest visual line, total em-units, rich blocks)
	maxLineEm := 0.0
	hasWideBlock := false
	for _, b := range d.Blocks {
		if b.Kind == doc.BlockTable || b.Kind == doc.BlockCode || b.Kind == doc.BlockMath {
			hasWideBlock = true
		}
		if b.Kind == doc.BlockTable {
			rowEm := float64(len(b.Headers)) * 6.5
			if rowEm > maxLineEm {
				maxLineEm = rowEm
			}
			continue
		}
		for _, ln := range strings.Split(b.Text, "\n") {
			u := lineEmUnits(ln)
			if u > maxLineEm {
				maxLineEm = u
			}
		}
	}

	// Compute natural content-preferred width (matching Core 0.6.1 column rhythm)
	baseSize := 19.0 + float64(p.FontZoom)
	if baseSize < 16 {
		baseSize = 16
	}
	if baseSize > 30 {
		baseSize = 30
	}
	targetCols := maxLineEm
	if targetCols < 17 {
		targetCols = 17
	}
	if targetCols > 34 {
		targetCols = 34
	}
	if hasWideBlock && targetCols < 29 {
		targetCols = 29
	}
	naturalW := int(math.Ceil(targetCols*baseSize*1.03)) + chromePadLeft + chromePadRight + 16
	if geo.HasFG && geo.FGWindow.Width > 420 {
		fgCap := int(float64(geo.FGWindow.Width) * 0.86)
		if fgCap >= minPopupW && fgCap < maxW {
			maxW = fgCap
		}
	}

	// 1. Choose popup WIDTH closely matched to the original selected text column
	w := naturalW
	if geo.HasSelRect {
		switch geo.SelSource {
		case "uia":
			// UIA gives the exact pixel bounding box of the selected text lines!
			// Match the selected text column width (+ subtle card padding) so lines wrap
			// at almost the same visual cadence and the card cleanly blankets the source text.
			selMatchW := geo.SelRect.Width + chromePadLeft + chromePadRight + 16
			if maxLineEm <= 20 && selMatchW < naturalW {
				// Very short single-line selection: stay compact around the selection
				w = max(selMatchW, minPopupW)
			} else {
				// Normal paragraph / multi-line selection: match UIA width closely
				w = selMatchW
				// If source text used a very tiny font (narrower than readable min), gently widen
				if w < minPopupW {
					w = minPopupW
				}
			}
		case "drag":
			// Mouse drag may start/end mid-line on multi-line selections, so ensure we
			// at least cover the dragged span AND give comfortable reading width.
			dragMatchW := geo.SelRect.Width + chromePadLeft + chromePadRight + 24
			if geo.SelRect.Height >= 34 {
				// Multi-line drag: take the larger of drag span and natural column width
				w = max(dragMatchW, naturalW)
			} else {
				// Single-line drag: fit closely to dragged width or natural width
				w = max(dragMatchW, min(naturalW, 540))
			}
		}
	}
	w = clampInt(w, minPopupW, maxW)

	// 2. Estimate EXACT rendered content height at width w using Core 0.6.1 layout metrics
	estH := estimateRenderedHeight(d, w, p)
	h := estH
	if geo.HasSelRect {
		// Ensure popup height blankets at least the full vertical span of the selected text
		coverH := geo.SelRect.Height + chromePadTop + chromePadBottom + 8
		if coverH > h {
			h = coverH
		}
	}
	h = clampInt(h, minPopupH, maxH)

	// 3. Position popup directly over the selected text region
	var x, y int
	if geo.HasSelRect {
		sel := geo.SelRect
		if geo.SelSource == "uia" {
			// Pixel-accurate alignment: align Rhythmic Reading's first text baseline
			// right over the original selection's top-left corner!
			if w <= sel.Width+chromePadLeft+chromePadRight+40 {
				x = sel.X - chromePadLeft - 4
			} else {
				// Popup is wider than a narrow selection: center horizontally over selection
				x = sel.X + sel.Width/2 - w/2
			}
			y = sel.Y - chromePadTop + 4
		} else {
			// Drag-box alignment: center horizontally over the drag box while ensuring
			// the entire drag span [sel.X, sel.X+sel.Width] stays inside the popup.
			x = sel.X + sel.Width/2 - w/2
			if x > sel.X-16 {
				x = sel.X - 16
			}
			if x+w < sel.X+sel.Width+16 {
				x = sel.X + sel.Width + 16 - w
			}
			y = sel.Y - chromePadTop + 4
		}
		// Ensure the entire vertical selection is blanketed whenever it fits
		if sel.Y+sel.Height+chromePadBottom > y+h && h >= sel.Height+chromePadTop+chromePadBottom {
			y = sel.Y + sel.Height + chromePadBottom - h
		}
	} else {
		// Tier 3 fallback (keyboard selection without UIA): anchor near caret or cursor
		anchor := geo.Cursor
		if geo.HasCaret && geo.Caret.X > wa.X && geo.Caret.Y > wa.Y {
			dx := geo.Caret.X - geo.Cursor.X
			dy := geo.Caret.Y - geo.Cursor.Y
			if dx*dx+dy*dy > 260*260 {
				anchor = geo.Caret
			}
		}
		x = anchor.X - w/2
		y = anchor.Y - int(float64(h)*0.45)
	}

	// Gently bias horizontally inside the foreground window's reading area when possible
	if geo.HasFG && geo.FGWindow.Width >= w+20 {
		if x < geo.FGWindow.X+10 {
			x = geo.FGWindow.X + 10
		}
		if x+w > geo.FGWindow.X+geo.FGWindow.Width-10 {
			x = geo.FGWindow.X + geo.FGWindow.Width - w - 10
		}
	}

	// Strict monitor WorkArea clamping (never off-screen)
	x = clampInt(x, wa.X+screenMargin, wa.X+wa.Width-w-screenMargin)
	y = clampInt(y, wa.Y+screenMargin, wa.Y+wa.Height-h-screenMargin)

	return mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
}

func estimateRenderedHeight(d *doc.Document, popupW int, p prefs.Preferences) int {
	lay := engine.Layout(float64(popupW-12), float64(p.FontZoom), p.Measure)
	fontSize := lay.Size
	linePx := fontSize * lay.Leading
	paraGap := fontSize * lay.Paragraph * 0.88

	usableW := math.Min(lay.Column, float64(popupW-chromePadLeft-chromePadRight))
	if usableW < 220 {
		usableW = 220
	}
	emPerLine := usableW / (fontSize * (1.0 + lay.Tracking))
	if emPerLine < 10 {
		emPerLine = 10
	}

	totalPx := float64(chromePadTop + chromePadBottom)
	for idx, b := range d.Blocks {
		if idx > 0 {
			totalPx += paraGap
		}
		switch b.Kind {
		case doc.BlockRule:
			totalPx += 14
		case doc.BlockTable:
			rows := min(len(b.Rows)+1, 12)
			totalPx += float64(rows)*34 + 12
		case doc.BlockCode:
			lines := strings.Count(b.Text, "\n") + 1
			totalPx += float64(lines)*(fontSize*0.86*1.55) + 28
		case doc.BlockMath:
			lines := strings.Count(b.Text, "\n") + 1
			totalPx += float64(lines)*(fontSize*1.12*1.5) + 26
		case doc.BlockHeading:
			scale := 1.25
			if b.Level == 1 {
				scale = 1.48
			} else if b.Level == 2 {
				scale = 1.32
			}
			em := lineEmUnits(b.Text)
			lines := math.Max(1, math.Ceil(em/(emPerLine/scale)))
			totalPx += lines*(fontSize*scale*1.38) + 8
		default:
			avail := emPerLine
			if b.Kind == doc.BlockListItem {
				avail = math.Max(8, emPerLine-1.8)
			} else if b.Kind == doc.BlockQuote {
				avail = math.Max(8, emPerLine-2.0)
			}
			for _, ln := range strings.Split(b.Text, "\n") {
				em := lineEmUnits(ln)
				lines := 1.0
				if em > 0 {
					lines = math.Ceil(em / avail)
				}
				totalPx += lines * linePx
			}
		}
	}
	return int(math.Ceil(totalPx))
}

func lineEmUnits(s string) float64 {
	var u float64
	for _, r := range s {
		switch {
		case r >= 0x2E80:
			u += 1.0
		case r >= 'A' && r <= 'Z':
			u += 0.68
		case r == ' ':
			u += 0.34
		default:
			u += 0.56
		}
	}
	return u
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
