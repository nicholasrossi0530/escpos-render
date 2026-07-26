// Package document defines the intermediate representation produced by
// the parser: an ordered list of elements describing everything an
// ESC/POS byte stream asked the printer to do. The canonical JSON
// encoding of a Document is the primary golden-test format, so the
// encoding is deterministic: struct field order is fixed, no maps, no
// timestamps, and binary payloads are base64.
package document

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Version identifies the canonical JSON format. Bump only on breaking
// changes to the encoding.
const Version = "escpos-render/1"

// Style is the fully resolved character style attached to a text run.
// Runs carry a snapshot rather than deltas so a golden diff on one run
// never depends on earlier elements.
type Style struct {
	Font      string `json:"font"`      // "A" or "B"
	Bold      bool   `json:"bold"`      // ESC E / ESC ! bit 3
	Underline int    `json:"underline"` // 0 off, 1 or 2 dots (ESC - / ESC ! bit 7)
	Width     int    `json:"width"`     // 1 to 8 (GS ! high nibble, ESC ! bit 5)
	Height    int    `json:"height"`    // 1 to 8 (GS ! low nibble, ESC ! bit 4)
	Red       bool   `json:"red"`       // ESC r (two-color impact models)
}

// Element is one parsed item. Concrete types below; renderers type
// switch on them.
type Element interface {
	// kind is the "type" value used in the JSON encoding.
	kind() string
}

// Init records ESC @. The parser has already reset its own state; the
// element stays in the document so the byte stream remains auditable.
type Init struct{}

// Text is a run of printable characters sharing one style. Text is
// Unicode, decoded from the code page active when the bytes arrived.
type Text struct {
	Text  string `json:"text"`
	Style Style  `json:"style"`
	Align string `json:"align"` // "left", "center", "right"
}

// LineFeed is a single LF: print the buffered line and advance one line.
type LineFeed struct{}

// Feed is ESC d: print and feed n lines.
type Feed struct {
	Lines int `json:"lines"`
}

// FeedUnits is ESC J: print and feed n vertical motion units.
type FeedUnits struct {
	Units int `json:"units"`
}

// Cut is GS V. Variant is "full" or "partial". FeedUnits is the feed
// distance for the m=65/66 form; -1 means the no-feed m=0/1 form.
type Cut struct {
	Variant   string `json:"variant"`
	FeedUnits int    `json:"feed_units"`
}

// DrawerKick is ESC p: a pulse on the drawer kick-out connector.
type DrawerKick struct {
	Pin   int `json:"pin"`    // 2 or 5
	OnMs  int `json:"on_ms"`  // t1 x 2 ms
	OffMs int `json:"off_ms"` // t2 x 2 ms
}

// Image is a GS v 0 raster bit image. Data is row-major, WidthBytes
// bytes per row, most significant bit is the leftmost dot, set bits
// print. WidthDots is WidthBytes x 8 before scaling.
type Image struct {
	WidthDots  int    `json:"width_dots"`
	HeightDots int    `json:"height_dots"`
	ScaleX     int    `json:"scale_x"` // 1 or 2, from m
	ScaleY     int    `json:"scale_y"` // 1 or 2, from m
	Align      string `json:"align"`
	Data       []byte `json:"data"`
}

// WidthBytes returns the number of bytes per raster row.
func (i Image) WidthBytes() int { return (i.WidthDots + 7) / 8 }

// Barcode is a GS k barcode, kept as data plus symbology. v0.1 renders
// a deterministic placeholder, not real bars; the payload is preserved
// so goldens catch content regressions.
type Barcode struct {
	Symbology string `json:"symbology"`
	Data      string `json:"data"`
	Align     string `json:"align"`
}

// QRCode is a GS ( k model-2 QR print, kept as data only. Same
// placeholder treatment as Barcode.
type QRCode struct {
	Data  string `json:"data"`
	Align string `json:"align"`
}

// Codepage records ESC t. Charset is the resolved name ("CP437",
// "CP858", ...) or "unmapped" when the page number has no table in
// this tool; unmapped pages decode high bytes as U+FFFD.
type Codepage struct {
	Page    int    `json:"page"`
	Charset string `json:"charset"`
}

// Ignored records a recognized command that a real printer would
// discard in the current state, e.g. ESC a or ESC r arriving mid-line.
type Ignored struct {
	Command string `json:"command"`
	Reason  string `json:"reason"`
}

// Unsupported records a recognized-but-unimplemented or unknown
// command. It is always visible in every render so dropped output is
// never silent. Bytes holds the raw command bytes, truncated to 32.
type Unsupported struct {
	Command string `json:"command"`
	Bytes   []byte `json:"bytes"`
}

func (Init) kind() string        { return "init" }
func (Text) kind() string        { return "text" }
func (LineFeed) kind() string    { return "linefeed" }
func (Feed) kind() string        { return "feed" }
func (FeedUnits) kind() string   { return "feed_units" }
func (Cut) kind() string         { return "cut" }
func (DrawerKick) kind() string  { return "drawer_kick" }
func (Image) kind() string       { return "image" }
func (Barcode) kind() string     { return "barcode" }
func (QRCode) kind() string      { return "qrcode" }
func (Codepage) kind() string    { return "codepage" }
func (Ignored) kind() string     { return "ignored" }
func (Unsupported) kind() string { return "unsupported" }

// Document is the parse result. Elements are in byte-stream order.
// Warnings carry parse-level anomalies (e.g. a command truncated at
// end of input) that belong to no single element.
type Document struct {
	Version  string
	Profile  string
	Elements []Element
	Warnings []string
}

// MarshalCanonical renders the document as canonical indented JSON
// with a trailing newline. Output is byte-stable for a given document.
func (d *Document) MarshalCanonical() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("{\n")
	fmt.Fprintf(&buf, "  %q: %q,\n", "version", Version)
	fmt.Fprintf(&buf, "  %q: %q,\n", "profile", d.Profile)
	buf.WriteString("  \"elements\": [")
	for i, e := range d.Elements {
		if i > 0 {
			buf.WriteString(",")
		}
		buf.WriteString("\n    ")
		enc, err := marshalElement(e)
		if err != nil {
			return nil, fmt.Errorf("element %d (%s): %w", i, e.kind(), err)
		}
		buf.Write(enc)
	}
	if len(d.Elements) > 0 {
		buf.WriteString("\n  ")
	}
	buf.WriteString("]")
	if len(d.Warnings) > 0 {
		buf.WriteString(",\n  \"warnings\": [")
		for i, w := range d.Warnings {
			if i > 0 {
				buf.WriteString(", ")
			}
			fmt.Fprintf(&buf, "%q", w)
		}
		buf.WriteString("]")
	}
	buf.WriteString("\n}\n")
	return buf.Bytes(), nil
}

// marshalElement encodes one element as {"type": "...", <fields>}.
// encoding/json preserves struct field order, which keeps the output
// deterministic.
func marshalElement(e Element) ([]byte, error) {
	body, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	head := fmt.Sprintf("{%q:%q", "type", e.kind())
	if bytes.Equal(body, []byte("{}")) {
		return []byte(head + "}"), nil
	}
	return append([]byte(head+","), body[1:]...), nil
}
