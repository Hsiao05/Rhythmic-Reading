package readerui

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"rhythmic-reading/internal/doc"
	"rhythmic-reading/internal/engine"
	"rhythmic-reading/internal/prefs"
)

const (
	defaultSansLabel  = "Noto Sans（默认）"
	defaultSerifLabel = "Noto Serif（默认）"
	defaultSansStack  = "Noto Sans SC, Noto Sans CJK SC, Source Han Sans SC, 思源黑体, PingFang SC, Microsoft YaHei UI, sans-serif"
	defaultSerifStack = "Noto Serif SC, Noto Serif CJK SC, Source Han Serif SC, 思源宋体, Songti SC, SimSun, Georgia, serif"
)

var (
	// Minimalist monochrome gear icon for the settings button.
	gearIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`))

	// Minimalist 6-dot horizontal grip icon for the Lookup popup drag handle.
	dragGripIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 12" fill="currentColor"><circle cx="6" cy="4" r="1.35"/><circle cx="12" cy="4" r="1.35"/><circle cx="18" cy="4" r="1.35"/><circle cx="6" cy="8.5" r="1.35"/><circle cx="12" cy="8.5" r="1.35"/><circle cx="18" cy="8.5" r="1.35"/></svg>`))

	// Minimalist macOS-style diagonal corner resize grip.
	resizeGripIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><path d="M13 7L7 13"/><path d="M13 11L11 13"/></svg>`))

	// Minimalist monochrome outline / table-of-contents icon matching gearIcon weight.
	tocIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><line x1="9" y1="6.5" x2="20" y2="6.5"/><line x1="9" y1="12" x2="20" y2="12"/><line x1="9" y1="17.5" x2="17" y2="17.5"/><circle cx="4.5" cy="6.5" r="1.15" fill="currentColor" stroke="none"/><circle cx="4.5" cy="12" r="1.15" fill="currentColor" stroke="none"/><circle cx="4.5" cy="17.5" r="1.15" fill="currentColor" stroke="none"/></svg>`))

	// Clean restrained vector checkmark icon for submitting URL/pasted text without Enter.
	checkIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="5 12.5 9.8 17.2 19 7.5"/></svg>`))
)

// Callbacks bridges UI actions to native desktop operations.
type Callbacks struct {
	OnTitleChange   func(title string)
	OnOpenDialog    func()
	OnImportFont    func(mode string) // "sans" or "serif"
	OnPasteSubmit   func(text string)
	OnOpenLink      func(url string)
	OnOpenDefault   func(sourcePath string)
	OnPromoteToMain func(d *doc.Document)
	OnResizeStart   func()
	OnResizeDrag    func()
	OnResizeEnd     func()
	OnHotkeyChange  func(hotkey string, enabled bool)
	OnPrefsChanged  func(p prefs.Preferences)
	OnCloseWindow   func()
}

// App holds the reactive state for either the main Rhythmic Reading window or the
// macOS Lookup-style floating selection popup.
type App struct {
	mu sync.Mutex

	Prefs      prefs.Preferences
	Doc        *doc.Document
	History    []*doc.Document
	LookupMode bool
	CB         Callbacks

	engDoc     *engine.Document
	blockToEng map[int]int
	composed   []engine.ComposedParagraph
	compKey    string

	scroll          ui.ScrollState
	railScroll      ui.ScrollState
	tocScroll       ui.ScrollState
	settingsOpen    bool
	tocPinned       bool
	tocHoverOpen    bool
	tocWidth        float32
	tocResizing     bool
	tocBtnBounds    ui.Rect
	tocPanelBounds  ui.Rect
	recordingHotkey bool
	recorderHandle  ui.Handle
	urlInput        string
	urlHandle       ui.Handle
	statusBanner    string
	currentCrumb    string
	activeHeadingID int
	headingY        map[int]float32
	viewportTopY    float32
	fontOptions     []string
	fontsLoading    bool
	fontsLoaded     bool

	// Per-block optical right-edge alignment cache (invalidated only when layout/font/theme changes)
	alignedKey   string
	alignedCache map[int][]StyledPiece

	// Auto-hide left rail state
	railShown       bool
	railClickedOpen bool
	textColBounds   ui.Rect

	// Auto-hide centered top URL bar state (overlay + animated top fade mask = ZERO text shift!)
	topBarShown       bool
	topBarClickedOpen bool
	topBarBounds      ui.Rect

	// Bottom-right corner resize drag state (Lookup popup)
	resizingPopup bool

	// Transient gray level indicators next to 密度 / 对比 capsules (rendered at top-most root overlay)
	densityHint           string
	densityHintUntil      time.Time
	densityCapsuleBounds  ui.Rect
	contrastHint          string
	contrastHintUntil     time.Time
	contrastCapsuleBounds ui.Rect
}

// NewApp constructs a clean, blank Typora-style reader App (no demo text).
func NewApp(p prefs.Preferences, cb Callbacks) *App {
	p.Clamp()
	return &App{
		Prefs:        p,
		CB:           cb,
		tocWidth:     216,
		headingY:     make(map[int]float32),
		alignedCache: make(map[int][]StyledPiece),
	}
}

// hasTOC reports whether the active document contains a multi-heading / multi-level outline.
func (a *App) hasTOC() bool {
	return a.Doc != nil && len(a.Doc.Headings) >= 2
}

// IsBusy reports whether settings popover, TOC panel, shortcut recorder, or resize drag is active.
func (a *App) IsBusy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settingsOpen || a.tocPinned || a.tocHoverOpen || a.tocResizing || a.recordingHotkey || a.resizingPopup
}

// SyncPrefs updates preferences from a sibling window.
func (a *App) SyncPrefs(p prefs.Preferences) {
	p.Clamp()
	a.mu.Lock()
	a.Prefs = p
	a.compKey = ""
	a.mu.Unlock()
}

// SetDocument replaces the active document, runs Rhythmic Reading Core 0.6.1 preprocessing, and resets scroll.
func (a *App) SetDocument(d *doc.Document) {
	a.setDocumentInternal(d, false)
}

// PushDocument switches to a linked document while saving the previous one on the back stack.
func (a *App) PushDocument(d *doc.Document) {
	a.setDocumentInternal(d, true)
}

func collectBlockProtectedRanges(b doc.Block) []engine.Interval {
	var ranges []engine.Interval
	if len(b.Inlines) > 0 {
		cursor := 0
		for _, in := range b.Inlines {
			if in.Text == "" {
				continue
			}
			end := cursor + len(in.Text)
			if end <= len(b.Text) && (in.Math || in.Code) {
				ranges = append(ranges, engine.Interval{Start: cursor, End: end})
			}
			cursor = end
		}
	}
	for _, loc := range citationRe.FindAllStringIndex(b.Text, -1) {
		ranges = append(ranges, engine.Interval{Start: loc[0], End: loc[1]})
	}
	return ranges
}

func (a *App) setDocumentInternal(d *doc.Document, pushHistory bool) {
	if d == nil {
		return
	}
	a.mu.Lock()
	if pushHistory && a.Doc != nil {
		a.History = append(a.History, a.Doc)
		if len(a.History) > 20 {
			a.History = a.History[len(a.History)-20:]
		}
	} else if !pushHistory {
		a.History = nil
	}
	a.Doc = d
	a.blockToEng = make(map[int]int)
	var paras []string
	var prot [][]engine.Interval
	for i, b := range d.Blocks {
		if b.Kind == doc.BlockParagraph || b.Kind == doc.BlockQuote || b.Kind == doc.BlockListItem {
			a.blockToEng[i] = len(paras)
			paras = append(paras, b.Text)
			prot = append(prot, collectBlockProtectedRanges(b))
		}
	}
	a.engDoc = engine.PrepareParagraphsWithProtected(paras, prot)
	a.compKey = ""
	a.composed = nil
	a.alignedKey = ""
	a.alignedCache = make(map[int][]StyledPiece)
	a.scroll.Y = 0
	a.scroll.X = 0
	a.tocScroll.Y = 0
	a.headingY = make(map[int]float32)
	if len(d.Headings) > 0 {
		a.currentCrumb = d.Headings[0].Breadcrumb
		a.activeHeadingID = 1
	} else {
		a.currentCrumb = ""
		a.activeHeadingID = 0
	}
	if len(d.Headings) < 2 {
		a.tocPinned = false
		a.tocHoverOpen = false
	}
	a.statusBanner = ""
	a.topBarClickedOpen = false
	title := d.Title
	srcPath := d.SourcePath
	a.mu.Unlock()

	if a.CB.OnTitleChange != nil {
		if srcPath != "" && title != "" {
			a.CB.OnTitleChange(title + " — Rhythmic Reading")
		} else {
			a.CB.OnTitleChange("Rhythmic Reading")
		}
	}
}

// ClearDocument resets the active view back to a clean empty canvas.
func (a *App) ClearDocument() {
	a.mu.Lock()
	a.clearDocumentLocked()
	a.mu.Unlock()

	if a.CB.OnTitleChange != nil {
		a.CB.OnTitleChange("Rhythmic Reading")
	}
}

func (a *App) clearDocumentLocked() {
	a.Doc = nil
	a.History = nil
	a.engDoc = nil
	a.blockToEng = nil
	a.composed = nil
	a.compKey = ""
	a.alignedKey = ""
	a.alignedCache = make(map[int][]StyledPiece)
	a.scroll.Y = 0
	a.scroll.X = 0
	a.tocScroll.Y = 0
	a.tocPinned = false
	a.tocHoverOpen = false
	a.headingY = make(map[int]float32)
	a.currentCrumb = ""
	a.activeHeadingID = 0
	a.statusBanner = ""
	a.urlInput = ""
	a.topBarClickedOpen = false
}

// GoBack returns to the previous document when navigating hyperlinks.
func (a *App) GoBack() bool {
	a.mu.Lock()
	if len(a.History) == 0 {
		a.mu.Unlock()
		return false
	}
	prev := a.History[len(a.History)-1]
	a.History = a.History[:len(a.History)-1]
	a.mu.Unlock()
	a.setDocumentInternal(prev, false)
	return true
}

// SetCustomFont applies a newly registered custom font for "sans" or "serif".
func (a *App) SetCustomFont(mode, family, filePath string) {
	a.mu.Lock()
	if mode == "serif" {
		a.Prefs.FontMode = "serif"
		a.Prefs.SerifFont = family
		a.Prefs.SerifFontPath = filePath
	} else {
		a.Prefs.FontMode = "sans"
		a.Prefs.SansFont = family
		a.Prefs.SansFontPath = filePath
	}
	a.fontsLoaded = false
	a.mu.Unlock()
	a.savePrefs()
}

// SetStatus displays a subtle inline status notice.
func (a *App) SetStatus(msg string) {
	a.mu.Lock()
	a.statusBanner = msg
	a.mu.Unlock()
}

func (a *App) savePrefs() {
	p := a.Prefs
	if a.CB.OnPrefsChanged != nil {
		a.CB.OnPrefsChanged(p)
	}
	go func() { _ = p.Save() }()
}

func (a *App) ensureFontOptions(c *ui.Context) {
	if a.fontsLoaded || a.fontsLoading {
		return
	}
	a.fontsLoading = true
	svc := c.Services()
	go func() {
		fams := ui.FontFamilies()
		opts := make([]string, 0, len(fams))
		for _, f := range fams {
			if f.Name != "" {
				opts = append(opts, f.Name)
			}
		}
		a.mu.Lock()
		a.fontOptions = opts
		a.fontsLoaded = true
		a.fontsLoading = false
		a.mu.Unlock()
		svc.Invalidate()
	}()
}

func (a *App) ensureComposed(columns int) {
	if a.engDoc == nil {
		return
	}
	key := fmt.Sprintf("%v|%d|%d", a.Prefs.Rapid, a.Prefs.Density, columns)
	if a.compKey == key && a.composed != nil {
		return
	}
	a.composed = a.engDoc.Compose(engine.ComposeOptions{
		Rapid:   a.Prefs.Rapid,
		Density: a.Prefs.Density,
		Columns: columns,
	})
	a.compKey = key
}

func (a *App) activeFontStack() string {
	if a.Prefs.FontMode == "serif" {
		f := strings.TrimSpace(a.Prefs.SerifFont)
		if f == "" || f == defaultSerifLabel {
			return defaultSerifStack
		}
		return f + ", " + defaultSerifStack
	}
	f := strings.TrimSpace(a.Prefs.SansFont)
	if f == "" || f == defaultSansLabel {
		return defaultSansStack
	}
	return f + ", " + defaultSansStack
}

func (a *App) showDensityHint(c *ui.Context, label string) {
	a.densityHint = label
	a.densityHintUntil = c.Now().Add(1400 * time.Millisecond)
	c.After(1450 * time.Millisecond)
}

func (a *App) showContrastHint(c *ui.Context, label string) {
	a.contrastHint = label
	a.contrastHintUntil = c.Now().Add(1400 * time.Millisecond)
	c.After(1450 * time.Millisecond)
}

// View renders the monochrome Typora + macOS native Rhythmic Reading interface.
func (a *App) View(c *ui.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.handleShortcuts(c)

	winW, winH := c.Size()
	if winW < 340 {
		winW = 340
	}
	if winH < 180 {
		winH = 180
	}

	sysDark := c.Theme().Dark
	pal := ResolvePalette(a.Prefs, sysDark)

	t := *c.Theme()
	t.Dark = pal.Dark
	t.Background = pal.PageBg
	t.Surface = pal.PillBg
	t.SurfaceHover = pal.PillHover
	t.SurfacePressed = pal.PillActive
	t.Border = pal.PillBorder
	t.Text = pal.Heading
	t.TextMuted = pal.Breadcrumb
	t.Accent = pal.Accent
	t.AccentText = pal.AccentText
	t.Selection = pal.AccentSoft
	t.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 8,
		ThumbWidth: 4,
		MinLength:  28,
		Thumb:      pal.Breadcrumb.Alpha(0.24),
		Hover:      pal.Breadcrumb.Alpha(0.50),
		Active:     pal.Breadcrumb.Alpha(0.72),
	}
	c.SetTheme(&t)

	const fullRailWidth = float32(72.0)

	// Clean single-surface root (OS native window provides the single rounded frame & shadow in Lookup mode!)
	root := ui.Box(c).Fill().Background(pal.PageBg).Font(a.activeFontStack())

	px, py, hasPtr := root.PointerPosition()
	pressed := root.PressedInside() && hasPtr

	if a.tocWidth < 150 {
		a.tocWidth = 216
	}
	maxTocW := winW - fullRailWidth - 48
	if maxTocW > 460 {
		maxTocW = 460
	}
	if maxTocW < 150 {
		maxTocW = 150
	}
	if a.tocWidth > maxTocW {
		a.tocWidth = maxTocW
	}
	if !a.hasTOC() {
		a.tocPinned = false
		a.tocHoverOpen = false
	}

	// Hover-preview TOC corridor maintenance:
	// Keeps the floating TOC visible while moving from the TOC button into the floating card,
	// and hides it immediately when moving elsewhere (unless pinned via click).
	if a.tocHoverOpen && !a.tocPinned && !a.tocResizing {
		if !hasPtr || !root.Hovered() {
			a.tocHoverOpen = false
		} else {
			inBtn := a.tocBtnBounds.W > 0 &&
				px >= a.tocBtnBounds.X-10 && px <= a.tocBtnBounds.X+a.tocBtnBounds.W+14 &&
				py >= a.tocBtnBounds.Y-10 && py <= a.tocBtnBounds.Y+a.tocBtnBounds.H+10
			inPanel := false
			inBridge := false
			if a.tocPanelBounds.W > 0 {
				inPanel = px >= a.tocPanelBounds.X-10 && px <= a.tocPanelBounds.X+a.tocPanelBounds.W+10 &&
					py >= a.tocPanelBounds.Y-10 && py <= a.tocPanelBounds.Y+a.tocPanelBounds.H+10
				minY := a.tocBtnBounds.Y
				if a.tocPanelBounds.Y < minY {
					minY = a.tocPanelBounds.Y
				}
				maxY := a.tocBtnBounds.Y + a.tocBtnBounds.H
				if pyEnd := a.tocPanelBounds.Y + a.tocPanelBounds.H; pyEnd > maxY {
					maxY = pyEnd
				}
				inBridge = px >= a.tocBtnBounds.X-6 && px <= a.tocPanelBounds.X+12 &&
					py >= minY-8 && py <= maxY+8
			} else {
				// First frame before tocPanelBounds is measured: keep open near left area
				inPanel = px <= fullRailWidth+a.tocWidth+24
			}
			if !inBtn && !inPanel && !inBridge {
				a.tocHoverOpen = false
			}
		}
	}

	// 1. Auto-hiding left capsule rail logic
	textLeft := a.textColBounds.X
	if textLeft < 48 {
		textLeft = 48
	}
	topGuardY := float32(44)
	if a.LookupMode {
		topGuardY = 48 // leave top-left permanent button area clear
	}
	if (!a.LookupMode && a.Doc == nil) || a.settingsOpen || a.tocHoverOpen {
		a.railShown = true
	} else {
		if pressed && !a.tocPinned {
			if px < textLeft && py > topGuardY {
				a.railClickedOpen = true
			} else if px >= fullRailWidth+16 {
				a.railClickedOpen = false
			}
		}
		// When TOC is docked on the left, narrow the rail reveal trigger to the very left 12px edge
		// so hovering/clicking TOC headings never accidentally pops the rail over them.
		hoverZone := float32(30)
		if a.tocPinned {
			hoverZone = 12
		}
		if a.railShown {
			hoverZone = fullRailWidth + 24
		}
		inLeftHover := root.Hovered() && hasPtr && px <= hoverZone && py > topGuardY
		if inLeftHover {
			a.railShown = true
		} else if !a.railClickedOpen {
			a.railShown = false
		}
	}

	// 2. Auto-hiding centered top URL/paste bar logic (Main window only)
	//    Rendered as an overlay that animates ONLY the top gradient fade mask — ZERO text movement!
	if a.LookupMode {
		a.topBarShown = false
	} else if a.Doc == nil || c.Focused(a.urlHandle) || strings.TrimSpace(a.urlInput) != "" {
		a.topBarShown = true
	} else {
		barBottom := float32(62)
		if a.topBarBounds.H > 0 {
			barBottom = a.topBarBounds.Y + a.topBarBounds.H + 14
		}
		if pressed {
			if py <= barBottom && px > fullRailWidth && px < winW-140 {
				a.topBarClickedOpen = true
			} else if py > barBottom {
				a.topBarClickedOpen = false
			}
		}
		topHoverZone := float32(32)
		if a.topBarShown {
			topHoverZone = barBottom
		}
		inTopHover := root.Hovered() && hasPtr && py <= topHoverZone && px > 48
		if inTopHover {
			a.topBarShown = true
		} else if !a.topBarClickedOpen {
			a.topBarShown = false
		}
	}

	targetRailW, targetRailAlpha := float32(0), float32(0)
	if a.railShown {
		targetRailW, targetRailAlpha = fullRailWidth, 1
	}
	railW := root.AnimateTo("railW", targetRailW, ui.Smooth)
	railAlpha := root.AnimateTo("railAlpha", targetRailAlpha, ui.Smooth)
	if railW < 0.5 {
		railW = 0
	}
	railAlpha = clamp01(railAlpha)

	targetTopAlpha := float32(0)
	if a.topBarShown {
		targetTopAlpha = 1
	}
	topBarAlpha := clamp01(root.AnimateTo("topBarAlpha", targetTopAlpha, ui.Smooth))

	// Auto-expand top input width smoothly when entering a long URL or multiline text
	isLongInput := strings.Contains(a.urlInput, "\n") || utf8.RuneCountInString(a.urlInput) >= 28
	targetInputW := float32(360)
	if isLongInput {
		targetInputW = 540
	}
	maxAvailInputW := winW - 210
	if maxAvailInputW < 220 {
		maxAvailInputW = 220
	}
	if targetInputW > maxAvailInputW {
		targetInputW = maxAvailInputW
	}
	inputBarW := root.AnimateTo("topInputW", targetInputW, ui.Smooth)

	targetDockedW := float32(0)
	if a.tocPinned && a.hasTOC() {
		targetDockedW = a.tocWidth
	}
	dockedW := root.AnimateTo("tocDockedW", targetDockedW, ui.Smooth)
	if dockedW < 0.5 {
		dockedW = 0
	}

	padX := float32(28)
	if a.LookupMode {
		padX = 24
	}
	availW := float64(winW-dockedW) - float64(2*padX)
	if availW < 260 {
		availW = 260
	}
	lay := engine.Layout(availW, float64(a.Prefs.FontZoom), a.Prefs.EffectiveMeasure())
	a.ensureComposed(lay.Columns)

	// Zero-shift sidebar geometry + docked Typora TOC clearance:
	// - When TOC is pinned on the left, the reading viewport starts cleanly after dockedW so
	//   the docked outline NEVER covers text.
	// - When the remaining viewport is wide enough that the naturally centered text column starts
	//   at or beyond fullRailWidth, the auto-hiding rail floats with 0.00px horizontal text drift.
	colW := float32(lay.Column)
	if maxInner := winW - dockedW - 2*padX; maxInner < colW {
		colW = maxInner
	}
	if colW < 0 {
		colW = 0
	}
	naturalLeft := dockedW + (winW-dockedW-colW)/2
	padLeft := dockedW + padX
	if !a.tocPinned && naturalLeft < fullRailWidth {
		targetPadLeft := padX
		if winW-fullRailWidth-padX <= colW {
			targetPadLeft = fullRailWidth
		} else {
			targetPadLeft = 2*fullRailWidth - (winW - padX - colW)
			if targetPadLeft < padX {
				targetPadLeft = padX
			}
			if targetPadLeft > fullRailWidth {
				targetPadLeft = fullRailWidth
			}
		}
		railFrac := railW / fullRailWidth
		padLeft = padX + (targetPadLeft-padX)*railFrac
	}

	root.Children(func() {
		// 1. Full-width main reading viewport (zero-shift fade mask + centered top bar overlay)
		a.renderReadingViewport(c, pal, lay, colW, winH, topBarAlpha, padLeft, padX, dockedW, inputBarW, isLongInput)

		// 2. Typora docked TOC sidebar (when pinned) — sits below the floating control rail
		if a.tocPinned && a.hasTOC() {
			a.renderTOCPanel(c, pal, 0, winH, maxTocW, true)
		}

		// 3. Auto-hiding, vertically scrollable macOS capsule rail floating on the left
		a.renderControlRail(c, pal, railW, railAlpha, fullRailWidth)

		// 4. Floating hover-preview TOC card (when hovering the TOC button while unpinned)
		if !a.tocPinned && a.tocHoverOpen && a.hasTOC() {
			a.renderTOCPanel(c, pal, fullRailWidth, winH, maxTocW, false)
		}

		if a.LookupMode {
			// Permanent Lookup controls: top-left open-in-main pill + top-right drag handle
			a.renderLookupChrome(c, pal)
		} else if a.Doc != nil {
			// Permanent top-right pill row: "清空" (left) + optional "默认方式打开" (when file/URL open)
			a.renderMainTopRightPills(c, pal)
		} else {
			// Start page: right-aligned "打开文件" pill matching active document chrome
			a.renderStartTopRightPill(c, pal)
		}
		// Always-visible bottom-right resize grip on BOTH Main App and Lookup Popup
		a.renderCornerResizeGrip(c, pal)

		// Top-most transient density/contrast level badges (never clipped by railScroller or covered by text!)
		a.renderRailHints(c, pal, railAlpha)
	})
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (a *App) handleShortcuts(c *ui.Context) {
	if a.recordingHotkey {
		return
	}

	if c.Shortcut(0, ui.KeyEscape) {
		if a.settingsOpen {
			a.settingsOpen = false
			return
		}
		if a.tocHoverOpen {
			a.tocHoverOpen = false
			return
		}
		if a.CB.OnCloseWindow != nil {
			go a.CB.OnCloseWindow()
		}
		return
	}

	if c.FocusTakesText() {
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyO) && a.CB.OnOpenDialog != nil {
		go a.CB.OnOpenDialog()
	}
	if c.Shortcut(ui.Cmd, ui.KeyV) && !a.LookupMode {
		clip := strings.TrimSpace(c.ReadClipboard())
		if clip != "" {
			if a.CB.OnPasteSubmit != nil {
				go a.CB.OnPasteSubmit(clip)
			} else if d, err := doc.LoadPasted(clip, "", ""); err == nil {
				a.SetDocument(d)
			}
		}
	}
	if c.Shortcut(ui.Alt, ui.KeyLeft) || c.Shortcut(ui.Cmd, ui.KeyBracketLeft) {
		a.GoBack()
	}
	if c.Shortcut(ui.Cmd, ui.KeyEqual) {
		a.stepZoom(1)
	}
	if c.Shortcut(ui.Cmd, ui.KeyMinus) {
		a.stepZoom(-1)
	}
	if c.Shortcut(ui.Cmd, ui.Key0) {
		a.Prefs.FontZoom = 0
		a.savePrefs()
	}
	if c.Shortcut(0, ui.KeyR) {
		a.Prefs.Rapid = !a.Prefs.Rapid
		a.compKey = ""
		a.savePrefs()
	}
	if c.Shortcut(0, ui.KeyBracketLeft) {
		a.stepDensity(c, -1)
	}
	if c.Shortcut(0, ui.KeyBracketRight) {
		a.stepDensity(c, 1)
	}
}

func (a *App) stepZoom(delta int) {
	a.Prefs.FontZoom += delta
	a.Prefs.Clamp()
	a.savePrefs()
}

func (a *App) stepDensity(c *ui.Context, delta int) {
	if !a.Prefs.Rapid && delta > 0 {
		a.Prefs.Rapid = true
	} else {
		a.Prefs.Density += delta
	}
	a.Prefs.Clamp()
	a.compKey = ""
	a.savePrefs()
	a.showDensityHint(c, DensityShort[a.Prefs.Density])
}

func (a *App) resetDensity(c *ui.Context) {
	a.Prefs.Rapid = true
	a.Prefs.Density = prefs.DefaultDensity
	a.compKey = ""
	a.savePrefs()
	a.showDensityHint(c, "默认 "+DensityShort[a.Prefs.Density])
}

func (a *App) stepContrast(c *ui.Context, delta int) {
	a.Prefs.Contrast += delta
	a.Prefs.Clamp()
	a.savePrefs()
	a.showContrastHint(c, ContrastShort[a.Prefs.Contrast])
}

func (a *App) resetContrast(c *ui.Context) {
	a.Prefs.Contrast = prefs.DefaultContrast
	a.savePrefs()
	a.showContrastHint(c, "默认 "+ContrastShort[a.Prefs.Contrast])
}

func macShadows(dark bool) (inset, key, ambient ui.Color) {
	if dark {
		return ui.RGBA(255, 255, 255, 0.11), ui.RGBA(0, 0, 0, 0.36), ui.RGBA(0, 0, 0, 0.24)
	}
	return ui.RGBA(255, 255, 255, 0.92), ui.RGBA(0, 0, 0, 0.06), ui.RGBA(0, 0, 0, 0.07)
}

func (a *App) macPillChrome(e ui.Element, pal Palette) ui.Element {
	inset, keyShadow, ambientShadow := macShadows(pal.Dark)
	return e.Radius(999).
		Background(pal.PillBg).
		Border(1, pal.PillBorder).
		Shadow(0, 1, 2, 0, keyShadow).
		Shadow(0, 4, 12, -2, ambientShadow).
		InsetShadow(0, 1, 0, 0, inset)
}

func (a *App) renderStartTopRightPill(c *ui.Context, pal Palette) {
	openBtn := a.macPillChrome(ui.ButtonBase(c), pal).
		Absolute().Top(10).Right(16).
		Height(30).
		Padding(0, 12).
		Center().
		Cursor(ui.CursorPointer)
	if openBtn.Hovered() {
		openBtn.Background(pal.PillHover)
	}
	openBtn.Children(func() {
		ui.Text(c, "打开文件").FontSize(12).FontWeight(500).TextColor(pal.PillText)
	})
	if openBtn.Clicked() && a.CB.OnOpenDialog != nil {
		go a.CB.OnOpenDialog()
	}
}

func (a *App) renderMainTopRightPills(c *ui.Context, pal Palette) {
	ui.Row(c).Absolute().Top(10).Right(16).AlignItems(ui.Center).Gap(8).Children(func() {
		clearBtn := a.macPillChrome(ui.ButtonBase(c), pal).
			Height(30).
			Padding(0, 12).
			Center().
			Cursor(ui.CursorPointer)
		if clearBtn.Hovered() {
			clearBtn.Background(pal.PillHover)
		}
		clearBtn.Children(func() {
			ui.Text(c, "清空").FontSize(12).FontWeight(500).TextColor(pal.PillText)
		})
		if clearBtn.Clicked() {
			a.clearDocumentLocked()
			if a.CB.OnTitleChange != nil {
				go a.CB.OnTitleChange("Rhythmic Reading")
			}
		}

		if a.Doc != nil && a.Doc.SourcePath != "" {
			openBtn := a.macPillChrome(ui.ButtonBase(c), pal).
				Height(30).
				Padding(0, 12).
				Center().
				Cursor(ui.CursorPointer)
			if openBtn.Hovered() {
				openBtn.Background(pal.PillHover)
			}
			openBtn.Children(func() {
				ui.Text(c, "默认方式打开").FontSize(12).FontWeight(500).TextColor(pal.PillText)
			})
			if openBtn.Clicked() && a.CB.OnOpenDefault != nil {
				src := a.Doc.SourcePath
				go a.CB.OnOpenDefault(src)
			}
		}
	})
}

// renderLookupChrome draws the permanent top controls of the Lookup popup:
// 1. Top-left: "在 Rhythmic Reading 中打开" macOS pill
// 2. Top-right: generous hold-to-drag macOS pill handle (native DragWindow)
func (a *App) renderLookupChrome(c *ui.Context, pal Palette) {
	openBtn := a.macPillChrome(ui.ButtonBase(c), pal).
		Absolute().Top(10).Left(14).
		Height(28).
		Padding(0, 12).
		Center().
		Cursor(ui.CursorPointer)
	if openBtn.Hovered() {
		openBtn.Background(pal.PillHover)
	}
	openBtn.Children(func() {
		ui.Text(c, "在 Rhythmic Reading 中打开").FontSize(11.5).FontWeight(500).TextColor(pal.PillText)
	})
	if openBtn.Clicked() && a.CB.OnPromoteToMain != nil && a.Doc != nil {
		d := a.Doc
		go a.CB.OnPromoteToMain(d)
	}

	dragHandle := a.macPillChrome(ui.Row(c), pal).
		Absolute().Top(10).Right(14).
		Size(64, 28).
		Center().
		DragWindow().
		Cursor(ui.CursorGrab).
		Tooltip("按住拖动弹窗")
	if dragHandle.Hovered() {
		dragHandle.Background(pal.PillHover)
	}
	dragHandle.Children(func() {
		ui.Icon(c, dragGripIcon).Size(22, 11).TextColor(pal.PillMuted)
	})
}

// renderCornerResizeGrip draws an always-visible diagonal resize handle in the bottom-right
// corner for both the Main App window and the Lookup popup.
func (a *App) renderCornerResizeGrip(c *ui.Context, pal Palette) {
	grip := ui.Box(c).
		Absolute().Bottom(4).Right(4).
		Size(26, 26).
		Radius(8).
		Center().
		Cursor(ui.CursorResizeNWSE).
		Tooltip("拖动调整大小").
		HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button == 0 {
					a.resizingPopup = true
					if a.CB.OnResizeStart != nil {
						a.CB.OnResizeStart()
					}
					return true
				}
			case ui.InputPointerMove:
				if a.resizingPopup && a.CB.OnResizeDrag != nil {
					a.CB.OnResizeDrag()
					return true
				}
			case ui.InputPointerUp:
				if a.resizingPopup {
					a.resizingPopup = false
					if a.CB.OnResizeEnd != nil {
						a.CB.OnResizeEnd()
					}
					return true
				}
			}
			return false
		})
	if grip.Hovered() || a.resizingPopup {
		grip.Background(pal.PillHover)
	}
	grip.Children(func() {
		ui.Icon(c, resizeGripIcon).Size(14, 14).TextColor(pal.PillMuted)
	})
}

// renderControlRail builds the auto-hiding, vertically scrollable macOS-native floating capsule rail.
func (a *App) renderControlRail(c *ui.Context, pal Palette, railW, railAlpha, fullW float32) {
	if railW <= 0.5 && !a.settingsOpen {
		return
	}
	insetHighlight, keyShadow, ambientShadow := macShadows(pal.Dark)

	macCapsule := func(e ui.Element) ui.Element {
		return e.Width(40).Radius(999).
			Background(pal.PillBg).
			Border(1, pal.PillBorder).
			Shadow(0, 1, 2, 0, keyShadow).
			Shadow(0, 4, 14, -2, ambientShadow).
			InsetShadow(0, 1, 0, 0, insetHighlight).
			AlignItems(ui.Center)
	}

	slideX := railW - fullW
	padTop := float32(44)
	railTopMargin := float32(0)
	if a.LookupMode {
		railTopMargin = 46 // stay cleanly below the top-left permanent pill
		padTop = 6
	}

	ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Width(railW).PaddingTop(railTopMargin).Children(func() {
		// Scrollable rail container: wheel-scrollable on short windows, scrollbar hidden at rest!
		railScroller := ui.Scroll(c).
			Width(fullW).
			FillHeight().
			TrackScroll(&a.railScroll).
			ScrollbarStyle(ui.ScrollbarStyle{
				TrackWidth: 4,
				ThumbWidth: 2,
				MinLength:  20,
				Thumb:      ui.Transparent,
				Hover:      pal.Breadcrumb.Alpha(0.28),
				Active:     pal.Breadcrumb.Alpha(0.50),
			}).
			Translate(slideX, 0).
			Opacity(railAlpha)
		if railAlpha < 0.15 && !a.settingsOpen {
			railScroller.IgnoreInput(true)
		}
		railScroller.Children(func() {
			ui.Column(c).
				Width(fullW).
				AlignItems(ui.Center).
				PaddingTop(padTop).
				PaddingBottom(20).
				Gap(11).
				Children(func() {
					// Capsule 1: A+ / A−
					macCapsule(ui.Column(c)).PaddingY(4).Gap(2).Children(func() {
						a.railIconBtn(c, "A+", "放大字号", pal, 13.5, 600, a.Prefs.FontZoom >= 12, func() {
							a.stepZoom(1)
						})
						ui.Box(c).Width(22).Height(1).Background(pal.RuleColor)
						a.railIconBtn(c, "A−", "缩小字号", pal, 13.5, 600, a.Prefs.FontZoom <= -4, func() {
							a.stepZoom(-1)
						})
					})

					// Capsule 2: + / 密度 / −
					dCap := macCapsule(ui.Column(c)).PaddingY(4).Gap(1)
					dCap.Children(func() {
						a.railIconBtn(c, "+", "增加密度", pal, 15, 500, a.Prefs.Rapid && a.Prefs.Density >= 4, func() {
							a.stepDensity(c, 1)
						})
						lbl := ui.ButtonBase(c).Size(32, 22).Radius(999).Center().Cursor(ui.CursorPointer).Tooltip("点击恢复默认密度")
						if lbl.Hovered() {
							lbl.Background(pal.PillHover)
						}
						txtCol := pal.PillText
						if !a.Prefs.Rapid {
							txtCol = pal.PillMuted
						}
						lbl.Children(func() {
							ui.Text(c, "密度").FontSize(11).FontWeight(500).TextColor(txtCol)
						})
						if lbl.Clicked() {
							a.resetDensity(c)
						}
						a.railIconBtn(c, "−", "降低密度", pal, 15, 500, !a.Prefs.Rapid || a.Prefs.Density <= 0, func() {
							a.stepDensity(c, -1)
						})
					})
					if b := dCap.Bounds(); b.H > 0 {
						a.densityCapsuleBounds = b
					}

					// Capsule 3: + / 对比 / −
					cCap := macCapsule(ui.Column(c)).PaddingY(4).Gap(1)
					cCap.Children(func() {
						a.railIconBtn(c, "+", "增强对比", pal, 15, 500, a.Prefs.Contrast >= 3, func() {
							a.stepContrast(c, 1)
						})
						lbl := ui.ButtonBase(c).Size(32, 22).Radius(999).Center().Cursor(ui.CursorPointer).Tooltip("点击恢复默认对比")
						if lbl.Hovered() {
							lbl.Background(pal.PillHover)
						}
						lbl.Children(func() {
							ui.Text(c, "对比").FontSize(11).FontWeight(500).TextColor(pal.PillText)
						})
						if lbl.Clicked() {
							a.resetContrast(c)
						}
						a.railIconBtn(c, "−", "减弱对比", pal, 15, 500, a.Prefs.Contrast <= 0, func() {
							a.stepContrast(c, -1)
						})
					})
					if b := cCap.Bounds(); b.H > 0 {
						a.contrastCapsuleBounds = b
					}

					// Circle 4: Minimalist vector gear icon
					settingsBtn := ui.ButtonBase(c).Size(40, 40).Radius(999).Center().
						Background(pal.PillBg).
						Border(1, pal.PillBorder).
						Shadow(0, 1, 2, 0, keyShadow).
						Shadow(0, 4, 14, -2, ambientShadow).
						InsetShadow(0, 1, 0, 0, insetHighlight).
						Cursor(ui.CursorPointer).
						Label("设置").
						Tooltip("设置")
					if settingsBtn.Hovered() || a.settingsOpen {
						settingsBtn.Background(pal.PillHover)
					}
					settingsBtn.Children(func() {
						ui.Icon(c, gearIcon).Size(17, 17).TextColor(pal.PillText)
					})
					if settingsBtn.Clicked() {
						a.settingsOpen = !a.settingsOpen
						if a.settingsOpen {
							a.tocHoverOpen = false
							a.ensureFontOptions(c)
						} else {
							a.recordingHotkey = false
						}
					}

					ui.PopoverBase(c, settingsBtn, &a.settingsOpen, func(panel ui.Element) {
						panel.AttachTo(settingsBtn, ui.AnchorRight, ui.AnchorLeft).
							MarginLeft(12).
							Width(264).
							MaxHeight(508).
							Radius(12).
							Background(pal.PopoverBg).
							Border(1, pal.PillBorder).
							Shadow(0, 2, 6, 0, keyShadow).
							Shadow(0, 12, 32, -4, ambientShadow).
							InsetShadow(0, 1, 0, 0, insetHighlight).
							Padding(12)
						a.renderSettingsPopover(c, pal)
					})
					if !a.settingsOpen {
						a.recordingHotkey = false
					}

					// Circle 5 (conditional): Outline / TOC button — hover previews floating TOC, click pins/unpins Typora sidebar
					if a.hasTOC() {
						tip := "悬停预览目录，点击常驻"
						if a.tocPinned {
							tip = "收起常驻目录"
						}
						tocBtn := ui.ButtonBase(c).Size(40, 40).Radius(999).Center().
							Background(pal.PillBg).
							Border(1, pal.PillBorder).
							Shadow(0, 1, 2, 0, keyShadow).
							Shadow(0, 4, 14, -2, ambientShadow).
							InsetShadow(0, 1, 0, 0, insetHighlight).
							Cursor(ui.CursorPointer).
							Label("目录").
							Tooltip(tip)
						if a.tocPinned {
							tocBtn.Background(pal.AccentSoft).Border(1, pal.Accent.Alpha(0.45))
						} else if tocBtn.Hovered() || a.tocHoverOpen {
							tocBtn.Background(pal.PillHover)
						}
						tocBtn.Children(func() {
							col := pal.PillText
							if a.tocPinned {
								col = pal.Heading
							}
							ui.Icon(c, tocIcon).Size(17, 17).TextColor(col)
						})
						if b := tocBtn.Bounds(); b.W > 0 {
							a.tocBtnBounds = b
						}
						if tocBtn.Hovered() && !a.tocPinned && !a.settingsOpen {
							a.tocHoverOpen = true
						}
						if tocBtn.Clicked() {
							a.tocPinned = !a.tocPinned
							a.tocHoverOpen = false
							a.railClickedOpen = false
							if a.tocPinned {
								a.settingsOpen = false
								a.recordingHotkey = false
							}
						}
					}
				})
		})
	})
}

// renderTOCPanel renders the Typora-style narrow, non-wrapping, user-resizable outline panel.
//   - pinned == false: floating hover-preview card beside the rail (click heading -> jump & hide)
//   - pinned == true:  Typora-style full-height docked left sidebar (stays open until unpinned)
//
// Heading tiers mirror Rhythmic Reading's 3-tier emphasis typography (Lead / Minor / Body)
// paired with progressive indentation and subtle muted dot markers for sub-levels.
func (a *App) renderTOCPanel(c *ui.Context, pal Palette, railW, winH, maxTocW float32, pinned bool) {
	if a.Doc == nil || len(a.Doc.Headings) < 2 {
		return
	}
	insetHighlight, keyShadow, ambientShadow := macShadows(pal.Dark)

	minLevel := 6
	for _, h := range a.Doc.Headings {
		if h.Level < minLevel {
			minLevel = h.Level
		}
	}

	var panel ui.Element
	var scrollMaxH float32
	if pinned {
		topPad := float32(14)
		if a.LookupMode {
			topPad = 48
		}
		scrollMaxH = winH - topPad - 8
		if scrollMaxH < 120 {
			scrollMaxH = 120
		}
		panel = ui.Box(c).
			Absolute().
			Top(0).
			Bottom(0).
			Left(0).
			Width(a.tocWidth).
			PaddingTop(topPad).
			Background(pal.PageBg).
			BorderWidth(0, 1, 0, 0).
			BorderColor(pal.RuleColor).
			Label("目录面板")
	} else {
		topY := float32(52)
		if a.LookupMode {
			topY = 48
		}
		maxH := winH - topY - 24
		if maxH < 140 {
			maxH = 140
		}
		scrollMaxH = maxH - 2
		panel = ui.Box(c).
			Absolute().
			Top(topY).
			Left(railW + 8).
			Width(a.tocWidth).
			MaxHeight(maxH).
			Radius(12).
			Background(pal.PopoverBg).
			Border(1, pal.PillBorder).
			Shadow(0, 2, 6, 0, keyShadow).
			Shadow(0, 12, 32, -4, ambientShadow).
			InsetShadow(0, 1, 0, 0, insetHighlight).
			Label("目录面板")
	}

	panel.Children(func() {
		ui.Scroll(c).
			FillWidth().
			MaxHeight(scrollMaxH).
			TrackScroll(&a.tocScroll).
			ScrollbarStyle(ui.ScrollbarStyle{
				TrackWidth: 5,
				ThumbWidth: 3,
				MinLength:  24,
				Thumb:      pal.Breadcrumb.Alpha(0.22),
				Hover:      pal.Breadcrumb.Alpha(0.45),
				Active:     pal.Breadcrumb.Alpha(0.68),
			}).
			Children(func() {
				padL := float32(8)
				if pinned {
					padL = 14 // keep headings safely past the 12px left rail hover zone
				}
				ui.Column(c).FillWidth().Padding(8, 8, 12, padL).Gap(2).Children(func() {
					for i, h := range a.Doc.Headings {
						hid := i + 1
						depth := h.Level - minLevel
						if depth < 0 {
							depth = 0
						}
						if depth > 4 {
							depth = 4
						}
						indent := float32(8 + depth*12)
						active := a.activeHeadingID == hid || (a.activeHeadingID == 0 && i == 0)

						item := ui.ButtonBase(c).
							Key(fmt.Sprintf("toc-%d", hid)).
							FillWidth().
							Padding(5, 8, 5, indent).
							Radius(7).
							Justify(ui.Start).
							AlignItems(ui.Center).
							Cursor(ui.CursorPointer)
						if active {
							item.Background(pal.AccentSoft)
						} else if item.Hovered() {
							item.Background(pal.PillHover)
						}

						// Mirror Rhythmic Reading's 3-tier emphasis font design (Lead / Minor / Body)
						var (
							fw  int
							fs  float32
							col ui.Color
						)
						switch {
						case depth == 0:
							fw = pal.LeadWeight
							fs = 12.5
							col = pal.Lead
						case depth == 1:
							fw = pal.MinorWeight
							fs = 12
							col = pal.Minor
						default:
							fw = pal.BodyWeight
							fs = 11.5
							col = pal.Body
						}

						item.Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
								if depth > 0 {
									dotSize := float32(3.5)
									if depth >= 2 {
										dotSize = 3
									}
									ui.Box(c).Size(dotSize, dotSize).Radius(999).Background(pal.MarkerColor).Shrink(0)
								}
								ui.Text(c, h.Title).
									Grow(1).
									SingleLine().
									FontSize(fs).
									FontWeight(fw).
									TextColor(col)
							})
						})
						if item.Clicked() {
							a.activeHeadingID = hid
							a.currentCrumb = h.Breadcrumb
							if y, ok := a.headingY[hid]; ok {
								target := y - 64
								if target < 0 {
									target = 0
								}
								a.scroll.Y = target
							}
							if !pinned {
								a.tocHoverOpen = false
							}
						}
					}
				})
			})

		// Right-edge drag handle for manually adjusting TOC panel width
		edge := ui.Box(c).
			Absolute().
			Right(-3).
			Top(8).
			Bottom(8).
			Width(7).
			Center().
			Cursor(ui.CursorResizeEW).
			Label("调整目录宽度")
		dx, _, held := edge.Dragged()
		a.tocResizing = held
		if held && dx != 0 {
			nw := a.tocWidth + dx
			if nw < 150 {
				nw = 150
			}
			if nw > maxTocW {
				nw = maxTocW
			}
			a.tocWidth = nw
		}
		if edge.Hovered() || held {
			edge.Children(func() {
				ui.Box(c).Width(2).Height(28).Radius(999).Background(pal.Breadcrumb.Alpha(0.45))
			})
		}
	})
	if b := panel.Bounds(); b.W > 0 {
		a.tocPanelBounds = b
	}
}

func (a *App) renderRailHints(c *ui.Context, pal Palette, railAlpha float32) {
	now := c.Now()
	renderBadge := func(label string, b ui.Rect) {
		if label == "" {
			return
		}
		left := float32(64)
		top := float32(140)
		if b.H > 0 && railAlpha > 0.15 {
			left = b.X + b.W + 8
			top = b.Y + (b.H-22)/2
		} else {
			left = 16
			top = 56
		}
		a.macPillChrome(ui.Box(c), pal).
			Absolute().
			Left(left).
			Top(top).
			Height(22).
			Padding(0, 8).
			Center().
			PassThrough().
			Children(func() {
				ui.Text(c, label).
					FontSize(11).
					FontWeight(500).
					TextColor(pal.PillText).
					NoWrap()
			})
	}
	if a.densityHint != "" && now.Before(a.densityHintUntil) {
		renderBadge(a.densityHint, a.densityCapsuleBounds)
	}
	if a.contrastHint != "" && now.Before(a.contrastHintUntil) {
		renderBadge(a.contrastHint, a.contrastCapsuleBounds)
	}
}

func (a *App) railIconBtn(c *ui.Context, label, tip string, pal Palette, size float32, weight int, disabled bool, onClick func()) {
	btn := ui.ButtonBase(c).Size(30, 30).Radius(999).Center().Tooltip(tip)
	if !disabled {
		btn.Cursor(ui.CursorPointer)
		if btn.Hovered() {
			btn.Background(pal.PillHover)
		}
	}
	col := pal.PillText
	if disabled {
		col = pal.PillMuted.Alpha(0.35)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(size).FontWeight(weight).TextColor(col)
	})
	if !disabled && btn.Clicked() {
		onClick()
	}
}

// renderReadingViewport keeps the Scroll container permanently full-height at Y=0 so revealing
// the centered top URL bar NEVER shifts a single pixel of text (at any scroll position!).
// Instead, the top fade mask dynamically glides downward behind the appearing top bar!
func (a *App) renderReadingViewport(c *ui.Context, pal Palette, lay engine.LayoutSpec, colW, winH, topBarAlpha, padLeft, padRight, dockedW, inputBarW float32, isLongInput bool) {
	prevCrumb := a.currentCrumb
	a.updateCurrentHeading()

	// Compute smooth GPU fade mask stops:
	// - Resting (topBarAlpha=0): subtle fade from 0px..34px (or 42px..72px in Lookup mode below top pills)
	// - Top bar visible (topBarAlpha=1): solid transparent from 0..42px behind the bar, fading in 42px..80px!
	fadeColor := ui.RGB(0, 0, 0)
	var fadeStops []ui.GradientStop
	if a.LookupMode {
		s0 := clampStop(34 / winH)
		s1 := clampStop(64 / winH)
		fadeStops = []ui.GradientStop{
			{Color: ui.Transparent, At: 0.0},
			{Color: ui.Transparent, At: s0},
			{Color: fadeColor, At: s1},
			{Color: fadeColor, At: 0.89},
			{Color: ui.Transparent, At: 1.0},
		}
	} else {
		solidTopPx := 40.0 * topBarAlpha
		fadeEndPx := 34.0 + 44.0*topBarAlpha
		s0 := clampStop(solidTopPx / winH)
		s1 := clampStop(fadeEndPx / winH)
		if s1 <= s0+0.01 {
			s1 = clampStop(s0 + 0.05)
		}
		if s0 > 0.002 {
			fadeStops = []ui.GradientStop{
				{Color: ui.Transparent, At: 0.0},
				{Color: ui.Transparent, At: s0},
				{Color: fadeColor, At: s1},
				{Color: fadeColor, At: 0.915},
				{Color: ui.Transparent, At: 1.0},
			}
		} else {
			fadeStops = []ui.GradientStop{
				{Color: ui.Transparent, At: 0.0},
				{Color: fadeColor, At: s1},
				{Color: fadeColor, At: 0.915},
				{Color: ui.Transparent, At: 1.0},
			}
		}
	}

	// Fixed, immutable PaddingTop -> text NEVER moves vertically when top bar reveals/hides!
	const fixedPadTop = float32(62)
	padTop := fixedPadTop
	if a.LookupMode {
		padTop = 52
	}

	ui.Box(c).Fill().Children(func() {
		scrollEl := ui.Scroll(c).
			Fill().
			TrackScroll(&a.scroll).
			MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: fadeStops})
		if sb := scrollEl.Bounds(); sb.H > 0 {
			a.viewportTopY = sb.Y
		}

		scrollEl.Children(func() {
			ui.Column(c).
				FillWidth().
				AlignItems(ui.Center).
				PaddingTop(padTop).
				PaddingBottom(110).
				PaddingRight(padRight).
				PaddingLeft(padLeft).
				Children(func() {
					col := ui.Column(c).
						FillWidth().
						MaxWidth(float32(lay.Column)).
						Selectable().
						Gap(float32(lay.Size * lay.Paragraph * 0.88))

					col.Children(func() {
						if a.statusBanner != "" {
							ui.Row(c).Padding(8, 12).Radius(8).Background(pal.AccentSoft).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
								ui.Text(c, a.statusBanner).FontSize(12.5).TextColor(pal.Heading)
								if ui.ButtonBase(c).Padding(2, 6).Radius(6).Cursor(ui.CursorPointer).Children(func() {
									ui.Text(c, "×").FontSize(13).TextColor(pal.Breadcrumb)
								}).Clicked() {
									a.statusBanner = ""
								}
							})
						}

						if a.Doc == nil || len(a.Doc.Blocks) == 0 {
							if !a.LookupMode && a.statusBanner == "" {
								ui.Box(c).FillWidth().PaddingTop(148).Center().Children(func() {
									ui.Text(c, "拖入文件，或在上方输入网址、粘贴文本开始阅读").
										FontSize(12).
										FontWeight(400).
										TextColor(pal.Breadcrumb.Alpha(0.72)).
										TextAlign(ui.Center)
								})
							}
							return
						}

						for idx, blk := range a.Doc.Blocks {
							a.renderBlock(c, idx, blk, pal, lay, colW)
						}
					})
					if b := col.Bounds(); b.W > 0 {
						a.textColBounds = b
					}
				})
		})

		// Top-left subtle H1/H2/H3 breadcrumb (ONLY when document has headings & top bar is hidden)
		if !a.LookupMode && a.Doc != nil && len(a.Doc.Headings) > 0 && prevCrumb != "" && topBarAlpha < 0.5 {
			ui.Text(c, prevCrumb).
				Absolute().Top(14).Left(dockedW + 14).
				MaxWidthPercent(62).
				FontSize(12).
				FontWeight(400).
				TextColor(pal.Breadcrumb).
				Opacity(1 - topBarAlpha*2).
				SingleLine().
				PassThrough()
		}

		// Centered auto-hiding top URL / multiline text composer overlay (ZERO text shift!)
		if !a.LookupMode && topBarAlpha > 0.02 {
			slideY := -10 * (1 - topBarAlpha)
			hasText := strings.TrimSpace(a.urlInput) != ""
			inputRadius := float32(15)
			if isLongInput {
				inputRadius = 12
			}
			bar := ui.Row(c).
				Absolute().Top(10).Left(0).Right(0).
				AlignItems(ui.Start).
				Justify(ui.Center).
				PaddingLeft(76).
				PaddingRight(112).
				Translate(0, slideY).
				Opacity(topBarAlpha)
			if topBarAlpha < 0.2 {
				bar.IgnoreInput(true)
			}
			bar.Children(func() {
				composer := ui.Row(c).Width(inputBarW).MaxWidthPercent(96).AlignItems(ui.End).Gap(6)
				composer.Children(func() {
					borderCol := pal.PillBorder
					if c.Focused(a.urlHandle) {
						borderCol = pal.Accent.Alpha(0.45)
					}
					inp := ui.TextAreaBase(c, &a.urlInput).
						Bind(&a.urlHandle).
						Grow(1).
						Lines(1, 8).
						FontSize(12.5).
						LineHeight(1.45).
						Padding(6, 12).
						Radius(inputRadius).
						Background(pal.InputBg).
						Border(1, borderCol).
						TextColor(pal.Heading).
						Placeholder("输入网址或粘贴文本").
						Label("输入网址或粘贴文本").
						OnTextKey(func(k ui.TextKey) bool {
							if k.Key != ui.KeyEnter {
								return false
							}
							// Cmd/Ctrl+Enter always submits immediately
							if k.Mods&ui.Cmd != 0 || k.Mods&ui.Ctrl != 0 {
								a.submitTopInput()
								return true
							}
							// Plain Enter submits when input is a single-line URL; otherwise inserts a real newline!
							if k.Mods == 0 {
								tr := strings.TrimSpace(a.urlInput)
								if !strings.ContainsAny(tr, "\r\n ") && (strings.HasPrefix(tr, "http://") || strings.HasPrefix(tr, "https://")) {
									a.submitTopInput()
									return true
								}
							}
							return false
						})
					_ = inp

					// Restrained monochrome circular SVG checkmark button (submit without pressing Enter)
					confirmBtn := a.macPillChrome(ui.ButtonBase(c), pal).
						Size(30, 30).
						Center().
						Shrink(0).
						Label("确认阅读").
						Tooltip("开始阅读")
					iconCol := pal.PillMuted.Alpha(0.42)
					if hasText {
						iconCol = pal.Heading
						confirmBtn.Cursor(ui.CursorPointer)
						if confirmBtn.Hovered() {
							confirmBtn.Background(pal.PillHover)
						}
					}
					confirmBtn.Children(func() {
						ui.Icon(c, checkIcon).Size(14, 14).TextColor(iconCol)
					})
					if hasText && confirmBtn.Clicked() {
						a.submitTopInput()
					}
				})
				if b := composer.Bounds(); b.H > 0 {
					a.topBarBounds = b
				}
			})
		}
	})

	if a.currentCrumb != prevCrumb {
		c.Invalidate()
	}
}

func clampStop(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 0.45 {
		return 0.45
	}
	return v
}

func (a *App) submitTopInput() {
	txt := strings.TrimSpace(a.urlInput)
	if txt == "" {
		return
	}
	a.urlInput = ""
	a.topBarClickedOpen = false
	if a.CB.OnPasteSubmit != nil {
		go a.CB.OnPasteSubmit(txt)
	} else if d, err := doc.LoadPasted(txt, "", ""); err == nil {
		a.SetDocument(d)
	}
}

func (a *App) updateCurrentHeading() {
	if a.Doc == nil || len(a.Doc.Headings) == 0 {
		a.currentCrumb = ""
		return
	}
	a.currentCrumb = a.Doc.Headings[0].Breadcrumb
}

func (a *App) renderPiecesRichText(c *ui.Context, pieces []StyledPiece, baseSize, lineH, track float32) ui.Element {
	hasLink := false
	for _, pc := range pieces {
		if pc.Link != "" {
			hasLink = true
			break
		}
	}
	if !hasLink {
		var flat []ui.Span
		for _, pc := range pieces {
			flat = append(flat, pc.Spans...)
		}
		return ui.RichText(c, flat...).
			FontSize(baseSize).
			LineHeight(lineH).
			LetterSpacing(track).
			FontFeatures("chws").
			Pretty()
	}

	return ui.RichText(c).
		FontSize(baseSize).
		LineHeight(lineH).
		LetterSpacing(track).
		FontFeatures("chws").
		Pretty().
		Children(func() {
			for _, pc := range pieces {
				if pc.Link == "" {
					ui.RichText(c, pc.Spans...)
					continue
				}
				u := pc.Link
				linkEl := ui.RichText(c, pc.Spans...).Cursor(ui.CursorPointer)
				if linkEl.Clicked() {
					if c.Modifiers()&ui.Cmd != 0 || a.CB.OnOpenLink == nil {
						c.OpenURL(u)
					} else {
						go a.CB.OnOpenLink(u)
					}
				}
			}
		})
}

func (a *App) alignedPiecesForBlock(idx int, blk doc.Block, pal Palette, fontSize, lineH, track, blockW float32) []StyledPiece {
	fontStack := a.activeFontStack()
	cacheKey := fmt.Sprintf("%s|%.1f|%.1f|%.3f|%s|%v|%d|%d|%d|%d",
		a.compKey, blockW, fontSize, track, fontStack, pal.Dark, a.Prefs.Contrast, pal.BodyWeight, pal.MinorWeight, pal.LeadWeight)
	if a.alignedKey != cacheKey || a.alignedCache == nil {
		a.alignedKey = cacheKey
		a.alignedCache = make(map[int][]StyledPiece)
	}
	if cached, ok := a.alignedCache[idx]; ok {
		return cached
	}
	comp := a.composedForBlock(idx, blk.Text)
	pieces := BuildRhythmicPieces(blk, comp, pal, a.Prefs.Rapid, fontSize)
	pieces = OptimizePiecesAlignment(pieces, blockW, fontSize, lineH, track, fontStack)
	a.alignedCache[idx] = pieces
	return pieces
}

func (a *App) renderBlock(c *ui.Context, idx int, blk doc.Block, pal Palette, lay engine.LayoutSpec, colW float32) {
	baseSize := float32(lay.Size)
	lineH := float32(lay.Leading)
	track := float32(lay.Size * lay.Tracking)

	switch blk.Kind {
	case doc.BlockHeading:
		var hSize float32
		var topPad float32
		var weight int
		switch blk.Level {
		case 1:
			hSize = baseSize * 1.48
			topPad = 10
			weight = 700
		case 2:
			hSize = baseSize * 1.24
			topPad = 22
			weight = 700
		case 3:
			hSize = baseSize * 1.08
			topPad = 16
			weight = 600
		default:
			hSize = baseSize * 1.02
			topPad = 12
			weight = 600
		}
		if idx == 0 {
			topPad = 0
		}

		box := ui.Box(c).Key(fmt.Sprintf("h-%d", idx)).FillWidth().MarginTop(topPad)
		if blk.Level == 1 {
			box.PaddingBottom(10).BorderWidth(0, 0, 1, 0).BorderColor(pal.RuleColor)
		}
		box.Children(func() {
			ui.Text(c, blk.Text).
				FontSize(hSize).
				FontWeight(weight).
				LineHeight(1.38).
				TextColor(pal.Heading).
				Balance()
		})

		b := box.Bounds()
		if b.H > 0 {
			if blk.HeadingID > 0 {
				if a.headingY == nil {
					a.headingY = make(map[int]float32)
				}
				a.headingY[blk.HeadingID] = b.Y - a.viewportTopY + a.scroll.Y
			}
			if b.Y <= 104 && blk.HeadingID > 0 && blk.HeadingID <= len(a.Doc.Headings) {
				a.currentCrumb = a.Doc.Headings[blk.HeadingID-1].Breadcrumb
				a.activeHeadingID = blk.HeadingID
			}
		}

	case doc.BlockParagraph:
		pieces := a.alignedPiecesForBlock(idx, blk, pal, baseSize, lineH, track, colW)
		a.renderPiecesRichText(c, pieces, baseSize, lineH, track)

	case doc.BlockQuote:
		quoteW := colW - 20
		if quoteW < 120 {
			quoteW = colW
		}
		pieces := a.alignedPiecesForBlock(idx, blk, pal, baseSize*0.96, lineH, track, quoteW)
		ui.Box(c).
			FillWidth().
			Padding(6, 0, 6, 16).
			Background(pal.QuoteBg).
			BorderWidth(0, 0, 0, 3.5).
			BorderColor(pal.QuoteBorder).
			Children(func() {
				a.renderPiecesRichText(c, pieces, baseSize*0.96, lineH, track)
			})

	case doc.BlockListItem:
		indent := float32(blk.Level * 20)
		itemW := colW - indent - 26
		if itemW < 120 {
			itemW = colW
		}
		pieces := a.alignedPiecesForBlock(idx, blk, pal, baseSize, lineH, track, itemW)
		marker := "•"
		if blk.Task == 1 {
			marker = "☐"
		} else if blk.Task == 2 {
			marker = "☑"
		} else if blk.Ordered {
			marker = fmt.Sprintf("%d.", blk.OrderIndex)
		}
		ui.Row(c).FillWidth().PaddingLeft(indent).AlignItems(ui.Start).Gap(10).Children(func() {
			ui.Text(c, marker).
				FontSize(baseSize * 0.86).
				FontWeight(400).
				LineHeight(lineH).
				TextColor(pal.MarkerColor).
				Shrink(0).
				MinWidth(16)
			a.renderPiecesRichText(c, pieces, baseSize, lineH, track).Grow(1)
		})

	case doc.BlockMath:
		var spans []ui.Span
		mathSize := baseSize * 1.06
		for _, inl := range blk.Inlines {
			sp := ui.Span{
				Text:            inl.Text,
				Font:            "Cambria Math, Noto Serif SC, Georgia, serif",
				Weight:          400,
				Italic:          !inl.Super && !inl.Sub,
				Color:           pal.Heading,
				NoLetterSpacing: true,
			}
			if inl.Super {
				sp.Size = mathSize * 0.72
				sp.BaselineShift = mathSize * 0.30
			} else if inl.Sub {
				sp.Size = mathSize * 0.72
				sp.BaselineShift = -mathSize * 0.22
			}
			spans = append(spans, sp)
		}
		if len(spans) == 0 {
			spans = []ui.Span{{Text: blk.Text, Font: "Cambria Math, Noto Serif SC, Georgia, serif", Color: pal.Heading}}
		}
		ui.Box(c).
			FillWidth().
			Padding(12, 16).
			Radius(6).
			Background(pal.CodeBg).
			Center().
			Children(func() {
				ui.RichText(c, spans...).FontSize(mathSize).LineHeight(1.5).TextAlign(ui.Center)
			})

	case doc.BlockCode:
		ui.Column(c).
			FillWidth().
			Radius(6).
			Background(pal.CodeBg).
			Border(1, pal.RuleColor).
			Padding(12, 14).
			Children(func() {
				ui.ScrollHorizontal(c).FillWidth().Children(func() {
					ui.Text(c, blk.Text).
						Font("monospace").
						FontSize(baseSize * 0.80).
						LineHeight(1.55).
						TextColor(pal.CodeText).
						TabSize(4).
						NoWrap()
				})
			})

	case doc.BlockTable:
		a.renderTable(c, blk, pal, baseSize, float32(lay.Column))

	case doc.BlockRule:
		ui.Box(c).FillWidth().Height(1).MarginY(10).Background(pal.RuleColor)
	}
}

func (a *App) composedForBlock(idx int, fallback string) engine.ComposedParagraph {
	if engIdx, ok := a.blockToEng[idx]; ok && engIdx >= 0 && engIdx < len(a.composed) {
		return a.composed[engIdx]
	}
	return engine.ComposedParagraph{
		Text: fallback,
		Runs: []engine.Run{{Start: 0, End: len(fallback), Strength: 0}},
	}
}

func (a *App) renderTable(c *ui.Context, blk doc.Block, pal Palette, baseSize float32, columnW float32) {
	colCount := len(blk.Headers)
	for _, row := range blk.Rows {
		if len(row) > colCount {
			colCount = len(row)
		}
	}
	if colCount == 0 {
		return
	}

	cellSize := baseSize * 0.84
	if cellSize < 13 {
		cellSize = 13
	}
	minCellW := float32(108)
	if colCount >= 6 {
		minCellW = 94
	}
	tableW := float32(colCount) * minCellW
	if columnW-2 > tableW {
		tableW = columnW - 2
	}
	colW := tableW / float32(colCount)

	ui.ScrollHorizontal(c).
		FillWidth().
		Radius(6).
		Border(1, pal.TableBorder).
		Children(func() {
			ui.Column(c).Width(tableW).Children(func() {
				if len(blk.Headers) > 0 {
					ui.Row(c).FillWidth().Background(pal.TableHeadBg).BorderWidth(0, 0, 1, 0).BorderColor(pal.TableBorder).Children(func() {
						for ci := 0; ci < colCount; ci++ {
							val := ""
							if ci < len(blk.Headers) {
								val = blk.Headers[ci]
							}
							cell := ui.Box(c).Width(colW).Padding(8, 12)
							if ci > 0 {
								cell.BorderWidth(0, 0, 0, 1).BorderColor(pal.TableBorder)
							}
							cell.Children(func() {
								ui.Text(c, val).FontSize(cellSize).FontWeight(600).TextColor(pal.Heading).LineHeight(1.45)
							})
						}
					})
				}
				for ri, row := range blk.Rows {
					rowEl := ui.Row(c).FillWidth()
					if ri%2 == 1 {
						rowEl.Background(pal.TableStripe)
					}
					if ri < len(blk.Rows)-1 {
						rowEl.BorderWidth(0, 0, 1, 0).BorderColor(pal.TableBorder)
					}
					rowEl.Children(func() {
						for ci := 0; ci < colCount; ci++ {
							val := ""
							if ci < len(row) {
								val = row[ci]
							}
							cell := ui.Box(c).Width(colW).Padding(7, 12)
							if ci > 0 {
								cell.BorderWidth(0, 0, 0, 1).BorderColor(pal.TableBorder)
							}
							cell.Children(func() {
								ui.Text(c, val).FontSize(cellSize).TextColor(pal.Body).LineHeight(1.5)
							})
						}
					})
				}
			})
		})
}

// renderSettingsPopover builds the pure monochrome minimal settings popover,
// including customizable 3-tier weights (正文 / 过渡 / 强调) with defaults 300/500/700.
func (a *App) renderSettingsPopover(c *ui.Context, pal Palette) {
	ui.Scroll(c).FillWidth().MaxHeight(484).Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			if !a.LookupMode {
				if a.popActionBtn(c, "打开文件", pal, true) {
					a.settingsOpen = false
					if a.CB.OnOpenDialog != nil {
						go a.CB.OnOpenDialog()
					}
				}
				ui.Box(c).FillWidth().Height(1).Background(pal.RuleColor)
			}

			// Rapid reading toggle
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "节律提示").FontSize(12.5).FontWeight(500).TextColor(pal.Heading)
				rapid := a.Prefs.Rapid
				if ui.Switch(c, &rapid).Changed() {
					a.Prefs.Rapid = rapid
					a.compKey = ""
					a.savePrefs()
				}
			})

			// Theme selector
			a.popOptionRow(c, "主题", pal, []struct{ id, label string }{
				{"auto", "自动"}, {"light", "白"}, {"sepia", "暖"}, {"dark", "深"},
			}, a.Prefs.Theme, func(id string) {
				a.Prefs.Theme = id
				a.savePrefs()
			})

			// Line width selector: Auto (max 44 on large screens) / 28 / 38 / 48 (recommended max) / Full + free custom slider (20..80)
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				widthBadge := ""
				sliderVal := float64(a.Prefs.CustomMeasure)
				switch a.Prefs.Measure {
				case "auto":
					widthBadge = "自动"
					sliderVal = 44
				case "short":
					widthBadge = "24字"
					sliderVal = 24
				case "compact":
					widthBadge = "28字"
					sliderVal = 28
				case "standard":
					widthBadge = "32字"
					sliderVal = 32
				case "wide":
					widthBadge = "38字"
					sliderVal = 38
				case "xl":
					widthBadge = "48字"
					sliderVal = 48
				case "full":
					widthBadge = "铺满"
					sliderVal = float64(prefs.MaxCustomMeasure)
				default:
					widthBadge = fmt.Sprintf("%d字", a.Prefs.CustomMeasure)
				}
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "行宽").FontSize(12).FontWeight(500).TextColor(pal.Breadcrumb)
					ui.Text(c, widthBadge).FontSize(11.5).FontWeight(500).TextColor(pal.Body)
				})
				ui.Row(c).FillWidth().Gap(4).Children(func() {
					for _, it := range []struct{ id, label string }{
						{"auto", "自动"}, {"compact", "28"}, {"wide", "38"}, {"xl", "48"}, {"full", "铺满"},
					} {
						selected := it.id == a.Prefs.Measure
						btn := ui.ButtonBase(c).Grow(1).Padding(4, 2).Radius(7).Center().Cursor(ui.CursorPointer)
						if selected {
							btn.Background(pal.AccentSoft).Border(1, pal.Accent)
						} else {
							btn.Background(pal.PillHover).Border(1, pal.PillBorder)
						}
						btn.Children(func() {
							col := pal.Body
							if selected {
								col = pal.Heading
							}
							ui.Text(c, it.label).FontSize(11.5).FontWeight(500).TextColor(col)
						})
						if btn.Clicked() {
							a.Prefs.Measure = it.id
							a.compKey = ""
							a.savePrefs()
						}
					}
				})
				msl := ui.Slider(c, &sliderVal, float64(prefs.MinCustomMeasure), float64(prefs.MaxCustomMeasure)).FillWidth().Label("自定义行宽")
				if msl.Changed() {
					snapped := int(math.Round(sliderVal/2.0)) * 2
					if snapped < prefs.MinCustomMeasure {
						snapped = prefs.MinCustomMeasure
					} else if snapped > prefs.MaxCustomMeasure {
						snapped = prefs.MaxCustomMeasure
					}
					a.Prefs.Measure = "custom"
					a.Prefs.CustomMeasure = snapped
					a.compKey = ""
					a.savePrefs()
				}
			})

			// Font mode (等线 / 衬线) + separate custom font per style
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "字体").FontSize(12).FontWeight(500).TextColor(pal.Breadcrumb)
					imp := ui.ButtonBase(c).Padding(2, 6).Radius(5).Cursor(ui.CursorPointer)
					if imp.Hovered() {
						imp.Background(pal.PillHover)
					}
					imp.Children(func() {
						ui.Text(c, "导入").FontSize(11.5).TextColor(pal.Heading)
					})
					if imp.Clicked() && a.CB.OnImportFont != nil {
						mode := a.Prefs.FontMode
						go a.CB.OnImportFont(mode)
					}
				})

				ui.Row(c).FillWidth().Gap(5).Children(func() {
					for _, it := range []struct{ id, label string }{{"sans", "等线"}, {"serif", "衬线"}} {
						selected := it.id == a.Prefs.FontMode
						btn := ui.ButtonBase(c).Grow(1).Padding(4, 4).Radius(7).Center().Cursor(ui.CursorPointer)
						if selected {
							btn.Background(pal.AccentSoft).Border(1, pal.Accent)
						} else {
							btn.Background(pal.PillHover).Border(1, pal.PillBorder)
						}
						btn.Children(func() {
							col := pal.Body
							if selected {
								col = pal.Heading
							}
							ui.Text(c, it.label).FontSize(12).FontWeight(500).TextColor(col)
						})
						if btn.Clicked() {
							a.Prefs.FontMode = it.id
							a.savePrefs()
						}
					}
				})

				isSerif := a.Prefs.FontMode == "serif"
				defLabel := defaultSansLabel
				curFont := a.Prefs.SansFont
				if isSerif {
					defLabel = defaultSerifLabel
					curFont = a.Prefs.SerifFont
				}
				if curFont == "" {
					curFont = defLabel
				}
				opts := make([]string, 0, len(a.fontOptions)+1)
				opts = append(opts, defLabel)
				opts = append(opts, a.fontOptions...)

				cb := ui.Combobox(c, &curFont, opts).FillWidth().Label("字体")
				if cb.Changed() {
					chosen := curFont
					if chosen == defLabel {
						chosen = ""
					}
					if isSerif {
						a.Prefs.SerifFont = chosen
						if chosen == "" {
							a.Prefs.SerifFontPath = ""
						}
					} else {
						a.Prefs.SansFont = chosen
						if chosen == "" {
							a.Prefs.SansFontPath = ""
						}
					}
					a.savePrefs()
				}
			})

			// Manual 3-tier font weights (正文 / 过渡 / 强调) with 1-click reset to default
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "字重").FontSize(12).FontWeight(500).TextColor(pal.Breadcrumb)
					rst := ui.ButtonBase(c).Padding(2, 6).Radius(5).Cursor(ui.CursorPointer)
					if rst.Hovered() {
						rst.Background(pal.PillHover)
					}
					rst.Children(func() {
						ui.Text(c, "默认").FontSize(11.5).TextColor(pal.Breadcrumb)
					})
					if rst.Clicked() {
						a.Prefs.WeightBody = prefs.DefaultWeightBody
						a.Prefs.WeightMinor = prefs.DefaultWeightMinor
						a.Prefs.WeightLead = prefs.DefaultWeightLead
						a.savePrefs()
					}
				})
				a.weightRow(c, "正文", pal, a.Prefs.WeightBody, func(v int) {
					a.setWeight("body", v)
				})
				a.weightRow(c, "过渡", pal, a.Prefs.WeightMinor, func(v int) {
					a.setWeight("minor", v)
				})
				a.weightRow(c, "强调", pal, a.Prefs.WeightLead, func(v int) {
					a.setWeight("lead", v)
				})
			})

			ui.Box(c).FillWidth().Height(1).Background(pal.RuleColor)

			// Global shortcut recorder
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "快捷键").FontSize(12.5).FontWeight(500).TextColor(pal.Heading)
				a.renderShortcutRecorder(c, pal)
			})
		})
	})
}

func (a *App) setWeight(tier string, raw int) {
	snapped := int(math.Round(float64(raw)/float64(prefs.FontWeightStep))) * prefs.FontWeightStep
	if snapped < prefs.MinFontWeight {
		snapped = prefs.MinFontWeight
	} else if snapped > prefs.MaxFontWeight {
		snapped = prefs.MaxFontWeight
	}
	switch tier {
	case "body":
		a.Prefs.WeightBody = snapped
		if a.Prefs.WeightMinor < snapped {
			a.Prefs.WeightMinor = snapped
		}
		if a.Prefs.WeightLead < a.Prefs.WeightMinor {
			a.Prefs.WeightLead = a.Prefs.WeightMinor
		}
	case "minor":
		a.Prefs.WeightMinor = snapped
		if a.Prefs.WeightBody > snapped {
			a.Prefs.WeightBody = snapped
		}
		if a.Prefs.WeightLead < snapped {
			a.Prefs.WeightLead = snapped
		}
	case "lead":
		a.Prefs.WeightLead = snapped
		if a.Prefs.WeightMinor > snapped {
			a.Prefs.WeightMinor = snapped
		}
		if a.Prefs.WeightBody > a.Prefs.WeightMinor {
			a.Prefs.WeightBody = a.Prefs.WeightMinor
		}
	}
	a.Prefs.Clamp()
	a.savePrefs()
}

func (a *App) weightRow(c *ui.Context, label string, pal Palette, val int, onChange func(int)) {
	const (
		minV = prefs.MinFontWeight
		maxV = prefs.MaxFontWeight
		step = prefs.FontWeightStep
	)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(pal.Heading).Shrink(0)

		fval := float64(val)
		sl := ui.Slider(c, &fval, float64(minV), float64(maxV)).Grow(1).MinWidth(74).Label(label + "字重")
		if sl.Changed() {
			snapped := int(math.Round(fval/float64(step))) * step
			if snapped != val {
				onChange(snapped)
			}
		}

		ui.Row(c).AlignItems(ui.Center).Gap(3).Shrink(0).Children(func() {
			decBtn := ui.ButtonBase(c).Size(20, 20).Radius(999).Center().Background(pal.PillHover).Border(1, pal.PillBorder)
			if val > minV {
				decBtn.Cursor(ui.CursorPointer)
				if decBtn.Hovered() {
					decBtn.Background(pal.PillActive)
				}
			}
			decCol := pal.Heading
			if val <= minV {
				decCol = pal.PillMuted.Alpha(0.4)
			}
			decBtn.Children(func() { ui.Text(c, "−").FontSize(12).TextColor(decCol) })
			if val > minV && decBtn.Clicked() {
				onChange(val - step)
			}

			ui.Box(c).Width(28).Center().Children(func() {
				ui.Text(c, fmt.Sprintf("%d", val)).FontSize(11).FontWeight(500).TextColor(pal.Body)
			})

			incBtn := ui.ButtonBase(c).Size(20, 20).Radius(999).Center().Background(pal.PillHover).Border(1, pal.PillBorder)
			if val < maxV {
				incBtn.Cursor(ui.CursorPointer)
				if incBtn.Hovered() {
					incBtn.Background(pal.PillActive)
				}
			}
			incCol := pal.Heading
			if val >= maxV {
				incCol = pal.PillMuted.Alpha(0.4)
			}
			incBtn.Children(func() { ui.Text(c, "+").FontSize(12).TextColor(incCol) })
			if val < maxV && incBtn.Clicked() {
				onChange(val + step)
			}
		})
	})
}

func (a *App) renderShortcutRecorder(c *ui.Context, pal Palette) {
	label := FormatShortcutDisplay(a.Prefs.Hotkey)
	if !a.Prefs.HotkeyEnabled {
		label = "已关闭"
	}
	if a.recordingHotkey {
		label = "按下快捷键…"
	}

	btn := ui.ButtonBase(c).
		Bind(&a.recorderHandle).
		Padding(4, 10).
		MinWidth(112).
		Radius(7).
		Center().
		Cursor(ui.CursorPointer)

	if a.recordingHotkey {
		btn.Background(pal.AccentSoft).Border(1, pal.Accent)
		btn.Focus(ui.FocusOptions{PreventScroll: true})
		btn.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputKeyDown {
				return false
			}
			if ev.Key == ui.KeyEscape {
				a.recordingHotkey = false
				return true
			}
			if ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete {
				a.recordingHotkey = false
				a.Prefs.HotkeyEnabled = false
				a.savePrefs()
				if a.CB.OnHotkeyChange != nil {
					a.CB.OnHotkeyChange("", false)
				}
				return true
			}
			if acc, ok := AcceleratorFromInput(ev); ok {
				a.recordingHotkey = false
				a.Prefs.Hotkey = acc
				a.Prefs.HotkeyEnabled = true
				a.savePrefs()
				if a.CB.OnHotkeyChange != nil {
					a.CB.OnHotkeyChange(acc, true)
				}
				return true
			}
			return true
		})
	} else {
		btn.Background(pal.PillHover).Border(1, pal.PillBorder)
		if btn.Hovered() {
			btn.Background(pal.PillActive)
		}
	}

	btn.Children(func() {
		col := pal.Heading
		if !a.Prefs.HotkeyEnabled && !a.recordingHotkey {
			col = pal.Breadcrumb
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(col)
	})

	if btn.Clicked() {
		a.recordingHotkey = !a.recordingHotkey
	}
}

func (a *App) popActionBtn(c *ui.Context, label string, pal Palette, primary bool) bool {
	btn := ui.ButtonBase(c).FillWidth().Padding(7, 10).Radius(8).Center().Cursor(ui.CursorPointer)
	if primary {
		btn.Background(pal.Accent)
	} else {
		btn.Background(pal.PillHover).Border(1, pal.PillBorder)
	}
	if btn.Hovered() && !primary {
		btn.Background(pal.PillActive)
	}
	btn.Children(func() {
		col := pal.Heading
		if primary {
			col = pal.AccentText
		}
		ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(col)
	})
	return btn.Clicked()
}

func (a *App) popOptionRow(c *ui.Context, title string, pal Palette, items []struct{ id, label string }, active string, onPick func(string)) {
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, title).FontSize(12).FontWeight(500).TextColor(pal.Breadcrumb)
		ui.Row(c).FillWidth().Gap(5).Children(func() {
			for _, it := range items {
				selected := it.id == active
				btn := ui.ButtonBase(c).Grow(1).Padding(4, 4).Radius(7).Center().Cursor(ui.CursorPointer)
				if selected {
					btn.Background(pal.AccentSoft).Border(1, pal.Accent)
				} else {
					btn.Background(pal.PillHover).Border(1, pal.PillBorder)
				}
				btn.Children(func() {
					col := pal.Body
					if selected {
						col = pal.Heading
					}
					ui.Text(c, it.label).FontSize(12).FontWeight(500).TextColor(col)
				})
				if btn.Clicked() {
					onPick(it.id)
				}
			}
		})
	})
}
