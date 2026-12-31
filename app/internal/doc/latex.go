package doc

import (
	"regexp"
	"strings"
	"unicode"
)

// CommonMark ASCII punctuation that a preceding backslash escapes.
func isASCIIPunct(b byte) bool {
	return (b >= '!' && b <= '/') ||
		(b >= ':' && b <= '@') ||
		(b >= '[' && b <= '`') ||
		(b >= '{' && b <= '~')
}

// UnescapeMarkdown strips CommonMark backslash escapes (e.g. `20\.0` -> `20.0`,
// `\(单选题\)` -> `(单选题)`, `\*` -> `*`, `\\` -> `\`) while preserving non-punctuation backslashes.
func UnescapeMarkdown(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]) {
			b.WriteByte(s[i+1])
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

var latexSymbols = map[string]string{
	// Greek lowercase
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ε", "varepsilon": "ε",
	"zeta": "ζ", "eta": "η", "theta": "θ", "vartheta": "ϑ", "iota": "ι", "kappa": "κ",
	"lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ", "pi": "π", "varpi": "ϖ",
	"rho": "ρ", "varrho": "ϱ", "sigma": "σ", "varsigma": "ς", "tau": "τ", "upsilon": "υ",
	"phi": "φ", "varphi": "φ", "chi": "χ", "psi": "ψ", "omega": "ω",
	// Greek uppercase
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ",
	"Pi": "Π", "Sigma": "Σ", "Upsilon": "Υ", "Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
	// Operators & relations
	"times": "×", "cdot": "·", "cdots": "⋯", "ldots": "…", "dots": "…", "vdots": "⋮",
	"pm": "±", "mp": "∓", "div": "÷", "ast": "∗", "star": "⋆", "circ": "∘", "bullet": "•",
	"oplus": "⊕", "otimes": "⊗", "odot": "⊙",
	"le": "≤", "leq": "≤", "leqslant": "≤", "ge": "≥", "geq": "≥", "geqslant": "≥",
	"ne": "≠", "neq": "≠", "approx": "≈", "equiv": "≡", "sim": "∼", "simeq": "≃", "cong": "≅",
	"propto": "∝", "ll": "≪", "gg": "≫", "perp": "⊥", "parallel": "∥",
	// Arrows
	"to": "→", "rightarrow": "→", "leftarrow": "←", "leftrightarrow": "↔",
	"Rightarrow": "⇒", "Leftarrow": "⇐", "Leftrightarrow": "⇔", "iff": "⇔", "implies": "⇒",
	"mapsto": "↦", "uparrow": "↑", "downarrow": "↓",
	// Sets & logic
	"in": "∈", "notin": "∉", "ni": "∋", "subset": "⊂", "supset": "⊃",
	"subseteq": "⊆", "supseteq": "⊇", "cup": "∪", "cap": "∩", "emptyset": "∅", "varnothing": "∅",
	"forall": "∀", "exists": "∃", "neg": "¬", "lnot": "¬", "land": "∧", "lor": "∨",
	// Calculus & misc
	"infty": "∞", "partial": "∂", "nabla": "∇", "sum": "∑", "prod": "∏",
	"int": "∫", "iint": "∬", "iiint": "∭", "oint": "∮",
	"angle": "∠", "triangle": "△", "degree": "°", "prime": "′",
	"Re": "ℝ", "Im": "ℑ", "mathbb": "",
	"quad": "  ", "qquad": "    ", ",": " ", ";": " ", "!": "", " ": " ",
	"left": "", "right": "", "big": "", "Big": "", "bigg": "", "Bigg": "",
	"{": "{", "}": "}", "%": "%", "_": "_", "&": "&", "#": "#", "$": "$",
}

var blackboardMap = map[string]string{
	"R": "ℝ", "N": "ℕ", "Z": "ℤ", "Q": "ℚ", "C": "ℂ", "E": "𝔼", "P": "ℙ",
}

// LooksLikeLatexMath returns true when the interior of \( ... \) contains genuine
// mathematical syntax (LaTeX commands, operators, =, ^, _, digits/vars) rather than
// prose parentheticals like \(单选题, 2\.0 points\).
func LooksLikeLatexMath(expr string) bool {
	s := strings.TrimSpace(expr)
	if s == "" {
		return false
	}
	// If it contains CJK characters without LaTeX commands (\frac, \sum, etc.), treat as escaped prose parens!
	hasCJK := false
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			hasCJK = true
			break
		}
	}
	hasLatexCmd := regexp.MustCompile(`\\[a-zA-Z]{2,}`).MatchString(s)
	if hasCJK && !hasLatexCmd {
		return false
	}
	if hasLatexCmd {
		return true
	}
	return strings.ContainsAny(s, "=^_+-*/<>∑∫√")
}

