package ui

import (
	"context"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	kccluster "github.com/stokaro/kc/internal/cluster"
	models "github.com/stokaro/kc/internal/models"
	panelcontent "github.com/stokaro/kc/internal/ui/panelcontent"
	describewidget "github.com/stokaro/kc/internal/ui/panelcontent/describe"
	manifestwidget "github.com/stokaro/kc/internal/ui/panelcontent/manifest"
	"github.com/stokaro/kc/pkg/appconfig"
	tuipanel "github.com/stokaro/kc/tui/panel"
	listwidget "github.com/stokaro/kc/tui/panel/list"
	"github.com/stokaro/kc/tui/skin"
)

// Panel represents a file/resource panel: tui's panel, with its frame,
// modes and quick search, and what kc adds to it.
type Panel struct {
	*tuipanel.Panel
	// scope is the panel's context and namespace, drawn at the left of the
	// bottom border; scopeHits are the clickable columns of the last render.
	scope                panelScopeLabel
	scopeHits            scopeHits
	contextColors        skin.Rules
	title                string
	viewConfig           *ViewConfig
	contextCountProvider func() int
	actionHandlers       PanelActionHandlers
	envSupplier          PanelEnvironmentSupplier
	cfg                  *appconfig.Config
	// listOpts are the view options of the folders the list shows.
	listOpts            listOptions
	commandInteractive  bool
	commandConfig       *appconfig.CommandConfig
	commandExec         CommandExecSupplier
	messagePoster       func(tea.Msg)
	commandFocusHandler func(bool) tea.Cmd
	lastSelectionID     string
	lastSelection       models.Item
	// lastSource is the connection lastSelection was read from.
	lastSource string
	// origin is where lastSelection was read while the panel follows it;
	// the panel holds its connection (followOrigin). originMoved says that
	// it changed since App.takeOriginMoves last looked.
	origin      followOrigin
	originMoved bool
	// followRule decides how a follower takes a selection (App.followRule);
	// nil takes every selection as it comes.
	followRule func(panelcontent.Selection) (followOrigin, bool)
	// selectionSource names the connection of the panel's own list rows
	// (list true) or of what the panel shows (false); see
	// panelcontent.Selection.Source. Nil leaves Source empty.
	selectionSource    func(list bool) string
	selectionObservers []func(context.Context, panelcontent.Selection, string) tea.Msg
	// reported is the list selection the App last reported for this panel
	// (App.reportMovedSelections); the zero key makes it report again.
	reported selectionKey
	// pin and freeze: docs/adr/0187-pin-freeze-window.md.
	pin    *panelPin
	freeze *panelFreeze
	// fullWidth: the panel fills the screen and the other one is hidden.
	fullWidth bool
}

const panelContextTimeout = 250 * time.Millisecond

// Item represents an item in the panel (file, directory, resource, etc.)
type Item = listwidget.Item

// NewPanel creates a new panel. If cfg is nil/omitted, defaults are used.
func NewPanel(title string, cfg ...*appconfig.Config) *Panel {
	conf := appconfig.Default()
	if len(cfg) > 0 && cfg[0] != nil {
		conf = cfg[0]
	}
	p := &Panel{
		title:    title,
		cfg:      conf,
		listOpts: defaultListOptions(),
	}
	p.Panel = tuipanel.New(tuipanel.Hooks{
		Info:       p.frameInfoHook,
		View:       p.stillView,
		Labels:     p.frameLabels,
		Activated:  p.modeActivated,
		SearchMiss: p.findHiddenType,
	})
	p.RegisterMode(PanelModeList, func(panel *Panel) panelcontent.Widget {
		return listwidget.New(panel.listWidgetDeps().Panel(), panel.listHooks())
	})
	p.RegisterMode(PanelModeDescribe, func(panel *Panel) panelcontent.Widget {
		return describewidget.New(panel.manifestWidgetDeps())
	})
	p.RegisterMode(PanelModeManifest, func(panel *Panel) panelcontent.Widget {
		return manifestwidget.New(panel.manifestWidgetDeps())
	})
	// Command widget is registered dynamically when StartCommand is called.
	return p
}

// SetContextColors sets the rules that tint the frame for the panel's
// context.
func (p *Panel) SetContextColors(cc skin.Rules) {
	p.contextColors = cc
	p.syncFrameColor()
}

// contextTint is the frame color configured for the panel's context, if any.
func (p *Panel) contextTint() (color.Color, bool) {
	return p.contextColors.For(p.scope.Context)
}

// syncFrameColor colors the frame lines by the context tint, or the skin's
// color when the context has none.
func (p *Panel) syncFrameColor() {
	if c, ok := p.contextTint(); ok {
		p.SetFrameColor(c)
		return
	}
	p.SetFrameColor(nil)
}

