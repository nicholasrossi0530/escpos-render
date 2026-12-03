// Package escpostest turns escpos-render into a drop-in golden-test
// assertion for the project whose printing you want covered.
//
// The library can already parse a stream and render it; what every
// consumer then writes for itself is the same twenty lines of compare
// the golden, honour an update flag, and print a diff worth reading.
// This package is those twenty lines, so a print test reads as one
// call:
//
//	func TestKitchenTicket(t *testing.T) {
//	    raw := myapp.BuildKitchenTicket(order) // your production bytes
//	    escpostest.AssertJSON(t, "testdata/kitchen_ticket.json", raw, profile.TMU220B)
//	}
//
// Run the suite normally and the test fails when the bytes your code
// would send to the printer change. Run it with -escpos.update (or
// ESCPOS_UPDATE_GOLDENS=1) to rewrite the goldens after a change you
// meant to make, then read the diff in code review.
//
// # Which format to assert on
//
// JSON is the format to reach for. It is the canonical document dump:
// stable field order, no timestamps, byte-identical across platforms
// and Go releases, and it carries every element including the commands
// the device would discard.
//
// Text is a readable second opinion; it captures content, alignment
// and wrapping but not styling, and it produces a diff a reviewer can
// scan.
//
// PNG is for humans, and its bytes are only guaranteed stable within a
// pinned Go release, because the standard library's PNG encoder may
// change between them. Assert on it only in a suite that pins its Go
// version, which is why AssertPNG says so when it fails.
package escpostest

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicholasrossi0530/escpos-render/parser"
	"github.com/nicholasrossi0530/escpos-render/profile"
	"github.com/nicholasrossi0530/escpos-render/render"
	"github.com/nicholasrossi0530/escpos-render/render/pngrender"
	"github.com/nicholasrossi0530/escpos-render/render/textrender"
)

// The flag is namespaced rather than plain "update" so that importing
// this package cannot collide with an update flag the consumer's own
// suite already defines.
var updateFlag = flag.Bool("escpos.update", false,
	"rewrite escpos-render golden files instead of comparing them")

// UpdateRequested reports whether goldens should be rewritten rather
// than compared. It is true when -escpos.update is passed or when
// ESCPOS_UPDATE_GOLDENS is set to a non-empty value other than "0".
//
// The environment variable exists for suites driven by a Makefile or a
// CI job, where threading a flag through is awkward.
func UpdateRequested() bool {
	if updateFlag != nil && *updateFlag {
		return true
	}
	v := os.Getenv("ESCPOS_UPDATE_GOLDENS")
	return v != "" && v != "0"
}

// AssertJSON parses raw against prof and compares the canonical JSON
// document against the golden file at path.
func AssertJSON(t testing.TB, path string, raw []byte, prof profile.Profile) {
	t.Helper()
	AssertJSONWith(t, path, raw, prof, render.Options{})
}

// AssertJSONWith is AssertJSON with render options. The options do not
// affect the document, which always carries every element; it is
// accepted so a table of cases can pass one Options through to
// whichever format it asserts on.
func AssertJSONWith(t testing.TB, path string, raw []byte, prof profile.Profile, _ render.Options) {
	t.Helper()
	doc := parser.Parse(raw, prof)
	got, err := doc.MarshalCanonical()
	if err != nil {
		t.Fatalf("escpostest: marshalling the parsed document: %v", err)
	}
	compare(t, path, got, true, "")
}

// AssertText parses raw against prof and compares the plain-text
// rendering against the golden file at path.
func AssertText(t testing.TB, path string, raw []byte, prof profile.Profile) {
	t.Helper()
	AssertTextWith(t, path, raw, prof, render.Options{})
}

// AssertTextWith is AssertText with render options, so a golden can
// cover the paper-only rendering or a specific line bound.
func AssertTextWith(t testing.TB, path string, raw []byte, prof profile.Profile, opts render.Options) {
	t.Helper()
	doc := parser.Parse(raw, prof)
	compare(t, path, []byte(textrender.RenderWith(doc, prof, opts)), true, "")
}

