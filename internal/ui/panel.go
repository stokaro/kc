package ui

import (
	"context"
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	kccluster "github.com/stokaro/kc/internal/cluster"
	models "github.com/stokaro/kc/internal/models"
	panelcontent "github.com/stokaro/kc/internal/ui/panelcontent"
	describewidget "github.com/stokaro/kc/internal/ui/panelcontent/describe"
	listwidget "github.com/stokaro/kc/internal/ui/panelcontent/list"
	manifestwidget "github.com/stokaro/kc/internal/ui/panelcontent/manifest"
	"github.com/stokaro/kc/internal/ui/skin"
	uistyles "github.com/stokaro/kc/internal/ui/styles"
	"github.com/stokaro/kc/pkg/appconfig"
)

// Panel represents a file/resource panel
type Panel struct {
	// scope is the panel's context and namespace, drawn at the left of the
	// bottom border; scopeHits are the clickable columns of the last render.
	scope                panelScopeLabel
	scopeHits            scopeHits
	contextColors        skin.ContextColors
	search               quickSearch
	title                string
	frameWidth           int
	frameHeight          int
	width                int
	height               int
	currentPath          string
	viewConfig           *ViewConfig
	contextCountProvider func() int
	actionHandlers       PanelActionHandlers
	envSupplier          PanelEnvironmentSupplier
	mode                 PanelViewMode
	cfg                  *appconfig.Config
	widgets              map[PanelViewMode]PanelWidget
	widgetFactories      map[PanelViewMode]PanelWidgetFactory
	commandInteractive   bool
	commandFocused       bool
	commandConfig        *appconfig.CommandConfig
	commandExec          CommandExecSupplier
	messagePoster        func(tea.Msg)
	commandFocusHandler  func(bool) tea.Cmd
	lastSelectionID      string
	lastSelection        models.Item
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
	renderCache        string
	renderCacheWidth   int
	renderCacheHeight  int
	renderCacheFocused bool
	renderCacheValid   bool
	selectionObservers []func(context.Context, panelcontent.Selection, string) tea.Msg
	// reported is the list selection the App last reported for this panel
	// (App.reportMovedSelections); the zero key makes it report again.
	reported selectionKey
	// pin and freeze: docs/adr/0187-pin-freeze-window.md.
	pin    *panelPin
	freeze *panelFreeze
	// typeMark is drawn at the right of the top border inside a resource
	// type that the type list above leaves out, such as "outside Work".
	typeMark string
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
		title:           title,
		currentPath:     "/",
		mode:            PanelModeList,
		cfg:             conf,
		widgets:         make(map[PanelViewMode]PanelWidget),
		widgetFactories: make(map[PanelViewMode]PanelWidgetFactory),
	}
	p.RegisterMode(PanelModeList, func(panel *Panel) panelcontent.Widget {
		return listwidget.New(panel.listWidgetDeps())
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
func (p *Panel) SetContextColors(cc skin.ContextColors) {
	p.contextColors = cc
	p.invalidateRenderCache()
}

// contextTint is the frame color configured for the panel's context, if any.
func (p *Panel) contextTint() (color.Color, bool) {
	return p.contextColors.For(p.scope.Context)
}

// frameColor is the color of the frame lines: the context tint or the skin's.
func (p *Panel) frameColor() color.Color {
	if c, ok := p.contextTint(); ok {
		return c
	}
	return uistyles.Current().Frame
}

// StartCommand starts a custom command in the panel using an optional frame size.
// When frameWidth/frameHeight are >0, the panel is resized for the command mode
// before launching the widget to ensure bubbleterm dimensions are correct.
func (p *Panel) StartCommand(ctx context.Context, config appconfig.CommandConfig, items []models.Item, gvr schema.GroupVersionResource, frameWidth, frameHeight int) tea.Cmd {
	if existing := p.commandWidget(ctx); existing != nil {
		existing.Teardown(ctx)
	}
	// Ensure a fresh command widget instance for each launch.
	delete(p.widgets, PanelModeCommand)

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
		if resizeCmd := p.applyFrameSize(ctx, frameWidth, frameHeight); resizeCmd != nil {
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
	delete(p.widgets, PanelModeCommand)

	cfgCopy := config
	p.commandConfig = &cfgCopy
	p.commandInteractive = false

	p.RegisterMode(PanelModeCommand, func(panel *Panel) panelcontent.Widget {
		return newPlaceholderWidget(panel, message, breadcrumb)
	})

	cmd := p.SetMode(ctx, PanelModeCommand)

	if frameWidth > 0 && frameHeight > 0 {
		if resizeCmd := p.applyFrameSize(ctx, frameWidth, frameHeight); resizeCmd != nil {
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
	p.renderCacheValid = false
}

// InvalidateRenderCache clears the cached render so the next View recomputes.
func (p *Panel) InvalidateRenderCache() {
	p.invalidateRenderCache()
}

func (p *Panel) renderCacheMatches(width, height int, focused bool) bool {
	return p.renderCacheValid &&
		p.renderCacheWidth == width &&
		p.renderCacheHeight == height &&
		p.renderCacheFocused == focused
}

// HasCachedFrame reports whether the last render can be reused for the given size/focus.
func (p *Panel) HasCachedFrame(width, height int, focused bool) bool {
	return p.renderCacheMatches(width, height, focused)
}

// CachedFrame returns the cached frame for the given dimensions/focus when valid.
func (p *Panel) CachedFrame(width, height int, focused bool) (string, bool) {
	if p.renderCacheMatches(width, height, focused) {
		return p.renderCache, true
	}
	return "", false
}

func (p *Panel) listWidgetDeps() panelcontent.WidgetDeps {
	return panelcontent.WidgetDeps{
		InvokeAction: p.invokeWidgetAction,
		Path:         func() string { return p.currentPath },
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
		Path:         func() string { return p.currentPath },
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
		return lw.Namespace()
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
		sel.Path = p.currentPath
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
	sel := panelcontent.Selection{Path: p.currentPath}
	if followerMode(p.mode) {
		sel.Item, sel.Source = p.lastSelection, p.lastSource
	}
	return sel
}

// listSelection is the selection of the panel's own list with row under
// the cursor: the item the row stands for (nil on ".." and in an empty
// list) and the connection the rows were read from.
func (p *Panel) listSelection(ctx context.Context, row string) panelcontent.Selection {
	sel := panelcontent.Selection{ID: row, Path: p.currentPath, Source: p.sourceOf(true)}
	if lw := p.listWidget(ctx); lw != nil {
		if item, ok := lw.SelectedNavItem(ctx); ok {
			sel.Item = item
		}
	}
	return sel
}

// RegisterMode registers a widget factory for a panel view mode.
func (p *Panel) RegisterMode(mode PanelViewMode, factory PanelWidgetFactory) {
	if p.widgetFactories == nil {
		p.widgetFactories = make(map[PanelViewMode]PanelWidgetFactory)
	}
	p.widgetFactories[mode] = factory
}

// SetMessagePoster sets a callback to post messages back to the app.
func (p *Panel) SetMessagePoster(f func(tea.Msg)) { p.messagePoster = f }

// SetMode switches the active view mode and ensures the widget is initialized.
func (p *Panel) SetMode(ctx context.Context, mode PanelViewMode) tea.Cmd {
	if p.mode != mode {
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
	var cmds []tea.Cmd
	if current := p.ensureActiveWidget(ctx); current != nil && p.mode != mode {
		current.SetFocus(ctx, false)
		// Images of the mode it leaves stay on the terminal until deleted.
		if owner, ok := current.(panelcontent.ImageOwner); ok {
			if seq := owner.ReleaseImages(); seq != "" {
				cmds = append(cmds, tea.Raw(seq))
			}
		}
	}
	if p.mode != mode {
		p.invalidateRenderCache()
	}
	p.mode = mode
	w := p.ensureActiveWidget(ctx)
	if w == nil {
		return tea.Batch(cmds...)
	}
	w.SetFocus(ctx, true)
	if sizeCmd := p.forwardSizeToWidget(ctx, panelcontent.Size{Width: p.width, Height: p.height}); sizeCmd != nil {
		cmds = append(cmds, sizeCmd)
	}
	if initCmd := w.Init(ctx); initCmd != nil {
		cmds = append(cmds, initCmd)
	}
	if mode == PanelModeList {
		p.widgetSelectionChanged(ctx, panelcontent.Selection{
			ID:    p.currentSelectionID(ctx),
			Path:  p.currentPath,
			Force: true,
		})
	} else if selCmd := p.notifySelectionListeners(ctx, p.followedSelection()); selCmd != nil {
		cmds = append(cmds, selCmd)
	}
	switch len(cmds) {
	case 0:
		return nil
	case 1:
		return cmds[0]
	default:
		return tea.Batch(cmds...)
	}
}

func (p *Panel) ensureActiveWidget(ctx context.Context) PanelWidget {
	return p.ensureWidget(ctx, p.mode)
}

func (p *Panel) ensureWidget(ctx context.Context, mode PanelViewMode) PanelWidget {
	if p.widgets == nil {
		p.widgets = make(map[PanelViewMode]PanelWidget)
	}
	if widget, ok := p.widgets[mode]; ok && widget != nil {
		return widget
	}
	factory := p.widgetFactories[mode]
	if factory == nil && mode == PanelModeList {
		factory = func(panel *Panel) panelcontent.Widget {
			return listwidget.New(panel.listWidgetDeps())
		}
	}
	if factory == nil {
		return nil
	}
	widget := factory(p)
	if widget == nil {
		return nil
	}
	p.widgets[mode] = widget
	p.forwardSizeToWidget(ctx, panelcontent.Size{Width: p.width, Height: p.height})
	return widget
}

func (p *Panel) widgetCursor(ctx context.Context) *tea.Cursor {
	if widget := p.ensureActiveWidget(ctx); widget != nil {
		if cp, ok := widget.(interface{ Cursor() *tea.Cursor }); ok {
			return cp.Cursor()
		}
	}
	return nil
}

// Mode returns the currently active view mode.
func (p *Panel) Mode() PanelViewMode { return p.mode }

// AvailableModes reports registered modes in deterministic order.
func (p *Panel) AvailableModes() []PanelViewMode {
	order := PanelModeOrder()
	result := make([]PanelViewMode, 0, len(order))
	for _, mode := range order {
		if p.widgetFactories == nil {
			if mode == PanelModeList {
				result = append(result, mode)
			}
			continue
		}
		if _, ok := p.widgetFactories[mode]; ok {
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
		lw.SetResourceViewOptions(showNonEmpty, order)
	}
}

// ResourceViewOptions returns current per-panel options.
func (p *Panel) ResourceViewOptions() (bool, string) {
	if lw := p.accessorListWidget(); lw != nil {
		return lw.ResourceViewOptions()
	}
	return false, "favorites"
}

// ResetSelectionTop moves the cursor to the top and resets scrolling.
func (p *Panel) ResetSelectionTop(ctx context.Context) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.ResetSelection(ctx)
	}
	p.widgetSelectionChanged(ctx, panelcontent.Selection{ID: p.currentSelectionID(ctx), Path: p.currentPath})
}

// SetFolder enables folder-backed rendering using the new navigation package.
// This does not alter legacy behaviors beyond rendering headers/rows from the
// folder for preview purposes. Selection/enter logic remains unchanged.
func (p *Panel) SetFolder(ctx context.Context, f models.Folder, hasBack bool) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.SetFolder(ctx, f, hasBack)
	}
	p.invalidateRenderCache()
	p.widgetSelectionChanged(ctx, panelcontent.Selection{ID: p.currentSelectionID(ctx), Path: p.currentPath, Force: true})
}

// UseFolder toggles folder-backed rendering.
func (p *Panel) UseFolder(ctx context.Context, on bool) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.UseFolder(on)
	}
	p.invalidateRenderCache()
	p.widgetSelectionChanged(ctx, panelcontent.Selection{ID: p.lastSelectionID, Path: p.currentPath})
}

// ClearFolder disables folder-backed rendering and clears current folder.
func (p *Panel) ClearFolder(ctx context.Context) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.ClearFolder()
	}
	p.invalidateRenderCache()
	p.widgetSelectionChanged(ctx, panelcontent.Selection{ID: "", Path: p.currentPath})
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
		lw.SetColumnsMode(ctx, mode)
	}
}

