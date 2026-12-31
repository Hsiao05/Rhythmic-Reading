//go:build darwin

package platform

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

const (
	appServicesFrameworkPath = "/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices"
	coreFoundationPath       = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	coreGraphicsPath         = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	appKitPath               = "/System/Library/Frameworks/AppKit.framework/AppKit"
	libObjCPath              = "/usr/lib/libobjc.A.dylib"

	kCFStringEncodingUTF8 = 0x08000100

	kAXErrorSuccess    = 0
	kAXValueCGRectType = 3

	kCGEventSourceStatePrivate              = -1
	kCGEventSourceStateCombinedSessionState = 0
	kCGSessionEventTap                      = 1

	kCGEventFlagMaskShift     = 0x00020000
	kCGEventFlagMaskControl   = 0x00040000
	kCGEventFlagMaskAlternate = 0x00080000
	kCGEventFlagMaskCommand   = 0x00100000
	kCGModifierMaskAll        = kCGEventFlagMaskShift | kCGEventFlagMaskControl | kCGEventFlagMaskAlternate | kCGEventFlagMaskCommand

	kVK_ANSI_C = 0x08
)

var (
	darwinInitOnce       sync.Once
	darwinInitErr        error
	darwinAXPromptOnce   sync.Once
	darwinCaptureMu      sync.Mutex

	axIsProcessTrusted                         func() bool
	axIsProcessTrustedWithOptions              func(options objc.ID) bool
	axUIElementCreateSystemWide                func() uintptr
	axUIElementCopyAttributeValue              func(element uintptr, attribute uintptr, value *uintptr) int32
	axUIElementCopyParameterizedAttributeValue func(element uintptr, attribute uintptr, parameter uintptr, result *uintptr) int32
	axValueGetValue                            func(value uintptr, typ int32, out unsafe.Pointer) bool

	cfRelease                         func(cf uintptr)
	cfGetTypeID                       func(cf uintptr) uintptr
	cfStringGetTypeID                 func() uintptr
	cfStringCreateWithBytes           func(alloc uintptr, data *byte, numBytes int, encoding uint32, isExternal bool) uintptr
	cfStringGetLength                 func(str uintptr) int
	cfStringGetMaximumSizeForEncoding func(length int, encoding uint32) int
	cfStringGetCString                func(str uintptr, buf *byte, bufSize int, encoding uint32) bool

	cgEventSourceFlagsState    func(stateID int32) uint64
	cgEventSourceCreate        func(stateID int32) uintptr
	cgEventCreateKeyboardEvent func(source uintptr, virtualKey uint16, keyDown bool) uintptr
	cgEventSetFlags            func(event uintptr, flags uint64)
	cgEventPost                func(tap uint32, event uintptr)

	objcPoolPush uintptr
	objcPoolPop  uintptr

	selGeneralPasteboard objc.SEL
	selChangeCount       objc.SEL
	selAlloc             objc.SEL
	selInitWithBytes     objc.SEL
	selAutorelease       objc.SEL
	selString            objc.SEL
	selNumberWithBool    objc.SEL
	selDictWithObjForKey objc.SEL

	cfAttrFocusedUIElement  uintptr
	cfAttrFocusedApp        uintptr
	cfAttrSelectedText      uintptr
	cfAttrSelectedTextRange uintptr
	cfAttrBoundsForRange    uintptr
)

