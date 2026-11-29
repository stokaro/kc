# 0431. The mc-style UI framework moves into the module github.com/stokaro/kc/tui

- Status: Proposed
- Date: 2026-11-29
- Issue: #431
- Related: [0048](0048-menu-bar.md) (menu bar package), [0119](0119-release-pipeline.md) (release pipeline), [0120](0120-module-path.md) (module path), [0243](0243-remove-bubblelayout.md) (no vendored layout code), [0201](0201-mc-copy-dialog.md) (dialog widgets), [0047](0047-describe-manifest-background-refresh.md) (background loader), [0362](0362-independent-panel-contexts.md) (panel connections), [0391](0391-table-owns-the-list-cursor.md) (the table owns the cursor), [0375](0375-quit-shell-exit-attach.md), [0376](0376-keys-reach-the-shell.md) and [0383](0383-shell-integration-hook.md) (embedded shell), [0381](0381-keys-for-default-terminals.md) and [0387](0387-function-keys-match-the-bar.md) (Esc prefix, function keys), [0237](0237-context-help.md) (help), [0380](0380-message-log.md) (message log), [0136](0136-sigint-during-kubectl-sessions.md) (SIGINT while a child owns the terminal), [0118](0118-lint-setup.md) and [0128](0128-lint-baseline-removed.md) (lint)

## Context

kc's Midnight Commander interaction (two panels, the function key bar,
the F9 menu bar, dialogs with a shadow, the F3 viewer, quick search,
marks, the Esc prefix and the embedded shell behind `C-o`) has nothing
to do with Kubernetes, but most of it lives in `internal/ui` next to
the Kubernetes features. Issue #431 asks for a separate Go module with
a public API that kc uses like any other program would.

The user decided:

- The module is nested in this repository, with its own `go.mod` under
  `tui/`, and its path is `github.com/stokaro/kc/tui`.
- It has its own life cycle: versions are tags `tui/vX.Y.Z`, cut when
  the module is ready and not tied to kc releases, with their own
  semver and release notes. kc depends on a tagged tui version as it
  would on an outside module.
- A separate repository stays possible later but is not the plan.

This record settles what the issue left open: the boundary, the
package layout, the core contracts, how kc depends on tui during
development and at release, and the migration order.

### What the code shows

The facts below come from `go list -deps`, the imports and the key
types on main at c3bb513b.

- `internal/ui` is one package of about 41,500 lines in 146 files,
  tests excluded. It imports 48 kc packages and 22 Kubernetes and
  controller-runtime packages. Its `App` struct holds both the
  framework state (panels, focus, modal manager, menu bar, the Esc and
  `C-x` prefixes, toast, busy marker, message log, function bar, cached
  frame) and kc's state (cluster pool, panel connections, kubeconfig
  manager, access cache, port forwards and more).
- These packages depend, in `go list -deps`, on no Kubernetes package
  and on no kc package outside this group: `internal/table`,
  `internal/overlay`, `internal/pagedfile`, `internal/shellhook`, `internal/ui/dialog`,
  `internal/ui/menubar`, `internal/ui/viewer`, `internal/ui/kittygfx`,
  `internal/ui/styles` and `internal/ui/panelcontent/reload`, about
  9,100 lines together. `cmd/bubbleheadless`, the headless terminal
  driver (1,900 lines), imports only `internal/ui/kittygfx` from kc.
  `internal/ui/chart`, `internal/logview` and `internal/atomicfile` are
  independent too, but are not part of the mc interaction.
- Packages that are generic in purpose but carry kc imports:
  - `internal/ui/skin` reads `appconfig.ContextColorConfig` and decodes
    YAML with `sigs.k8s.io/yaml`.
  - `internal/help` embeds kc's topics, and its Keys page reads
    `appconfig.BuiltinHotkeys`.
  - `internal/navigation` walks `models.Folder`, `models.Item`,
    `models.Enterable` and `models.ExplicitFinder`; its `Location`
    holds a kubeconfig context and a namespace.
  - `internal/ui/panelcontent`, the widget contract, puts `models.Item`
    into `Selection`, `*appconfig.Config` and a kubectl describe
    function into `WidgetDeps`, and names `create-namespace` among its
    actions.
  - `internal/ui/panelcontent/list` uses about twenty `models` types
    and helpers, `kubeerr` for its notices and
    `cluster.ErrDiscoveryPending`.
- kc types inside the key framework types:
  - `Panel` holds `*appconfig.Config` and `*appconfig.CommandConfig`,
    `models.Item` and `models.Folder`, a `schema.GroupVersionResource`
    for commands, `types.UID` for listed objects,
    `kccluster.ResourceInfo` for the type catalog and
    `skin.ContextColors`, and registers kc's Describe and Manifest
    widgets in `NewPanel`. `Panel.Update` makes its own
    `context.Background()` with a timeout.
  - `ModalManager` takes `*appconfig.Config` only for the Esc timeout,
    and `Modal` names its F1 page as `help.ID`. An Esc timeout is
    matched through a package-level counter (`modalEscSeq`).
  - The function bar draws kc's labels from `PanelCapabilities` and
    `PanelViewMode`; the Esc prefix lives in `App`; the Option-key hint
    reads `appconfig.BuiltinHotkey`.
  - The confirmation dialog takes `models.Confirmation`; the paged
    viewer takes `models.FileView`, which is plain data over
    `pagedfile.Source`.
  - Besides the Charm libraries and `golang.org/x`, the shell
    (`terminal.go`, `shell_*.go`, `pty_run_*.go`) depends only on
    bubbleterm, creack/pty, logr and `shellhook`, whose `DefaultRoot`
    is `~/.kc/shell`.
