package parser_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nicholasrossi0530/escpos-render/document"
	"github.com/nicholasrossi0530/escpos-render/parser"
	"github.com/nicholasrossi0530/escpos-render/profile"
)

func parse(t *testing.T, data ...byte) *document.Document {
	t.Helper()
	return parser.Parse(data, profile.P80mm)
}

// texts collects the text runs of a document.
func texts(d *document.Document) []document.Text {
	var out []document.Text
	for _, e := range d.Elements {
		if t, ok := e.(document.Text); ok {
			out = append(out, t)
		}
	}
	return out
}

func TestPlainTextAndLineFeed(t *testing.T) {
	d := parse(t, 'h', 'i', 0x0A)
	if len(d.Elements) != 2 {
		t.Fatalf("want 2 elements, got %#v", d.Elements)
	}
	txt := d.Elements[0].(document.Text)
	if txt.Text != "hi" || txt.Style.Font != "A" || txt.Style.Width != 1 {
		t.Errorf("unexpected run %#v", txt)
	}
	if _, ok := d.Elements[1].(document.LineFeed); !ok {
		t.Errorf("want LineFeed, got %#v", d.Elements[1])
	}
}

func TestInitResetsToProfileDefaultFont(t *testing.T) {
	// The TM-U220 powers on in font B (ESC M default n=1 per the
	// Epson command reference), so ESC @ must restore font B on
	// that profile, font A on thermal profiles.
	data := []byte{0x1B, '@', 'x'}
	d := parser.Parse(data, profile.TMU220B)
	if got := texts(d)[0].Style.Font; got != "B" {
		t.Errorf("tm-u220b default font after init = %q, want B", got)
	}
	d = parser.Parse(data, profile.P80mm)
	if got := texts(d)[0].Style.Font; got != "A" {
		t.Errorf("80mm default font after init = %q, want A", got)
	}
}

func TestBoldUsesLSB(t *testing.T) {
	// ESC E: only the least significant bit of n matters.
	d := parse(t, 0x1B, 'E', 1, 'a', 0x1B, 'E', 2, 'b', 0x1B, 'E', 255, 'c')
	runs := texts(d)
	want := []bool{true, false, true}
	for i, r := range runs {
		if r.Style.Bold != want[i] {
			t.Errorf("run %d bold = %v, want %v", i, r.Style.Bold, want[i])
		}
	}
}

func TestUnderlineLevels(t *testing.T) {
	d := parse(t, 0x1B, '-', 49, 'a', 0x1B, '-', 2, 'b', 0x1B, '-', 0, 'c')
	runs := texts(d)
	want := []int{1, 2, 0}
	for i, r := range runs {
		if r.Style.Underline != want[i] {
			t.Errorf("run %d underline = %d, want %d", i, r.Style.Underline, want[i])
		}
	}
	d = parse(t, 0x1B, '-', 9, 'x')
	if _, ok := d.Elements[0].(document.Ignored); !ok {
		t.Errorf("out-of-range ESC - should be Ignored, got %#v", d.Elements[0])
	}
}

func TestPrintModeBits(t *testing.T) {
	// ESC ! bit 0 font, bit 3 emphasized, bit 4 double height,
	// bit 5 double width, bit 7 underline.
	d := parse(t, 0x1B, '!', 0xB9, 'x')
	got := texts(d)[0].Style
	want := document.Style{Font: "B", Bold: true, Underline: 1, Width: 2, Height: 2}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("style = %#v, want %#v", got, want)
	}
	// ESC ! 0 resets everything it governs.
	d = parse(t, 0x1B, '!', 0xB9, 0x1B, '!', 0x00, 'x')
	got = texts(d)[0].Style
	want = document.Style{Font: "A", Width: 1, Height: 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("style after reset = %#v, want %#v", got, want)
	}
}

