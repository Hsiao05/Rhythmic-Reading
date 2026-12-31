//go:build darwin

package platform

import (
	"math"
	"unsafe"

	"github.com/egoist/mygo"
)

// SelectionGeometry describes the on-screen coordinates of the user's current selection
// and foreground window in device-independent pixels (DIPs).
type SelectionGeometry struct {
	SelRect    mygo.Rectangle
	HasSelRect bool
	SelSource  string // "ax", "uia", "drag", or ""

	FGWindow mygo.Rectangle
	HasFG    bool

	Caret    mygo.Point
	HasCaret bool

	Cursor mygo.Point
}

type cgPoint struct {
	X, Y float64
}

type cgSize struct {
	W, H float64
}

type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

// StartSelectionTracker is a no-op on macOS (Accessibility API provides direct bounds).
func StartSelectionTracker() func() {
	return func() {}
}

// CaptureSelectionGeometry captures the focused selection's screen bounds via macOS
// Accessibility (AXSelectedTextRange + AXBoundsForRange), falling back to cursor coordinates.
func CaptureSelectionGeometry() SelectionGeometry {
	geo := SelectionGeometry{
		Cursor: mygo.Screen.CursorScreenPoint(),
	}
	if err := initDarwinCapture(); err != nil || !axIsProcessTrusted() {
		return geo
	}

	focused := copyFocusedAXElement()
	if focused == 0 {
		return geo
	}
	defer cfRelease(focused)

	var selRange uintptr
	if axUIElementCopyAttributeValue(focused, cfAttrSelectedTextRange, &selRange) != kAXErrorSuccess || selRange == 0 {
		return geo
	}
	defer cfRelease(selRange)

	var boundsVal uintptr
	if axUIElementCopyParameterizedAttributeValue(focused, cfAttrBoundsForRange, selRange, &boundsVal) != kAXErrorSuccess || boundsVal == 0 {
		return geo
	}
	defer cfRelease(boundsVal)

	var r cgRect
	if axValueGetValue(boundsVal, kAXValueCGRectType, unsafe.Pointer(&r)) {
		if r.Size.W > 2 && r.Size.H > 2 && r.Size.W < 4000 && r.Size.H < 4000 {
			geo.SelRect = mygo.Rectangle{
				X:      int(math.Round(r.Origin.X)),
				Y:      int(math.Round(r.Origin.Y)),
				Width:  int(math.Round(r.Size.W)),
				Height: int(math.Round(r.Size.H)),
			}
			geo.HasSelRect = true
			geo.SelSource = "ax"
		}
	}
	return geo
}