- kc's `passesModal` (`app_update.go`) lists about thirty message types
  that must pass an open dialog. Each new background result has to be
  added there by hand.
- Nothing keeps generic code free of kc imports.

### What the Go tooling does

Checked with Go 1.27.4 on a scratch workspace (a root module and a
nested module under `tui/`), with the pinned golangci-lint, and in the
Go documentation:

1. `go install pkg@version` ignores the go.mod in the current directory
   and refuses a module whose go.mod has `replace` or `exclude`
   directives (`go help install`).
2. In workspace mode, `./...` at the root stops at `tui/go.mod`:
   `go list`, `go test`, `go vet` and `golangci-lint run ./...` miss
   the nested module. `./... ./tui/...` covers both. With `GOWORK=off`,
   `./tui/...` from the root is an error.
3. `go mod tidy` ignores `go.work` and resolves every requirement
   through the proxy. `go mod download`, which every CI job runs, also
   fetches the version of a workspace module that a go.mod requires,
   so a requirement on a tui version that does not exist fails CI.
   Without any requirement line, the workspace build works.
4. Tools in the root go.mod `tool` block run with `go tool` from the
   `tui/` directory in workspace mode.
5. Go's `internal` rule goes by import path, and
   `github.com/stokaro/kc/tui/...` lies under `github.com/stokaro/kc/`.
   In workspace mode a tui package that imports a kc `internal` package
   compiles.
6. Tags of a module in a subdirectory carry the directory as prefix:
   `tui/v0.1.0`.
7. The Go modules reference advises against committing `go.work`: CI
   would test dependency versions no consumer gets. It allows one where
   the modules are developed only with each other, if each module is
   tested and released on its own.
8. When a package path already exists in tagged versions of the outer
   module, the Go wiki's fix for carving it out makes the new inner
   module require the outer one, or both provide the package and
   imports become ambiguous.
9. GitHub's tag filter `v*` does not match `tui/v0.1.0`. GoReleaser OSS
   finds the current and previous tags with git; ignoring a tag prefix
   is a Pro feature, but it honors `GORELEASER_CURRENT_TAG` and
   `GORELEASER_PREVIOUS_TAG`.

## Decision

### 1. The boundary

tui holds what any mc-style two-panel program needs. kc keeps
everything about Kubernetes, its configuration file, its home
directory (`~/.kc`), its help texts and the content of its menus,
dialogs and modes.

tui imports nothing from `github.com/stokaro/kc` outside
`github.com/stokaro/kc/tui`, and nothing from `k8s.io` or
`sigs.k8s.io` (controller-runtime included), directly or through a
dependency. kc passes configuration in through tui's own types and
callbacks; tui never reads `pkg/appconfig`. Go's `internal` rule does
not enforce this (fact 5), so a test does (step 1 of the migration).

Current packages:

| Package | Decision |
| --- | --- |
| `internal/table` | Moves to `tui/table` as it is. `demo` stops reading kc's config. |
| `internal/overlay` | Moves to `tui/overlay`. |
| `internal/pagedfile` | Moves to `tui/pagedfile`. |
| `internal/ui/styles` | Moves to `tui/styles`. |
| `internal/ui/dialog` | Moves to `tui/dialog` and takes the standard dialogs below. |
| `internal/ui/menubar` | Moves to `tui/menubar`; 0048 already made it application-free. |
| `internal/ui/viewer` | Moves to `tui/viewer` and takes the viewer wrappers below. |
| `internal/ui/kittygfx` | Moves to `tui/kittygfx`: dialog shadows blank image placeholders and panels release images. |
| `internal/ui/panelcontent/reload` | Moves to `tui/panel/reload`. |
| `internal/shellhook` | Moves to `tui/shell/hook`. `DefaultRoot` stays in kc, which passes the root. |
| `cmd/bubbleheadless` | Moves to `tui/cmd/bubbleheadless`: the example's headless test needs it without kc. |
| `internal/ui/skin` | Split. |
| `internal/help` | Split. |
| `internal/navigation` | Split. |
| `internal/ui/panelcontent` | Split. |
| `internal/ui/panelcontent/list` | Split. |
| `internal/ui` | Split by area, table below. |
| `internal/ui/chart`, `internal/logview`, `internal/atomicfile` | Stay. Independent, but not mc interaction; each public package is an API to keep. They can move when another program needs them. |
| `internal/ui/dashboard`, `panelcontent/{describe,manifest,logs,info}`, `models`, `cluster` and the rest | Stay. |

