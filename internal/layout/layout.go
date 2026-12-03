// Package layout turns a parsed document into printable rows: text
// lines with wrapping applied, plus feeds, cuts, images, and marker
// rows. Both the text and PNG renderers consume rows so their line
// breaking always agrees.
//
// Horizontal positions use integer "micro" units, 1/(ColumnsA x
// ColumnsB) of the print zone, so mixed font A / font B lines wrap
// deterministically with no floating point.
package layout

import (
	"fmt"

	"github.com/nicholasrossi0530/escpos-render/document"
	"github.com/nicholasrossi0530/escpos-render/profile"
)

// Segment is a fragment of one text row in a single style.
type Segment struct {
	Text  string
	Style document.Style
	// StartMicro is the segment's start position in micro units.
	StartMicro int
	// RuneMicro is the width of each rune in micro units.
	RuneMicro int
}

// Row is one printable row. Exactly one field group is set, keyed by
// Kind.
type Row struct {
	Kind string // "text", "feed", "cut", "kick", "image", "barcode", "qr", "marker"

	// text
	Segments []Segment
	Align    string
	// HeightMult is the tallest height multiplier on the row.
	HeightMult int
	// WidthMicro is the total occupied width in micro units.
	WidthMicro int

	// feed: blank vertical space. Lines counts whole blank lines,
	// Units counts ESC J motion units (used when Lines is 0).
	Lines int
	Units int

	Cut     *document.Cut
	Kick    *document.DrawerKick
	Image   *document.Image
	Barcode *document.Barcode
	QR      *document.QRCode

	// marker: a visible non-print annotation (unsupported command,
	// ignored command, code page change).
	Marker string
}

// Result carries the rows and the micro-unit capacity of a line.
type Result struct {
	Rows      []Row
	LineMicro int // capacity of one line in micro units
	Profile   profile.Profile
}

// annotationKinds are the row kinds the renderers draw as a bracketed
// note rather than as ink. None of them moves paper on the device: a
// discarded command, a code page change, and a drawer kick all print
// nothing, and a cut is a mechanism rather than a mark.
var annotationKinds = map[string]bool{
	"marker": true,
	"kick":   true,
	"cut":    true,
}

// PaperOnly returns a copy of the result carrying only the rows that
// put ink on the paper, for a render meant to show someone what their
// receipt will look like rather than to diagnose a byte stream.
//
// The rows are dropped rather than blanked so they take no vertical
// space, which is what the device does with them.
func (r *Result) PaperOnly() *Result {
	rows := make([]Row, 0, len(r.Rows))
	for _, row := range r.Rows {
		if annotationKinds[row.Kind] {
			continue
		}
		rows = append(rows, row)
	}
	return &Result{Rows: rows, LineMicro: r.LineMicro, Profile: r.Profile}
}

// LineCost is the row's vertical extent in 1x text lines, the unit
// Truncate budgets in. It is a renderer-independent measure: the PNG
// and text renderers scale it differently, but they agree on which
// rows are tall.
func (r Row) LineCost() int {
	switch r.Kind {
	case "text":
		if r.HeightMult > 1 {
			return r.HeightMult
		}
		return 1
	case "feed":
		if r.Lines > 0 {
			return r.Lines
		}
		// ESC J moves Units motion units; 30 to a line, rounded up the
		// same way the text renderer rounds them.
		return (r.Units + 29) / 30
	case "image":
		if r.Image == nil {
			return 1
		}
		// 18 PNG pixels to a 1x line, which is what pngrender uses.
		return (r.Image.HeightDots*r.Image.ScaleY + 17) / 18
	case "barcode":
		return 4
	case "qr":
		return 4
	default:
		// cut, kick, marker: one line each.
		return 1
	}
}

// Truncate returns a copy of the result bounded to maxLines of
// vertical extent, with a marker row naming the bound appended when
// anything was dropped. It returns the receiver unchanged when the
// result already fits.
//
// The cut is made between rows, never inside one, so a truncated
// render is always a prefix of the full one plus the marker. That
// keeps a truncated golden diffable against an untruncated one.
func (r *Result) Truncate(maxLines int) *Result {
	if maxLines <= 0 {
		return r
	}
	used := 0
	for i, row := range r.Rows {
		cost := row.LineCost()
		if used+cost <= maxLines {
			used += cost
			continue
		}
		dropped := len(r.Rows) - i
		rows := make([]Row, 0, i+1)
		rows = append(rows, r.Rows[:i]...)
		rows = append(rows, Row{Kind: "marker", Marker: fmt.Sprintf(
			"output truncated at %d lines, %d more row(s) not rendered",
			maxLines, dropped)})
		return &Result{Rows: rows, LineMicro: r.LineMicro, Profile: r.Profile}
	}
	return r
}