// StartCommand starts a custom command in the panel using an optional frame size.
// When frameWidth/frameHeight are >0, the panel is resized for the command mode
// before launching the widget to ensure bubbleterm dimensions are correct.
func (p *Panel) StartCommand(ctx context.Context, config appconfig.CommandConfig, items []models.Item, gvr schema.GroupVersionResource, frameWidth, frameHeight int) tea.Cmd {
	if existing := p.commandWidget(ctx); existing != nil {
		existing.Teardown(ctx)
	}
	// Ensure a fresh command widget instance for each launch.
	p.DropWidget(PanelModeCommand)

	// Create widget if not exists or if config changed (simplified: always create new for now)
	cfgCopy := config
	p.commandConfig = &cfgCopy
	p.commandInteractive = config.Interactive
	widget := NewCommandWidget(ctx, p.listWidgetDeps(), config)
	widget.SetExecSupplier(p.commandExec)
	widget.SetInteractive(config.Interactive)
	widget.SetFocusChangedHandler(p.setCommandFocus)

	// Register it as the widget for PanelModeCommand
	p.RegisterMode(PanelModeCommand, func(panel *Panel) panelcontent.Widget {
		return widget
	})

	// Switch mode
	cmd := p.SetMode(ctx, PanelModeCommand)

	// Resize to the provided frame size now that the command mode is active.
	if frameWidth > 0 && frameHeight > 0 {
		if resizeCmd := p.Resize(ctx, frameWidth, frameHeight); resizeCmd != nil {
			cmd = tea.Batch(cmd, resizeCmd)
		}
	}

	// Start command
	startCmd := widget.StartCommand(ctx, items, gvr)

	return tea.Batch(cmd, startCmd)
}

// ShowCommandPlaceholder renders a non-interactive placeholder instead of launching a command widget.
func (p *Panel) ShowCommandPlaceholder(ctx context.Context, config appconfig.CommandConfig, message, breadcrumb string, frameWidth, frameHeight int) tea.Cmd {
	if existing := p.commandWidget(ctx); existing != nil {
		existing.Teardown(ctx)
	}
	p.DropWidget(PanelModeCommand)

	cfgCopy := config
	p.commandConfig = &cfgCopy
	p.commandInteractive = false

	p.RegisterMode(PanelModeCommand, func(panel *Panel) panelcontent.Widget {
		return newPlaceholderWidget(panel, message, breadcrumb)
	})

	cmd := p.SetMode(ctx, PanelModeCommand)

	if frameWidth > 0 && frameHeight > 0 {
		if resizeCmd := p.Resize(ctx, frameWidth, frameHeight); resizeCmd != nil {
			cmd = tea.Batch(cmd, resizeCmd)
		}
	}

	return cmd
}

// CommandConfig returns the last launched command config for this panel, if any.
func (p *Panel) CommandConfig() *appconfig.CommandConfig {
	return p.commandConfig
}

func (p *Panel) invalidateRenderCache() {
	p.InvalidateRenderCache()
}

func (p *Panel) listWidgetDeps() panelcontent.WidgetDeps {
	return panelcontent.WidgetDeps{
		InvokeAction: p.invokeWidgetAction,
		Path:         func() string { return p.Path() },
		SelectionChanged: func(ctx context.Context, sel panelcontent.Selection) tea.Cmd {
			p.widgetSelectionChanged(ctx, sel)
			return nil
		},
		Post:   p.messagePoster,
		Config: p.cfg,
	}
}

// manifestWidgetDeps are the deps of Describe and Manifest. These widgets
// show the selection the panel hands them and nothing else: the panel's own
// list is hidden while they follow the other panel.
func (p *Panel) manifestWidgetDeps() panelcontent.WidgetDeps {
	return panelcontent.WidgetDeps{
		InvokeAction: p.invokeWidgetAction,
		Path:         func() string { return p.Path() },
		Config:       p.cfg,
	}
}

func (p *Panel) listWidget(ctx context.Context) *listwidget.Widget {
	widget := p.ensureWidget(ctx, PanelModeList)
	if lw, ok := widget.(*listwidget.Widget); ok {
		return lw
	}
	return nil
}

// accessorListWidget returns the list widget for the accessors that take no
// context. The context reaches only the first size update of a widget that
// this call builds.
func (p *Panel) accessorListWidget() *listwidget.Widget {
	return p.listWidget(context.Background())
}

// namespace returns the active namespace derived from the backing folder when available.
func (p *Panel) namespace(ctx context.Context) string {
	if lw := p.listWidget(ctx); lw != nil {
		return folderNamespace(lw.Folder())
	}
	return ""
}

func (p *Panel) commandWidget(ctx context.Context) *CommandWidget {
	widget := p.ensureWidget(ctx, PanelModeCommand)
	if cw, ok := widget.(*CommandWidget); ok {
		return cw
	}
	return nil
}

func (p *Panel) invokeWidgetAction(ctx context.Context, action panelcontent.Action) tea.Cmd {
	switch action {
	case panelcontent.ActionHelp:
		return p.invokeActionIfAllowed(ctx, PanelActionHelp)
	case panelcontent.ActionOptions:
		return p.invokeActionIfAllowed(ctx, PanelActionOptions)
	case panelcontent.ActionView:
		return p.invokeActionIfAllowed(ctx, PanelActionView)
	case panelcontent.ActionEdit:
		return p.invokeActionIfAllowed(ctx, PanelActionEdit)
	case panelcontent.ActionCreate:
		return p.invokeActionIfAllowed(ctx, PanelActionCreateNamespace)
	case panelcontent.ActionDelete:
		return p.invokeActionIfAllowed(ctx, PanelActionDelete)
	case panelcontent.ActionMenu:
		return p.invokeActionIfAllowed(ctx, PanelActionMenu)
	default:
		return nil
	}
}

