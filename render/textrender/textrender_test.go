package textrender_test

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/nicholasrossi0530/escpos-render/internal/fixtures"
	"github.com/nicholasrossi0530/escpos-render/parser"
	"github.com/nicholasrossi0530/escpos-render/profile"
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
