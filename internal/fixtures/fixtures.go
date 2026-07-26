// Package fixtures holds the byte streams the golden suite renders.
// Two families: spec exercises (one per command cluster) and
// CrustLogic-shaped streams that byte-for-byte mirror what
// crustlogic-api's internal/printing/escpos package emits for kitchen
// tickets, receipts, and drawer kicks, so the goldens track a real
// producer.
package fixtures

import (
	"bytes"
	_ "embed"
)

// esc and gs shorten the fixture builders.
const (
	esc = 0x1B
	gs  = 0x1D
)

// Named returns all named fixture streams in a fixed order.
func Named() []struct {
	Name string
	Data []byte
} {
	return []struct {
		Name string
		Data []byte
	}{
		{"styles", Styles()},
		{"sizes", Sizes()},
		{"align_feed_cut", AlignFeedCut()},
		{"codepages", Codepages()},
		{"raster", Raster()},
		{"barcodes", Barcodes()},
		{"unsupported", UnsupportedCommands()},
		{"kitchen_ticket", KitchenTicket()},
		{"receipt", Receipt()},
		{"drawer_kick", DrawerKick()},
		{"dart_cross_check", DartCrossCheck()},
	}
}

// Styles exercises ESC @, ESC E, ESC -, ESC !, ESC M, ESC r.
func Styles() []byte {
	var b bytes.Buffer
	b.Write([]byte{esc, '@'})
	b.WriteString("plain\n")
	b.Write([]byte{esc, 'E', 1})
	b.WriteString("bold\n")
	b.Write([]byte{esc, 'E', 0})
	b.Write([]byte{esc, '-', 1})
	b.WriteString("underline 1\n")
	b.Write([]byte{esc, '-', 2})
	b.WriteString("underline 2\n")
	b.Write([]byte{esc, '-', 0})
	b.Write([]byte{esc, 'M', 1})
	b.WriteString("font B\n")
	b.Write([]byte{esc, 'M', 0})
	b.Write([]byte{esc, 'r', 1})
	b.WriteString("red line\n")
	b.Write([]byte{esc, 'r', 0})
	// ESC ! combined mode: font B + emphasized + double-height +
	// double-width + underline.
	b.Write([]byte{esc, '!', 0x01 | 0x08 | 0x10 | 0x20 | 0x80})
	b.WriteString("ESC! combo\n")
	b.Write([]byte{esc, '!', 0})
	b.WriteString("back to plain\n")
	// Mid-line ESC r and ESC a are discarded by the printer and
	// must show as ignored elements.
	b.WriteString("mid")
	b.Write([]byte{esc, 'r', 1})
	b.Write([]byte{esc, 'a', 1})
	b.WriteString("line\n")
	return b.Bytes()
}

// Sizes exercises GS ! multipliers.
func Sizes() []byte {
	var b bytes.Buffer
	b.Write([]byte{esc, '@'})
	for _, m := range []byte{0x00, 0x01, 0x10, 0x11, 0x22} {
		b.Write([]byte{gs, '!', m})
		b.WriteString("Aa\n")
	}
	b.Write([]byte{gs, '!', 0x77})
	b.WriteString("8x\n")
	b.Write([]byte{gs, '!', 0})
	b.WriteString("done\n")
	return b.Bytes()
}

// AlignFeedCut exercises ESC a, ESC d, ESC J, GS V, and wrapping.
func AlignFeedCut() []byte {
	var b bytes.Buffer
	b.Write([]byte{esc, '@'})
	b.Write([]byte{esc, 'a', 0})
	b.WriteString("left\n")
	b.Write([]byte{esc, 'a', 1})
	b.WriteString("center\n")
	b.Write([]byte{esc, 'a', 2})
	b.WriteString("right\n")
	b.Write([]byte{esc, 'a', 0})
	b.WriteString("this line is deliberately far longer than any thermal receipt column count so it wraps\n")
	b.Write([]byte{esc, 'd', 2})
	b.Write([]byte{esc, 'J', 60})
	b.WriteString("after feeds\n")
	b.Write([]byte{gs, 'V', 0})
	b.Write([]byte{gs, 'V', 66, 3})
	return b.Bytes()
}

