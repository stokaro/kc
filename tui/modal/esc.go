package modal

import "time"

// DefaultEscTimeout is how long a lone Esc waits for the key after it when
// the program sets no timeout.
const DefaultEscTimeout = time.Second

// EscPolicy is what a lone Esc does in a window.
//
// While a lone Esc waits for the key after it, a second Esc closes the
// window, a digit is the function key (Esc 3 is F3, Esc 0 is F10) and a
// character is its Meta key (Esc a is M-a), as on mc's screens; the
// content gets the key it stands for. M-<digit> is the function key in
// every policy. Content that implements EscapeHandler sees each Esc first.
type EscPolicy int

const (
	// EscTwice waits for the key after a lone Esc and never closes on the
	// Esc alone: Esc Esc closes. For dialogs whose Esc must not throw
	// away what was typed.
	EscTwice EscPolicy = iota
	// EscOnce closes the window at once on a lone Esc, and the key bar
	// shows "Esc Close". Most dialogs use it.
	EscOnce
	// EscTimeout closes the window when no key follows a lone Esc within
	// the Esc timeout, as mc's viewer does, and the key bar shows the
	// "Esc-" marker meanwhile. Esc Esc closes at once.
	EscTimeout
)
