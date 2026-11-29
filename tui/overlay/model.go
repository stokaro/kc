package overlay

import (
	tea "charm.land/bubbletea/v2"
)

// viewer is anything that draws a view, such as a tea.Model.
type viewer interface{ View() tea.View }

// Model composes Foreground over Background at the requested position/offsets.
type Model struct {
	Foreground viewer
	Background viewer
	XPosition  Position
	YPosition  Position
	XOffset    int
	YOffset    int
}

// New returns a Model that draws fore over back at the given positions and
// offsets.
func New(fore, back viewer, xPos, yPos Position, xOff, yOff int) *Model {
	return &Model{
		Foreground: fore,
		Background: back,
		XPosition:  xPos,
		YPosition:  yPos,
		XOffset:    xOff,
		YOffset:    yOff,
	}
}

// Init returns nil: the Model starts no work of its own.
func (m *Model) Init() tea.Cmd { return nil }

// Update returns m unchanged. The program updates the foreground and the
// background itself.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) { return m, nil }

// View draws Foreground over Background with Composite. A nil one counts as
// an empty view.
func (m *Model) View() tea.View {
	background := func() tea.View {
		if m.Background == nil {
			return tea.NewView("")
		}
		return m.Background.View()
	}()

	foreground := func() tea.View {
		if m.Foreground == nil {
			return tea.NewView("")
		}
		return m.Foreground.View()
	}()

	fg := viewString(foreground)
	bg := viewString(background)

	return tea.NewView(Composite(
		fg,
		bg,
		m.XPosition, m.YPosition,
		m.XOffset, m.YOffset,
	))
}

func viewString(view tea.View) string {
	return view.Content
}
