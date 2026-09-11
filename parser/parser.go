// Package parser consumes an ESC/POS byte stream and produces a
// document.Document. Command semantics follow the Epson ESC/POS
// Command Reference for TM printers (download4.epson.biz); each
// handler cites the command it implements.
//
// The parser never fails: malformed or unknown input becomes visible
// Unsupported elements and document warnings, because a golden test on
// a corrupted stream should show the corruption, not error out.
package parser

import (
	"fmt"
	"strings"

	"github.com/nicholasrossi0530/escpos-render/document"
	"github.com/nicholasrossi0530/escpos-render/profile"
)

// Parse interprets data against prof and returns the document.
func Parse(data []byte, prof profile.Profile) *document.Document {
	p := &parser{data: data, prof: prof}
	p.reset()
	p.run()
	p.flushText()
	return &document.Document{
		Version:  document.Version,
		Profile:  prof.Name,
		Elements: p.elems,
		Warnings: p.warnings,
	}
}

type parser struct {
	data []byte
	pos  int
	prof profile.Profile

	style       document.Style
	align       string
	page        int
	atLineStart bool

	// qr holds GS ( k function 180/80 stored data until a print
	// function emits it.
	qr strings.Builder

	text     strings.Builder
	elems    []document.Element
	warnings []string
}

// reset restores power-on state per ESC @ (initialize printer): print
// modes return to the modes in effect at power-up, which includes the
// device default font (font B on the TM-U220 family).
func (p *parser) reset() {
	p.style = document.Style{
		Font:      p.prof.DefaultFont,
		Bold:      false,
		Underline: 0,
		Width:     1,
		Height:    1,
		Red:       false,
	}
	p.align = "left"
	p.page = 0
	p.atLineStart = true
}

func (p *parser) emit(e document.Element) {
	p.flushText()
	p.elems = append(p.elems, e)
}

// flushText closes the pending text run, if any.
func (p *parser) flushText() {
	if p.text.Len() == 0 {
		return
	}
	p.elems = append(p.elems, document.Text{
		Text:  p.text.String(),
		Style: p.style,
		Align: p.align,
	})
	p.text.Reset()
}

// setStyle applies a style change, closing the current run first so
// runs stay single-styled.
func (p *parser) setStyle(mut func(*document.Style)) {
	p.flushText()
	mut(&p.style)
}

func (p *parser) warnf(format string, args ...any) {
	p.warnings = append(p.warnings, fmt.Sprintf(format, args...))
}

// need returns n bytes of arguments after the current position, or
// false when the stream is truncated (which also emits a warning).
func (p *parser) need(n int, cmd string) ([]byte, bool) {
	if p.pos+n > len(p.data) {
		p.warnf("truncated %s at offset %d: need %d more bytes, have %d",
			cmd, p.pos, n, len(p.data)-p.pos)
		p.pos = len(p.data)
		return nil, false
	}
	args := p.data[p.pos : p.pos+n]
	p.pos += n
	return args, true
}

// unsupported records a command that is parsed but not interpreted.
// raw is the full command bytes including the introducer; the stored
// copy is truncated for the document.
func (p *parser) unsupported(name string, raw []byte) {
	b := raw
	if len(b) > 32 {
		b = b[:32]
	}
	stored := make([]byte, len(b))
	copy(stored, b)
	p.emit(document.Unsupported{Command: name, Bytes: stored})
}

func (p *parser) run() {
	for p.pos < len(p.data) {
		b := p.data[p.pos]
		p.pos++
		switch b {
		case 0x0A: // LF: print and line feed
			p.emit(document.LineFeed{})
			p.atLineStart = true
		case 0x0D: // CR: no motion on the common feed-button config; dropped
			continue
		case 0x1B:
			p.escCommand()
		case 0x1C:
			p.fsCommand()
		case 0x1D:
			p.gsCommand()
		default:
			if b < 0x20 {
				p.unsupported(fmt.Sprintf("control 0x%02X", b), []byte{b})
				continue
			}
			p.text.WriteRune(p.decodeByte(b))
			p.atLineStart = false
		}
	}
}

