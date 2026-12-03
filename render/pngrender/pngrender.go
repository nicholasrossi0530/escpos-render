// Package pngrender renders a parsed document to a PNG image, the
// human-facing output. Determinism rules: the bundled bitmap font
// (x/image inconsolata, pinned in go.mod) is the only glyph source,
// glyphs are blitted with hard thresholding (no anti-aliasing), and
// nothing environment-dependent is drawn. The same document renders
// to identical pixels on every platform.
//
// Geometry: one raster dot is one pixel. Text cells are positioned by
// the integer micro-unit layout, glyphs are 8x16 pixels scaled by the
// style's integer multipliers, and a 1x line advances lineUnit pixels.
package pngrender

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"

	"golang.org/x/image/font"
	"golang.org/x/image/font/inconsolata"
	"golang.org/x/image/math/fixed"

	"github.com/nicholasrossi0530/escpos-render/document"
	"github.com/nicholasrossi0530/escpos-render/internal/layout"
	"github.com/nicholasrossi0530/escpos-render/profile"
	"github.com/nicholasrossi0530/escpos-render/render"
)

const (
	margin       = 12
	glyphW       = 8
	glyphH       = 16
	lineUnit     = 18 // pixels per 1x text line
	unitsPerLine = 30 // ESC J motion units treated as one 1x line
)

var (
	paper  = color.NRGBA{255, 255, 255, 255}
	ink    = color.NRGBA{0, 0, 0, 255}
	redInk = color.NRGBA{200, 32, 32, 255}
	gray   = color.NRGBA{128, 128, 128, 255}
)

// Render returns the PNG rendering of doc as an image, annotated.
func Render(doc *document.Document, prof profile.Profile) *image.NRGBA {
	return RenderWith(doc, prof, render.Options{})
}

// RenderWith is Render with presentation options. Pass
// render.Options{PaperOnly: true} for an image that shows only what the
// print head puts on the paper.
func RenderWith(doc *document.Document, prof profile.Profile, opts render.Options) *image.NRGBA {
	res := layout.Layout(doc, prof)
	if opts.PaperOnly {
		res = res.PaperOnly()
	}
	if budget, bounded := opts.LineBudget(); bounded {
		res = res.Truncate(budget)
	}
	width := prof.DotsPerLine + 2*margin
	height := 2 * margin
	for _, row := range res.Rows {
		height += rowHeight(row)
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetNRGBA(x, y, paper)
		}
	}
	r := &renderer{img: img, res: res, y: margin}
	for _, row := range res.Rows {
		r.row(row)
	}
	return img
}

// Encode writes the annotated PNG rendering of doc to w.
func Encode(w io.Writer, doc *document.Document, prof profile.Profile) error {
	return EncodeWith(w, doc, prof, render.Options{})
}

// EncodeWith is Encode with presentation options.
func EncodeWith(w io.Writer, doc *document.Document, prof profile.Profile, opts render.Options) error {
	return png.Encode(w, RenderWith(doc, prof, opts))
}

func rowHeight(row layout.Row) int {
	switch row.Kind {
	case "text":
		return lineUnit * row.HeightMult
	case "feed":
		if row.Lines > 0 {
			return lineUnit * row.Lines
		}
		return row.Units * lineUnit / unitsPerLine
	case "cut":
		return 14
	case "kick", "marker":
		return lineUnit
	case "image":
		return row.Image.HeightDots*row.Image.ScaleY + 8
	case "barcode":
		return 56
	case "qr":
		return 72
	}
	return 0
}

type renderer struct {
	img *image.NRGBA
	res *layout.Result
	y   int
}

func (r *renderer) row(row layout.Row) {
	switch row.Kind {
	case "text":
		r.textRow(row)
	case "cut":
		r.cutRow(row)
	case "kick":
		label := fmt.Sprintf("[drawer kick: pin %d, %dms on, %dms off]",
			row.Kick.Pin, row.Kick.OnMs, row.Kick.OffMs)
		r.markerText(label)
	case "image":
		r.imageRow(row)
	case "barcode":
		r.boxPlaceholder(row.Align, 48, fmt.Sprintf("%s %s", row.Barcode.Symbology, row.Barcode.Data))
	case "qr":
		r.boxPlaceholder(row.Align, 64, fmt.Sprintf("QR %s", row.QR.Data))
	case "marker":
		r.markerText("[" + row.Marker + "]")
	}
	r.y += rowHeight(row)
}

