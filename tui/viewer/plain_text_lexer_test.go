package viewer

import (
	"strings"
	"testing"
)

// TestPlainTextIsShownPlain: text/plain content, such as a diagnosis
// finding or an explanation, is shown as plain text. chroma also lists
// text/plain for the Nu shell lexer and picked it, which colored words
// like "to", "last" and "code =" as script keywords. The lines carry no
// style codes either: as one token, the first line opened a style that
// the wrapped lines after it rendered differently.
func TestPlainTextIsShownPlain(t *testing.T) {
	const text = "error: Container app cannot pull its image\n" +
		"Back-off pulling image: rpc error: code = NotFound desc = failed to pull (x5, last 2026-11-28T17:40:18Z)\n"
	w := New("dracula")
	w.SetContent(text, Metadata{MimeType: "text/plain", Filename: "diagnosis.txt"})
	if got := w.selectLexer(text).Config().Name; got != "plaintext" {
		t.Errorf("text/plain is highlighted with the %q lexer, want plaintext", got)
	}
	want := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if strings.Join(w.lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("shown lines = %q, want the text as it is: %q", w.lines, want)
	}
}