// ColumnsMode returns the current columns mode label.
func (p *Panel) ColumnsMode() string {
	if lw := p.accessorListWidget(); lw != nil {
		return lw.ColumnsMode()
	}
	return "normal"
}

// SetObjectOrder updates object list ordering mode.
func (p *Panel) SetObjectOrder(ctx context.Context, order string) {
	p.invalidateRenderCache()
	if lw := p.listWidget(ctx); lw != nil {
		lw.SetObjectOrder(ctx, order)
	}
}

func (p *Panel) ObjectOrder() string {
	if lw := p.accessorListWidget(); lw != nil {
		return lw.ObjectOrder()
	}
	return "name"
}

// SetNamespaceGrouping groups object lists across namespaces by namespace
// (on) or sorts all their rows as one list.
func (p *Panel) SetNamespaceGrouping(ctx context.Context, on bool) {
	p.invalidateRenderCache()
	if lw := p.listWidget(ctx); lw != nil {
		lw.SetNamespaceGrouping(ctx, on)
	}
}

// NamespaceGrouping returns the panel's namespace grouping and whether the
// shown list spans namespaces, so the grouping applies to it.
func (p *Panel) NamespaceGrouping() (on, applies bool) {
	if lw := p.accessorListWidget(); lw != nil {
		on, applies = lw.NamespaceGrouping()
		return on, applies && p.mode == PanelModeList
	}
	return true, false
}

