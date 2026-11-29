package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	corev1 "k8s.io/api/core/v1"
	metamapper "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	clientcmd "k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	crcache "sigs.k8s.io/controller-runtime/pkg/cache"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/stokaro/kc/internal/access"
	"github.com/stokaro/kc/internal/atomicfile"
	kccluster "github.com/stokaro/kc/internal/cluster"
	"github.com/stokaro/kc/internal/execctx"
	"github.com/stokaro/kc/internal/explain"
	"github.com/stokaro/kc/internal/help"
	"github.com/stokaro/kc/internal/hotlist"
	"github.com/stokaro/kc/internal/investigation"
	models "github.com/stokaro/kc/internal/models"
	navui "github.com/stokaro/kc/internal/navigation"
	"github.com/stokaro/kc/internal/objectaction"
	"github.com/stokaro/kc/internal/portforward"
	"github.com/stokaro/kc/internal/promhistory"
	panelcontent "github.com/stokaro/kc/internal/ui/panelcontent"
	describewidget "github.com/stokaro/kc/internal/ui/panelcontent/describe"
	listwidget "github.com/stokaro/kc/internal/ui/panelcontent/list"
	manifestwidget "github.com/stokaro/kc/internal/ui/panelcontent/manifest"
	"github.com/stokaro/kc/internal/ui/skin"
	"github.com/stokaro/kc/internal/workloadaction"
	"github.com/stokaro/kc/pkg/appconfig"
	describe "github.com/stokaro/kc/pkg/describe"
	"github.com/stokaro/kc/pkg/kubeconfig"
	tuihelp "github.com/stokaro/kc/tui/help"
	"github.com/stokaro/kc/tui/menubar"
	viewpkg "github.com/stokaro/kc/tui/viewer"
)

// EscTimeoutMsg ends the Esc sequence of a dialog when its timeout
// expires. seq numbers the Esc it was started for, so the timeout of an
// earlier Esc leaves a newer one alone. The panels' Esc prefix has its own
// message, escPrefixTimeoutMsg.
type EscTimeoutMsg struct{ seq uint64 }

// FolderDirtyMsg requests an immediate refresh for the given panel.
type FolderDirtyMsg struct {
	PanelIdx int
}

func (a *App) hasApplicableCommands(panel *Panel) bool {
	if panel == nil {
		return false
	}
	if len(a.objectActionsFor(panel).actions) > 0 {
		return true
	}
	if len(a.cfg.Commands) == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	item, conn := a.selectedRow(ctx, panel)
	selected := panel.GetSelectedItems()
	activeNamespace := deriveNamespace(item, selected, panel.namespace(ctx))
	targets := commandTargets(item, selected)
	policy := a.policyFor(conn.name())
	for _, cmd := range a.cfg.Commands {
		if policy.PermitsCommand(cmd.Dangerous) && isCommandApplicableToTargets(cmd, targets, activeNamespace) {
			return true
		}
	}
	return false
}

// DiscoveryRefreshedMsg is emitted when API discovery invalidates; resource folders should refresh.
type DiscoveryRefreshedMsg struct{}

// kubectlEditFinishedMsg notifies that a kubectl edit invocation exited.
// resource names the object for messages (kubectlResourceName); output is
// what kubectl printed after its editor closed.
type kubectlEditFinishedMsg struct {
	err        error
	panelIndex int
	resource   string
	output     []string
}

type namespaceCreatedMsg struct {
	name string
	err  error
}

type commandWatchTickMsg struct {
	PanelIdx int
	Token    int
}

type panelNamespaceChangedMsg struct {
	PanelIdx  int
	Namespace string
}

type restartNamespaceCommandMsg struct {
	PanelIdx  int
	Namespace string
}

type startupIntentMsg struct{}

type cachedView struct {
	view   string
	cursor *tea.Cursor
	valid  bool
}

type resourceDeletedMsg struct {
	target deleteTarget
	err    error
}

type commandExitMsg struct {
	PanelIdx int
	OnExit   appconfig.CommandExitBehavior
}

func (a *App) setCommandWatchInterval(panelIdx int, interval time.Duration) tea.Cmd {
	if panelIdx < 0 || panelIdx > 1 {
		return nil
	}
	a.commandWatchInterval[panelIdx] = interval
	// Invalidate outstanding ticks.
	a.commandWatchToken[panelIdx]++
	if interval <= 0 {
		return nil
	}
	token := a.commandWatchToken[panelIdx]
	return tea.Tick(interval, func(time.Time) tea.Msg {
		return commandWatchTickMsg{PanelIdx: panelIdx, Token: token}
	})
}

func (a *App) scheduleCommandWatch(panelIdx int) tea.Cmd {
	if panelIdx < 0 || panelIdx > 1 {
		return nil
	}
	interval := a.commandWatchInterval[panelIdx]
	a.commandWatchToken[panelIdx]++
	if interval <= 0 {
		return nil
	}
	token := a.commandWatchToken[panelIdx]
	return tea.Tick(interval, func(time.Time) tea.Msg {
		return commandWatchTickMsg{PanelIdx: panelIdx, Token: token}
	})
}

type viewerOptionsTarget interface {
	SetTheme(string)
	Theme() string
	SetWrapMode(bool)
	WrapMode() bool
}

// logOptionsTarget is a viewer whose stream options F2 can change.
type logOptionsTarget interface {
	LogOptions() LogOptions
	SetLogOptions(LogOptions) tea.Cmd
}

// App represents the main application state
type App struct {
	leftPanel    *Panel
	rightPanel   *Panel
	terminal     *Terminal
	execFiles    *execctx.Files // kubeconfigs for subprocesses; see exec_context.go
	modalManager *ModalManager
	width        int
	height       int
	activePanel  int // 0 = left, 1 = right
	showTerminal bool
	allResources []schema.GroupVersionKind
	// escPressed is set while the Esc prefix waits for its key (see
	// armEscPrefix); escSeq numbers the prefixes, so the timeout of an
	// earlier one does not end a newer one.
	escPressed bool
	escSeq     uint64
	// optionHintShown is set once the hint about Option not sending Meta
	// has been shown (see optionMetaHint).
	optionHintShown bool
	// menuBar is the F9 pull-down menu bar (see menu_bar.go).
	menuBar menubar.Bar
	// ctrlXPending is set after C-x, the prefix of mc's two-key commands.
	ctrlXPending bool
	// Data providers
	kubeMgr *kubeconfig.Manager
	clPool  *kccluster.Pool
	// conns are the panels' connections, by panel position; swapPanels
	// swaps them with the panels (docs/adr/0362-independent-panel-contexts.md).
	conns   [2]heldConn
	connSeq uint64
	// switchSeq numbers each panel's context switches; only the newest
	// result of a panel applies.
	switchSeq map[*Panel]uint64
	// setCompareSeq numbers list comparisons; only the newest is shown.
	setCompareSeq     int
	ctx               context.Context
	cancel            context.CancelFunc
	kubectlCtx        string // context plain kubectl uses; see Deps.KubectlContext
	impersonateUser   string
	impersonateUID    string
	impersonateGroups []string
	access            *accessState // access review cache; see access_gate.go
	viewConfig        *ViewConfig
	cfg               *appconfig.Config

	// readOnlyOverride is the --readonly / --write flag; see readonly.go.
	readOnlyOverride ReadOnlyOverride

	// Command watch scheduling
	commandWatchToken    [2]int
	commandWatchInterval [2]time.Duration
	// New navigation (folder-backed) using a Navigator
	leftNav  *navui.Navigator
	rightNav *navui.Navigator
	// Mouse double-click detection
	lastClickTime  time.Time
	lastClickPanel int
	lastClickRowID string
	// Busy spinner state (lightweight, non-intrusive)
	busyActive bool
	busyLabel  string
	busyFrame  int
	busyToken  int
	// Toast notification state (auto-dismiss)
	toastActive bool
	toastText   string
	toastInfo   bool
	toastUntil  time.Time
	// messages are the toasts the message log keeps, oldest first.
	messages []loggedMessage
	// Logger that emits toasts on errors with rate limiting
	toastLogger *ToastLogger

	// execProcess hands the terminal to an external program, such as the
	// editor F4 opens on a local file. Tests replace tea.ExecProcess.
	execProcess func(*exec.Cmd, tea.ExecCallback) tea.Cmd
	// execCommand hands the terminal to a kubectl exec or attach session;
	// nil is tea.Exec. Tests replace it.
	execCommand func(tea.ExecCommand, tea.ExecCallback) tea.Cmd

	// Pins and the investigation window: docs/adr/0187-pin-freeze-window.md.
	pinSignal            chan struct{}
	pinWaiting           bool
	window               investigation.Window
	pendingCmdsMu        sync.Mutex
	pendingCmds          []tea.Cmd
	cfgStore             *appconfig.Store     // ~/.kc/config.yaml; see configStore
	cfgLoadErr           *appconfig.LoadError // the file did not load in full; see configErrorLines
	leftConfig           *appconfig.Config
	rightConfig          *appconfig.Config
	namespaceInput       *NamespaceCreateModel
	deleteConfirm        *DeleteConfirmModel
	copyInput            *CopyToLocalModel
	pendingCopy          *copyRequest
	closeViewer          func() // releases the open F3 viewer's file; see showViewerModal
	pendingDelete        *deleteTarget
	pendingDeleteSet     *deleteSet         // the marked rows the F8 dialog asks about
	deleteImpactSeq      uint64             // numbers the counts of what goes with an F8 target
	deleteImpactCancel   context.CancelFunc // stops the running count
	countImpact          impactCounter      // replaces countDeleteImpact in tests
	lastCopyDir          string
	transfer             *transferJob // the open copy dialog, if any
	transferGen          int
	namespaceCreatePanel int
	// namespaceCreateConn is the connection of that panel when the dialog
	// opened; the namespace goes there or nowhere.
	namespaceCreateConn    *panelConn
	leftPanelWidthPercent  int
	rightPanelWidthPercent int
	leftFolderDirtyCancel  func()
	rightFolderDirtyCancel func()
	viewerOptionsTarget    viewerOptionsTarget
	// Discovery refresh notifications from every connection.
	discoveryCh chan struct{}
	// Recent Bubble Tea messages for idle-loop diagnostics
	msgLog []string
	// Cached views
	mainViewCache         cachedView
	terminalAreaCache     cachedView
	activeCommandSelector *CommandSelectorModel
	commandKeys           commandHotkeys // hotkeys of custom commands; see command_hotkeys.go
	functionBar           *functionBar
	// Namespace auto-navigation state
	// panelScope is each panel's namespace scope (models.AllNamespaces for
	// all). It is kc state; kubeconfig is never changed.
	panelScope        [2]string
	namespaceScopes   namespaceScopes      // namespaces used in this session (issue #56)
	activity          *models.Activity     // pauses background refreshes while a dialog is open
	pendingConfirm    *pendingConfirmation // waits for the red confirmation
	diagnostics       diagnosticRuns       // running diagnostic commands; see diagnostic_command.go
	objectActions     *objectaction.Registry
	nodeShell         *nodeShellSession // open node shell, shown full screen
	nodeShellStarting bool              // a node shell pod is being created
	// dash is the full-screen dashboard, kept after closing for C-x g;
	// promShared joins its identical Prometheus reads.
	dash               *dashboardState
	chartGfx           chartGraphics
	promShared         *promhistory.Shared
	usage              *models.UsageMetrics  // polls metrics.k8s.io for usage columns
	portForwards       *portforward.Registry // forwards of this process, across contexts
	pendingPortForward *models.PortForwardPlan
	namespaceOverride  string
	// contextOverride is the kubeconfig context requested with --context.
	contextOverride string
	// allNamespaces is set by -A: the panels start in models.AllNamespaces.
	allNamespaces          bool
	startupIntent          StartupIntent
	startupIntentScheduled bool
	startupIntentApplied   bool
	// startup is set while kc connects to its start context and the
	// connecting screen is up.
	startup *startup
	// startProblem is why kc started without a connection (no kubeconfig,
	// no client for the start context), shown in the lists and in Info.
	startProblem  listwidget.Notice
	helpViewer    *tuihelp.Viewer
	folderDirtyCh chan FolderDirtyMsg
	// describeRenderers keeps one renderer per connection the panels
	// hold; see describeRendererFor.
	describeRenderers map[string]*describe.Renderer
	// termWritten is the target the shell's kubeconfig was last written
	// for; see ensureTermContext.
	termWritten            string
	readErrCh              chan error // read failures from models, shown as red toasts
	panelNamespace         [2]string
	namespaceCommandTarget [2]string
	// Navigation history per panel (M-y, M-u, M-H) and the hotlist (C-\).
	history      [2]*navui.History
	jumpToken    [2]int
	pendingJumps [2]*pendingJump
	hotlist      []hotlist.Entry
	hotlistPath  string // empty until Init; tests set it
	// hotlistUndo is the hotlist before the last removal or view update,
	// which C-z in the hotlist puts back; nil when there is none.
	hotlistUndo *hotlistUndo
	// panelNavs are the running NavigatePanel walks, one per panel.
	panelNavs   [2]*panelNavigation
	panelNavGen uint64
	// prevLocation is where each panel was before its last NavigatePanel
	// call; cd - goes there.
	prevLocation [2]*PanelPath
	explainDocs  *explain.Loader // OpenAPI v3 documents for M-e, per cluster and group-version
	// relatedCancel cancels the owners, used-by or requires lookup in
	// flight; a new lookup replaces it. See app_related.go.
	relatedCancel context.CancelFunc

	// interrupts is held while kubectl owns the terminal, so the SIGINT
	// of its C-c does not quit kc; see interrupt_gate.go.
	interrupts interruptGate
}

const (
	requestTimeout     = 10 * time.Second
	copyRequestTimeout = 30 * time.Second
	msgLogLimit        = 512
)

var panelWidthPercentOptions = []int{25, 33, 50, 66, 75, 100}

// Invariant: a.cfg is always non-nil. NewApp initializes it with defaults and
// Init() loads and overwrites with persisted config, never leaving it nil.

// NewApp creates a new application instance
func NewApp() *App {
	// Workload objects list their actions (scale, restart, rollback) as
	// rows. Registering more than once is a no-op.
	workloadaction.RegisterRows()
	cfg := appconfig.Default()
	app := &App{
		cfg:                    cfg,
		terminal:               NewTerminal(),
		execProcess:            tea.ExecProcess,
		functionBar:            newFunctionBar(),
		modalManager:           NewModalManager(cfg),
		activePanel:            0,
		showTerminal:           false,
		allResources:           make([]schema.GroupVersionKind, 0),
		escPressed:             false,
		viewConfig:             NewViewConfig(),
		namespaceCreatePanel:   -1,
		leftPanelWidthPercent:  50,
		rightPanelWidthPercent: 50,
		folderDirtyCh:          make(chan FolderDirtyMsg, 64),
		readErrCh:              make(chan error, 16),
	}
	app.ctx, app.cancel = context.WithCancel(context.Background())
	app.activity = &models.Activity{}
	app.usage = models.NewUsageMetrics()
	app.leftPanel = NewPanel("", app.cfg)
	app.rightPanel = NewPanel("", app.cfg)
	app.terminal.SetLogger(ctrllog.FromContext(app.ctx).WithName("terminal"))
	app.toastLogger = NewToastLogger(app, 2*time.Second)
	app.leftPanel.SetCommandFocusHandler(func(f bool) tea.Cmd { return app.onCommandFocusChanged(0, f) })
	app.rightPanel.SetCommandFocusHandler(func(f bool) tea.Cmd { return app.onCommandFocusChanged(1, f) })
	app.leftPanel.SetMessagePoster(app.postFromPanel(0))
	app.rightPanel.SetMessagePoster(app.postFromPanel(1))
	app.leftPanel.RegisterSelectionObserver(func(ctx context.Context, sel panelcontent.Selection, ns string) tea.Msg {
		ns = deriveNamespace(sel.Item, app.leftPanel.GetSelectedItems(), ns)
		if ns == app.panelNamespace[0] {
			return nil
		}
		app.panelNamespace[0] = ns
		return panelNamespaceChangedMsg{PanelIdx: 0, Namespace: ns}
	})
	app.rightPanel.RegisterSelectionObserver(func(ctx context.Context, sel panelcontent.Selection, ns string) tea.Msg {
		ns = deriveNamespace(sel.Item, app.rightPanel.GetSelectedItems(), ns)
		if ns == app.panelNamespace[1] {
			return nil
		}
		app.panelNamespace[1] = ns
		return panelNamespaceChangedMsg{PanelIdx: 1, Namespace: ns}
	})

	// Register modals
	app.setupModals()
	app.setupPanelInputs()

	return app
}

// Init initializes the application. Run has read the configuration file
// and picked the start context before; Init keeps the panel
// configurations, since the folders built later read them. While kc
// connects to the start context (a.startup), Init starts connecting and
// holds back the panels' commands until the panels open.
func (a *App) Init() tea.Cmd {
	cfg := a.cfg
	a.modalManager.SyncEscTimeout()
	leftPercent, rightPercent := normalizePanelWidthPercents(cfg.Panel.Width.LeftPercent, cfg.Panel.Width.RightPercent)
	a.leftPanelWidthPercent = leftPercent
	a.rightPanelWidthPercent = rightPercent
	var lookErr tea.Cmd
	skinsDir, _ := skin.DefaultDir() // no home dir: only built-in skins
	if err := a.applyLook(cfg, skinsDir); err != nil {
		ctrllog.FromContext(a.ctx).WithName("skin").Error(err, "panel colors config")
		if a.toastLogger != nil {
			lookErr = a.toastLogger.Errorf("%s", strings.ReplaceAll(err.Error(), "\n", "; "))
		}
	}
	var visibilityErr tea.Cmd
	if err := visibilityConfigError(cfg.Resources.Visibility); err != nil {
		ctrllog.FromContext(a.ctx).WithName("config").Error(err, "resource visibility config")
		if a.toastLogger != nil {
			visibilityErr = a.toastLogger.Errorf("%s", strings.ReplaceAll(err.Error(), "\n", "; "))
		}
	}
	if st := a.startup; st != nil {
		st.deferred = []tea.Cmd{lookErr, visibilityErr}
		connect := a.connectStartup(st)
		return tea.Batch(func() tea.Msg { return connect() }, startupTick())
	}
	return tea.Batch(lookErr, visibilityErr, a.panelCmds())
}

// panelCmds starts what the panels screen runs: the panels, the shell,
// the custom hotkeys and the folder event loops. Init runs it, or the end
// of the connecting screen when kc connects at startup.
func (a *App) panelCmds() tea.Cmd {
	// Focus the terminal initially since it's the main input area. It is
	// focused here, on the update loop: the shell's emulator changes when
	// the shell restarts, so no command goroutine may touch it.
	a.terminal.Focus()
	a.terminal.SetShellIntegration(a.cfg.Terminal.ShellIntegration)
	return tea.Batch(
		a.loadCommandHotkeys(),
		a.loadHealthConfig(),
		a.initPanels(),
		a.terminal.Init(),
		a.waitFolderDirtyEvents(),
		a.waitReadErrors(),
		a.loadHotlist(),
	)
}

