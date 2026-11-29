# Changelog of github.com/stokaro/kc/tui

Versions are tags of the form `tui/vX.Y.Z`, cut independently of kc's
releases. Before v1, a change that breaks callers raises the minor version
and is listed first, under "Breaking", with what a caller has to change;
additions and fixes raise the patch version. The policy and the release
steps are in the repository's `docs/RELEASING.md`.

Add a line under "Unreleased" with each change to the exported API or to
behavior a program can see. A release moves these lines under the new
version's heading.

## Unreleased

## v0.4.2 - 2026-11-29

### Fixed

- The end of a command no longer reports the tail of its own command line
  as its last output line, as `p 2` after `sleep 2`. It happened in a shell
  without OSC 133 marks when the end of the terminal's echo was read only
  after the command started.

## v0.4.1 - 2026-11-29

### Fixed

- `app.Screen` no longer hands pasted text and mouse events to the shell
  while a dialog is open. Pasted text went to the dialog and to the shell
  line, where a shell without bracketed paste ran each pasted line at once.

## v0.4.0 - 2026-11-29

Hooks that let a program with rules of its own run its screen through
`app.Screen`, as kc now does. Nothing breaks callers of v0.3.0.

### Added

- `app.Options.Terminal`: a shell the program made itself with `shell.New`,
  in place of the one `Options.Shell` makes.
- `app.Options.Layout`: the program changes the screen's arrangement, such
  as rows it adds under the panels (`Layout.Extra`) or its own rule for the
  menu bar row. The screen sizes the panels, places windows and draws
  frames by it.
- `app.Options.Frame`: the program's own frame at the panels, which the
  screen draws with `Layout.Render` and the open menu bar over it.
- `app.Options.Route`: the program's steps of the key walk, in the screen's
  order.
- `app.Options.Mouse` and `app.Options.Paste`: the program sees a mouse
  event or pasted text at the panels before the screen does.
- `app.Options.UpdatePanel`: the screen hands a message to a panel through
  the program, for panels that wrap a `panel.Panel`.
- `app.Screen.Menu`, `Prefixes`, `Split` and `Layout` return the menu bar,
  the Esc and C-x prefixes, the left panel's share of the width and the
  arrangement of the screen.
- `app.Screen.Relayout` sizes the panels again after the program's layout
  changed; `Invalidate` drops the frame `View` keeps.
- `app.Screen.SetContext` replaces the run context the screen hands to the
  panels.
- `app.Screen.SetShellFull` covers the screen with the shell, or shows the
  panels again, without starting a shell or resizing the panels.

## v0.3.0 - 2026-11-29

The rest of kc's mc interface: the function keys, the dialog stack and the
standard dialogs, the toast line, the embedded shell, the panel with its
list widget and the two-panel screen, and an example program that uses
nothing from kc. Nothing breaks callers of v0.2.0.

### Added

- `keys`, formerly part of kc: the function key bar (`Bar`, `Slot`, with
  the slot layout `Starts`, `RenderAt` and the click mapping `Bar.At`), the
  marker of a pending prefix, the Esc and C-x prefixes (`Prefixes`, with a
  numbered Esc timeout, `EscTimeoutMsg`), Meta digits and Esc digits as
  function keys (`MetaDigit`, `DigitFunctionKey`), key names in mc notation
  (`Name`, `Parse`) and a key map that derives the Esc and Meta forms of
  each binding (`Map`).
- `modal`, formerly part of kc: the dialog window (`Window`) with its frame,
  title, shadow (`Pad`, `CastShadow`) and key bar (`Hint`), drawn over the
  whole screen or as a window; the stack of open dialogs (`Manager`); the
  Esc policies `EscOnce`, `EscTwice` and `EscTimeout`, with Esc digit as
  the function key and Esc letter as the Meta key, and an `EscTimeoutMsg`
  numbered per window; F1 that calls the program's help callback with the
  dialog's name (`Manager.SetHelp`); the fit of a window over its panel
  (`Window.Fit`, `Area`, `Manager.Resize`, `Manager.RefitActive`); and the
  optional content interfaces `Sizer`, `Refitter`, `FooterHints`,
  `FooterStatus`, `FooterCursor`, `Rules` and `EscapeHandler`.