// widgetSelectionChanged records the row under the list's cursor as the
// panel's selection and tells the selection observers. The other panel
// hears about it from the App, which reports a moved list after every
// message, whatever moved it (App.reportMovedSelections).
func (p *Panel) widgetSelectionChanged(ctx context.Context, sel panelcontent.Selection) {
	if sel.ID == "" {
		if lw := p.listWidget(ctx); lw != nil {
			sel.ID = lw.CurrentSelectionID(ctx)
		}
	}
	if sel.Path == "" {
		sel.Path = p.Path()
	}
	if sel.Item == nil {
		if lw := p.listWidget(ctx); lw != nil {
			if item, ok := lw.SelectedNavItem(ctx); ok {
				sel.Item = item
			}
		}
	}
	// The list's rows come from the panel's own connection.
	sel.Source = p.sourceOf(true)
	changed := sel.ID != "" && sel.ID != p.lastSelectionID
	if sel.ID != "" {
		p.lastSelectionID = sel.ID
	}
	// Only the list reports here. Describe and Manifest widgets follow the
	// other panel through NotifySelection; this panel's hidden list must not
	// replace what they show.
	p.notifySelectionObservers(ctx, sel)
	if changed || sel.Force {
		p.invalidateRenderCache()
	}
}

// followedSelection is what a widget that SetMode activates is told: the
// row a follower follows, or, in Command mode, the panel's own row.
func (p *Panel) followedSelection() panelcontent.Selection {
	sel := panelcontent.Selection{Path: p.Path()}
	if followerMode(p.Mode()) {
		sel.Item, sel.Source = p.lastSelection, p.lastSource
	}
	return sel
}

// listSelection is the selection of the panel's own list with row under
// the cursor: the item the row stands for (nil on ".." and in an empty
// list) and the connection the rows were read from.
func (p *Panel) listSelection(ctx context.Context, row string) panelcontent.Selection {
	sel := panelcontent.Selection{ID: row, Path: p.Path(), Source: p.sourceOf(true)}
	if lw := p.listWidget(ctx); lw != nil {
		if item, ok := lw.SelectedNavItem(ctx); ok {
			sel.Item = item
		}
	}
	return sel
}

// RegisterMode registers a widget factory for a panel view mode, with the
// mode's label for the frame.
func (p *Panel) RegisterMode(mode PanelViewMode, factory PanelWidgetFactory) {
	var build func() panelcontent.Widget
	if factory != nil {
		build = func() panelcontent.Widget { return factory(p) }
	}
	p.Panel.RegisterMode(mode, modeLabel(mode), build)
}

// SetMessagePoster sets a callback to post messages back to the app.
func (p *Panel) SetMessagePoster(f func(tea.Msg)) { p.messagePoster = f }

// SetMode switches the active view mode and ensures the widget is initialized.
func (p *Panel) SetMode(ctx context.Context, mode PanelViewMode) tea.Cmd {
	if p.Mode() != mode {
		// The still picture belongs to the mode that drew it.
		p.Thaw()
		if !followerMode(mode) {
			p.ClearPin()
			// The followed row means nothing to the panel's own list, and
			// must not come back when the panel follows again.
			p.follow(nil, "", followOrigin{})
		}
		// The other panel hears this panel's selection again: it may
		// have followed something else while this panel was in another
		// mode.
		p.reported = selectionKey{}
	}
	return p.Panel.SetMode(ctx, mode)
}

// modeActivated tells the widget SetMode activated what to show: List
// reports the row under its cursor, the other modes get the row they
// follow, or in Command mode the panel's own row.
func (p *Panel) modeActivated(ctx context.Context, mode PanelViewMode) tea.Cmd {
	if mode == PanelModeList {
		p.widgetSelectionChanged(ctx, panelcontent.Selection{
			ID:    p.currentSelectionID(ctx),
			Path:  p.Path(),
			Force: true,
		})
		return nil
	}
	return p.notifySelectionListeners(ctx, p.followedSelection())
}

func (p *Panel) ensureActiveWidget(ctx context.Context) PanelWidget {
	return p.ActiveWidget(ctx)
}

func (p *Panel) ensureWidget(ctx context.Context, mode PanelViewMode) PanelWidget {
	return p.Widget(ctx, mode)
}

func (p *Panel) widgetCursor(ctx context.Context) *tea.Cursor {
	return p.Cursor(ctx)
}

// AvailableModes reports registered modes in deterministic order.
func (p *Panel) AvailableModes() []PanelViewMode {
	order := PanelModeOrder()
	result := make([]PanelViewMode, 0, len(order))
	for _, mode := range order {
		if p.HasMode(mode) {
			result = append(result, mode)
		}
	}
	if len(result) == 0 {
		result = append(result, PanelModeList)
	}
	return result
}

// SetResourceViewOptions sets the per-panel view toggles for resource groups.
func (p *Panel) SetResourceViewOptions(showNonEmpty bool, order string) {
	p.invalidateRenderCache()
	if lw := p.accessorListWidget(); lw != nil {
		p.listOpts.setResourceView(showNonEmpty, order)
	}
}

// ResourceViewOptions returns current per-panel options.
func (p *Panel) ResourceViewOptions() (bool, string) {
	if lw := p.accessorListWidget(); lw != nil {
		return p.listOpts.resShowNonEmpty, p.listOpts.resOrder
	}
	return false, "favorites"
}

