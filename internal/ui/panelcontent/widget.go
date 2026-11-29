// Package panelcontent is kc's side of the widget contract, which lives in
// tui/panel. The aliases keep the names kc's widgets (describe, manifest,
// logs, info) use; WidgetDeps adds what only kc's widgets need.
package panelcontent

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/pkg/appconfig"
	"github.com/stokaro/kc/pkg/describe"
	"github.com/stokaro/kc/tui/panel"
)

// Size describes the drawable rectangle granted to a widget.
type Size = panel.Size

// Frame augments Size with focus metadata for rendering.
type Frame = panel.Frame

// Widget is the shared contract implemented by each panel mode.
type Widget = panel.Widget

// Factory constructs a widget instance with prepared dependencies.
type Factory func(WidgetDeps) Widget

// WidgetDeps contains cross-cutting helpers supplied by the panel shell:
// panel.Deps, plus Describe and Config for kc's own widgets.
type WidgetDeps struct {
	InvokeAction     func(context.Context, Action) tea.Cmd
	Path             func() string
	SelectionChanged func(context.Context, Selection) tea.Cmd
	Describe         DescribeFunc
	// Paused reports whether background refreshes should wait, e.g. while
	// a dialog is open. Nil never pauses.
	Paused func() bool
	Post   func(tea.Msg)
	Config *appconfig.Config
}

// Panel returns the deps a tui widget takes, without kc's fields.
func (d WidgetDeps) Panel() panel.Deps {
	return panel.Deps{
		InvokeAction:     d.InvokeAction,
		Path:             d.Path,
		SelectionChanged: d.SelectionChanged,
		Paused:           d.Paused,
		Post:             d.Post,
	}
}

// DescribeFunc prepares the reads behind a Describe view of target, which
// the connection source (Selection.Source) shows. It runs on the UI
// goroutine and must not do I/O; the returned functions run in a tea.Cmd.
type DescribeFunc func(source string, target describe.Target) DescribeReads

// DescribeReads are the background reads for one describe target.
type DescribeReads struct {
	// Describe renders kubectl describe output. It issues API requests.
	Describe func() (describe.Result, error)
	// Version returns the object's resourceVersion from the shared cache,
	// or "" when it is unknown. Nil means unknown.
	Version func() string
}

// BackgroundMsg is the result of a widget's background work; see
// panel.BackgroundMsg.
type BackgroundMsg = panel.BackgroundMsg

// TerminalMsg carries a message of the terminal image protocol to the
// widgets; see panel.TerminalMsg.
type TerminalMsg = panel.TerminalMsg

// ImageOwner widgets draw terminal images; see panel.ImageOwner.
type ImageOwner = panel.ImageOwner

// TextViewer widgets render their images as text for a still picture
// (C-x f); see panel.TextViewer.
type TextViewer = panel.TextViewer

// Refresher widgets reload what they show when the shared cache changed;
// see panel.Refresher.
type Refresher = panel.Refresher

// Rereader widgets read what they show again on C-r; see panel.Rereader.
type Rereader = panel.Rereader

// RereadDoneMsg reports that a reread finished; see panel.RereadDoneMsg.
type RereadDoneMsg = panel.RereadDoneMsg

// NothingToReread is the note of a reread with nothing selected to read.
const NothingToReread = panel.NothingToReread

// RereadDone returns a command that reports a finished reread.
func RereadDone(err error, note string) tea.Cmd { return panel.RereadDone(err, note) }

// Selection represents the widget's current selection identity. kc sets
// Source to the cluster connection the item was read from.
type Selection = panel.Selection

// SourceKey is the content key of id read from connection source: the
// same object read from two connections has two keys.
func SourceKey(source, id string) string { return panel.SourceKey(source, id) }

// KeySource is the connection of a SourceKey, "" for the empty key.
func KeySource(key string) string { return panel.KeySource(key) }

// SelectionProvider widgets expose the currently highlighted item.
type SelectionProvider = panel.SelectionProvider

// ItemProvider widgets expose selected row metadata.
type ItemProvider = panel.ItemProvider

// FooterProvider widgets can render a footer row via the panel shell.
type FooterProvider = panel.FooterProvider

// FrameInfoProvider allows widgets to customize panel frame rendering.
type FrameInfoProvider = panel.FrameInfoProvider

// FrameInfoRequest supplies frame rendering context.
type FrameInfoRequest = panel.FrameInfoRequest

// LoadingStatus is the header status of a widget whose content for the
// current selection has not arrived yet.
const LoadingStatus = panel.LoadingStatus

// FrameInfo describes breadcrumb overrides and status strings.
type FrameInfo = panel.FrameInfo

// SelectionListener widgets opt in to selection change notifications.
type SelectionListener = panel.SelectionListener

// MarkGroupRequest asks for mc's Select group or Unselect group dialog.
type MarkGroupRequest = panel.MarkGroupRequest

// Action identifies panel-level shortcuts widgets may invoke.
type Action = panel.Action

// The actions kc's panels take from their widgets. ActionCreate, F7,
// creates a namespace.
const (
	ActionHelp    = panel.ActionHelp
	ActionOptions = panel.ActionOptions
	ActionView    = panel.ActionView
	ActionEdit    = panel.ActionEdit
	ActionCreate  = panel.ActionCreate
	ActionDelete  = panel.ActionDelete
	ActionMenu    = panel.ActionMenu
)

// MouseIntent categorizes routed mouse events.
type MouseIntent = panel.MouseIntent

const (
	MouseIntentClick = panel.MouseIntentClick
	MouseIntentWheel = panel.MouseIntentWheel
)

// MouseMsg conveys panel-relative mouse details.
type MouseMsg = panel.MouseMsg
