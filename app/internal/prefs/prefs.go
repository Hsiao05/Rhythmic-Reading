package prefs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const (
	DefaultDensity     = 2   // 第 3 档
	DefaultContrast    = 1   // 第 2 档
	DefaultWeightBody  = 300 // 正文字重默认 Light
	DefaultWeightMinor = 500 // 次强调字重默认 Medium
	DefaultWeightLead  = 700 // 主强调字重默认 Bold
	MinFontWeight      = 100 // OpenType / CSS Thin
	MaxFontWeight      = 900 // OpenType / CSS Black
	FontWeightStep     = 25  // 兼顾 100 标准档位与可变字体微调
	DefaultCustomWidth = 44  // 自定义宽度默认 44 字
	MinCustomMeasure   = 20
	MaxCustomMeasure   = 80
	DefaultUIZoom      = 100 // 界面全局缩放默认 100%
	MinUIZoom          = 75  // 最小缩放 75%
	MaxUIZoom          = 175 // 最大缩放 175%
	UIZoomStep         = 5   // 每次步进 5%
	EmphasisWeight     = "weight"    // 字重模式（默认）
	EmphasisHighlight  = "highlight" // 色块模式（中文浅色块 + 英文 Bionic）
	HighlightColorInk  = "ink"       // 墨色（默认）
	HighlightColorBlue = "slate"     // 雾蓝
	HighlightColorSage = "sage"      // 青灰
	HighlightColorSand = "sand"      // 暖沙
	HighlightColorMuv  = "mauve"     // 烟紫
)

// Preferences stores persistent user reading settings.
type Preferences struct {
	Rapid            bool   `json:"rapid"`
	TableRapid       bool   `json:"table_rapid"`       // apply rhythmic cues inside table cells (default true)
	EmphasisMode     string `json:"emphasis_mode"`     // "weight" (default) or "highlight"
	HighlightColor   string `json:"highlight_color"`   // "ink" (default), "slate", "sage", "sand", "mauve"
	HighlightEnglish bool   `json:"highlight_english"` // apply highlight blocks to English too (default false)
	Density          int    `json:"density"`           // 0..4 (1..5 档)
	Contrast         int    `json:"contrast"`          // 0..3 (1..4 档)
	FontZoom         int    `json:"font_zoom"`         // -4..12
	UIZoom           int    `json:"ui_zoom"`           // 75..175 (%) global interface zoom
	Theme            string `json:"theme"`             // "auto", "light", "sepia", "dark"
	Measure          string `json:"measure"`           // "auto", "compact"(28), "short"(24), "standard"(32), "wide"(38), "xl"(48), "full", "custom"
	CustomMeasure    int    `json:"custom_measure"`    // 20..80 chars when Measure == "custom"
	FontMode         string `json:"font_mode"`         // "sans" (等线) or "serif" (衬线)
	SansFont         string `json:"sans_font"`         // "" = Noto Sans default
	SerifFont        string `json:"serif_font"`        // "" = Noto Serif default
	SansFontPath     string `json:"sans_font_path"`    // optional imported local sans font file
	SerifFontPath    string `json:"serif_font_path"`   // optional imported local serif font file
	WeightBody       int    `json:"weight_body"`       // custom non-emphasized weight (100..900)
	WeightMinor      int    `json:"weight_minor"`      // custom secondary emphasis weight (100..900)
	WeightLead       int    `json:"weight_lead"`       // custom primary emphasis weight (100..900)
	Hotkey           string `json:"hotkey"`            // MyGo accelerator
	HotkeyEnabled    bool   `json:"hotkey_enabled"`    // global selection lookup hotkey
	RestoreClipboard bool   `json:"restore_clipboard"` // restore previous clipboard after capture
	PasteMarkdown    bool   `json:"paste_markdown"`    // render pasted plain text as Markdown + LaTeX (default true)
}

// DefaultHotkey returns the platform-native default global shortcut.
func DefaultHotkey() string {
	if runtime.GOOS == "darwin" {
		return "Cmd+Shift+R"
	}
	return "Ctrl+Shift+R"
}