// ResetSelectionTop moves the cursor to the top and resets scrolling.
func (p *Panel) ResetSelectionTop(ctx context.Context) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.ResetSelection(ctx)
	}
	p.widgetSelectionChanged(ctx, panelcontent.Selection{ID: p.currentSelectionID(ctx), Path: p.Path()})
}

// SetFolder enables folder-backed rendering using the new navigation package.
// This does not alter legacy behaviors beyond rendering headers/rows from the
// folder for preview purposes. Selection/enter logic remains unchanged.
func (p *Panel) SetFolder(ctx context.Context, f models.Folder, hasBack bool) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.SetFolder(ctx, f, hasBack)
	}
	p.invalidateRenderCache()
	p.widgetSelectionChanged(ctx, panelcontent.Selection{ID: p.currentSelectionID(ctx), Path: p.Path(), Force: true})
}

// UseFolder toggles folder-backed rendering.
func (p *Panel) UseFolder(ctx context.Context, on bool) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.UseFolder(on)
	}
	p.invalidateRenderCache()
	p.widgetSelectionChanged(ctx, panelcontent.Selection{ID: p.lastSelectionID, Path: p.Path()})
}

// ClearFolder disables folder-backed rendering and clears current folder.
func (p *Panel) ClearFolder(ctx context.Context) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.ClearFolder()
	}
	p.invalidateRenderCache()
	p.widgetSelectionChanged(ctx, panelcontent.Selection{ID: "", Path: p.Path()})
}

// Folder returns the active folder if the list widget is folder-backed.
func (p *Panel) Folder() models.Folder {
	if lw := p.accessorListWidget(); lw != nil {
		return lw.Folder()
	}
	return nil
}

// Enter triggers the list widget's enter behaviour for the current selection.
func (p *Panel) Enter(ctx context.Context) tea.Cmd {
	if lw := p.listWidget(ctx); lw != nil {
		// Requests the row makes go to this panel's context, as from the
		// Enter key.
		return p.stampOrigin(lw.Enter(ctx))
	}
	return nil
}

// SetTableMode updates the panel's table rendering mode ("scroll" or "fit").
func (p *Panel) SetTableMode(ctx context.Context, mode string) {
	p.invalidateRenderCache()
	if lw := p.listWidget(ctx); lw != nil {
		lw.SetTableMode(ctx, mode)
	}
}

// TableMode returns the current mode label ("scroll" or "fit").
func (p *Panel) TableMode() string {
	if lw := p.accessorListWidget(); lw != nil {
		return lw.TableMode()
	}
	return "scroll"
}

// SetColumnsMode updates which server-side table columns to show (normal or wide).
func (p *Panel) SetColumnsMode(ctx context.Context, mode string) {
	p.invalidateRenderCache()
	if lw := p.listWidget(ctx); lw != nil {
		p.listOpts.setColumnsMode(mode)
		lw.Reconfigure(ctx)
	}
}

// ColumnsMode returns the current columns mode label.
func (p *Panel) ColumnsMode() string {
	if lw := p.accessorListWidget(); lw != nil {
		return p.listOpts.columnsMode
	}
	return "normal"
}

// SetObjectOrder updates object list ordering mode.
func (p *Panel) SetObjectOrder(ctx context.Context, order string) {
	p.invalidateRenderCache()
	if lw := p.listWidget(ctx); lw != nil {
		p.listOpts.objOrder = models.NormalizeObjectOrder(order)
		lw.Reconfigure(ctx)
	}
}

func (p *Panel) ObjectOrder() string {
	if lw := p.accessorListWidget(); lw != nil {
		return p.listOpts.objOrder
	}
	return "name"
}

// SetNamespaceGrouping groups object lists across namespaces by namespace
// (on) or sorts all their rows as one list.
func (p *Panel) SetNamespaceGrouping(ctx context.Context, on bool) {
	p.invalidateRenderCache()
	if lw := p.listWidget(ctx); lw != nil {
		p.listOpts.groupNamespaces = on
		lw.Reconfigure(ctx)
	}
}

// NamespaceGrouping returns the panel's namespace grouping and whether the
// shown list spans namespaces, so the grouping applies to it.
func (p *Panel) NamespaceGrouping() (on, applies bool) {
	if lw := p.accessorListWidget(); lw != nil {
		if g, ok := lw.ShownFolder().(models.NamespaceGroupingConfigurable); ok {
			_, applies = g.NamespaceGrouping()
		}
		return p.listOpts.groupNamespaces, applies && p.Mode() == PanelModeList
	}
	return true, false
}

// SortState returns the columns of the shown object list and the order it
// is sorted by. ok is false when the panel shows no sortable list.
func (p *Panel) SortState(ctx context.Context) (SortState, bool) {
	if p.Mode() != PanelModeList {
		return SortState{}, false
	}
	if lw := p.listWidget(ctx); lw != nil {
		if f := lw.ShownFolder(); f != nil {
			return folderSortState(f)
		}
	}
	return SortState{}, false
}

// HasInteractiveCommand reports whether the active command widget is interactive.
func (p *Panel) HasInteractiveCommand() bool {
	return p.Mode() == PanelModeCommand && p.commandInteractive
}