// escCommand dispatches after an ESC (0x1B) byte.
func (p *parser) escCommand() {
	if p.pos >= len(p.data) {
		p.warnf("truncated ESC at end of input")
		return
	}
	c := p.data[p.pos]
	p.pos++
	switch c {
	case '@': // ESC @: initialize printer
		p.flushText()
		p.reset()
		p.emit(document.Init{})

	case 'E': // ESC E n: emphasized on/off, LSB of n
		if args, ok := p.need(1, "ESC E"); ok {
			on := args[0]&1 == 1
			p.setStyle(func(s *document.Style) { s.Bold = on })
		}

	case '-': // ESC - n: underline off / 1-dot / 2-dot
		args, ok := p.need(1, "ESC -")
		if !ok {
			return
		}
		switch args[0] {
		case 0, 48:
			p.setStyle(func(s *document.Style) { s.Underline = 0 })
		case 1, 49:
			p.setStyle(func(s *document.Style) { s.Underline = 1 })
		case 2, 50:
			p.setStyle(func(s *document.Style) { s.Underline = 2 })
		default:
			p.emit(document.Ignored{Command: "ESC -", Reason: fmt.Sprintf("parameter %d out of range", args[0])})
		}

	case '!': // ESC ! n: font (bit 0), emphasized (3), double-height (4), double-width (5), underline (7)
		if args, ok := p.need(1, "ESC !"); ok {
			n := args[0]
			p.setStyle(func(s *document.Style) {
				s.Font = "A"
				if n&0x01 != 0 {
					s.Font = "B"
				}
				s.Bold = n&0x08 != 0
				s.Height = 1
				if n&0x10 != 0 {
					s.Height = 2
				}
				s.Width = 1
				if n&0x20 != 0 {
					s.Width = 2
				}
				s.Underline = 0
				if n&0x80 != 0 {
					s.Underline = 1
				}
			})
		}

	case 'M': // ESC M n: font A (0, 48) or font B (1, 49)
		args, ok := p.need(1, "ESC M")
		if !ok {
			return
		}
		switch args[0] {
		case 0, 48:
			p.setStyle(func(s *document.Style) { s.Font = "A" })
		case 1, 49:
			p.setStyle(func(s *document.Style) { s.Font = "B" })
		default:
			p.emit(document.Ignored{Command: "ESC M", Reason: fmt.Sprintf("parameter %d out of range", args[0])})
		}

	case 'a': // ESC a n: justification; enabled only at the beginning of the line
		args, ok := p.need(1, "ESC a")
		if !ok {
			return
		}
		align, ok := alignFor(args[0])
		if !ok {
			p.emit(document.Ignored{Command: "ESC a", Reason: fmt.Sprintf("parameter %d out of range", args[0])})
			return
		}
		if !p.atLineStart {
			p.emit(document.Ignored{Command: "ESC a", Reason: "mid-line, printer discards it"})
			return
		}
		p.flushText()
		p.align = align

	case 'r': // ESC r n: print color; enabled only at the beginning of the line
		args, ok := p.need(1, "ESC r")
		if !ok {
			return
		}
		var red bool
		switch args[0] {
		case 0, 48:
			red = false
		case 1, 49:
			red = true
		default:
			p.emit(document.Ignored{Command: "ESC r", Reason: fmt.Sprintf("parameter %d out of range", args[0])})
			return
		}
		if !p.atLineStart {
			p.emit(document.Ignored{Command: "ESC r", Reason: "mid-line, printer discards it"})
			return
		}
		p.setStyle(func(s *document.Style) { s.Red = red })

	case 'd': // ESC d n: print and feed n lines
		if args, ok := p.need(1, "ESC d"); ok {
			p.emit(document.Feed{Lines: int(args[0])})
			p.atLineStart = true
		}

	case 'J': // ESC J n: print and feed n vertical motion units
		if args, ok := p.need(1, "ESC J"); ok {
			p.emit(document.FeedUnits{Units: int(args[0])})
			p.atLineStart = true
		}

	case 'p': // ESC p m t1 t2: generate pulse on drawer pin 2 or 5
		args, ok := p.need(3, "ESC p")
		if !ok {
			return
		}
		var pin int
		switch args[0] {
		case 0, 48:
			pin = 2
		case 1, 49:
			pin = 5
		default:
			p.unsupported("ESC p", []byte{0x1B, 'p', args[0], args[1], args[2]})
			return
		}
		p.emit(document.DrawerKick{Pin: pin, OnMs: int(args[1]) * 2, OffMs: int(args[2]) * 2})

	case 't': // ESC t n: select character code table
		if args, ok := p.need(1, "ESC t"); ok {
			p.flushText()
			p.page = int(args[0])
			p.emit(document.Codepage{Page: p.page, Charset: codepageName(p.page)})
		}

	case '*': // ESC * m nL nH d...: legacy bit image; parsed to keep sync, not rendered in v0.1
		args, ok := p.need(3, "ESC *")
		if !ok {
			return
		}
		m, nL, nH := args[0], args[1], args[2]
		cols := int(nL) + int(nH)*256
		bytesPerCol := 1
		if m == 32 || m == 33 {
			bytesPerCol = 3
		}
		k := cols * bytesPerCol
		if p.pos+k > len(p.data) {
			p.warnf("truncated ESC * data at offset %d: need %d bytes, have %d", p.pos, k, len(p.data)-p.pos)
			k = len(p.data) - p.pos
		}
		raw := append([]byte{0x1B, '*'}, p.data[p.pos-3:p.pos+k]...)
		p.pos += k
		p.unsupported(fmt.Sprintf("ESC * (bit image m=%d, %d columns)", m, cols), raw)

	case '$': // ESC $ nL nH: absolute print position
		args, ok := p.need(2, "ESC $")
		if !ok {
			return
		}
		pos := int(args[0]) + int(args[1])*256
		if pos == 0 && p.atLineStart {
			// Position 0 at the start of a line is where the
			// print position already is; esc_pos_utils emits
			// this before every line. Honored as a no-op.
			return
		}
		p.unsupported(fmt.Sprintf("ESC $ (absolute position %d)", pos),
			[]byte{0x1B, '$', args[0], args[1]})

	case '2': // ESC 2: default line spacing; layout uses a fixed spacing, so recorded only
		p.unsupported("ESC 2 (line spacing)", []byte{0x1B, '2'})

	case '3': // ESC 3 n: set line spacing
		if args, ok := p.need(1, "ESC 3"); ok {
			p.unsupported("ESC 3 (line spacing)", []byte{0x1B, '3', args[0]})
		}

	case 'G': // ESC G n: double-strike; visually close to bold but distinct, so recorded only
		if args, ok := p.need(1, "ESC G"); ok {
			p.unsupported("ESC G (double-strike)", []byte{0x1B, 'G', args[0]})
		}

	default:
		p.unsupported(fmt.Sprintf("ESC %s", printableName(c)), []byte{0x1B, c})
	}
}

