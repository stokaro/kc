# tui

`github.com/stokaro/kc/tui` is a set of building blocks for terminal
programs in the style of [Midnight Commander](https://midnight-commander.org/),
for [Bubble Tea](https://github.com/charmbracelet/bubbletea) v2: a table for
long lists, mc's dialog widgets, the F9 menu bar, the F3 viewer and the
parts they build on. They come from
[kc](https://github.com/stokaro/kc), a two-panel Kubernetes TUI, which now
imports them from this module like any other program. Nothing here depends
on kc or on Kubernetes.

## Status

tui is at v0, and its API may still change. Before v1, a change that breaks
callers raises the minor version (v0.4.x to v0.5.0), and additions and fixes
raise the patch version. [CHANGELOG.md](CHANGELOG.md) lists every version,
with the breaking changes first and what a caller has to change. v1 comes
once the API has held still for a while (see [Next](#next)).

## Install

```sh
go get github.com/stokaro/kc/tui@latest
```

tui needs Go 1.27 or later, and at least these versions of the Charm
libraries:

| Module | Version |
| --- | --- |
| `charm.land/bubbletea/v2` | v2.1.2 |
| `charm.land/lipgloss/v2` | v2.1.1 |
| `charm.land/bubbles/v2` | v2.2.2 |
| `charm.land/glamour/v2` | v2.0.1 |

The repository's CI tests tui on Linux and macOS. `shell`, `shell/hook`,
`app` (which holds the shell), `examples/files` and `cmd/bubbleheadless`
need a Unix system; the other packages also compile for Windows, but nothing
tests them there.

## Packages

| Package | What it does |
| --- | --- |
| [`table`](https://pkg.go.dev/github.com/stokaro/kc/tui/table) | A table over a long list that reads only the rows on screen, with the cursor and marks kept by row ID. |
| [`dialog`](https://pkg.go.dev/github.com/stokaro/kc/tui/dialog) | The widgets and keys of mc's dialogs: input lines, check boxes, rules and buttons in a form; the question, text input and confirmation dialogs. |
| [`modal`](https://pkg.go.dev/github.com/stokaro/kc/tui/modal) | The dialog window with its frame, shadow and key bar, the stack of open dialogs, mc's Esc handling, and the fit of a window over its panel. |
| [`menubar`](https://pkg.go.dev/github.com/stokaro/kc/tui/menubar) | The F9 pull-down menu bar, with menus described as data. |
| [`keys`](https://pkg.go.dev/github.com/stokaro/kc/tui/keys) | The function key bar, the Esc and C-x prefixes, Meta digits as function keys, key names in mc notation and a key map. |
| [`toast`](https://pkg.go.dev/github.com/stokaro/kc/tui/toast) | The toast that replaces a bottom line for a few seconds, a rate limit for error toasts, the busy marker over slow work, and the message log behind the toasts. |
| [`viewer`](https://pkg.go.dev/github.com/stokaro/kc/tui/viewer) | The F3 text viewer with syntax highlighting and search, for text in memory and for files too large for it. |
| [`help`](https://pkg.go.dev/github.com/stokaro/kc/tui/help) | The F1 help: a book of linked Markdown pages, its search, and a viewer with mc's keys and colors. |
| [`pagedfile`](https://pkg.go.dev/github.com/stokaro/kc/tui/pagedfile) | Block-wise reading of large text files, with a bounded cache and a streaming search. |
| [`overlay`](https://pkg.go.dev/github.com/stokaro/kc/tui/overlay) | One block of styled terminal text drawn over another, as a dialog over the panels. |
| [`styles`](https://pkg.go.dev/github.com/stokaro/kc/tui/styles) | The colors and lipgloss styles of the mc look, with a replaceable panel palette. |
| [`skin`](https://pkg.go.dev/github.com/stokaro/kc/tui/skin) | Panel palettes from YAML skin files, built in or the user's own, and rules that give labels such as a cluster name a color. |
| [`kittygfx`](https://pkg.go.dev/github.com/stokaro/kc/tui/kittygfx) | Images through the Unicode placeholders of the Kitty graphics protocol. |
| [`panel`](https://pkg.go.dev/github.com/stokaro/kc/tui/panel) | One panel: the row source it browses (folders of rows, rows that open folders, the ".." row), the contract of the widgets it shows, and the panel with its frame, modes and quick search. |
| [`panel/list`](https://pkg.go.dev/github.com/stokaro/kc/tui/panel/list) | The list widget that draws a folder through the table, with the cursor and marks by row ID, group marks and notices. |
| [`panel/reload`](https://pkg.go.dev/github.com/stokaro/kc/tui/panel/reload) | Loading and refreshing panel content in the background, one load at a time. |
| [`nav`](https://pkg.go.dev/github.com/stokaro/kc/tui/nav) | The stack of folders a panel has entered, a walk back to a place along row IDs, and a history of places generic over the program's location type. |
| [`shell`](https://pkg.go.dev/github.com/stokaro/kc/tui/shell) | The embedded subshell behind C-o: the user's shell on a pty, full screen or as the shell line under the panels, the commands it runs and how they ended, restarts after an exit, and handing the terminal to another program. |
| [`shell/hook`](https://pkg.go.dev/github.com/stokaro/kc/tui/shell/hook) | Startup scripts that make bash, zsh, sh and fish report the exit status of each command. |
| [`app`](https://pkg.go.dev/github.com/stokaro/kc/tui/app) | The two-panel screen: the menu bar row, two panels, the shell line and the function key bar, the focus, mc's order of key handling, the menu bar and the dialogs over the panels, and messages that reach their owner behind a dialog (`Background`). |
| [`cmd/bubbleheadless`](https://pkg.go.dev/github.com/stokaro/kc/tui/cmd/bubbleheadless) | A headless terminal that runs a program and takes keys and screenshots, for tests. |

Each library package has runnable examples on pkg.go.dev.

## Examples

| Example | What it shows |
| --- | --- |
| [`examples/files`](examples/files) | A two-panel file browser over the local file system, built only from this module: `app.Screen` with two panels of the list widget, F3 in the viewer, F7 and F8 in dialogs, the F9 menu bar and the C-o shell. A test runs it in `cmd/bubbleheadless`. |

To try it from a checkout of the repository: `cd tui && go run ./examples/files [directory]`.

## Quick start

This program builds a table over five rows, moves the cursor down and
marks a row, as the keys of a focused panel would, and prints the table
without its colors. In a Bubble Tea program, the table lives in the model,
`Update` passes it the key messages, and `View` draws `t.View()`.

```go
package main

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/table"
)

func main() {
	ctx := context.Background()
	rows := []table.Row{
		table.SimpleRow{ID: "bin", Cells: []string{"bin", "<DIR>", "Nov 28"}},
		table.SimpleRow{ID: "docs", Cells: []string{"docs", "<DIR>", "Nov 29"}},
		table.SimpleRow{ID: "go.mod", Cells: []string{"go.mod", "1.2K", "Nov 27"}},
		table.SimpleRow{ID: "main.go", Cells: []string{"main.go", "8.4K", "Nov 29"}},
		table.SimpleRow{ID: "README.md", Cells: []string{"README.md", "3.1K", "Nov 20"}},
	}
	cols := []table.Column{{Title: "Name"}, {Title: "Size"}, {Title: "Modified"}}

	t := table.NewBigTable(cols, table.NewSliceList(rows), 30, 6)
	t.BorderVertical(ctx, true)
	t.Focus(ctx)

	t.UpdateWithContext(ctx, tea.KeyPressMsg{Code: tea.KeyDown})
	t.UpdateWithContext(ctx, tea.KeyPressMsg{Code: tea.KeyInsert})

	for line := range strings.SplitSeq(ansi.Strip(t.View().Content), "\n") {
		fmt.Printf("|%s|\n", line)
	}
	id, _ := t.CurrentID(ctx)
	fmt.Println("cursor:", id)
	fmt.Println("marked:", t.SelectedIDs())
}
```

It prints:

```text
|Name           │Size │Modified|
|bin            │<DIR>│Nov 28  |
|docs           │<DIR>│Nov 29  |
|go.mod         │1.2K │Nov 27  |
|main.go        │8.4K │Nov 29  |
|README.md      │3.1K │Nov 20  |
cursor: go.mod
marked: [docs]
```

The program is the `ExampleBigTable` example of the `table` package, and a
test keeps the two the same.

## Versions

tui versions are tags of the form `tui/vX.Y.Z` in the kc repository, cut
when tui is ready and independent of kc's own releases (`vX.Y.Z`). Each has
a GitHub Release named "tui vX.Y.Z" with the changelog section as its notes.
To use a version:

```sh
go get github.com/stokaro/kc/tui@v0.1.0
```

## Next

With the two-panel screen and the example, the plan of
[ADR 0431](https://github.com/stokaro/kc/blob/main/docs/adr/0431-tui-module.md)
is done: kc's mc interface lives in this module. v1 follows once the API
has held still for a while. [kc](https://github.com/stokaro/kc) remains
the larger program that shows how the packages fit together.

## License

tui is licensed under the [Apache License 2.0](LICENSE), like the rest of
the repository. `LICENSE` and `NOTICE` in this directory are copies of the
repository's.

The `overlay` package is adapted from
[bubbletea-overlay](https://github.com/rmhubbert/bubbletea-overlay), which
is under the MIT License. Its license text is kept next to the code, in
[overlay/LICENSE-MIT](overlay/LICENSE-MIT),
and [NOTICE](NOTICE) names it.
