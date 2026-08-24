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
