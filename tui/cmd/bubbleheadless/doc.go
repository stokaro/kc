// Command bubbleheadless runs a terminal program without a real terminal
// and drives it with commands read from standard input. Tests and
// screenshot scripts use it to press keys in a Bubble Tea program, read
// the screen as text and save it as a PNG.
//
// Usage:
//
//	bubbleheadless [-cols N] [-rows N] -- command [args...]
//
// The command runs in a pseudo-terminal of -cols by -rows cells (120 by
// 40 by default) that a terminal emulator reads. The command gets
// TERM=xterm-256color, COLUMNS and LINES, and none of the variables that
// name the outer terminal, such as TERM_PROGRAM, KITTY_WINDOW_ID or TMUX.
// The driver prints a "> " prompt and reads one command per line:
//
//	help                     list the commands
//	key TOKEN                send one key: enter, tab, backspace, delete,
//	                         esc, space, up, down, left, right, home, end,
//	                         pageup, pagedown, insert, f1 to f12, ctrl+a to
//	                         ctrl+z, a single character, 0x<code point> or
//	                         \x<byte>
//	text STRING              send STRING as if typed
//	enter                    send Enter
//	screen [plain|ansi]      print the screen, without or with its colors
//	snapshot FILE [color]    save the screen as a PNG, black on white or,
//	                         with color, in its colors with the images the
//	                         command sent; a FILE without a directory goes
//	                         into ./snapshots
//	images                   list the Kitty graphics images the command sent
//	caption [TEXT]           draw TEXT over color snapshots; none clears it
//	caption-at top|bottom    where the caption goes
//	mouse BUTTON X Y press|release|motion
//	                         send a mouse event at cell X, Y
//	resize COLS ROWS         resize the terminal; the command gets SIGWINCH
//	wait                     wait until the command exits
//	exit, quit               send SIGTERM to the command and stop
//
// The driver also stops when standard input ends. A session from a shell:
//
//	printf 'key down\nscreen\nsnapshot list.png color\nexit\n' |
//		bubbleheadless -cols 80 -rows 24 -- ./myapp
//
// The emulator understands the part of the Kitty graphics protocol that
// package kittygfx writes (direct PNG transmits, virtual placements and
// Unicode placeholders, deletes), so a color snapshot shows the images a
// terminal such as kitty would.
package main