// HasCommandFocus reports whether the command widget currently holds keyboard focus.
func (p *Panel) HasCommandFocus() bool {
	return p.Mode() == PanelModeCommand && p.KeysHeld()
}

// CommandWatchInterval reports the current watch interval for the command widget.
func (p *Panel) CommandWatchInterval(ctx context.Context) time.Duration {
	if cw := p.commandWidget(ctx); cw != nil {
		return cw.WatchInterval()
	}
	return 0
}

// SetCommandWatchInterval updates the command widget watch interval if present.
func (p *Panel) SetCommandWatchInterval(ctx context.Context, interval time.Duration) tea.Cmd {
	if cw := p.commandWidget(ctx); cw != nil {
		return cw.SetWatchInterval(ctx, interval)
	}
	return nil
}

// FocusCommand requests interactive focus for the active command widget when available.
func (p *Panel) FocusCommand(ctx context.Context) tea.Cmd {
	if cw := p.commandWidget(ctx); cw != nil {
		return cw.FocusInteractive(ctx)
	}
	return nil
}

// SetCommandFocusHandler installs a callback invoked when the command widget focus toggles.
func (p *Panel) SetCommandFocusHandler(h func(bool) tea.Cmd) {
	p.commandFocusHandler = h
}

func (p *Panel) setCommandFocus(focused bool) tea.Cmd {
	if p.KeysHeld() == focused {
		return nil
	}
	p.SetKeysHeld(focused)
	if h := p.commandFocusHandler; h != nil {
		return h(focused)
	}
	return nil
}

// RestartCommand reruns the active command widget if present.
func (p *Panel) RestartCommand(ctx context.Context) tea.Cmd {
	if cw := p.commandWidget(ctx); cw != nil {
		return cw.Restart(ctx)
	}
	return nil
}

// SelectByRowID moves the selection to the row with the given ID if present.
func (p *Panel) SelectByRowID(ctx context.Context, id string) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.SelectByRowID(ctx, id)
	}
	p.notifySelectionObservers(ctx, panelcontent.Selection{ID: id, Path: p.Path()})
}

// SelectRowIDs marks multiple rows as selected and focuses the first match.
func (p *Panel) SelectRowIDs(ctx context.Context, ids []string) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.SelectRowIDs(ctx, ids)
	}
	if len(ids) > 0 {
		p.notifySelectionObservers(ctx, panelcontent.Selection{ID: ids[0], Path: p.Path()})
	}
}

// listedObjectUID returns the UID of the object the current list shows
// under row id. found is false when the list has no such row; uid is empty
// when the row does not carry an object instance.
func (p *Panel) listedObjectUID(ctx context.Context, id string) (uid types.UID, found bool) {
	lw := p.listWidget(ctx)
	if lw == nil || lw.Folder() == nil {
		return "", false
	}
	item, ok := lw.Folder().ItemByID(ctx, id)
	if !ok {
		return "", false
	}
	if inst, ok := item.(interface{ UID() types.UID }); ok {
		return inst.UID(), true
	}
	return "", true
}

func (p *Panel) currentSelectionID(ctx context.Context) string {
	if lw := p.listWidget(ctx); lw != nil {
		return lw.CurrentSelectionID(ctx)
	}
	return ""
}

// SelectedNavItem resolves the currently focused navigation item, skipping the
// synthetic back entry. Returns false when no concrete item is selected.
func (p *Panel) SelectedNavItem(ctx context.Context) (models.Item, bool) {
	item, _ := p.selectedItemSource(ctx)
	return item, item != nil
}

// SetFolderNavHandler installs a callback invoked when Enter is pressed while
// folder-backed rendering is active. The callback receives whether a back
// navigation was requested and, if not back, the next Folder (may be nil).
func (p *Panel) SetFolderNavHandler(h func(back bool, selID string, next models.Folder)) {
	if lw := p.accessorListWidget(); lw != nil {
		lw.SetFolderNavHandler(h)
	}
}

// RefreshFolder refreshes the BigTable rows from the current folder list.
// Used by periodic ticks to reflect informer-driven changes with a max 1s delay.
func (p *Panel) RefreshFolder(ctx context.Context) {
	p.invalidateRenderCache()
	if lw := p.listWidget(ctx); lw != nil {
		lw.RefreshFolder(ctx)
	}
	p.ApplyPendingQuickSearch(ctx)
	// widgetSelectionChanged reads the row from the list itself: a row
	// this panel followed from the other one is not the list's.
	p.widgetSelectionChanged(ctx, panelcontent.Selection{
		ID:    p.currentSelectionID(ctx),
		Path:  p.Path(),
		Force: true,
	})
}

