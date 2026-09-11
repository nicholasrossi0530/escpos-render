package escpostest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicholasrossi0530/escpos-render/escpostest"
	"github.com/nicholasrossi0530/escpos-render/internal/fixtures"
	"github.com/nicholasrossi0530/escpos-render/profile"
	"github.com/nicholasrossi0530/escpos-render/render"
)

// recorder stands in for *testing.T so the failure paths can be
// asserted on without failing this suite.
type recorder struct {
	testing.TB
	errs  []string
	fatal []string
	logs  []string
}

func (r *recorder) Helper()                   {}
func (r *recorder) Errorf(f string, a ...any) { r.errs = append(r.errs, fmt.Sprintf(f, a...)) }
func (r *recorder) Error(a ...any)            { r.errs = append(r.errs, fmt.Sprint(a...)) }
func (r *recorder) Fatalf(f string, a ...any) { r.fatal = append(r.fatal, fmt.Sprintf(f, a...)) }
func (r *recorder) Logf(f string, a ...any)   { r.logs = append(r.logs, fmt.Sprintf(f, a...)) }
func (r *recorder) failed() bool              { return len(r.errs) > 0 || len(r.fatal) > 0 }
func (r *recorder) all() string {
	return strings.Join(append(append([]string{}, r.errs...), r.fatal...), "\n")
}

func TestRoundTripCreatesThenMatches(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "receipt.json")
	raw := fixtures.Receipt()

	// Without the golden, and without update, the failure has to say
	// how to fix itself.
	missing := &recorder{TB: t}
	escpostest.AssertJSON(missing, path, raw, profile.P80mm)
	if !missing.failed() {
		t.Fatal("a missing golden must fail")
	}
	if !strings.Contains(missing.all(), "-escpos.update") {
		t.Errorf("the missing-golden message must name the fix, got: %s", missing.all())
	}

	// With update, it is written, directories and all.
	t.Setenv("ESCPOS_UPDATE_GOLDENS", "1")
	created := &recorder{TB: t}
	escpostest.AssertJSON(created, path, raw, profile.P80mm)
	if created.failed() {
		t.Fatalf("update run failed: %s", created.all())
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("golden was not written: %v", err)
	}

	// And now it matches.
	t.Setenv("ESCPOS_UPDATE_GOLDENS", "")
	matched := &recorder{TB: t}
	escpostest.AssertJSON(matched, path, raw, profile.P80mm)
	if matched.failed() {
		t.Errorf("golden should match immediately after being written: %s", matched.all())
	}
}

func TestMismatchReportsFirstDifferingLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ticket.txt")

	t.Setenv("ESCPOS_UPDATE_GOLDENS", "1")
	escpostest.AssertText(&recorder{TB: t}, path, fixtures.Receipt(), profile.P80mm)
	t.Setenv("ESCPOS_UPDATE_GOLDENS", "")

	// A different stream must be reported against that golden.
	r := &recorder{TB: t}
	escpostest.AssertText(r, path, fixtures.KitchenTicket(), profile.P80mm)
	if !r.failed() {
		t.Fatal("a changed stream must fail its golden")
	}
	msg := r.all()
	for _, want := range []string{"first difference at line", "- golden, + this run"} {
		if !strings.Contains(msg, want) {
			t.Errorf("diff should contain %q, got:\n%s", want, msg)
		}
	}
}

func TestUpdateRequestedHonoursEnv(t *testing.T) {
	t.Setenv("ESCPOS_UPDATE_GOLDENS", "")
	if escpostest.UpdateRequested() {
		t.Error("empty env must not request an update")
	}
	t.Setenv("ESCPOS_UPDATE_GOLDENS", "0")
	if escpostest.UpdateRequested() {
		t.Error(`"0" must not request an update`)
	}
	t.Setenv("ESCPOS_UPDATE_GOLDENS", "1")
	if !escpostest.UpdateRequested() {
		t.Error(`"1" must request an update`)
	}
}

// The options-carrying variants must actually reach the renderer.
func TestPaperOnlyOptionReachesTheRenderer(t *testing.T) {
	dir := t.TempDir()
	annotated := filepath.Join(dir, "annotated.txt")
	paper := filepath.Join(dir, "paper.txt")
	raw := fixtures.UnsupportedCommands()

	t.Setenv("ESCPOS_UPDATE_GOLDENS", "1")
	escpostest.AssertText(&recorder{TB: t}, annotated, raw, profile.P80mm)
	escpostest.AssertTextWith(&recorder{TB: t}, paper, raw, profile.P80mm, render.Options{PaperOnly: true})
	t.Setenv("ESCPOS_UPDATE_GOLDENS", "")

	a, _ := os.ReadFile(annotated)
	p, _ := os.ReadFile(paper)
	if string(a) == string(p) {
		t.Error("PaperOnly must change the text rendering of a stream containing unsupported commands")
	}
}
