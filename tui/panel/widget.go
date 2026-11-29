package panel

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Size describes the drawable rectangle granted to a widget.
type Size struct {
	Width  int
	Height int
}

// Frame augments Size with focus metadata for rendering.
type Frame struct {
	Size    Size
	Focused bool
}

// Widget is what a panel shows in one of its modes: the list of a folder,
// or the program's own content, such as kc's describe output or log
// stream. The panel calls it on the UI goroutine; no method may block.
type Widget interface {
	Init(context.Context) tea.Cmd
	// Update handles msg and reports whether the widget took it.
	Update(context.Context, tea.Msg) (tea.Cmd, bool)
	View(context.Context, Frame) tea.View
	SetFocus(context.Context, bool)
	// Teardown stops what the widget started, such as a stream.
	Teardown(context.Context)
}

// Deps are the helpers the panel hands a widget it builds.
type Deps struct {
	// InvokeAction runs a panel action, such as F3 view, for the widget.
	InvokeAction func(context.Context, Action) tea.Cmd
	// Path is the path of the folder the panel shows.
	Path func() string
	// SelectionChanged reports the row under the widget's cursor. The
	// returned command loads the new content in the background.
	SelectionChanged func(context.Context, Selection) tea.Cmd
	// Paused reports whether background refreshes should wait, e.g. while
	// a dialog is open. Nil never pauses.
	Paused func() bool
	// Post hands a message to the update loop from any goroutine.
	Post func(tea.Msg)
}

// BackgroundMsg is the result of a widget's background work. The app hands
// it to every widget of both panels, active or not and even behind a dialog,
// so a widget never waits for a result that was swallowed on the way.
type BackgroundMsg interface {
	WidgetBackground()
}

// TerminalMsg carries a message of the terminal image protocol to the
// widgets: the cell size the terminal reported, or a transmit that went
// out (kittygfx.IsMsg). The app hands it to every widget like a
// BackgroundMsg; a widget that draws images takes the ones it sent.
type TerminalMsg struct{ Msg tea.Msg }

// WidgetBackground makes TerminalMsg a BackgroundMsg.
func (TerminalMsg) WidgetBackground() {}

// ImageOwner widgets draw terminal images. ReleaseImages deletes them
// from the terminal and returns the commands to write as raw output, ""
// when there is nothing to delete. The panel calls it when it leaves the
// widget's mode; the widget draws text until it sends new pictures.
type ImageOwner interface {
	ReleaseImages() string
}

// TextViewer widgets that draw terminal images render the same content
// as text only. A still picture of the panel uses it: the widget goes on
// replacing its images, and a still picture must not show them.
type TextViewer interface {
	TextView(context.Context, Frame) tea.View
}

// Refresher widgets reload what they show when their data changed.
// Refresh is cheap to call often; the widget limits how often it reloads.
type Refresher interface {
	Refresh(context.Context) tea.Cmd
}

// Rereader widgets read what they show again when the user asks (C-r). A
// reread starts at once and skips the checks that let Refresh keep the
// shown content. The returned command ends with a RereadDoneMsg.
type Rereader interface {
	Reread(context.Context) tea.Cmd
}

// RereadDoneMsg reports that a reread finished. Err is the read failure;
// Note, when set, replaces the default confirmation.
type RereadDoneMsg struct {
	Err  error
	Note string
}

// Background makes the report of a reread reach the program when a dialog
// covers the panel (app.Background).
func (RereadDoneMsg) Background() {}

// NothingToReread is the note of a reread with nothing selected to read.
const NothingToReread = "Nothing to reread"

// RereadDone returns a command that reports a finished reread.
func RereadDone(err error, note string) tea.Cmd {
	return func() tea.Msg { return RereadDoneMsg{Err: err, Note: note} }
}

// Selection represents the widget's current selection identity.
type Selection struct {
	ID   string
	Path string
	Item Item
	// Source names where the item was read from; the program sets it and
	// the panel passes it on. Two panels may browse two sources that hold
	// rows with the same ID; widgets key their content by Source too
	// (SourceKey). Empty when unknown. kc puts the cluster connection here.
	Source string
	// Force redraws the panel and restarts a stream even when the
	// selection names the same row.
	Force bool
}

// SourceKey is the content key of id read from source: the same row read
// from two sources has two keys.
func SourceKey(source, id string) string { return source + "|" + id }

// KeySource is the source of a SourceKey, "" for the empty key.
func KeySource(key string) string {
	source, _, _ := strings.Cut(key, "|")
	return source
}

// SelectionProvider widgets expose the currently highlighted item.
type SelectionProvider interface {
	CurrentSelectionID(context.Context) string
}

// ItemProvider widgets expose selected row metadata.
type ItemProvider interface {
	CurrentItem(context.Context) (any, bool)
}

// FooterProvider widgets can render a footer row via the panel shell.
type FooterProvider interface {
	Footer(context.Context, int) string
}

// FrameInfoProvider allows widgets to customize panel frame rendering.
type FrameInfoProvider interface {
	FrameInfo(context.Context, FrameInfoRequest) FrameInfo
}

// FrameInfoRequest supplies frame rendering context.
type FrameInfoRequest struct {
	Width int
}

// LoadingStatus is the header status of a widget whose content for the
// current selection has not arrived yet.
const LoadingStatus = "loading..."

// FrameInfo describes breadcrumb overrides and status strings.
type FrameInfo struct {
	Breadcrumb   string
	HeaderStatus string
	FooterStatus string
	// Alert is a problem with what the panel shows, such as rows left
	// from before the source stopped answering: the whole text first,
	// then shorter forms. The panel draws the first form that fits in red
	// at the right end of the top border, and none rather than a cut one.
	Alert           []string
	TopIndicator    string
	BottomIndicator string
	SuppressFooter  bool
}

// SelectionListener widgets opt in to selection change notifications.
// The returned command loads the new content in the background.
type SelectionListener interface {
	OnSelectionChanged(context.Context, Selection) tea.Cmd
}

// MarkGroupRequest asks for mc's Select group (Mark true, the "+" key) or
// Unselect group ("-") dialog on the active panel.
type MarkGroupRequest struct{ Mark bool }

// Action names a panel action a widget asks for through Deps.InvokeAction.
// The constants are the actions of mc's function keys that the list
// widget sends; a program may define more.
type Action string

const (
	ActionHelp    Action = "help"
	ActionOptions Action = "options"
	ActionView    Action = "view"
	ActionEdit    Action = "edit"
	ActionCreate  Action = "create"
	ActionDelete  Action = "delete"
	ActionMenu    Action = "menu"
)

// MouseIntent categorizes routed mouse events.
type MouseIntent int

const (
	MouseIntentClick MouseIntent = iota
	MouseIntentWheel
)

// MouseMsg conveys panel-relative mouse details.
type MouseMsg struct {
	Intent MouseIntent
	Row    int
	Button tea.MouseButton
	DeltaY int
}