// xAt converts a micro-unit position to a pixel x, offset for the
// row's alignment.
func (r *renderer) xAt(micro, rowMicro int, align string) int {
	free := r.res.LineMicro - rowMicro
	if free < 0 {
		free = 0
	}
	switch align {
	case "center":
		micro += free / 2
	case "right":
		micro += free
	}
	return margin + micro*r.res.Profile.DotsPerLine/r.res.LineMicro
}

func (r *renderer) textRow(row layout.Row) {
	baseline := r.y + lineUnit*row.HeightMult - 2
	for _, seg := range row.Segments {
		col := seg.Style.Red
		ic := ink
		if col {
			ic = redInk
		}
		pos := seg.StartMicro
		for _, rn := range seg.Text {
			x := r.xAt(pos, row.WidthMicro, row.Align)
			r.glyph(rn, seg.Style, x, baseline, ic)
			pos += seg.RuneMicro
		}
		if seg.Style.Underline > 0 {
			x0 := r.xAt(seg.StartMicro, row.WidthMicro, row.Align)
			x1 := r.xAt(pos, row.WidthMicro, row.Align)
			for t := 0; t < seg.Style.Underline; t++ {
				r.hline(x0, x1-1, baseline+1+t, ic)
			}
		}
	}
}

// glyph draws one rune scaled by the style multipliers with its
// bottom edge on baseline.
func (r *renderer) glyph(rn rune, s document.Style, x, baseline int, c color.NRGBA) {
	sx, sy := s.Width, s.Height
	top := baseline - glyphH*sy
	bits, ok := glyphBits(rn, s.Bold)
	if !ok {
		// Placeholder for a rune the bundled font cannot draw:
		// a hollow box, so missing coverage is visible.
		r.rect(x+1, top+2, x+glyphW*sx-2, baseline-2, c)
		return
	}
	for gy := 0; gy < glyphH; gy++ {
		rowBits := bits[gy]
		if rowBits == 0 {
			continue
		}
		for gx := 0; gx < glyphW; gx++ {
			if rowBits&(0x80>>gx) == 0 {
				continue
			}
			for dy := 0; dy < sy; dy++ {
				for dx := 0; dx < sx; dx++ {
					r.img.SetNRGBA(x+gx*sx+dx, top+gy*sy+dy, c)
				}
			}
		}
	}
}

type glyphKey struct {
	r    rune
	bold bool
}

// glyphCache holds thresholded 8x16 bitmaps per rune and weight.
var glyphCache = map[glyphKey][16]byte{}

// glyphBits rasterizes rn from the bundled font (or the geometric box
// glyphs) into a 16-row bitmap, thresholded to on/off so no
// anti-aliasing can vary.
func glyphBits(rn rune, bold bool) ([16]byte, bool) {
	key := glyphKey{rn, bold}
	if g, ok := glyphCache[key]; ok {
		return g, true
	}
	if g, ok := boxGlyph(rn); ok {
		glyphCache[key] = g
		return g, true
	}
	face := font.Face(inconsolata.Regular8x16)
	if bold {
		face = inconsolata.Bold8x16
	}
	dr, mask, maskp, _, ok := face.Glyph(fixed.P(0, inconsolata.Regular8x16.Ascent), rn)
	if !ok {
		return [16]byte{}, false
	}
	var g [16]byte
	for y := dr.Min.Y; y < dr.Max.Y; y++ {
		if y < 0 || y >= glyphH {
			continue
		}
		for x := dr.Min.X; x < dr.Max.X; x++ {
			if x < 0 || x >= glyphW {
				continue
			}
			_, _, _, a := mask.At(maskp.X+x-dr.Min.X, maskp.Y+y-dr.Min.Y).RGBA()
			if a > 0x7FFF {
				g[y] |= 0x80 >> x
			}
		}
	}
	glyphCache[key] = g
	return g, true
}