// RenderLatexToInlines converts a LaTeX expression into styled math Inline spans
// with native Unicode symbols and real Super/Sub flags (rendered via BaselineShift).
func RenderLatexToInlines(expr string) ([]Inline, string) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, ""
	}
	var out []Inline
	var plain strings.Builder

	emit := func(txt string, sup, sub bool) {
		if txt == "" {
			return
		}
		if len(out) > 0 && out[len(out)-1].Math && out[len(out)-1].Super == sup && out[len(out)-1].Sub == sub {
			out[len(out)-1].Text += txt
		} else {
			out = append(out, Inline{Text: txt, Math: true, Super: sup, Sub: sub})
		}
		plain.WriteString(txt)
	}

	var parse func(s string, sup, sub bool)
	parse = func(s string, sup, sub bool) {
		i := 0
		for i < len(s) {
			ch := s[i]
			if ch == '\\' {
				i++
				if i >= len(s) {
					break
				}
				// Single-character command like \, \; \{ \} \% \\
				if !isASCIILetter(s[i]) {
					cmd := s[i : i+1]
					i++
					if cmd == "\\" {
						emit("\n", sup, sub)
					} else if repl, ok := latexSymbols[cmd]; ok {
						emit(repl, sup, sub)
					} else {
						emit(cmd, sup, sub)
					}
					continue
				}
				start := i
				for i < len(s) && isASCIILetter(s[i]) {
					i++
				}
				cmd := s[start:i]
				// Consume optional spaces after command
				for i < len(s) && s[i] == ' ' {
					i++
				}
				switch cmd {
				case "frac", "dfrac", "tfrac":
					num, next := readLatexGroup(s, i)
					den, next2 := readLatexGroup(s, next)
					i = next2
					wrapNum := needsFracParens(num)
					wrapDen := needsFracParens(den)
					if wrapNum {
						emit("(", sup, sub)
					}
					parse(num, sup, sub)
					if wrapNum {
						emit(")", sup, sub)
					}
					emit(" / ", sup, sub)
					if wrapDen {
						emit("(", sup, sub)
					}
					parse(den, sup, sub)
					if wrapDen {
						emit(")", sup, sub)
					}
				case "sqrt":
					// Optional [n] root index
					if i < len(s) && s[i] == '[' {
						if end := strings.IndexByte(s[i:], ']'); end > 0 {
							idxStr := s[i+1 : i+end]
							emit(idxStr, true, false)
							i += end + 1
						}
					}
					arg, next := readLatexGroup(s, i)
					i = next
					emit("√(", sup, sub)
					parse(arg, sup, sub)
					emit(")", sup, sub)
				case "text", "mathrm", "mathbf", "mathit", "operatorname", "mathcal", "boldsymbol":
					arg, next := readLatexGroup(s, i)
					i = next
					parse(arg, sup, sub)
				case "mathbb":
					arg, next := readLatexGroup(s, i)
					i = next
					if bb, ok := blackboardMap[strings.TrimSpace(arg)]; ok {
						emit(bb, sup, sub)
					} else {
						emit(arg, sup, sub)
					}
				case "hat", "bar", "vec", "tilde", "overline":
					arg, next := readLatexGroup(s, i)
					i = next
					parse(arg, sup, sub)
					switch cmd {
					case "hat":
						emit("\u0302", sup, sub)
					case "bar", "overline":
						emit("\u0304", sup, sub)
					case "vec":
						emit("\u20D7", sup, sub)
					case "tilde":
						emit("\u0303", sup, sub)
					}
				case "begin", "end":
					_, next := readLatexGroup(s, i)
					i = next
				default:
					if repl, ok := latexSymbols[cmd]; ok {
						emit(repl, sup, sub)
					} else {
						// Standard math function names like sin, cos, log, lim, max, min, exp
						emit(cmd, sup, sub)
					}
				}
				continue
			}
			if ch == '^' {
				i++
				arg, next := readLatexGroup(s, i)
				i = next
				parse(arg, true, false)
				continue
			}
			if ch == '_' {
				i++
				arg, next := readLatexGroup(s, i)
				i = next
				parse(arg, false, true)
				continue
			}
			if ch == '{' || ch == '}' {
				i++
				continue
			}
			if ch == '-' {
				emit("−", sup, sub) // mathematical minus in equations
				i++
				continue
			}
			emit(s[i:i+1], sup, sub)
			i++
		}
	}

	parse(expr, false, false)
	return out, plain.String()
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func readLatexGroup(s string, i int) (string, int) {
	for i < len(s) && s[i] == ' ' {
		i++
	}
	if i >= len(s) {
		return "", i
	}
	if s[i] != '{' {
		// Single command or single char
		if s[i] == '\\' {
			j := i + 1
			for j < len(s) && isASCIILetter(s[j]) {
				j++
			}
			if j == i+1 && j < len(s) {
				j++
			}
			return s[i:j], j
		}
		return s[i : i+1], i + 1
	}
	depth := 0
	start := i + 1
	for j := i; j < len(s); j++ {
		if s[j] == '\\' && j+1 < len(s) {
			j++
			continue
		}
		if s[j] == '{' {
			depth++
		} else if s[j] == '}' {
			depth--
			if depth == 0 {
				return s[start:j], j + 1
			}
		}
	}
	return s[start:], len(s)
}