func TestCharSizeNibbles(t *testing.T) {
	// GS !: bits 0-2 height, bits 4-6 width, each magnification
	// minus one.
	d := parse(t, 0x1D, '!', 0x77, 'x')
	got := texts(d)[0].Style
	if got.Width != 8 || got.Height != 8 {
		t.Errorf("size = %dx%d, want 8x8", got.Width, got.Height)
	}
	d = parse(t, 0x1D, '!', 0x01, 'x')
	got = texts(d)[0].Style
	if got.Width != 1 || got.Height != 2 {
		t.Errorf("size = %dx%d, want 1x2 (double height)", got.Width, got.Height)
	}
}

func TestJustifyOnlyAtLineStart(t *testing.T) {
	d := parse(t, 0x1B, 'a', 1, 'x', 0x1B, 'a', 2, 'y', 0x0A)
	runs := texts(d)
	if runs[0].Align != "center" {
		t.Errorf("align = %q, want center", runs[0].Align)
	}
	var ignored *document.Ignored
	for _, e := range d.Elements {
		if ig, ok := e.(document.Ignored); ok {
			ignored = &ig
		}
	}
	if ignored == nil || ignored.Command != "ESC a" {
		t.Fatalf("mid-line ESC a should be recorded as ignored, elements %#v", d.Elements)
	}
	// The mid-line change must not leak into the rest of the line.
	for _, r := range runs {
		if r.Align != "center" {
			t.Errorf("run %q align = %q, want center", r.Text, r.Align)
		}
	}
}

func TestColorOnlyAtLineStart(t *testing.T) {
	d := parse(t, 0x1B, 'r', 1, 'x', 0x1B, 'r', 0, 'y', 0x0A)
	runs := texts(d)
	if len(runs) != 2 {
		t.Fatalf("want 2 runs split by the ignored-command record, got %#v", runs)
	}
	// The mid-line ESC r is discarded, so both runs stay red.
	for i, r := range runs {
		if !r.Style.Red {
			t.Errorf("run %d (%q) should still be red", i, r.Text)
		}
	}
}

func TestFeeds(t *testing.T) {
	d := parse(t, 0x1B, 'd', 3, 0x1B, 'J', 60)
	if f := d.Elements[0].(document.Feed); f.Lines != 3 {
		t.Errorf("feed lines = %d, want 3", f.Lines)
	}
	if f := d.Elements[1].(document.FeedUnits); f.Units != 60 {
		t.Errorf("feed units = %d, want 60", f.Units)
	}
}

func TestCutVariants(t *testing.T) {
	d := parse(t,
		0x1D, 'V', 0,
		0x1D, 'V', 49,
		0x1D, 'V', 66, 5,
		0x1D, 'V', 65, 0,
	)
	want := []document.Cut{
		{Variant: "full", FeedUnits: -1},
		{Variant: "partial", FeedUnits: -1},
		{Variant: "partial", FeedUnits: 5},
		{Variant: "full", FeedUnits: 0},
	}
	for i, w := range want {
		if got := d.Elements[i].(document.Cut); got != w {
			t.Errorf("cut %d = %#v, want %#v", i, got, w)
		}
	}
}

func TestDrawerKickPulse(t *testing.T) {
	// crustlogic-api emits ESC p 0 25 250: pin 2, 50 ms on,
	// 500 ms off (t x 2 ms per the ESC p reference).
	d := parse(t, 0x1B, 'p', 0, 25, 250)
	got := d.Elements[0].(document.DrawerKick)
	want := document.DrawerKick{Pin: 2, OnMs: 50, OffMs: 500}
	if got != want {
		t.Errorf("kick = %#v, want %#v", got, want)
	}
	d = parse(t, 0x1B, 'p', 49, 10, 10)
	if got := d.Elements[0].(document.DrawerKick).Pin; got != 5 {
		t.Errorf("pin = %d, want 5", got)
	}
}