func (r *renderer) cutRow(row layout.Row) {
	y := r.y + 7
	x0, x1 := margin, margin+r.res.Profile.DotsPerLine
	// Dashed line; a partial cut leaves the leading edge solid.
	for x := x0; x < x1; x += 8 {
		end := x + 5
		if end > x1 {
			end = x1
		}
		r.hline(x, end-1, y, gray)
	}
	if row.Cut.Variant == "full" {
		for x := x0; x < x1; x += 8 {
			end := x + 5
			if end > x1 {
				end = x1
			}
			r.hline(x, end-1, y+1, gray)
		}
	}
}

func (r *renderer) imageRow(row layout.Row) {
	img := row.Image
	w := img.WidthDots * img.ScaleX
	if w > r.res.Profile.DotsPerLine {
		w = r.res.Profile.DotsPerLine // spec: excess raster data on a line is not printed
	}
	var x0 int
	switch row.Align {
	case "center":
		x0 = margin + (r.res.Profile.DotsPerLine-w)/2
	case "right":
		x0 = margin + r.res.Profile.DotsPerLine - w
	default:
		x0 = margin
	}
	wb := img.WidthBytes()
	for dy := 0; dy < img.HeightDots; dy++ {
		rowStart := dy * wb
		if rowStart >= len(img.Data) {
			break
		}
		for dot := 0; dot < img.WidthDots; dot++ {
			idx := rowStart + dot/8
			if idx >= len(img.Data) {
				break
			}
			if img.Data[idx]&(0x80>>(dot%8)) == 0 {
				continue
			}
			for sy := 0; sy < img.ScaleY; sy++ {
				for sx := 0; sx < img.ScaleX; sx++ {
					px := dot*img.ScaleX + sx
					if px >= w {
						continue
					}
					r.img.SetNRGBA(x0+px, r.y+4+dy*img.ScaleY+sy, ink)
				}
			}
		}
	}
}

// boxPlaceholder draws the deterministic stand-in used for barcodes
// and QR codes in v0.1: an outlined box with the payload as text.
func (r *renderer) boxPlaceholder(align string, h int, label string) {
	w := r.res.Profile.DotsPerLine * 3 / 4
	var x0 int
	switch align {
	case "center":
		x0 = margin + (r.res.Profile.DotsPerLine-w)/2
	case "right":
		x0 = margin + r.res.Profile.DotsPerLine - w
	default:
		x0 = margin
	}
	y0, y1 := r.y+4, r.y+h-4
	r.rect(x0, y0, x0+w-1, y1, gray)
	maxRunes := (w - 8) / glyphW
	runes := []rune(label)
	if len(runes) > maxRunes {
		runes = runes[:maxRunes]
	}
	ty := (y0+y1)/2 + glyphH/2
	style := document.Style{Font: "A", Width: 1, Height: 1}
	for i, rn := range runes {
		r.glyph(rn, style, x0+4+i*glyphW, ty, gray)
	}
}

// markerText draws a gray annotation line in 1x type.
func (r *renderer) markerText(label string) {
	baseline := r.y + lineUnit - 2
	style := document.Style{Font: "A", Width: 1, Height: 1}
	x := margin
	for _, rn := range label {
		if x+glyphW > margin+r.res.Profile.DotsPerLine {
			break
		}
		r.glyph(rn, style, x, baseline, gray)
		x += glyphW
	}
}

func (r *renderer) hline(x0, x1, y int, c color.NRGBA) {
	for x := x0; x <= x1; x++ {
		r.img.SetNRGBA(x, y, c)
	}
}

// rect draws a 1px outline.
func (r *renderer) rect(x0, y0, x1, y1 int, c color.NRGBA) {
	r.hline(x0, x1, y0, c)
	r.hline(x0, x1, y1, c)
	for y := y0; y <= y1; y++ {
		r.img.SetNRGBA(x0, y, c)
		r.img.SetNRGBA(x1, y, c)
	}
}
