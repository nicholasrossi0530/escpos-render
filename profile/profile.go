// Package profile describes the paper and device geometry a byte
// stream is rendered against. Profiles change layout (columns, print
// zone width, default font), never parsing: the parser reads the same
// commands regardless of device.
package profile

// Profile is the device geometry used by the renderers.
type Profile struct {
	// Name appears in the document header and CLI listings.
	Name string
	// ColumnsA and ColumnsB are the characters per line in font A
	// and font B at 1x width.
	ColumnsA int
	ColumnsB int
	// DotsPerLine is the print zone width in raster dots. Raster
	// images wider than this are clipped, matching the spec rule
	// that excess raster data on a line is not printed.
	DotsPerLine int
	// DefaultFont is the power-on font, "A" or "B". Thermal Epson
	// models default to font A; the TM-U220 family defaults to
	// font B (ESC M default n = 1 in the Epson command reference).
	DefaultFont string
	// TwoColor reports whether the device can honor ESC r red.
	// Renderers still show red when false, flagged as unhonored in
	// the text render, because the data asked for it.
	TwoColor bool
	// UnsupportedCommands lists commands the model does not implement,
	// named as the parser names them ("GS !"). A listed command is
	// parsed, its arguments are consumed so the stream stays in sync,
	// and it is recorded as ignored rather than applied.
	//
	// This exists because command support is per model, not per family.
	// Epson publishes a supported-command list for each printer, and a
	// producer that emits a command outside that list gets silence, not
	// an error. Rendering such a command as though it worked is the one
	// failure this tool must not have: a golden that shows double-size
	// text the device would never print is worse than no golden.
	UnsupportedCommands []string
}

// Supports reports whether the model implements cmd, named as the
// parser names it. An empty UnsupportedCommands list means everything
// the parser knows is assumed supported, which is the right default
// for the generic profiles.
func (p Profile) Supports(cmd string) bool {
	for _, u := range p.UnsupportedCommands {
		if u == cmd {
			return false
		}
	}
	return true
}

// Builtin profiles.
//
// P80mm and P58mm are generic thermal geometries (12x24 font A, 9x17
// font B at 8 dots/mm), matching the common TM-T20 class defaults of
// 48/64 columns at 576 dots and 32/42 columns at 384 dots. Individual
// models vary (a TM-T88 prints 42 columns); pick or define the profile
// that matches your device.
//
// TMU220B matches an Epson TM-U220B on 76 mm paper at the factory DIP
// switch setting: font A (9x9) 33 columns, font B (7x9) 40 columns,
// font B default (TM-U220 Technical Reference Guide Rev. H p. 1-7 and
// the ESC M command page, whose [Default] block gives n = 1 for the
// TM-U220). DIP switch 2-1 ON changes the pair to 35/42; no switch
// changes which font is the default. DotsPerLine is nominal for this
// impact model; it accepts raster data for rendering even though the
// physical printer only supports ESC * bit images.
//
// GS ! is absent from Epson's TM-U220 supported-command list, so this
// model takes its character size from ESC ! (bits 4 and 5, capped at
// 2x per axis) instead. A producer sending GS ! to this printer gets
// no size change at all. What the device does with the two argument
// bytes is not documented; this tool assumes they are consumed and
// discarded, which matches the absence of stray glyphs on real paper.
var (
	P80mm = Profile{
		Name:        "80mm",
		ColumnsA:    48,
		ColumnsB:    64,
		DotsPerLine: 576,
		DefaultFont: "A",
		TwoColor:    false,
	}
	P58mm = Profile{
		Name:        "58mm",
		ColumnsA:    32,
		ColumnsB:    42,
		DotsPerLine: 384,
		DefaultFont: "A",
		TwoColor:    false,
	}
	TMU220B = Profile{
		Name:                "tm-u220b",
		ColumnsA:            33,
		ColumnsB:            40,
		DotsPerLine:         360,
		DefaultFont:         "B",
		TwoColor:            true,
		UnsupportedCommands: []string{"GS !"},
	}
)

// ByName returns the builtin profile for a CLI name, or false.
func ByName(name string) (Profile, bool) {
	switch name {
	case "80mm":
		return P80mm, true
	case "58mm":
		return P58mm, true
	case "tm-u220b":
		return TMU220B, true
	}
	return Profile{}, false
}

// Names lists the builtin profile names for usage text.
func Names() []string { return []string{"80mm", "58mm", "tm-u220b"} }

// Columns returns the characters per line for the given font.
func (p Profile) Columns(font string) int {
	if font == "B" {
		return p.ColumnsB
	}
	return p.ColumnsA
}
