//go:build !windows && !darwin

package platform

import "github.com/egoist/mygo"

// SelectionGeometry describes the on-screen coordinates of the user's current selection
// and foreground window in device-independent pixels (DIPs).
type SelectionGeometry struct {
	SelRect    mygo.Rectangle
	HasSelRect bool
	SelSource  string // "uia", "drag", or ""

	FGWindow mygo.Rectangle
	HasFG    bool

	Caret    mygo.Point
	HasCaret bool

	Cursor mygo.Point
}

// StartSelectionTracker is a no-op on non-Windows platforms.
func StartSelectionTracker() func() {
	return func() {}
}

// CaptureSelectionGeometry captures cursor context on non-Windows platforms.
func CaptureSelectionGeometry() SelectionGeometry {
	return SelectionGeometry{
		Cursor: mygo.Screen.CursorScreenPoint(),
	}
}
