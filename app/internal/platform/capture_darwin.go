//go:build darwin

package platform

import (
	"os/exec"
	"time"

	"github.com/egoist/mygo"
)

// CaptureSelectedText triggers Cmd+C in the frontmost macOS app via AppleScript
// System Events (requires Accessibility permission for global capture), waits
// briefly for the pasteboard to update, and optionally restores the prior text.
func CaptureSelectedText(restoreClipboard bool) (text string, html string, fresh bool) {
	prevText := mygo.Clipboard.ReadText()

	_ = exec.Command("osascript", "-e", `tell application "System Events" to keystroke "c" using {command down}`).Run()

	for i := 0; i < 14; i++ {
		time.Sleep(18 * time.Millisecond)
		cur := mygo.Clipboard.ReadText()
		if cur != "" && cur != prevText {
			htmlStr := mygo.Clipboard.ReadHTML()
			if restoreClipboard && prevText != "" {
				go func(old string) {
					time.Sleep(90 * time.Millisecond)
					mygo.Clipboard.WriteText(old)
				}(prevText)
			}
			return cur, htmlStr, true
		}
	}

	return mygo.Clipboard.ReadText(), mygo.Clipboard.ReadHTML(), false
}
