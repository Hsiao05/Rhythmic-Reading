//go:build windows

package platform

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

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

var (
	ole32                      = windows.NewLazySystemDLL("ole32.dll")
	oleaut32                   = windows.NewLazySystemDLL("oleaut32.dll")
	shcore                     = windows.NewLazySystemDLL("shcore.dll")
	procCoInitializeEx         = ole32.NewProc("CoInitializeEx")
	procCoUninitialize         = ole32.NewProc("CoUninitialize")
	procCoCreateInstance       = ole32.NewProc("CoCreateInstance")
	procSafeArrayGetLBound     = oleaut32.NewProc("SafeArrayGetLBound")
	procSafeArrayGetUBound     = oleaut32.NewProc("SafeArrayGetUBound")
	procSafeArrayAccessData    = oleaut32.NewProc("SafeArrayAccessData")
	procSafeArrayUnaccessData  = oleaut32.NewProc("SafeArrayUnaccessData")
	procSafeArrayDestroy       = oleaut32.NewProc("SafeArrayDestroy")
	procGetDpiForMonitor       = shcore.NewProc("GetDpiForMonitor")
	procMonitorFromPoint       = user32.NewProc("MonitorFromPoint")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procGetForegroundWindow    = user32.NewProc("GetForegroundWindow")
	procGetWindowRect          = user32.NewProc("GetWindowRect")
	procGetWindowThreadProcess = user32.NewProc("GetWindowThreadProcessId")
	procGetGUIThreadInfo       = user32.NewProc("GetGUIThreadInfo")
	procClientToScreen         = user32.NewProc("ClientToScreen")
	procGetDpiForWindow        = user32.NewProc("GetDpiForWindow")
	procSetWindowsHookExW      = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx    = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx         = user32.NewProc("CallNextHookEx")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procPostThreadMessageW     = user32.NewProc("PostThreadMessageW")
	procGetCurrentThreadId     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentThreadId")
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winPoint struct {
	X, Y int32
}

type guiThreadInfo struct {
	cbSize        uint32
	flags         uint32
	hwndActive    uintptr
	hwndFocus     uintptr
	hwndCapture   uintptr
	hwndMenuOwner uintptr
	hwndMoveSize  uintptr
	hwndCaret     uintptr
	rcCaret       winRect
}

type msllHookStruct struct {
	pt          winPoint
	mouseData   uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      winPoint
}

// --- Lightweight passive mouse-drag tracker (Tier 2 fallback) ---

var (
	dragMu      sync.Mutex
	dragDownPt  winPoint
	dragDownAt  time.Time
	dragActive  bool
	lastDragMin winPoint
	lastDragMax winPoint
	lastDragAt  time.Time
	lastDragOK  bool

	hookOnce     sync.Once
	hookThreadID uint32
)

const (
	whMouseLL      = 14
	wmLButtonDown  = 0x0201
	wmLButtonUp    = 0x0202
	wmQuit         = 0x0012
	monitorNearest = 2
	mdtEffective   = 0
)

func mouseLLProc(nCode int32, wParam uintptr, lParam uintptr) uintptr {
	if nCode >= 0 && lParam != 0 {
		info := (*msllHookStruct)(unsafe.Add(nil, lParam))
		switch wParam {
		case wmLButtonDown:
			dragMu.Lock()
			dragDownPt = info.pt
			dragDownAt = time.Now()
			dragActive = true
			dragMu.Unlock()
		case wmLButtonUp:
			dragMu.Lock()
			if dragActive && time.Since(dragDownAt) < 12*time.Second {
				dx := info.pt.X - dragDownPt.X
				dy := info.pt.Y - dragDownPt.Y
				if dx < 0 {
					dx = -dx
				}
				if dy < 0 {
					dy = -dy
				}
				// Record meaningful drag gestures (>10 physical pixels)
				if dx >= 10 || dy >= 10 {
					minX, maxX := dragDownPt.X, info.pt.X
					if minX > maxX {
						minX, maxX = maxX, minX
					}
					minY, maxY := dragDownPt.Y, info.pt.Y
					if minY > maxY {
						minY, maxY = maxY, minY
					}
					lastDragMin = winPoint{X: minX, Y: minY}
					lastDragMax = winPoint{X: maxX, Y: maxY}
					lastDragAt = time.Now()
					lastDragOK = true
				}
			}
			dragActive = false
			dragMu.Unlock()
		}
	}
	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

// StartSelectionTracker starts a passive low-level mouse hook so drag-selection bounds
// are known even in applications that do not expose Windows UI Automation TextPattern.
func StartSelectionTracker() func() {
	hookOnce.Do(func() {
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			tid, _, _ := procGetCurrentThreadId.Call()
			hookThreadID = uint32(tid)
			cb := syscall.NewCallback(mouseLLProc)
			h, _, _ := procSetWindowsHookExW.Call(whMouseLL, cb, 0, 0)
			if h == 0 {
				return
			}
			defer procUnhookWindowsHookEx.Call(h)
			var msg winMsg
			for {
				r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
				if int32(r) <= 0 {
					break
				}
			}
		}()
	})
	return func() {
		if hookThreadID != 0 {
			_, _, _ = procPostThreadMessageW.Call(uintptr(hookThreadID), wmQuit, 0, 0)
		}
	}
}

func packWinPoint(x, y int32) uintptr {
	return uintptr(uint32(x)) | (uintptr(uint32(y)) << 32)
}

func dpiScaleAtPoint(physX, physY int32, fallbackHwnd uintptr) float64 {
	if hMon, _, _ := procMonitorFromPoint.Call(packWinPoint(physX, physY), monitorNearest); hMon != 0 && procGetDpiForMonitor.Find() == nil {
		var dpiX, dpiY uint32
		r, _, _ := procGetDpiForMonitor.Call(hMon, mdtEffective, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
		if r == 0 && dpiX >= 96 {
			return float64(dpiX) / 96.0
		}
	}
	if fallbackHwnd != 0 && procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(fallbackHwnd); dpi >= 96 {
			return float64(dpi) / 96.0
		}
	}
	return 1.0
}

// --- Tier 1: Pure-Go Windows UI Automation COM TextPattern::GetSelection ---

var (
	clsidCUIAutomation = windows.GUID{
		Data1: 0xff48dba4,
		Data2: 0x60ef,
		Data3: 0x4201,
		Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e},
	}
	iidIUIAutomation = windows.GUID{
		Data1: 0x30cbe57d,
		Data2: 0xd9d0,
		Data3: 0x452a,
		Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee},
	}
)