- `dialog`: the standard dialogs, formerly part of kc. `Question` is the
  red Yes/No question; `TextInput` (`TextInputConfig`, `TextInputResult`,
  `TextInputResultMsg`) is mc's input dialog with validation; `Confirm`
  (`Confirmation`) confirms a change, with its details, notes and the
  command that does the same. `Wrap` breaks a line at spaces.
- `toast`, formerly part of kc: the toast of the bottom line (`Toast`, with
  `ShowMsg`, `TickMsg`, the commands `Show` and `ShowInfo`, and `Render`),
  error toasts at a limited rate (`Limiter`), the busy marker over slow work
  (`Busy`, whose `Run` returns the work's result as a `BusyResultMsg`), and
  the message log that keeps the latest toasts (`Log`, `Entry`).
- `shell`, formerly part of kc: the embedded subshell (`Terminal`, `New`,
  `Config`). It starts the user's shell on a pty it owns with the
  environment of `Config.Env` and, with `Config.HookRoot`, the status hook
  of `shell/hook`; draws it full screen or as the shell line under the
  panels (`InlineLines`); follows the typed line (`Line`, `HasInput`) and
  the running command (`Running`); and starts a new shell when one exits,
  with a back-off after quick exits and a stop after five until
  `StartNow`. `Lifecycle` takes its messages and reports `Exit` and `Done`
  events for the program to word; `Config.Status` gives the text while no
  shell runs. `Attach` shows an emulator on pipes in place of a shell.
  Also `RunOnTerminal`, which hands the terminal to a command on a pty of
  its own, `OutputLines`, `InterruptGate` with `ForwardQuitSignals`,
  `WriteNow`, `PasteInput` and `EmulatorCursor`. The module now requires
  `github.com/go-logr/logr` and `golang.org/x/term`.
- `panel.Panel`, formerly part of kc's panel: the frame around the active
  widget (path, alert, mark, hint, position, mode label and details line),
  the cache of the last frame, one widget per `Mode` built from the factory
  the program registers (`RegisterMode`, `SetMode`, `Widget`), quick search
  (`StartQuickSearch`, `QuickSearchKey`, with the `Searcher` interface of
  the list and `SearchNote` for a match among rows the list does not show),
  and `Hooks` for what the program adds to the frame and to a mode switch.
- The widget contract in `panel`, formerly kc's `panelcontent`: `Widget`,
  `Deps`, `Size`, `Frame`, `Action`, `Selection`, the optional interfaces
  `FrameInfoProvider`, `FooterProvider`, `SelectionProvider`,
  `ItemProvider`, `SelectionListener`, `Refresher`, `Rereader`,
  `TextViewer` and `ImageOwner`, and the messages `BackgroundMsg`,
  `TerminalMsg`, `MouseMsg`, `MarkGroupRequest` and `RereadDoneMsg`.
- Row source capabilities in `panel`: `ProblemFolder` (why a folder lists
  nothing), `StaleFolder` (rows kept from before a failed read) and
  `Sorted` with `SortMark` (the sorted column).
- `panel/list`, formerly kc's list widget: `Widget` draws a folder through
  `table.BigTable` with the cursor and marks by row ID, group marks
  (`MarkGroup`), quick search, `Notice` for a folder that lists nothing and
  the stale alert, and `Hooks` for the program's Enter rows, links, row
  names, keys, folder options and wording.
- `app`, the two-panel screen, formerly part of kc's App: `Screen` holds two
  panels, the focus, the dialog stack, the F9 menu bar, the shell and the
  toast, takes the program's function key bar, menus and key map through
  `Options`, and walks each key press through mc's order (`Route`). Its
  parts also work alone, for a program that keeps the screen's state
  itself, as kc does: `Layout` and `Frame` draw the screen and size the
  panels, `FullScreen` draws the shell over the whole screen,
  `OverlayMenu` and `MenuClick` host the menu bar, and `Split` and
  `NormalizePercents` share the width between the panels.
- `app.Background` and `app.IsBackground`: a message that implements
  `Background` passes the menu bar and the dialogs to its owner. The
  messages of `toast` (`ShowMsg`, `TickMsg` and the busy messages), the Esc
  timeout of `keys`, `viewer.CopyRequestMsg`, the viewer's paged reads, the
  shell's lifecycle and `panel.RereadDoneMsg` implement it;
  `panel.BackgroundMsg` counts as background too.
- `examples/files`, a two-panel file browser over the local file system,
  built only from tui packages, with a test that runs it in
  `cmd/bubbleheadless`.

## v0.2.0 - 2026-11-29

The seams of the packages that were almost generic: skins, the help viewer,
the row source and navigation. Nothing breaks callers of v0.1.0.

### Added

- `skin`, formerly part of kc: skin files that set the panel palette
  (`Parse`, `File`, `ParseColor`), the built-in skins `mc` and `dark`
  (`Builtins`), and `Load`, which takes a skin from the program's skin
  directory before a built-in one. Skins are decoded with
  `go.yaml.in/yaml/v3`: unknown keys are refused, keys are lower case, and
  every unknown key is reported with its line.
- `skin.Rules`: label color rules, a glob or a regular expression to a
  color, with the first match winning. kc colors a panel frame by the
  kubeconfig context name with them.
- `help`, the F1 help viewer, formerly in kc: a `Book` of Markdown pages read
  from an `fs.FS`, with `Search`, `SearchPage` and `Check`, and a `Viewer`
  that shows it with mc's keys (Tab, Enter, F1, F2, F3, F7 to search, F10)
  and link colors. The module now requires `charm.land/glamour/v2`.
- `panel`, the row source that kc's folders implement, formerly in kc:
  `Item`, `Folder`, `Enterable`, `Back` with `BackID`, `ExplicitFinder`,
  `FolderRereader` (kc's `Rereader`, renamed to keep it apart from the
  widget's reread), `DirtyObservable` and `Viewable`.
- `viewer.File`, a file for F3 whole or as a paged source, formerly kc's
  `FileView`.
- `nav`, formerly kc's navigation: `Navigator` over `panel.Folder`, with
  checkpoints, `GoTo` along row IDs with `ItemNotFoundError`, and
  `History[L]`, generic over a location type with an `Equal` method.

## v0.1.0 - 2026-11-29

The first version: the packages of kc that were already free of kc and
Kubernetes.

### Added

- The module, its package comment and a test that keeps kc, Kubernetes and
  controller-runtime out of its dependencies.
- The packages that kc used from `internal/` and that were already free of kc
  and Kubernetes, with their API unchanged: `table` (the windowed big table and
  its demo), `overlay`, `pagedfile`, `styles`, `dialog`, `menubar`, `viewer`,
  `kittygfx` and `panel/reload`.
- `shell/hook`, the OSC 133 status hook for bash, zsh, sh and fish, formerly
  kc's `shellhook`. `DefaultRoot` is gone: the program passes the directory
  for the startup files to `Prepare`.
- `cmd/bubbleheadless`, the headless terminal driver for tests and
  screenshots.
- A package comment for every package and runnable examples for each library
  package, checked by `go test`.
- `README.md`, and copies of the repository's `LICENSE` and `NOTICE`, so that
  the module zip carries the license and pkg.go.dev shows the documentation.
- `overlay/LICENSE-MIT`: the MIT license of bubbletea-overlay,
  which `overlay` is adapted from, next to the code and named in `NOTICE`.