// NotifySelection explicitly broadcasts a selection change to widgets. The
// returned command loads the active widget's new content in the background.
func (p *Panel) NotifySelection(ctx context.Context, sel panelcontent.Selection) tea.Cmd {
	if sel.Path == "" {
		sel.Path = p.Path()
	}
	if p.freeze != nil {
		// Nothing changes behind a still picture; Thaw reports it.
		p.freeze.missed = true
		return nil
	}
	sel = p.completeSelection(ctx, p.pinnedSelection(sel))
	// Only a follower keeps the row it was told about. A List panel on
	// ".." or on an empty list has no row of its own and must not act on
	// the other panel's. A selection that names no object clears
	// Describe and Manifest; Logs and Info keep the object they show, and
	// their frame goes on naming where it was read (followOrigin).
	if followerMode(p.Mode()) {
		var origin followOrigin
		if p.followRule != nil {
			var keep bool
			if origin, keep = p.followRule(sel); keep {
				ctrllog.FromContext(ctx).WithName("panel").Info("follower keeps what it shows", "panel", p.title, "mode", p.Mode(), "selectionID", sel.ID)
				return nil
			}
		}
		p.follow(sel.Item, sel.Source, origin)
	}
	if sel.ID != "" {
		p.lastSelectionID = sel.ID
	}
	p.invalidateRenderCache()
	ctrllog.FromContext(ctx).WithName("panel").Info("notify selection", "panel", p.title, "mode", p.Mode(), "selectionID", sel.ID, "force", sel.Force, "hasItem", sel.Item != nil)
	return p.notifySelectionListeners(ctx, sel)
}

// RefreshContent asks the active widget to reload what it shows because the
// shared cache changed. The widget limits how often it really reloads.
func (p *Panel) RefreshContent(ctx context.Context) tea.Cmd {
	if p.freeze != nil {
		// Rereading what nobody sees costs API requests; Thaw rereads.
		return nil
	}
	if widget := p.ensureActiveWidget(ctx); widget != nil {
		if r, ok := widget.(panelcontent.Refresher); ok {
			return r.Refresh(ctx)
		}
	}
	return nil
}

// SetResourceCatalog injects the namespaced resource catalog (plural -> GVK).
func (p *Panel) SetResourceCatalog(infos []kccluster.ResourceInfo) {
	_ = infos
}

// SetNamespacesDataSource wires a namespaces data source for live listings.
// Legacy live data sources removed; folders drive listings now.

// SetViewConfig injects the view configuration (global + per resource overrides).
func (p *Panel) SetViewConfig(cfg *ViewConfig) {
	p.viewConfig = cfg
	p.invalidateRenderCache()
}

// SetContextCountProvider injects a function to return the number of contexts.
func (p *Panel) SetContextCountProvider(fn func() int) {
	p.contextCountProvider = fn
	p.invalidateRenderCache()
}

// Init initializes the panel
func (p *Panel) Init() tea.Cmd {
	ctx, cancel := context.WithTimeout(context.Background(), panelContextTimeout)
	defer cancel()
	if widget := p.ensureActiveWidget(ctx); widget != nil {
		return widget.Init(ctx)
	}
	return nil
}

// Update handles messages and updates the panel state
func (p *Panel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	ctx, cancel := context.WithTimeout(context.Background(), panelContextTimeout)
	defer cancel()
	if _, ok := msg.(tea.WindowSizeMsg); ok {
		cmd, _ := p.Panel.Update(ctx, msg)
		return p, cmd
	}
	if _, ok := msg.(tea.MouseMsg); ok {
		p.StopQuickSearch()
	}
	if p.freeze != nil {
		switch m := msg.(type) {
		case tea.KeyMsg:
			// Keys would move the live widget behind the picture; F1
			// still explains the panel.
			if m.String() == "f1" {
				return p, p.invokeActionIfAllowed(ctx, PanelActionHelp)
			}
			return p, nil
		case tea.MouseMsg:
			return p, nil
		}
	}
	if p.modeDropsKey(msg) {
		return p, nil
	}
	if cmd, handled := p.Panel.Update(ctx, msg); handled {
		return p, p.stampOrigin(cmd)
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		var action PanelAction
		var mapped bool
		switch key.String() {
		case "f1":
			action, mapped = PanelActionHelp, true
		case "f2":
			// F2 is the user menu, as in mc; F9 opens the menu bar in App.
			action, mapped = PanelActionMenu, true
		case "f3":
			action, mapped = PanelActionView, true
		case "f4":
			action, mapped = PanelActionEdit, true
		case "f5":
			action, mapped = PanelActionCopy, true
		case "f7":
			action, mapped = PanelActionCreateNamespace, true
		case "f8":
			action, mapped = PanelActionDelete, true
		}
		if mapped {
			actCtx, actCancel := context.WithTimeout(context.Background(), panelContextTimeout)
			defer actCancel()
			return p, p.invokeActionIfAllowed(actCtx, action)
		}
	}
	return p, nil
}

// View renders the panel
func (p *Panel) View() tea.View {
	ctx, cancel := context.WithTimeout(context.Background(), panelContextTimeout)
	defer cancel()
	return p.Panel.View(ctx)
}

// Render draws the fully framed panel, including optional footer, using the provided dimensions.
func (p *Panel) Render(ctx context.Context, width, height int, focused bool) string {
	if !p.HasCachedFrame(max(1, width), max(1, height), focused) {
		// frameLabels records the hits again; quick search draws none.
		p.scopeHits = scopeHits{}
	}
	return p.Panel.Render(ctx, width, height, focused)
}

// GetCurrentPath returns the current path for breadcrumbs
func (p *Panel) GetCurrentPath() string {
	return p.Path()
}

// SetCurrentPath sets the breadcrumb path (absolute, leading slash) for this panel.
// The App is responsible for computing the path via the navigator.
func (p *Panel) SetCurrentPath(path string) {
	p.SetPath(path)
}