const (
	clsctxInprocServer = 0x1
	coinitMultiThread  = 0x0
	uiaTextPatternID   = 10014
	uiaTextPattern2ID  = 10024
)

func comVtbl(obj unsafe.Pointer, idx uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	return *(*uintptr)(unsafe.Add(vtbl, idx*unsafe.Sizeof(uintptr(0))))
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		_, _, _ = syscall.SyscallN(comVtbl(obj, 2), uintptr(obj))
	}
}

func extractRectsFromUIAElement(elem unsafe.Pointer) (left, top, right, bottom float64, ok bool) {
	if elem == nil {
		return 0, 0, 0, 0, false
	}
	// IUIAutomationElement::GetCurrentPattern (vtable slot 16)
	var pattern unsafe.Pointer
	hr, _, _ := syscall.SyscallN(comVtbl(elem, 16), uintptr(elem), uiaTextPatternID, uintptr(unsafe.Pointer(&pattern)))
	if hr != 0 || pattern == nil {
		hr, _, _ = syscall.SyscallN(comVtbl(elem, 16), uintptr(elem), uiaTextPattern2ID, uintptr(unsafe.Pointer(&pattern)))
	}
	if hr != 0 || pattern == nil {
		return 0, 0, 0, 0, false
	}
	defer comRelease(pattern)

	// IUIAutomationTextPattern::GetSelection (vtable slot 5)
	var rangeArr unsafe.Pointer
	hr, _, _ = syscall.SyscallN(comVtbl(pattern, 5), uintptr(pattern), uintptr(unsafe.Pointer(&rangeArr)))
	if hr != 0 || rangeArr == nil {
		return 0, 0, 0, 0, false
	}
	defer comRelease(rangeArr)

	// IUIAutomationTextRangeArray::get_Length (vtable slot 3)
	var count int32
	hr, _, _ = syscall.SyscallN(comVtbl(rangeArr, 3), uintptr(rangeArr), uintptr(unsafe.Pointer(&count)))
	if hr != 0 || count <= 0 {
		return 0, 0, 0, 0, false
	}

	minL, minT := 1e18, 1e18
	maxR, maxB := -1e18, -1e18
	found := false

	maxRanges := int(count)
	if maxRanges > 8 {
		maxRanges = 8
	}
	for i := 0; i < maxRanges; i++ {
		// IUIAutomationTextRangeArray::GetElement (vtable slot 4)
		var textRange unsafe.Pointer
		hr, _, _ = syscall.SyscallN(comVtbl(rangeArr, 4), uintptr(rangeArr), uintptr(i), uintptr(unsafe.Pointer(&textRange)))
		if hr != 0 || textRange == nil {
			continue
		}

		// IUIAutomationTextRange::GetBoundingRectangles (vtable slot 10)
		var sa unsafe.Pointer
		hr, _, _ = syscall.SyscallN(comVtbl(textRange, 10), uintptr(textRange), uintptr(unsafe.Pointer(&sa)))
		comRelease(textRange)
		if hr != 0 || sa == nil {
			continue
		}

		var lb, ub int32
		r1, _, _ := procSafeArrayGetLBound.Call(uintptr(sa), 1, uintptr(unsafe.Pointer(&lb)))
		r2, _, _ := procSafeArrayGetUBound.Call(uintptr(sa), 1, uintptr(unsafe.Pointer(&ub)))
		nFloats := int(ub - lb + 1)
		if r1 == 0 && r2 == 0 && nFloats >= 4 && nFloats%4 == 0 {
			var dataPtr unsafe.Pointer
			if r3, _, _ := procSafeArrayAccessData.Call(uintptr(sa), uintptr(unsafe.Pointer(&dataPtr))); r3 == 0 && dataPtr != nil {
				vals := unsafe.Slice((*float64)(dataPtr), nFloats)
				for k := 0; k+3 < nFloats; k += 4 {
					x, y, w, h := vals[k], vals[k+1], vals[k+2], vals[k+3]
					if w <= 0 || h <= 0 {
						continue
					}
					if x < minL {
						minL = x
					}
					if y < minT {
						minT = y
					}
					if x+w > maxR {
						maxR = x + w
					}
					if y+h > maxB {
						maxB = y + h
					}
					found = true
				}
				_, _, _ = procSafeArrayUnaccessData.Call(uintptr(sa))
			}
		}
		_, _, _ = procSafeArrayDestroy.Call(uintptr(sa))
	}

	if found && maxR > minL && maxB > minT {
		return minL, minT, maxR, maxB, true
	}
	return 0, 0, 0, 0, false
}

