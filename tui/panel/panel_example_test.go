package panel_test

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/panel"
)

// note is a widget that shows one line of text.
type note struct{ text string }

func (n *note) Init(context.Context) tea.Cmd                    { return nil }
func (n *note) Update(context.Context, tea.Msg) (tea.Cmd, bool) { return nil, false }
func (n *note) View(context.Context, panel.Frame) tea.View      { return tea.NewView(n.text) }
func (n *note) SetFocus(context.Context, bool)                  {}
func (n *note) Teardown(context.Context)                        {}

// FrameInfo puts a status in the bottom border, before the mode label.
func (n *note) FrameInfo(context.Context, panel.FrameInfoRequest) panel.FrameInfo {
	return panel.FrameInfo{FooterStatus: "1 line", SuppressFooter: true}
}

// The program registers its modes, each with a label and a widget
// factory; the panel draws the active widget in its frame.
func ExamplePanel() {
	ctx := context.Background()
	const modeAbout panel.Mode = 1
	p := panel.New(panel.Hooks{})
	p.RegisterMode(panel.ModeList, "List", func() panel.Widget { return &note{text: "the list"} })
	p.RegisterMode(modeAbout, "About", func() panel.Widget { return &note{text: "about"} })
	p.SetPath("/docs")

	show := func() {
		for line := range strings.SplitSeq(ansi.Strip(p.Render(ctx, 30, 4, true)), "\n") {
			fmt.Println(line)
		}
	}
	show()
	p.SetMode(ctx, modeAbout)
	show()
	// Output:
	// ┌─ /docs ────────────────────┐
	// │the list                    │
	// │                            │
	// └─────────── 1 line • List ──┘
	// ┌─ /docs ────────────────────┐
	// │about                       │
	// │                            │
	// └────────── 1 line • About ──┘
}
