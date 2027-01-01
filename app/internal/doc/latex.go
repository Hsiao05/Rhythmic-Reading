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
	"times": "×", "cdot": "·", "cdots": "⋯", "ldots": "…", "dots": "…", "vdots": "⋮", "ddots": "⋱",
	"pm": "±", "mp": "∓", "div": "÷", "ast": "∗", "star": "⋆", "circ": "∘", "bullet": "•",
	"oplus": "⊕", "otimes": "⊗", "odot": "⊙", "setminus": "∖", "wedge": "∧", "vee": "∨",
	"le": "≤", "leq": "≤", "leqslant": "≤", "ge": "≥", "geq": "≥", "geqslant": "≥",
	"ne": "≠", "neq": "≠", "approx": "≈", "equiv": "≡", "sim": "∼", "simeq": "≃", "cong": "≅",
	"propto": "∝", "ll": "≪", "gg": "≫", "perp": "⊥", "parallel": "∥", "mid": "∣", "nmid": "∤",
	// Arrows
	"to": "→", "rightarrow": "→", "longrightarrow": "⟶", "leftarrow": "←", "longleftarrow": "⟵",
	"leftrightarrow": "↔", "longleftrightarrow": "⟷",
	"Rightarrow": "⇒", "Longrightarrow": "⟹", "Leftarrow": "⇐", "Longleftarrow": "⟸",
	"Leftrightarrow": "⇔", "Longleftrightarrow": "⟺", "iff": "⇔", "implies": "⇒",
	"mapsto": "↦", "uparrow": "↑", "downarrow": "↓",
	// Sets & logic
	"in": "∈", "notin": "∉", "ni": "∋", "subset": "⊂", "supset": "⊃",
	"subseteq": "⊆", "supseteq": "⊇", "cup": "∪", "cap": "∩", "bigcup": "⋃", "bigcap": "⋂",
	"emptyset": "∅", "varnothing": "∅",
	"forall": "∀", "exists": "∃", "nexists": "∄", "neg": "¬", "lnot": "¬", "land": "∧", "lor": "∨",
	"therefore": "∴", "because": "∵",
	// Calculus & misc
	"infty": "∞", "partial": "∂", "nabla": "∇", "sum": "∑", "prod": "∏", "coprod": "∐",
	"int": "∫", "iint": "∬", "iiint": "∭", "oint": "∮",
	"angle": "∠", "triangle": "△", "degree": "°", "prime": "′", "ell": "ℓ", "hbar": "ℏ",
	"Re": "ℝ", "Im": "ℑ", "aleph": "ℵ",
	// Delimiters
	"langle": "⟨", "rangle": "⟩", "lfloor": "⌊", "rfloor": "⌋", "lceil": "⌈", "rceil": "⌉",
	"lvert": "|", "rvert": "|", "lVert": "‖", "rVert": "‖", "Vert": "‖", "|": "‖",
	// Spacing
	"quad": "  ", "qquad": "    ", "enspace": " ", "thinspace": " ",
	",": " ", ";": " ", ":": " ", "!": "", " ": " ",
	// Escaped literals
	"{": "{", "}": "}", "%": "%", "_": "_", "&": "&", "#": "#", "$": "$",
}

// LaTeX style/sizing commands that take no text output (silently consumed).
var latexSilentCmds = map[string]bool{
	"displaystyle": true, "textstyle": true, "scriptstyle": true, "scriptscriptstyle": true,
	"limits": true, "nolimits": true, "nonumber": true, "notag": true,
	"big": true, "Big": true, "bigg": true, "Bigg": true,
	"bigl": true, "bigr": true, "Bigl": true, "Bigr": true,
	"biggl": true, "biggr": true, "Biggl": true, "Biggr": true,
	"bigm": true, "Bigm": true, "biggm": true, "Biggm": true,
	"rm": true, "bf": true, "it": true, "sf": true, "tt": true, "cal": true,
	"sl": true, "sc": true, "tiny": true, "small": true, "normalsize": true,
	"large": true, "Large": true, "LARGE": true, "huge": true, "Huge": true,
	"mathstrut": true, "strut": true, "hfill": true, "cr": false,
}

