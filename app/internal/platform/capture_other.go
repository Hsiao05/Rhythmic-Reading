//go:build !windows && !darwin

package platform

import (
	"os/exec"
	"strings"

	"github.com/egoist/mygo"
)

// CaptureSelectedText tries reading the Linux/X11/Wayland primary selection first,
// then falls back to the system clipboard.
func CaptureSelectedText(restoreClipboard bool) CaptureResult {
	// Try Wayland primary selection
	if out, err := exec.Command("wl-paste", "--primary", "--no-newline").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return CaptureResult{Text: s, Fresh: true}
		}
	}
	// Try X11 primary selection (xclip / xsel)
	if out, err := exec.Command("xclip", "-o", "-selection", "primary").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return CaptureResult{Text: s, Fresh: true}
		}
	}
	if out, err := exec.Command("xsel", "-op").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return CaptureResult{Text: s, Fresh: true}
		}
	}
	return CaptureResult{
		Text:  mygo.Clipboard.ReadText(),
		HTML:  mygo.Clipboard.ReadHTML(),
		Fresh: false,
	}
}