func initDarwinCapture() error {
	darwinInitOnce.Do(func() {
		libs := map[string]uintptr{}
		for _, p := range []string{appServicesFrameworkPath, coreFoundationPath, coreGraphicsPath, appKitPath, libObjCPath} {
			h, err := purego.Dlopen(p, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
			if err != nil {
				darwinInitErr = fmt.Errorf("dlopen %s: %w", p, err)
				return
			}
			libs[p] = h
		}

		syms := []struct {
			fn   any
			lib  string
			name string
		}{
			{&axIsProcessTrusted, appServicesFrameworkPath, "AXIsProcessTrusted"},
			{&axIsProcessTrustedWithOptions, appServicesFrameworkPath, "AXIsProcessTrustedWithOptions"},
			{&axUIElementCreateSystemWide, appServicesFrameworkPath, "AXUIElementCreateSystemWide"},
			{&axUIElementCopyAttributeValue, appServicesFrameworkPath, "AXUIElementCopyAttributeValue"},
			{&axUIElementCopyParameterizedAttributeValue, appServicesFrameworkPath, "AXUIElementCopyParameterizedAttributeValue"},
			{&axValueGetValue, appServicesFrameworkPath, "AXValueGetValue"},

			{&cfRelease, coreFoundationPath, "CFRelease"},
			{&cfGetTypeID, coreFoundationPath, "CFGetTypeID"},
			{&cfStringGetTypeID, coreFoundationPath, "CFStringGetTypeID"},
			{&cfStringCreateWithBytes, coreFoundationPath, "CFStringCreateWithBytes"},
			{&cfStringGetLength, coreFoundationPath, "CFStringGetLength"},
			{&cfStringGetMaximumSizeForEncoding, coreFoundationPath, "CFStringGetMaximumSizeForEncoding"},
			{&cfStringGetCString, coreFoundationPath, "CFStringGetCString"},

			{&cgEventSourceFlagsState, coreGraphicsPath, "CGEventSourceFlagsState"},
			{&cgEventSourceCreate, coreGraphicsPath, "CGEventSourceCreate"},
			{&cgEventCreateKeyboardEvent, coreGraphicsPath, "CGEventCreateKeyboardEvent"},
			{&cgEventSetFlags, coreGraphicsPath, "CGEventSetFlags"},
			{&cgEventPost, coreGraphicsPath, "CGEventPost"},
		}
		for _, s := range syms {
			ptr, err := purego.Dlsym(libs[s.lib], s.name)
			if err != nil {
				darwinInitErr = fmt.Errorf("dlsym %s: %w", s.name, err)
				return
			}
			purego.RegisterFunc(s.fn, ptr)
		}

		objcPoolPush, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPush")
		objcPoolPop, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPop")

		selGeneralPasteboard = objc.RegisterName("generalPasteboard")
		selChangeCount = objc.RegisterName("changeCount")
		selAlloc = objc.RegisterName("alloc")
		selInitWithBytes = objc.RegisterName("initWithBytes:length:encoding:")
		selAutorelease = objc.RegisterName("autorelease")
		selString = objc.RegisterName("string")
		selNumberWithBool = objc.RegisterName("numberWithBool:")
		selDictWithObjForKey = objc.RegisterName("dictionaryWithObject:forKey:")

		cfAttrFocusedUIElement = cfStringFromGo("AXFocusedUIElement")
		cfAttrFocusedApp = cfStringFromGo("AXFocusedApplication")
		cfAttrSelectedText = cfStringFromGo("AXSelectedText")
		cfAttrSelectedTextRange = cfStringFromGo("AXSelectedTextRange")
		cfAttrBoundsForRange = cfStringFromGo("AXBoundsForRange")
	})
	return darwinInitErr
}

func withDarwinPool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if objcPoolPush != 0 && objcPoolPop != 0 {
		pool, _, _ := purego.SyscallN(objcPoolPush)
		defer purego.SyscallN(objcPoolPop, pool)
	}
	fn()
}

func nsString(s string) objc.ID {
	cls := objc.ID(objc.GetClass("NSString"))
	if len(s) == 0 {
		return cls.Send(selString)
	}
	b := []byte(s)
	id := cls.Send(selAlloc).Send(selInitWithBytes, uintptr(unsafe.Pointer(&b[0])), len(b), uintptr(4)) // NSUTF8StringEncoding
	runtime.KeepAlive(b)
	return id.Send(selAutorelease)
}

func cfStringFromGo(s string) uintptr {
	if len(s) == 0 {
		return cfStringCreateWithBytes(0, nil, 0, kCFStringEncodingUTF8, false)
	}
	b := []byte(s)
	ref := cfStringCreateWithBytes(0, &b[0], len(b), kCFStringEncodingUTF8, false)
	runtime.KeepAlive(b)
	return ref
}

func goStringFromCF(ref uintptr) string {
	if ref == 0 || cfGetTypeID(ref) != cfStringGetTypeID() {
		return ""
	}
	n := cfStringGetLength(ref)
	if n <= 0 {
		return ""
	}
	maxSize := cfStringGetMaximumSizeForEncoding(n, kCFStringEncodingUTF8) + 1
	if maxSize <= 1 {
		return ""
	}
	buf := make([]byte, maxSize)
	if !cfStringGetCString(ref, &buf[0], maxSize, kCFStringEncodingUTF8) {
		return ""
	}
	if idx := bytes.IndexByte(buf, 0); idx >= 0 {
		return string(buf[:idx])
	}
	return string(buf)
}

func promptAccessibilityOnce() {
	darwinAXPromptOnce.Do(func() {
		withDarwinPool(func() {
			key := nsString("AXTrustedCheckOptionPrompt")
			val := objc.ID(objc.GetClass("NSNumber")).Send(selNumberWithBool, true)
			dict := objc.ID(objc.GetClass("NSDictionary")).Send(selDictWithObjForKey, val, key)
			axIsProcessTrustedWithOptions(dict)
		})
	})
}

func copyFocusedAXElement() uintptr {
	sysWide := axUIElementCreateSystemWide()
	if sysWide == 0 {
		return 0
	}
	defer cfRelease(sysWide)

	var focused uintptr
	if axUIElementCopyAttributeValue(sysWide, cfAttrFocusedUIElement, &focused) == kAXErrorSuccess && focused != 0 {
		return focused
	}

	var focusedApp uintptr
	if axUIElementCopyAttributeValue(sysWide, cfAttrFocusedApp, &focusedApp) == kAXErrorSuccess && focusedApp != 0 {
		defer cfRelease(focusedApp)
		if axUIElementCopyAttributeValue(focusedApp, cfAttrFocusedUIElement, &focused) == kAXErrorSuccess && focused != 0 {
			return focused
		}
	}
	return 0
}

