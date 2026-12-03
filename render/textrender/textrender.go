// Package textrender renders a parsed document as plain text: the
// fastest deterministic golden format and the easiest to diff. Styles
// do not survive (plain text has no bold), but content, alignment,
// wrapping, feeds, and every marker do.
package textrender

import (
	"fmt"
	"strings"

	"github.com/nicholasrossi0530/escpos-render/document"
	"github.com/nicholasrossi0530/escpos-render/internal/layout"
	"github.com/nicholasrossi0530/escpos-render/profile"
	"github.com/nicholasrossi0530/escpos-render/render"
)

// Render returns the plain-text rendering of doc, annotated.
func Render(doc *document.Document, prof profile.Profile) string {
	return RenderWith(doc, prof, render.Options{})
}

// RenderWith is Render with presentation options. Pass
// render.Options{PaperOnly: true} to drop the bracketed annotations and
// leave only what prints.
func RenderWith(doc *document.Document, prof profile.Profile, opts render.Options) string {
	res := layout.Layout(doc, prof)
	if opts.PaperOnly {
		res = res.PaperOnly()
	}
	if budget, bounded := opts.LineBudget(); bounded {
		res = res.Truncate(budget)
	}
	var b strings.Builder
	for _, row := range res.Rows {
		switch row.Kind {
		case "text":
			b.WriteString(textLine(row, res))
			b.WriteByte('\n')
		case "feed":
			for i := 0; i < blankLines(row); i++ {
				b.WriteByte('\n')
			}
		case "cut":
			b.WriteString(rule(fmt.Sprintf("%s cut", row.Cut.Variant), prof.ColumnsA))
			b.WriteByte('\n')
		case "kick":
			fmt.Fprintf(&b, "[drawer kick: pin %d, %dms on, %dms off]\n",
				row.Kick.Pin, row.Kick.OnMs, row.Kick.OffMs)
		case "image":
			img := row.Image
			fmt.Fprintf(&b, "[image: %dx%d dots", img.WidthDots, img.HeightDots)
			if img.ScaleX > 1 || img.ScaleY > 1 {
				fmt.Fprintf(&b, ", scale %dx%d", img.ScaleX, img.ScaleY)
			}
			b.WriteString("]\n")
		case "barcode":
			fmt.Fprintf(&b, "[barcode %s %q]\n", row.Barcode.Symbology, row.Barcode.Data)
		case "qr":
			fmt.Fprintf(&b, "[qr %q]\n", row.QR.Data)
		case "marker":
			fmt.Fprintf(&b, "[%s]\n", row.Marker)
		}
	}
	return b.String()
}

// blankLines converts a feed row to whole blank lines. ESC J motion
// units are approximated at 30 units per line, the default line
// spacing on the thermal models this tool profiles.
func blankLines(row layout.Row) int {
	if row.Lines > 0 {
		return row.Lines
	}
	return (row.Units + 29) / 30
}

// textLine joins the row's segments and applies alignment padding in
// font A columns.
func textLine(row layout.Row, res *layout.Result) string {
	var b strings.Builder
	for _, seg := range row.Segments {
		// Width multipliers stretch each rune visually; plain
		// text approximates by letter-spacing with blanks.
		if seg.Style.Width > 1 {
			pad := strings.Repeat(" ", seg.Style.Width-1)
			for _, r := range seg.Text {
				b.WriteRune(r)
				b.WriteString(pad)
			}
		} else {
			b.WriteString(seg.Text)
		}
	}
	line := strings.TrimRight(b.String(), " ")
	// Occupied width in font A columns, rounded up.
	microPerColA := res.LineMicro / res.Profile.ColumnsA
	used := (row.WidthMicro + microPerColA - 1) / microPerColA
	pad := res.Profile.ColumnsA - used
	if pad < 0 {
		pad = 0
	}
	switch row.Align {
	case "center":
		return strings.Repeat(" ", pad/2) + line
	case "right":
		return strings.Repeat(" ", pad) + line
	}
	return line
}

// rule draws a full-width marker line with an inset label, e.g.
// ----------[ partial cut ]----------
func rule(label string, cols int) string {
	inner := fmt.Sprintf("[ %s ]", label)
	dashes := cols - len(inner)
	if dashes < 2 {
		return inner
	}
	left := dashes / 2
	return strings.Repeat("-", left) + inner + strings.Repeat("-", dashes-left)
}