func (p *Panel) frameInfo(ctx context.Context, width int) panelcontent.FrameInfo {
	return p.FrameInfo(ctx, width)
}

// frameInfoHook marks a pinned or frozen panel in its frame. A frozen
// panel keeps the frame of the moment it was frozen.
func (p *Panel) frameInfoHook(_ context.Context, widget func() panelcontent.FrameInfo) panelcontent.FrameInfo {
	if p.freeze != nil {
		return p.decorateFrame(p.freeze.info)
	}
	return p.decorateFrame(widget())
}

// stillView draws the still picture of a frozen panel in place of the
// widget.
func (p *Panel) stillView(_ context.Context, frame panelcontent.Frame) (tea.View, bool) {
	if p.freeze == nil {
		return tea.View{}, false
	}
	return tea.NewView(p.frozenView(frame.Size.Width, frame.Size.Height)), true
}

// renderContentFocused renders the panel content with focus state
func (p *Panel) renderContentFocused(ctx context.Context, isFocused bool) tea.View {
	return p.Content(ctx, isFocused)
}

// frameLabels draws the scope and the row filter label on the bottom
// border, tinted by the context unless a command holds the keys, and keeps
// their columns for clicks.
func (p *Panel) frameLabels(dash string, offset, room int, status string) string {
	var tint color.Color
	if c, ok := p.contextTint(); ok && !p.KeysHeld() {
		tint = c
	}
	labels, hits := p.scopeLabels(dash, offset, room, status, tint)
	p.scopeHits = hits
	return labels
}

// scopeLabels renders the scope ("─ ctx : ns ") and, when the folder is
// filtered, the filter label after the bottom-left corner, which is offset
// columns wide, in at most room columns. They leave the status on the right
// what labelRoom gives it.
func (p *Panel) scopeLabels(dash string, offset, room int, status string, tint color.Color) (string, scopeHits) {
	scopeRoom := labelRoom(room, status)
	if whole, _ := renderScopeLabel(p.scope, dash, offset, room, tint); lipgloss.Width(whole) > scopeRoom {
		// In a narrow panel the context and namespace keep the whole
		// line rather than share it with a status cut to a stub.
		scopeRoom = room
	}
	out, hits := renderScopeLabel(p.scope, dash, offset, scopeRoom, tint)
	if f, ok := p.RowFilter(); ok && f.Active() {
		label := renderRowFilter(f.Label(), dash, labelRoom(room-lipgloss.Width(out), status))
		if label != "" {
			from := offset + lipgloss.Width(out)
			hits.filterFrom = from + lipgloss.Width(dash)
			hits.filterTo = from + lipgloss.Width(label)
			out += label
		}
	}
	return out, hits
}

// SetTypeMark sets the "outside" mark of the top border; "" removes it.
func (p *Panel) SetTypeMark(mark string) {
	p.SetMark(mark)
}

// minStatusRoom is the room the labels on the left of a bottom border leave
// for the status on the right ("3/9 • 100% • List"), so a cut status still
// says something.
const minStatusRoom = 10

// labelRoom returns the width a label on the left of a bottom border may
// take out of room: all of it but what the status on the right needs, up
// to minStatusRoom, and never less than half. The context, the namespace
// and the filter say what the panel shows, so they are cut after the
// status.
func labelRoom(room int, status string) int {
	need := 0
	if status != "" {
		need = min(lipgloss.Width(status)+2, minStatusRoom)
	}
	return max(room/2, room-need)
}

func truncateStringToWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	var b strings.Builder
	width := 0
	for _, r := range s {
		w := lipgloss.Width(string(r))
		if width+w > maxWidth {
			break
		}
		width += w
		b.WriteRune(r)
	}
	return b.String()
}

// renderItem renders a single item
func (p *Panel) GetStatus() string {
	if lw := p.accessorListWidget(); lw != nil {
		return lw.Status()
	}
	return "Empty"
}

func (p *Panel) GetSelectedItems() []Item {
	if lw := p.accessorListWidget(); lw != nil {
		ctx := context.Background()
		if selected := lw.SelectedItems(ctx); len(selected) > 0 {
			return selected
		}
	}
	return nil
}

// markedRows returns the marked rows of the list the panel shows, in list
// order. Outside list mode it returns none: the panel then shows something
// else than the rows the marks are on.
func (p *Panel) markedRows() []Item {
	if p == nil || p.Mode() != PanelModeList {
		return nil
	}
	return p.GetSelectedItems()
}

// marksGeneration identifies the marks of the panel's list; see
// listwidget.Widget.MarksGeneration.
func (p *Panel) marksGeneration() uint64 {
	if lw := p.accessorListWidget(); lw != nil {
		return lw.MarksGeneration()
	}
	return 0
}

// unmarkRows removes the marks of the rows ids while the list still holds
// the marks of generation gen.
func (p *Panel) unmarkRows(ctx context.Context, gen uint64, ids []string) {
	lw := p.listWidget(ctx)
	if lw == nil || lw.Unmark(ctx, gen, ids) == 0 {
		return
	}
	p.invalidateRenderCache()
}

// GetCurrentItem is the row the panel acts on: the row under its list's
// cursor, or in Describe, Manifest, Logs and Info the row it follows.
func (p *Panel) GetCurrentItem() *Item {
	if followerMode(p.Mode()) {
		if p.lastSelection != nil {
			return &Item{Item: p.lastSelection}
		}
		return nil
	}
	if lw := p.accessorListWidget(); lw != nil {
		if item := lw.CurrentItem(context.Background()); item != nil {
			return item
		}
	}
	return nil
}