// AssertPNG parses raw against prof and compares the PNG rendering
// against the golden file at path.
//
// PNG bytes are stable only within a pinned Go release. Pin the Go
// version in the suite that calls this, or prefer AssertJSON.
func AssertPNG(t testing.TB, path string, raw []byte, prof profile.Profile) {
	t.Helper()
	AssertPNGWith(t, path, raw, prof, render.Options{})
}

// AssertPNGWith is AssertPNG with render options, so a golden can
// cover the paper-only rendering a person would be shown.
func AssertPNGWith(t testing.TB, path string, raw []byte, prof profile.Profile, opts render.Options) {
	t.Helper()
	doc := parser.Parse(raw, prof)
	var buf bytes.Buffer
	if err := pngrender.EncodeWith(&buf, doc, prof, opts); err != nil {
		t.Fatalf("escpostest: encoding the PNG rendering: %v", err)
	}
	compare(t, path, buf.Bytes(), false, "PNG bytes are only stable within a pinned Go release; "+
		"pin the Go version in this suite, or assert on the JSON document instead")
}

// compare is the shared golden mechanism. textual selects a readable
// line diff over a byte-count summary, and note is appended to a
// mismatch when the format has a caveat worth repeating at the moment
// it bites.
func compare(t testing.TB, path string, got []byte, textual bool, note string) {
	t.Helper()

	if UpdateRequested() {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatalf("escpostest: creating %s: %v", dir, err)
			}
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatalf("escpostest: writing golden %s: %v", path, err)
		}
		t.Logf("escpostest: wrote golden %s (%d bytes)", path, len(got))
		return
	}

	want, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			t.Fatalf("escpostest: golden %s does not exist; "+
				"create it by running this test with -escpos.update", path)
		}
		t.Fatalf("escpostest: reading golden %s: %v", path, err)
	}
	if bytes.Equal(got, want) {
		return
	}

	var msg strings.Builder
	fmt.Fprintf(&msg, "escpostest: %s does not match what this stream would print.\n", path)
	if textual {
		msg.WriteString(diff(string(want), string(got)))
	} else {
		fmt.Fprintf(&msg, "golden is %d bytes, this run produced %d.\n", len(want), len(got))
	}
	if note != "" {
		fmt.Fprintf(&msg, "\nnote: %s.\n", note)
	}
	msg.WriteString("\nIf the change was intended, re-run with -escpos.update and review the diff.")
	t.Error(msg.String())
}

// diff renders the first differing lines with a little context. A full
// dump of both sides is unreadable for a receipt of any length, and the
// first divergence is almost always the one that explains the failure.
func diff(want, got string) string {
	wl := strings.Split(want, "\n")
	gl := strings.Split(got, "\n")

	first := -1
	for i := 0; i < len(wl) || i < len(gl); i++ {
		if lineAt(wl, i) != lineAt(gl, i) {
			first = i
			break
		}
	}
	if first < 0 {
		return "(files differ only in trailing bytes)\n"
	}

	const context, shown = 2, 8
	start := first - context
	if start < 0 {
		start = 0
	}
	end := first + shown

	var b strings.Builder
	fmt.Fprintf(&b, "first difference at line %d:\n\n", first+1)
	for i := start; i < end && (i < len(wl) || i < len(gl)); i++ {
		w, g := lineAt(wl, i), lineAt(gl, i)
		switch {
		case w == g:
			fmt.Fprintf(&b, "  %4d | %s\n", i+1, w)
		default:
			if i < len(wl) {
				fmt.Fprintf(&b, "- %4d | %s\n", i+1, w)
			}
			if i < len(gl) {
				fmt.Fprintf(&b, "+ %4d | %s\n", i+1, g)
			}
		}
	}
	fmt.Fprintf(&b, "\n(- golden, + this run; %d golden lines, %d produced)\n", len(wl), len(gl))
	return b.String()
}

func lineAt(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return ""
}