func TestCodepageDecoding(t *testing.T) {
	// CP437 0xA4 is n-tilde; Windows-1252 0xE9 is e-acute; an
	// unmapped page degrades to U+FFFD without corrupting ASCII.
	d := parse(t,
		0xA4,
		0x1B, 't', 16, 0xE9,
		0x1B, 't', 20, 'o', 'k', 0xA0,
	)
	runs := texts(d)
	if runs[0].Text != "ñ" {
		t.Errorf("CP437 0xA4 = %q, want ñ", runs[0].Text)
	}
	if runs[1].Text != "é" {
		t.Errorf("CP1252 0xE9 = %q, want é", runs[1].Text)
	}
	if runs[2].Text != "ok�" {
		t.Errorf("unmapped page text = %q, want ok�", runs[2].Text)
	}
	cp := d.Elements[1].(document.Codepage)
	if cp.Page != 16 || cp.Charset != "Windows-1252" {
		t.Errorf("codepage element = %#v", cp)
	}
}

func TestRasterImage(t *testing.T) {
	data := []byte{0x1D, 'v', '0', 3, 2, 0, 4, 0}
	data = append(data, make([]byte, 8)...)
	d := parse(t, data...)
	img := d.Elements[0].(document.Image)
	if img.WidthDots != 16 || img.HeightDots != 4 || img.ScaleX != 2 || img.ScaleY != 2 {
		t.Errorf("image = %#v", img)
	}
	if len(img.Data) != 8 {
		t.Errorf("data length = %d, want 8", len(img.Data))
	}
}

func TestRasterImageTruncated(t *testing.T) {
	d := parse(t, 0x1D, 'v', '0', 0, 2, 0, 4, 0, 0xFF)
	img := d.Elements[0].(document.Image)
	if len(img.Data) != 1 {
		t.Errorf("truncated data length = %d, want 1", len(img.Data))
	}
	if len(d.Warnings) == 0 || !strings.Contains(d.Warnings[0], "truncated GS v 0") {
		t.Errorf("want truncation warning, got %v", d.Warnings)
	}
}

func TestBarcodes(t *testing.T) {
	var data []byte
	data = append(data, 0x1D, 'k', 4)
	data = append(data, []byte("ABC")...)
	data = append(data, 0)
	data = append(data, 0x1D, 'k', 73, 2, 'h', 'i')
	d := parse(t, data...)
	b0 := d.Elements[0].(document.Barcode)
	if b0.Symbology != "CODE39" || b0.Data != "ABC" {
		t.Errorf("form A barcode = %#v", b0)
	}
	b1 := d.Elements[1].(document.Barcode)
	if b1.Symbology != "CODE128" || b1.Data != "hi" {
		t.Errorf("form B barcode = %#v", b1)
	}
}

func TestQRStoreAndPrint(t *testing.T) {
	var data []byte
	payload := "hello"
	storeLen := len(payload) + 3
	data = append(data, 0x1D, '(', 'k', byte(storeLen), 0, 49, 80, 48)
	data = append(data, []byte(payload)...)
	data = append(data, 0x1D, '(', 'k', 3, 0, 49, 81, 48)
	d := parse(t, data...)
	qr := d.Elements[0].(document.QRCode)
	if qr.Data != "hello" {
		t.Errorf("qr data = %q, want hello", qr.Data)
	}
}

func TestUnsupportedIsVisibleAndResyncs(t *testing.T) {
	// ESC * consumes its declared data length so following bytes
	// parse as text again.
	var data []byte
	data = append(data, 0x1B, '*', 0, 4, 0)
	data = append(data, 0xAA, 0xBB, 0xCC, 0xDD)
	data = append(data, []byte("after")...)
	d := parse(t, data...)
	u := d.Elements[0].(document.Unsupported)
	if !strings.Contains(u.Command, "ESC *") {
		t.Errorf("unsupported command = %q", u.Command)
	}
	if got := texts(d)[0].Text; got != "after" {
		t.Errorf("resynced text = %q, want after", got)
	}
}

func TestTruncatedCommandWarns(t *testing.T) {
	d := parse(t, 'x', 0x1B, 'E')
	if len(d.Warnings) != 1 || !strings.Contains(d.Warnings[0], "ESC E") {
		t.Errorf("warnings = %v", d.Warnings)
	}
}

