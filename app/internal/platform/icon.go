package platform

import _ "embed"

//go:embed icon_app.png
var embeddedAppIcon []byte

//go:embed icon_tray.png
var embeddedTrayIcon []byte

// AppIconPNG returns the official monochrome Rhythmic Reading 128x128 PNG icon.
func AppIconPNG() []byte {
	return embeddedAppIcon
}

// TrayIconPNG returns the official monochrome Rhythmic Reading 32x32 PNG tray icon.
func TrayIconPNG() []byte {
	return embeddedTrayIcon
}
