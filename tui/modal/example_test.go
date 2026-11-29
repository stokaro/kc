package modal_test

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/modal"
)

// text is window content that shows a fixed text and puts Enter in the
// key bar.
type text string

func (t text) Init() tea.Cmd                       { return nil }
func (t text) Update(tea.Msg) (tea.Model, tea.Cmd) { return t, nil }
func (t text) View() tea.View                      { return tea.NewView(string(t)) }
func (t text) FooterHints() []modal.Hint {
	return []modal.Hint{{Key: "Enter", Label: "OK", Enabled: true}}
}

// A dialog window over a 40x9 screen of dots, printed without its
// colors: the frame with its title, the padding around it, and the key bar
// on the last row. A lone Esc closes it, and the stack is empty again.
func ExampleManager() {
	m := modal.NewManager(0)
	w := modal.NewWindow("Hello", text("Saved."), modal.EscOnce)
	m.Register("hello", w)
	screen := strings.TrimSuffix(strings.Repeat(strings.Repeat(".", 40)+"\n", 9), "\n")
	w.SetDimensions(40, 9)
	w.SetWindowed(20, 4, screen)
	m.Show("hello")

	for line := range strings.SplitSeq(ansi.Strip(m.View().Content), "\n") {
		fmt.Printf("|%s|\n", line)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	fmt.Println("open:", m.IsVisible())
	// Output:
	// |........................................|
	// |.........                      .........|
	// |......... ┌───── Hello ──────┐ .........|
	// |......... │Saved.            │ .........|
	// |......... │                  │ .........|
	// |......... └──────────────────┘ .........|
	// |.........                      .........|
	// |........................................|
	// | EnterOK                                |
	// open: false
}

// Fit places a window over the panel it belongs to: here the right one of
// two panels on an 80x24 screen, under a menu bar and the panel's top
// border.
func ExampleWindow_Fit() {
	w := modal.NewWindow("Rename", text("New name:"), modal.EscOnce)
	w.Fit(modal.Area{
		Width: 80, Height: 24,
		PanelX: 40, PanelWidth: 40, PanelHeight: 21,
		Top: 2,
	}, 30, 6)
	pos, _ := w.WindowPosition()
	fmt.Printf("%+v\n", pos)
	// Output:
	// {X:45 Y:8 Width:30 Height:6}
}