Where a package is split, the seam goes here:

- **skin.** `tui/skin` gets the skin file, the palette it resolves,
  `ParseColor`, the built-in skins and `Load(name, dir)`. It decodes
  YAML with `go.yaml.in/yaml/v3`, unknown keys refused as today,
  because `sigs.k8s.io/yaml` is outside the boundary. The per-context
  frame colors become generic label rules (`skin.Rules`, match or regex
  to a color, `For(label)`); kc converts `appconfig.ContextColorConfig`
  into them and keeps `DefaultDir` (`~/.kc/skins`).
- **help.** `tui/help` gets the mechanism: a `Book` built from an
  `fs.FS` of Markdown pages (titles, links, search, the search page)
  and the help viewer from `internal/ui/help_viewer.go`. kc keeps
  `topics/*.md`, the generated Keys page and `help_context.go`, which
  maps kc's dialogs, modes and folders to pages.
- **navigation.** `Navigator` and `GoTo` move to `tui/nav` over tui's
  row source; `History` becomes generic over the location type. kc
  keeps `Location` (context, namespace, steps).
- **row source.** `Item`, `Folder`, `Enterable`, `Back`,
  `ExplicitFinder`, `Rereader`, `DirtyObservable` and `Viewable` move
  to `tui/panel`; `FileView` becomes `viewer.File`. `internal/models`
  keeps the old names as type aliases, so its 31,600 lines of folders
  do not change in the same pull request.
- **widget contract.** `Widget`, `Frame`, `Size`, `FrameInfo`, the
  provider interfaces, `BackgroundMsg`, `TerminalMsg`, `ImageOwner`,
  `Refresher`, `Rereader`, `RereadDoneMsg` and `MouseMsg` move to
  `tui/panel`. `WidgetDeps.Describe` and `WidgetDeps.Config` are kc's:
  kc's widgets get them through their own constructors.
  `Selection.Item` becomes `panel.Item`; `Selection.Source` stays an
  opaque string the program sets (kc puts the connection there). The
  action type stays a string; kc keeps its constants.
- **list widget.** It moves to `tui/panel/list`. Enter on a row that is
  a kc request (`ConfirmedAction`, `ObjectLink`, `ExecLauncher`) goes
  through an enter hook the program sets. kc builds the text of
  `kubeerr` notices. Namespace grouping and object order stay kc folder
  capabilities behind a generic options interface. A folder reports
  "discovery pending" as a loading state instead of a kc error value.

`internal/ui` by area:

| Area | Files | Decision and seam |
| --- | --- | --- |
| Modal stack | `modal.go`, `modal_size.go`, `dialog_shadow.go`, `esc_timeout.go`, `updated_model.go` | Move to `tui/modal`, with the window fit from `App.fitModalWindow`. The manager takes the Esc timeout as a value, F1 calls a callback with the dialog's name, and the Esc sequence is counted per manager. |
| Standard dialogs | `question_modal.go`, `text_input_modal.go`, `confirm_modal.go` | The content moves to `tui/dialog`; the confirmation takes tui's own data (title, details, notes, command, action, danger). `showConfirm`, `pendingConfirmation` and the cluster actions stay. |
| Keys | `function_bar.go`, `key_prefix.go`, `mouse_wheel.go` | Split. Slot layout, rendering and click mapping, the prefix marker, the Esc prefix with its sequence number, `M-<digit>` and digit to F-key go to `tui/keys`. kc keeps its slot labels and capability rules (`panelFunctionKeys`) and the Option-key hint. |
| Panel frame | `panel.go`, `panel_events.go`, `panel_modes.go`, `quick_search.go`, `group_mark.go`, `panel_width.go` | Split. The frame, title, borders, render cache, mode registry, quick search and group marks go to `tui/panel`; width, swap and hide to `tui/app`. The scope labels in the bottom border become text, color and click callback set by the program. kc keeps its modes (Describe, Manifest, Logs, Info, Command), `StartCommand`, quick search's hidden type match, the context tint rule and the panel connections (`panel_conn.go`, `panel_origin.go`, `panel_scope.go`). |
| Messages | `busy.go`, `message_log.go`, `logger.go` | Move to `tui/toast`. |
| Shell | `terminal.go`, `shell_line.go`, `shell_job.go`, `shell_restart.go`, `shell_fg_*.go`, `pty_run_*.go`, `interrupt_gate.go` | Move to `tui/shell`. The environment comes from a callback (kc gives the active panel's `KUBECONFIG` from `execctx`), the hook root from kc, the logger from the context. `quit_confirm.go`, `container_exec.go` and `node_shell.go` stay. |
| Help | `help_viewer.go`, `help_context.go` | The viewer moves to `tui/help`; the page mapping stays. |
| Menu bar host | `menu_bar.go` | Split. Opening, keys, mouse, the idle bar row and the overlay go to `tui/app`; the menus' entries stay. |
| Viewer glue | `viewer_modal.go`, `viewer_paged.go`, `viewer_command_bar.go` | Move to `tui/viewer`. |
| Screen | `app.go`, `app_update.go`, `app_view.go`, `app_input.go` | Split. Layout, focus, the key routing order, background routing, the cached frame, the backdrop of windowed dialogs and the panel swap move to `tui/app`; the rest of `App` stays. |

Every other file in `internal/ui` stays in kc.

### 2. Package layout under tui/

- `tui` (module root): the package comment with an overview of the
  module and the import boundary test.
- `tui/app`: the two-panel screen. It lays out the menu bar row, the
  panels, the shell line and the function key bar, owns focus and the
  key routing order, hosts the menu bar and the modal stack, and routes
  background messages.
- `tui/panel`: a panel's frame, the row source and widget contracts,
  the mode registry, cursor and marks by row ID, quick search and group
  marks.
- `tui/panel/list`: the list widget that draws a folder through the
  table.
- `tui/panel/reload`: the loader that keeps one load in flight per
  widget and drops results for a target no longer shown.
- `tui/nav`: the folder stack (`Navigator`), `GoTo` along row IDs and a
  generic history.
- `tui/table`: the windowed big table with the cursor and marks by row
  ID.
- `tui/modal`: the dialog window, the stack of open dialogs, Esc
  handling, window fit, frame rules, footer hints and the shadow.
- `tui/dialog`: mc's dialog skin and form widgets, and the standard
  dialogs (question, text input, confirmation).
- `tui/menubar`: the F9 pull-down menu bar as data and a state machine.
- `tui/keys`: the function key bar, the Esc and `C-x` prefixes, Meta
  digits as F-keys, key names in mc notation and the key map.
- `tui/viewer`: the F3 viewer, whole or paged, with search, themes and
  its command bar.
- `tui/pagedfile`: block reads of large files for the paged viewer.
- `tui/overlay`: compositing a window over a rendered screen.
- `tui/styles`: the panel palette and the shared styles.
- `tui/skin`: skin files, color parsing and label color rules.
- `tui/kittygfx`: kitty graphics placeholders and their release.
- `tui/toast`: the bottom line toast, the busy marker and the message
  log behind them.
- `tui/shell`: the embedded subshell: terminal emulator, shell line,
  command status, restart rules, and handing the terminal to an
  external program.
- `tui/shell/hook`: the OSC 133 status hook for bash, zsh, sh and
  fish.
- `tui/help`: a help book of Markdown pages, its search and the help
  viewer.
- `tui/cmd/bubbleheadless`: the headless terminal driver for tests and
  screenshots.
- `tui/examples/files`: the example program, a two-panel browser of the
  local file system.
- `tui/internal/...`: helpers that are not API (ANSI slicing, cached
  views).

### 3. Core contracts

The sketches are short and not final; names settle in the pull request
that moves each area.

**Row source and cursor.**

```go
package panel

// Item is one row: a stable ID, ASCII cells and a style per cell
// (table.Row), plus details and the path it was reached by.
type Item interface {
	table.Row
	Details() string
	Path() []string
}

// Folder is a windowed row source. The panel calls it on the UI
// goroutine; it answers from memory and never blocks on I/O.
type Folder interface {
	table.List // Lines, Above, Below, Len, Find, all with a context
	Columns() []table.Column
	Path() []string
	ItemByID(ctx context.Context, id string) (Item, bool)
}

// Enterable rows open a child folder on Enter.
type Enterable interface {
	Item
	Enter() (Folder, error)
}

// DirtyObservable folders report changed rows. The callback may run on
// any goroutine; the screen turns it into a message.
type DirtyObservable interface {
	RegisterDirtyListener(func()) (cancel func())
}

// Selection is the row under the cursor. Origin tells apart rows with
// the same ID from two sources; kc sets the connection.
type Selection struct {
	ID     string
	Item   Item
	Origin string
}

func (p *Panel) SetFolder(ctx context.Context, f Folder, hasBack bool)
func (p *Panel) Selection(ctx context.Context) Selection
func (p *Panel) SelectByID(ctx context.Context, id string) bool
func (p *Panel) Marked() (rows []Item, gen uint64)
func (p *Panel) Unmark(ctx context.Context, gen uint64, ids []string)

// Modes: list is built in, the program registers the others. Deps is
// today's WidgetDeps without kc's fields.
type Mode int

func (p *Panel) RegisterMode(m Mode, label string, f func(Deps) Widget)
```

The table owns the cursor (0391). Cursor and marks follow the row ID
through refresh, sorting and filtering; an action resolves its target
from the ID again. `Widget` keeps today's five methods.

**Function keys and menus.**

```go
package keys

// Slot is one function key. The bar draws it and the key runs it, so a
// key cannot do something other than its label says (0387).
type Slot struct {
	Label   string
	Enabled bool
	Run     func() tea.Cmd // nil: an empty slot, and the key does nothing
}

type Bar [10]Slot // F1 to F10

// Map binds keys in mc notation. "M-x" also binds Esc x, and "F3" also
// binds Esc 3 and M-3 (0381); an explicit binding, such as a custom
// command on M-3, wins over a derived one.
type Map struct{ /* ... */ }

func (m *Map) Bind(key string, run func() tea.Cmd)

package app

type Options struct {
	EscTimeout   time.Duration
	FunctionKeys func(Focus) keys.Bar    // called when the bar is drawn
	Menus        func() []menubar.Menu   // built again on each F9
	Keys         *keys.Map
	Help         func(topic string) tea.Cmd
	Shell        shell.Config
}

// Focus names the panel that has the keys and its mode.
type Focus struct {
	Panel int
	Mode  panel.Mode
}

func New(ctx context.Context, left, right *panel.Panel, opts Options) *Screen
```

The screen draws its own bar while the shell is full screen. The
callbacks run on the UI goroutine and must not do I/O.

**Modal stack and Esc.**

```go
package modal

type EscPolicy int

const (
	EscTwice   EscPolicy = iota // Esc Esc closes; Esc then a digit is an F-key, a letter an M- key
	EscOnce                     // a lone Esc closes at once
	EscTimeout                  // a lone Esc closes when no key follows within the timeout (0387)
)

func NewManager(escTimeout time.Duration, help func(name string) tea.Cmd) *Manager
func (m *Manager) Open(name string, w *Window) // a dialog opened again moves to the top
func (m *Manager) Close(name string)
func (m *Manager) Top() (name string, w *Window, ok bool)
func (m *Manager) Update(msg tea.Msg) tea.Cmd
func (m *Manager) View() tea.View

func NewWindow(title string, content tea.Model, esc EscPolicy) *Window
func (w *Window) OnClose(f func() tea.Cmd)
```

Only the top window gets keys and the mouse; a wheel outside a windowed
dialog is dropped. A window that closed itself (Esc Esc, the timeout)
leaves the stack before the next key. An Esc timeout message carries
the number of the Esc that armed it. F1 calls `help` with the window's
name. Content may implement the optional interfaces it has today,
without the `Modal` prefix: `Sizer`, `Refitter`, `FooterHints`, `Rules`
and `EscapeHandler`.

**Embedded shell.**

```go
package shell

type Config struct {
	Env      func() []string // read at each start; nil uses os.Environ
	HookRoot string          // where the status hook goes; "" starts shells without it
}

func New(cfg Config) *Terminal
func (t *Terminal) Init() tea.Cmd // starts the first shell
func (t *Terminal) Update(msg tea.Msg) (tea.Cmd, bool)
func (t *Terminal) View() tea.View
func (t *Terminal) Line() (text string, typed bool)
func (t *Terminal) Running() (command string, ok bool)
func (t *Terminal) Close() error

// RunOnTerminal hands the terminal to cmd on a pty the program owns
// (kubectl edit, an editor), as script(1) does.
func RunOnTerminal(cmd *exec.Cmd, stdin io.Reader, stdout, record io.Writer) error
```

The screen owns one `Terminal` and closes it on quit. The `Terminal`
owns the pty, the emulator, the shell process, the goroutine that waits
for it and the job watcher. Each start has a generation; exit, restart
and job messages carry it, and a message about an earlier shell is
dropped. `Close` closes the emulator: its read loop ends, the shell
gets a hangup, the watcher stops and the start command returns no
message. The restart and backoff rules of 0375 move unchanged.

**Messages and stale results.**

```go
package app

// Background messages reach their owner whatever covers the screen.
type Background interface{ Background() }

// Watch turns the next value from ch into a message. The owner arms it
// again after each message; it ends with ctx or when ch is closed.
func Watch[T any](ctx context.Context, ch <-chan T, msg func(T) tea.Msg) tea.Cmd

func (s *Screen) Update(msg tea.Msg) tea.Cmd
```

1. `Update` and `View` do no I/O. Folder methods and every callback the
   screen calls run on the UI goroutine and answer from memory.
2. Blocking work runs in a `tea.Cmd`. It captures its inputs first,
   returns a message and never touches the model.
3. A result carries the identity of what it was for: the owner and a
   generation (the loader's key, the shell's start, the Esc sequence).
   The owner compares on the UI goroutine, drops a stale result and
   releases what it holds.
4. A `Background` message skips the menu bar and the modal stack. The
   screen hands it to every widget of both panels and to each open
   dialog, and each takes only its own. This replaces the hand-kept
   `passesModal` list with a property of the message type.
5. kc's `App` handles its own message types and calls
   `Screen.Update` for the rest. For keys the screen keeps today's
   order (`app_input.go`): the top dialog, the full-screen shell, the
   open menu bar, a widget that holds the keys (kc's interactive
   command), quick search, the second key of `C-x`, a typed shell
   line, the program's key map with its Esc and M- forms, the active
   panel; a printable key left over starts the shell line.
6. Every goroutine has an owner and a stop path: the shell (`Close`),
   folder listeners (the cancel function, called when the panel leaves
   the folder), `Watch` (its context). `New` takes the run context; the
   screen hands it to widgets instead of the `context.Background()`
   timeouts `Panel.Update` makes today.
7. tui reads its logger with `logr.FromContextOrDiscard(ctx)`. kc
   stores its logger with `ctrllog.IntoContext`, which is
   `logr.NewContext`, so both write to one sink and tui needs no
   controller-runtime.

### 4. Development and release

kc depends on tui through a committed `go.work` during development and
CI, and through a tagged version in its go.mod at release.

The repository root gets:

```
go 1.27.0

use (
	.
	./tui
)
```

and `go.work.sum` when the go command writes one. kc's go.mod never
carries a `replace` for tui.

**How a change to both lands.**

1. One pull request changes tui and kc. CI runs in workspace mode, so
   kc builds and tests against tui at that commit. kc's go.mod still
   names the last tui tag: main may drift, and `GOWORK=off go build
   ./...` at the root can fail until the bump.
2. A change to tui's exported API or behavior adds a line under
   "Unreleased" in `tui/CHANGELOG.md`.
3. When tui is ready, and at the latest before a kc release that needs
   the change, a small pull request turns "Unreleased" into
   `## vX.Y.Z`, and the "Tag tui" workflow tags `tui/vX.Y.Z`.
4. A pull request bumps kc with `GOWORK=off go get
   github.com/stokaro/kc/tui@vX.Y.Z` and `GOWORK=off go mod tidy`.
   Renovate may open it; a package rule lets the tui bump skip the
   weekly schedule. Its CI builds and tests kc with `GOWORK=off`.
5. kc is released as `docs/RELEASING.md` describes; the release job
   refuses a tag whose go.mod does not build with `GOWORK=off`.

Rules that follow from the tooling: kc's go.mod never requires a tui
version that does not exist (CI's `go mod download` would fail), while
no requirement line at all works in the workspace during the first
move. `go mod tidy` resolves tui through the proxy, so while main
imports a tui package that the required tag lacks, tidy fails, Renovate's
post-update tidy included; tag soon after adding a package. `go work
sync` is not used.

**Checks that keep kc's go.mod honest.**

- Every pull request, required: "tui alone" runs `go mod tidy -diff`,
  `go build ./...`, `go vet ./...` and `go test ./...` in `tui/` with
  `GOWORK=off`. It tests the module as an outside program gets it,
  with its own minimum dependency versions, which is the Go reference's
  condition for committing `go.work`.
- Every pull request, informational: "kc against its tui" runs
  `GOWORK=off go build ./...` at the root and turns a failure into a
  warning that names the required tag. Drift is visible, not blocking.
- The release workflow's pull request job, which already runs on
  go.mod and go.sum changes, and the release job before GoReleaser:
  `GOWORK=off go mod tidy -diff`, `GOWORK=off go build ./...` and
  `GOWORK=off make test-unit PACKAGES=./...`. GoReleaser builds with
  `GOWORK=off`, and the snapshot smoke test checks that `go version -m`
  names a tui version, not `(devel)`.

**Cutting tui tags.** A `workflow_dispatch` workflow
(`.github/workflows/tui-release.yml`, "Tag tui") takes the version. It
runs its checks before the tag exists, because the module proxy and the
checksum database keep a version the first time anyone fetches it; a
bad tag cannot be fixed, only followed by the next version. It checks:

1. The version has the form `v0.MINOR.PATCH` (v1 needs a new decision)
   and is above the latest `tui/v*` tag; the commit is on main and its
   CI passed.
2. `tui/CHANGELOG.md` has a section for the version.
3. The "tui alone" checks, including the boundary test and the
   example's headless test.
4. An API report against the previous tag (`gorelease` from
   `golang.org/x/exp`, pinned in the root go.mod tool block): a patch
   version with incompatible changes fails.

It then creates the annotated tag `tui/vX.Y.Z` and a GitHub Release
"tui vX.Y.Z" with the changelog section as notes, not marked as latest
so that kc's release stays the latest one, and asks the proxy for the
new version so that Renovate sees it. `docs/RELEASING.md` keeps a manual
fallback: run the same checks with `make tui-release-check`, then push
the tag.

**Compatibility before tui/v1.**

- There is no promise beyond the version number. An incompatible change
  raises the minor version (v0.4.x to v0.5.0); compatible additions and
  fixes raise the patch version. The changelog lists incompatible
  changes first, under "Breaking", with what a caller changes.
- kc is the reference consumer: an incompatible change lands in the
  same pull request as kc's adaptation.
- A deprecation period is welcome but not required.
- tui's `go` directive and minimum dependency versions are never above
  kc's.
- v1 comes when the migration and the example are done, every public
  package has documentation and runnable examples, and two minor
  versions in a row needed no breaking change. After v1, an
  incompatible change needs a new major path
  (`github.com/stokaro/kc/tui/v2`, tags `tui/v2.x.y`).

**How tooling sees both modules.**

- The Makefile's default package patterns become `./... ./tui/...` for
  build, vet, the test targets, golangci-lint and nolintguard, because
  in workspace mode `./...` at the root stops at `tui/go.mod`.
  `PACKAGES` still overrides them. `make check-modules` runs the "tui
  alone" and drift checks; `make release-check` runs the release ones.
- golangci-lint runs once from the root with the root configuration.
  The tools stay in the root go.mod tool block, so tui's go.mod carries
  no lint dependencies for its consumers. A depguard rule for files
  under `tui/` denies `github.com/stokaro/kc` (but `.../tui`), `k8s.io`
  and `sigs.k8s.io`, for editor feedback; the boundary test also
  catches indirect imports, which depguard cannot see.
- `actions/setup-go` gets `cache-dependency-path` with `go.sum`,
  `tui/go.sum` and `go.work.sum`.
- `scripts/test-changed.py` maps changes under `tui/` to `./tui/...`
  packages.
- GoReleaser builds with `GOWORK=off`. The release workflow sets
  `GORELEASER_CURRENT_TAG` to the pushed tag and
  `GORELEASER_PREVIOUS_TAG` to `git describe --tags --abbrev=0
  --match 'v[0-9]*'` of its parent, because tui tags live in the same
  repository and GoReleaser OSS cannot ignore a prefix. The `v*`
  trigger does not match `tui/v*`.
- Renovate finds `tui/go.mod`; the charm group spans both go.mod files.

**`docs/RELEASING.md`** gets a section "The tui module" (tags, the
workflow, the changelog, this policy). "Cutting a release" adds to step
1 that `make release-check` passes, and that otherwise a tui tag and
the bump come first. The tag commands warn that a tui version is never
a `v*` tag.

**A separate repository later.** It stays possible: tui depends on
nothing in kc, CI already tests it alone, and its history is under
`tui/`. A move changes the module path, so programs rewrite their
imports. It is not the plan now.

### 5. Migration order

Each step is one or more pull requests, each leaves main green in
workspace mode, and moved tests keep checking what they checked.

0. **This record.**
1. **Module skeleton and checks.** `tui/go.mod`, `tui/doc.go`, the
   boundary test, `tui/CHANGELOG.md`, `tui/AGENTS.md`, `go.work`, the
   Makefile patterns, the CI jobs, the depguard rule,
   `scripts/test-changed.py`, the "Tag tui" workflow, GoReleaser's
   `GOWORK=off` and tag variables, and the `docs/RELEASING.md` section.
   kc imports nothing from tui yet. Checks: `make lint`, `make
   test-unit`, `make check-agents`, `make check-modules`; the release
   snapshot job passes with `GOWORK=off`; the boundary test fails once
   on a planted `k8s.io` import (shown in the pull request, not
   committed). The test checks the modules of all dependencies, test
   dependencies included. It matters most in workspace mode, where a
   kc or Kubernetes import compiles; with `GOWORK=off` such an import
   does not even build:

   ```go
   func TestImportBoundary(t *testing.T) {
   	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-test",
   		"-f", "{{with .Module}}{{.Path}}{{end}}", "./...")
   	out, err := cmd.Output()
   	if err != nil {
   		t.Fatalf("go list: %v", err)
   	}
   	seen := map[string]bool{}
   	for mod := range strings.Lines(string(out)) {
   		mod = strings.TrimSpace(mod)
   		bad := mod == "github.com/stokaro/kc" ||
   			strings.HasPrefix(mod, "k8s.io/") || strings.HasPrefix(mod, "sigs.k8s.io/")
   		if bad && !seen[mod] {
   			seen[mod] = true
   			t.Errorf("tui depends on module %s", mod)
   		}
   	}
   }
   ```

2. **Packages that are already independent**, after the pull requests
   that were open against `internal/ui`, `internal/table` and
   `internal/ui/dialog` when this record was written have merged, one
   group per pull request in
   dependency order: table, overlay, pagedfile, styles, kittygfx,
   menubar and reload; then dialog and viewer; then shellhook as
   `shell/hook`; then `cmd/bubbleheadless`, with the Makefile,
   `screenshots/capture.sh` and the `docs/demo` scripts. `git mv`
   keeps the history, kc's imports are rewritten, and no requirement
   line is added yet. Each moved package gets a package comment and a
   runnable example. Then tag `tui/v0.1.0` and bump. Checks: `make
   lint`, `make test-unit`, `make test-tui`, `make test-headless`, and
   after the bump the `GOWORK=off` checks.
3. **The seams of the almost generic packages**: skin; help and the
   help viewer; the row source interfaces with kc's aliases, and nav.
   Tag `tui/v0.2.0` and bump. Checks as in step 2; the skin error tests
   keep checking the field names and that all errors are reported.
4. **`internal/ui` by area**, one pull request each, in dependency
   order: keys; modal with the standard dialogs; toast; shell; panel
   with the widget contract and the list widget; the screen with the
   `Background` interface in place of `passesModal`. Tags as needed,
   at least after the shell and after the screen. Checks: `make
   test-tui`, `make test-unit`, `make test-race` for the modal, shell
   and screen, `make test-headless`, `make lint`. kc must look the
   same: the headless driver renders kc against envtest at 80x24 and
   120x40 before and after (panels, F9 menu, a dialog, the F3 viewer,
   help, `C-o`), and the frames must be equal apart from ages and
   times.
5. **The example.** `tui/examples/files` shows two panels over the
   local file system: Enter, F3 view, F7 make a directory, F8 delete
   after a question, F9 menu, `C-o` shell, F10 quit. Its headless test
   builds the example and `tui/cmd/bubbleheadless`, runs them in a
   temporary tree with an empty home and `SHELL=/bin/sh`, and checks
   both panels, the F-key bar, the F9 menu, a dialog, the F3 viewer,
   `C-o` and back, and F10. It runs in "tui alone". Every public
   package has a package comment and a runnable example. Tag, bump,
   and cut a kc release through the release check.

The issue lists splitting off the go.mod last; here it comes first, so
that `tui/` never appears inside a kc release (see the alternatives).

## Alternatives considered

- **One module with an import lint until the API settles, go.mod split
  last** (the issue's order). No versioning during the move, and kc
  releases need no bump. But a kc release cut during the move would
  carry `tui/...` packages inside the kc module, and the Go wiki's fix
  for carving them out afterwards makes tui require kc, and with it
  Kubernetes. tui's own minimum versions would go untested until the
  end, and the user wants tags now. Rejected.
- **Pseudo-versions bumped after each tui change.** kc's go.mod is
  always honest and CI needs no workspace. But a kc change that needs a
  tui change takes two pull requests, because the pseudo-version names
  a commit that exists on main only after the tui part is merged;
  pseudo-versions say nothing about compatibility; the user asked for
  tags. Rejected.
- **Strict honesty: tag tui before kc uses a change.** main always
  builds with `GOWORK=off` and `go install ...@main` always works. A
  change to both becomes pull request, tag, pull request, with dozens
  of tags during the migration. Rejected for now; making the drift
  check required after v1 gives this policy.
- **A `replace` directive during development, removed at release.**
  `go install ...@main` breaks, a forgotten `replace` breaks the tag,
  and the release needs a go.mod edit anyway. Rejected.
- **`go.work` only on developer machines.** CI without a workspace
  needs strict honesty, and a CI step that runs `go work init` is a
  committed `go.work` in hiding. Rejected; the Go reference allows a
  committed one for modules developed with each other when each is
  tested and released alone, which "tui alone" and the release checks
  do.
- **Tagging tui by hand.** Simpler, but the checks would run after the
  tag is public. Kept as the documented fallback.
- **A separate repository now.** Decided against by the user; possible
  later.
- **Public packages in kc's module (`pkg/...`) without a separate
  module.** No versions of their own, and every program that imports
  them requires `github.com/stokaro/kc` with its Kubernetes
  requirements. Ruled out by the user's decision.
- **The screen in the root package `tui`.** A shorter import, but the
  root would mix the overview, the boundary test and the screen.
- **Moving chart, logview and atomicfile now.** Free of kc, but not mc
  interaction, and each would be an API to keep.

## Consequences

- While main drifts, `go install github.com/stokaro/kc/cmd/kc@main`
  can fail; `docs/install.md` says that `@main` may need the next tui
  tag. A tagged kc always installs.
- Workspace mode is on by default in a clone; `GOWORK=off` reproduces
  the release and consumer builds. A developer's own `go.work` in a
  parent directory is shadowed by the repository's.
- tui's tests run twice in CI, in the workspace and alone.
- Scripts that build `cmd/bubbleheadless` change paths in step 2. Agent
  docs and skills that name moved files (`internal/table/AGENTS.md`,
  the kc-tui skill's links) follow each move, checked by `make
  check-agents`.
- kc's GitHub release list shows tui releases too, not marked as
  latest. GoReleaser's notes for a kc tag list every commit since the
  previous kc tag, tui ones included.
- Renovate's tidy fails on kc's go.mod while main imports a tui package
  that the required tag lacks.
- Code that needs kc cannot slip into tui; the boundary test fails.
- The acceptance criteria of #431 map to the steps: this record (path,
  place, layout, boundary, versions); step 1 (go.mod, boundary test,
  lint and CI); steps 2 to 4 (kc builds and its tests pass); the
  release checks (`go install ...@<tag>`, `docs/RELEASING.md`); step 5
  (example, headless test, package comments and examples).

## Open questions

1. Skins decoded with `go.yaml.in/yaml/v3` may word some errors
   differently from `sigs.k8s.io/yaml`. The alternative keeps YAML
   decoding in kc and gives tui only the decoded struct.
2. The shell hook's variables (`KC_ORIG_ZDOTDIR`, `KC_ORIG_ENV`) and
   function names (`__kc_...`) keep their names in the move. Should a
   program set its own prefix?
3. The palette (`styles.Apply`) and the chroma style registry stay
   process-wide in v0, one program per process. Should a theme value
   replace them before v1?
4. Names: `tui/app` for the screen and `tui/toast` for the bottom line
   messages.
5. Should the drift check block pull requests once the migration ends?
