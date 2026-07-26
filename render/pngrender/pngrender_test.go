package pngrender_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/nicholasrossi0530/escpos-render/internal/fixtures"
	"github.com/nicholasrossi0530/escpos-render/parser"
	"github.com/nicholasrossi0530/escpos-render/profile"
	"github.com/nicholasrossi0530/escpos-render/render/pngrender"
)

var update = flag.Bool("update", false, "rewrite golden files")

func render(t *testing.T, data []byte, prof profile.Profile) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := pngrender.Encode(&buf, parser.Parse(data, prof), prof); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPNGGoldens(t *testing.T) {
	for _, fx := range fixtures.Named() {
		t.Run(fx.Name, func(t *testing.T) {
			prof := profile.P80mm
			if fx.Name == "kitchen_ticket" {
				prof = profile.TMU220B
			}
			got := render(t, fx.Data, prof)
			path := filepath.Join("testdata", fx.Name+".png")
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run with -update to create)", err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("PNG golden mismatch for %s (%d vs %d bytes)", path, len(got), len(want))
			}
		})
	}
}

// TestRenderTwiceIdentical is the determinism contract at the pixel
// and encoder level: two renders of the same bytes are byte-equal.
func TestRenderTwiceIdentical(t *testing.T) {
	for _, fx := range fixtures.Named() {
		a := render(t, fx.Data, profile.P80mm)
		b := render(t, fx.Data, profile.P80mm)
		if !bytes.Equal(a, b) {
			t.Errorf("%s: PNG render differs between runs", fx.Name)
		}
	}
}