// Codepages exercises ESC t with CP437 art bytes and Windows-1252
// accents.
func Codepages() []byte {
	var b bytes.Buffer
	b.Write([]byte{esc, '@'})
	// CP437 (page 0): double box row and shaded blocks.
	b.Write([]byte{esc, 't', 0})
	b.Write([]byte{0xC9, 0xCD, 0xCD, 0xCD, 0xBB})
	b.WriteString("\n")
	b.Write([]byte{0xB0, 0xB1, 0xB2, 0xDB})
	b.WriteString("\n")
	// CP437 accents: jalapeño in the pizzeria's spelling.
	b.WriteString("jalape")
	b.Write([]byte{0xA4}) // ñ in CP437
	b.WriteString("o\n")
	// Windows-1252 (page 16): é and the euro sign.
	b.Write([]byte{esc, 't', 16})
	b.WriteString("caf")
	b.Write([]byte{0xE9, ' ', 0x80})
	b.WriteString("\n")
	// Unmapped page: bytes must degrade visibly, not corrupt.
	b.Write([]byte{esc, 't', 20})
	b.Write([]byte{0xA0, 0xA1})
	b.WriteString("\n")
	return b.Bytes()
}

// Raster exercises GS v 0 in normal and double scale with a
// deterministic 32x16 test pattern.
func Raster() []byte {
	pattern := rasterPattern()
	var b bytes.Buffer
	b.Write([]byte{esc, '@'})
	b.Write([]byte{esc, 'a', 1})
	b.Write([]byte{gs, 'v', '0', 0, 4, 0, 16, 0})
	b.Write(pattern)
	b.Write([]byte{esc, 'a', 0})
	b.Write([]byte{gs, 'v', '0', 3, 4, 0, 16, 0})
	b.Write(pattern)
	return b.Bytes()
}

// rasterPattern is a 32x16 bitmap: border plus diagonal, 4 bytes per
// row.
func rasterPattern() []byte {
	var out []byte
	for y := 0; y < 16; y++ {
		var row [4]byte
		for x := 0; x < 32; x++ {
			on := y == 0 || y == 15 || x == 0 || x == 31 || x == y*2 || x == y*2+1
			if on {
				row[x/8] |= 0x80 >> (x % 8)
			}
		}
		out = append(out, row[:]...)
	}
	return out
}

// Barcodes exercises GS k both forms and a GS ( k QR store/print.
func Barcodes() []byte {
	var b bytes.Buffer
	b.Write([]byte{esc, '@'})
	// Form A: NUL-terminated CODE39.
	b.Write([]byte{gs, 'k', 4})
	b.WriteString("CRU-207")
	b.WriteByte(0)
	// Form B: length-prefixed CODE128.
	payload := "order:000123"
	b.Write([]byte{gs, 'k', 73, byte(len(payload))})
	b.WriteString(payload)
	// QR: function 165 (model), 167 (module size), 169 (error
	// correction), 180 (store), 181 (print).
	qr := "https://example.com/o/000123"
	b.Write([]byte{gs, '(', 'k', 4, 0, 49, 65, 50, 0})
	b.Write([]byte{gs, '(', 'k', 3, 0, 49, 67, 4})
	b.Write([]byte{gs, '(', 'k', 3, 0, 49, 69, 48})
	storeLen := len(qr) + 3
	b.Write([]byte{gs, '(', 'k', byte(storeLen % 256), byte(storeLen / 256), 49, 80, 48})
	b.WriteString(qr)
	b.Write([]byte{gs, '(', 'k', 3, 0, 49, 81, 48})
	return b.Bytes()
}

// UnsupportedCommands exercises the visible-degradation path: legacy
// bit image, reverse print, line spacing, and an unknown command.
func UnsupportedCommands() []byte {
	var b bytes.Buffer
	b.Write([]byte{esc, '@'})
	b.WriteString("before\n")
	b.Write([]byte{esc, '*', 0, 8, 0})
	b.Write(bytes.Repeat([]byte{0xAA}, 8))
	b.Write([]byte{gs, 'B', 1})
	b.Write([]byte{esc, '2'})
	b.Write([]byte{esc, '3', 60})
	b.Write([]byte{esc, 'Z'}) // not an ESC/POS command
	b.WriteString("after\n")
	return b.Bytes()
}

