package engine

import (
	"os"
	"strings"
	"testing"
)

func sample(b *testing.B) string {
	s, err := os.ReadFile(os.Getenv("RR_SAMPLE"))
	if err != nil {
		b.Skip("provide RR_SAMPLE")
	}
	return strings.TrimSpace(string(s))
}

var output []ComposedParagraph
var opt = ComposeOptions{Rapid: true, Density: 2, Columns: 32}

func BenchmarkAnalysis(b *testing.B) {
	s := sample(b)
	for b.Loop() {
		d := Prepare(s)
		output = d.Compose(opt)
	}
}
func BenchmarkReflow(b *testing.B) {
	d := Prepare(sample(b))
	_ = d.Compose(opt)
	for b.Loop() {
		output = d.Compose(opt)
	}
}
func BenchmarkFirst12(b *testing.B) {
	s := sample(b)
	for b.Loop() {
		d := Prepare(s)
		for i := range 12 {
			_, _ = d.ComposeParagraph(i, opt)
		}
	}
}
func BenchmarkMove12(b *testing.B) {
	d := Prepare(sample(b))
	n := d.ParagraphCount() - 11
	if n < 1 {
		b.Skip("sample too short")
	}
	i := 0
	for b.Loop() {
		for k := range 12 {
			_, _ = d.ComposeParagraph(i+k, opt)
		}
		i = (i + 1) % n
	}
}
func BenchmarkPage12(b *testing.B) {
	s := sample(b)
	for b.Loop() {
		for d := range Pages(s, PrepareOptions{}, 12) {
			output, _ = d.View(0, d.ParagraphCount(), opt)
			break
		}
	}
}
func BenchmarkStableWindow(b *testing.B) {
	d := Prepare(sample(b))
	if d.ParagraphCount() < 12 {
		b.Skip("sample too short")
	}
	output, _ = d.View(0, 12, opt)
	for b.Loop() {
		output, _ = d.View(0, 12, opt)
	}
}
func BenchmarkMovingWindow(b *testing.B) {
	d := Prepare(sample(b))
	n := d.ParagraphCount() - 11
	if n < 1 {
		b.Skip("sample too short")
	}
	i := 0
	for b.Loop() {
		output, _ = d.View(i, i+12, opt)
		i = (i + 1) % n
	}
}
