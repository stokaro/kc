// Package tui is the root of the module github.com/stokaro/kc/tui: the
// parts of a two-panel terminal program in the style of Midnight Commander,
// built on Bubble Tea v2.
//
// kc's panels, function key bar, menu bar, dialogs, viewer, embedded
// shell and the screen that holds them moved into this module one package
// at a time: the table, the panel and its list widget, the dialog widgets
// and the dialog stack, the menu bar, the function key bar, the toast
// line, the viewer, the embedded shell, the two-panel screen and the parts
// they build on. The module imports nothing from kc,
// Kubernetes or controller-runtime, and a test in this package fails when
// it does.
//
// The packages so far:
//
//   - table: a table over a long list that reads only the rows on screen.
//   - dialog: the widgets and the key handling of mc's dialogs, and the
//     question, text input and confirmation dialogs.
//   - modal: the dialog window, the stack of open dialogs and mc's Esc
//     handling.
//   - menubar: the F9 pull-down menu bar.
//   - keys: the function key bar, the Esc and C-x prefixes, key names in
//     mc notation and a key map.
//   - toast: the bottom line toast, the busy marker and the message log.
//   - viewer: the F3 text viewer, for text in memory and for paged files.
//   - help: the F1 help, a book of linked Markdown pages with search.
//   - pagedfile: block-wise reading of files too large for memory.
//   - overlay: one block of terminal text drawn over another.
//   - styles: the colors and styles of the mc look.
//   - skin: panel palettes from YAML skin files, and label color rules.
//   - kittygfx: images through the Unicode placeholders of the Kitty
//     graphics protocol.
//   - panel: one panel: the row source a program implements, the widget
//     contract, and the panel's frame, modes and quick search.
//   - panel/list: the list widget that draws a folder through the table.
//   - panel/reload: loading and refreshing panel content in the background.
//   - nav: the stack of folders a panel has entered, a walk along row IDs,
//     and a history of places.
//   - shell: the embedded subshell behind C-o, with the shell line, the
//     status of its commands and its restarts, and handing the terminal
//     to another program.
//   - shell/hook: the startup scripts that make a shell report the exit
//     status of each command.
//   - app: the two-panel screen, with the focus, mc's order of key
//     handling, the menu bar and the dialogs over the panels, and the
//     messages that reach their owner behind a dialog.
//   - cmd/bubbleheadless: a headless terminal driver for tests and
//     screenshots.
//   - examples/files: a two-panel file browser built only from these
//     packages.
//
// Versions are tags of the form tui/vX.Y.Z, and the changelog is
// CHANGELOG.md next to this file. Before v1, a minor version may change
// the API incompatibly.
package tui
