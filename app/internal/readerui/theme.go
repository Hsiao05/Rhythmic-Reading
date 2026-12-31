package readerui

import (
	"github.com/egoist/mygo/ui"

	"rhythmic-reading/internal/prefs"
)

// Palette holds pure monochrome black/white/gray editorial colors and font weights.
type Palette struct {
	Dark          bool
	PageBg        ui.Color
	PillBg        ui.Color
	PillHover     ui.Color
	PillActive    ui.Color
	PillBorder    ui.Color
	PillText      ui.Color
	PillMuted     ui.Color
	Heading       ui.Color
	Breadcrumb    ui.Color
	Body          ui.Color
	Minor         ui.Color
	Lead          ui.Color
	BodyWeight    int
	MinorWeight   int
	LeadWeight    int
	Accent        ui.Color
	AccentText    ui.Color
	AccentSoft    ui.Color
	QuoteBorder   ui.Color
	QuoteBg       ui.Color
	CodeBg        ui.Color
	CodeText      ui.Color
	TableHeadBg   ui.Color
	TableStripe   ui.Color
	TableBorder   ui.Color
	RuleColor     ui.Color
	PopoverBg     ui.Color
	PopoverTitle  ui.Color
	LinkUnderline ui.Color
	CitationColor ui.Color
	MarkerColor   ui.Color
	InputBg       ui.Color
}

var (
	DensityShort  = [5]string{"1/5", "2/5", "3/5", "4/5", "5/5"}
	ContrastShort = [4]string{"1/4", "2/4", "3/4", "4/4"}
)

