//go:build !windows && !darwin

package platform

import (
	"os/exec"
	"strings"

	"github.com/egoist/mygo"
)

// CaptureSelectedText tries reading the Linux/X11/Wayland primary selection first,
// then falls back to the system clipboard.
func CaptureSelectedText(restoreClipboard bool) (text string, html string, fresh bool) {
	// Try Wayland primary selection
	if out, err := exec.Command("wl-paste", "--primary", "--no-newline").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s, "", true
		}
	}
	// Try X11 primary selection (xclip / xsel)
	if out, err := exec.Command("xclip", "-o", "-selection", "primary").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s, "", true
		}
	}
	if out, err := exec.Command("xsel", "-op").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s, "", true
		}
	}
	return mygo.Clipboard.ReadText(), mygo.Clipboard.ReadHTML(), false
}
