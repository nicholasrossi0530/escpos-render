package pngrender

// Geometric glyphs for the CP437 box-drawing and block characters,
// which the bundled font does not cover. Each glyph is 16 rows of 8
// bits, MSB leftmost, generated from an arm table (up, down, left,
// right; 0 none, 1 single, 2 double). Junction corners of mixed
// single/double arms are approximate, which is fine for receipts;
// the shapes are stable and deterministic.

type arms struct{ up, down, left, right int }

var boxArms = map[rune]arms{
	'─': {0, 0, 1, 1}, '│': {1, 1, 0, 0},
	'┌': {0, 1, 0, 1}, '┐': {0, 1, 1, 0}, '└': {1, 0, 0, 1}, '┘': {1, 0, 1, 0},
	'├': {1, 1, 0, 1}, '┤': {1, 1, 1, 0}, '┬': {0, 1, 1, 1}, '┴': {1, 0, 1, 1},
	'┼': {1, 1, 1, 1},
	'═': {0, 0, 2, 2}, '║': {2, 2, 0, 0},
	'╔': {0, 2, 0, 2}, '╗': {0, 2, 2, 0}, '╚': {2, 0, 0, 2}, '╝': {2, 0, 2, 0},
	'╠': {2, 2, 0, 2}, '╣': {2, 2, 2, 0}, '╦': {0, 2, 2, 2}, '╩': {2, 0, 2, 2},
	'╬': {2, 2, 2, 2},
	'╒': {0, 1, 0, 2}, '╓': {0, 2, 0, 1}, '╕': {0, 1, 2, 0}, '╖': {0, 2, 1, 0},
	'╘': {1, 0, 0, 2}, '╙': {2, 0, 0, 1}, '╛': {1, 0, 2, 0}, '╜': {2, 0, 1, 0},
	'╞': {1, 1, 0, 2}, '╟': {2, 2, 0, 1}, '╡': {1, 1, 2, 0}, '╢': {2, 2, 1, 0},
	'╤': {0, 1, 2, 2}, '╥': {0, 2, 1, 1}, '╧': {1, 0, 2, 2}, '╨': {2, 0, 1, 1},
	'╪': {1, 1, 2, 2}, '╫': {2, 2, 1, 1},
}

// boxGlyph returns a 16-row bitmap for r, or ok = false.
func boxGlyph(r rune) ([16]byte, bool) {
	var g [16]byte
	if a, ok := boxArms[r]; ok {
		set := func(x, y int) { g[y] |= 0x80 >> x }
		hRow := func(y, x0, x1 int) {
			for x := x0; x <= x1; x++ {
				set(x, y)
			}
		}
		vCol := func(x, y0, y1 int) {
			for y := y0; y <= y1; y++ {
				set(x, y)
			}
		}
		switch a.left {
		case 1:
			hRow(7, 0, 4)
			hRow(8, 0, 4)
		case 2:
			hRow(5, 0, 4)
			hRow(6, 0, 4)
			hRow(9, 0, 4)
			hRow(10, 0, 4)
		}
		switch a.right {
		case 1:
			hRow(7, 3, 7)
			hRow(8, 3, 7)
		case 2:
			hRow(5, 3, 7)
			hRow(6, 3, 7)
			hRow(9, 3, 7)
			hRow(10, 3, 7)
		}
		switch a.up {
		case 1:
			vCol(3, 0, 8)
			vCol(4, 0, 8)
		case 2:
			vCol(1, 0, 10)
			vCol(2, 0, 10)
			vCol(5, 0, 10)
			vCol(6, 0, 10)
		}
		switch a.down {
		case 1:
			vCol(3, 7, 15)
			vCol(4, 7, 15)
		case 2:
			vCol(1, 5, 15)
			vCol(2, 5, 15)
			vCol(5, 5, 15)
			vCol(6, 5, 15)
		}
		return g, true
	}
	switch r {
	case '█':
		for y := range g {
			g[y] = 0xFF
		}
	case '▀':
		for y := 0; y < 8; y++ {
			g[y] = 0xFF
		}
	case '▄':
		for y := 8; y < 16; y++ {
			g[y] = 0xFF
		}
	case '▌':
		for y := range g {
			g[y] = 0xF0
		}
	case '▐':
		for y := range g {
			g[y] = 0x0F
		}
	case '■':
		for y := 4; y < 12; y++ {
			g[y] = 0x7E
		}
	case '░':
		for y := 0; y < 16; y++ {
			for x := 0; x < 8; x++ {
				if (x+2*y)%4 == 0 {
					g[y] |= 0x80 >> x
				}
			}
		}
	case '▒':
		for y := 0; y < 16; y++ {
			for x := 0; x < 8; x++ {
				if (x+y)%2 == 0 {
					g[y] |= 0x80 >> x
				}
			}
		}
	case '▓':
		for y := 0; y < 16; y++ {
			for x := 0; x < 8; x++ {
				if (x+y)%2 == 0 || x%2 == 1 {
					g[y] |= 0x80 >> x
				}
			}
		}
	default:
		return g, false
	}
	return g, true
}
