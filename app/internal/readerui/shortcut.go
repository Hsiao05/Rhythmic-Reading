package readerui

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
)

// FormatShortcutDisplay formats a MyGo accelerator string cleanly for the current OS
// (e.g., "⌘⇧R" on macOS, "Ctrl+Shift+R" on Windows/Linux).
func FormatShortcutDisplay(acc string) string {
	if strings.TrimSpace(acc) == "" {
		return "未设置"
	}
	if runtime.GOOS != "darwin" {
		return acc
	}
	parts := strings.Split(acc, "+")
	var b strings.Builder
	for _, p := range parts {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "cmd", "command", "super", "meta", "cmdorctrl":
			b.WriteString("⌘")
		case "ctrl", "control":
			b.WriteString("⌃")
		case "alt", "option":
			b.WriteString("⌥")
		case "shift":
			b.WriteString("⇧")
		case "space":
			b.WriteString("Space")
		default:
			b.WriteString(strings.TrimSpace(p))
		}
	}
	return b.String()
}

// AcceleratorFromInput converts a live MyGo InputEvent (Key + Modifiers) into a
// cross-platform MyGo GlobalShortcut accelerator string (supporting Windows, Linux, and macOS).
// Returns ("", false) when only modifier keys were pressed or the key is invalid.
func AcceleratorFromInput(ev ui.InputEvent) (string, bool) {
	if ev.Kind != ui.InputKeyDown || ev.Repeat {
		return "", false
	}
	keyName, ok := keyToAcceleratorName(ev.Key)
	if !ok {
		return "", false
	}
	// Require at least one modifier (Ctrl, Alt, or Super/Cmd) for a safe global hotkey,
	// unless it's a function key F1..F12.
	isFuncKey := strings.HasPrefix(keyName, "F") && len(keyName) >= 2 && keyName[1] >= '1' && keyName[1] <= '9'
	if ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) == 0 && !isFuncKey {
		return "", false
	}

	var parts []string
	if runtime.GOOS == "darwin" {
		if ev.Mods&ui.Ctrl != 0 {
			parts = append(parts, "Ctrl")
		}
		if ev.Mods&ui.Alt != 0 {
			parts = append(parts, "Alt")
		}
		if ev.Mods&ui.Shift != 0 {
			parts = append(parts, "Shift")
		}
		if ev.Mods&ui.Super != 0 {
			parts = append(parts, "Cmd")
		}
	} else {
		if ev.Mods&ui.Ctrl != 0 {
			parts = append(parts, "Ctrl")
		}
		if ev.Mods&ui.Super != 0 {
			parts = append(parts, "Super")
		}
		if ev.Mods&ui.Alt != 0 {
			parts = append(parts, "Alt")
		}
		if ev.Mods&ui.Shift != 0 {
			parts = append(parts, "Shift")
		}
	}
	parts = append(parts, keyName)
	return strings.Join(parts, "+"), true
}

func keyToAcceleratorName(k ui.Key) (string, bool) {
	switch k {
	case ui.KeyA:
		return "A", true
	case ui.KeyB:
		return "B", true
	case ui.KeyC:
		return "C", true
	case ui.KeyD:
		return "D", true
	case ui.KeyE:
		return "E", true
	case ui.KeyF:
		return "F", true
	case ui.KeyG:
		return "G", true
	case ui.KeyH:
		return "H", true
	case ui.KeyI:
		return "I", true
	case ui.KeyJ:
		return "J", true
	case ui.KeyK:
		return "K", true
	case ui.KeyL:
		return "L", true
	case ui.KeyM:
		return "M", true
	case ui.KeyN:
		return "N", true
	case ui.KeyO:
		return "O", true
	case ui.KeyP:
		return "P", true
	case ui.KeyQ:
		return "Q", true
	case ui.KeyR:
		return "R", true
	case ui.KeyS:
		return "S", true
	case ui.KeyT:
		return "T", true
	case ui.KeyU:
		return "U", true
	case ui.KeyV:
		return "V", true
	case ui.KeyW:
		return "W", true
	case ui.KeyX:
		return "X", true
	case ui.KeyY:
		return "Y", true
	case ui.KeyZ:
		return "Z", true
	case ui.Key0:
		return "0", true
	case ui.Key1:
		return "1", true
	case ui.Key2:
		return "2", true
	case ui.Key3:
		return "3", true
	case ui.Key4:
		return "4", true
	case ui.Key5:
		return "5", true
	case ui.Key6:
		return "6", true
	case ui.Key7:
		return "7", true
	case ui.Key8:
		return "8", true
	case ui.Key9:
		return "9", true
	case ui.KeySpace:
		return "Space", true
	case ui.KeyTab:
		return "Tab", true
	case ui.KeyMinus:
		return "-", true
	case ui.KeyEqual:
		return "=", true
	case ui.KeyBracketLeft:
		return "[", true
	case ui.KeyBracketRight:
		return "]", true
	case ui.KeyF1:
		return "F1", true
	case ui.KeyF2:
		return "F2", true
	case ui.KeyF3:
		return "F3", true
	case ui.KeyF4:
		return "F4", true
	case ui.KeyF5:
		return "F5", true
	case ui.KeyF6:
		return "F6", true
	case ui.KeyF7:
		return "F7", true
	case ui.KeyF8:
		return "F8", true
	case ui.KeyF9:
		return "F9", true
	case ui.KeyF10:
		return "F10", true
	case ui.KeyF11:
		return "F11", true
	case ui.KeyF12:
		return "F12", true
	default:
		return "", false
	}
}
