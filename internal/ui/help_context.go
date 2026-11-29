package ui

import (
	"context"
	"reflect"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/help"
	"github.com/stokaro/kc/internal/models"
	tuihelp "github.com/stokaro/kc/tui/help"
)

// F1 opens the help page of what has focus, as in mc: the dialog on top,
// else the panel's mode, else the row under the cursor or the folder the
// panel lists. Where nothing specific applies it opens the index. The maps
// below are the whole mapping; help_context_test.go fails when a dialog,
// a panel mode or a folder type has no entry.

// helpModalName is the help window's own dialog name.
const helpModalName = "help"

// modalHelpPages maps each registered dialog name to its page.
var modalHelpPages = map[string]help.ID{
	"view_options":             help.PanelOptions,
	"viewer_options":           help.ViewerOptions,
	"namespace_create":         help.NamespaceCreate,
	"delete_confirm":           help.Delete,
	"copy_local":               help.Copy,
	transferModalKey:           help.Copy,
	"yaml_viewer":              help.Viewer,
	"logs_viewer":              help.LogsViewer,
	"command_menu":             help.CustomCommands,
	commandPromptModal:         help.CustomCommands,
	commandConfirmModal:        help.CustomCommands,
	"confirm_action":           help.Confirm,
	quitModal:                  help.Confirm,
	attachModal:                help.Shell,
	editResultModal:            help.Panels,
	configFileModal:            help.ConfigFile,
	"context_picker":           help.ContextNamespace,
	"namespace_picker":         help.ContextNamespace,
	diagnosticStopModal:        help.Diagnostics,
	diagnosticReportModal:      help.Diagnostics,
	hotlistModalKey:            help.Hotlist,
	typeCatalogModalKey:        help.ResourceTypes,
	visibilityEditorModalKey:   help.ResourceVisibility,
	visibilitySaveModalKey:     help.ResourceVisibility,
	visibilityProfilesModalKey: help.ResourceVisibility,
	viewNameModalKey:           help.Hotlist,
	historyModalKey:            help.History,
	logsFieldsModalName:        help.LogsFields,
	logsFilterModalName:        help.LogsFilter,
	logsSourcesModalName:       help.LogsSources,
	nodeMenuModal:              help.NodeActions,
	nodeOptionsModal:           help.NodeActions,
	nodeConfirmModal:           help.NodeActions,
	nodeDrainModal:             help.NodeActions,
	rowFilterModal:             help.RowFilter,
	markGroupModal:             help.Panels,
	portForwardModal:           help.PortForward,
	workloadInputModal:         help.WorkloadActions,
	workloadPickModal:          help.WorkloadActions,
	workloadConfirmModal:       help.WorkloadActions,
	accessViewModalName:        help.Access,
	windowModalKey:             help.InvestigationWindow,
	metricSourcesModalName:     help.MetricSources,
	"compare_viewer":           help.CompareObjects,
	"compare_context_picker":   help.CompareLists,
	"compare_lists":            help.CompareLists,
	"compare_lists_diff":       help.DiffViewer,
}

// modeHelpPages maps each panel mode to its page.
var modeHelpPages = map[PanelViewMode]help.ID{
	PanelModeList:     help.Panels,
	PanelModeDescribe: help.ModeDescribe,
	PanelModeManifest: help.ModeManifest,
	PanelModeCommand:  help.ModeCommand,
	PanelModeLogs:     help.ModeLogs,
	PanelModeInfo:     help.ModeInfo,
}

// folderHelpPages maps each folder type of internal/models, by type name,
// to the page of a List panel showing it. Plain lists open the panels page.
var folderHelpPages = map[string]help.ID{
	"BaseFolder":                help.Panels,
	"RootFolder":                help.ContextNamespace,
	"ContextRootFolder":         help.Panels,
	"ResourcesFolder":           help.Panels,
	"ClusterResourcesFolder":    help.Panels,
	"NamespacedResourcesFolder": help.Panels,
	"ObjectsFolder":             help.Panels,
	"ClusterObjectsFolder":      help.Panels,
	"NamespacedObjectsFolder":   help.Panels,
	"ChildResourceTypesFolder":  help.Panels,
	"NodeChildFolder":           help.Panels,
	"ConfigMapKeysFolder":       help.Viewer,
	"SecretKeysFolder":          help.Viewer,
	"PodContainersFolder":       help.Panels,
	"PodContainerListFolder":    help.Panels,
	"PodContainerDetailFolder":  help.Panels,
	"PodContainerFSFolder":      help.ContainerFS,
	"LocalDirFolder":            help.LocalFiles,
	"OverviewFolder":            help.Overview,
	"OverviewTargetsFolder":     help.Overview,
	"overviewFindingsFolder":    help.Attention, // or quiet checks, by path
	"RelatedObjectsFolder":      help.Related,   // or diagnosis, by kind
	"TimelineFolder":            help.Timeline,
	"ObjectEventsFolder":        help.ObjectEvents,
	"HelmReleasesFolder":        help.Helm,
	"HelmReleaseFolder":         help.Helm,
	"HelmHistoryFolder":         help.Helm,
	"HelmResourcesFolder":       help.Helm,
	"PortForwardsFolder":        help.PortForward,
	"ExplainFolder":             help.Explain,
	"NetworkPolicyPairFolder":   help.NetworkPolicy,
}

