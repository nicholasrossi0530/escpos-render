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
}
