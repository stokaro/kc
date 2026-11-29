package toast

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// tickInterval is how often a shown toast checks whether its time is up.
const tickInterval = 250 * time.Millisecond

// ShowMsg shows a toast. Toast.Update takes it, and the commands of Show,
// ShowInfo and Limiter.Errorf return it.
type ShowMsg struct {
	// Text is the message, one line.
	Text string
	// TTL is how long the toast stays.
	TTL time.Duration
	// Info marks a confirmation, drawn on cyan; an error is drawn on red.
	Info bool
}

// TickMsg ends a shown toast when its time is up.
type TickMsg struct{}

// Background makes a toast show whatever covers the screen
// (app.Background), as kc shows an error behind a dialog.
func (ShowMsg) Background() {}

// Background makes the timer of a toast run behind a dialog
// (app.Background); otherwise a toast shown before the dialog opened
// never went away.
func (TickMsg) Background() {}

// Show returns a command that shows text as an error for ttl.
func Show(text string, ttl time.Duration) tea.Cmd {
	return func() tea.Msg { return ShowMsg{Text: text, TTL: ttl} }
}

// ShowInfo returns a command that shows text as a confirmation for ttl.
func ShowInfo(text string, ttl time.Duration) tea.Cmd {
	return func() tea.Msg { return ShowMsg{Text: text, TTL: ttl, Info: true} }
}

// Toast is the toast of a screen and the message log behind it. A toast
// replaces one line of the screen, which line is the program's choice,
// until its time is up; a newer toast replaces an older one. Every toast
// shown is added to the log.
//
// The zero value shows nothing and has an empty log. The methods run on
// the UI goroutine, from the program's Update and View.
type Toast struct {
	log    Log
	active bool
	text   string
	info   bool
	until  time.Time
}

// Update handles ShowMsg and TickMsg. changed reports that a toast
// appeared or went away, so the program lays out and draws its screen
// again; a new toast always counts as a change. Other messages change
// nothing.
func (t *Toast) Update(msg tea.Msg) (cmd tea.Cmd, changed bool) {
	switch msg := msg.(type) {
	case ShowMsg:
		now := time.Now()
		t.log.Add(msg.Text, msg.Info, now)
		t.active = true
		t.text = msg.Text
		t.info = msg.Info
		t.until = now.Add(msg.TTL)
		return tick(), true
	case TickMsg:
		if !t.active {
			return nil, false
		}
		if !time.Now().After(t.until) {
			return tick(), false
		}
		t.active = false
		return nil, true
	}
	return nil, false
}

func tick() tea.Cmd {
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return TickMsg{} })
}

// Visible reports whether a toast is shown.
func (t *Toast) Visible() bool {
	return t.active
}

// Text is the text of the newest toast, also after it went away.
func (t *Toast) Text() string {
	return t.text
}

// Info reports whether the newest toast is a confirmation.
func (t *Toast) Info() bool {
	return t.info
}

// Log is the message log behind the toast.
func (t *Toast) Log() *Log {
	return &t.log
}

// View draws the shown toast across a line of width cells (see Render);
// "" while no toast is shown.
func (t *Toast) View(width int) string {
	if !t.active {
		return ""
	}
	return Render(t.text, t.info, width)
}

// Render draws text across a line of width cells: bold white on red for
// an error, bold black on cyan for a confirmation (info). Text wider than
// the line is cut, and "…" ends it.
func Render(text string, info bool, width int) string {
	if lipgloss.Width(text) > width {
		if width > 1 {
			text = sliceANSIColsRaw(text, 0, width-1) + "…"
		} else {
			text = sliceANSIColsRaw(text, 0, max(0, width))
		}
	}
	style := lipgloss.NewStyle().Background(lipgloss.Color("196")).Foreground(lipgloss.White).Bold(true)
	if info {
		style = style.Background(lipgloss.Cyan).Foreground(lipgloss.Black)
	}
	return style.Width(width).Render(text)
}

// sliceANSIColsRaw returns a raw ANSI slice by visible columns, ignoring
// ANSI escape sequences for counting, without appending a reset; useful
// for composing segments. It counts a byte as a column, so text beyond
// ASCII is cut early, possibly inside a character.
func sliceANSIColsRaw(s string, start, width int) string {
	if start < 0 {
		start = 0
	}
	if width <= 0 {
		return ""
	}
	var b strings.Builder
	col := 0
	collecting := false
	for i := 0; i < len(s); {
		if i < len(s) && s[i] == 0x1b { // ESC
			// CSI ... 'm'
			j := i + 1
			if j < len(s) && s[j] == '[' {
				j++
				for j < len(s) && s[j] != 'm' {
					j++
				}
				if j < len(s) {
					j++
				}
			}
			if collecting {
				b.WriteString(s[i:j])
			}
			i = j
			continue
		}
		if col >= start && col < start+width {
			b.WriteByte(s[i])
			collecting = true
		}
		col++
		if col >= start+width {
			break
		}
		i++
	}
	return b.String()
}