// Standard upright math function names that take a following argument (e.g. \sin x, \cos^2 x).
var latexFuncNames = map[string]bool{
	"sin": true, "cos": true, "tan": true, "cot": true, "sec": true, "csc": true,
	"arcsin": true, "arccos": true, "arctan": true, "arccot": true, "arcsec": true, "arccsc": true,
	"sinh": true, "cosh": true, "tanh": true, "coth": true, "sech": true, "csch": true,
	"log": true, "ln": true, "lg": true, "exp": true,
	"lim": true, "limsup": true, "liminf": true,
	"max": true, "min": true, "sup": true, "inf": true,
	"arg": true, "deg": true, "det": true, "dim": true, "gcd": true,
	"hom": true, "ker": true, "Pr": true, "mod": true, "bmod": true,
	"sgn": true, "rank": true, "tr": true, "diag": true,
}

// Relation/binary operator commands that look best with surrounding spaces.
var latexSpacedOpCmds = map[string]bool{
	"times": true, "cdot": true, "div": true, "oplus": true, "otimes": true,
	"le": true, "leq": true, "leqslant": true, "ge": true, "geq": true, "geqslant": true,
	"ne": true, "neq": true, "approx": true, "equiv": true, "sim": true, "simeq": true, "cong": true,
	"propto": true, "ll": true, "gg": true, "perp": true, "parallel": true, "mid": true,
	"to": true, "rightarrow": true, "longrightarrow": true, "leftarrow": true, "longleftarrow": true,
	"leftrightarrow": true, "longleftrightarrow": true,
	"Rightarrow": true, "Longrightarrow": true, "Leftarrow": true, "Longleftarrow": true,
	"Leftrightarrow": true, "Longleftrightarrow": true, "iff": true, "implies": true, "mapsto": true,
	"in": true, "notin": true, "ni": true, "subset": true, "supset": true,
	"subseteq": true, "supseteq": true, "cup": true, "cap": true, "setminus": true,
	"land": true, "lor": true, "wedge": true, "vee": true,
}

var blackboardMap = map[string]string{
	"R": "ℝ", "N": "ℕ", "Z": "ℤ", "Q": "ℚ", "C": "ℂ", "E": "𝔼", "P": "ℙ", "H": "ℍ", "F": "𝔽",
}

var latexCmdRe = regexp.MustCompile(`\\[a-zA-Z]{2,}`)

// LooksLikeLatexMath returns true when the interior of \( ... \) or similar contains genuine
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
	hasLatexCmd := latexCmdRe.MatchString(s)
	if hasCJK && !hasLatexCmd {
		return false
	}
	if hasLatexCmd {
		return true
	}
	return strings.ContainsAny(s, "=^_+-*/<>∑∫√")
}