// Items returns the current list items snapshot.
func (p *Panel) Items(ctx context.Context) []Item {
	if lw := p.listWidget(ctx); lw != nil {
		lw.RefreshFolder(ctx)
		return lw.Items()
	}
	return nil
}

// CurrentSelection returns the latest selection snapshot: the list's row
// in List and Command mode, the followed selection in the other modes.
func (p *Panel) CurrentSelection(ctx context.Context) panelcontent.Selection {
	sel := panelcontent.Selection{Path: p.Path()}
	if p.lastSelectionID != "" {
		sel.ID = p.lastSelectionID
	}
	if followerMode(p.Mode()) {
		if p.lastSelection != nil {
			sel.Item, sel.Source = p.lastSelection, p.lastSource
		}
		return sel
	}
	sel.Item, sel.Source = p.selectedItemSource(ctx)
	return sel
}

// ColumnTitles exposes the current list column headers.
func (p *Panel) ColumnTitles(ctx context.Context) []string {
	if lw := p.listWidget(ctx); lw != nil {
		return lw.ColumnTitles()
	}
	return nil
}

// notifySelectionListeners tells the active widget about sel, then the
// observers. Inactive widgets learn the selection when SetMode activates them.
func (p *Panel) notifySelectionListeners(ctx context.Context, sel panelcontent.Selection) tea.Cmd {
	if p.freeze != nil {
		p.freeze.missed = true
		return nil
	}
	sel = p.completeSelection(ctx, p.pinnedSelection(sel))
	var cmd tea.Cmd
	if widget := p.ensureActiveWidget(ctx); widget != nil {
		if listener, ok := widget.(panelcontent.SelectionListener); ok {
			cmd = listener.OnSelectionChanged(ctx, sel)
		}
	}
	p.notifySelectionObservers(ctx, sel)
	return cmd
}

// completeSelection fills in what sel leaves out. A List or Command panel
// takes the row under its own cursor. A follower takes nothing: a
// selection without an item tells it that the row it follows is not an
// object, and the row under its own hidden list's cursor is not what it
// follows.
func (p *Panel) completeSelection(ctx context.Context, sel panelcontent.Selection) panelcontent.Selection {
	if sel.Path == "" {
		sel.Path = p.Path()
	}
	follower := followerMode(p.Mode())
	if sel.Item == nil && !follower {
		sel.Item, sel.Source = p.selectedItemSource(ctx)
	}
	if sel.Source == "" {
		sel.Source = p.sourceOf(!follower)
	}
	return sel
}

// selectedItemSource is SelectedNavItem with the connection the item was
// read from. Describe, Manifest, Logs and Info have the row they follow,
// never the row under their hidden list's cursor; List and Command mode
// have only their own list's row.
func (p *Panel) selectedItemSource(ctx context.Context) (models.Item, string) {
	if followerMode(p.Mode()) {
		if p.lastSelection == nil {
			return nil, ""
		}
		return p.lastSelection, p.lastSource
	}
	if lw := p.listWidget(ctx); lw != nil {
		if item, ok := lw.SelectedNavItem(ctx); ok {
			return item, p.sourceOf(true)
		}
	}
	return nil, ""
}

// SetSelectionSource installs the function that names the panel's
// connections for panelcontent.Selection.Source.
func (p *Panel) SetSelectionSource(f func(list bool) string) { p.selectionSource = f }

// SetFollowRule installs what decides how the panel takes a selection
// while it follows the other panel: f returns where the selection's
// object was read, or that the panel keeps what it shows.
func (p *Panel) SetFollowRule(f func(panelcontent.Selection) (followOrigin, bool)) { p.followRule = f }

// follow makes item, read from connection source at origin, the row the
// follower shows, and gives up the hold on the origin of the row it
// showed. The new hold is taken first, so a connection that both rows
// came from stays held.
func (p *Panel) follow(item models.Item, source string, origin followOrigin) {
	old := p.origin
	p.lastSelection, p.lastSource, p.origin = item, source, origin
	if old.conn != origin.conn || old.scope != origin.scope || old.exec != origin.exec {
		p.originMoved = true
	}
	old.drop()
}

func (p *Panel) sourceOf(list bool) string {
	if p.selectionSource == nil {
		return ""
	}
	return p.selectionSource(list)
}

func (p *Panel) notifySelectionObservers(ctx context.Context, sel panelcontent.Selection) {
	sel = p.completeSelection(ctx, sel)
	for _, obs := range p.selectionObservers {
		if obs == nil || p.messagePoster == nil {
			continue
		}
		currentNS := p.namespace(ctx)
		if msg := obs(ctx, sel, currentNS); msg != nil {
			p.messagePoster(msg)
		}
	}
}

// RegisterSelectionObserver adds an observer invoked on selection changes. The returned tea.Msg (if any) is posted via the panel's message poster.
func (p *Panel) RegisterSelectionObserver(fn func(context.Context, panelcontent.Selection, string) tea.Msg) {
	if fn == nil {
		return
	}
	p.selectionObservers = append(p.selectionObservers, fn)
}
