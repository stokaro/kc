// Package modal is the dialog layer of an mc-style screen: the dialog
// window with its frame, shadow and key bar, the stack of open dialogs,
// mc's Esc handling, and the fit of a window over the panel it belongs to.
//
// A Window frames content, a tea.Model, with the title on its top border
// and a key bar on the last row of the screen. It is drawn over the whole
// screen in gray (Stacked) or as mc's blue viewer (Fullscreen), or, after
// SetWindowed, as a window with a shadow over a background the program
// draws. Fit sizes and places a window for its content over a panel or
// the middle of the screen, and SetRefit keeps the function that does it
// again after a resize. A wheel event outside a windowed window is
// dropped, so it never reaches the panels under the dialog.
//
// Content may implement optional interfaces: Sizer gives its preferred
// size, Refitter asks for a new fit while open, FooterHints puts keys in
// the key bar (F1 to F10 give mc's ten numbered slots), FooterStatus and
// FooterCursor add a status with a cursor to it, Rules has its separator
// rules joined to the frame with tees, and EscapeHandler sees each Esc
// first. A click on a key in the bar sends that key to the window.
//
// An EscPolicy says what a lone Esc does: close at once (EscOnce), wait
// for a second Esc (EscTwice), or close when no key follows within the
// Esc timeout (EscTimeout), while the key bar shows "Esc-". While an Esc
// waits, a digit is the function key and a character its Meta key, as on
// mc's screens; M-<digit> is the function key too. Each window numbers
// its own Esc presses, and the EscTimeoutMsg of an earlier Esc, or of
// another window, leaves a newer Esc alone.
//
// A Manager holds the windows by name. Show puts one on top of the stack,
// and only the window on top gets the messages the program passes to
// Update; a window that closed itself leaves the stack before the next
// one. The Manager gives its windows the Esc timeout, and F1 in a window
// calls the help callback of SetHelp with the window's name.
//
// The program owns the screen behind the dialogs, the help pages and the
// text of its dialogs. All methods run on the UI goroutine.
package modal