func needsFracParens(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) > 2 && strings.ContainsAny(s, "+- ")
}

// ExpandInlineMath splits plain text on $...$ and genuine math \(...\) expressions,
// unescaping standard Markdown backslash escapes outside of math spans.
func ExpandInlineMath(s string, base Inline) ([]Inline, string) {
	var out []Inline
	var plain strings.Builder

	appendPlain := func(raw string) {
		unesc := UnescapeMarkdown(raw)
		if unesc == "" {
			return
		}
		frag := base
		frag.Text = unesc
		out = append(out, frag)
		plain.WriteString(unesc)
	}

	i := 0
	segStart := 0
	for i < len(s) {
		// Escaped \$ is literal $, not math start
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '$' {
			i += 2
			continue
		}
		// Inline $...$ (single dollar, not $$)
		if s[i] == '$' && (i+1 >= len(s) || s[i+1] != '$') {
			end := findClosingDollar(s, i+1)
			if end > i+1 {
				if i > segStart {
					appendPlain(s[segStart:i])
				}
				inls, pl := RenderLatexToInlines(s[i+1 : end])
				out = append(out, inls...)
				plain.WriteString(pl)
				i = end + 1
				segStart = i
				continue
			}
		}
		// Inline \(...\) — only render as LaTeX math if it actually looks like math!
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '(' {
			if closeRel := strings.Index(s[i+2:], `\)`); closeRel > 0 {
				inner := s[i+2 : i+2+closeRel]
				if LooksLikeLatexMath(inner) {
					if i > segStart {
						appendPlain(s[segStart:i])
					}
					inls, pl := RenderLatexToInlines(inner)
					out = append(out, inls...)
					plain.WriteString(pl)
					i = i + 2 + closeRel + 2
					segStart = i
					continue
				}
			}
		}
		i++
	}
	if segStart < len(s) {
		appendPlain(s[segStart:])
	}
	return out, plain.String()
}

func findClosingDollar(s string, from int) int {
	// Reject leading space after opening $ (e.g. "$ 10 and $ 20")
	if from < len(s) && s[from] == ' ' {
		return -1
	}
	for j := from; j < len(s); j++ {
		if s[j] == '\\' && j+1 < len(s) {
			j++
			continue
		}
		if s[j] == '\n' {
			return -1
		}
		if s[j] == '$' {
			if j > from && s[j-1] == ' ' {
				return -1
			}
			return j
		}
	}
	return -1
}
