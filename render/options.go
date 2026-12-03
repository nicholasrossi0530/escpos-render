// Package render holds options shared by the text and PNG renderers.
// The renderers themselves live in the textrender and pngrender
// subpackages; this package exists so a caller can configure both the
// same way without either importing the other.
package render

// Options controls presentation. The zero value is the diagnostic
// rendering, which is the default everywhere and the one CI should use.
type Options struct {
	// PaperOnly draws only what the print head puts on the paper.
	//
	// By default the renderers annotate: a command the device discards,
	// a code page change, a drawer kick, and a cut all appear as a
	// bracketed gray line, so nothing a stream asked for is ever
	// silently missing from the output. That is the right default for a
	// golden test, and it is the behavior that makes a discarded
	// command visible at all.
	//
	// It is the wrong default for showing someone what their receipt
	// will look like. PaperOnly drops those annotation rows entirely,
	// height included, leaving the ink and the paper feed.
	//
	// Dropped entirely rather than blanked, on purpose. An ignored
	// command produces no paper motion on the device, so rendering it
	// as an empty line would invent a blank line the printer never
	// prints. That would be less faithful than the annotation, not
	// more.
	//
	// PaperOnly changes only the picture. The parsed document still
	// carries every ignored and unsupported element, so a caller that
	// wants to assert "this stream contained nothing the device would
	// discard" checks the document and is unaffected by this option.
	PaperOnly bool

	// MaxLines bounds the vertical extent of a render, measured in
	// 1x text lines.
	//
	// A renderer's height is driven by the stream, and the stream can
	// ask for far more paper than it spends bytes on: "ESC d 255"
	// costs three bytes and asks for 255 blank lines, so a hundred
	// bytes of malformed or fuzzed input can demand a six-figure pixel
	// height and hundreds of megabytes of image. This tool's whole
	// purpose is to run in CI, and a corrupt fixture should fail a
	// golden, not exhaust the runner.
	//
	// Zero selects DefaultMaxLines. A negative value means unbounded,
	// which is the right choice only when the input is trusted.
	//
	// Truncation is visible, never silent: the render ends with a
	// marker row naming the limit, in keeping with the rule that
	// nothing a stream asked for goes missing from the output without
	// saying so. The parsed document is untouched, so a caller
	// asserting on document contents is unaffected.
	MaxLines int
}

// DefaultMaxLines is the vertical bound applied when Options.MaxLines
// is zero.
//
// At 6 lines per inch this is about 8.5 metres of paper. A kitchen
// ticket runs tens of lines and an end-of-day report a few hundred, so
// the bound sits roughly ten times past anything real while capping an
// 80mm PNG near 36,000 pixels, which is tens of megabytes rather than
// hundreds. Raise it deliberately if a genuine stream is longer.
const DefaultMaxLines = 2000

// LineBudget resolves MaxLines to the bound a renderer should apply.
// The second result is false when the render is unbounded.
func (o Options) LineBudget() (int, bool) {
	switch {
	case o.MaxLines < 0:
		return 0, false
	case o.MaxLines == 0:
		return DefaultMaxLines, true
	default:
		return o.MaxLines, true
	}
}