// ResolvePalette computes a strict monochrome editorial palette where stepping
// contrast 1/4 → 2/4 → 3/4 → 4/4 progresses strictly monotonically (never zigzagging
// body font weight thicker/thinner), while honoring user-customized tier weights.
func ResolvePalette(p prefs.Preferences, systemDark bool) Palette {
	mode := p.Theme
	if mode == "auto" {
		if systemDark {
			mode = "dark"
		} else {
			mode = "light"
		}
	}
	contrast := p.Contrast
	if contrast < 0 {
		contrast = 0
	} else if contrast > 3 {
		contrast = 3
	}

	wBody := p.WeightBody
	wMinor := p.WeightMinor
	wLead := p.WeightLead
	if wBody <= 0 {
		wBody = prefs.DefaultWeightBody
	}
	if wMinor <= 0 {
		wMinor = prefs.DefaultWeightMinor
	}
	if wLead <= 0 {
		wLead = prefs.DefaultWeightLead
	}

	var pal Palette
	switch mode {
	case "dark":
		pal = Palette{
			Dark:          true,
			PageBg:        ui.Hex("#1E1E1E"),
			PillBg:        ui.Hex("#272729"),
			PillHover:     ui.Hex("#323235"),
			PillActive:    ui.Hex("#3C3C40"),
			PillBorder:    ui.Hex("#37373B"),
			PillText:      ui.Hex("#D4D4D8"),
			PillMuted:     ui.Hex("#78787F"),
			Heading:       ui.Hex("#F3F3F5"),
			Breadcrumb:    ui.Hex("#88888E"),
			Accent:        ui.Hex("#E4E4E7"),
			AccentText:    ui.Hex("#18181B"),
			AccentSoft:    ui.RGBA(255, 255, 255, 0.12),
			QuoteBorder:   ui.Hex("#444448"),
			QuoteBg:       ui.RGBA(255, 255, 255, 0.024),
			CodeBg:        ui.Hex("#252528"),
			CodeText:      ui.Hex("#E2E2E6"),
			TableHeadBg:   ui.Hex("#252528"),
			TableStripe:   ui.RGBA(255, 255, 255, 0.018),
			TableBorder:   ui.Hex("#343438"),
			RuleColor:     ui.Hex("#2E2E32"),
			PopoverBg:     ui.Hex("#252527"),
			PopoverTitle:  ui.Hex("#F3F3F5"),
			LinkUnderline: ui.RGBA(255, 255, 255, 0.34),
			CitationColor: ui.Hex("#62666F"),
			MarkerColor:   ui.Hex("#5E6168"),
			InputBg:       ui.Hex("#262629"),
		}
		// Strictly monotonic luminance contrast (1/4 gentle -> 4/4 strong)
		switch contrast {
		case 0:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#B2B2B8"), ui.Hex("#D2D2D8"), ui.Hex("#EFEFF2")
		case 1:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#A2A2A8"), ui.Hex("#D8D8DE"), ui.Hex("#FFFFFF")
		case 2:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#8D8D95"), ui.Hex("#DCDCE2"), ui.Hex("#FFFFFF")
		case 3:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#767680"), ui.Hex("#DADAE0"), ui.Hex("#FFFFFF")
		}

	case "sepia":
		pal = Palette{
			Dark:          false,
			PageBg:        ui.Hex("#F7F4ED"),
			PillBg:        ui.Hex("#FDFBF7"),
			PillHover:     ui.Hex("#EFEAE0"),
			PillActive:    ui.Hex("#E5DFD2"),
			PillBorder:    ui.Hex("#E3DDD0"),
			PillText:      ui.Hex("#554F46"),
			PillMuted:     ui.Hex("#9D9587"),
			Heading:       ui.Hex("#221E18"),
			Breadcrumb:    ui.Hex("#968E80"),
			Accent:        ui.Hex("#26221C"),
			AccentText:    ui.Hex("#FDFBF7"),
			AccentSoft:    ui.RGBA(38, 34, 28, 0.08),
			QuoteBorder:   ui.Hex("#D5CEC0"),
			QuoteBg:       ui.RGBA(80, 68, 48, 0.032),
			CodeBg:        ui.Hex("#F0EBE1"),
			CodeText:      ui.Hex("#302B24"),
			TableHeadBg:   ui.Hex("#EFEAE0"),
			TableStripe:   ui.RGBA(80, 68, 48, 0.022),
			TableBorder:   ui.Hex("#E0D9CA"),
			RuleColor:     ui.Hex("#E5DFD2"),
			PopoverBg:     ui.Hex("#FDFBF7"),
			PopoverTitle:  ui.Hex("#221E18"),
			LinkUnderline: ui.RGBA(38, 34, 28, 0.34),
			CitationColor: ui.Hex("#B3AA9A"),
			MarkerColor:   ui.Hex("#B5AD9E"),
			InputBg:       ui.Hex("#F2EDE3"),
		}
		switch contrast {
		case 0:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#474139"), ui.Hex("#332E27"), ui.Hex("#1E1A14")
		case 1:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#565046"), ui.Hex("#2C2720"), ui.Hex("#100D09")
		case 2:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#6B6458"), ui.Hex("#28231C"), ui.Hex("#080604")
		case 3:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#847C6E"), ui.Hex("#2A251E"), ui.Hex("#000000")
		}

	default: // "light" — strict monochrome Typora editorial paper
		pal = Palette{
			Dark:          false,
			PageBg:        ui.Hex("#FFFFFF"),
			PillBg:        ui.Hex("#FFFFFF"),
			PillHover:     ui.Hex("#F3F3F5"),
			PillActive:    ui.Hex("#E8E8EC"),
			PillBorder:    ui.Hex("#E5E5E8"),
			PillText:      ui.Hex("#4A4A4F"),
			PillMuted:     ui.Hex("#A0A0A6"),
			Heading:       ui.Hex("#1A1A1D"),
			Breadcrumb:    ui.Hex("#8E8E93"),
			Accent:        ui.Hex("#1D1D20"),
			AccentText:    ui.Hex("#FFFFFF"),
			AccentSoft:    ui.RGBA(0, 0, 0, 0.065),
			QuoteBorder:   ui.Hex("#DCDCE0"),
			QuoteBg:       ui.RGBA(0, 0, 0, 0.018),
			CodeBg:        ui.Hex("#F6F6F8"),
			CodeText:      ui.Hex("#222226"),
			TableHeadBg:   ui.Hex("#F6F6F8"),
			TableStripe:   ui.Hex("#FAFAFB"),
			TableBorder:   ui.Hex("#E6E6EA"),
			RuleColor:     ui.Hex("#EBEBEF"),
			PopoverBg:     ui.Hex("#FFFFFF"),
			PopoverTitle:  ui.Hex("#1A1A1D"),
			LinkUnderline: ui.RGBA(0, 0, 0, 0.34),
			CitationColor: ui.Hex("#B2B6BE"),
			MarkerColor:   ui.Hex("#B6B8BE"),
			InputBg:       ui.Hex("#F5F5F7"),
		}
		// Strictly monotonic luminance contrast (1/4 gentle -> 4/4 strong)
		switch contrast {
		case 0:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#45454B"), ui.Hex("#2E2E34"), ui.Hex("#16161A")
		case 1:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#525258"), ui.Hex("#242429"), ui.Hex("#0A0A0C")
		case 2:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#686870"), ui.Hex("#222226"), ui.Hex("#000000")
		case 3:
			pal.Body, pal.Minor, pal.Lead = ui.Hex("#82828B"), ui.Hex("#222226"), ui.Hex("#000000")
		}
	}

	// Monotonic font-weight scaling anchored to user's configured weights:
	// Body weight stays consistent across all contrast levels (never jumps up & down!),
	// while contrast 0 softens lead weight slightly and 1..3 use full user lead weight.
	pal.BodyWeight = wBody
	switch contrast {
	case 0:
		pal.MinorWeight = max(wBody, min(wMinor, wBody+100))
		pal.LeadWeight = max(pal.MinorWeight, min(wLead, wBody+200))
	default:
		pal.MinorWeight = max(wBody, wMinor)
		pal.LeadWeight = max(pal.MinorWeight, wLead)
	}

	if !p.Rapid {
		pal.Body = pal.Minor
		pal.Lead = pal.Minor
		pal.BodyWeight = max(400, wBody)
		pal.MinorWeight = pal.BodyWeight
		pal.LeadWeight = pal.BodyWeight
	}
	return pal
}
