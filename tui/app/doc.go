// Package app is the two-panel screen of an mc-style program: the menu
// bar row, two panels side by side, the shell line and the function key
// bar, with the F9 menu bar, the stack of dialogs and the full-screen
// shell over them.
//
// A Screen holds the two panels (package panel), the focus, the dialog
// stack (package modal), the menu bar (package menubar), the embedded
// shell (package shell) and the toast (package toast). The program builds
// its panels, gives the screen its function key bar, its menus and its key
// map (package keys) through Options, handles its own messages in its
// Update and hands every other message to Screen.Update. View draws the
// screen.
//
// A key press travels in mc's order, which Route spells out: the top
// dialog, the full-screen shell, the open menu bar, a widget that holds
// the keys, quick search, the second key of C-x, typed text on the shell
// line, the program's keys, the active panel, and last the shell line,
// where a key nobody took starts typing.
//
// A message that implements Background reaches its owner whatever covers
// the screen: the timers of the toast and the Esc prefix, the shell's
// lifecycle, the results of a panel widget's background work and the
// answers of dialogs. The screen routes it past the menu bar and the
// dialogs, and a program that routes messages itself asks IsBackground.
//
// A program with rules of its own keeps them through Options: the rows it
// adds under the panels (Layout), its own frame (Frame), its steps of the
// key walk (Route), its handling of the mouse and of pasted text, and
// panels that wrap a panel.Panel (UpdatePanel).
//
// The parts work alone too, for a program that keeps the state of the
// screen itself: Layout draws a frame of the screen and gives the panels
// their size, FullScreen draws the shell over the whole screen,
// OverlayMenu draws the open menu bar, MenuClick reads a click on the menu
// bar row, Split shares the width between the panels, and Route walks a
// key press through the program's own steps.
package app