// fsCommand dispatches after an FS (0x1C) byte. This tool has no
// Kanji support (CJK is out of scope for v0.1), so FS . (cancel Kanji
// mode) is honored as a no-op, the state it requests being the only
// state the parser has; everything else records unsupported with its
// argument bytes consumed so the stream stays in sync.
func (p *parser) fsCommand() {
	if p.pos >= len(p.data) {
		p.warnf("truncated FS at end of input")
		return
	}
	c := p.data[p.pos]
	p.pos++
	switch c {
	case '.': // FS .: cancel Kanji mode; already the parser's only mode
		return
	case '&': // FS &: select Kanji mode
		p.unsupported("FS & (Kanji mode)", []byte{0x1C, '&'})
	case '!', '-', 'C': // Kanji print mode, underline, code system
		if args, ok := p.need(1, fmt.Sprintf("FS %c", c)); ok {
			p.unsupported(fmt.Sprintf("FS %c (Kanji setting)", c), []byte{0x1C, c, args[0]})
		}
	case 'S': // FS S n1 n2: Kanji character spacing
		if args, ok := p.need(2, "FS S"); ok {
			p.unsupported("FS S (Kanji spacing)", []byte{0x1C, 'S', args[0], args[1]})
		}
	case 'p': // FS p n m: print NV bit image
		if args, ok := p.need(2, "FS p"); ok {
			p.unsupported("FS p (NV bit image)", []byte{0x1C, 'p', args[0], args[1]})
		}
	default:
		p.unsupported(fmt.Sprintf("FS %s", printableName(c)), []byte{0x1C, c})
	}
}