// quietChecksSuffix ends the path segment of a section's quiet checks.
const quietChecksSuffix = " quiet checks"

// rowHelpPages maps the last path segment of a row that enters a special
// folder to that folder's page: F1 on "/diagnosis" explains the diagnosis.
var rowHelpPages = map[string]help.ID{
	"attention":                    help.Attention,
	"overview":                     help.Overview,
	models.DiagnosisSegment:        help.Diagnosis,
	models.TimelineSegment:         help.Timeline,
	models.OwnersSegment:           help.Related,
	models.UsedBySegment:           help.Related,
	models.DependsOnSegment:        help.Related,
	models.PortForwardsPathSegment: help.PortForward,
}

// modalHelpPage returns the page of the dialog registered as name.
func modalHelpPage(name string) help.ID {
	if name == helpModalName {
		return ""
	}
	if page, ok := modalHelpPages[name]; ok {
		return page
	}
	return help.Index
}

// folderHelpPage returns the page of a List panel showing folder.
func folderHelpPage(folder models.Folder) help.ID {
	if folder == nil {
		return help.Panels
	}
	if f, ok := folder.(*models.RelatedObjectsFolder); ok {
		switch f.Kind() {
		case models.RelatedDiagnosis:
			return help.Diagnosis
		case models.RelatedRollout:
			return help.Rollout
		}
		return help.Related
	}
	t := reflect.TypeOf(folder)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	page, ok := folderHelpPages[t.Name()]
	if !ok {
		return help.Panels
	}
	if page == help.Attention {
		if p := folder.Path(); len(p) > 0 && strings.HasSuffix(p[len(p)-1], quietChecksSuffix) {
			return help.QuietChecks
		}
	}
	return page
}

// rowHelpPage returns the page of a row that is more than an object: the
// entry of a special folder or a logs row. It reports false for others.
func rowHelpPage(item models.Item) (help.ID, bool) {
	switch item.(type) {
	case nil:
		return "", false
	case *models.WorkloadLogItem:
		return help.LogsViewer, true
	case models.ObjectItem:
		return "", false // an object named "timeline" is just an object
	}
	if r, ok := item.(interface{ ID() string }); ok {
		switch r.ID() {
		case models.OverviewRowID:
			return help.Overview, true
		case models.OtherTypesRowID:
			return help.ResourceTypes, true
		}
	}
	p := item.Path()
	if len(p) == 0 {
		return "", false
	}
	last := p[len(p)-1]
	if strings.HasSuffix(last, quietChecksSuffix) {
		return help.QuietChecks, true
	}
	page, ok := rowHelpPages[last]
	return page, ok
}

// panelHelpPage returns the page for F1 in panel.
func (a *App) panelHelpPage(panel *Panel) help.ID {
	if panel == nil {
		return help.Index
	}
	if panel.Mode() != PanelModeList {
		if page, ok := modeHelpPages[panel.Mode()]; ok {
			return page
		}
		return help.Index
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	if item, ok := panel.SelectedNavItem(ctx); ok {
		if page, ok := rowHelpPage(item); ok {
			return page
		}
	}
	return folderHelpPage(panel.Folder())
}

// showPanelHelp opens the page for the active panel.
func (a *App) showPanelHelp(panel *Panel) tea.Cmd {
	return a.showHelp(a.panelHelpPage(panel))
}

// showHelp opens page in the help window over whatever is on the screen.
// The dialogs below stay open and keep their state; closing the help
// returns to them.
func (a *App) showHelp(page help.ID) tea.Cmd {
	if a.helpViewer == nil {
		return nil
	}
	modal := a.screen.Modals().Window(helpModalName)
	if modal == nil {
		return nil
	}
	if modal.IsVisible() {
		a.helpViewer.Open(page)
		a.invalidateView("help page")
		return nil
	}
	a.helpViewer.Reset(page)
	// A resize sizes the window and takes the background again; a window
	// kept from a larger screen did not fit a smaller one.
	modal.SetRefit(func() {
		modal.SetDimensions(a.screenWidth(), a.screenHeight())
		winW, winH := helpWindowSize(a.screenWidth(), a.screenHeight())
		modal.SetWindowed(winW, winH, a.helpBackdrop())
	})
	modal.Refit()
	a.showModal(helpModalName)
	return nil
}

// helpBackdrop is the screen the help window covers. With dialogs open
// under the help it is the panels without them: the help window covers
// the middle of a dialog, and the strips of it and its shadow left around
// the help read as stale pieces of the screen. Closing the help shows the
// dialog again.
func (a *App) helpBackdrop() string {
	for _, m := range a.screen.Modals().Shown() {
		if m.Name() != helpModalName {
			bg, _ := a.renderMainView()
			return bg
		}
	}
	return a.screenWithoutDialogs()
}

// helpWindowSize returns the help window for a screen: at most
// tuihelp.WindowWidth wide, else the screen less a margin, and most of the
// height.
func helpWindowSize(width, height int) (winW, winH int) {
	winW = min(tuihelp.WindowWidth, width-4)
	if winW < 30 {
		winW = width
	}
	winH = height - 4
	if winH < 10 {
		winH = height - 1
	}
	return max(1, winW), max(1, winH)
}
