# escpos-render

A virtual ESC/POS printer. It interprets the raw byte stream a POS
application sends to a receipt or kitchen-ticket printer and renders it
to deterministic output, so printing can be golden-tested in CI with no
hardware.

## The problem

If your software prints receipts or kitchen tickets, that output is
almost certainly untested. There is no printer in CI, so byte-building
code is asserted (at best) against hand-written hex, and layout
regressions ship straight to production, which for POS software means
real restaurants during real service. escpos-render closes that gap:
feed it the same bytes you would send to the printer, snapshot the
output, and CI fails when a change alters what would have printed.

```
escpos-render --format json --profile 80mm -o receipt.json receipt.bin
escpos-render --format text receipt.bin
escpos-render --format png --profile tm-u220b -o ticket.png ticket.bin
escpos-render --format png --profile tm-u220b --paper-only -o preview.png ticket.bin
```

Flags come before the input path. Go's `flag` package stops parsing at
the first non-flag argument, so `... ticket.bin -o out.png` treats `-o`
and `out.png` as two more input files and fails.

Input is a file or stdin. Three formats:

- `json`: a canonical dump of the parsed document, the primary golden
  format. Stable field order, no timestamps, byte-identical across
  runs and platforms.
- `text`: a plain-text rendering. Content, alignment, wrapping, feeds,
  cuts, and markers survive; styling does not. Fast and trivially
  diffable.
- `png`: the human-facing rendering, with styles, raster images, and
  color.

### Two audiences, one renderer

By default the text and PNG renderings **annotate**: a command the
device discards, a code page change, a drawer kick, and a cut each
appear as a bracketed gray line. Nothing a stream asked for is ever
silently missing from the output. That is what a golden test wants, and
it is the only reason a discarded command is visible at all.

It is the wrong output for showing a person what their receipt will look
like. `--paper-only` (or `render.Options{PaperOnly: true}`) drops those
rows entirely and leaves the ink and the paper feed.

Dropped rather than blanked, deliberately. An ignored command produces
no paper motion on the device, so rendering it as an empty line would
invent a blank line the printer never prints. That is less faithful than
the annotation, not more.

`--paper-only` changes only the picture. The JSON document always
carries every ignored and unsupported element, so a caller that wants to
assert "this stream contained nothing the device would discard" checks
the document and is unaffected by the flag. Keep the annotated render in
CI and use the paper-only one to look at.

## Limitations, read this first

- **Nothing here has been validated against physical printouts yet.**
  Every implemented command follows the Epson ESC/POS Command
  Reference (download4.epson.biz), and the byte streams of two real
  producers parse correctly (see Verification below), but the
  side-by-side comparison of a PNG render against paper from a real
  TM-U220B is still pending. Treat renders as spec-faithful, not
  device-proven.
- Barcodes and QR codes render as **placeholders**: an outlined box
  carrying the symbology and payload text. Goldens still catch content
  changes; nobody could scan the output. Real symbology rendering is
  the top v0.2 item.
- The legacy `ESC *` bit-image modes, page mode, `GS ( L` graphics,
  CJK, and the Thai and Arabic code pages are not implemented. Streams
  using them stay in sync (argument lengths are consumed) and the
  dropped command appears as a visible `unsupported` element in every
  output format. Nothing is skipped silently.
- PNG geometry is approximate: glyphs come from a bundled 8x16 bitmap
  font positioned on the device's real column grid, not from the
  device's actual 12x24 or 9x9 font. Proportions are receipt-like, not
  dot-exact. Font B renders with the same glyphs as font A but on its
  own column count.
- Characters outside the bundled font's coverage (ASCII, Latin-1,
  Latin Extended-A, CP437 box and block art) render as a hollow
  placeholder box in PNG. JSON and text always carry the correctly
  decoded Unicode.
- One line of ESC J motion units is approximated at 30 units; `ESC 2`
  and `ESC 3` line spacing are recorded but do not change layout.

## Verification status