// readErrorMsg carries a read failure reported by a folder or item.
type readErrorMsg struct{ err error }

// reportReadError is Deps.ReportError: models call it from any goroutine.
// It never blocks; when the channel is full the error is dropped, since a
// red message is already on its way.
func (a *App) reportReadError(err error) {
	if a == nil || a.readErrCh == nil || err == nil {
		return
	}
	select {
	case a.readErrCh <- err:
	default:
	}
}

func (a *App) waitReadErrors() tea.Cmd {
	if a == nil || a.readErrCh == nil {
		return nil
	}
	ctx := a.ctx
	ch := a.readErrCh
	return func() tea.Msg {
		select {
		case <-ctx.Done():
			return nil
		case err := <-ch:
			return readErrorMsg{err: err}
		}
	}
}

// readErrorText turns a read failure into a short message for the status line.
func readErrorText(err error) string {
	if re, ok := errors.AsType[*models.ReadError](err); ok {
		return "Could not read " + re.What + ": " + errorCause(re.Err) + ". Try again."
	}
	// Another report names its own context, such as an ended port
	// forward, which the plain words would drop.
	text := err.Error()
	if errors.Is(err, context.DeadlineExceeded) {
		text = strings.Replace(text, context.DeadlineExceeded.Error(), "timed out", 1)
	}
	text = strings.ToUpper(text[:1]) + text[1:] + "."
	// A forward whose pod was deleted has nothing to try again.
	if _, gone := errors.AsType[*portforward.PodGoneError](err); gone {
		return text
	}
	return text + " Try again."
}

func (a *App) waitFolderDirtyEvents() tea.Cmd {
	if a == nil || a.folderDirtyCh == nil {
		return nil
	}
	ctx := a.ctx
	ch := a.folderDirtyCh
	return func() tea.Msg {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-ch:
			if !ok {
				return nil
			}
			return msg
		}
	}
}

func (a *App) signalFolderDirty(panelIdx int) {
	if a == nil || a.folderDirtyCh == nil {
		return
	}
	msg := FolderDirtyMsg{PanelIdx: panelIdx}
	select {
	case a.folderDirtyCh <- msg:
	default:
		ctrllog.FromContext(a.ctx).WithName("folderDirty").Info("dropping folder dirty event", "panel", panelIdx)
	}
}

func cloneConfig(cfg *appconfig.Config) *appconfig.Config {
	if cfg == nil {
		return appconfig.Default()
	}
	clone := *cfg
	clone.Resources.Favorites = append([]string(nil), cfg.Resources.Favorites...)
	clone.Resources.Visibility = cfg.Resources.Visibility.Clone()
	return &clone
}

func (a *App) watchDiscovery() tea.Cmd {
	if a.discoveryCh == nil {
		return nil
	}
	ctx := a.ctx
	ch := a.discoveryCh
	return func() tea.Msg {
		select {
		case <-ctx.Done():
			return nil
		case <-ch:
			return DiscoveryRefreshedMsg{}
		}
	}
}

// handleDiscoveryRefresh refreshes the type lists of both panels, each
// from its own connection: the signal does not say which cluster's
// discovery changed. It reads the clusters' last discovery reads and never
// waits for a server (ADR 0378).
func (a *App) handleDiscoveryRefresh() {
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	for idx := range 2 {
		cl := a.ownConn(idx).cluster()
		if cl == nil {
			continue
		}
		if infos, _, err := cl.DiscoveredResources(ctx); err == nil {
			a.panelByIndex(idx).SetResourceCatalog(infos)
		} else if a.toastLogger != nil {
			a.enqueueCmd(a.toastLogger.Errorf("Discovery refresh failed: %v", err))
		}
	}
	mark := func(nav *navui.Navigator) {
		if nav == nil {
			return
		}
		nav.ForEach(func(f models.Folder) {
			switch f.(type) {
			case *models.ClusterResourcesFolder, *models.NamespacedResourcesFolder, *models.RootFolder, *models.ContextRootFolder:
				if refresher, ok := f.(interface{ Refresh() }); ok {
					refresher.Refresh()
				}
			}
		})
	}
	mark(a.leftNav)
	mark(a.rightNav)
}

func (a *App) ensurePanelConfig(panel *Panel) *appconfig.Config {
	if panel == a.leftPanel {
		if a.leftConfig == nil {
			a.leftConfig = cloneConfig(a.cfg)
		}
		return a.leftConfig
	}
	if a.rightConfig == nil {
		a.rightConfig = cloneConfig(a.cfg)
	}
	return a.rightConfig
}

// activePanelRef returns the currently focused panel.
func (a *App) activePanelRef() *Panel {
	if a.activePanel == 1 {
		return a.rightPanel
	}
	return a.leftPanel
}

// panelIndex returns 0 for the left panel and 1 for the right panel.
func (a *App) panelIndex(panel *Panel) int {
	if panel == nil {
		return -1
	}
	if panel == a.rightPanel {
		return 1
	}
	return 0
}

func applyResourceOptionsToFolder(folder models.Folder, show bool, order appconfig.ResourcesViewOrder, favorites []string) {
	if folder == nil {
		return
	}
	if configurable, ok := folder.(models.ResourceViewConfigurable); ok {
		configurable.ApplyResourceViewOptions(show, order, favorites)
	}
	if follower, ok := folder.(models.TypeProfileFollower); ok {
		follower.SyncTypeProfile()
	}
}

func (a *App) navigatorForPanel(panel *Panel) *navui.Navigator {
	if panel == a.rightPanel {
		return a.rightNav
	}
	return a.leftNav
}

func (a *App) panelByIndex(idx int) *Panel {
	if idx == 1 {
		return a.rightPanel
	}
	return a.leftPanel
}

func (a *App) setActivePanel(idx int, reason string) {
	if idx < 0 || idx > 1 {
		return
	}
	if a.activePanel == idx {
		return
	}
	a.activePanel = idx
	// The shell follows the active panel's context and namespace.
	a.ensureTermContext()
	a.invalidateView(reason)
	a.invalidateFunctionBar("active panel change")
}

func (a *App) setPanelFolder(ctx context.Context, panelIdx int, folder models.Folder, hasBack bool) {
	panel := a.panelByIndex(panelIdx)
	if panel == nil {
		return
	}
	panel.SetFolder(ctx, folder, hasBack)
	panel.RefreshFolder(ctx)
	a.syncTypeMark(panelIdx)
	a.attachFolderDirtyListener(panelIdx, folder)
	a.invalidateView(fmt.Sprintf("panel %d folder assigned", panelIdx))
	a.invalidateFunctionBar(fmt.Sprintf("panel %d folder assigned", panelIdx))
}

func (a *App) showModal(key string) {
	if a.modalManager == nil {
		return
	}
	// A dialog always covers the menu bar; it must not come back under it.
	a.menuBar.Close()
	a.modalManager.Show(key)
	a.invalidateView("show modal " + key)
}

func (a *App) hideModal() {
	if a.modalManager == nil {
		return
	}
	a.modalManager.Hide()
	a.activeCommandSelector = nil
	a.invalidateView("hide modal")
}

func (a *App) hideModalName(name string) {
	if a.modalManager == nil {
		return
	}
	a.modalManager.HideName(name)
	if name == "command_menu" {
		a.activeCommandSelector = nil
	}
	a.invalidateView("hide modal " + name)
}

func (a *App) attachFolderDirtyListener(panelIdx int, folder models.Folder) {
	var cancelPrev func()
	switch panelIdx {
	case 0:
		cancelPrev = a.leftFolderDirtyCancel
	case 1:
		cancelPrev = a.rightFolderDirtyCancel
	default:
		return
	}
	if cancelPrev != nil {
		cancelPrev()
	}
	assign := func(func()) {}
	switch panelIdx {
	case 0:
		assign = func(fn func()) { a.leftFolderDirtyCancel = fn }
	case 1:
		assign = func(fn func()) { a.rightFolderDirtyCancel = fn }
	}
	if folder == nil {
		assign(nil)
		return
	}
	obs, ok := folder.(models.DirtyObservable)
	if !ok {
		ctrllog.FromContext(a.ctx).WithName("folderDirty").Info("folder not dirty observable", "panel", panelIdx)
		assign(nil)
		return
	}
	cancel := obs.RegisterDirtyListener(func() {
		log := ctrllog.FromContext(a.ctx).WithName("folderDirty")
		log.Info("folder marked dirty", "panel", panelIdx)
		idx := panelIdx
		a.signalFolderDirty(idx)
	})
	assign(cancel)
}

func (a *App) panelIndexFor(panel *Panel) (int, bool) {
	if panel == nil {
		return -1, false
	}
	if panel == a.leftPanel {
		return 0, true
	}
	if panel == a.rightPanel {
		return 1, true
	}
	return -1, false
}

func (a *App) inlineTerminalHeight() int {
	if a == nil || a.terminal == nil {
		return 0
	}
	if a.showTerminal {
		return 0
	}
	return inlineTerminalLines
}

// panelHeaderOffset is the number of frame rows of a panel above its first
// content row: the top border.
const panelHeaderOffset = 1

// panelsHeight returns the height of the panel area.
func (a *App) panelsHeight() int {
	// A toast replaces the function key bar; it takes no row of its own.
	reserved := 1 + a.menuBarRows() + a.configErrorRows() + a.inlineTerminalHeight() + a.commandLineHeight()
	return max(a.height-reserved, 0)
}

// panelWidths returns the widths of the left and right panels.
func (a *App) panelWidths() (left, right int) {
	return a.panelWidthsFor(a.width)
}

func (a *App) panelWidthPercentFor(panelIdx int) int {
	if panelIdx == 1 {
		return clampPercent(a.rightPanelWidthPercent)
	}
	return clampPercent(a.leftPanelWidthPercent)
}

func (a *App) panelWidthsFor(total int) (leftWidth, rightWidth int) {
	if total <= 0 {
		return 0, 0
	}
	leftPercent, rightPercent := normalizePanelWidthPercents(a.leftPanelWidthPercent, a.rightPanelWidthPercent)
	if leftPercent >= 100 {
		return total, 0
	}
	if rightPercent >= 100 {
		return 0, total
	}
	left := 0
	if leftPercent > 0 {
		left = (total*leftPercent + 50) / 100
		if left <= 0 {
			left = 1
		}
		if left >= total {
			left = total - 1
		}
	}
	// left is now in [0, total-1], so the right panel keeps at least one
	// column.
	return left, total - left
}

func (a *App) setPanelWidthPercent(panelIdx, percent int) []tea.Cmd {
	percent = clampPercent(percent)
	switch panelIdx {
	case 1:
		left, right := normalizePanelWidthPercents(100-percent, percent)
		a.leftPanelWidthPercent = left
		a.rightPanelWidthPercent = right
	default:
		left, right := normalizePanelWidthPercents(percent, 100-percent)
		a.leftPanelWidthPercent = left
		a.rightPanelWidthPercent = right
	}
	if a.leftConfig != nil {
		a.leftConfig.Panel.Width.LeftPercent = a.leftPanelWidthPercent
		a.leftConfig.Panel.Width.RightPercent = a.rightPanelWidthPercent
	}
	if a.rightConfig != nil {
		a.rightConfig.Panel.Width.LeftPercent = a.leftPanelWidthPercent
		a.rightConfig.Panel.Width.RightPercent = a.rightPanelWidthPercent
	}
	if a.leftPanelWidthPercent == 0 && a.rightPanelWidthPercent == 100 {
		a.setActivePanel(1, "panel width forced right")
	} else if a.leftPanelWidthPercent == 100 && a.rightPanelWidthPercent == 0 {
		a.setActivePanel(0, "panel width forced left")
	}
	cmds := a.resizePanelsForCurrentLayout()
	a.invalidateView("panel width percent")
	return cmds
}

