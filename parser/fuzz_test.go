package parser_test

import (
	"testing"

	"github.com/nicholasrossi0530/escpos-render/internal/fixtures"
	"github.com/nicholasrossi0530/escpos-render/parser"
	"github.com/nicholasrossi0530/escpos-render/profile"
	"github.com/nicholasrossi0530/escpos-render/render"
	"github.com/nicholasrossi0530/escpos-render/render/pngrender"
	"github.com/nicholasrossi0530/escpos-render/render/textrender"
)

// FuzzParse exercises the parser's central promise: it never fails.
// Malformed input is supposed to become warnings and visible
// Unsupported elements, which means a panic on any byte sequence is a
// bug by definition and not merely bad input.
//
// The whole pipeline runs, not just Parse, because the parser can
// satisfy its own contract and still hand a renderer something it
// cannot draw. Truncated raster headers did exactly that.
//
// Seeds are the committed fixtures, so the corpus starts from streams
// that already reach most command handlers and mutates outward from
// there.
func FuzzParse(f *testing.F) {
	for _, fx := range fixtures.Named() {
		f.Add(fx.Data)
	}
	// Command prefixes with their arguments cut off, the shape most
	// likely to walk a parser off the end of its input.
	for _, seed := range [][]byte{
		{},
		{0x1B},
		{0x1D},
		{0x1B, '!'},
		{0x1D, '!'},
		{0x1D, 'v', '0', 0, 0xFF, 0xFF, 0xFF, 0xFF},
		{0x1D, '(', 'k', 0xFF, 0xFF, 49, 80, 48},
		{0x1D, 'k', 73, 0xFF},
		{0x1B, 'd', 0xFF},
	} {
		f.Add(seed)
	}

	profiles := []profile.Profile{profile.P80mm, profile.P58mm, profile.TMU220B}

	f.Fuzz(func(t *testing.T, data []byte) {
		for _, prof := range profiles {
			doc := parser.Parse(data, prof)
			if doc == nil {
				t.Fatalf("Parse returned nil for profile %s", prof.Name)
			}
			if _, err := doc.MarshalCanonical(); err != nil {
				t.Fatalf("MarshalCanonical: %v", err)
			}
			// Bounded by default; an unbounded render on fuzz input
			// would exhaust the machine rather than find a bug.
			_ = textrender.Render(doc, prof)
			_ = pngrender.Render(doc, prof)
			_ = textrender.RenderWith(doc, prof, render.Options{PaperOnly: true})
		}
	})
}

// FuzzParseIsDeterministic pins the property the golden format depends
// on: the same bytes always produce the same document. A golden format
// that flakes is worse than no golden at all.
func FuzzParseIsDeterministic(f *testing.F) {
	for _, fx := range fixtures.Named() {
		f.Add(fx.Data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := parser.Parse(data, profile.P80mm).MarshalCanonical()
		if err != nil {
			t.Fatalf("first marshal: %v", err)
		}
		b, err := parser.Parse(data, profile.P80mm).MarshalCanonical()
		if err != nil {
			t.Fatalf("second marshal: %v", err)
		}
		if string(a) != string(b) {
			t.Fatalf("parse is not deterministic\nfirst:  %s\nsecond: %s", a, b)
		}
	})
}
