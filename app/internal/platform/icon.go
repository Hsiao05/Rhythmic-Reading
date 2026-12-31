package platform

import (
	_ "embed"
	"runtime"
)

//go:embed icon_app.png
var embeddedAppIcon []byte

//go:embed icon_tray.png
var embeddedTrayIcon []byte

//go:embed icon_tray_darwin.png
var embeddedTrayIconDarwin []byte

// AppIconPNG returns the official monochrome Rhythmic Reading 128x128 PNG icon.
func AppIconPNG() []byte {
	return embeddedAppIcon
}

// TrayIconPNG returns the platform-appropriate tray icon:
// - macOS: 36x36 (@2x 18pt) monochrome template PNG with transparent inner bar cutouts
// - Windows/Linux: 32x32 opaque black-and-white icon visible on both light & dark taskbars
func TrayIconPNG() []byte {
	if runtime.GOOS == "darwin" {
		return embeddedTrayIconDarwin
	}
	return embeddedTrayIcon
}
