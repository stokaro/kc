package toast

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// busyInterval is the time between two frames of the busy marker.
const busyInterval = 100 * time.Millisecond

// busyFrames are the frames of the marker, two by two cells each.
var busyFrames = []string{
	"\\/\n/\\",
	"||\n||",
	"/\\\n\\/",
	"--\n--",
}

// Busy is the busy marker: a small animation that the program draws over
// the middle of its screen while work runs longer than a delay. It
// follows the newest work: work started later takes the marker over, and
// the end of earlier work leaves it alone.
//
// Its messages carry the Busy that sent them, so a Busy must not be
// copied once it is in use; keep it in a model that is used by pointer.
// The zero value shows nothing. The methods run on the UI goroutine, from
// the program's Update and View.
type Busy struct {
	token  uint64
	label  string
	frame  int
	active bool
}

// BusyShowMsg shows the marker when the work that armed it still runs
// after its delay.
type BusyShowMsg struct {
	owner *Busy
	token uint64
}

// BusyTickMsg turns the marker to its next frame while it is shown.
type BusyTickMsg struct {
	owner *Busy
}

// BusyDoneMsg reports that the work of Run finished. Busy.Update hides
// the marker and passes Msg on as a BusyResultMsg.
type BusyDoneMsg struct {
	owner *Busy
	token uint64
	// Msg is what the work returned.
	Msg tea.Msg
}

// BusyResultMsg carries what the work of Run returned back to the
// program's Update, one message after BusyDoneMsg. It names no dialog or
// panel, so the program handles Msg as its own result whatever covers the
// screen; a dialog that was opened meanwhile did not ask for it.
type BusyResultMsg struct {
	Msg tea.Msg
}

// Background makes the busy messages reach the program whatever covers
// the screen (app.Background): a dialog that opened over the work did not
// ask for them, and a swallowed tick or result stopped the marker for
// good.
func (BusyShowMsg) Background() {}

// Background: see BusyShowMsg.Background.
func (BusyTickMsg) Background() {}

// Background: see BusyShowMsg.Background.
func (BusyDoneMsg) Background() {}

// Background: see BusyShowMsg.Background.
func (BusyResultMsg) Background() {}

// Run returns a command that runs work in the background and shows the
// marker when work takes longer than delay. When work returns, the
// marker goes away and its message comes back as a BusyResultMsg. label
// names the work for the program (Label); the marker does not draw it.
func (b *Busy) Run(label string, delay time.Duration, work func() tea.Msg) tea.Cmd {
	b.token++
	b.label = label
	show := BusyShowMsg{owner: b, token: b.token}
	token := b.token
	return tea.Batch(
		tea.Tick(delay, func(time.Time) tea.Msg { return show }),
		func() tea.Msg { return BusyDoneMsg{owner: b, token: token, Msg: work()} },
	)
}

// Update handles the messages of this marker. changed reports that the
// marker appeared, moved to its next frame or went away, so the program
// draws its screen again. Messages of another Busy, of earlier work and
// of any other type change nothing.
func (b *Busy) Update(msg tea.Msg) (cmd tea.Cmd, changed bool) {
	switch msg := msg.(type) {
	case BusyShowMsg:
		if msg.owner != b || msg.token != b.token {
			return nil, false
		}
		b.active = true
		b.frame = 0
		return b.tick(), true
	case BusyTickMsg:
		if msg.owner != b || !b.active {
			return nil, false
		}
		b.frame = (b.frame + 1) % 10
		return b.tick(), true
	case BusyDoneMsg:
		if msg.owner != b {
			return nil, false
		}
		if msg.token == b.token {
			b.active = false
			b.token++
			changed = true
		}
		// The result goes back to the program's Update, past whatever
		// dialog opened while the work ran.
		if msg.Msg == nil {
			return nil, changed
		}
		result := BusyResultMsg{Msg: msg.Msg}
		return func() tea.Msg { return result }, changed
	}
	return nil, false
}

func (b *Busy) tick() tea.Cmd {
	return tea.Tick(busyInterval, func(time.Time) tea.Msg { return BusyTickMsg{owner: b} })
}

// Active reports whether the marker is shown.
func (b *Busy) Active() bool {
	return b.active
}

// Label is the label of the newest work given to Run.
func (b *Busy) Label() string {
	return b.label
}

// View draws the marker, bold white on gray with a space on each side,
// two lines high; "" while it is hidden. The program draws it over the
// middle of its screen.
func (b *Busy) View() string {
	if !b.active {
		return ""
	}
	f := busyFrames[b.frame%len(busyFrames)]
	st := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.White).Background(lipgloss.Color("238")).Padding(0, 1)
	return st.Render(f)
}
