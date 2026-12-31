//go:build windows

package platform

import (
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var (
	user32                    = windows.NewLazySystemDLL("user32.dll")
	procSendInput             = user32.NewProc("SendInput")
	procGetClipboardSeqNumber = user32.NewProc("GetClipboardSequenceNumber")
	procGetAsyncKeyState      = user32.NewProc("GetAsyncKeyState")
)

const (
	inputKeyboard   = 1
	keyeventfKeyUp  = 0x0002
	vkShift         = 0x10
	vkControl       = 0x11
	vkMenu          = 0x12 // Alt
	vkLShift        = 0xA0
	vkRShift        = 0xA1
	vkLControl      = 0xA2
	vkRControl      = 0xA3
	vkLMenu         = 0xA4
	vkRMenu         = 0xA5
	vkLWin          = 0x5B
	vkRWin          = 0x5C
	vkC             = 0x43
)

// On 64-bit Windows, INPUT is 40 bytes (4-byte Type + 4-byte padding + 32-byte union).
type keyboardInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type winInput struct {
	typ uint32
	_   uint32
	ki  keyboardInput
	_   [8]byte
}

func clipboardSeq() uint32 {
	r, _, _ := procGetClipboardSeqNumber.Call()
	return uint32(r)
}

func isKeyDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return (uint16(r) & 0x8000) != 0
}

func sendKeys(inputs []winInput) {
	if len(inputs) == 0 {
		return
	}
	_, _, _ = procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
}

// CaptureSelectedText triggers Ctrl+C in the currently focused Windows app via SendInput
// (without CGO), waits briefly for the clipboard to update, and returns the captured text/HTML.
// If nothing new is selected, it falls back to existing clipboard text.
func CaptureSelectedText(restoreClipboard bool) CaptureResult {
	prevText := mygo.Clipboard.ReadText()
	seqBefore := clipboardSeq()

	// Wait briefly for user to release the global hotkey modifiers (up to 160ms).
	for i := 0; i < 16; i++ {
		if !isKeyDown(vkShift) && !isKeyDown(vkMenu) && !isKeyDown(vkLWin) && !isKeyDown(vkRWin) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Ensure Shift/Alt/Win are logically released before sending Ctrl+C.
	var seq []winInput
	for _, vk := range []uint16{vkLShift, vkRShift, vkShift, vkLMenu, vkRMenu, vkMenu, vkLWin, vkRWin} {
		if isKeyDown(vk) {
			seq = append(seq, winInput{typ: inputKeyboard, ki: keyboardInput{wVk: vk, dwFlags: keyeventfKeyUp}})
		}
	}
	seq = append(seq,
		winInput{typ: inputKeyboard, ki: keyboardInput{wVk: vkControl}},
		winInput{typ: inputKeyboard, ki: keyboardInput{wVk: vkC}},
		winInput{typ: inputKeyboard, ki: keyboardInput{wVk: vkC, dwFlags: keyeventfKeyUp}},
		winInput{typ: inputKeyboard, ki: keyboardInput{wVk: vkControl, dwFlags: keyeventfKeyUp}},
	)
	sendKeys(seq)

	// Poll clipboard sequence number for up to 240ms.
	fresh := false
	for i := 0; i < 16; i++ {
		time.Sleep(15 * time.Millisecond)
		if clipboardSeq() != seqBefore {
			fresh = true
			break
		}
	}

	if fresh {
		text := mygo.Clipboard.ReadText()
		html := mygo.Clipboard.ReadHTML()
		if restoreClipboard && prevText != "" && prevText != text {
			go func(old string) {
				time.Sleep(80 * time.Millisecond)
				mygo.Clipboard.WriteText(old)
			}(prevText)
		}
		return CaptureResult{Text: text, HTML: html, Fresh: true}
	}

	// Fallback: use whatever is already on the clipboard.
	return CaptureResult{Text: prevText, HTML: mygo.Clipboard.ReadHTML(), Fresh: false}
}