// SortState returns the columns of the shown object list and the order it
// is sorted by. ok is false when the panel shows no sortable list.
func (p *Panel) SortState(ctx context.Context) (listwidget.SortState, bool) {
	if p.mode != PanelModeList {
		return listwidget.SortState{}, false
	}
	if lw := p.listWidget(ctx); lw != nil {
		return lw.SortState()
	}
	return listwidget.SortState{}, false
}

// HasInteractiveCommand reports whether the active command widget is interactive.
func (p *Panel) HasInteractiveCommand() bool {
	return p.mode == PanelModeCommand && p.commandInteractive
}

// HasCommandFocus reports whether the command widget currently holds keyboard focus.
func (p *Panel) HasCommandFocus() bool {
	return p.mode == PanelModeCommand && p.commandFocused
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
	if p.commandFocused == focused {
		return nil
	}
	p.commandFocused = focused
	p.invalidateRenderCache()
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
	p.notifySelectionObservers(ctx, panelcontent.Selection{ID: id, Path: p.currentPath})
}

// SelectRowIDs marks multiple rows as selected and focuses the first match.
func (p *Panel) SelectRowIDs(ctx context.Context, ids []string) {
	if lw := p.listWidget(ctx); lw != nil {
		lw.SelectRowIDs(ctx, ids)
	}
	if len(ids) > 0 {
		p.notifySelectionObservers(ctx, panelcontent.Selection{ID: ids[0], Path: p.currentPath})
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
	p.applyPendingQuickSearch(ctx)
	// widgetSelectionChanged reads the row from the list itself: a row
	// this panel followed from the other one is not the list's.
	p.widgetSelectionChanged(ctx, panelcontent.Selection{
		ID:    p.currentSelectionID(ctx),
		Path:  p.currentPath,
		Force: true,
	})
}

// NotifySelection explicitly broadcasts a selection change to widgets. The
// returned command loads the active widget's new content in the background.
func (p *Panel) NotifySelection(ctx context.Context, sel panelcontent.Selection) tea.Cmd {
	if sel.Path == "" {
		sel.Path = p.currentPath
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
	if followerMode(p.mode) {
		var origin followOrigin
		if p.followRule != nil {
			var keep bool
			if origin, keep = p.followRule(sel); keep {
				ctrllog.FromContext(ctx).WithName("panel").Info("follower keeps what it shows", "panel", p.title, "mode", p.mode, "selectionID", sel.ID)
				return nil
			}
		}
		p.follow(sel.Item, sel.Source, origin)
	}
	if sel.ID != "" {
		p.lastSelectionID = sel.ID
	}
	p.invalidateRenderCache()
	ctrllog.FromContext(ctx).WithName("panel").Info("notify selection", "panel", p.title, "mode", p.mode, "selectionID", sel.ID, "force", sel.Force, "hasItem", sel.Item != nil)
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

// DeliverBackground hands the result of background work to every widget of
// the panel, active or not; each widget takes only its own results.
func (p *Panel) DeliverBackground(ctx context.Context, msg panelcontent.BackgroundMsg) tea.Cmd {
	var cmds []tea.Cmd
	for _, widget := range p.widgets {
		if widget == nil {
			continue
		}
		if cmd, handled := widget.Update(ctx, msg); handled {
			p.invalidateRenderCache()
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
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
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		cmd := p.applyFrameSize(ctx, ws.Width, ws.Height)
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
	if widget := p.ensureActiveWidget(ctx); widget != nil {
		if cmd, handled := widget.Update(ctx, msg); handled {
			p.invalidateRenderCache()
			return p, p.stampOrigin(cmd)
		}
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

	info := p.frameInfo(ctx, p.width)
	header := p.renderHeader(info.Breadcrumb, info.HeaderStatus)
	content := viewString(p.renderContent(ctx))
	cursor := p.widgetCursor(ctx)
	footer := p.renderFooter(ctx, info.SuppressFooter)

	if footer == "" {
		view := tea.NewView(lipgloss.JoinVertical(
			lipgloss.Left,
			header,
			content,
		))
		view.Cursor = cursor
		return view
	}

	view := tea.NewView(lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		content,
		footer,
	))
	view.Cursor = cursor
	return view
}

// Render draws the fully framed panel, including optional footer, using the provided dimensions.
func (p *Panel) Render(ctx context.Context, width, height int, focused bool) string {
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}
	if p.renderCacheMatches(width, height, focused) {
		return p.renderCache
	}
	p.frameWidth = width
	p.frameHeight = height

	size, _ := p.FrameContentSize(ctx, width, height)
	if size.Width <= 0 {
		size.Width = 1
	}
	if size.Height <= 0 {
		size.Height = 1
	}
	p.width = size.Width
	p.height = size.Height

	info := p.frameInfo(ctx, size.Width)
	footerContent := p.renderFooterWithWidth(ctx, info.SuppressFooter, size.Width)
	footerFrame, footerHeight := p.renderFramedFooter(footerContent, width)
	if info.SuppressFooter {
		footerFrame = ""
		footerHeight = 0
	}
	if footerHeight >= height {
		footerFrame = ""
		footerHeight = 0
	}
	frameHeight := max(2, height-footerHeight)
	contentHeight := max(1, frameHeight-2)
	if contentHeight != p.height {
		p.height = contentHeight
		p.invalidateRenderCache()
	}

	title := info.Breadcrumb
	if title == "" {
		title = p.currentPath
	}
	contentView := p.renderContentFocused(ctx, focused)
	frame := p.renderFrame(viewString(contentView), info, title, width, frameHeight, focused, footerFrame != "")
	if footerFrame != "" {
		footerFrame = p.attachFooterStatus(footerFrame, info, width)
	}
	if footerFrame != "" {
		p.renderCache = lipgloss.JoinVertical(lipgloss.Top, frame, footerFrame)
	} else {
		p.renderCache = frame
	}
	p.renderCacheWidth = width
	p.renderCacheHeight = height
	p.renderCacheFocused = focused
	p.renderCacheValid = true
	return p.renderCache
}

// GetCurrentPath returns the current path for breadcrumbs
func (p *Panel) GetCurrentPath() string {
	return p.currentPath
}

// SetCurrentPath sets the breadcrumb path (absolute, leading slash) for this panel.
// The App is responsible for computing the path via the navigator.
func (p *Panel) SetCurrentPath(path string) {
	if p.currentPath == path {
		return
	}
	p.currentPath = path
	p.invalidateRenderCache()
}

func (p *Panel) frameInfo(ctx context.Context, width int) panelcontent.FrameInfo {
	if p.freeze != nil {
		return p.decorateFrame(p.freeze.info)
	}
	return p.decorateFrame(p.widgetFrameInfo(ctx, width))
}

// widgetFrameInfo is the frame the active widget asks for.
func (p *Panel) widgetFrameInfo(ctx context.Context, width int) panelcontent.FrameInfo {
	info := panelcontent.FrameInfo{
		Breadcrumb: p.currentPath,
	}
	if widget := p.ensureActiveWidget(ctx); widget != nil {
		if provider, ok := widget.(panelcontent.FrameInfoProvider); ok {
			wi := provider.FrameInfo(ctx, panelcontent.FrameInfoRequest{Width: width})
			if wi.Breadcrumb != "" {
				info.Breadcrumb = wi.Breadcrumb
			}
			info.HeaderStatus = wi.HeaderStatus
			info.FooterStatus = wi.FooterStatus
			info.Alert = wi.Alert
			info.TopIndicator = wi.TopIndicator
			info.BottomIndicator = wi.BottomIndicator
			if wi.SuppressFooter {
				info.SuppressFooter = true
			}
		}
	}
	return info
}

// renderHeader renders the panel header
func (p *Panel) renderHeader(breadcrumb, status string) string {
	if breadcrumb == "" {
		breadcrumb = "/"
	}
	headerStyle := uistyles.PanelHeaderStyle.
		Width(p.width).
		Height(1)

	left := p.ellipsizePath(breadcrumb, p.width)
	if status == "" {
		return headerStyle.Align(lipgloss.Left).Render(left)
	}

	statusWidth := lipgloss.Width(status)
	if statusWidth >= p.width {
		status = truncateToWidth(status, p.width-1)
		statusWidth = lipgloss.Width(status)
	}
	if statusWidth < 0 {
		statusWidth = 0
	}
	available := max(p.width-statusWidth-1, 0)
	left = p.ellipsizePath(breadcrumb, available)
	padding := max(p.width-lipgloss.Width(left)-statusWidth, 1)
	line := left + strings.Repeat(" ", padding) + status
	return headerStyle.Render(line)
}

// ellipsizePath shortens long breadcrumbs from the left by components, prefixing with "...".
func (p *Panel) ellipsizePath(path string, width int) string {
	if len(path) <= width {
		return path
	}
	if width <= 3 {
		return "..."
	}
	parts := strings.Split(path, "/")
	// Ensure leading slash does not create empty segments
	filtered := make([]string, 0, len(parts))
	for i, seg := range parts {
		if i == 0 {
			continue
		} // skip leading empty from split
		if seg != "" {
			filtered = append(filtered, seg)
		}
	}
	// Rebuild from right until fits
	acc := ""
	for _, f := range slices.Backward(filtered) {
		candidate := "/" + f + acc
		if len(candidate)+3 > width {
			break
		}
		acc = candidate
	}
	if acc == "" {
		return "..."
	}
	return "..." + acc
}

// renderContent renders the panel content
func (p *Panel) renderContent(ctx context.Context) tea.View {
	return p.renderContentFocused(ctx, false)
}

// renderContentFocused renders the panel content with focus state
func (p *Panel) renderContentFocused(ctx context.Context, isFocused bool) tea.View {
	if p.freeze != nil {
		return tea.NewView(p.frozenView(p.width, p.height))
	}
	if widget := p.ensureActiveWidget(ctx); widget != nil {
		return widget.View(ctx, panelcontent.Frame{
			Size:    panelcontent.Size{Width: p.width, Height: p.height},
			Focused: isFocused,
		})
	}
	return tea.NewView("")
}

func (p *Panel) renderFooter(ctx context.Context, suppress bool) string {
	return p.renderFooterWithWidth(ctx, suppress, p.width)
}

// renderFooterWithWidth renders the widget's footer. The footer status is
// rendered on the frame, so it is not repeated here.
func (p *Panel) renderFooterWithWidth(ctx context.Context, suppress bool, width int) string {
	if suppress {
		return ""
	}
	renderedFooter := ""
	if widget := p.ensureActiveWidget(ctx); widget != nil {
		if fp, ok := widget.(panelcontent.FooterProvider); ok {
			renderedFooter = fp.Footer(ctx, width)
		}
	}
	if p.search.active && p.search.hidden != nil && renderedFooter != "" {
		// The details line says what Enter opens: the type quick search
		// found, not the row under the cursor.
		renderedFooter = p.search.hidden.note()
	}
	if strings.TrimSpace(renderedFooter) == "" {
		return ""
	}
	lines := strings.Split(strings.TrimRight(renderedFooter, "\n"), "\n")
	if len(lines) == 0 {
		lines = []string{""}
	}
	styled := make([]string, len(lines))
	for i, line := range lines {
		text := line
		if lipgloss.Width(text) > width {
			text = truncateToWidth(text, width)
		}
		style := uistyles.PanelFooterStyle.
			Width(width).
			Height(1)
		styled[i] = style.Align(lipgloss.Left).Render(text)
	}
	return strings.Join(styled, "\n")
}

func (p *Panel) renderFramedFooter(content string, width int) (string, int) {
	if strings.TrimSpace(content) == "" {
		return "", 0
	}
	frame := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderTop(false).
		BorderForeground(p.frameColor()).
		BorderBackground(uistyles.Current().Background).
		Background(uistyles.Current().Background).
		Foreground(uistyles.Current().Foreground).
		Width(width).
		Render(content)
	return frame, lipgloss.Height(frame)
}

// attachFooterStatus writes the status and view mode into the bottom border of
// the footer, where Midnight Commander shows its free-space summary.
func (p *Panel) attachFooterStatus(footer string, info panelcontent.FrameInfo, width int) string {
	lines := strings.Split(footer, "\n")
	borderStyle := lipgloss.NewStyle().
		BorderForeground(p.frameColor()).
		BorderBackground(uistyles.Current().Background)
	statusInfo := info
	statusInfo.BottomIndicator = ""
	lines[len(lines)-1] = p.composeBottomBorder(lipgloss.NormalBorder(), borderStyle, statusInfo, width, modeLabel(p.mode))
	return strings.Join(lines, "\n")
}

// FrameContentSize computes the content rectangle and footer height for the given frame.
func (p *Panel) FrameContentSize(ctx context.Context, frameWidth, frameHeight int) (panelcontent.Size, int) {
	if frameWidth <= 0 {
		frameWidth = 1
	}
	if frameHeight <= 0 {
		frameHeight = 1
	}
	contentWidth := max(1, frameWidth-2)
	info := p.frameInfo(ctx, contentWidth)
	footerContent := p.renderFooterWithWidth(ctx, info.SuppressFooter, contentWidth)
	footerFrame, footerHeight := p.renderFramedFooter(footerContent, frameWidth)
	if info.SuppressFooter || footerFrame == "" {
		footerHeight = 0
	}
	contentHeight := max(1, frameHeight-footerHeight-2)
	return panelcontent.Size{Width: contentWidth, Height: contentHeight}, footerHeight
}

func (p *Panel) applyFrameSize(ctx context.Context, frameWidth, frameHeight int) tea.Cmd {
	if frameWidth <= 0 {
		p.frameWidth = 0
		p.frameHeight = 0
		p.width = 0
		p.height = 0
		p.invalidateRenderCache()
		return nil
	}
	if frameHeight <= 0 {
		p.frameWidth = 0
		p.frameHeight = 0
		p.width = 0
		p.height = 0
		p.invalidateRenderCache()
		return nil
	}
	size, _ := p.FrameContentSize(ctx, frameWidth, frameHeight)
	changed := frameWidth != p.frameWidth || frameHeight != p.frameHeight || size.Width != p.width || size.Height != p.height
	p.frameWidth = frameWidth
	p.frameHeight = frameHeight
	p.width = size.Width
	p.height = size.Height
	if changed {
		p.invalidateRenderCache()
	}
	return p.forwardSizeToWidget(ctx, size)
}

func (p *Panel) forwardSizeToWidget(ctx context.Context, size panelcontent.Size) tea.Cmd {
	if size.Width <= 0 || size.Height <= 0 {
		return nil
	}
	widget := p.ensureActiveWidget(ctx)
	if widget == nil {
		return nil
	}
	if cmd, handled := widget.Update(ctx, tea.WindowSizeMsg{Width: size.Width, Height: size.Height}); handled {
		return cmd
	}
	return nil
}

func (p *Panel) renderFrame(content string, info panelcontent.FrameInfo, title string, width, height int, focused, hasFooter bool) string {
	if title == "" {
		title = "/"
	}

	pal := uistyles.Current()
	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(p.frameColor()).
		BorderBackground(pal.Background).
		Background(pal.Background).
		Width(width).
		Height(height)
	if p.commandFocused {
		boxStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(uistyles.ColorDarkGrey)).
			BorderBackground(lipgloss.Color(uistyles.ColorModalBg)).
			Background(lipgloss.Color(uistyles.ColorModalBg)).
			Width(width).
			Height(height)
	}

	var labelStyle lipgloss.Style
	if focused {
		labelStyle = lipgloss.NewStyle().
			Foreground(pal.TitleForeground).
			Background(pal.TitleBackground).
			Padding(0, 1)
	} else {
		labelStyle = lipgloss.NewStyle().
			Foreground(pal.Foreground).
			Background(pal.Background).
			Padding(0, 1)
	}
	if p.commandFocused {
		labelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(uistyles.ColorBlack)).
			Background(lipgloss.Color(uistyles.ColorModalBg)).
			Padding(0, 1).
			Bold(true)
	}

	border := boxStyle.GetBorderStyle()
	topBorderStyler := lipgloss.NewStyle().
		Foreground(boxStyle.GetBorderTopForeground()).
		Background(boxStyle.GetBorderTopBackground()).
		Render

	topLeft := topBorderStyler(border.TopLeft)
	topRight := topBorderStyler(border.TopRight)

	topIndicatorGlyph := indicatorGlyph(info.TopIndicator, border.Top)
	topIndicator := topBorderStyler(topIndicatorGlyph)
	availableSpace := width - lipgloss.Width(topLeft+topRight)
	indicatorWidth := lipgloss.Width(topIndicator)
	availableForLabel := max(0, availableSpace-indicatorWidth)
	// The path keeps its width, up to a third of the border, beside an
	// alert.
	pathRoom := min(lipgloss.Width(labelStyle.Render(title))+1, availableForLabel/3)
	alert := renderFrameAlert(info.Alert, topBorderStyler(border.Top), availableForLabel-pathRoom)
	availableForLabel -= lipgloss.Width(alert)
	hint := ""
	if p.fullWidth {
		hint = renderFullWidthHint(topBorderStyler(border.Top), availableForLabel-pathRoom)
		availableForLabel -= lipgloss.Width(hint)
	}
	// The mark belongs to the list the path names, so other modes leave it
	// out.
	mark := ""
	if p.mode == PanelModeList {
		mark = renderTypeMark(p.typeMark, topBorderStyler(border.Top), availableForLabel)
		availableForLabel -= lipgloss.Width(mark)
	}
	title = p.ellipsizeBreadcrumbTitle(labelStyle, title, availableForLabel)
	renderedLabel := labelStyle.Render(title)
	labelWidth := lipgloss.Width(renderedLabel)
	// Like Midnight Commander, the path sits at the left edge of the top
	// border, one line glyph away from the corner.
	gapWidth := max(0, availableForLabel-labelWidth)
	leftGapWidth := min(1, gapWidth)
	rightGapWidth := gapWidth - leftGapWidth
	leftGap := topBorderStyler(strings.Repeat(border.Top, leftGapWidth))
	rightGap := topBorderStyler(strings.Repeat(border.Top, rightGapWidth))
	top := topLeft + leftGap + renderedLabel + rightGap + hint + alert + mark + topIndicator + topRight

	bottomView := boxStyle.
		BorderTop(false).
		Width(width).
		Height(height - 1).
		Render(content)

	lines := strings.Split(bottomView, "\n")
	if len(lines) == 0 {
		lines = []string{""}
	}

	// Adjust bottom corners only when a footer is attached.
	if hasFooter {
		border.BottomLeft = "├"
		border.BottomRight = "┤"
	}

	// With a footer the status moves to the footer's bottom border (see
	// attachFooterStatus), so the separator above the footer stays a plain line.
	bottomInfo, mode := info, modeLabel(p.mode)
	if hasFooter {
		bottomInfo.FooterStatus = ""
		mode = ""
	}
	lines[len(lines)-1] = p.composeBottomBorder(border, boxStyle, bottomInfo, width, mode)

	frame := top + "\n" + strings.Join(lines, "\n")

	return frame
}

func (p *Panel) composeBottomBorder(border lipgloss.Border, boxStyle lipgloss.Style, info panelcontent.FrameInfo, width int, mode string) string {
	borderStyle := lipgloss.NewStyle().
		Foreground(boxStyle.GetBorderBottomForeground()).
		Background(boxStyle.GetBorderBottomBackground())
	left := borderStyle.Render(border.BottomLeft)
	right := borderStyle.Render(border.BottomRight)
	connector := borderStyle.Render(border.Bottom)
	connectorWidth := lipgloss.Width(connector)
	indicator := borderStyle.Render(indicatorGlyph(info.BottomIndicator, border.Bottom))
	leftWidth := lipgloss.Width(left)
	rightWidth := lipgloss.Width(right)
	indicatorWidth := lipgloss.Width(indicator)
	contentWidth := max(width-leftWidth-rightWidth-indicatorWidth-connectorWidth, 0)
	statusText := bottomStatusText(info.FooterStatus, mode)
	// The scope goes on the outermost bottom border only: the one that also
	// carries the mode label.
	if strings.TrimSpace(mode) != "" && p.search.active {
		room := contentWidth / 2
		if p.search.hidden != nil {
			// The reason matters more than the status while it shows.
			room = contentWidth
		}
		label := renderQuickSearch(p.search.text, p.search.hidden, borderStyle.Render(border.Bottom), room)
		p.scopeHits = scopeHits{}
		left += label
		contentWidth -= lipgloss.Width(label)
	} else if strings.TrimSpace(mode) != "" {
		var tint color.Color
		if c, ok := p.contextTint(); ok && !p.commandFocused {
			tint = c
		}
		labels, hits := p.scopeLabels(borderStyle.Render(border.Bottom), leftWidth, contentWidth, statusText, tint)
		p.scopeHits = hits
		left += labels
		contentWidth -= lipgloss.Width(labels)
	}

	text := ""
	// A status cut below a few columns ("D…") says nothing; the line is
	// drawn instead.
	if statusText != "" && contentWidth >= 6 {
		text = " " + ansi.Truncate(statusText, contentWidth-2, "…") + " "
	}
	renderedText := ""
	textWidth := 0
	if text != "" {
		style := uistyles.PanelFooterStyle
		if p.commandFocused {
			style = style.
				Background(lipgloss.Color(uistyles.ColorModalBg)).
				Foreground(lipgloss.Color(uistyles.ColorBlack))
		}
		renderedText = style.Render(text)
		textWidth = lipgloss.Width(renderedText)
	}
	fillerWidth := max(contentWidth-textWidth, 0)
	filler := ""
	if fillerWidth > 0 {
		filler = borderStyle.Render(strings.Repeat(border.Bottom, fillerWidth))
	}

	return left + filler + renderedText + connector + indicator + right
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

// typeMarkStyle draws the "outside" mark of a type the profile leaves out
// as text in the namespace color: a solid block would merge with the menu
// bar right above the top border.
func typeMarkStyle() lipgloss.Style {
	pal := uistyles.Current()
	return lipgloss.NewStyle().Background(pal.Background).Foreground(pal.Namespace).Bold(true)
}

// renderTypeMark is the type mark at the right end of the top border,
// followed by one border glyph, in room columns shared with the path. It
// takes at most half of them and is left out rather than cut: "outside W…"
// would read as something else.
func renderTypeMark(mark, dash string, room int) string {
	if mark == "" {
		return ""
	}
	text := " " + mark + " "
	if lipgloss.Width(text)+lipgloss.Width(dash) > room/2 {
		return ""
	}
	return typeMarkStyle().Render(text) + dash
}

// renderFrameAlert is the first of the forms of a frame's alert that fits
// in room columns at the right end of the top border, followed by one
// border glyph, in the red of the dialogs that change the cluster. A form
// is drawn whole or not at all.
func renderFrameAlert(forms []string, dash string, room int) string {
	style := lipgloss.NewStyle().
		Background(lipgloss.Color(uistyles.ColorDangerBg)).
		Foreground(lipgloss.Color(uistyles.ColorDangerFg)).
		Bold(true)
	for _, form := range forms {
		text := " " + form + " "
		if form != "" && lipgloss.Width(text)+lipgloss.Width(dash) <= room {
			return style.Render(text) + dash
		}
	}
	return ""
}

// SetTypeMark sets the "outside" mark of the top border; "" removes it.
func (p *Panel) SetTypeMark(mark string) {
	if p.typeMark == mark {
		return
	}
	p.typeMark = mark
	p.invalidateRenderCache()
}

// minStatusRoom is the room the labels on the left of a bottom border leave
// for the status on the right ("3/9 • 100% • List"), so a cut status still
// says something.
const minStatusRoom = 10

// bottomStatusText joins the footer status and the mode label of a bottom
// border: "3/9 • 100% • List".
func bottomStatusText(status, mode string) string {
	var parts []string
	for _, s := range []string{status, mode} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " • ")
}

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

func indicatorGlyph(indicator, fallback string) string {
	switch strings.TrimSpace(indicator) {
	case "^":
		return "▲"
	case "v":
		return "▼"
	case "":
		return fallback
	default:
		return indicator
	}
}

func (p *Panel) ellipsizeBreadcrumbTitle(labelStyle lipgloss.Style, title string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(labelStyle.Render(title)) <= maxWidth {
		return title
	}
	if lipgloss.Width(labelStyle.Render("...")) > maxWidth {
		return "..."
	}
	parts := strings.Split(title, "/")
	segs := make([]string, 0, len(parts))
	for _, seg := range parts {
		if seg != "" {
			segs = append(segs, seg)
		}
	}
	acc := ""
	for _, seg := range slices.Backward(segs) {
		candidate := "/" + seg + acc
		test := "..." + candidate
		if lipgloss.Width(labelStyle.Render(test)) > maxWidth {
			break
		}
		acc = candidate
	}
	if acc == "" {
		// Not even the last segment fits: cut it, or a title that is no
		// path ("Info: kind-kc-demo: shop"), at the end, so it still says
		// what the panel shows.
		room := maxWidth - lipgloss.Width(labelStyle.Render(""))
		if len(segs) > 1 || strings.HasPrefix(title, "/") {
			return "..." + ansi.Truncate("/"+segs[len(segs)-1], room-3, "…")
		}
		return ansi.Truncate(title, room, "…")
	}
	return "..." + acc
}

func truncateToWidth(s string, maxWidth int) string {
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
	if followerMode(p.mode) {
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
	sel := panelcontent.Selection{Path: p.currentPath}
	if p.lastSelectionID != "" {
		sel.ID = p.lastSelectionID
	}
	if followerMode(p.mode) {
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
		sel.Path = p.currentPath
	}
	follower := followerMode(p.mode)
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
	if followerMode(p.mode) {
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