Per command, "spec" means implemented from the Epson ESC/POS Command
Reference; "producer" means additionally exercised by byte streams
from a real ESC/POS generator (the Go producer in crustlogic-api,
whose byte shapes the kitchen-ticket and receipt fixtures mirror, and
the Dart esc_pos_utils_plus package, whose generated stream is a
committed fixture). No command is device-verified yet.

| Command | Function | Status |
|---|---|---|
| text, LF | print, line feed | spec + both producers |
| ESC @ | initialize | spec + both producers |
| ESC E | emphasized | spec + both producers |
| ESC a | justification | spec + both producers |
| ESC d | feed n lines | spec + both producers |
| GS ! | character size | spec + both producers (unsupported on `tm-u220b`) |
| GS V | cut (all four forms) | spec + both producers |
| ESC - | underline | spec + Go producer |
| ESC M | font A/B | spec + Go producer |
| ESC r | red print | spec + Go producer |
| ESC p | drawer kick | spec + Go producer |
| ESC $ | absolute position (0 only) | spec + Dart producer |
| FS . | cancel Kanji mode | spec + Dart producer |
| ESC ! | print mode | spec only |
| ESC J | feed n units | spec only |
| ESC t | code page select | spec only |
| GS v 0 | raster image | spec only |
| GS k | barcode (placeholder) | spec only |
| GS ( k | QR (placeholder) | spec only |

## Determinism

Determinism is the entire point; a golden format that flakes is
useless. The rules:

- The bitmap font ships with the tool (pinned x/image inconsolata),
  never a system font. Glyphs are hard-thresholded; there is no
  anti-aliasing to vary.
- No timestamps, no environment data, no map iteration in any output
  path. Layout math is integer only.
- The test suite renders every fixture twice and byte-compares, and CI
  runs the byte-compared goldens on both Linux and macOS.
- JSON and text output are stable across Go versions. PNG bytes are
  guaranteed stable only within a pinned Go release (the stdlib PNG
  encoder may change between releases), which is why CI pins Go and
  why JSON is the recommended golden format.

## Profiles

| Profile | Columns (font A/B) | Dots per line | Notes |
|---|---|---|---|
| `80mm` | 48 / 64 | 576 | generic thermal, TM-T20 class |
| `58mm` | 32 / 42 | 384 | generic thermal |
| `tm-u220b` | 33 / 40 | 360 nominal | Epson TM-U220B impact, 76 mm paper, two-color, font B as the power-on default, and `GS !` treated as unsupported |

Profiles carry per-model command support, not just geometry. Epson
publishes a supported-command list per printer, and a command outside
that list produces silence on paper rather than an error on the wire.
The `tm-u220b` profile marks `GS !` (select character size) unsupported
because Epson's TM-U220 command list omits it: that model takes its
character size from `ESC !` bits 4 and 5 instead, capped at 2x per
axis. A stream that sizes text with `GS !` renders here as ignored,
with the size change visibly not applied, which is what the printer
does.

This is the failure mode the tool exists to catch. A renderer that
applied `GS !` on every profile would show a double-height header that
the device prints at single height, and the golden would certify the
bug.

## Library

```go
import (
    "github.com/nicholasrossi0530/escpos-render/parser"
    "github.com/nicholasrossi0530/escpos-render/profile"
    "github.com/nicholasrossi0530/escpos-render/render/pngrender"
    "github.com/nicholasrossi0530/escpos-render/render/textrender"
)

doc := parser.Parse(rawBytes, profile.P80mm) // never fails; problems become
                                             // warnings and visible elements
jsonBytes, _ := doc.MarshalCanonical()
txt := textrender.Render(doc, profile.P80mm)
img := pngrender.Render(doc, profile.P80mm) // *image.NRGBA
```

A typical golden test: build the bytes with your production code,
parse, `MarshalCanonical`, compare against the committed golden.

## Roadmap

v0.2 candidates, roughly in order: real 1D barcode and QR rendering,
`ESC *` bit images, device validation pass against a TM-U220B and a
thermal printer, `ESC 3` line spacing in layout, a pixel-diff helper
for PNG goldens. Page mode, CJK, and an HTML or PDF renderer are
further out.

## License

MIT
