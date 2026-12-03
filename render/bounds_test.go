package render_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/nicholasrossi0530/escpos-render/parser"
	"github.com/nicholasrossi0530/escpos-render/profile"
	"github.com/nicholasrossi0530/escpos-render/render"
	"github.com/nicholasrossi0530/escpos-render/render/pngrender"
	"github.com/nicholasrossi0530/escpos-render/render/textrender"
)

// A stream can ask for far more paper than it spends bytes on. These
// tests pin the bound, because the failure mode is a CI runner dying
// on a corrupt fixture instead of a golden going red.

// feedBomb is 33 copies of "ESC d 255": 99 bytes asking for 8,415
// blank lines.
func feedBomb() []byte {
	var b bytes.Buffer
	for i := 0; i < 33; i++ {
		b.Write([]byte{0x1B, 'd', 0xFF})
	}
	return b.Bytes()
}

func TestFeedBombIsBounded(t *testing.T) {
	doc := parser.Parse(feedBomb(), profile.P80mm)

	img := pngrender.Render(doc, profile.P80mm)
	// DefaultMaxLines lines at 18 px, plus margins and the marker row.
	if maxPx := (render.DefaultMaxLines + 4) * 18; img.Bounds().Dy() > maxPx {
		t.Errorf("png height = %d px, want <= %d", img.Bounds().Dy(), maxPx)
	}

	txt := textrender.Render(doc, profile.P80mm)
	if got := strings.Count(txt, "\n"); got > render.DefaultMaxLines+2 {
		t.Errorf("text lines = %d, want <= %d", got, render.DefaultMaxLines+2)
	}
	if !strings.Contains(txt, "output truncated") {
		t.Error("truncation must be visible in the render, got no marker")
	}
}

func TestExplicitMaxLines(t *testing.T) {
	doc := parser.Parse(feedBomb(), profile.P80mm)
	txt := textrender.RenderWith(doc, profile.P80mm, render.Options{MaxLines: 10})
	if got := strings.Count(txt, "\n"); got > 12 {
		t.Errorf("MaxLines 10 produced %d lines", got)
	}
	if !strings.Contains(txt, "truncated at 10 lines") {
		t.Errorf("marker should name the limit, got:\n%s", txt)
	}
}

func TestNegativeMaxLinesIsUnbounded(t *testing.T) {
	doc := parser.Parse(feedBomb(), profile.P80mm)
	txt := textrender.RenderWith(doc, profile.P80mm, render.Options{MaxLines: -1})
	if got := strings.Count(txt, "\n"); got < 8000 {
		t.Errorf("unbounded render produced only %d lines", got)
	}
	if strings.Contains(txt, "output truncated") {
		t.Error("unbounded render must not truncate")
	}
}

func TestShortStreamIsNotTruncated(t *testing.T) {
	doc := parser.Parse([]byte("hello\nworld\n"), profile.P80mm)
	if txt := textrender.Render(doc, profile.P80mm); strings.Contains(txt, "output truncated") {
		t.Errorf("ordinary stream must render whole, got:\n%s", txt)
	}
}

// A GS v 0 header declaring 65535 raster rows with no data behind it
// must not reserve space for rows the stream never sent.
func TestRasterHeaderCannotInflateHeight(t *testing.T) {
	doc := parser.Parse([]byte{0x1D, 'v', '0', 0, 0xFF, 0xFF, 0xFF, 0xFF}, profile.P80mm)
	img := pngrender.Render(doc, profile.P80mm)
	if img.Bounds().Dy() > 200 {
		t.Errorf("8 bytes produced a %d px tall image; header height must be clamped to the data present", img.Bounds().Dy())
	}
	if len(doc.Warnings) == 0 {
		t.Error("a truncated raster must still warn")
	}
}