func TestCanonicalJSONIsStable(t *testing.T) {
	data := []byte{0x1B, '@', 'h', 'i', 0x0A, 0x1D, 'V', 66, 0}
	d1 := parser.Parse(data, profile.P80mm)
	d2 := parser.Parse(data, profile.P80mm)
	j1, err := d1.MarshalCanonical()
	if err != nil {
		t.Fatal(err)
	}
	j2, err := d2.MarshalCanonical()
	if err != nil {
		t.Fatal(err)
	}
	if string(j1) != string(j2) {
		t.Error("canonical JSON differs between identical parses")
	}
}

// The TM-U220 family does not implement GS !. Epson's supported-command
// list for the model includes ESC ! but omits GS ! entirely, so a
// producer that builds its character sizing on GS ! gets no size change
// on that hardware. The parser must model the silence rather than the
// intent, because a golden that shows double-size text the printer
// would never produce defeats the point of rendering at all.
func TestGSExclamationIgnoredOnTMU220B(t *testing.T) {
	stream := []byte{
		0x1B, '@',
		0x1D, '!', 0x11, // GS ! 2x height, 2x width
		'B', 'I', 'G', '\n',
	}

	t.Run("ignored on tm-u220b", func(t *testing.T) {
		doc := parser.Parse(stream, profile.TMU220B)

		var ignored *document.Ignored
		var text *document.Text
		for i := range doc.Elements {
			switch e := doc.Elements[i].(type) {
			case document.Ignored:
				ignored = &e
			case document.Text:
				text = &e
			}
		}
		if ignored == nil {
			t.Fatal("GS ! was applied, want it recorded as ignored")
		}
		if ignored.Command != "GS !" {
			t.Errorf("ignored command = %q, want %q", ignored.Command, "GS !")
		}
		if text == nil {
			t.Fatal("no text element")
		}
		if text.Style.Height != 1 || text.Style.Width != 1 {
			t.Errorf("style = %dx%d, want 1x1 (the device ignores GS !)",
				text.Style.Width, text.Style.Height)
		}
		// The power-on font is B and nothing selected another, so the
		// run must still be font B.
		if text.Style.Font != "B" {
			t.Errorf("font = %q, want B", text.Style.Font)
		}
	})

	// The generic thermal profiles have no such restriction, so the
	// same bytes must still scale there. This guards the gate itself:
	// a bug that ignored GS ! everywhere would pass the case above.
	t.Run("applied on 80mm", func(t *testing.T) {
		doc := parser.Parse(stream, profile.P80mm)

		var text *document.Text
		for i := range doc.Elements {
			if e, ok := doc.Elements[i].(document.Text); ok {
				text = &e
			}
		}
		if text == nil {
			t.Fatal("no text element")
		}
		if text.Style.Height != 2 || text.Style.Width != 2 {
			t.Errorf("style = %dx%d, want 2x2", text.Style.Width, text.Style.Height)
		}
	})
}

// ESC ! is the size path the TM-U220 does implement, and it carries the
// font in bit 0 alongside the size bits. A producer targeting this
// model composes one ESC ! rather than combining ESC M, ESC E, and
// GS !, which is also the only way to avoid the documented override
// interactions between them.
func TestESCExclamationCarriesFontAndSizeOnTMU220B(t *testing.T) {
	// bit 0 clear selects font A, bit 3 emphasized, bit 4 double
	// height, bit 5 double width.
	stream := []byte{
		0x1B, '@',
		0x1B, '!', 0x08 | 0x10 | 0x20,
		'H', 'O', 'T', '\n',
	}
	doc := parser.Parse(stream, profile.TMU220B)

	var text *document.Text
	for i := range doc.Elements {
		if e, ok := doc.Elements[i].(document.Text); ok {
			text = &e
		}
	}
	if text == nil {
		t.Fatal("no text element")
	}
	if text.Style.Font != "A" {
		t.Errorf("font = %q, want A (ESC ! bit 0 clear)", text.Style.Font)
	}
	if !text.Style.Bold {
		t.Error("bold = false, want true (ESC ! bit 3)")
	}
	if text.Style.Height != 2 || text.Style.Width != 2 {
		t.Errorf("style = %dx%d, want 2x2 (ESC ! bits 4 and 5)",
			text.Style.Width, text.Style.Height)
	}
}