// KitchenTicket mirrors crustlogic-api KitchenTicketPrinter.Print
// with StyledLines: ESC @, per-line style deltas (bold, double
// height, font B, red) with per-line justification, then LineFeed(3)
// and Cut(0). Byte shapes match internal/printing/escpos/printer.go.
func KitchenTicket() []byte {
	var b bytes.Buffer
	b.Write([]byte{esc, '@'})
	// Header line: bold + double height + centered.
	b.Write([]byte{esc, 'E', 1})
	b.Write([]byte{gs, '!', 0x01})
	b.Write([]byte{esc, 'a', 1})
	b.WriteString("PIZZA STATION\n")
	// Order line: back to normal, left.
	b.Write([]byte{esc, 'E', 0})
	b.Write([]byte{gs, '!', 0x00})
	b.Write([]byte{esc, 'a', 0})
	b.WriteString("Order 000123 / dine-in\n")
	b.Write([]byte{esc, 'a', 0})
	b.WriteString("1x LG Pepperoni\n")
	b.Write([]byte{esc, 'a', 0})
	b.WriteString("   + extra cheese\n")
	// Allergy callout: red + bold.
	b.Write([]byte{esc, 'E', 1})
	b.Write([]byte{esc, 'r', 1})
	b.Write([]byte{esc, 'a', 0})
	b.WriteString("!! ALLERGY: NO GARLIC !!\n")
	// De-emphasized other-station line: font B, black, not bold.
	b.Write([]byte{esc, 'E', 0})
	b.Write([]byte{esc, 'M', 1})
	b.Write([]byte{esc, 'r', 0})
	b.Write([]byte{esc, 'a', 0})
	b.WriteString("(back kitchen: 1x Zeppole)\n")
	// Trailing reset delta plus footer motion.
	b.Write([]byte{esc, 'M', 0})
	b.Write([]byte{esc, 'a', 0})
	b.Write([]byte{esc, 'd', 3})
	b.Write([]byte{gs, 'V', 66, 0})
	return b.Bytes()
}

// Receipt mirrors crustlogic-api ReceiptPrinter.Print on the plain
// Lines path: centered bold header, left item lines, LineFeed(3),
// Cut(0).
func Receipt() []byte {
	var b bytes.Buffer
	b.Write([]byte{esc, '@'})
	b.Write([]byte{esc, 'a', 1})
	b.Write([]byte{esc, 'E', 1})
	b.WriteString("RECEIPT ord_000123\n")
	b.Write([]byte{esc, 'E', 0})
	b.Write([]byte{esc, 'a', 0})
	for _, line := range []string{
		"1x LG Pepperoni          18.00",
		"1x Zeppole                6.50",
		"Subtotal                 24.50",
		"Tax                       2.02",
		"TOTAL                    26.52",
	} {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.Write([]byte{esc, 'd', 3})
	b.Write([]byte{gs, 'V', 66, 0})
	return b.Bytes()
}

// DrawerKick mirrors crustlogic-api ReceiptPrinter.KickDrawer: ESC @
// then ESC p 0 25 250 (50 ms on, 500 ms off, pin 2), no paper motion.
func DrawerKick() []byte {
	return []byte{esc, '@', esc, 'p', 0, 25, 250}
}

// dartCrossCheck is a byte stream generated by the Dart
// esc_pos_utils_plus package (v2.0.4, Generator on PaperSize.mm80),
// committed as dart_cross_check.bin. It cross-checks this parser
// against an independent producer; generating it surfaced ESC $ and
// FS ., which that library emits before every line. Regeneration
// steps are in NOTES.md.
//
//go:embed dart_cross_check.bin
var dartCrossCheck []byte

// DartCrossCheck returns the embedded esc_pos_utils_plus stream.
func DartCrossCheck() []byte { return dartCrossCheck }
