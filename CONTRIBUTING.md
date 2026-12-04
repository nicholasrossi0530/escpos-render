# Contributing to escpos-render

Bug reports, fixtures from real producers, and device photos are as
valuable here as code. The single most useful contribution right now is a
side-by-side of a render against paper from a real printer (see
"Open validation step" in NOTES.md).

## The conventions that matter

- **Cite the spec.** Every parser case names the command it implements and
  follows the Epson ESC/POS Command Reference. If you implement or change a
  command, cite the reference page in the code. Where real hardware is
  known to diverge from the reference, record it in NOTES.md under
  "Deliberate divergences from hardware".
- **Nothing is dropped silently.** A command the parser does not implement,
  or that a device profile discards, must still appear in the output as an
  `unsupported` or `ignored` element, with its arguments consumed so the
  stream stays in sync.
- **The parser never fails.** Any byte sequence must parse without a panic.
  CI runs a short fuzz pass on every PR; if you find a crasher, add it to
  the fuzz corpus.
- **Output is deterministic.** JSON and text are byte-identical across runs
  and platforms. PNG bytes are stable within a pinned Go release, which is
  why CI pins Go.
- **Fixtures have provenance.** A new fixture says where its bytes came
  from (a producer library and version, a hand-mirrored codebase, a
  capture from a device) in NOTES.md under "Fixture provenance".
- **No em-dashes** in code, comments, docs, or commit messages.

## Running the checks

CI runs exactly these, on Linux and macOS:

```
test -z "$(gofmt -l .)"
go vet ./...
go mod tidy && git diff --exit-code go.mod go.sum
go test ./...
go test ./parser/ -run xxx -fuzz '^FuzzParse$' -fuzztime 60s
go test ./parser/ -run xxx -fuzz '^FuzzParseIsDeterministic$' -fuzztime 30s
```

## Golden files

This repository's own goldens (`parser/testdata`, `render/*/testdata`)
regenerate with:

```
go test ./... -update
```

Use the Go version CI pins (see `.github/workflows/ci.yml`); PNG goldens
written by a different Go release can differ byte for byte. Read the diff
of every regenerated golden in review: the point of a golden is that a
human looked at the change.

(Consumers of the `escpostest` helper use `-escpos.update` instead, so the
flag cannot collide with their own `-update`.)

## Device profiles

A new profile (`profile/`) needs its source: the model's technical
reference for columns, fonts, and paper width, and its supported-command
list if Epson publishes one. Record both in NOTES.md.
