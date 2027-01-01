package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// Optional local regression corpus. Never bundle the source sentences.
func TestCorpus(t *testing.T) {
	dir := os.Getenv("RR_DATA")
	if dir == "" {
		t.Skip("set RR_DATA to the UD corpus directory")
	}
	for _, k := range []string{"test", "zh"} {
		data, err := os.ReadFile(filepath.Join(dir, k+".conllu"))
		if err != nil {
			t.Fatal(err)
		}
		pred, gold, hit := 0, 0, 0
		for _, s := range strings.Split(strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")), "\n\n") {
			var b strings.Builder
			g := map[int]bool{}
			for _, l := range strings.Split(s, "\n") {
				f := strings.Split(l, "\t")
				if len(f) < 2 || strings.Trim(f[0], "0123456789") != "" {
					continue
				}
				b.WriteString(f[1])
				g[b.Len()] = true
			}
			raw := b.String()
			if raw == "" {
				continue
			}
			d := Prepare(raw)
			p := d.paras[0]
			cuts := map[int]bool{}
			for _, tok := range p.tokens {
				cuts[p.runeBytes[tok.z]] = true
			}
			han := false
			for i, r := range raw {
				next := unicode.Is(unicode.Han, r)
				if han && next {
					if cuts[i] {
						pred++
					}
					if g[i] {
						gold++
						if cuts[i] {
							hit++
						}
					}
				}
				han = next
			}
		}
		t.Logf("%s TP=%d predicted=%d gold=%d F1=%.6f", k, hit, pred, gold, float64(2*hit)/float64(pred+gold))
	}
}
