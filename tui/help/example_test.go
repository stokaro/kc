package help_test

import (
	"fmt"
	"strings"
	"testing/fstest"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/help"
)

// A program reads its pages into a book, searches it, and shows it in a
// viewer. Here the pages come from a map; a program usually embeds them.
func Example() {
	book, err := help.NewBook(fstest.MapFS{
		"index.md": {Data: []byte("# Index\n\n- [Panels](panels.md)\n- [Using the help](help.md)\n")},
		"help.md":  {Data: []byte("# Using the help\n\nTab selects a link, Enter follows it.\n")},
		"panels.md": {Data: []byte("# Panels\n\nTwo panels side by side. " +
			"Tab moves to the other panel. Back to the [index](index.md).\n")},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, m := range book.Search("tab") {
		fmt.Printf("%s: %d match\n", m.Page.Title, m.Count)
	}
	fmt.Println("check:", book.Check(40))

	v := help.NewViewer(book, help.Index)
	v.SetDimensions(30, 6)
	v.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter})) // follow the first link
	fmt.Println("page:", v.Page())
	for line := range strings.SplitSeq(ansi.Strip(v.View().Content), "\n") {
		fmt.Printf("|%s|\n", line)
	}
	// Output:
	// Panels: 1 match
	// Using the help: 1 match
	// check: <nil>
	// page: panels
	// |  Panels                      |
	// |                              |
	// | Two panels side by side. Tab |
	// | moves to the other panel.    |
	// | Back to the index.           |
	// |                              |
}
