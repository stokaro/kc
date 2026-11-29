// Package keys holds the key handling of mc's screens that a program
// shares between its panels, viewers and dialogs: the function key bar,
// the Esc and C-x prefixes, Meta digits as function keys, key names in
// mc notation, and a key map that binds those names.
//
// A Bar draws a row of key slots, such as mc's " 1Help  2Menu ... 10Quit"
// under the panels, spread over the width of the screen, and maps a
// mouse click back to the slot drawn under it. While a prefix waits for
// its key, the bar starts with its marker, " Esc- " or " C-x- ", as Emacs
// echoes a prefix.
//
// Prefixes holds the prefix that waits. After Esc, the next key counts as
// its Meta form and a digit as the function key, 1 to 9 for F1 to F9 and
// 0 for F10: terminals whose Alt or Option key sends no Meta, and
// keyboards without function keys, reach every key this way. The Esc
// prefix ends with the next key or when the Esc timeout passes; each Esc
// has a number, so the timeout of an earlier Esc leaves a newer one
// alone. After C-x, the next key completes a two-key sequence such as
// "C-x d". MetaDigit and DigitFunctionKey read M-3 and Esc 3 as F3.
//
// Name gives a key press its name in mc notation ("M-x", "C-x", "F11"),
// and Parse checks and normalizes such a name. A Map binds names to what
// they run and derives the Esc and Meta forms of each binding.
//
// The labels in the bar, which keys a program binds and what they do stay
// with the program.
package keys