// gsCommand dispatches after a GS (0x1D) byte.
func (p *parser) gsCommand() {
	if p.pos >= len(p.data) {
		p.warnf("truncated GS at end of input")
		return
	}
	c := p.data[p.pos]
	p.pos++
	switch c {
	case '!': // GS ! n: character size; bits 0-2 height 1-8, bits 4-6 width 1-8
		if args, ok := p.need(1, "GS !"); ok {
			// Command support is per model. The TM-U220 family does not
			// list GS ! at all, so the size change never happens on that
			// hardware however reasonable the bytes look. Record it and
			// leave the style alone, otherwise the render shows a size
			// the paper would not.
			if !p.prof.Supports("GS !") {
				p.emit(document.Ignored{
					Command: "GS !",
					Reason:  "not in this model's command set, no size change",
				})
				break
			}
			n := args[0]
			p.setStyle(func(s *document.Style) {
				s.Height = int(n&0x07) + 1
				s.Width = int(n>>4&0x07) + 1
			})
		}

	case 'V': // GS V m / GS V m n: cut; 0,48,65 full, 1,49,66 partial; 65,66 feed n first
		args, ok := p.need(1, "GS V")
		if !ok {
			return
		}
		switch m := args[0]; m {
		case 0, 48:
			p.emit(document.Cut{Variant: "full", FeedUnits: -1})
			p.atLineStart = true
		case 1, 49:
			p.emit(document.Cut{Variant: "partial", FeedUnits: -1})
			p.atLineStart = true
		case 65, 66:
			n, ok := p.need(1, "GS V m n")
			if !ok {
				return
			}
			variant := "full"
			if m == 66 {
				variant = "partial"
			}
			p.emit(document.Cut{Variant: variant, FeedUnits: int(n[0])})
			p.atLineStart = true
		default:
			p.unsupported("GS V", []byte{0x1D, 'V', m})
		}

	case 'v': // GS v 0 m xL xH yL yH d...: raster bit image
		p.rasterImage()

	case 'k': // GS k: barcode, both parameter forms
		p.barcode()

	case '(': // GS ( x: two-dimensional codes and extended functions
		p.gsParen()

	case 'h', 'w', 'H', 'f': // barcode height, module width, HRI position, HRI font
		if args, ok := p.need(1, fmt.Sprintf("GS %c", c)); ok {
			p.unsupported(fmt.Sprintf("GS %c (barcode setting)", c), []byte{0x1D, c, args[0]})
		}

	case 'B': // GS B n: white/black reverse
		if args, ok := p.need(1, "GS B"); ok {
			p.unsupported("GS B (reverse print)", []byte{0x1D, 'B', args[0]})
		}

	case 'L', 'W': // GS L / GS W nL nH: left margin, print area width
		if args, ok := p.need(2, fmt.Sprintf("GS %c", c)); ok {
			p.unsupported(fmt.Sprintf("GS %c (print area)", c), []byte{0x1D, c, args[0], args[1]})
		}

	default:
		p.unsupported(fmt.Sprintf("GS %s", printableName(c)), []byte{0x1D, c})
	}
}

// rasterImage handles GS v 0 m xL xH yL yH d1...dk. Width arrives in
// bytes, height in dots, k = widthBytes x heightDots; each data byte
// covers eight horizontal dots, MSB leftmost, set bits print.
func (p *parser) rasterImage() {
	head, ok := p.need(1, "GS v")
	if !ok {
		return
	}
	if head[0] != '0' {
		p.unsupported("GS v", []byte{0x1D, 'v', head[0]})
		return
	}
	args, ok := p.need(5, "GS v 0")
	if !ok {
		return
	}
	m := args[0]
	if m >= 48 {
		m -= 48
	}
	if m > 3 {
		p.unsupported("GS v 0", append([]byte{0x1D, 'v', '0'}, args...))
		return
	}
	widthBytes := int(args[1]) + int(args[2])*256
	heightDots := int(args[3]) + int(args[4])*256
	k := widthBytes * heightDots
	if p.pos+k > len(p.data) {
		p.warnf("truncated GS v 0 data at offset %d: need %d bytes, have %d",
			p.pos, k, len(p.data)-p.pos)
		k = len(p.data) - p.pos
		// The header's declared height is now a lie: it describes more
		// raster rows than the stream actually carries. Trusting it
		// makes every renderer reserve space for rows whose data was
		// never sent, so a four-byte header can claim 65535 rows and
		// cost hundreds of megabytes to draw. Believe the bytes that
		// arrived, not the ones that were promised.
		if widthBytes > 0 {
			// Round up so a partial final row still carries its bytes;
			// the renderers stop at the end of Data within that row.
			heightDots = (k + widthBytes - 1) / widthBytes
		} else {
			heightDots = 0
			k = 0
		}
	}
	data := make([]byte, k)
	copy(data, p.data[p.pos:p.pos+k])
	p.pos += k
	scaleX, scaleY := 1, 1
	if m&1 != 0 {
		scaleX = 2
	}
	if m&2 != 0 {
		scaleY = 2
	}
	p.emit(document.Image{
		WidthDots:  widthBytes * 8,
		HeightDots: heightDots,
		ScaleX:     scaleX,
		ScaleY:     scaleY,
		Align:      p.align,
		Data:       data,
	})
	p.atLineStart = true
}