func (a *App) resizePanelsForCurrentLayout() []tea.Cmd {
	if a == nil {
		return nil
	}
	leftWidth, rightWidth := a.panelWidths()
	panelHeight := a.panelsHeight()
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	log := ctrllog.FromContext(ctx).WithName("ui").WithName("panelResize")
	var cmds []tea.Cmd
	if a.leftPanel != nil {
		model, cmd := a.leftPanel.Update(tea.WindowSizeMsg{Width: leftWidth, Height: panelHeight})
		if model != nil {
			a.leftPanel = updatedModel(a.leftPanel, model)
		}
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if a.rightPanel != nil {
		model, cmd := a.rightPanel.Update(tea.WindowSizeMsg{Width: rightWidth, Height: panelHeight})
		if model != nil {
			a.rightPanel = updatedModel(a.rightPanel, model)
		}
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	log.V(1).Info("panels resized", "leftWidth", leftWidth, "rightWidth", rightWidth, "panelHeight", panelHeight)
	return cmds
}

var panelWidthCycle = panelWidthPercentOptions

// panelWidthEven is the width M-w goes back to after 100%, and the one
// Tab gives a panel it brings back: both panels at half the screen
// (ADR 0384).
const panelWidthEven = 50

// nextPanelWidthPercent is the width M-w gives a panel of width current:
// the next wider one, and after 100% the even split.
func nextPanelWidthPercent(current int) int {
	for _, candidate := range panelWidthCycle {
		if candidate > current {
			return candidate
		}
	}
	return panelWidthEven
}

func (a *App) cyclePanelWidth(panelIdx int) []tea.Cmd {
	current := a.panelWidthPercentFor(panelIdx)
	next := nextPanelWidthPercent(current)
	if next == current {
		return nil
	}
	return a.setPanelWidthPercent(panelIdx, next)
}

func normalizePanelWidthPercents(left, right int) (leftPercent, rightPercent int) {
	left = clampPercent(left)
	right = clampPercent(right)
	switch {
	case left == 0 && right == 0:
		left, right = 50, 50
	case left == 0:
		left = clampPercent(100 - right)
		right = clampPercent(right)
	default:
		if left >= 100 {
			left, right = 100, 0
		} else {
			right = clampPercent(100 - left)
		}
	}
	if right >= 100 {
		left = 0
		right = 100
	}
	return left, right
}

func clampPercent(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func (a *App) syncPanelConfig(panel *Panel) {
	cfg := a.ensurePanelConfig(panel)
	showNonEmpty, order := panel.ResourceViewOptions()
	cfg.Resources.ShowNonEmptyOnly = showNonEmpty
	cfg.Resources.Order = appconfig.ResourcesViewOrder(order)
	columns := panel.ColumnsMode()
	cfg.Resources.Columns = columns
	cfg.Objects.Order = panel.ObjectOrder()
	cfg.Objects.GroupByNamespace, _ = panel.NamespaceGrouping()
	cfg.Objects.Columns = columns
	cfg.Panel.Table.Mode = appconfig.TableMode(panel.TableMode())
}

// panelResourceOptions returns the resource view options of panel.
func (a *App) panelResourceOptions(panel *Panel) (show bool, order appconfig.ResourcesViewOrder, favorites []string) {
	show, orderStr := panel.ResourceViewOptions()
	if cfg := a.ensurePanelConfig(panel); cfg != nil {
		favorites = cfg.Resources.Favorites
	}
	return show, appconfig.ResourcesViewOrder(orderStr), favorites
}

func (a *App) applyResourceOptions(panel *Panel) {
	if panel == nil {
		return
	}
	show, order, favorites := a.panelResourceOptions(panel)
	applyResourceOptionsToFolder(panel.Folder(), show, order, favorites)
	if nav := a.navigatorForPanel(panel); nav != nil {
		if cur := nav.Current(); cur != nil {
			applyResourceOptionsToFolder(cur, show, order, favorites)
		}
	}
	if idx := a.panelIndex(panel); idx >= 0 {
		a.syncTypeMark(idx)
	}
}

func (a *App) aggregatedKubeConfig(current string) clientcmdapi.Config {
	contexts := make(map[string]*clientcmdapi.Context)
	if a.kubeMgr != nil {
		for _, ctx := range a.kubeMgr.GetContexts() {
			if ctx == nil {
				continue
			}
			contexts[ctx.Name] = &clientcmdapi.Context{
				Cluster:   ctx.Cluster,
				AuthInfo:  ctx.User,
				Namespace: ctx.Namespace,
			}
		}
	}
	return clientcmdapi.Config{
		CurrentContext: current,
		Contexts:       contexts,
	}
}

func (a *App) makeDeps(cl *kccluster.Cluster, cfg *appconfig.Config, key kccluster.Key) models.Deps {
	if cfg == nil {
		cfg = a.cfg
	}
	return models.Deps{
		Cl:               cl,
		Ctx:              a.ctx,
		CtxName:          key.ContextName,
		KubectlContext:   a.kubectlCtx,
		KubeConfig:       a.aggregatedKubeConfig(key.ContextName),
		AppConfig:        cfg,
		ClusterKey:       key,
		NamespaceFactory: a.namespaceClusterFactory(),
		ReportError:      a.reportReadError,
		Activity:         a.activity,
		ReadOnly:         a.readOnlyFor(key.ContextName),
		PortForwards:     a.portForwards,
		Usage:            a.usage,
	}
}

func (a *App) namespaceClusterFactory() models.NamespaceClusterFactory {
	return func(ctx context.Context, key kccluster.Key, selectors map[schema.GroupVersionResource]crcache.ByObject) (*kccluster.Cluster, func(), error) {
		if a.clPool == nil {
			return nil, nil, fmt.Errorf("cluster pool unavailable")
		}
		lease, err := a.clPool.Acquire(ctx, key, selectors)
		if err != nil {
			return nil, nil, err
		}
		return lease.Cluster(), lease.Release, nil
	}
}

func (a *App) navigatorPath(nav *navui.Navigator) string {
	if nav == nil {
		return "/"
	}
	if dp, ok := nav.Current().(interface{ DisplayPath() string }); ok {
		return dp.DisplayPath()
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	return nav.Path(ctx)
}

func (a *App) impersonationGroupsKey() string {
	if len(a.impersonateGroups) == 0 {
		return ""
	}
	groups := append([]string(nil), a.impersonateGroups...)
	for i := range groups {
		groups[i] = strings.TrimSpace(groups[i])
	}
	sort.Strings(groups)
	return strings.Join(groups, ",")
}

func (a *App) navigatorNamespace(nav *navui.Navigator) string {
	if nav == nil {
		return ""
	}
	ns := ""
	type namespaceProvider interface {
		Namespace() string
	}
	nav.ForEach(func(folder models.Folder) {
		if provider, ok := folder.(namespaceProvider); ok {
			if name := strings.TrimSpace(provider.Namespace()); name != "" {
				ns = name
			}
		}
	})
	return ns
}

// setupModals sets up the modal dialogs

func (a *App) setupModals() {
	// Resources options modal (content set dynamically on open)
	viewOpts := NewViewOptionsModel(ViewOptionsConfig{
		PanelIndex:        0,
		PanelModes:        []PanelViewMode{PanelModeList},
		ActivePanelMode:   PanelModeList,
		PanelWidthPercent: a.leftPanelWidthPercent,
		TableMode:         "scroll",
	})
	viewModal := NewModal("View Options", viewOpts)
	a.modalManager.Register("view_options", viewModal)

	// Namespace creation modal (configured on open)
	nsModel := NewNamespaceCreateModel()
	nsModal := NewModal("Create Namespace", nsModel)
	nsModal.SetCloseOnSingleEsc(true)
	nsModal.SetDanger(true)
	a.modalManager.Register("namespace_create", nsModal)
	a.namespaceInput = nsModel

	// Delete confirmation modal
	delModel := NewDeleteConfirmModel()
	delModal := NewModal("Confirm Delete", delModel)
	delModal.SetCloseOnSingleEsc(true)
	delModal.SetDanger(true)
	a.modalManager.Register("delete_confirm", delModal)
	a.deleteConfirm = delModel

	// Copy-to-local modal
	copyModel := NewCopyToLocalModel()
	copyModal := NewModal("Copy", copyModel)
	copyModal.SetCloseOnSingleEsc(true)
	a.modalManager.Register("copy_local", copyModal)
	a.copyInput = copyModel

	helpWin := newHelpWindow(help.Index)
	helpModal := NewModal("Help", helpWin)
	helpModal.SetCloseOnSingleEsc(true)
	helpWin.SetClose(func() tea.Cmd {
		a.hideModalName(helpModalName)
		return nil
	})
	a.modalManager.Register(helpModalName, helpModal)
	a.modalManager.SetHelp(modalHelpPage, a.showHelp)
	a.helpViewer = helpWin.Viewer
}

func (a *App) setupPanelInputs() {
	registerModes := func(panel *Panel, name string) {
		if panel == nil {
			return
		}
		// The closures resolve the panel's index when called: C-u swaps
		// the panels and their connections.
		panel.SetEnvironmentSupplier(func() PanelEnvironment { return a.panelEnvironment(panel) })
		panel.SetSelectionSource(func(list bool) string {
			idx, ok := a.panelIndexFor(panel)
			if !ok {
				return ""
			}
			if list {
				return a.ownConn(idx).connID()
			}
			return a.targetConn(idx).connID()
		})
		panel.SetFollowRule(func(sel panelcontent.Selection) (followOrigin, bool) { return a.followRule(panel, sel) })
		panel.RegisterMode(PanelModeDescribe, func(p *Panel) PanelWidget {
			deps := p.manifestWidgetDeps()
			deps.Describe = a.describeFunc()
			deps.Paused = a.activity.Paused
			return describewidget.New(deps)
		})
		panel.RegisterMode(PanelModeManifest, func(p *Panel) PanelWidget {
			deps := p.manifestWidgetDeps()
			deps.Paused = a.activity.Paused
			return manifestwidget.New(deps)
		})
		panel.RegisterMode(PanelModeLogs, a.newPanelLogsWidget)
		panel.RegisterMode(PanelModeInfo, a.newPanelInfoWidget)
	}
	if a.leftPanel != nil {
		a.leftPanel.SetCommandExecSupplier(panelCommandExec{app: a, panel: a.leftPanel})
		a.leftPanel.SetActionHandlers(a.panelActionHandlers())
		registerModes(a.leftPanel, "Left panel")
	}
	if a.rightPanel != nil {
		a.rightPanel.SetCommandExecSupplier(panelCommandExec{app: a, panel: a.rightPanel})
		a.rightPanel.SetActionHandlers(a.panelActionHandlers())
		registerModes(a.rightPanel, "Right panel")
	}
}

// describeFunc prepares describe reads on the UI goroutine: it resolves
// the selection's connection and takes its cached renderer now, so the
// background reads never touch App fields that a context switch replaces.
// A connection no panel holds any more means the context of the panel
// changed after the selection was made; nothing is read then.
func (a *App) describeFunc() panelcontent.DescribeFunc {
	return func(source string, target describe.Target) panelcontent.DescribeReads {
		root := a.ctx
		conn := a.connByID(source)
		if conn == nil && source == "" {
			conn = a.activeConn()
		}
		cl := conn.cluster()
		renderer, err := a.describeRendererFor(conn)
		return panelcontent.DescribeReads{
			Describe: func() (describe.Result, error) {
				if err != nil {
					return describe.Result{}, err
				}
				ctrllog.FromContext(root).WithName("describe").Info("describe", "context", conn.name(),
					"gvr", target.GVR.String(), "namespace", target.Namespace, "name", target.Name)
				return renderer.Describe(target)
			},
			Version: func() string {
				if cl == nil {
					return ""
				}
				ctx, cancel := context.WithTimeout(root, requestTimeout)
				defer cancel()
				obj, err := cl.GetByGVR(ctx, target.GVR, target.Namespace, target.Name)
				if err != nil || obj == nil {
					return ""
				}
				return obj.GetResourceVersion()
			},
		}
	}
}

// errContextChanged is the read of a selection whose connection the panel
// gave up: its context was switched after the selection was made.
var errContextChanged = errors.New("the context of this panel changed")

// describeRendererFor returns one renderer per connection, so a describe
// does not rebuild the REST client plumbing.
func (a *App) describeRendererFor(c *panelConn) (*describe.Renderer, error) {
	if c == nil {
		return nil, errContextChanged
	}
	if r, ok := a.describeRenderers[c.id]; ok {
		return r, nil
	}
	renderer, err := newDescribeRenderer(c)
	if err != nil {
		return nil, err
	}
	if a.describeRenderers == nil {
		a.describeRenderers = make(map[string]*describe.Renderer)
	}
	a.describeRenderers[c.id] = renderer
	return renderer, nil
}

// pruneDescribeRenderers drops the renderers of connections that neither
// panel nor pin holds.
func (a *App) pruneDescribeRenderers() {
	for id := range a.describeRenderers {
		if a.connByID(id) == nil {
			delete(a.describeRenderers, id)
		}
	}
}

func newDescribeRenderer(c *panelConn) (*describe.Renderer, error) {
	cl := c.cluster()
	if cl == nil {
		return nil, fmt.Errorf("cluster client unavailable")
	}
	cfg := rest.CopyConfig(cl.GetConfig())
	if cfg.Timeout == 0 {
		// The describer takes no context; the timeout bounds each request so
		// a hung server cannot hold the panel's only load in flight.
		cfg.Timeout = requestTimeout
	}
	mapper := cl.RESTMapper()
	disco := cl.DiscoveryClient()
	var loader clientcmd.ClientConfig
	if c.kctx != nil {
		if raw := c.kctx.LoadedConfig(); raw != nil {
			overrides := &clientcmd.ConfigOverrides{CurrentContext: c.kctx.Name}
			loader = clientcmd.NewDefaultClientConfig(*raw, overrides)
		}
	}
	return describe.NewRenderer(cfg, mapper, disco, loader)
}

func (a *App) postFromPanel(idx int) func(tea.Msg) {
	return func(msg tea.Msg) {
		if msg == nil {
			return
		}
		switch m := msg.(type) {
		case commandExitMsg:
			m.PanelIdx = idx
			a.enqueueCmd(func() tea.Msg { return m })
		default:
			a.enqueueCmd(func() tea.Msg { return msg })
		}
	}
}

func (a *App) onCommandFocusChanged(panelIdx int, focused bool) tea.Cmd {
	if a.terminal != nil {
		if focused {
			a.terminal.Blur()
		} else {
			a.terminal.Focus()
		}
	}
	a.invalidateFunctionBar("command focus change")
	a.invalidateView("command focus change")
	return nil
}

func (a *App) panelActionHandlers() PanelActionHandlers {
	handlers := PanelActionHandlers{
		PanelActionHelp: func(p *Panel) tea.Cmd {
			return a.showPanelHelp(p)
		},
		PanelActionOptions: func(p *Panel) tea.Cmd {
			return a.showViewOptionsModalForPanel(p)
		},
		PanelActionView: func(p *Panel) tea.Cmd {
			return a.openViewerForPanel(p)
		},
		PanelActionEdit: func(p *Panel) tea.Cmd {
			return a.editSelectionForPanel(p)
		},
		PanelActionCopy: func(p *Panel) tea.Cmd {
			return a.copyItemForPanel(p)
		},
		PanelActionCreateNamespace: func(p *Panel) tea.Cmd {
			return a.createNamespaceForPanel(p)
		},
		PanelActionDelete: func(p *Panel) tea.Cmd {
			if marked := p.markedRows(); len(marked) > 0 {
				return a.deleteMarkedForPanel(p, marked)
			}
			if cmd, ok := a.stopSelectionForPanel(p); ok {
				return cmd
			}
			return a.deleteResourceForPanel(p)
		},
		PanelActionMenu: func(p *Panel) tea.Cmd {
			return a.showContextMenuForPanel(p)
		},
	}
	// Help (F1) is intentionally omitted until implemented.
	return handlers
}

// panelEnvironment is what panel's actions may do. The panel's actions
// act on the row under its cursor (SelectedNavItem), so the environment
// is that row's connection.
func (a *App) panelEnvironment(panel *Panel) PanelEnvironment {
	env := PanelEnvironment{}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	_, conn := a.selectedRow(ctx, panel)
	cancel()
	if conn != nil && conn.kctx != nil {
		env.AllowCreateNamespaces = true
		if conn.kctx.Kubeconfig != nil {
			env.AllowEditObjects = true
		}
	}
	if conn.cluster() != nil {
		env.AllowDeleteObjects = true
	}
	env.Permit = func(checks ...access.Check) bool { return a.permitAccessIn(conn, checks...) }
	env.ReadOnly = a.readOnlyFor(conn.name())
	return env
}

func (a *App) capabilitiesForPanel(panel *Panel) PanelCapabilities {
	if panel == nil {
		return PanelCapabilities{}
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	caps := panel.Capabilities(ctx)
	if caps.HasContextMenu {
		caps.HasContextMenu = a.hasApplicableCommands(panel)
	}
	return panel.modeCapabilities(caps)
}

func maskCapabilitiesForMode(mode PanelViewMode, commandFocused bool, caps PanelCapabilities) PanelCapabilities {
	switch mode {
	case PanelModeList:
		return caps
	case PanelModeDescribe, PanelModeManifest, PanelModeLogs, PanelModeInfo:
		// Read-only; allow help/options/menu only.
		caps.CanView = false
		caps.CanCopy = false
		caps.CanEdit = false
		caps.CanDelete = false
		caps.CanCreateNS = false
		caps.OffersCreateNS = false
		if mode == PanelModeLogs {
			// F2 opens the log options (Panel.modeAction); the user menu
			// would act on rows the panel does not show.
			caps.HasContextMenu = false
		}
		return caps
	case PanelModeCommand:
		// Command mode: no resource actions. Keep help/options/menu when the widget
		// isn't holding focus so they can be used from the bar.
		caps.CanView = false
		caps.CanCopy = false
		caps.CanEdit = false
		caps.CanDelete = false
		caps.CanCreateNS = false
		caps.OffersCreateNS = false
		if commandFocused {
			caps.HasHelp = false
			caps.HasOptions = false
			caps.HasContextMenu = false
		}
		return caps
	default:
		return caps
	}
}

func (a *App) setPanelMode(ctx context.Context, panel *Panel, mode PanelViewMode, reason string) tea.Cmd {
	if panel == nil {
		return nil
	}
	prev := panel.Mode()
	cmd := panel.SetMode(ctx, mode)
	follow := a.followOtherPanel(ctx, panel)
	if panel.Mode() != prev {
		// A follower shows the other panel's context, or where the object
		// it keeps was read; the frame and the shell follow what the panel
		// shows.
		a.syncPanelScopeLabels()
		a.ensureTermContext()
		a.invalidateView(reason)
		a.invalidateFunctionBar(reason)
	}
	return tea.Batch(cmd, follow)
}

func (a *App) updatePanelsWithMsg(msg tea.Msg) []tea.Cmd {
	var cmds []tea.Cmd
	if a.leftPanel != nil {
		model, cmd := a.leftPanel.Update(msg)
		if model != nil {
			a.leftPanel = updatedModel(a.leftPanel, model)
		}
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if a.rightPanel != nil {
		model, cmd := a.rightPanel.Update(msg)
		if model != nil {
			a.rightPanel = updatedModel(a.rightPanel, model)
		}
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return cmds
}

func (a *App) cyclePanelMode(idx int) tea.Cmd {
	panel := a.panelByIndex(idx)
	if panel == nil {
		return nil
	}
	next := NextPanelMode(panel.Mode(), panel.AvailableModes())
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	return a.setPanelMode(ctx, panel, next, fmt.Sprintf("cycle panel %d mode", idx))
}

// cyclePanelModeIfVisible cycles the mode of panel idx and reports whether
// it did. The command may be nil when the new widget has nothing to load;
// the key is still used.
func (a *App) cyclePanelModeIfVisible(idx int) (tea.Cmd, bool) {
	leftWidth, rightWidth := a.panelWidths()
	// Only cycle when both panels are visible to avoid acting on hidden panes.
	if leftWidth <= 0 || rightWidth <= 0 {
		return nil, false
	}
	switch idx {
	case 0:
		if leftWidth <= 0 {
			return nil, false
		}
	case 1:
		if rightWidth <= 0 {
			return nil, false
		}
	default:
		return nil, false
	}
	return a.cyclePanelMode(idx), true
}

func (a *App) showViewOptionsModalForPanel(panel *Panel) tea.Cmd {
	if panel == nil {
		panel = a.activePanelRef()
	}
	if panel == nil {
		return nil
	}

	panelIdx, ok := a.panelIndexFor(panel)
	if !ok {
		panelIdx = a.activePanel
	}
	if panel.Mode() == PanelModeLogs {
		if w := panel.logsWidget(); w != nil {
			return a.showPanelLogsOptionsModal(panel, panelIdx, panelLogsOptions{w: w})
		}
	}

	// Determine folder context for contextual options.
	var curFolder models.Folder
	if nav := a.navigatorForPanel(panel); nav != nil {
		curFolder = nav.Current()
	}
	if curFolder == nil {
		curFolder = panel.Folder()
	}

	showInclude := false
	showOrder := false
	resourceSection := false
	commandSection := panel.Mode() == PanelModeCommand
	if curFolder != nil {
		switch curFolder.(type) {
		case *models.RootFolder,
			*models.ClusterResourcesFolder,
			*models.NamespacedResourcesFolder,
			*models.ContextRootFolder,
			*models.ResourcesFolder:
			showInclude = true
			showOrder = true
			resourceSection = true
		}
	}
	if commandSection {
		resourceSection = false
	}

	objectSection := false
	if _, ok := curFolder.(interface {
		ObjectListMeta() (schema.GroupVersionResource, string, bool)
	}); ok {
		objectSection = true
	}
	if panel.Mode() != PanelModeList {
		objectSection = false
	}
	if commandSection {
		objectSection = false
	}

	// Panel-derived defaults.
	showNonEmpty, order := panel.ResourceViewOptions()
	tableMode := panel.TableMode()
	columns := panel.ColumnsMode()
	objOrder := panel.ObjectOrder()

	var resConfig *ViewOptionsResourcesConfig
	if resourceSection {
		typeChoices, typeProfile := a.typeProfileChoices(panel)
		resConfig = &ViewOptionsResourcesConfig{
			ShowTypes:     showInclude,
			TypeProfile:   typeProfile,
			TypeChoices:   typeChoices,
			ShowInclude:   showInclude,
			IncludeEmpty:  !showNonEmpty,
			ShowOrder:     showOrder,
			Order:         order,
			ShowTableMode: true,
		}
	}

	var objConfig *ViewOptionsObjectsConfig
	if objectSection {
		objConfig = &ViewOptionsObjectsConfig{
			ShowTableMode: true,
			Columns:       columns,
			Order:         objOrder,
		}
		ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
		if st, ok := panel.SortState(ctx); ok {
			objConfig.Order = st.Applied
			objConfig.SortKeys = st.Keys
			objConfig.SortTitles = st.Titles
		}
		cancel()
		if filter, ok := panel.RowFilter(); ok {
			objConfig.ShowFaultsOnly = true
			objConfig.FaultsOnly = filter.FaultsOnly
		}
		objConfig.GroupByNamespace, objConfig.ShowGroupByNamespace = panel.NamespaceGrouping()
	}

	var cmdConfig *ViewOptionsCommandConfig
	if commandSection {
		ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
		defer cancel()
		cmdConfig = &ViewOptionsCommandConfig{
			WatchInterval: panel.CommandWatchInterval(ctx),
		}
	}

	content := NewViewOptionsModel(ViewOptionsConfig{
		PanelIndex:        panelIdx,
		PanelModes:        panel.AvailableModes(),
		ActivePanelMode:   panel.Mode(),
		PanelWidthPercent: a.panelWidthPercentFor(panelIdx),
		TableMode:         tableMode,
		Resources:         resConfig,
		Objects:           objConfig,
		Command:           cmdConfig,
	})

	modal := a.modalManager.modals["view_options"]
	if modal == nil {
		modal = NewModal("View Options", content)
		a.modalManager.Register("view_options", modal)
	} else {
		modal.SetContent(content)
		modal.title = "View Options"
	}

	a.layoutViewOptionsModal(modal, content, panelIdx, "")
	modal.SetOnClose(func() tea.Cmd { return nil })
	a.showModal("view_options")
	return nil
}

// viewerOptionsConfig returns the Viewer and Logs sections for target.
func (a *App) viewerOptionsConfig(target viewerOptionsTarget) ViewOptionsConfig {
	themes := viewpkg.AvailableThemes()
	currentTheme := target.Theme()
	if currentTheme == "" {
		currentTheme = a.viewerTheme()
	}
	wrapMode := appconfig.ViewerModeScroll
	if target.WrapMode() {
		wrapMode = appconfig.ViewerModeWrap
	}
	optsCfg := ViewOptionsConfig{
		PanelIndex:       -1,
		SkipPanelSection: true,
		Viewer: &ViewOptionsViewerConfig{
			ThemeNames: themes,
			Theme:      currentTheme,
			WrapMode:   wrapMode,
		},
	}
	if lt, ok := target.(logOptionsTarget); ok {
		o := lt.LogOptions()
		optsCfg.Logs = &ViewOptionsLogsConfig{
			TailLines:    o.TailLines,
			SinceSeconds: o.SinceSeconds,
			Timestamps:   o.Timestamps,
			Previous:     o.Previous,
			Container:    o.Container,
		}
		if ct, ok := target.(logContainerTarget); ok {
			optsCfg.Logs.Containers = ct.LogContainerChoices()
		}
	}
	return optsCfg
}

func (a *App) showViewerOptionsModal(target viewerOptionsTarget) tea.Cmd {
	if target == nil {
		return nil
	}
	content := NewViewOptionsModel(a.viewerOptionsConfig(target))
	modal := a.modalManager.modals["viewer_options"]
	if modal == nil {
		modal = NewModal("Viewer Options", content)
		modal.SetCloseOnSingleEsc(true)
		a.modalManager.Register("viewer_options", modal)
	} else {
		modal.SetContent(content)
		modal.title = "Viewer Options"
	}
	modal.SetOnClose(func() tea.Cmd {
		a.viewerOptionsTarget = nil
		return nil
	})
	// The viewer behind is drawn live, at the size of the screen: a
	// snapshot kept its old size after a resize.
	base := ""
	behind := a.modalManager.GetActiveModal()
	if behind != nil {
		base = viewString(behind.View())
	}
	a.layoutViewOptionsModal(modal, content, -1, base)
	if base != "" {
		modal.SetWindowedBackgroundProvider(func() string { return viewString(behind.View()) })
	}
	a.viewerOptionsTarget = target
	a.showModal("viewer_options")
	return nil
}

func (a *App) applyViewerOptions(msg ViewOptionsCommittedMsg) tea.Cmd {
	if msg.Viewer == nil || a.viewerOptionsTarget == nil {
		if msg.Close {
			a.hideModal()
		}
		return nil
	}
	restart, save := a.applyViewerSettings(msg)
	var cmd tea.Cmd
	switch {
	case save != nil:
		cmd = a.saveDefaults(save)
	case msg.Accept:
		cmd = a.sessionOnly()
	}
	if msg.Close {
		a.hideModal()
	}
	a.viewerOptionsTarget = nil
	return tea.Batch(restart, cmd)
}

// applyViewerSettings applies the Viewer and Logs sections of msg to the
// target of the open dialog and to the session configuration. It returns
// the stream restart and, for Save as defaults, the change to save.
func (a *App) applyViewerSettings(msg ViewOptionsCommittedMsg) (restart tea.Cmd, save func(*appconfig.Config)) {
	target := a.viewerOptionsTarget
	if msg.Viewer == nil || target == nil {
		return nil, nil
	}
	saveLogs := false
	apply := msg.Accept || msg.SaveDefault
	if apply {
		theme := msg.Viewer.Theme
		if theme == "" {
			theme = target.Theme()
		}
		target.SetTheme(theme)
		wrap := strings.EqualFold(msg.Viewer.WrapMode, appconfig.ViewerModeWrap)
		target.SetWrapMode(wrap)
		if a.cfg == nil {
			a.cfg = appconfig.Default()
		}
		a.cfg.Viewer.Theme = theme
		if wrap {
			a.cfg.Viewer.Mode = appconfig.ViewerModeWrap
		} else {
			a.cfg.Viewer.Mode = appconfig.ViewerModeScroll
		}
		restart, saveLogs = a.applyLogOptions(target, msg)
	}
	if !msg.SaveDefault {
		return restart, nil
	}
	theme, mode, logs := a.cfg.Viewer.Theme, a.cfg.Viewer.Mode, a.cfg.Viewer.Logs
	return restart, func(c *appconfig.Config) {
		c.Viewer.Theme = theme
		c.Viewer.Mode = mode
		if saveLogs {
			c.Viewer.Logs = logs
		}
	}
}

// applyLogOptions applies the dialog's log options to a logs viewer. With
// Save as defaults it also stores them in the session configuration and
// reports saveLogs.
func (a *App) applyLogOptions(target viewerOptionsTarget, msg ViewOptionsCommittedMsg) (restart tea.Cmd, saveLogs bool) {
	lt, ok := target.(logOptionsTarget)
	if !ok || msg.Logs == nil {
		return nil, false
	}
	opts := LogOptions{
		TailLines:    msg.Logs.TailLines,
		SinceSeconds: msg.Logs.SinceSeconds,
		Timestamps:   msg.Logs.Timestamps,
		Previous:     msg.Logs.Previous,
		Container:    msg.Logs.Container,
	}
	restart = lt.SetLogOptions(opts)
	if !msg.SaveDefault {
		return restart, false
	}
	// Previous belongs to one container's history, not a default.
	a.cfg.Viewer.Logs = appconfig.LogsViewerConfig{
		Tail:       opts.TailLines,
		Since:      metav1.Duration{Duration: time.Duration(opts.SinceSeconds) * time.Second},
		Timestamps: opts.Timestamps,
	}
	return restart, true
}

// layoutViewOptionsModal makes modal the options window for content: half
// as wide as its panel, at least 36 columns, and as tall as the content.
func (a *App) layoutViewOptionsModal(modal *Modal, content *ViewOptionsModel, panelIdx int, background string) {
	a.configureModalWindowFunc(modal, content, panelIdx, background, func() (int, int) {
		leftPanelWidth, rightPanelWidth := a.panelWidths()
		panelWidth := leftPanelWidth
		if panelIdx == 1 {
			panelWidth = rightPanelWidth
		}
		if panelWidth <= 0 {
			panelWidth = max(24, max(a.width/2, a.width))
		}
		return max(panelWidth/2, 36), max(content.ContentHeight()+2, 6)
	})
}

// modalPanelMetrics returns the width and the left offset of the panel a
// modal belongs to, or of the whole screen for a centered modal
// (panelIdx < 0).
func (a *App) modalPanelMetrics(panelIdx int) (panelWidth, panelOffset int, centered bool) {
	leftWidth, rightWidth := a.panelWidths()
	panelOffset = 0
	panelWidth = leftWidth
	centered = panelIdx < 0
	if centered {
		panelWidth = a.width
		panelOffset = 0
	} else if panelIdx == 1 {
		panelWidth = rightWidth
		panelOffset = leftWidth
	}
	if panelWidth <= 0 {
		panelWidth = max(24, max(a.width/2, a.width))
		panelOffset = 0
	}
	return panelWidth, panelOffset, centered
}

// setBackdrop sets what a windowed dialog draws around itself. Without an
// explicit background it draws the panels live, on every render, so what
// they show keeps moving behind the dialog: the Info panel beside a drain
// dialog shows the evicted pods leave. A snapshot taken when the dialog
// opened kept them, and a "loading" value, until it closed. A provider a
// reused modal kept from another dialog is cleared.
func (a *App) setBackdrop(modal *Modal, background string) {
	if background != "" {
		modal.SetWindowedBackgroundProvider(nil)
		return
	}
	modal.SetWindowedBackgroundProvider(func() string {
		view, _ := a.renderMainView()
		return view
	})
}

// configureModalWindow makes modal a window for content over panel
// panelIdx (the screen when negative), sized and placed by fitModalWindow.
// The fallback size counts for content that does not report its own. A
// resize fits the window again (resizeModals).
func (a *App) configureModalWindow(modal *Modal, content any, panelIdx int, background string, fallbackWinW, fallbackWinH int) {
	a.configureModalWindowFunc(modal, content, panelIdx, background, func() (int, int) { return fallbackWinW, fallbackWinH })
}

// configureModalWindowFunc is configureModalWindow for a fallback size
// that depends on the screen or the panels: fallback runs at each fit, so
// a resize gives the window the size a dialog opened at the new size gets.
func (a *App) configureModalWindowFunc(modal *Modal, content any, panelIdx int, background string, fallback func() (winW, winH int)) {
	modal.SetWindowed(0, 0, background)
	a.setBackdrop(modal, background)
	modal.refit = func() {
		winW, winH := fallback()
		a.fitModalWindow(modal, content, panelIdx, winW, winH)
	}
	modal.refit()
}

// contentWindow is the fallback window of content that needs w x h cells:
// as wide as the content, within the screen less three columns on each
// side, and at least 30 columns.
func (a *App) contentWindow(w, h int) func() (winW, winH int) {
	return func() (int, int) { return min(w+2, max(30, a.width-6)), h + 2 }
}

// fitModalWindow sizes and places the window of a dialog that belongs to
// panel panelIdx (or to the screen when it is negative). The dialog may
// be as wide as the screen: cut to its panel, a confirmation lost the end
// of its kubectl command (#382). A dialog that fits its panel stays
// centered over it; a wider one is centered on the screen, as mc centers
// its dialogs.
func (a *App) fitModalWindow(modal *Modal, content any, panelIdx, fallbackWinW, fallbackWinH int) {
	panelWidth, panelOffset, centered := a.modalPanelMetrics(panelIdx)
	panelHeight := a.panelsHeight()
	headerOffset := a.menuBarRows() + panelHeaderOffset
	maxFrameWidth := max(a.width-4, 6)
	maxFrameHeight := max(min(panelHeight-2, a.height-4), 6)
	maxContentWidth := max(1, maxFrameWidth-2)
	maxContentHeight := max(1, maxFrameHeight-2)

	innerW := max(1, fallbackWinW-2)
	innerH := max(1, fallbackWinH-2)
	if fallbackWinW <= 0 || innerW <= 0 {
		innerW = maxContentWidth
	}
	if fallbackWinH <= 0 || innerH <= 0 {
		innerH = maxContentHeight
	}
	if sizer, ok := content.(ModalSizer); ok {
		if prefW, prefH := sizer.PreferredSize(maxContentWidth, maxContentHeight); prefW > 0 || prefH > 0 {
			if prefW > 0 {
				innerW = min(prefW, maxContentWidth)
			}
			if prefH > 0 {
				innerH = min(prefH, maxContentHeight)
			}
		}
	}
	if innerW > maxContentWidth {
		innerW = maxContentWidth
	}
	if innerH > maxContentHeight {
		innerH = maxContentHeight
	}
	winW := innerW + 2
	winH := innerH + 2
	if winW > maxFrameWidth {
		winW = maxFrameWidth
		innerW = max(1, winW-2)
	}
	if winH > maxFrameHeight {
		winH = maxFrameHeight
		innerH = max(1, winH-2)
	}
	if setter, ok := content.(interface{ SetDimensions(int, int) }); ok {
		setter.SetDimensions(innerW, innerH)
	}
	modal.SetDimensions(a.width, a.height)
	modal.winWidth, modal.winHeight = winW, winH

	offsetX := panelOffset + max(0, (panelWidth-winW)/2)
	if winW > panelWidth-2 {
		centered = true
	}
	panelUsable := max(0, panelHeight-headerOffset-1)
	offsetY := headerOffset
	if panelUsable > winH {
		offsetY += (panelUsable - winH) / 2
	}
	if offsetY < headerOffset {
		offsetY = headerOffset
	}
	maxOffsetY := max(0, (a.height-1)-winH)
	if offsetY > maxOffsetY {
		offsetY = maxOffsetY
	}
	if centered {
		offsetX = max(0, (a.width-winW)/2)
		offsetY = min(headerOffset+max(0, (panelHeight-winH)/2), maxOffsetY)
	}
	modal.SetWindowOffset(offsetX, offsetY)
}

func (a *App) createNamespaceForPanel(panel *Panel) tea.Cmd {
	if panel == nil {
		panel = a.activePanelRef()
	}
	if panel == nil {
		return nil
	}
	// The namespace goes into the cluster the panel's list shows.
	conn := a.connOfPanel(panel)
	if cmd := a.refuseReadOnly(conn.name(), "Create namespace", access.CreateNamespaceChecks()...); cmd != nil {
		return cmd
	}
	if conn == nil || conn.kctx == nil {
		if a.toastLogger != nil {
			a.enqueueCmd(a.toastLogger.Errorf("No active context for namespace creation"))
		}
		return nil
	}
	if panel.GetCurrentPath() != "/namespaces" {
		if a.toastLogger != nil {
			a.enqueueCmd(a.toastLogger.Errorf("Create namespace is only available at /namespaces"))
		}
		return nil
	}
	a.namespaceCreatePanel = a.panelIndex(panel)
	a.namespaceCreateConn = conn
	modal := a.modalManager.modals["namespace_create"]
	if modal == nil {
		a.namespaceCreatePanel = -1
		a.namespaceCreateConn = nil
		return nil
	}
	if a.namespaceInput == nil {
		model, ok := modal.content.(*NamespaceCreateModel)
		if !ok {
			return nil
		}
		a.namespaceInput = model
	}
	a.namespaceInput.Reset()
	a.namespaceInput.SetTarget(conn.name(), a.readOnlyFor(conn.name()))
	modal.SetContent(a.namespaceInput)
	a.configureModalWindow(modal, a.namespaceInput, a.namespaceCreatePanel, "", 30, 6)
	modal.SetOnClose(func() tea.Cmd {
		a.namespaceInput.Reset()
		return nil
	})
	a.showModal("namespace_create")
	return nil
}

func (a *App) deleteResourceForPanel(panel *Panel) tea.Cmd {
	panelIdx := a.activePanel
	if panel == nil {
		panel = a.activePanelRef()
	} else {
		if idx := a.panelIndex(panel); idx >= 0 {
			panelIdx = idx
		}
	}
	if panel == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	item, ok := panel.SelectedNavItem(ctx)
	cancel()
	if !ok || item == nil {
		return nil
	}
	obj, ok := item.(models.ObjectItem)
	if !ok {
		return nil
	}
	target, err := deleteTargetFor(panelIdx, obj)
	if err != nil {
		return a.ShowToast(fmt.Sprintf("Cannot delete %s: %v", objectLabel(obj.GVR(), itemKind(obj), obj.Namespace(), obj.Name()), err), 5*time.Second)
	}
	// The object goes on the cluster it was read from; read-only mode of
	// that context decides, whichever panel is active.
	if cmd := a.refuseReadOnly(target.context, "Delete", access.DeleteChecks(objectAccessTarget(obj))...); cmd != nil {
		return cmd
	}
	a.pendingDelete, a.pendingDeleteSet = &target, nil
	var named *deleteTarget
	if takesOthersAlong(target.gvr) {
		named = &target
	}
	return a.showDeleteDialog(func(m *DeleteConfirmModel) { m.Configure(target.label, target.context) }, named)
}

// showDeleteDialog opens the F8 dialog with the content configure sets.
// The caller records what a Yes deletes; closing the dialog forgets it.
// With named, an object whose delete takes others with it, the dialog asks
// for its name and the returned command counts what goes with it.
func (a *App) showDeleteDialog(configure func(*DeleteConfirmModel), named *deleteTarget) tea.Cmd {
	modal := a.modalManager.modals["delete_confirm"]
	if modal == nil {
		return nil
	}
	if a.deleteConfirm == nil {
		model, ok := modal.content.(*DeleteConfirmModel)
		if !ok {
			return nil
		}
		a.deleteConfirm = model
	}
	a.stopDeleteImpact()
	configure(a.deleteConfirm)
	var count tea.Cmd
	if named != nil {
		count = a.startDeleteImpact(*named)
	}
	modal.SetContent(a.deleteConfirm)
	modal.refit = a.layoutDeleteDialog
	a.layoutDeleteDialog()
	a.setBackdrop(modal, "")
	modal.SetOnClose(func() tea.Cmd {
		a.pendingDelete, a.pendingDeleteSet = nil, nil
		a.stopDeleteImpact()
		return nil
	})
	a.showModal("delete_confirm")
	return count
}

// layoutDeleteDialog sizes the F8 dialog's window to its content, which
// grows when the count of what goes with the object arrives.
func (a *App) layoutDeleteDialog() {
	modal := a.modalManager.modals["delete_confirm"]
	if modal == nil || a.deleteConfirm == nil {
		return
	}
	a.deleteConfirm.SetDimensions(max(20, a.width-4), max(5, a.height-6))
	modal.SetDimensions(a.width, a.height)
	winW := max(min(max(50, a.width/2), a.width-4), 40)
	// The frame fits the content exactly: two border lines around it.
	winH := min(a.deleteConfirm.Height(winW-2)+2, max(5, a.height-4))
	modal.SetWindowed(winW, winH, "")
}

// createNamespaceWithName creates the namespace in the cluster of the
// panel the dialog was opened from. When that panel switched its context
// meanwhile, nothing is created: the name was typed for the old one.
func (a *App) createNamespaceWithName(name string) tea.Cmd {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	conn := a.namespaceCreateConn
	if idx := a.namespaceCreatePanel; conn != nil && (idx == 0 || idx == 1) && a.ownConn(idx) != conn {
		a.namespaceCreatePanel, a.namespaceCreateConn = -1, nil
		return a.ShowToast(fmt.Sprintf("Namespace %s not created: the %s panel switched from %s to %s", name, panelName(idx), conn.name(), a.ownConn(idx).name()), 5*time.Second)
	}
	if conn == nil {
		conn = a.activeConn()
	}
	if cmd := a.refuseReadOnly(conn.name(), "Create namespace", access.CreateNamespaceChecks()...); cmd != nil {
		return cmd
	}
	cl, root := conn.cluster(), a.ctx
	return a.withBusy("Create namespace", 300*time.Millisecond, func() tea.Msg {
		if cl == nil {
			return namespaceCreatedMsg{name: name, err: fmt.Errorf("cluster not ready")}
		}
		ctx, cancel := context.WithTimeout(root, requestTimeout)
		defer cancel()
		ctrllog.FromContext(root).WithName("namespace").Info("create namespace", "context", conn.name(), "gvr", "v1/namespaces", "name", name)
		ns := &corev1.Namespace{Name: name}
		if err := cl.GetClient().Create(ctx, ns); err != nil {
			return namespaceCreatedMsg{name: name, err: err}
		}
		return namespaceCreatedMsg{name: name}
	})
}

// performDelete deletes the confirmed object instance on the cluster it
// was read from; see executeDelete.
func (a *App) performDelete(target deleteTarget) tea.Cmd {
	checks := access.DeleteChecks(access.Target{Resource: target.gvr, Namespace: target.namespace, Name: target.name})
	if cmd := a.refuseReadOnly(target.context, "Delete", checks...); cmd != nil {
		return cmd
	}
	root := a.ctx
	return a.withBusy("Delete", 300*time.Millisecond, func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, requestTimeout)
		defer cancel()
		return executeDelete(ctx, target)
	})
}

func (a *App) openViewerForPanel(panel *Panel) tea.Cmd {
	if panel == nil {
		return nil
	}
	if panel.Mode() == PanelModeLogs {
		return a.expandPanelLogs(panel)
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	item, ok := panel.SelectedNavItem(ctx)
	if !ok || item == nil {
		return nil
	}
	if _, isBack := item.(models.Back); isBack {
		return nil
	}
	_, conn := a.selectedRow(ctx, panel)
	if wl, ok := item.(models.WorkloadLogsProvider); ok {
		return a.openWorkloadLogs(conn, item, wl)
	}
	if logs, ok := item.(models.LogsProvider); ok {
		return a.openLogsViewer(conn, item, logs.LogsSpec())
	}
	if paged, ok := item.(models.PagedViewable); ok {
		return a.openFileView(panel, item, paged)
	}
	viewable, ok := item.(models.Viewable)
	if !ok {
		type vc interface {
			ViewContent() (string, string, string, string, string, error)
		}
		alt, okAlt := item.(vc)
		if !okAlt {
			return nil
		}
		viewable = alt
	}
	title, body, lang, mime, filename, err := viewable.ViewContent()
	if err != nil {
		if errors.Is(err, models.ErrNoViewContent) {
			return nil
		}
		if a.toastLogger != nil {
			a.enqueueCmd(a.toastLogger.Errorf("View failed: %v", err))
		}
		return nil
	}
	a.showTextViewer(panel, item, viewerBody{title, body, lang, mime, filename}, viewable.ViewContent)
	return nil
}

// viewerEditCallback returns the F4 handler of a viewer of item, or nil
// when F4 does not edit it.
func (a *App) viewerEditCallback(panel *Panel, item models.Item) func() tea.Cmd {
	_, isObject := item.(models.ObjectItem)
	_, isLocalFile := item.(*models.LocalFileItem)
	if isObject || isLocalFile {
		return func() tea.Cmd { return a.editSelectionForPanel(panel) }
	}
	return nil
}

// viewerBody is what a text viewer shows.
type viewerBody struct {
	title, body, lang, mime, filename string
}

// viewerReread reads the content of a viewer again for C-r.
type viewerReread = func() (title, body, lang, mime, filename string, err error)

// showTextViewer shows text in the F3 viewer; reread, when set, reads it
// again for C-r.
func (a *App) showTextViewer(panel *Panel, item models.Item, text viewerBody, reread viewerReread) {
	title, filename := text.title, text.filename
	if filename == "" {
		filename = title
	}
	view := NewTextViewer(title, text.body, text.lang, text.mime, filename, a.viewerTheme(), a.viewerEditCallback(panel, item), nil, func() tea.Cmd {
		a.hideModal()
		return nil
	})
	wrap := a.cfg != nil && strings.EqualFold(a.cfg.Viewer.Mode, appconfig.ViewerModeWrap)
	if prose, ok := item.(models.WrappedViewable); ok && prose.WrapView() {
		wrap = true
	}
	view.SetWrapMode(wrap)
	view.SetCommand(itemViewCommand(item))
	view.SetOnOptions(func() tea.Cmd { return a.showViewerOptionsModal(view) })
	if reread != nil {
		view.SetReread(reread)
	}
	a.showViewerModal(a.modalTitleFromItem(item, title), view, nil)
}

// openFileView opens a file for F3: whole and highlighted when it is
// small, in pages when it is large.
func (a *App) openFileView(panel *Panel, item models.Item, paged models.PagedViewable) tea.Cmd {
	view, err := paged.OpenFileView(a.ctx)
	if err != nil {
		if a.toastLogger != nil {
			a.enqueueCmd(a.toastLogger.Errorf("View failed: %v", err))
		}
		return nil
	}
	if view.Source == nil {
		a.showTextViewer(panel, item, viewerBody{title: view.Title, body: view.Body, filename: view.Filename}, wholeFileReread(a.ctx, paged))
		return nil
	}
	var pv *PagedViewer
	pv = NewPagedViewer(a.ctx, view, a.viewerTheme(), a.viewerEditCallback(panel, item), func() tea.Cmd {
		pv.Close()
		a.hideModal()
		return nil
	})
	pv.SetWrapMode(a.cfg != nil && strings.EqualFold(a.cfg.Viewer.Mode, appconfig.ViewerModeWrap))
	pv.SetCommand(itemViewCommand(item))
	pv.SetOnOptions(func() tea.Cmd { return a.showViewerOptionsModal(pv) })
	pv.SetReopen(paged.OpenFileView)
	a.showViewerModal(a.modalTitleFromItem(item, view.Title), pv, pv.Close)
	pv.SetDimensions(a.width, max(1, a.height-1))
	return pv.Init()
}

// wholeFileReread reads a file that F3 showed whole again, with the same
// size limit as the first read. A file that grew past the limit is not
// read whole; F3 opens it again in pages.
func wholeFileReread(ctx context.Context, paged models.PagedViewable) viewerReread {
	return func() (title, body, lang, mime, filename string, err error) {
		view, err := paged.OpenFileView(ctx)
		if err != nil {
			return "", "", "", "", "", err
		}
		if view.Source != nil {
			_ = view.Source.Close()
			return "", "", "", "", "", fmt.Errorf("%s is now too large to show whole; F3 opens it again in pages", view.Filename)
		}
		return view.Title, view.Body, "", "", view.Filename, nil
	}
}

// showViewerModal shows content in the fullscreen viewer modal. onClose,
// when set, runs when the modal closes or another viewer replaces it.
func (a *App) showViewerModal(title string, content tea.Model, onClose func()) {
	if a.closeViewer != nil {
		a.closeViewer()
	}
	a.closeViewer = onClose
	modal := NewModal(title, content)
	modal.SetMode(ModalModeFullscreen)
	modal.SetDimensions(a.width, a.height)
	modal.SetCloseOnSingleEsc(false)
	modal.SetCloseOnEscTimeout(true)
	if onClose != nil {
		modal.SetOnClose(func() tea.Cmd {
			onClose()
			return nil
		})
	}
	a.modalManager.Register("yaml_viewer", modal)
	a.showModal("yaml_viewer")
}

// openLogsViewer shows the logs of spec, a row read from conn, full
// screen. The viewer holds conn until it closes, so the panel may switch
// its context meanwhile.
func (a *App) openLogsViewer(conn *panelConn, item models.Item, spec models.LogsSpec) tea.Cmd {
	if conn.cluster() == nil {
		if a.toastLogger != nil {
			a.enqueueCmd(a.toastLogger.Errorf("Logs unavailable: no active cluster"))
		}
		return nil
	}
	cfg := rest.CopyConfig(conn.cluster().GetConfig())
	clientset, err := kubernetes.NewForConfig(rest.AddUserAgent(cfg, "kc-log-viewer"))
	if err != nil {
		if a.toastLogger != nil {
			a.enqueueCmd(a.toastLogger.Errorf("Logs client: %v", err))
		}
		return nil
	}
	// The viewer always follows; the configured defaults fill in the rest.
	// Previous comes from the row.
	spec.Follow = true
	if a.cfg != nil {
		spec = logsSpecWithDefaults(spec, a.cfg.Viewer.Logs)
	}
	parent, cl := a.ctx, conn.cluster()
	open := func(spec models.LogsSpec) (io.ReadCloser, context.CancelFunc, error) {
		ctx, cancel := context.WithCancel(parent)
		stream, err := openResumingLogs(ctx, cl, clientset, spec, "logsViewer")
		if err != nil {
			cancel()
			return nil, nil, err
		}
		return stream, cancel, nil
	}
	title := fmt.Sprintf("logs:%s/%s/%s", spec.Namespace, spec.Pod, spec.Container)
	logsViewer := NewLogsViewer(title, spec, open, a.viewerTheme())
	logsViewer.SetLimits(a.logLimits())
	if lc, ok := item.(models.LogsCommander); ok {
		logsViewer.SetCommandBuilder(lc.LogsCommand)
	} else {
		logsViewer.SetCommand(itemViewCommand(item))
	}
	logsViewer.SetOnOptions(func() tea.Cmd { return a.showViewerOptionsModal(logsViewer) })
	return a.presentLogsViewer(logsViewer, a.modalTitleFromItem(item, title), conn.hold())
}

// presentLogsViewer wires the keys of a logs viewer and shows it full
// screen. Closing it stops its stream and calls release, the end of the
// viewer's hold on its connection; release must be safe to call twice.
func (a *App) presentLogsViewer(logsViewer *LogsViewer, modalTitle string, release func()) tea.Cmd {
	logsViewer.SetWrapMode(a.cfg != nil && strings.EqualFold(a.cfg.Viewer.Mode, appconfig.ViewerModeWrap))
	logsViewer.SetOnFilter(func() tea.Cmd { return a.showLogsFilterModal(logsViewer) })
	a.setupLogFields(logsViewer)
	logsViewer.SetOnClose(func() tea.Cmd {
		// F3 and F10 close the viewer itself; the modal's OnClose does
		// not run then.
		release()
		a.hideModal()
		return nil
	})
	modal := NewModal(modalTitle, logsViewer)
	modal.SetMode(ModalModeFullscreen)
	modal.SetDimensions(a.width, a.height)
	modal.SetCloseOnSingleEsc(false)
	modal.SetCloseOnEscTimeout(true)
	modal.SetOnClose(func() tea.Cmd {
		logsViewer.Close()
		release()
		return nil
	})
	// Register drops a viewer still open under the name without its
	// OnClose, and with it the stream and the hold.
	closeOld := a.closeOpenModal("logs_viewer")
	a.modalManager.Register("logs_viewer", modal)
	a.showModal("logs_viewer")
	return tea.Batch(closeOld, logsViewer.Init())
}

// closeOpenModal hides the dialog shown under name and runs its OnClose.
func (a *App) closeOpenModal(name string) tea.Cmd {
	if a.modalManager == nil {
		return nil
	}
	old, ok := a.modalManager.modals[name]
	if !ok || !old.IsVisible() {
		return nil
	}
	a.hideModalName(name)
	if old.onClose == nil {
		return nil
	}
	return old.onClose()
}

// logsSpecWithDefaults applies the configured viewer.logs defaults to spec.
func logsSpecWithDefaults(spec models.LogsSpec, cfg appconfig.LogsViewerConfig) models.LogsSpec {
	if cfg.Tail != 0 {
		spec.TailLines = cfg.Tail
	}
	if secs := int64(cfg.Since.Seconds()); secs > 0 {
		spec.SinceSeconds = secs
	}
	spec.Timestamps = cfg.Timestamps
	return spec
}

func (a *App) modalTitleFromItem(item models.Item, fallback string) string {
	if item != nil {
		if pa, ok := item.(interface{ Path() []string }); ok {
			if segs := pa.Path(); len(segs) > 0 {
				return "/" + strings.Join(segs, "/")
			}
		}
	}
	if fallback != "" {
		return "/" + fallback
	}
	return "/"
}

func (a *App) viewerTheme() string {
	theme := "dracula"
	if a.cfg != nil && a.cfg.Viewer.Theme != "" {
		theme = a.cfg.Viewer.Theme
	}
	return theme
}

func (a *App) editSelectionForPanel(panel *Panel) tea.Cmd {
	panelIdx := a.activePanel
	if panel == nil {
		panel = a.activePanelRef()
	} else {
		if idx := a.panelIndex(panel); idx >= 0 {
			panelIdx = idx
		}
	}
	if panel == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	item, conn := a.selectedRow(ctx, panel)
	cancel()
	if item == nil {
		return nil
	}
	if local, ok := item.(models.LocalEntryItem); ok {
		return a.editLocalFile(panelIdx, local.LocalPath())
	}
	obj, ok := item.(models.ObjectItem)
	if !ok {
		return nil
	}

	path := panel.GetCurrentPath()
	return a.runKubectlEdit(conn, panelIdx, path, obj)
}

// runKubectlEdit runs kubectl edit for obj, a row read from conn, with
// conn's kubeconfig, context and kc's impersonation. A row that says it
// comes from another context is refused: kubectl would edit an object of
// the same name in conn's cluster.
func (a *App) runKubectlEdit(conn *panelConn, panelIdx int, panelPath string, obj models.ObjectItem) tea.Cmd {
	if inst, ok := obj.(models.InstanceItem); ok {
		if origin := inst.Origin().Context; origin != "" && conn != nil && origin != conn.name() {
			return a.ShowToast(fmt.Sprintf("kubectl edit: the row comes from context %s, the panel shows %s", origin, conn.name()), 5*time.Second)
		}
	}
	if cmd := a.refuseReadOnly(conn.name(), "Edit", access.EditChecks(objectAccessTarget(obj))...); cmd != nil {
		return cmd
	}
	if conn == nil || conn.kctx == nil || conn.kctx.Kubeconfig == nil {
		if a.toastLogger != nil {
			return a.toastLogger.Errorf("kubectl edit: no active kubeconfig")
		}
		return a.ShowToast("kubectl edit unavailable: no active kubeconfig", 5*time.Second)
	}

	log := ctrllog.FromContext(a.ctx).WithName("kubectl_edit")

	namespace := strings.TrimSpace(obj.Namespace())
	if namespace == "" {
		namespace = connNamespace(conn)
	}
	ec := a.execContextFor(conn, namespace)
	if ec.Kubeconfig == "" || ec.Context == "" {
		if a.toastLogger != nil {
			return a.toastLogger.Errorf("kubectl edit: active context has no kubeconfig file")
		}
		return a.ShowToast("kubectl edit failed: active context has no kubeconfig file", 5*time.Second)
	}
	cmd, commandStr := kubectlEditCommand(ec, kubectlResourceRef(obj.GVR(), obj.Name()))

	log.Info("launching kubectl edit", "command", commandStr)

	a.leaveForEditor("kubectl edit exit terminal")

	// The session prints the command on the released terminal and keeps
	// what kubectl prints for the result (#383).
	session := newKubectlEditSession(cmd, commandStr)
	run := a.execCommand
	if run == nil {
		run = tea.Exec
	}
	resource := kubectlResourceName(obj.GVR(), obj.Name())
	return run(session, func(err error) tea.Msg {
		return kubectlEditFinishedMsg{
			err:        err,
			panelIndex: panelIdx,
			resource:   resource,
			output:     session.output(),
		}
	})
}

// leaveForEditor returns the UI to the panels before an editor takes the
// terminal.
func (a *App) leaveForEditor(reason string) {
	if a.modalManager != nil {
		for a.modalManager.IsModalVisible() {
			a.hideModal()
		}
	}
	if a.showTerminal {
		a.showTerminal = false
		if a.terminal != nil {
			a.terminal.SetShowPanels(true)
		}
		a.invalidateView(reason)
		a.invalidateFunctionBar("terminal exit")
		a.invalidateTerminalArea("terminal exit")
	}
}

func kubectlResourceRef(gvr schema.GroupVersionResource, name string) string {
	resource := strings.Join([]string{gvr.Resource, gvr.Version, gvr.Group}, ".")
	return fmt.Sprintf("%s/%s", resource, name)
}

func (a *App) applyStartupIntent() tea.Cmd {
	if a.startupIntentApplied || a.startupIntent.Verb == KubectlVerbNone {
		return nil
	}
	a.startupIntentApplied = true
	defer a.recordHistory(0)
	switch a.startupIntent.Verb {
	case KubectlVerbGet:
		return a.applyStartupIntentGet()
	case KubectlVerbLogs:
		return a.applyStartupIntentLogs()
	case KubectlVerbOverview:
		return a.applyStartupIntentOverview()
	case KubectlVerbDashboard:
		return a.applyStartupIntentDashboard()
	default:
		return nil
	}
}

// startupSelectMsg retries selecting the objects named on the command line.
type startupSelectMsg struct {
	ids     []string
	path    string
	attempt int
}

const (
	startupSelectRetry    = 250 * time.Millisecond
	startupSelectAttempts = 20
)

// selectStartupRows selects ids in the left panel. The list may still be
// loading, so it retries until all ids are selected, the attempts run out,
// or the user has left the folder.
func (a *App) selectStartupRows(ids []string, path string, attempt int) tea.Cmd {
	if a.leftPanel == nil || a.leftPanel.GetCurrentPath() != path {
		return nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	a.leftPanel.SelectRowIDs(ctx, ids)
	cancel()
	if len(a.leftPanel.GetSelectedItems()) >= len(ids) || attempt+1 >= startupSelectAttempts {
		return nil
	}
	return tea.Tick(startupSelectRetry, func(time.Time) tea.Msg {
		return startupSelectMsg{ids: ids, path: path, attempt: attempt + 1}
	})
}

func (a *App) applyStartupIntentGet() tea.Cmd {
	intent := a.startupIntent.Get
	if intent == nil || a.leftNav == nil {
		return nil
	}
	order, groups, err := groupGetTargets(intent)
	if err != nil {
		a.notifyIntentErrorf("kubectl get: %v", err)
		return nil
	}
	ns := a.startupIntentNamespace()
	resolved, warn := a.resolveGetResources(ns, order)
	if len(resolved) == 0 {
		if warn != "" {
			a.notifyIntentErrorf("kubectl get: %s", warn)
		}
		return nil
	}
	if warn != "" {
		a.notifyIntentErrorf("kubectl get: %s", warn)
	}
	if len(order) > 1 {
		idList := make([]string, 0, len(order))
		for _, resName := range order {
			if res, ok := resolved[resName]; ok {
				idList = append(idList, res.rowID)
			}
		}
		if len(idList) == 0 {
			return nil
		}
		return a.selectStartupRows(idList, a.leftPanel.GetCurrentPath(), 0)
	}

	res := resolved[order[0]]
	names := groups[order[0]].Names
	yaml := strings.EqualFold(intent.OutputFormat, "yaml")
	a.setActivePanel(0, "startup get focus left")
	// The type row and the object row may not be there yet on a fresh
	// start; NavigatePanel waits for each of them.
	target := startupTypePath(res)
	if len(names) == 1 {
		target.Elems = append(target.Elems, PathElem{Name: names[0]})
		target.SelectLast = true
	}
	return a.NavigatePanel(0, target, func(err error) tea.Cmd {
		if err != nil {
			a.notifyIntentErrorf("kubectl get %s: %v", res.name, err)
			return nil
		}
		var cmds []tea.Cmd
		if len(names) > 1 {
			cmds = append(cmds, a.selectStartupRows(names, a.leftPanel.GetCurrentPath(), 0))
		}
		if yaml && len(names) > 0 {
			cmds = append(cmds, a.ensureManifestPreview(res, names[0]))
		}
		return tea.Batch(cmds...)
	})
}

// startupLogsTargetMsg carries the container a kc logs intent opens.
type startupLogsTargetMsg struct {
	res    resolvedResource
	intent *LogsIntent
	target logsContainerTarget
	err    error
}

func (a *App) applyStartupIntentLogs() tea.Cmd {
	intent := a.startupIntent.Logs
	if intent == nil || a.leftNav == nil {
		return nil
	}
	ns := strings.TrimSpace(a.startupIntent.Namespace)
	if ns == "" {
		ns = a.currentNamespace()
	}
	if ns == "" {
		ns = corev1.NamespaceDefault
	}
	order := []string{"pods"}
	resolved, warn := a.resolveGetResources(ns, order)
	if warn != "" {
		a.notifyIntentErrorf("kubectl logs: %s", warn)
	}
	res, ok := resolved["pods"]
	if !ok {
		return nil
	}
	// The startup intents open in the left panel.
	cl := a.ownConn(0).cluster()
	if cl == nil {
		a.notifyIntentErrorf("kubectl logs %s: cluster not ready", intent.Pod)
		return nil
	}
	// Choosing the container reads the pod from the API, so it runs off
	// the update goroutine; the navigation starts when it is known.
	parent := a.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, requestTimeout)
		defer cancel()
		target, err := resolveLogsContainer(ctx, cl, res.namespace, intent)
		return startupLogsTargetMsg{res: res, intent: intent, target: target, err: err}
	}
}

// startStartupLogs walks the left panel to the logs row of the chosen
// container and opens the logs viewer.
func (a *App) startStartupLogs(msg startupLogsTargetMsg) tea.Cmd {
	intent := msg.intent
	if msg.err != nil {
		a.notifyIntentErrorf("kubectl logs %s: %v", intent.Pod, msg.err)
		return nil
	}
	a.setActivePanel(0, "startup logs focus left")
	target := startupTypePath(msg.res)
	target.Elems = append(target.Elems,
		PathElem{Name: intent.Pod},
		PathElem{ID: msg.target.SectionID},
		PathElem{ID: msg.target.Container},
		PathElem{ID: "logs_latest"},
	)
	target.SelectLast = true
	return a.NavigatePanel(0, target, func(err error) tea.Cmd {
		if err != nil {
			a.notifyIntentErrorf("kubectl logs %s: %v", intent.Pod, err)
			return nil
		}
		return a.openLogsViewerForIntent(intent)
	})
}

// startupIntentNamespace is the namespace a kc get intent opens: the
// all-namespaces scope with -A, else -n, else the context's namespace, else
// default.
func (a *App) startupIntentNamespace() string {
	if a.allNamespaces {
		return models.AllNamespaces
	}
	if ns := strings.TrimSpace(a.startupIntent.Namespace); ns != "" {
		return ns
	}
	if ns := a.currentNamespace(); ns != "" {
		return ns
	}
	return corev1.NamespaceDefault
}

// currentNamespace is the kubeconfig namespace of the left panel's
// context, where the startup intents open.
func (a *App) currentNamespace() string {
	return connNamespace(a.ownConn(0))
}

// resolveResource resolves a resource name in the left panel's cluster,
// where the startup intents open.
func (a *App) resolveResource(resource string) (schema.GroupVersionResource, bool, error) {
	var zero schema.GroupVersionResource
	cl := a.ownConn(0).cluster()
	if cl == nil {
		return zero, false, fmt.Errorf("cluster not ready")
	}
	mapper := cl.RESTMapper()
	gvr, err := mapper.ResourceFor(schema.GroupVersionResource{Resource: resource})
	if err != nil {
		return zero, false, err
	}
	namespaced := true
	if kind, err := mapper.KindFor(gvr); err == nil {
		if mapping, err := mapper.RESTMapping(kind.GroupKind(), gvr.Version); err == nil && mapping.Scope != nil {
			namespaced = mapping.Scope.Name() == metamapper.RESTScopeNameNamespace
		}
	}
	return gvr, namespaced, nil
}

func resourceRowID(namespace string, gvr schema.GroupVersionResource, namespaced bool) string {
	if namespaced {
		return fmt.Sprintf("%s/%s/%s/%s", namespace, gvr.Group, gvr.Version, gvr.Resource)
	}
	return fmt.Sprintf("%s/%s/%s", gvr.Group, gvr.Version, gvr.Resource)
}

type resolvedResource struct {
	name       string
	gvr        schema.GroupVersionResource
	namespaced bool
	rowID      string
	namespace  string
}

func (a *App) resolveGetResources(namespace string, order []string) (map[string]resolvedResource, string) {
	resolved := make(map[string]resolvedResource, len(order))
	var warn string
	for _, res := range order {
		gvr, namespaced, err := a.resolveResource(res)
		if err != nil {
			if warn == "" {
				warn = fmt.Sprintf("%s: %v", res, err)
			}
			continue
		}
		// namespace is models.AllNamespaces for -A; the callers default
		// an unset namespace.
		resolved[res] = resolvedResource{
			name:       res,
			gvr:        gvr,
			namespaced: namespaced,
			rowID:      resourceRowID(namespace, gvr, namespaced),
			namespace:  namespace,
		}
	}
	return resolved, warn
}

// startupTypePath is the path to the object list of res: the root of its
// namespace (for namespaced types), then the type row. res.namespace is
// models.AllNamespaces for -A, so it is not defaulted here; the intents
// default an unset namespace before they resolve res.
func startupTypePath(res resolvedResource) PanelPath {
	p := PanelPath{Anchor: AnchorRoot, Elems: []PathElem{{Resource: res.gvr.GroupResource()}}}
	if res.namespaced {
		p.Rescope = true
		p.Namespace = res.namespace
	}
	return p
}

// goToResourceFolderIn opens the object list of res in panel idx.
func (a *App) goToResourceFolderIn(idx int, res resolvedResource) error {
	if a.navigatorFor(idx) == nil {
		return fmt.Errorf("navigation not ready")
	}
	ctx, cancel := context.WithTimeout(a.ctx, requestTimeout)
	defer cancel()
	// Namespaced types live in the root of the panel's namespace scope, so
	// rescope the panel when the target is in another namespace.
	// res.namespace is models.AllNamespaces for -A.
	if res.namespaced {
		nsName := res.namespace
		if nsName == "" {
			nsName = corev1.NamespaceDefault
		}
		if a.panelScope[idx] != nsName {
			a.panelScope[idx] = nsName
			a.replaceNavigator(idx, a.newScopedNavigator(idx))
		}
	}
	nav := a.navigatorFor(idx)
	for nav.HasBack() {
		nav.Back()
	}
	steps := []navui.GoToStep{{SelectionID: res.rowID, Enter: true}}
	if _, err := navui.GoTo(ctx, nav, steps); err != nil {
		return err
	}
	a.syncPanelWithNavigator(idx)
	return nil
}

// ensureManifestPreview shows the manifest of object name in the right
// panel.
func (a *App) ensureManifestPreview(res resolvedResource, name string) tea.Cmd {
	if a.rightNav == nil || name == "" {
		return nil
	}
	target := startupTypePath(res)
	target.Elems = append(target.Elems, PathElem{Name: name})
	target.SelectLast = true
	return a.NavigatePanel(1, target, func(err error) tea.Cmd {
		if err != nil {
			a.notifyIntentErrorf("manifest %s/%s: %v", res.name, name, err)
			return nil
		}
		ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
		defer cancel()
		return a.setPanelMode(ctx, a.rightPanel, PanelModeManifest, "manifest preview mode")
	})
}

func (a *App) notifyIntentErrorf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if a.toastLogger != nil {
		a.enqueueCmd(a.toastLogger.Errorf("%s", msg))
	}
}

type logsContainerTarget struct {
	Container string
	SectionID string
}

const (
	logSectionContainers = "containers"
	logSectionInit       = "init"
	logSectionEphemeral  = "ephemeral"
)

func resolveLogsContainer(ctx context.Context, cl *kccluster.Cluster, namespace string, intent *LogsIntent) (logsContainerTarget, error) {
	var zero logsContainerTarget
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	obj, err := cl.GetByGVR(ctx, gvr, namespace, intent.Pod)
	if err != nil {
		return zero, err
	}
	var pod corev1.Pod
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &pod); err != nil {
		return zero, err
	}
	return choosePodContainer(&pod, intent.Container)
}

func choosePodContainer(pod *corev1.Pod, requested string) (logsContainerTarget, error) {
	var zero logsContainerTarget
	req := strings.TrimSpace(requested)
	if req != "" {
		if containsContainer(pod.Spec.Containers, req) {
			return logsContainerTarget{Container: req, SectionID: logSectionContainers}, nil
		}
		if containsContainer(pod.Spec.InitContainers, req) {
			return logsContainerTarget{Container: req, SectionID: logSectionInit}, nil
		}
		if containsEphemeral(pod.Spec.EphemeralContainers, req) {
			return logsContainerTarget{Container: req, SectionID: logSectionEphemeral}, nil
		}
		return zero, fmt.Errorf("container %q not found in pod %s", req, pod.Name)
	}
	if len(pod.Spec.Containers) == 1 {
		return logsContainerTarget{Container: pod.Spec.Containers[0].Name, SectionID: logSectionContainers}, nil
	}
	if len(pod.Spec.Containers) == 0 && len(pod.Spec.InitContainers) == 1 {
		return logsContainerTarget{Container: pod.Spec.InitContainers[0].Name, SectionID: logSectionInit}, nil
	}
	if len(pod.Spec.Containers) == 0 && len(pod.Spec.EphemeralContainers) == 1 {
		return logsContainerTarget{Container: pod.Spec.EphemeralContainers[0].Name, SectionID: logSectionEphemeral}, nil
	}
	if len(pod.Spec.Containers) == 0 && len(pod.Spec.InitContainers) == 0 && len(pod.Spec.EphemeralContainers) == 0 {
		return zero, fmt.Errorf("pod %s has no containers", pod.Name)
	}
	names := make([]string, 0, len(pod.Spec.Containers))
	for _, c := range pod.Spec.Containers {
		names = append(names, c.Name)
	}
	return zero, fmt.Errorf("pod %s has multiple containers (%s); specify -c", pod.Name, strings.Join(names, ", "))
}

func containsContainer(list []corev1.Container, name string) bool {
	for _, c := range list {
		if c.Name == name {
			return true
		}
	}
	return false
}

func containsEphemeral(list []corev1.EphemeralContainer, name string) bool {
	for _, c := range list {
		if c.Name == name {
			return true
		}
	}
	return false
}

func (a *App) openLogsViewerForIntent(intent *LogsIntent) tea.Cmd {
	if intent == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	item, ok := a.leftPanel.SelectedNavItem(ctx)
	if !ok || item == nil {
		return nil
	}
	logsProvider, ok := item.(models.LogsProvider)
	if !ok {
		return nil
	}
	spec := logsProvider.LogsSpec()
	spec.Follow = intent.Follow
	return a.openLogsViewer(a.ownConn(0), item, spec)
}

func (a *App) logCommandToTerminal(command string) {
	if command == "" {
		return
	}
	if _, err := fmt.Fprintf(os.Stdout, "\n[kc] %s\n", command); err != nil {
		ctrllog.FromContext(a.ctx).WithName("terminal").Error(err, "writing command to terminal")
	}
}

func (a *App) refreshPanelAfterEdit(panelIdx int) {
	var panel *Panel
	var nav *navui.Navigator
	if panelIdx == 0 {
		panel = a.leftPanel
		nav = a.leftNav
	} else {
		panel = a.rightPanel
		nav = a.rightNav
	}

	if nav != nil {
		if rf, ok := nav.Current().(interface{ Refresh() }); ok {
			rf.Refresh()
		}
	}

	if panel != nil {
		ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
		panel.RefreshFolder(ctx)
		cancel()
	}
}

//nolint:gocyclo // a chain of early returns, one per reason the item cannot be copied
func (a *App) copyItemForPanel(panel *Panel) tea.Cmd {
	if panel == nil {
		panel = a.activePanelRef()
	}
	if panel == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	item, ok := panel.SelectedNavItem(ctx)
	cancel()
	if !ok || item == nil {
		return nil
	}
	if _, isBack := item.(models.Back); isBack {
		return nil
	}
	if cmd, ok := a.startTransfer(panel); ok {
		return cmd
	}
	if _, ok := item.(*models.PodFSDirItem); ok {
		return a.ShowToast("To copy a directory, open a local directory in the other panel with M-l", 4*time.Second)
	}
	if _, ok := item.(models.LocalEntryItem); ok {
		return a.ShowToast("To copy into a container, open a container folder in the other panel", 4*time.Second)
	}

	if logs, ok := item.(models.LogsProvider); ok {
		ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
		_, conn := a.selectedRow(ctx, panel)
		cancel()
		cl := conn.cluster()
		if cl == nil {
			if a.toastLogger != nil {
				a.enqueueCmd(a.toastLogger.Errorf("Copy unavailable: cluster not ready"))
			}
			return nil
		}
		spec := logs.LogsSpec()
		if spec.TailLines <= 0 {
			spec.TailLines = models.DefaultLogsTailLines
		}
		subject := fmt.Sprintf("logs %s/%s/%s", spec.Namespace, spec.Pod, spec.Container)
		filename := sanitizeFilename(fmt.Sprintf("%s-%s.log", spec.Pod, spec.Container))
		if filename == "" {
			filename = "logs.txt"
		}
		req := &copyRequest{
			subject:  subject,
			filename: filename,
			fetch: func(ctx context.Context) (io.ReadCloser, error) {
				specCopy := spec
				specCopy.Follow = false
				return fetchLogsSnapshot(ctx, cl, specCopy)
			},
		}
		return a.showCopyDialog(req)
	}

	if opener, ok := item.(models.ContentOpener); ok {
		return a.showCopyDialog(a.streamCopyRequest(item, opener))
	}

	viewable, ok := item.(models.Viewable)
	if !ok {
		type viewContentProvider interface {
			ViewContent() (string, string, string, string, string, error)
		}
		alt, ok := item.(viewContentProvider)
		if !ok {
			return nil
		}
		viewable = alt
	}
	title, body, _, _, filename, err := viewable.ViewContent()
	if err != nil {
		if errors.Is(err, models.ErrNoViewContent) {
			return nil
		}
		if a.toastLogger != nil {
			a.enqueueCmd(a.toastLogger.Errorf("Copy failed: %v", err))
		}
		return nil
	}
	if filename == "" {
		filename = filepath.Base(a.modalTitleFromItem(item, title))
	}
	filename = sanitizeFilename(filename)
	if filename == "" {
		filename = "resource.txt"
	}
	return a.showCopyDialog(viewContentCopyRequest(a.modalTitleFromItem(item, title), filename, body))
}

// streamCopyRequest exports a container file as it streams from the
// filesystem session, whatever its size; the viewer's limits do not apply.
func (a *App) streamCopyRequest(item models.Item, opener models.ContentOpener) *copyRequest {
	p := opener.ContentPath()
	filename := sanitizeFilename(p[strings.LastIndexByte(p, '/')+1:])
	if filename == "" {
		filename = "file.txt"
	}
	return &copyRequest{
		subject:  a.modalTitleFromItem(item, p),
		filename: filename,
		fetch:    opener.OpenContent,
		stream:   true,
	}
}

// viewContentCopyRequest copies a viewer body as is. The body may be raw
// bytes (binary ConfigMap and Secret keys), so it must not be transformed.
func viewContentCopyRequest(subject, filename, body string) *copyRequest {
	data := []byte(body)
	return &copyRequest{
		subject:  subject,
		filename: filename,
		fetch: func(context.Context) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(data)), nil
		},
	}
}

func (a *App) showCopyDialog(req *copyRequest) tea.Cmd {
	if req == nil || req.fetch == nil || a.copyInput == nil || a.modalManager == nil {
		return nil
	}
	modal := a.modalManager.modals["copy_local"]
	if modal == nil {
		return nil
	}
	dir := a.copyDialogDir()
	target := filepath.Join(dir, req.filename)
	a.copyInput.Configure(req.subject, target)
	a.configureModalWindow(modal, a.copyInput, -1, "", 0, 0)
	modal.SetOnClose(func() tea.Cmd {
		a.pendingCopy = nil
		if a.copyInput != nil {
			a.copyInput.BlurInputs()
		}
		return nil
	})
	a.pendingCopy = req
	a.showModal("copy_local")
	return a.copyInput.FocusPath()
}

func (a *App) defaultCopyDir() string {
	if strings.TrimSpace(a.lastCopyDir) != "" {
		return a.lastCopyDir
	}
	if wd, err := os.Getwd(); err == nil {
		if abs, err := filepath.Abs(wd); err == nil {
			return abs
		}
		return wd
	}
	if abs, err := filepath.Abs("."); err == nil {
		return abs
	}
	return "."
}

func (a *App) executeCopyRequest(path string) tea.Cmd {
	req := a.pendingCopy
	a.pendingCopy = nil
	if req == nil {
		return nil
	}
	target := strings.TrimSpace(path)
	if target == "" {
		return nil
	}
	return a.withBusy("Copy", 300*time.Millisecond, func() tea.Msg {
		err := a.copyToPath(req, target)
		return copyFinishedMsg{path: target, subject: req.subject, err: err}
	})
}

func (a *App) copyToPath(req *copyRequest, dest string) error {
	dir := filepath.Dir(dest)
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("destination %q is not a directory", dir)
	}
	var reader io.ReadCloser
	var ctx context.Context
	if req.stream {
		// A stream of any length: the timeout bounds a pause, not the copy.
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(a.ctx)
		defer cancel()
		rc, err := req.fetch(ctx)
		if err != nil {
			return err
		}
		reader = newIdleTimeoutReader(rc, copyRequestTimeout, cancel)
	} else {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(a.ctx, copyRequestTimeout)
		defer cancel()
		rc, err := req.fetch(ctx)
		if err != nil {
			return err
		}
		reader = rc
	}
	defer reader.Close() //nolint:errcheck // atomicfile.Write checks stream and destination errors; Close only releases the reader
	// The destination changes only after the whole stream was written, and a
	// new export is private: it may hold decoded Secret values.
	return atomicfile.Write(ctx, dest, reader)
}

