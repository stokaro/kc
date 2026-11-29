package viewer_test

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/viewer"
)

// This example shows a text of ten lines in a frame four lines high, pages
// down once as the PgDn key does, and prints the page without its colors
// and the position the footer shows.
func ExampleWidget() {
	var text strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&text, "line %d of the notes\n", i)
	}
	w := viewer.New("")
	w.SetContent(text.String(), viewer.Metadata{Filename: "notes.txt"})
	frame := viewer.Frame{Width: 24, Height: 4}
	w.Resize(frame.Width, frame.Height)

	w.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})

	for line := range strings.SplitSeq(ansi.Strip(w.View(frame)), "\n") {
		fmt.Println(strings.TrimRight(line, " "))
	}
	current, total := w.Position()
	above, below := w.ScrollIndicators()
	fmt.Printf("line %d of %d, more above: %v, more below: %v\n", current, total, above, below)
	// Output:
	// line 5 of the notes
	// line 6 of the notes
	// line 7 of the notes
	// line 8 of the notes
	// line 8 of 10, more above: true, more below: true
}

// This example searches the text as a user does: "/" opens the search
// dialog, the query is typed, Enter runs it, and n goes to the next match.
func ExampleWidget_search() {
	w := viewer.New("")
	w.SetContent("alpha\nbeta\ngamma\nbeta again\ndelta\n", viewer.Metadata{})
	w.Resize(20, 3)

	keys := []tea.KeyPressMsg{{Code: '/', Text: "/"}}
	for _, r := range "beta" {
		keys = append(keys, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	keys = append(keys, tea.KeyPressMsg{Code: tea.KeyEnter})
	for _, k := range keys {
		w.Update(k)
	}
	line, _ := w.FocusLine()
	fmt.Println(w.SearchSummary(), "on line", line+1) // FocusLine counts from 0.

	w.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	line, _ = w.FocusLine()
	fmt.Println(w.SearchSummary(), "on line", line+1)
	// Output:
	// /beta (1/2) on line 2
	// /beta (2/2) on line 4
}

// This example describes raw bytes instead of sending them to the
// terminal, as SetContent does for content of BinaryMIME.
func ExampleBinaryPreview() {
	fmt.Print(viewer.BinaryPreview([]byte("\x00\x01binary\xff")))
	// Output:
	// Binary content, shown as a hex dump. F5 saves the original bytes.
	//
	// Size:          9 bytes
	// Content type:  application/octet-stream (detected)
	// SHA-256:       045dd13b31563c2e7ab2cd6676c484b542d64b39f01d66ad563ce3a0ecdc1b18
	//
	// 00000000  00 01 62 69 6e 61 72 79  ff                       |..binary.|
}