// RenderLatexToInlines converts a LaTeX expression into styled math Inline spans
// with native Unicode symbols, readable operator/function spacing, and real Super/Sub flags.
func RenderLatexToInlines(expr string) ([]Inline, string) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, ""
	}
	var out []Inline
	var plain strings.Builder

	lastChar := func() byte {
		s := plain.String()
		if len(s) == 0 {
			return 0
		}
		return s[len(s)-1]
	}

	lastRune := func() rune {
		s := plain.String()
		if s == "" {
			return 0
		}
		var r rune
		for _, ch := range s {
			r = ch
		}
		return r
	}

	trimTrailingSpace := func() {
		for len(out) > 0 && strings.HasSuffix(out[len(out)-1].Text, " ") {
			out[len(out)-1].Text = strings.TrimSuffix(out[len(out)-1].Text, " ")
			if out[len(out)-1].Text == "" {
				out = out[:len(out)-1]
			}
		}
		s := plain.String()
		trimmed := strings.TrimRight(s, " ")
		if len(trimmed) != len(s) {
			plain.Reset()
			plain.WriteString(trimmed)
		}
	}

	emit := func(txt string, sup, sub bool) {
		if txt == "" {
			return
		}
		// Collapse duplicate spaces
		if txt == " " {
			lc := lastChar()
			if lc == 0 || lc == ' ' || lc == '\n' || lc == '(' || lc == '[' || lc == '{' {
				return
			}
		}
		if len(out) > 0 && out[len(out)-1].Math && out[len(out)-1].Super == sup && out[len(out)-1].Sub == sub {
			out[len(out)-1].Text += txt
		} else {
			out = append(out, Inline{Text: txt, Math: true, Super: sup, Sub: sub})
		}
		plain.WriteString(txt)
	}

	emitSpacedOp := func(sym string, sup, sub bool) {
		if sup || sub {
			emit(sym, sup, sub)
			return
		}
		lc := lastChar()
		if lc != 0 && lc != ' ' && lc != '\n' && lc != '(' && lc != '[' {
			emit(" ", false, false)
		}
		emit(sym, false, false)
		emit(" ", false, false)
	}

	isUnaryContext := func() bool {
		lr := lastRune()
		switch lr {
		case 0, '\n', '(', '[', '{', ',', ';', '=', '+', '−', '±', '∓', '×', '·', '÷', '/', '≤', '≥', '≠', '≈', '≡', '→', '←', '↔', '⇒', '⇔', '⟨', '⌊', '⌈':
			return true
		case ' ':
			// Peek before space
			s := strings.TrimRight(plain.String(), " ")
			if s == "" {
				return true
			}
			var prev rune
			for _, ch := range s {
				prev = ch
			}
			switch prev {
			case '\n', '(', '[', '{', ',', ';', '=', '+', '−', '±', '∓', '×', '·', '÷', '/', '≤', '≥', '≠', '≈', '≡', '→', '←', '↔', '⇒', '⇔':
				return true
			}
		}
		return false
	}

	var parse func(s string, sup, sub bool)
	parse = func(s string, sup, sub bool) {
		i := 0
		for i < len(s) {
			ch := s[i]
			if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
				i++
				continue
			}
			if ch == '&' {
				// Alignment tab in aligned/align/cases/matrix environments
				i++
				continue
			}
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
						// Consume optional * and optional [6pt] spacing after \\
						if i < len(s) && s[i] == '*' {
							i++
						}
						for i < len(s) && s[i] == ' ' {
							i++
						}
						if i < len(s) && s[i] == '[' {
							if end := strings.IndexByte(s[i:], ']'); end > 0 && end <= 16 {
								i += end + 1
							}
						}
						trimTrailingSpace()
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
				if latexSilentCmds[cmd] {
					continue
				}
				switch cmd {
				case "left", "right":
					// Consume invisible delimiter '.' after \left or \right (e.g. \left. or \right.)
					if i < len(s) && s[i] == '.' {
						i++
					}
				case "cr":
					trimTrailingSpace()
					emit("\n", sup, sub)
				case "frac", "dfrac", "tfrac", "cfrac":
					num, next := readLatexGroup(s, i)
					den, next2 := readLatexGroup(s, next)
					i = next2
					wrapNum := needsFracParens(num)
					wrapDen := needsFracParens(den)
					wrapWhole := !sup && !sub && endsWithFuncName(out)
					if wrapWhole {
						trimTrailingSpace()
						emit("(", false, false)
					} else if !sup && !sub {
						lr := lastRune()
						if unicode.IsLetter(lr) {
							emit(" ", false, false)
						}
					}
					if wrapNum {
						emit("(", sup, sub)
					}
					parse(num, sup, sub)
					if wrapNum {
						emit(")", sup, sub)
					}
					if sup || sub {
						emit("/", sup, sub)
					} else {
						emit(" / ", sup, sub)
					}
					if wrapDen {
						emit("(", sup, sub)
					}
					parse(den, sup, sub)
					if wrapDen {
						emit(")", sup, sub)
					}
					if wrapWhole {
						emit(")", false, false)
					}
				case "binom", "dbinom", "tbinom":
					top, next := readLatexGroup(s, i)
					bot, next2 := readLatexGroup(s, next)
					i = next2
					emit("C(", sup, sub)
					parse(top, sup, sub)
					emit(", ", sup, sub)
					parse(bot, sup, sub)
					emit(")", sup, sub)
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
				case "text", "mathrm", "mathbf", "mathit", "operatorname", "mathcal", "boldsymbol",
					"textbf", "textit", "textrm", "textnormal", "mathsf", "mathtt", "mathfrak", "mathscr", "pmb", "mbox", "hbox":
					arg, next := readLatexGroup(s, i)
					i = next
					if cmd == "text" || cmd == "mbox" || cmd == "hbox" || cmd == "textrm" || cmd == "textnormal" {
						// Preserve internal spaces inside \text{...}
						emit(arg, sup, sub)
					} else {
						parse(arg, sup, sub)
					}
				case "mathbb":
					arg, next := readLatexGroup(s, i)
					i = next
					if bb, ok := blackboardMap[strings.TrimSpace(arg)]; ok {
						emit(bb, sup, sub)
					} else {
						emit(arg, sup, sub)
					}
				case "color", "hspace", "vspace", "kern", "mkern", "label", "phantom", "hphantom", "vphantom":
					_, next := readLatexGroup(s, i)
					i = next
				case "textcolor", "colorbox":
					_, next := readLatexGroup(s, i)
					body, next2 := readLatexGroup(s, next)
					i = next2
					parse(body, sup, sub)
				case "overset", "stackrel":
					_, next := readLatexGroup(s, i)
					base, next2 := readLatexGroup(s, next)
					i = next2
					parse(base, sup, sub)
				case "underset":
					subArg, next := readLatexGroup(s, i)
					base, next2 := readLatexGroup(s, next)
					i = next2
					parse(base, sup, sub)
					parse(subArg, false, true)
				case "pmod":
					arg, next := readLatexGroup(s, i)
					i = next
					emit(" (mod ", sup, sub)
					parse(arg, sup, sub)
					emit(")", sup, sub)
				case "hat", "bar", "vec", "tilde", "overline", "widehat", "widetilde", "dot", "ddot":
					arg, next := readLatexGroup(s, i)
					i = next
					parse(arg, sup, sub)
					switch cmd {
					case "hat", "widehat":
						emit("\u0302", sup, sub)
					case "bar", "overline":
						emit("\u0304", sup, sub)
					case "vec":
						emit("\u20D7", sup, sub)
					case "tilde", "widetilde":
						emit("\u0303", sup, sub)
					case "dot":
						emit("\u0307", sup, sub)
					case "ddot":
						emit("\u0308", sup, sub)
					}
				case "not":
					// Handle \not=, \not\in, \not\equiv, etc.
					if i < len(s) && s[i] == '=' {
						i++
						emitSpacedOp("≠", sup, sub)
					} else {
						emit("¬", sup, sub)
					}
				case "begin":
					env, next := readLatexGroup(s, i)
					i = next
					// Consume optional column spec for array / alignedat
					if env == "array" || env == "alignedat" {
						_, i = readLatexGroup(s, i)
					}
					switch env {
					case "cases":
						emit("{ ", sup, sub)
					case "pmatrix":
						emit("(", sup, sub)
					case "bmatrix":
						emit("[", sup, sub)
					case "vmatrix":
						emit("|", sup, sub)
					case "Vmatrix":
						emit("‖", sup, sub)
					}
				case "end":
					env, next := readLatexGroup(s, i)
					i = next
					switch env {
					case "pmatrix":
						emit(")", sup, sub)
					case "bmatrix":
						emit("]", sup, sub)
					case "vmatrix":
						emit("|", sup, sub)
					case "Vmatrix":
						emit("‖", sup, sub)
					}
				default:
					if repl, ok := latexSymbols[cmd]; ok {
						if latexSpacedOpCmds[cmd] {
							emitSpacedOp(repl, sup, sub)
						} else if cmd == "pm" || cmd == "mp" {
							if isUnaryContext() {
								emit(repl, sup, sub)
							} else {
								emitSpacedOp(repl, sup, sub)
							}
						} else {
							emit(repl, sup, sub)
						}
					} else if latexFuncNames[cmd] {
						// Space before function name if preceded by letter/digit/closing paren (e.g. 2\sin x\cos x)
						if !sup && !sub {
							lr := lastRune()
							if unicode.IsLetter(lr) || unicode.IsDigit(lr) || lr == ')' || lr == ']' {
								emit(" ", false, false)
							}
						}
						emit(cmd, sup, sub)
						// Space after function name if followed directly by a variable/number/command (not '(' or '^' or '_')
						if !sup && !sub && i < len(s) {
							nx := s[i]
							if isASCIILetter(nx) || (nx >= '0' && nx <= '9') || nx == '\\' {
								emit(" ", false, false)
							}
						}
					} else {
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
				// After superscript on a function (e.g. \cos^2 x), add space before a following identifier
				if !sup && !sub && i < len(s) {
					j := i
					for j < len(s) && s[j] == ' ' {
						j++
					}
					if j < len(s) && (isASCIILetter(s[j]) || (s[j] == '\\' && j+1 < len(s) && isASCIILetter(s[j+1]))) {
						// Only if we didn't just end a paren group followed by operator
						if j > i || isASCIILetter(s[j]) {
							// Check if previous token before ^ was a math function like cos/sin/tan
							if endsWithFuncSup(out) {
								emit(" ", false, false)
							}
						}
					}
				}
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
			if ch == '=' {
				emitSpacedOp("=", sup, sub)
				i++
				continue
			}
			if ch == '+' {
				if isUnaryContext() {
					emit("+", sup, sub)
				} else {
					emitSpacedOp("+", sup, sub)
				}
				i++
				continue
			}
			if ch == '-' {
				if isUnaryContext() {
					emit("−", sup, sub)
				} else {
					emitSpacedOp("−", sup, sub)
				}
				i++
				continue
			}
			if ch == ',' || ch == ';' {
				emit(s[i:i+1], sup, sub)
				if !sup && !sub {
					emit(" ", false, false)
				}
				i++
				continue
			}
			emit(s[i:i+1], sup, sub)
			i++
		}
	}

	parse(expr, false, false)
	trimTrailingSpace()
	// Also trim leading spaces on each line
	return out, plain.String()
}

