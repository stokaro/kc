package list

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/panel"
	"github.com/stokaro/kc/tui/table"
)

// Hooks are what the program adds to the list. Every hook runs on the UI
// goroutine, while the list handles a message or draws, and must not
// block. A nil hook leaves the list's own behavior.
type Hooks struct {
	// Enter takes Enter on a row before the list opens it: ok reports
	// that the hook handled the row, with the command to run. kc confirms
	// its rows that change the cluster and opens its links and shells
	// here. The ".." row never reaches it.
	Enter func(row table.Row) (cmd tea.Cmd, ok bool)
	// Link reports rows that stand for an entry listed elsewhere, as a
	// symlink does in mc: they carry their own marker, so the list does
	// not draw them as files.
	Link func(row table.Row) bool
	// Name is the name Select group matches for a row; ok false takes the
	// first cell without its leading "/".
	Name func(row table.Row) (name string, ok bool)
	// Key handles a key the list does not use itself, such as kc's C-w
	// that switches to the wide columns.
	Key func(ctx context.Context, key tea.KeyMsg) (cmd tea.Cmd, ok bool)
	// Configure applies the program's view options to a folder before the
	// list shows it, and again on Reconfigure. kc sets the object order,
	// the columns and the namespace grouping of its folders here.
	Configure func(f panel.Folder)
	// Notice is what the list says about the problem of a
	// panel.ProblemFolder. Without it the list says the error's text.
	Notice func(err error) Notice
	// StaleAlert is the frame alert of a panel.StaleFolder whose rows are
	// left from before since, the whole text first, then shorter forms.
	// Without it the alert is "stale since 15:04:05", then "stale".
	StaleAlert func(since time.Time, err error) []string
}

// noticeFor is the notice for err by the program's hook.
func (w *Widget) noticeFor(err error) Notice {
	if err == nil {
		return Notice{}
	}
	if w.hooks.Notice != nil {
		return w.hooks.Notice(err)
	}
	return Notice{Problem: err.Error()}
}

// staleAlert is the frame alert for rows left from before since, by the
// program's hook.
func (w *Widget) staleAlert(since time.Time, err error) []string {
	if w.hooks.StaleAlert != nil {
		return w.hooks.StaleAlert(since, err)
	}
	at := "stale since " + since.Local().Format(time.TimeOnly)
	return []string{at, "stale"}
}

// rowName is the name Select group matches for row, or false for the
// default.
func (w *Widget) rowName(row table.Row) (string, bool) {
	if w.hooks.Name == nil {
		return "", false
	}
	return w.hooks.Name(row)
}
