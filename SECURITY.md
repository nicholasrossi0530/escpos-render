# Security policy

## Reporting a problem privately

Use GitHub's private reporting: the **Security** tab of this repository,
then **Report a vulnerability**. Only the maintainer sees the report.
Please do not open a public issue for a security problem.

## What counts

escpos-render is built to run on byte streams it did not produce: fixtures
from other people's software, fuzzed input, corrupt captures. Treat any of
these as a security bug and report it privately:

- A byte sequence that makes the parser or a renderer **panic**. The
  parser's contract is that it never fails, so a panic on any input is a
  bug by definition.
- A byte sequence that makes a render **hang** or use unbounded memory or
  time **with the default bounds in place** (`render.DefaultMaxLines`). With
  bounds disabled (a negative `MaxLines`), large output is expected and is
  not a bug.
- Anything that makes the CLI or the `escpostest` helper read or write
  outside the paths it was given.

A rendering that is merely wrong (a command interpreted differently from
the Epson reference, a layout off by a column) is a normal bug: open an
issue.

## What to expect

This is a one-maintainer project. Expect an acknowledgement within a week.
A fix for a confirmed panic or resource exhaustion ships as a patch
release with the triggering input added to the fuzz corpus.

## Supported versions

Only the latest release receives fixes.