type copyRequest struct {
	subject  string
	filename string
	fetch    func(ctx context.Context) (io.ReadCloser, error)
	// stream marks content of any length: copyRequestTimeout then bounds
	// a pause in the stream instead of the whole copy.
	stream bool
}

// idleTimeoutReader cancels its stream when no Read returns data for
// idle, so a stalled stream ends instead of hanging.
type idleTimeoutReader struct {
	io.ReadCloser
	timer *time.Timer
	idle  time.Duration
}

func newIdleTimeoutReader(rc io.ReadCloser, idle time.Duration, cancel context.CancelFunc) *idleTimeoutReader {
	return &idleTimeoutReader{ReadCloser: rc, timer: time.AfterFunc(idle, cancel), idle: idle}
}

func (r *idleTimeoutReader) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if n > 0 {
		r.timer.Reset(r.idle)
	}
	return n, err
}

func (r *idleTimeoutReader) Close() error {
	r.timer.Stop()
	return r.ReadCloser.Close()
}

type copyFinishedMsg struct {
	path    string
	subject string
	err     error
}

func sanitizeFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "." || base == string(filepath.Separator) || base == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case r == '.' || r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "._")
	if out == "" {
		return ""
	}
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

// fetchLogsSnapshot reads the logs of spec from cl once.
func fetchLogsSnapshot(ctx context.Context, cl *kccluster.Cluster, spec models.LogsSpec) (io.ReadCloser, error) {
	if cl == nil {
		return nil, fmt.Errorf("cluster not ready")
	}
	cfg := rest.CopyConfig(cl.GetConfig())
	clientset, err := kubernetes.NewForConfig(rest.AddUserAgent(cfg, "kc-copy-logs"))
	if err != nil {
		return nil, err
	}
	if spec.Namespace == "" || spec.Pod == "" {
		return nil, fmt.Errorf("logs spec incomplete")
	}
	opts := spec.PodLogOptions()
	opts.Follow = false
	ctrllog.FromContext(ctx).WithName("copyLogs").Info("client logs snapshot", "gvr", "v1/pods", "namespace", spec.Namespace, "pod", spec.Pod, "container", spec.Container)
	req := clientset.CoreV1().Pods(spec.Namespace).GetLogs(spec.Pod, opts)
	return req.Stream(ctx)
}

