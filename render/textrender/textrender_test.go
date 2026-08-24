package textrender_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicholasrossi0530/escpos-render/internal/fixtures"
	"github.com/nicholasrossi0530/escpos-render/parser"
	"github.com/nicholasrossi0530/escpos-render/profile"
	"github.com/nicholasrossi0530/escpos-render/render"
	"github.com/nicholasrossi0530/escpos-render/render/textrender"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestTextGoldens(t *testing.T) {
	for _, fx := range fixtures.Named() {
		t.Run(fx.Name, func(t *testing.T) {
			prof := profile.P80mm
			if fx.Name == "kitchen_ticket" {
				prof = profile.TMU220B
			}
			doc := parser.Parse(fx.Data, prof)
			got := textrender.Render(doc, prof)
			path := filepath.Join("testdata", fx.Name+".txt")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run with -update to create)", err)
			}
			if got != string(want) {
				t.Errorf("golden mismatch for %s\ngot:\n%s\nwant:\n%s", path, got, want)
			}
		})
	}
}

// TestRenderTwiceIdentical guards the core promise: the same bytes
// render identically on repeated runs.
func TestRenderTwiceIdentical(t *testing.T) {
	for _, fx := range fixtures.Named() {
		a := textrender.Render(parser.Parse(fx.Data, profile.P80mm), profile.P80mm)
		b := textrender.Render(parser.Parse(fx.Data, profile.P80mm), profile.P80mm)
		if a != b {
			t.Errorf("%s: text render differs between runs", fx.Name)
		}
	}
}

// PaperOnly is for showing someone what their receipt will look like,
// so it drops the bracketed annotations. The default stays annotated,
// because a golden that hides a discarded command defeats the point of
// rendering at all.
func TestPaperOnlyDropsAnnotationsNotInk(t *testing.T) {
	// GS ! is not a TM-U220 command, so the profile records it as
	// ignored and the default render annotates it.
	stream := []byte{
		0x1B, '@',
		0x1D, '!', 0x11,
		'H', 'E', 'L', 'L', 'O', '\n',
		0x1B, 'p', 0, 25, 250, // drawer kick
		0x1D, 'V', 66, 0, // partial cut
	}
	doc := parser.Parse(stream, profile.TMU220B)

	annotated := textrender.Render(doc, profile.TMU220B)
	clean := textrender.RenderWith(doc, profile.TMU220B, render.Options{PaperOnly: true})

	for _, want := range []string{"ignored GS !", "drawer kick", "cut"} {
		if !strings.Contains(annotated, want) {
			t.Errorf("default render is missing %q:\n%s", want, annotated)
		}
		if strings.Contains(clean, want) {
			t.Errorf("paper-only render still contains %q:\n%s", want, clean)
		}
	}
	// The ink survives, and it is the only thing left.
	if !strings.Contains(clean, "HELLO") {
		t.Errorf("paper-only render dropped the text:\n%s", clean)
	}
	if got := strings.TrimSpace(clean); got != "HELLO" {
		t.Errorf("paper-only render = %q, want just the printed line", got)
	}
}

// Dropped rather than blanked. An ignored command produces no paper
// motion on the device, so leaving an empty line in its place would
// invent a blank line the printer never prints.
func TestPaperOnlyLeavesNoBlankLineBehind(t *testing.T) {
	stream := []byte{
		0x1B, '@',
		0x1D, '!', 0x11,
		'A', '\n',
		0x1D, '!', 0x00,
		'B', '\n',
	}
	doc := parser.Parse(stream, profile.TMU220B)
	clean := textrender.RenderWith(doc, profile.TMU220B, render.Options{PaperOnly: true})

	if clean != "A\nB\n" {
		t.Errorf("paper-only render = %q, want %q", clean, "A\nB\n")
	}
}
