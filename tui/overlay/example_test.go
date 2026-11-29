package overlay_test

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/overlay"
)

// This example centers a small dialog over a screen of dots.
func ExampleComposite() {
	screen := strings.TrimSuffix(strings.Repeat(strings.Repeat(".", 20)+"\n", 5), "\n")
	dialog := strings.Join([]string{
		"┌──────┐",
		"│ Done │",
		"└──────┘",
	}, "\n")

	fmt.Println(overlay.Composite(dialog, screen, overlay.Center, overlay.Center, 0, 0))
	// Output:
	// ....................
	// ......┌──────┐......
	// ......│ Done │......
	// ......└──────┘......
	// ....................
}

// This example puts a one-line notice at the bottom right corner, one
// column in from the edge.
func ExampleComposite_corner() {
	screen := strings.TrimSuffix(strings.Repeat(strings.Repeat(".", 20)+"\n", 3), "\n")

	fmt.Println(overlay.Composite("[saved]", screen, overlay.Right, overlay.Bottom, -1, 0))
	// Output:
	// ....................
	// ....................
	// ............[saved].
}

type text string

func (t text) View() tea.View { return tea.NewView(string(t)) }

// This example draws one view over another with a Model, as a program does
// with two Bubble Tea models.
func ExampleModel() {
	m := overlay.New(text("hello"), text("..........\n.........."), overlay.Left, overlay.Top, 2, 1)

	fmt.Println(m.View().Content)
	// Output:
	// ..........
	// ..hello...
}