// Default returns sensible defaults calibrated for Noto Sans / Noto Serif.
func Default() Preferences {
	return Preferences{
		Rapid:            true,
		TableRapid:       true,
		EmphasisMode:     EmphasisWeight,
		HighlightColor:   HighlightColorInk,
		HighlightEnglish: false,
		Density:          DefaultDensity,
		Contrast:         DefaultContrast,
		FontZoom:         0,
		UIZoom:           DefaultUIZoom,
		Theme:            "auto",
		Measure:          "auto",
		CustomMeasure:    DefaultCustomWidth,
		FontMode:         "sans",
		SansFont:         "",
		SerifFont:        "",
		WeightBody:       DefaultWeightBody,
		WeightMinor:      DefaultWeightMinor,
		WeightLead:       DefaultWeightLead,
		Hotkey:           DefaultHotkey(),
		HotkeyEnabled:    true,
		RestoreClipboard: true,
		PasteMarkdown:    true,
	}
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "RhythmicReading", "prefs.json"), nil
}

// Load reads saved preferences or returns Default().
func Load() Preferences {
	p := Default()
	path, err := configPath()
	if err != nil {
		return p
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return p
	}
	_ = json.Unmarshal(data, &p)
	p.Clamp()
	return p
}

// Save writes preferences atomically to the user config directory.
func (p Preferences) Save() error {
	p.Clamp()
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Clamp ensures all fields stay within valid bounds.
func (p *Preferences) Clamp() {
	if p.Density < 0 {
		p.Density = 0
	} else if p.Density > 4 {
		p.Density = 4
	}
	if p.Contrast < 0 {
		p.Contrast = 0
	} else if p.Contrast > 3 {
		p.Contrast = 3
	}
	if p.FontZoom < -4 {
		p.FontZoom = -4
	} else if p.FontZoom > 12 {
		p.FontZoom = 12
	}
	if p.UIZoom == 0 {
		p.UIZoom = DefaultUIZoom
	}
	if p.UIZoom < MinUIZoom {
		p.UIZoom = MinUIZoom
	} else if p.UIZoom > MaxUIZoom {
		p.UIZoom = MaxUIZoom
	}
	switch p.Theme {
	case "auto", "light", "sepia", "dark":
	default:
		p.Theme = "auto"
	}
	switch p.Measure {
	case "auto", "short", "compact", "standard", "wide", "xl", "full", "custom":
	default:
		p.Measure = "auto"
	}
	if p.CustomMeasure == 0 {
		p.CustomMeasure = DefaultCustomWidth
	}
	if p.CustomMeasure < MinCustomMeasure {
		p.CustomMeasure = MinCustomMeasure
	} else if p.CustomMeasure > MaxCustomMeasure {
		p.CustomMeasure = MaxCustomMeasure
	}
	if p.FontMode != "serif" {
		p.FontMode = "sans"
	}
	if p.EmphasisMode != EmphasisHighlight {
		p.EmphasisMode = EmphasisWeight
	}
	switch p.HighlightColor {
	case HighlightColorInk, HighlightColorBlue, HighlightColorSage, HighlightColorSand, HighlightColorMuv:
	default:
		p.HighlightColor = HighlightColorInk
	}
	if p.WeightBody == 0 {
		p.WeightBody = DefaultWeightBody
	}
	if p.WeightMinor == 0 {
		p.WeightMinor = DefaultWeightMinor
	}
	if p.WeightLead == 0 {
		p.WeightLead = DefaultWeightLead
	}
	p.WeightBody = clampWeight(p.WeightBody, MinFontWeight, MaxFontWeight)
	p.WeightMinor = clampWeight(p.WeightMinor, MinFontWeight, MaxFontWeight)
	p.WeightLead = clampWeight(p.WeightLead, MinFontWeight, MaxFontWeight)
	if p.WeightMinor < p.WeightBody {
		p.WeightMinor = p.WeightBody
	}
	if p.WeightLead < p.WeightMinor {
		p.WeightLead = p.WeightMinor
	}
}

// UIZoomFactor returns the global UI zoom multiplier (0.75..1.75, default 1.0).
func (p Preferences) UIZoomFactor() float32 {
	z := p.UIZoom
	if z <= 0 {
		z = DefaultUIZoom
	}
	if z < MinUIZoom {
		z = MinUIZoom
	} else if z > MaxUIZoom {
		z = MaxUIZoom
	}
	return float32(z) / 100.0
}

// EffectiveMeasure returns the measure specifier consumed by engine.Layout.
func (p Preferences) EffectiveMeasure() string {
	if p.Measure == "custom" {
		w := p.CustomMeasure
		if w < MinCustomMeasure {
			w = MinCustomMeasure
		} else if w > MaxCustomMeasure {
			w = MaxCustomMeasure
		}
		return fmt.Sprintf("custom:%d", w)
	}
	return p.Measure
}

func clampWeight(w, lo, hi int) int {
	if w < lo {
		return lo
	}
	if w > hi {
		return hi
	}
	return w
}