func readAXSelectedText() (string, bool) {
	focused := copyFocusedAXElement()
	if focused == 0 {
		return "", false
	}
	defer cfRelease(focused)

	var val uintptr
	if axUIElementCopyAttributeValue(focused, cfAttrSelectedText, &val) != kAXErrorSuccess || val == 0 {
		return "", false
	}
	defer cfRelease(val)

	txt := goStringFromCF(val)
	if strings.TrimSpace(txt) == "" {
		return "", false
	}
	return txt, true
}

func pasteboardChangeCount() int {
	var count int
	withDarwinPool(func() {
		pb := objc.ID(objc.GetClass("NSPasteboard")).Send(selGeneralPasteboard)
		if pb != 0 {
			count = objc.Send[int](pb, selChangeCount)
		}
	})
	return count
}

func waitModifiersReleased(maxWait time.Duration) {
	deadline := time.Now().Add(maxWait)
	for time.Now().Before(deadline) {
		flags := cgEventSourceFlagsState(kCGEventSourceStateCombinedSessionState)
		if (flags & kCGModifierMaskAll) == 0 {
			return
		}
		time.Sleep(12 * time.Millisecond)
	}
}

func postCmdC() {
	src := cgEventSourceCreate(kCGEventSourceStatePrivate)
	if src != 0 {
		defer cfRelease(src)
	}
	down := cgEventCreateKeyboardEvent(src, kVK_ANSI_C, true)
	if down != 0 {
		cgEventSetFlags(down, kCGEventFlagMaskCommand)
		cgEventPost(kCGSessionEventTap, down)
		cfRelease(down)
	}
	time.Sleep(10 * time.Millisecond)
	up := cgEventCreateKeyboardEvent(src, kVK_ANSI_C, false)
	if up != 0 {
		cgEventSetFlags(up, kCGEventFlagMaskCommand)
		cgEventPost(kCGSessionEventTap, up)
		cfRelease(up)
	}
}

// CaptureSelectedText captures the active selection on macOS without CGO:
//  1. Verifies Accessibility permission (prompting once if missing; never returns stale clipboard).
//  2. Queries AXSelectedText directly from the focused element (zero clipboard touch).
//  3. Falls back to waiting for hotkey modifier release, posting a clean Cmd+C via CoreGraphics,
//     and checking NSPasteboard.changeCount (handles copying identical text twice reliably).
//  4. On failure, returns Fresh=false so callers never display stale clipboard content.
func CaptureSelectedText(restoreClipboard bool) CaptureResult {
	darwinCaptureMu.Lock()
	defer darwinCaptureMu.Unlock()

	if err := initDarwinCapture(); err != nil {
		return CaptureResult{
			Fresh:            false,
			NeedsPermission:  true,
			PermissionPrompt: "无法初始化 macOS 辅助功能接口，请检查系统权限",
		}
	}

	if !axIsProcessTrusted() {
		promptAccessibilityOnce()
		return CaptureResult{
			Fresh:            false,
			NeedsPermission:  true,
			PermissionPrompt: "请在「系统设置 → 隐私与安全性 → 辅助功能」中开启 Rhythmic Reading 后重试",
		}
	}

	// Step 1: Direct Accessibility AXSelectedText (fastest, zero clipboard impact).
	if txt, ok := readAXSelectedText(); ok {
		return CaptureResult{
			Text:  txt,
			Fresh: true,
		}
	}

	// Step 2: Wait for global hotkey modifiers to release, then post clean Cmd+C
	// and detect completion via NSPasteboard.changeCount.
	prevCount := pasteboardChangeCount()
	var prevText string
	if restoreClipboard {
		prevText = mygo.Clipboard.ReadText()
	}

	waitModifiersReleased(360 * time.Millisecond)
	postCmdC()

	for i := 0; i < 20; i++ {
		time.Sleep(15 * time.Millisecond)
		if pasteboardChangeCount() != prevCount {
			text := mygo.Clipboard.ReadText()
			htmlStr := mygo.Clipboard.ReadHTML()
			if restoreClipboard && prevText != "" && prevText != text {
				go func(old string) {
					time.Sleep(90 * time.Millisecond)
					mygo.Clipboard.WriteText(old)
				}(prevText)
			}
			if strings.TrimSpace(text) != "" || strings.TrimSpace(htmlStr) != "" {
				return CaptureResult{
					Text:  text,
					HTML:  htmlStr,
					Fresh: true,
				}
			}
			return CaptureResult{Fresh: false}
		}
	}

	return CaptureResult{Fresh: false}
}
