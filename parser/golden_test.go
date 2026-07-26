package parser_test

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/nicholasrossi0530/escpos-render/internal/fixtures"
	"github.com/nicholasrossi0530/escpos-render/parser"
	"github.com/nicholasrossi0530/escpos-render/profile"
)

var update = flag.Bool("update", false, "rewrite golden files")

// TestJSONGoldens is the primary golden suite: every fixture stream
// parses to a stable canonical JSON document. Run with -update to
// regenerate after an intentional change.
func TestJSONGoldens(t *testing.T) {
	for _, fx := range fixtures.Named() {
		t.Run(fx.Name, func(t *testing.T) {
			prof := profile.P80mm
			if fx.Name == "kitchen_ticket" {
				// The kitchen ticket golden runs on the
				// profile of the printer it really targets.
				prof = profile.TMU220B
			}
			doc := parser.Parse(fx.Data, prof)
			got, err := doc.MarshalCanonical()
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", fx.Name+".json")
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
			if string(got) != string(want) {
				t.Errorf("golden mismatch for %s\ngot:\n%s\nwant:\n%s", path, got, want)
			}
		})
	}
}