// RunConfig allows callers to customize the UI startup.
type RunConfig struct {
	// Context, when non-empty, is the kubeconfig context kc starts in
	// instead of the current context. kubeconfig is not changed.
	Context string
	// Namespace is the namespace both panels start in (-n).
	Namespace string
	// AllNamespaces starts both panels in the all-namespaces scope (-A). It
	// wins over Namespace, as in kubectl.
	AllNamespaces bool
	StartupIntent StartupIntent
	// DebugLogPath, when non-empty, points to the UI log file (e.g., ~/.kc/debug.log).
	DebugLogPath string
	// SwitchToFileLogger is called right before the UI program starts. Allows callers
	// to stop logging to stderr once bubbletea takes over the terminal.
	SwitchToFileLogger func()
	ImpersonateUser    string
	ImpersonateUID     string
	ImpersonateGroups  []string
	// ReadOnly is the command line's read-only choice: --readonly forces it
	// on, --write forces it off, neither leaves it to the config.
	ReadOnly ReadOnlyOverride
}

// Run starts the application
func Run(ctx context.Context, cfg RunConfig) error {
	baseLog := ctrllog.FromContext(ctx)
	ctx = ctrllog.IntoContext(ctx, baseLog.WithName("startup"))
	log := ctrllog.FromContext(ctx)
	app := NewApp()
	app.namespaceOverride = strings.TrimSpace(cfg.Namespace)
	app.contextOverride = strings.TrimSpace(cfg.Context)
	app.allNamespaces = cfg.AllNamespaces
	if app.allNamespaces {
		app.namespaceOverride = ""
	}
	app.startupIntent = cfg.StartupIntent
	app.impersonateUser = strings.TrimSpace(cfg.ImpersonateUser)
	app.impersonateUID = strings.TrimSpace(cfg.ImpersonateUID)
	app.impersonateGroups = append([]string(nil), cfg.ImpersonateGroups...)
	app.readOnlyOverride = cfg.ReadOnly

	// Read the configuration and pick the start context, local files only;
	// connecting runs in the UI, which draws the connecting screen
	// meanwhile (best-effort; the UI can still run without a connection).
	log.Info("initializing data")
	if err := app.beginConfigAndStartup(ctx); err != nil {
		if _, ok := errors.AsType[*startContextError](err); ok {
			// No context to start in is a usage error: stop before the
			// UI takes over the terminal, and write nothing to it.
			app.cancel()
			return err
		}
		// The UI starts without a connection and its lists say why;
		// a line printed here would show only after kc exits.
		log.Error(err, "starting without a connection")
		app.showStartProblem(err, "")
	}
	// Runs after the cleanup below, once the program has stopped.
	defer resetKeyboardProtocol()
	if cfg.DebugLogPath != "" {
		log.Info("initialization complete, launching UI; check debug.log for further log output while the UI is running", "debugLogPath", cfg.DebugLogPath)
	} else {
		log.Info("initialization complete, launching UI")
	}

	// Create program with proper options
	p := tea.NewProgram(
		app,
		tea.WithoutSignalHandler(), // Handle signals ourselves
	)

	// Set up signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go forwardQuitSignals(sigChan, &app.interrupts, p.Quit)

	if cfg.SwitchToFileLogger != nil {
		cfg.SwitchToFileLogger()
		// Refresh contexts so logs use the file-only, unnamed logger (no lingering "startup" name).
		app.ctx = ctrllog.IntoContext(app.ctx, baseLog)
	}

	// Ensure terminal is reset on exit
	defer func() {
		// Delete the pod of an open node shell while the context still
		// carries the logger.
		app.closeNodeShell()
		// Close the embedded terminal/PTY to restore its raw mode
		if app.terminal != nil {
			_ = app.terminal.Close()
		}
		// Stop background resources
		app.releasePanelConns()
		app.stopPortForwards()
		if app.clPool != nil {
			app.clPool.Stop()
		}
		app.closeKubeconfigFiles()
		app.cancel()
	}()

	_, err := p.Run()
	// The terminal frees the images of the dashboard and of Info only
	// when told to.
	if seq := app.releaseAllImages(); seq != "" {
		_, _ = os.Stdout.WriteString(seq)
	}
	if err != nil {
		fmt.Printf("Error running application: %v\n", err)
		return err
	}

	return nil
}