func endsWithFuncName(out []Inline) bool {
	if len(out) == 0 {
		return false
	}
	prev := strings.TrimSpace(out[len(out)-1].Text)
	for fn := range latexFuncNames {
		if prev == fn || strings.HasSuffix(prev, " "+fn) || strings.HasSuffix(prev, "\n"+fn) {
			return true
		}
	}
	return false
}

func endsWithFuncSup(out []Inline) bool {
	if len(out) < 2 || !out[len(out)-1].Super {
		return false
	}
	prev := strings.TrimSpace(out[len(out)-2].Text)
	for fn := range latexFuncNames {
		if strings.HasSuffix(prev, fn) {
			return true
		}
	}
	return false
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func readLatexGroup(s string, i int) (string, int) {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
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
	// Strip outer redundant braces like {\sin x}
	for len(s) >= 2 && s[0] == '{' && s[len(s)-1] == '}' {
		inner, next := readLatexGroup(s, 0)
		if next == len(s) {
			s = strings.TrimSpace(inner)
		} else {
			break
		}
	}
	if len(s) <= 2 {
		return false
	}
	if strings.ContainsAny(s, "+- ") {
		return true
	}
	// Multi-token expressions like 2\tan x or \sin x or \frac{...}{...}
	if strings.Contains(s, `\frac`) || strings.Contains(s, `\dfrac`) || strings.Contains(s, `\tfrac`) {
		return true
	}
	if strings.HasPrefix(s, `\text{`) && strings.HasSuffix(s, `}`) && strings.Count(s, "{") == 1 {
		return false
	}
	if strings.HasPrefix(s, `\mathrm{`) && strings.HasSuffix(s, `}`) && strings.Count(s, "{") == 1 {
		return false
	}
	// Single identifier with subscript/superscript like d_{k,i} doesn't need parens
	if strings.Contains(s, `\`) && !strings.HasPrefix(s, `\`) {
		return true
	}
	return false
}

// ExpandInlineMath splits plain text on $$...$$, \[...\], $...$, and genuine math \(...\)
// expressions, unescaping standard Markdown backslash escapes outside of math spans.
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
		// Inline $$...$$ (e.g. 「$$\text{score}(k \to i) = ...$$」 embedded inside a sentence)
		if s[i] == '$' && i+1 < len(s) && s[i+1] == '$' {
			if closeRel := findClosingDoubleDollar(s, i+2); closeRel > i+2 {
				inner := strings.TrimSpace(s[i+2 : closeRel])
				if inner != "" {
					if i > segStart {
						appendPlain(s[segStart:i])
					}
					inls, pl := RenderLatexToInlines(inner)
					out = append(out, inls...)
					plain.WriteString(pl)
					i = closeRel + 2
					segStart = i
					continue
				}
			}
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
		// Inline \[...\]
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '[' {
			if closeRel := strings.Index(s[i+2:], `\]`); closeRel > 0 {
				inner := strings.TrimSpace(s[i+2 : i+2+closeRel])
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

func findClosingDoubleDollar(s string, from int) int {
	for j := from; j+1 < len(s); j++ {
		if s[j] == '\\' && j+1 < len(s) {
			j++
			continue
		}
		if s[j] == '\n' {
			return -1
		}
		if s[j] == '$' && s[j+1] == '$' {
			return j
		}
	}
	return -1
}

func findClosingDollar(s string, from int) int {
	// Reject leading space after opening $ (e.g. "$ 10 and $ 20")
	if from >= len(s) || s[from] == ' ' || s[from] == '\t' || s[from] == '\n' {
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
			if j > from && (s[j-1] == ' ' || s[j-1] == '\t') {
				return -1
			}
			// Guard against currency pairs like "$10 to $20" where closing $ is immediately followed by a digit.
			if j+1 < len(s) && s[j+1] >= '0' && s[j+1] <= '9' {
				return -1
			}
			inner := s[from:j]
			// If opening $ is followed by a digit (currency-like "$10...$"), require real math tokens inside.
			if s[from] >= '0' && s[from] <= '9' && !LooksLikeLatexMath(inner) {
				return -1
			}
			return j
		}
	}
	return -1
}