// queryUIASelectionRect queries the focused Windows control (and falls back to the
// element directly under the mouse cursor) for the exact physical pixel bounding
// rectangle of the active text selection via UI Automation TextPattern.
func queryUIASelectionRect(cursorPhys winPoint, hasCursorPhys bool) (left, top, right, bottom float64, ok bool) {
	type res struct {
		l, t, r, b float64
		ok         bool
	}
	ch := make(chan res, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hr, _, _ := procCoInitializeEx.Call(0, coinitMultiThread)
		coInited := hr == 0 || hr == 1 // S_OK or S_FALSE
		if coInited {
			defer procCoUninitialize.Call()
		}

		var uia unsafe.Pointer
		hr, _, _ = procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&clsidCUIAutomation)),
			0,
			clsctxInprocServer,
			uintptr(unsafe.Pointer(&iidIUIAutomation)),
			uintptr(unsafe.Pointer(&uia)),
		)
		if hr != 0 || uia == nil {
			ch <- res{}
			return
		}
		defer comRelease(uia)

		// 1. Try focused element (IUIAutomation::GetFocusedElement, vtable slot 8)
		var elem unsafe.Pointer
		hr, _, _ = syscall.SyscallN(comVtbl(uia, 8), uintptr(uia), uintptr(unsafe.Pointer(&elem)))
		if hr == 0 && elem != nil {
			l, t, r, b, ok := extractRectsFromUIAElement(elem)
			comRelease(elem)
			if ok {
				ch <- res{l: l, t: t, r: r, b: b, ok: true}
				return
			}
		}

		// 2. Fallback: element directly under mouse cursor (ElementFromPoint, vtable slot 7)
		if hasCursorPhys {
			var ptElem unsafe.Pointer
			hr, _, _ = syscall.SyscallN(comVtbl(uia, 7), uintptr(uia), packWinPoint(cursorPhys.X, cursorPhys.Y), uintptr(unsafe.Pointer(&ptElem)))
			if hr == 0 && ptElem != nil {
				l, t, r, b, ok := extractRectsFromUIAElement(ptElem)
				comRelease(ptElem)
				if ok {
					ch <- res{l: l, t: t, r: r, b: b, ok: true}
					return
				}
			}
		}

		ch <- res{}
	}()

	select {
	case out := <-ch:
		return out.l, out.t, out.r, out.b, out.ok
	case <-time.After(115 * time.Millisecond):
		return 0, 0, 0, 0, false
	}
}

