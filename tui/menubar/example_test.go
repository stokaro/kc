package menubar_test

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/menubar"
)

// chosenMsg is the message the example's menu items send.
type chosenMsg string

func choose(name string) func() tea.Cmd {
	return func() tea.Cmd {
		return func() tea.Msg { return chosenMsg(name) }
	}
}

// This example opens a bar of two menus on a 40-column screen with the
// first one dropped down, draws the bar row and the drop-down without
// their colors, and picks the second entry with Down and Enter. The bar is
// closed before the entry runs, and the entry's command carries the
// program's own message.
func ExampleBar() {
	menus := []menubar.Menu{
		{Title: "&File", Items: []menubar.Item{
			{Label: "&View", Shortcut: "F3", Run: choose("view")},
			{Label: "&Edit", Shortcut: "F4", Run: choose("edit")},
			menubar.Separator(),
			{Label: "E&xit", Shortcut: "F10", Run: choose("exit")},
		}},
		{Title: "&Options", Items: []menubar.Item{
			{Label: "&Layout...", Run: choose("layout")},
		}},
	}

	var bar menubar.Bar
	bar.OpenAt(menus, 40, 0)

	fmt.Printf("|%s|\n", ansi.Strip(bar.RenderBar(40)))
	x, y, _, _ := bar.DropdownBounds()
	fmt.Printf("drop-down at column %d, row %d:\n", x, y)
	for line := range strings.SplitSeq(ansi.Strip(bar.RenderDropdown()), "\n") {
		fmt.Println(line)
	}

	bar.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown})
	cmd := bar.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	fmt.Println("open:", bar.IsOpen())
	fmt.Println("chosen:", cmd())
	// Output:
	// |  File     Options                      |
	// drop-down at column 0, row 1:
	// ┌───────────┐
	// │ View   F3 │
	// │ Edit   F4 │
	// ├───────────┤
	// │ Exit  F10 │
	// └───────────┘
	// open: false
	// chosen: edit
}

// This example draws the bar row of a closed bar and finds the title
// under a mouse click.
func ExampleTitleIndex() {
	menus := []menubar.Menu{{Title: "&Left"}, {Title: "&File"}, {Title: "&Right"}}

	fmt.Printf("|%s|\n", ansi.Strip(menubar.RenderTitles(menus, 30)))
	fmt.Println(menubar.TitleIndex(menus, 11))
	// Output:
	// |  Left     File     Right     |
	// 1
}
