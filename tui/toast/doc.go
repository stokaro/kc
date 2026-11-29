// Package toast holds the messages of an mc-style screen's bottom lines:
// the toast, the busy marker and the message log behind them.
//
// A toast is a message that replaces one line of the screen, such as the
// function key bar, for a few seconds: bold white on red for an error,
// black on cyan for a confirmation. Show and ShowInfo return the commands
// that show one, and Toast keeps the toast that is shown and takes it away
// when its time is up. Render draws a toast line, cut with "…" when the
// text is wider than the screen. A Limiter shows error toasts at a
// limited rate, so a failure that repeats every second does not flood the
// line.
//
// Every toast goes into a Log, which keeps the latest messages with the
// time they were shown, so a message that went away, or that the line
// cut, can be read again whole.
//
// Busy is the busy marker: a small turning sign over the middle of the
// screen while slow work runs. Busy.Run runs the work in a command and
// shows the marker only when the work takes longer than a delay; the
// work's result comes back to the program as a BusyResultMsg, whatever
// dialog opened meanwhile. Its messages name the Busy and the work that
// sent them, so the end of earlier work leaves the marker of newer work
// alone.
//
// The program decides which line a toast replaces, what its messages say,
// and how it shows the log. The methods run on the UI goroutine.
package toast