// Layout flattens doc into rows using prof geometry.
func Layout(doc *document.Document, prof profile.Profile) *Result {
	l := &layouter{
		prof:      prof,
		lineMicro: prof.ColumnsA * prof.ColumnsB,
	}
	for _, e := range doc.Elements {
		l.element(e)
	}
	// A trailing run without LF would sit unprinted in a real
	// printer's buffer; render it anyway so test streams that
	// forget the final LF still show their content.
	l.closeLine()
	return &Result{Rows: l.rows, LineMicro: l.lineMicro, Profile: prof}
}

type layouter struct {
	prof      profile.Profile
	lineMicro int

	cur        []Segment
	curPos     int // next free position in micro units
	rows       []Row
	pending    bool   // cur holds an open line
	align      string // alignment of the open line
	justClosed bool   // closeLine flushed a text row on its last call
}

// runeMicro is the width of one rune in the given style.
func (l *layouter) runeMicro(s document.Style) int {
	return s.Width * l.lineMicro / l.prof.Columns(s.Font)
}

func (l *layouter) element(e document.Element) {
	switch e := e.(type) {
	case document.Init:
		// State reset already applied by the parser; no row.
	case document.Text:
		l.text(e)
	case document.LineFeed:
		l.closeLine()
		if !l.lastRowWasText() {
			l.rows = append(l.rows, Row{Kind: "feed", Lines: 1})
		}
	case document.Feed:
		l.closeLine()
		if e.Lines > 0 {
			l.rows = append(l.rows, Row{Kind: "feed", Lines: e.Lines})
		}
	case document.FeedUnits:
		l.closeLine()
		if e.Units > 0 {
			l.rows = append(l.rows, Row{Kind: "feed", Units: e.Units})
		}
	case document.Cut:
		l.closeLine()
		c := e
		l.rows = append(l.rows, Row{Kind: "cut", Cut: &c})
	case document.DrawerKick:
		l.closeLine()
		k := e
		l.rows = append(l.rows, Row{Kind: "kick", Kick: &k})
	case document.Image:
		l.closeLine()
		img := e
		l.rows = append(l.rows, Row{Kind: "image", Image: &img, Align: e.Align})
	case document.Barcode:
		l.closeLine()
		bc := e
		l.rows = append(l.rows, Row{Kind: "barcode", Barcode: &bc, Align: e.Align})
	case document.QRCode:
		l.closeLine()
		qr := e
		l.rows = append(l.rows, Row{Kind: "qr", QR: &qr, Align: e.Align})
	case document.Codepage:
		l.rows = append(l.rows, Row{Kind: "marker",
			Marker: fmt.Sprintf("codepage %d (%s)", e.Page, e.Charset)})
	case document.Ignored:
		l.rows = append(l.rows, Row{Kind: "marker",
			Marker: fmt.Sprintf("ignored %s: %s", e.Command, e.Reason)})
	case document.Unsupported:
		l.rows = append(l.rows, Row{Kind: "marker",
			Marker: fmt.Sprintf("unsupported %s", e.Command)})
	}
}

// lastRowWasText reports whether closeLine just emitted a text row,
// so the LF that terminated it does not double as a blank line.
func (l *layouter) lastRowWasText() bool {
	return len(l.rows) > 0 && l.rows[len(l.rows)-1].Kind == "text" && l.justClosed
}

func (l *layouter) text(t document.Text) {
	rm := l.runeMicro(t.Style)
	seg := Segment{Style: t.Style, StartMicro: l.curPos, RuneMicro: rm}
	for _, r := range t.Text {
		if l.curPos+rm > l.lineMicro && l.curPos > 0 {
			// Wrap: flush the line and continue the segment
			// on the next one.
			if len(seg.Text) > 0 {
				l.cur = append(l.cur, seg)
			}
			l.pending = true
			l.flushRow(t.Align)
			seg = Segment{Style: t.Style, StartMicro: 0, RuneMicro: rm}
		}
		seg.Text += string(r)
		l.curPos += rm
		l.pending = true
	}
	if len(seg.Text) > 0 {
		l.cur = append(l.cur, seg)
		l.pending = true
	}
	l.align = t.Align
}

// closeLine flushes an open text line, if any.
func (l *layouter) closeLine() {
	l.justClosed = false
	if !l.pending {
		return
	}
	l.flushRow(l.align)
	l.justClosed = true
}

func (l *layouter) flushRow(align string) {
	h := 1
	for _, s := range l.cur {
		if s.Style.Height > h {
			h = s.Style.Height
		}
	}
	if align == "" {
		align = "left"
	}
	l.rows = append(l.rows, Row{
		Kind:       "text",
		Segments:   l.cur,
		Align:      align,
		HeightMult: h,
		WidthMicro: l.curPos,
	})
	l.cur = nil
	l.curPos = 0
	l.pending = false
}
