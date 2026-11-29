// Package shell is the embedded subshell of a two-panel program, as behind
// C-o in Midnight Commander: the user's $SHELL on a pseudo-terminal, drawn
// by a terminal emulator either full screen or as the one shell line under
// the panels.
//
// A Terminal owns the pty, the emulator, the shell process, the goroutine
// that waits for it and the watch of the commands the shell runs. The
// program creates it with New, starts the first shell with Init, passes it
// resizes, keys, pastes and the emulator's messages with Update, and draws
// View. Close ends it when the program quits: the emulator's read loop
// ends, the shell gets a hangup, the watch stops and the command that
// waits for the shell returns no message.
//
// Each start has a generation, and the messages of the shell's lifecycle
// carry it: a shell that ended, the end of a restart delay and a report on
// its commands. The program passes them to Lifecycle whatever covers the
// screen, and Lifecycle drops a message about an earlier shell. It returns
// an Event: an Exit when a shell ended, a Done when a command ended. The
// program words them; the terminal has no texts of its own.
//
// When the shell exits, the terminal starts a new one. A shell that exits
// at once starts again after a delay that doubles, and after five such
// exits in a row the terminal stops starting shells until StartNow. While
// no shell runs, the shell line shows Config.Status.
//
// The terminal follows the shell line: Line is the text typed since the
// last command while every key was one the terminal can follow, and
// HasInput tells whether the line holds text, so the program can leave
// the keys to the shell's line editor. Running is the command the shell
// runs, from the pty's foreground process group, and Done carries its exit
// status when the shell sends OSC 133 marks: fish 4 does, and package hook
// makes bash, zsh, sh and fish 3 do when Config.HookRoot is set.
//
// RunOnTerminal hands the terminal to another program, such as an editor,
// on a pty of its own, as script(1) does, and OutputLines reads what the
// program printed after its last full screen. InterruptGate keeps a SIGINT
// meant for a child that owns the terminal from quitting the program.
//
// The shell needs a Unix system; elsewhere no command shows as running.
package shell
