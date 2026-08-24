# Implementation notes

Working notes that do not belong in the README: sources, deliberate
divergences from real hardware, and fixture provenance.

## Sources

- Epson ESC/POS Command Reference for TM printers,
  https://download4.epson.biz/sec_pubs/pos/reference_en/escpos/
  (the per-command pages were read during implementation; each parser
  case cites its command).
- TM-U220 Technical Reference Guide Rev. H
  (files.support.epson.com/pdf/pos/bulk/tm-u220_trg_en_std_revh.pdf)
  for the TM-U220B profile: 33/40 columns at DIP 2-1 OFF on 76 mm
  paper, font A 9x9, font B 7x9, font B default.

## Per-model command support

Epson's command reference publishes a supported-command list per
printer, and the lists are not interchangeable within a family. The
TM-U220 page enumerates its set (ESC !, ESC M, ESC r, ESC E, ESC -,
ESC a, ESC d, ESC p, ESC t, GS V, GS I, GS a, GS r, the GS ( family)
and omits GS !. The GS section of that list is short and specific
rather than a stub, so the omission reads as deliberate.

Consequences encoded in the tm-u220b profile:

- GS ! is recorded as ignored, not applied. A producer sizing text
  with GS ! gets nothing on this hardware.
- ESC ! is the size path that works: bit 0 font, bit 3 emphasized,
  bit 4 double-height, bit 5 double-width, bit 7 underline, capped at
  2x per axis.
- The power-on font is B. ESC M's [Default] block gives n = 1 for the
  TM-U220, ESC !'s [Default] block gives n = 1 (bit 0 set, Font 2),
  and TRG Rev. H p. 1-6 says so in text. Font A is 9x9 at 33 columns
  and 13.3 cpi, font B is 7x9 at 40 columns and 16 cpi, both at DIP
  2-1 OFF. DIP 2-1 ON gives 35/42. No DIP or memory switch changes
  which font is the default.
- Epson documents that ESC ! and the standalone commands overwrite
  each other: ESC M overwrites bit 0, ESC E bit 3, ESC - bit 7, GS !
  bits 4 and 5. A producer should compose one ESC ! rather than mix
  the two vocabularies.

Not documented anywhere Epson publishes: what the TM-U220 does with
the two bytes of an unrecognized GS ! . This tool assumes they are
consumed and discarded. No stray glyphs have been reported on real
Broadway paper, which is weak supporting evidence and not proof.

## Deliberate divergences from hardware

- A real printer only prints buffered text when a print command (LF,
  ESC d, ESC J, cut with feed) arrives. This tool also renders a
  trailing run with no final LF, because a test stream that forgets
  the last LF should still show its content.
- Per the spec, GS v 0 in standard mode is honored only at the start
  of a line with an empty buffer; mid-line raster data is treated as
  text by the printer. This tool closes the pending line and renders
  the image anyway.
- ESC 2 and ESC 3 line spacing are recorded as unsupported and do not
  affect layout; vertical spacing is fixed per profile.
- The TM-U220B has no autocutter; GS V still renders a cut marker on
  that profile because the bytes asked for one (crustlogic-api sends
  GS V deliberately so cutter models work unchanged).
- CR (0x0D) is dropped without a document element, matching the
  common ignore-CR configuration.
- QR model, module size, and error correction functions (GS ( k cn=49
  fn 65/67/69) are consumed without a document element; they configure
  a placeholder that renders at fixed size. When real QR rendering
  lands they should be captured.

## Fixture provenance

- The kitchen ticket, receipt, and drawer kick fixtures are
  hand-mirrored from crustlogic-api internal/printing/escpos
  (printer.go and commands.go): same command set, same delta-emission
  pattern per styled line, same trailer (ESC d 3, GS V 66 0), same
  drawer pulse (ESC p 0 25 250). Its unit tests assert the same byte
  shapes these fixtures use.
- dart_cross_check.bin was generated with esc_pos_utils_plus 2.0.4:
  a Flutter test harness calling Generator(PaperSize.mm80,
  CapabilityProfile.load()) with reset, a centered bold line, a plain
  line, a 2x2 line, a right-aligned line, feed(2), cut. The package
  depends on Flutter, so plain `dart run` cannot execute it; use
  `flutter test` with a test that writes the bytes to a file.
- Generating the Dart fixture surfaced ESC $ and FS ., which
  esc_pos_utils_plus emits before every line. That is the cross-check
  doing its job; expect more such finds from other producers.

## Open validation step

The one check this tool cannot do for itself: print the CrustLogic
kitchen-ticket and receipt streams on the physical TM-U220B (and the
TM-T20-class thermal), render the same bytes here, and compare paper
against PNG. Two specific things to look at on paper:

1. Does the ticket really print in font B (40 columns) by default?
   The profile says yes per the Epson reference; the producer code
   comments assume font A. If paper shows 33-column font A, the DIP
   configuration differs and the profile default should be revisited.
2. Red styling on the two-color ribbon: the render draws red for
   ESC r 1; confirm the physical ribbon actually switches.