// barcodeSymbologies maps GS k m values to symbology names, per the
// GS k command reference. Form A (m = 0-6) terminates data with NUL;
// form B (m = 65-79) carries an explicit length byte.
var barcodeSymbologies = map[byte]string{
	0: "UPC-A", 1: "UPC-E", 2: "EAN13", 3: "EAN8", 4: "CODE39", 5: "ITF", 6: "CODABAR",
	65: "UPC-A", 66: "UPC-E", 67: "EAN13", 68: "EAN8", 69: "CODE39", 70: "ITF",
	71: "CODABAR", 72: "CODE93", 73: "CODE128",
}

func (p *parser) barcode() {
	args, ok := p.need(1, "GS k")
	if !ok {
		return
	}
	m := args[0]
	sym, known := barcodeSymbologies[m]
	switch {
	case m <= 6: // form A: data terminated by NUL
		start := p.pos
		for p.pos < len(p.data) && p.data[p.pos] != 0 {
			p.pos++
		}
		data := string(p.data[start:p.pos])
		if p.pos < len(p.data) {
			p.pos++ // consume NUL
		} else {
			p.warnf("unterminated GS k barcode data at offset %d", start)
		}
		p.emit(document.Barcode{Symbology: sym, Data: data, Align: p.align})
		p.atLineStart = true
	case m >= 65 && m <= 79:
		nArgs, ok := p.need(1, "GS k m n")
		if !ok {
			return
		}
		data, ok := p.need(int(nArgs[0]), "GS k data")
		if !ok {
			return
		}
		if !known {
			sym = fmt.Sprintf("unknown-%d", m)
		}
		p.emit(document.Barcode{Symbology: sym, Data: string(data), Align: p.align})
		p.atLineStart = true
	default:
		p.unsupported("GS k", []byte{0x1D, 'k', m})
	}
}

// gsParen handles GS ( x pL pH ... extended commands. QR code
// functions (cn = 49) for store (80/180) and print (81/181) are
// interpreted; everything else is consumed by its declared length and
// recorded as unsupported.
func (p *parser) gsParen() {
	sub, ok := p.need(1, "GS (")
	if !ok {
		return
	}
	lenArgs, ok := p.need(2, "GS ( length")
	if !ok {
		return
	}
	k := int(lenArgs[0]) + int(lenArgs[1])*256
	payload, ok := p.need(k, fmt.Sprintf("GS ( %c payload", sub[0]))
	if !ok {
		return
	}
	if sub[0] == 'k' && k >= 2 && payload[0] == 49 { // cn 49: QR code
		fn := payload[1]
		switch fn {
		case 80, 180: // store data: cn fn m d1...dk
			if k >= 3 {
				p.qr.Reset()
				p.qr.Write(payload[3:])
			}
			return
		case 81, 181: // print stored data
			p.emit(document.QRCode{Data: p.qr.String(), Align: p.align})
			p.atLineStart = true
			return
		case 65, 67, 69, 165, 167, 169: // model, module size, error correction
			return // configuration for the placeholder-rendered QR; carried nowhere in v0.1
		}
	}
	name := fmt.Sprintf("GS ( %c", sub[0])
	if k >= 2 {
		name = fmt.Sprintf("GS ( %c cn=%d fn=%d", sub[0], payload[0], payload[1])
	}
	raw := append([]byte{0x1D, '(', sub[0], lenArgs[0], lenArgs[1]}, payload...)
	p.unsupported(name, raw)
}

func alignFor(n byte) (string, bool) {
	switch n {
	case 0, 48:
		return "left", true
	case 1, 49:
		return "center", true
	case 2, 50:
		return "right", true
	}
	return "", false
}

func printableName(c byte) string {
	if c >= 0x21 && c <= 0x7E {
		return string(c)
	}
	return fmt.Sprintf("0x%02X", c)
}