// CaptureSelectionGeometry snapshots the active selection bounding box (via UI Automation
// first, then recent mouse drag, plus foreground window & caret) in DIPs.
// Call this BEFORE hiding/stealing focus or running SendInput.
func CaptureSelectionGeometry() SelectionGeometry {
	geo := SelectionGeometry{
		Cursor: mygo.Screen.CursorScreenPoint(),
	}

	var curPhys winPoint
	hasCurPhys := false
	if r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&curPhys))); r != 0 {
		hasCurPhys = true
	}

	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd != 0 {
		var wr winRect
		if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr))); r != 0 {
			scale := dpiScaleAtPoint((wr.Left+wr.Right)/2, (wr.Top+wr.Bottom)/2, hwnd)
			geo.FGWindow = mygo.Rectangle{
				X:      int(float64(wr.Left) / scale),
				Y:      int(float64(wr.Top) / scale),
				Width:  int(float64(wr.Right-wr.Left) / scale),
				Height: int(float64(wr.Bottom-wr.Top) / scale),
			}
			if geo.FGWindow.Width > 80 && geo.FGWindow.Height > 80 {
				geo.HasFG = true
			}
		}

		tid, _, _ := procGetWindowThreadProcess.Call(hwnd, 0)
		if tid != 0 {
			var info guiThreadInfo
			info.cbSize = uint32(unsafe.Sizeof(info))
			if r, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&info))); r != 0 && info.hwndCaret != 0 {
				pt := winPoint{X: info.rcCaret.Left, Y: info.rcCaret.Top}
				if cr, _, _ := procClientToScreen.Call(info.hwndCaret, uintptr(unsafe.Pointer(&pt))); cr != 0 {
					cScale := dpiScaleAtPoint(pt.X, pt.Y, hwnd)
					geo.Caret = mygo.Point{
						X: int(float64(pt.X) / cScale),
						Y: int(float64(pt.Y) / cScale),
					}
					geo.HasCaret = true
				}
			}
		}
	}

	// Tier 1: Exact text selection bounding rectangle from Windows UI Automation
	if l, t, r, b, ok := queryUIASelectionRect(curPhys, hasCurPhys); ok {
		midX := int32((l + r) / 2)
		midY := int32((t + b) / 2)
		scale := dpiScaleAtPoint(midX, midY, hwnd)
		rect := mygo.Rectangle{
			X:      int(l / scale),
			Y:      int(t / scale),
			Width:  int((r - l) / scale),
			Height: int((b - t) / scale),
		}
		if rect.Width >= 8 && rect.Height >= 8 {
			geo.SelRect = rect
			geo.HasSelRect = true
			geo.SelSource = "uia"
			return geo
		}
	}

	// Tier 2: Recent mouse drag gesture recorded by passive WH_MOUSE_LL hook
	dragMu.Lock()
	okDrag := lastDragOK && time.Since(lastDragAt) <= 15*time.Second
	dMin, dMax := lastDragMin, lastDragMax
	dragMu.Unlock()

	if okDrag {
		midX := (dMin.X + dMax.X) / 2
		midY := (dMin.Y + dMax.Y) / 2
		scale := dpiScaleAtPoint(midX, midY, hwnd)
		rect := mygo.Rectangle{
			X:      int(float64(dMin.X) / scale),
			Y:      int(float64(dMin.Y) / scale),
			Width:  int(float64(dMax.X-dMin.X) / scale),
			Height: int(float64(dMax.Y-dMin.Y) / scale),
		}
		// Ensure drag is reasonably near the foreground window (if known)
		insideFG := !geo.HasFG || (rect.X+rect.Width >= geo.FGWindow.X-40 && rect.X <= geo.FGWindow.X+geo.FGWindow.Width+40 &&
			rect.Y+rect.Height >= geo.FGWindow.Y-40 && rect.Y <= geo.FGWindow.Y+geo.FGWindow.Height+40)
		if insideFG && (rect.Width >= 10 || rect.Height >= 10) {
			if rect.Height < 22 {
				rect.Y -= 6
				rect.Height = 24
			}
			geo.SelRect = rect
			geo.HasSelRect = true
			geo.SelSource = "drag"
		}
	}

	return geo
}
