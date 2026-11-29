package styles_test

import (
	"fmt"
	"image/color"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/styles"
)

// This example applies a dark skin at startup: the panel styles take the
// palette's colors.
func ExampleApply() {
	p := styles.DefaultPalette()
	p.Background = lipgloss.Black
	p.CursorBackground = lipgloss.Yellow
	styles.Apply(p)
	defer styles.Apply(styles.DefaultPalette()) // A program keeps its palette; the example puts the default back.

	fmt.Println(styles.Current().Background == lipgloss.Black)
	fmt.Println(styles.PanelItemSelectedStyle.GetBackground() == lipgloss.Yellow)
	// Output:
	// true
	// true
}

// This example picks the text color for labels on several backgrounds.
func ExampleContrastText() {
	name := func(c color.Color) string {
		if c == lipgloss.Black {
			return "black"
		}
		return "white"
	}
	for _, bg := range []color.Color{
		lipgloss.Blue,
		lipgloss.Cyan,
		lipgloss.Color("#1e1e2e"),
		lipgloss.Color("#f5e0dc"),
	} {
		fmt.Println(name(styles.ContrastText(bg)))
	}
	// Output:
	// white
	// black
	// white
	// black
}

// This example centers a title in a 12-column line. The bars mark the
// edges; the filler is drawn in the style given, here the panel's.
func ExampleAlignCenter() {
	line := styles.AlignCenter(12, "Name", styles.PanelHeaderStyle)

	fmt.Printf("|%s|\n", ansi.Strip(line))
	// Output:
	// |    Name    |
}