// resetKeyboardProtocol runs, after the UI exits, the manual sequence that
// turns the kitty keyboard protocol off: hop to the alternate screen, push
// zero flags, return to the primary screen. Run skips it when it stops
// before the UI starts, so a usage error is not mixed with escape
// sequences.
func resetKeyboardProtocol() {
	_, _ = os.Stdout.WriteString("\033[?1049h" + // alt screen on
		"\033[>u" + // kitty: push zero (disable)
		"\033[?1049l") // back to primary
}

// initConfigAndData reads the configuration file, then builds the data
// model, waiting for the start context's server. Tests use it; Run uses
// beginConfigAndStartup and connects while the UI draws. initData makes
// the clusters, the panels and their folders with the settings of that
// moment, and a folder keeps the panel configuration it was given, so the
// file comes first. What a file that does not load in full leaves in
// place is described by loadConfig.
func (a *App) initConfigAndData(ctx context.Context) error {
	a.loadConfig()
	return a.initData(ctx)
}

// beginConfigAndStartup reads the configuration file and picks the start
// context. Init then connects to it while View draws the connecting
// screen.
func (a *App) beginConfigAndStartup(ctx context.Context) error {
	a.loadConfig()
	st, err := a.beginStartup(ctx)
	if err != nil {
		return err
	}
	a.startup = st
	return nil
}

