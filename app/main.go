package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"rhythmic-reading/internal/bridge"
	"rhythmic-reading/internal/doc"
	"rhythmic-reading/internal/lookup"
	"rhythmic-reading/internal/platform"
	"rhythmic-reading/internal/prefs"
	"rhythmic-reading/internal/readerui"
)

func main() {
	mygo.App.SetName("Rhythmic Reading")

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	userPrefs := prefs.Load()
	if userPrefs.SansFontPath != "" {
		if data, err := os.ReadFile(userPrefs.SansFontPath); err == nil {
			_ = ui.RegisterFont(data, userPrefs.SansFont)
		}
	}
	if userPrefs.SerifFontPath != "" {
		if data, err := os.ReadFile(userPrefs.SerifFontPath); err == nil {
			_ = ui.RegisterFont(data, userPrefs.SerifFont)
		}
	}

	var (
		win             *mygo.Window
		lookupWin       *mygo.Window
		app             *readerui.App
		lookupApp       *readerui.App
		tray            *mygo.Tray
		stopBridge      func()
		stopSelTracker  func()
		quitting        bool
		lookupMu        sync.Mutex
		lookupShownAt   time.Time
		resizeOrigin    mygo.Point
		resizeStartW    int
		resizeStartH    int
		mainResizeOrig  mygo.Point
		mainResizeW     int
		mainResizeH     int
	)

	bringMainToFront := func() {
		if win == nil {
			return
		}
		if win.IsMinimized() {
			win.Restore()
		}
		win.Show()
		win.Focus()
	}

	// Precision 3-tier Lookup popup sizing & placement:
	// Tier 1: Windows UI Automation TextPattern::GetSelection() exact pixel bounding box
	// Tier 2: Passive WH_MOUSE_LL drag start/end bounding box (direction-agnostic)
	// Tier 3: Caret/cursor + foreground window fallback
	// Width & height are computed directly from Core 0.6.1 layout metrics so the card
	// cleanly blankets the original selected text region with minimal eye movement.
	showLookupPopup := func(d *doc.Document, geo platform.SelectionGeometry) {
		if lookupWin == nil || lookupApp == nil || d == nil {
			return
		}
		anchor := lookup.AnchorPoint(geo)
		disp := mygo.Screen.DisplayNearestPoint(anchor)
		wa := disp.WorkArea
		if wa.Width <= 0 || wa.Height <= 0 {
			wa = mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 800}
		}

		bounds := lookup.ComputeBounds(d, geo, wa, app.Prefs)

		lookupWin.Update(func() {
			lookupApp.SetDocument(d)
		})
		lookupWin.SetBounds(bounds)
		lookupMu.Lock()
		lookupShownAt = time.Now()
		lookupMu.Unlock()
		lookupWin.Show()
		lookupWin.Focus()
	}

	openLocalFile := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		d, err := doc.LoadFile(path)
		if err != nil {
			if win != nil {
				win.Update(func() { app.SetStatus("打开失败：" + err.Error()) })
			}
			return
		}
		// Prepare Core 0.6.1 indexing OFF the UI thread so opening large books never blocks a frame!
		prep := readerui.PrepareDocument(d)
		if win != nil {
			win.Update(func() { app.SetPreparedDocument(prep) })
			bringMainToFront()
		}
	}

	openPastedOrURL := func(input, htmlFallback, title string) {
		if win != nil && (strings.HasPrefix(strings.TrimSpace(input), "http://") || strings.HasPrefix(strings.TrimSpace(input), "https://")) {
			win.Update(func() { app.SetStatus("正在加载网页…") })
		}
		d, err := doc.LoadPastedWithOptions(input, htmlFallback, title, doc.PasteOptions{
			Markdown: app.Prefs.PasteMarkdown,
		})
		if err != nil {
			if win != nil {
				win.Update(func() { app.SetStatus("加载失败：" + err.Error()) })
			}
			return
		}
		prep := readerui.PrepareDocument(d)
		if win != nil {
			win.Update(func() { app.SetPreparedDocument(prep) })
			bringMainToFront()
		}
	}

	openDefault := func(src string) {
		src = strings.TrimSpace(src)
		if src == "" {
			return
		}
		if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
			_ = mygo.Shell.OpenExternal(src)
		} else {
			_ = mygo.Shell.OpenPath(src)
		}
	}

	openFileDialog := func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  "打开文档",
			Filters: []mygo.FileFilter{
				{
					Name:       "支持的文档",
					Extensions: []string{"md", "markdown", "txt", "docx", "pptx", "csv", "tsv", "xlsx", "pdf", "html", "htm"},
				},
				{Name: "Markdown / 文本", Extensions: []string{"md", "markdown", "txt", "log"}},
				{Name: "Word / PPT / 表格", Extensions: []string{"docx", "pptx", "csv", "tsv", "xlsx"}},
				{Name: "PDF / 网页", Extensions: []string{"pdf", "html", "htm"}},
				{Name: "所有文件", Extensions: []string{"*"}},
			},
		})
		if err == nil && len(paths) > 0 {
			openLocalFile(paths[0])
		}
	}

	importFontDialog := func(parent *mygo.Window, mode string) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: parent,
			Title:  "选择字体文件",
			Filters: []mygo.FileFilter{
				{Name: "字体文件", Extensions: []string{"ttf", "otf", "ttc"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		p := paths[0]
		data, err := os.ReadFile(p)
		if err != nil {
			return
		}
		fam := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		if err := ui.RegisterFont(data, fam); err != nil {
			return
		}
		if win != nil {
			win.Update(func() { app.SetCustomFont(mode, fam, p) })
		}
		if lookupWin != nil && lookupApp != nil {
			lookupWin.Update(func() { lookupApp.SetCustomFont(mode, fam, p) })
		}
	}

	registerHotkey := func(hk string, enabled bool) {
		mygo.GlobalShortcut.UnregisterAll()
		if !enabled || strings.TrimSpace(hk) == "" {
			return
		}
		err := mygo.GlobalShortcut.Register(hk, func() {
			go func() {
				// Snapshot exact selection geometry (UIA / macOS AX / drag) BEFORE stealing focus
				geo := platform.CaptureSelectionGeometry()
				res := platform.CaptureSelectedText(app.Prefs.RestoreClipboard)
				if res.NeedsPermission {
					if win != nil {
						msg := res.PermissionPrompt
						if msg == "" {
							msg = "请在系统设置中授予「辅助功能」权限以启用全局划词速读"
						}
						win.Update(func() { app.SetStatus(msg) })
						bringMainToFront()
					}
					return
				}
				if !res.Fresh && runtime.GOOS == "darwin" {
					if win != nil {
						win.Update(func() {
							app.SetStatus("未获取到选中文字（请先划选文本，或检查「系统设置 → 辅助功能」权限）")
						})
						bringMainToFront()
					}
					return
				}
				if strings.TrimSpace(res.Text) == "" && strings.TrimSpace(res.HTML) == "" {
					bringMainToFront()
					return
				}
				d, err := doc.LoadPastedWithOptions(res.Text, res.HTML, "", doc.PasteOptions{
					Markdown: app.Prefs.PasteMarkdown,
				})
				if err != nil || d == nil {
					return
				}
				showLookupPopup(d, geo)
			}()
		})
		if err != nil {
			log.Printf("global shortcut %s failed: %v", hk, err)
			if win != nil {
				win.Update(func() { app.SetStatus("快捷键冲突：" + hk) })
			}
		}
	}

	app = readerui.NewApp(userPrefs, readerui.Callbacks{
		OnTitleChange: func(title string) {
			if win != nil {
				win.SetTitle(title)
			}
		},
		OnOpenDialog:   openFileDialog,
		OnImportFont:  func(mode string) { importFontDialog(win, mode) },
		OnPasteSubmit: func(text string) { openPastedOrURL(text, "", "") },
		OnClipboardPaste: func() {
			text := mygo.Clipboard.ReadText()
			html := mygo.Clipboard.ReadHTML()
			if strings.TrimSpace(text) != "" || strings.TrimSpace(html) != "" {
				openPastedOrURL(text, html, "")
			}
		},
		OnOpenLink:     func(u string) { _ = mygo.Shell.OpenExternal(u) },
		OnOpenDefault:  openDefault,
		OnResizeStart: func() {
			if win == nil {
				return
			}
			lookupMu.Lock()
			mainResizeOrig = mygo.Screen.CursorScreenPoint()
			mainResizeW, mainResizeH = win.Size()
			lookupMu.Unlock()
		},
		OnResizeDrag: func() {
			if win == nil {
				return
			}
			cur := mygo.Screen.CursorScreenPoint()
			lookupMu.Lock()
			nw := mainResizeW + (cur.X - mainResizeOrig.X)
			nh := mainResizeH + (cur.Y - mainResizeOrig.Y)
			lookupMu.Unlock()
			if nw < 480 {
				nw = 480
			}
			if nh < 360 {
				nh = 360
			}
			win.SetSize(nw, nh)
		},
		OnResizeEnd:    func() {},
		OnHotkeyChange: registerHotkey,
		OnPrefsChanged: func(p prefs.Preferences) {
			if lookupWin != nil && lookupApp != nil {
				lookupWin.Update(func() { lookupApp.SyncPrefs(p) })
			}
		},
		OnCloseWindow: func() {
			if win != nil {
				win.Close()
			}
		},
	})

	lookupApp = readerui.NewApp(userPrefs, readerui.Callbacks{
		OnImportFont: func(mode string) { importFontDialog(lookupWin, mode) },
		OnOpenLink:   func(u string) { _ = mygo.Shell.OpenExternal(u) },
		OnPromoteToMain: func(d *doc.Document) {
			if lookupWin != nil {
				lookupWin.Hide()
			}
			if win != nil && d != nil {
				win.Update(func() { app.SetDocument(d) })
				bringMainToFront()
			}
		},
		OnResizeStart: func() {
			if lookupWin == nil {
				return
			}
			lookupMu.Lock()
			resizeOrigin = mygo.Screen.CursorScreenPoint()
			resizeStartW, resizeStartH = lookupWin.Size()
			lookupMu.Unlock()
		},
		OnResizeDrag: func() {
			if lookupWin == nil {
				return
			}
			cur := mygo.Screen.CursorScreenPoint()
			lookupMu.Lock()
			nw := resizeStartW + (cur.X - resizeOrigin.X)
			nh := resizeStartH + (cur.Y - resizeOrigin.Y)
			lookupMu.Unlock()
			if nw < 380 {
				nw = 380
			}
			if nh < 200 {
				nh = 200
			}
			lookupWin.SetSize(nw, nh)
		},
		OnResizeEnd:    func() {},
		OnHotkeyChange: registerHotkey,
		OnPrefsChanged: func(p prefs.Preferences) {
			if win != nil && app != nil {
				win.Update(func() { app.SyncPrefs(p) })
			}
		},
		OnCloseWindow: func() {
			if lookupWin != nil {
				lookupWin.Hide()
			}
		},
	})
	lookupApp.LookupMode = true

	mygo.App.OnSecondInstance(func(args []string, _ string) {
		for _, arg := range args[1:] {
			if !strings.HasPrefix(arg, "-") {
				go openLocalFile(arg)
				return
			}
		}
		bringMainToFront()
	})

	mygo.App.OnActivate(func(_ bool) {
		bringMainToFront()
	})

	mygo.App.OnOpenFile(func(path string) {
		go openLocalFile(path)
	})

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		quitting = true
		mygo.GlobalShortcut.UnregisterAll()
		if stopSelTracker != nil {
			stopSelTracker()
		}
		if stopBridge != nil {
			stopBridge()
		}
		if tray != nil {
			tray.Destroy()
		}
	})

	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Rhythmic Reading",
			Width:     760,
			Height:    540,
			MinWidth:  480,
			MinHeight: 360,
			StateKey:  "rhythmic-main-v4",
			Content:   ui.View(app.View),
		})
		_ = win.SetIcon(platform.AppIconPNG())

		win.OnFileDrop(func(e *mygo.FileDropEvent) {
			if len(e.Paths) > 0 {
				go openLocalFile(e.Paths[0])
			}
		})

		win.OnClose(func(e *mygo.CloseEvent) {
			if !quitting && tray != nil && app.Prefs.HotkeyEnabled {
				e.PreventDefault()
				win.Hide()
			}
		})

		// Native single rounded corner: 8 DIPs matches Windows 11 DWM natively (no double corners!),
		// 14 DIPs matches macOS native Lookup popover.
		popupRadius := 8
		if runtime.GOOS == "darwin" {
			popupRadius = 14
		}
		lookupWin = mygo.NewWindow(mygo.WindowOptions{
			Title:        "Rhythmic Reading",
			Width:        540,
			Height:       380,
			MinWidth:     380,
			MinHeight:    200,
			Frameless:    true,
			Panel:        true,
			AlwaysOnTop:  true,
			SkipTaskbar:  true,
			CornerRadius: popupRadius,
			Hidden:       true,
			Content:      ui.View(lookupApp.View),
		})
		lookupWin.OnClose(func(e *mygo.CloseEvent) {
			if !quitting {
				e.PreventDefault()
				lookupWin.Hide()
			}
		})
		lookupWin.OnBlur(func() {
			lookupMu.Lock()
			since := time.Since(lookupShownAt)
			lookupMu.Unlock()
			if since < 200*time.Millisecond {
				return
			}
			if lookupApp.IsBusy() {
				return
			}
			lookupWin.Hide()
		})

		trayMenu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: "显示窗口", Click: func(*mygo.MenuItem, *mygo.Window) { bringMainToFront() }},
			{Label: "打开文件…", Click: func(*mygo.MenuItem, *mygo.Window) { bringMainToFront(); go openFileDialog() }},
			mygo.Separator(),
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) {
				quitting = true
				mygo.App.Quit()
			}},
		})
		if t, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "rhythmic-reading",
			Icon:           platform.TrayIconPNG(),
			IconIsTemplate: true,
			ToolTip:        "Rhythmic Reading",
		}); err == nil {
			tray = t
			tray.OnClick(func() { bringMainToFront() })
			tray.OnRightClick(func() {
				tray.SetMenu(trayMenu)
				tray.PopUpMenu()
				tray.SetMenu(nil)
			})
		}

		stopSelTracker = platform.StartSelectionTracker()
		registerHotkey(app.Prefs.Hotkey, app.Prefs.HotkeyEnabled)

		if stop, err := bridge.Start(func(p bridge.OpenPayload) {
			go openPastedOrURL(p.Text, p.HTML, p.Title)
		}); err == nil {
			stopBridge = stop
		}

		for _, arg := range os.Args[1:] {
			if !strings.HasPrefix(arg, "-") {
				go openLocalFile(arg)
				break
			}
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