// initData discovers kubeconfigs, selects the start context, connects to
// it and wires navigation, all before it returns.
func (a *App) initData(ctx context.Context) error {
	st, err := a.beginStartup(ctx)
	if err != nil {
		return err
	}
	return a.finishStartup(st, a.connectStartup(st)())
}

// beginStartup discovers kubeconfigs, selects the start context and
// prepares the cluster pool. It reads local files only. An error for a
// context that cannot be picked is a *startContextError.
func (a *App) beginStartup(ctx context.Context) (*startup, error) {
	log := ctrllog.FromContext(ctx).WithName("init")
	// Kubeconfig manager and discovery
	a.kubeMgr = kubeconfig.NewManager()
	log.Info("discovering kubeconfigs")
	if err := a.kubeMgr.DiscoverKubeconfigs(); err != nil {
		log.Error(err, "failed to discover kubeconfigs")
		if errors.Is(err, fs.ErrNotExist) {
			// No KUBECONFIG and no ~/.kube.
			return nil, a.noContextsError()
		}
		return nil, fmt.Errorf("discover kubeconfigs: %w", err)
	}
	log.Info("kubeconfigs discovered", "count", len(a.kubeMgr.GetKubeconfigs()), "contexts", len(a.kubeMgr.GetContexts()))
	if raw, err := clientcmd.NewDefaultClientConfigLoadingRules().Load(); err == nil {
		a.kubectlCtx = raw.CurrentContext
	}
	// Select the --context, else the current context. Both panels start
	// there.
	var (
		kctx *kubeconfig.Context
		only bool
	)
	if name := strings.TrimSpace(a.contextOverride); name != "" {
		c, err := a.startupContext(name)
		if err != nil {
			log.Error(err, "requested context not found", "context", name)
			return nil, err
		}
		kctx = c
	} else {
		c, onlyOne, err := a.selectCurrentContext()
		if err != nil {
			log.Error(err, "no context to start in")
			return nil, err
		}
		if onlyOne {
			// The notice shows with the panels (finishStartup).
			log.Info("no current-context, starting in the only context", "context", c.Name)
		}
		kctx, only = c, onlyOne
	}
	if kctx == nil {
		err := a.noContextsError()
		log.Error(err, "no context to start in")
		return nil, err
	}
	ctxNamespace := strings.TrimSpace(kctx.Namespace)
	override := strings.TrimSpace(a.namespaceOverride)
	if override != "" {
		log.Info("namespace override requested", "requested", override, "original", ctxNamespace)
		ctxNamespace = override
		kctx.Namespace = override
	}
	nsLog := ctxNamespace
	if nsLog == "" {
		nsLog = "(cluster)"
	}
	log.Info("selected context", "name", kctx.Name, "cluster", kctx.Cluster, "namespace", nsLog)
	// Prepare app context and cluster pool; cluster will be started via pool.Acquire
	a.cancel()
	a.ctx, a.cancel = context.WithCancel(ctx)
	// Forwards live as long as the app context; StopAll ends them on exit.
	a.portForwards = a.newPortForwardRegistry()
	a.clPool = kccluster.NewPool(
		a.cfg.Kubernetes.Clusters.TTL.Duration,
		a.cfg.Kubernetes.Discovery.Refresh.Duration,
	)
	log.Info("starting cluster pool")
	a.clPool.Start()
	k := a.clusterKeyFor(kctx)
	// Discovery refresh events of either panel's cluster wake one loop.
	if a.discoveryCh == nil {
		a.discoveryCh = make(chan struct{}, 1)
	}
	return &startup{kctx: kctx, key: k, host: contextServer(kctx), only: only, since: time.Now()}, nil
}

// finishStartup makes the leases of msg the panels' connections and shows
// the panels. It runs on the UI goroutine. After an acquire error the
// panels stay without a connection and the error is returned; a discovery
// error is reported, and the panels open on the cluster anyway.
func (a *App) finishStartup(st *startup, msg startupConnectedMsg) error {
	log := ctrllog.FromContext(a.ctx).WithName("init")
	if msg.acquireErr != nil {
		return msg.acquireErr
	}
	kctx := st.kctx
	for idx, lease := range msg.leases {
		a.setPanelConn(idx, a.newPanelConn(kctx, st.key, lease))
	}
	if st.only {
		a.enqueueCmd(a.ShowInfo(onlyContextNotice(kctx), onlyContextNoticeTTL))
	}
	// The cluster retries discovery by itself while the error is on the
	// screen. The error is reported only while the cluster still has no
	// successful read, and then as its last read saw it. The first read has
	// ended, so this does not wait.
	if msg.discoveryErr != nil {
		ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
		infos, _, err := msg.leases[0].Cluster().DiscoveredResources(ctx)
		cancel()
		switch {
		case err == nil:
			msg.infos, msg.discoveryErr = infos, nil
		case !errors.Is(err, kccluster.ErrDiscoveryPending):
			msg.discoveryErr = err
		}
	}
	// Discovery-backed catalog (for panel displays)
	if msg.discoveryErr == nil {
		a.leftPanel.SetResourceCatalog(msg.infos)
		a.rightPanel.SetResourceCatalog(msg.infos)
	} else if a.toastLogger != nil {
		a.enqueueCmd(a.toastLogger.Errorf("Cannot read the API discovery of %s: %s", kctx.Name, errorCause(msg.discoveryErr)))
	}
	a.ensureTermContext()
	a.enqueueCmd(a.watchDiscovery())
	// Legacy generic data sources removed; folders provide data directly
	a.leftPanel.SetViewConfig(a.viewConfig)
	a.rightPanel.SetViewConfig(a.viewConfig)
	// Provide contexts count to panels for root display
	a.leftPanel.SetContextCountProvider(func() int { return len(a.kubeMgr.GetContexts()) })
	a.rightPanel.SetContextCountProvider(func() int { return len(a.kubeMgr.GetContexts()) })
	// Initialize per-panel view options from config defaults
	if a.cfg != nil {
		a.leftPanel.SetResourceViewOptions(a.cfg.Resources.ShowNonEmptyOnly, string(a.cfg.Resources.Order))
		a.rightPanel.SetResourceViewOptions(a.cfg.Resources.ShowNonEmptyOnly, string(a.cfg.Resources.Order))
		a.applyResourceOptions(a.leftPanel)
		a.applyResourceOptions(a.rightPanel)
		// Initialize table mode from config defaults
		ctxLeft, cancelLeft := context.WithTimeout(a.ctx, panelContextTimeout)
		a.leftPanel.SetTableMode(ctxLeft, string(a.cfg.Panel.Table.Mode))
		a.leftPanel.SetColumnsMode(ctxLeft, a.cfg.Objects.Columns)
		a.leftPanel.SetObjectOrder(ctxLeft, a.cfg.Objects.Order)
		a.leftPanel.SetNamespaceGrouping(ctxLeft, a.cfg.Objects.GroupByNamespace)
		cancelLeft()
		ctxRight, cancelRight := context.WithTimeout(a.ctx, panelContextTimeout)
		a.rightPanel.SetTableMode(ctxRight, string(a.cfg.Panel.Table.Mode))
		a.rightPanel.SetColumnsMode(ctxRight, a.cfg.Objects.Columns)
		a.rightPanel.SetObjectOrder(ctxRight, a.cfg.Objects.Order)
		a.rightPanel.SetNamespaceGrouping(ctxRight, a.cfg.Objects.GroupByNamespace)
		cancelRight()
		// Initialize columns mode and objects order from config defaults
		a.syncPanelConfig(a.leftPanel)
		a.syncPanelConfig(a.rightPanel)
	}
	// Preview: Use folder-backed rendering starting at root (not contexts listing)
	{
		// Programmatic navigation to current namespace for both panels
		ns := a.initialNamespace()
		if strings.TrimSpace(a.namespaceOverride) == "" {
			ctxNs := connNamespace(a.ownConn(0))
			if ctxNs == "" && ns == corev1.NamespaceDefault {
				log.Info("no namespace set in context; defaulting", "namespace", ns)
			}
		}
		log.Info("initial navigation", "namespace", ns)
		a.goToNamespace(ns)
	}
	log.Info("panel initialization complete")
	return nil
}

// Legacy builder helpers removed (replaced by self-sufficient folders).

// goToNamespace scopes both panels to ns and shows their roots. An empty ns
// is models.AllNamespaces.
func (a *App) goToNamespace(ns string) {
	log := ctrllog.FromContext(a.ctx).WithName("gotoNamespace")
	log.Info("scoping panels", "namespace", ns)
	a.panelScope = [2]string{ns, ns}
	a.rememberPanelNamespace(ns)
	a.replaceNavigator(0, a.newScopedNavigator(0))
	a.replaceNavigator(1, a.newScopedNavigator(1))
	if a.clPool != nil {
		// Keep at most the cluster-scoped cache plus the current namespace
		// cache. Prune after the old navigators are closed, so the caches
		// their folders held are released and can go now.
		a.clPool.PruneNamespaces(ns)
	}
	a.ensureTermContext()
	a.showNavigatorRoot(0)
	a.showNavigatorRoot(1)
	a.installFolderNavHandlers()
	a.recordHistory(0)
	a.recordHistory(1)
	a.scheduleStartupIntent()
}

// installFolderNavHandlers makes Enter and Back in a panel navigate that
// panel. The handler looks the side up when it runs, because swapPanels
// moves a panel to the other side.
func (a *App) installFolderNavHandlers() {
	for _, p := range []*Panel{a.leftPanel, a.rightPanel} {
		p.SetFolderNavHandler(func(back bool, selID string, next models.Folder) {
			idx, ok := a.panelIndexFor(p)
			if !ok {
				return
			}
			a.setActivePanel(idx, "panel folder nav focus")
			a.handleFolderNav(back, selID, next)
		})
	}
}

func (a *App) scheduleStartupIntent() {
	if a.startupIntentScheduled || a.startupIntent.Verb == KubectlVerbNone {
		return
	}
	a.startupIntentScheduled = true
	a.enqueueCmd(func() tea.Msg { return startupIntentMsg{} })
}

func (a *App) initialNamespace() string {
	if a.allNamespaces {
		return models.AllNamespaces
	}
	if ns := strings.TrimSpace(a.namespaceOverride); ns != "" {
		return ns
	}
	if ns := connNamespace(a.ownConn(0)); ns != "" {
		return ns
	}
	return corev1.NamespaceDefault
}

func (a *App) navigatorDepth(nav *navui.Navigator) int {
	if nav == nil {
		return 0
	}
	count := 0
	nav.ForEach(func(models.Folder) { count++ })
	return count
}

func (a *App) syncPanelWithNavigator(panelIdx int) {
	var nav *navui.Navigator
	var panel *Panel
	switch panelIdx {
	case 0:
		nav = a.leftNav
		panel = a.leftPanel
	case 1:
		nav = a.rightNav
		panel = a.rightPanel
	}
	if nav == nil || panel == nil {
		return
	}
	cur := nav.Current()
	hasBack := nav.HasBack()
	ctxSet, cancelSet := context.WithTimeout(a.ctx, panelContextTimeout)
	a.setPanelFolder(ctxSet, panelIdx, cur, hasBack)
	cancelSet()
	panel.SetCurrentPath(a.navigatorPath(nav))
	ctxUse, cancelUse := context.WithTimeout(a.ctx, panelContextTimeout)
	panel.UseFolder(ctxUse, true)
	cancelUse()
}

// handleFolderNav processes back/forward navigation from panels and updates both panels.
func (a *App) handleFolderNav(back bool, selID string, next models.Folder) {
	var nav *navui.Navigator
	var panelSet func(context.Context, models.Folder, bool)
	var panelSelectByID func(context.Context, string)
	var panelReset func(context.Context)
	var panelRef *Panel
	if a.activePanel == 0 {
		if a.leftNav == nil {
			a.leftNav = a.newScopedNavigator(0)
		}
		nav = a.leftNav
		panelSet = func(ctx context.Context, folder models.Folder, hasBack bool) {
			a.setPanelFolder(ctx, 0, folder, hasBack)
		}
		panelSelectByID = func(ctx context.Context, id string) { a.leftPanel.SelectByRowID(ctx, id) }
		panelReset = func(ctx context.Context) { a.leftPanel.ResetSelectionTop(ctx) }
		panelRef = a.leftPanel
	} else {
		if a.rightNav == nil {
			a.rightNav = a.newScopedNavigator(1)
		}
		nav = a.rightNav
		panelSet = func(ctx context.Context, folder models.Folder, hasBack bool) {
			a.setPanelFolder(ctx, 1, folder, hasBack)
		}
		panelSelectByID = func(ctx context.Context, id string) { a.rightPanel.SelectByRowID(ctx, id) }
		panelReset = func(ctx context.Context) { a.rightPanel.ResetSelectionTop(ctx) }
		panelRef = a.rightPanel
	}
	a.cancelJump(a.activePanel)
	if back {
		nav.Back()
	} else if next != nil {
		// Pre-warm the next folder in background to trigger informer/lister start.
		// This shows a spinner if it takes longer than the delay and avoids UI freeze.
		a.enqueueCmd(a.withBusy("Loading", 800*time.Millisecond, func() tea.Msg {
			ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
			defer cancel()
			_ = next.Len(ctx)
			return nil
		}))
		nav.SetSelectionID(selID)
		nav.Push(next)
	}
	cur := nav.Current()
	hasBack := nav.HasBack()
	ctxPanel, cancelPanel := context.WithTimeout(a.ctx, panelContextTimeout)
	panelSet(ctxPanel, cur, hasBack)
	cancelPanel()
	// Update breadcrumbs from navigator state
	if a.activePanel == 0 {
		a.leftPanel.SetCurrentPath(a.navigatorPath(nav))
	} else {
		a.rightPanel.SetCurrentPath(a.navigatorPath(nav))
	}
	if back {
		id := nav.CurrentSelectionID()
		if id != "" {
			ctxSel, cancelSel := context.WithTimeout(a.ctx, panelContextTimeout)
			panelSelectByID(ctxSel, id)
			cancelSel()
		} else {
			ctxReset, cancelReset := context.WithTimeout(a.ctx, panelContextTimeout)
			panelReset(ctxReset)
			cancelReset()
		}
	} else {
		ctxReset, cancelReset := context.WithTimeout(a.ctx, panelContextTimeout)
		panelReset(ctxReset)
		cancelReset()
	}
	a.applyResourceOptions(panelRef)
	a.ensureTermContext()
	a.recordHistory(a.activePanel)
}

// namespaceExists returns true if the namespace exists in the cluster of
// panel idx.
func (a *App) namespaceExists(idx int, ns string) bool {
	if ns == "" {
		return false
	}
	cl := a.ownConn(idx).cluster()
	if cl == nil {
		return false
	}
	gvk := schema.GroupVersionKind{Group: "", Version: "v1", Kind: "Namespace"}
	gvr, err := cl.GVKToGVR(gvk)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(a.ctx, requestTimeout)
	defer cancel()
	if _, err := cl.GetByGVR(ctx, gvr, "", ns); err != nil {
		return false
	}
	return true
}

// logMsg appends Bubble Tea messages to a bounded buffer for later inspection.
func (a *App) logMsg(msg tea.Msg) {
	if a == nil {
		return
	}
	if msgLogLimit == 0 {
		return
	}
	entry := describeTeaMsg(msg)
	a.msgLog = append(a.msgLog, entry)
	if overflow := len(a.msgLog) - msgLogLimit; overflow > 0 {
		copy(a.msgLog, a.msgLog[overflow:])
		a.msgLog = a.msgLog[:len(a.msgLog)-overflow]
	}
}

func describeTeaMsg(msg tea.Msg) string {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		return fmt.Sprintf("tea.WindowSizeMsg(%dx%d)", m.Width, m.Height)
	case tea.KeyMsg:
		return fmt.Sprintf("tea.KeyMsg(%s)", m.String())
	case tea.MouseMsg:
		return fmt.Sprintf("tea.MouseMsg(%s)", m.String())
	case tea.BatchMsg:
		return fmt.Sprintf("tea.BatchMsg(%d cmds)", len(m))
	case fmt.Stringer:
		return fmt.Sprintf("%T(%s)", msg, m.String())
	case error:
		return fmt.Sprintf("error(%v)", m)
	default:
		return fmt.Sprintf("%T", msg)
	}
}

func (c *cachedView) invalidate() { c.valid = false }

func (c *cachedView) set(view string, cursor *tea.Cursor) {
	c.view = view
	if cursor != nil {
		cursorCopy := *cursor
		c.cursor = &cursorCopy
	} else {
		c.cursor = nil
	}
	c.valid = true
}

func (c *cachedView) get() (string, *tea.Cursor, bool) {
	if !c.valid {
		return "", nil, false
	}
	var cursorCopy *tea.Cursor
	if c.cursor != nil {
		cursorValue := *c.cursor
		cursorCopy = &cursorValue
	}
	return c.view, cursorCopy, true
}

func (a *App) invalidateView(reason string) {
	if a == nil {
		return
	}
	if reason != "" {
		ctrllog.FromContext(a.ctx).WithName("ui").Info("view invalidated", "reason", reason)
	}
	a.mainViewCache.invalidate()
}

func (a *App) invalidateFunctionBar(reason string) {
	if a == nil {
		return
	}
	if reason != "" {
		ctrllog.FromContext(a.ctx).WithName("ui").Info("function bar invalidated", "reason", reason)
	}
	if a.functionBar != nil {
		a.functionBar.Invalidate()
	}
}

func (a *App) invalidateTerminalArea(reason string) {
	if a == nil {
		return
	}
	if reason != "" {
		ctrllog.FromContext(a.ctx).WithName("ui").Info("terminal area invalidated", "reason", reason)
	}
	a.terminalAreaCache.invalidate()
}

const namespacePlaceholder = "(no namespace)"

func (a *App) swapPanels() {
	// Swap panel pointers
	a.leftPanel, a.rightPanel = a.rightPanel, a.leftPanel

	// Swap navigators
	a.leftNav, a.rightNav = a.rightNav, a.leftNav

	// Swap configs
	a.leftConfig, a.rightConfig = a.rightConfig, a.leftConfig

	// The namespace scope, the history and any jump belong to the content.
	a.panelScope[0], a.panelScope[1] = a.panelScope[1], a.panelScope[0]
	a.conns[0], a.conns[1] = a.conns[1], a.conns[0]
	a.history[0], a.history[1] = a.history[1], a.history[0]
	a.cancelJump(0)
	a.cancelJump(1)
	a.syncPanelScopeLabels()

	// Detach old listeners
	if a.leftFolderDirtyCancel != nil {
		a.leftFolderDirtyCancel()
		a.leftFolderDirtyCancel = nil
	}
	if a.rightFolderDirtyCancel != nil {
		a.rightFolderDirtyCancel()
		a.rightFolderDirtyCancel = nil
	}

	// Re-attach to new positions
	if a.leftPanel != nil {
		a.attachFolderDirtyListener(0, a.leftPanel.Folder())
	}
	if a.rightPanel != nil {
		a.attachFolderDirtyListener(1, a.rightPanel.Folder())
	}

	// Re-wire command focus/message handlers to the new sides.
	if a.leftPanel != nil {
		a.leftPanel.SetCommandFocusHandler(func(f bool) tea.Cmd { return a.onCommandFocusChanged(0, f) })
		a.leftPanel.SetMessagePoster(a.postFromPanel(0))
	}
	if a.rightPanel != nil {
		a.rightPanel.SetCommandFocusHandler(func(f bool) tea.Cmd { return a.onCommandFocusChanged(1, f) })
		a.rightPanel.SetMessagePoster(a.postFromPanel(1))
	}

	// Invalidate everything
	a.invalidateView("swap panels")
	a.invalidateFunctionBar("swap panels")

	// Toggle active panel so focus follows the content
	a.activePanel = (a.activePanel + 1) % 2
}

// panelNamespaces is a panel's selection and the namespaces it implies.
type panelNamespaces struct {
	item     models.Item
	selected []Item
	// folder is the namespace of the panel's folder; active is the one
	// the selection implies, falling back to folder.
	folder, active string
}

func (a *App) panelNamespaceContext(ctx context.Context, p *Panel) panelNamespaces {
	if p == nil {
		return panelNamespaces{}
	}

	item, _ := p.SelectedNavItem(ctx)
	selectedItems := p.GetSelectedItems()
	folderNamespace := p.namespace(ctx)
	activeNamespace := deriveNamespace(item, selectedItems, folderNamespace)

	return panelNamespaces{item: item, selected: selectedItems, folder: folderNamespace, active: activeNamespace}
}

// startNamespaceCommand runs cfg in panel panelIdx for namespace, which
// the other panel's selection names. conn is the connection the command
// was approved for, the one the namespace was read from. When nobody holds
// it any more, its panel switched, and the command does not start.
func (a *App) startNamespaceCommand(panelIdx int, cfg appconfig.CommandConfig, namespace string, conn *panelConn) tea.Cmd {
	panel := a.panelByIndex(panelIdx)
	if panel == nil {
		return nil
	}
	if conn != nil && a.connByID(conn.connID()) == nil {
		return a.ShowToast(fmt.Sprintf("%s not started: %v", cfg.Name, errContextChanged), 4*time.Second)
	}
	source := a.panelByIndex(1 - panelIdx)
	// A namespace change restarts the command; the context may be read-only
	// by now.
	if refuse := a.refuseCommand(conn.name(), cfg); refuse != nil {
		return refuse
	}
	// The supplier records conn for restarts, the placeholder's too. The
	// frame names conn once the panel is in Command mode.
	panel.SetCommandExecSupplier(a.commandExecFor(panel, source, conn))
	defer a.syncPanelScopeLabels()

	panel.InvalidateRenderCache()

	leftWidth, rightWidth := a.panelWidths()
	panelHeight := a.panelsHeight()
	frameWidth := leftWidth
	if panelIdx == 1 {
		frameWidth = rightWidth
	}

	a.namespaceCommandTarget[panelIdx] = namespace

	if namespace == "" {
		// Disable watch ticks while out of scope.
		a.commandWatchInterval[panelIdx] = 0
		a.commandWatchToken[panelIdx]++
		bc := cfg.Name
		if cfg.Type == appconfig.CommandTypeNamespace {
			bc = fmt.Sprintf("%s (ns: -)", cfg.Name)
		}
		return panel.ShowCommandPlaceholder(a.ctx, cfg, "Not in namespace scope", bc, frameWidth, panelHeight)
	}

	items := []models.Item{namespaceCommandItem{namespace: namespace}}
	start := panel.StartCommand(a.ctx, cfg, items, schema.GroupVersionResource{}, frameWidth, panelHeight)
	var sched tea.Cmd
	ctxCmd, cancelCmd := context.WithTimeout(a.ctx, panelContextTimeout)
	_ = panel.SetCommandWatchInterval(ctxCmd, cfg.WatchInterval.Duration)
	cancelCmd()
	if cfg.WatchInterval.Duration > 0 {
		sched = a.setCommandWatchInterval(panelIdx, cfg.WatchInterval.Duration)
	}
	return tea.Batch(start, sched)
}

func (a *App) maybeRestartNamespaceCommand(panelIdx int, namespace string) tea.Cmd {
	panel := a.panelByIndex(panelIdx)
	if panel == nil {
		ctrllog.FromContext(a.ctx).WithName("namespaceCommand").V(1).Info("ns-follow: skip (no panel)", "panel", panelIdx)
		return nil
	}
	cfg := panel.CommandConfig()
	if cfg == nil || cfg.Type != appconfig.CommandTypeNamespace {
		ctrllog.FromContext(a.ctx).WithName("namespaceCommand").V(1).Info("ns-follow: skip (no namespaced command)", "panel", panelIdx, "mode", panel.Mode())
		return nil
	}
	if panel.Mode() != PanelModeCommand {
		ctrllog.FromContext(a.ctx).WithName("namespaceCommand").V(1).Info("ns-follow: skip (not in command mode)", "panel", panelIdx, "mode", panel.Mode())
		return nil
	}

	ctrllog.FromContext(a.ctx).WithName("namespaceCommand").V(1).Info("ns-follow: namespace change detected",
		"panel", panelIdx,
		"incoming", namespace,
		"currentTarget", a.namespaceCommandTarget[panelIdx],
		"mode", panel.Mode(),
		"cfg", cfg.Name,
	)

	if cfg.Debounce.Duration > 0 {
		ctrllog.FromContext(a.ctx).WithName("namespaceCommand").V(1).Info("ns-follow: debouncing restart",
			"panel", panelIdx,
			"namespace", namespace,
			"delay", cfg.Debounce.Duration,
			"cfg", cfg.Name,
		)
		return tea.Tick(cfg.Debounce.Duration, func(time.Time) tea.Msg {
			return restartNamespaceCommandMsg{PanelIdx: panelIdx, Namespace: namespace}
		})
	}

	return a.restartNamespaceCommand(panelIdx, *cfg, namespace)
}

// restartNamespaceCommand starts the namespace command shown in panel
// panelIdx again, for namespace. It runs in the connection it was approved
// for: when the other panel switched its context since, the namespace
// comes from another cluster, and the panel says so instead.
func (a *App) restartNamespaceCommand(panelIdx int, cfg appconfig.CommandConfig, namespace string) tea.Cmd {
	panel := a.panelByIndex(panelIdx)
	if panel == nil {
		return nil
	}
	conn := commandConnOf(panel)
	if cur := a.ownConn(1 - panelIdx); cur != conn {
		a.commandWatchInterval[panelIdx] = 0
		a.commandWatchToken[panelIdx]++
		leftWidth, rightWidth := a.panelWidths()
		frameWidth := leftWidth
		if panelIdx == 1 {
			frameWidth = rightWidth
		}
		msg := fmt.Sprintf("The %s panel switched from %s to %s; run the command again", panelName(1-panelIdx), conn.name(), cur.name())
		return panel.ShowCommandPlaceholder(a.ctx, cfg, msg, cfg.Name, frameWidth, a.panelsHeight())
	}
	return a.startNamespaceCommand(panelIdx, cfg, namespace, conn)
}

// commandConnOf is the connection the command shown in panel runs in, nil
// when it was started without one.
func commandConnOf(panel *Panel) *panelConn {
	if panel == nil {
		return nil
	}
	if s, ok := panel.commandExec.(panelCommandExec); ok {
		return s.conn
	}
	return nil
}

// emptyUserMenuText says why F2 opens no menu: no custom command is
// configured, or none of them applies to the rows.
func emptyUserMenuText(configured bool) string {
	if configured {
		return "No user menu entry applies here; see Custom commands in help (F1)"
	}
	return "No user menu entries; see Custom commands in help (F1)"
}

//nolint:gocognit,gocyclo // resolves the target namespace through a chain of fallbacks and logs each
func (a *App) showContextMenuForPanel(p *Panel) tea.Cmd {
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()

	cur := a.panelNamespaceContext(ctx, p)
	item, selectedItems, folderNamespace, activeNamespace := cur.item, cur.selected, cur.folder, cur.active

	var otherPanel *Panel
	if a.panelIndex(p) == 0 {
		otherPanel = a.rightPanel
	} else {
		otherPanel = a.leftPanel
	}
	other := a.panelNamespaceContext(ctx, otherPanel)
	otherFolderNamespace, otherActiveNamespace := other.folder, other.active

	targetNamespace := otherActiveNamespace
	if targetNamespace == "" {
		targetNamespace = otherFolderNamespace
	}
	if targetNamespace == "" {
		// Fall back to the current panel's namespace so the arrow reflects a concrete target
		// when the opposite panel isn't namespaced.
		targetNamespace = activeNamespace
	}
	if targetNamespace == "" {
		targetNamespace = namespacePlaceholder
	}

	ctrllog.FromContext(a.ctx).WithName("commandMenu").V(1).Info("building command list",
		"panel", a.panelIndex(p),
		"folderNamespace", folderNamespace,
		"selectedNamespace", activeNamespace,
		"targetNamespace", targetNamespace,
		"selectedCount", len(selectedItems),
		"activeNamespace", activeNamespace,
		"itemType", fmt.Sprintf("%T", item),
	)

	namespaceForApplicability := targetNamespace
	if namespaceForApplicability == "" {
		namespaceForApplicability = activeNamespace
	}

	// Marked rows win over the highlighted row; see docs/adr/0063.
	targets := commandTargets(item, selectedItems)

	// The commands run for p's rows, in the context those rows come
	// from; read-only mode there hides dangerous commands.
	_, conn := a.selectedRow(ctx, p)
	policy := a.policyFor(conn.name())
	var available []appconfig.CommandConfig
	for _, cmd := range a.cfg.Commands {
		if !policy.PermitsCommand(cmd.Dangerous) {
			continue
		}
		if isCommandApplicableToTargets(cmd, targets, namespaceForApplicability) {
			available = append(available, cmd)
		}
	}

	builtin := a.objectActionsFor(p)
	if len(available) == 0 && len(builtin.actions) == 0 {
		// The function key bar grays F2 then; the key says why.
		return a.ShowInfo(emptyUserMenuText(len(a.cfg.Commands) > 0), 3*time.Second)
	}

	// Create selector
	targetPanel := "right panel"
	targetLeft := false
	if a.panelIndex(p) == 1 {
		targetPanel = "left panel"
		targetLeft = true
	}

	selector := NewCommandSelectorModel(available, targetPanel, targetNamespace, targetLeft, a.guardCommand(conn, targets, targetNamespace, func(cmd appconfig.CommandConfig) tea.Cmd {
		a.hideModal()
		if refuse := a.refuseCommand(conn.name(), cmd); refuse != nil {
			return refuse
		}
		// The menu only offers commands that accept len(targets) rows.
		items := targets

		// Fallback GVR for items that carry none; each object item
		// renders with its own GVR.
		var gvr schema.GroupVersionResource
		if len(items) > 0 {
			if obj, ok := items[0].(models.ObjectItem); ok {
				gvr = obj.GVR()
			}
		}

		if cmd.Diagnostic != nil {
			return a.startDiagnostic(p, conn, cmd, items, gvr)
		}

		runPanel := p
		runPanelIdx := a.panelIndex(p)
		if cmd.Type == appconfig.CommandTypeNamespace && otherPanel != nil {
			runPanel = otherPanel
			runPanelIdx = a.panelIndex(otherPanel)
		}

		if cmd.Type == appconfig.CommandTypeNamespace {
			ns := targetNamespace
			if ns == namespacePlaceholder {
				ns = ""
			}
			return a.startNamespaceCommand(runPanelIdx, cmd, ns, conn)
		}

		leftWidth, rightWidth := a.panelWidths()
		panelHeight := a.panelsHeight()
		frameWidth := leftWidth
		if idx := a.panelIndex(runPanel); idx == 1 {
			frameWidth = rightWidth
		}

		runPanel.SetCommandExecSupplier(a.commandExecFor(runPanel, p, conn))
		start := runPanel.StartCommand(a.ctx, cmd, items, gvr, frameWidth, panelHeight)
		a.syncPanelScopeLabels()
		var sched tea.Cmd
		if panelIdx := a.panelIndex(runPanel); panelIdx >= 0 {
			ctxCmd, cancelCmd := context.WithTimeout(a.ctx, panelContextTimeout)
			_ = runPanel.SetCommandWatchInterval(ctxCmd, cmd.WatchInterval.Duration)
			cancelCmd()
			if cmd.WatchInterval.Duration > 0 {
				sched = a.setCommandWatchInterval(panelIdx, cmd.WatchInterval.Duration)
			}
		}
		return tea.Batch(start, sched)
	}), func() tea.Cmd {
		a.hideModal()
		return nil
	})

	selector.AddObjectActions(builtin.actions, func(action objectaction.Action) tea.Cmd {
		a.hideModal()
		return a.prepareObjectAction(builtin, action)
	})

	modal := NewModal("Commands", selector)
	modal.SetCloseOnSingleEsc(true)
	panelIdx := a.panelIndex(p)
	// Rebuild each time so we pick up fresh command lists and selection state.
	a.modalManager.Register("command_menu", modal)
	a.activeCommandSelector = selector
	// Size and position like other panel-scoped modals.
	a.configureModalWindow(modal, selector, panelIdx, "", 48, len(selector.entries)+3)
	modal.SetOnClose(func() tea.Cmd { return nil })
	a.showModal("command_menu")
	return nil
}

type namespaceCommandItem struct {
	namespace string
}

//revive:disable-next-line:function-result-limit models.Item defines this signature.
func (n namespaceCommandItem) Columns() (string, []string, []*lipgloss.Style, bool) {
	return "namespace-placeholder", nil, nil, true
}

func (n namespaceCommandItem) Details() string { return "" }

func (n namespaceCommandItem) Path() []string { return nil }

func (n namespaceCommandItem) GVR() schema.GroupVersionResource { return schema.GroupVersionResource{} }

func (n namespaceCommandItem) Namespace() string { return n.namespace }

func (n namespaceCommandItem) Name() string { return n.namespace }

func (n namespaceCommandItem) SupportsVerb(string) bool { return true }

// itemViewCommand returns the kubectl command that prints what the viewer
// shows for item, or "" when the item has none.
func itemViewCommand(item models.Item) string {
	if vc, ok := item.(interface{ ViewCommand() string }); ok {
		return vc.ViewCommand()
	}
	return ""
}
