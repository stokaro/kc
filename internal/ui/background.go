package ui

// The messages below skip an open dialog (tui/app.Background) and go on to
// the main switch of Update. Dialog results do, so they can close their
// dialog. So do the messages of background wait loops: their handler arms
// the wait again, and if a dialog swallowed one, the loop would stop for
// the rest of the session (no more read errors, panel refreshes or
// discovery updates). tui's own messages, such as the toast's, the busy
// marker's and the panels' Esc timeout, carry the method in tui.

// Dialog results close their dialog.
func (PanelModeSelectedMsg) Background()     {}
func (DeleteConfirmMsg) Background()         {}
func (NamespaceCreateResultMsg) Background() {}
func (CopyToLocalResultMsg) Background()     {}
func (RowFilterResultMsg) Background()       {}
func (markGroupResultMsg) Background()       {}
func (viewNameMsg) Background()              {}

// The count of what goes with an object arrives while its delete dialog is
// open; the dialog decides whether it is stale.
func (deleteImpactMsg) Background() {}

// The wait loops of read errors, folder changes and discovery.
func (readErrorMsg) Background()          {}
func (FolderDirtyMsg) Background()        {}
func (DiscoveryRefreshedMsg) Background() {}

// A switch finishes behind a dialog: the lease it carries must reach the
// panel or be released.
func (contextSwitchedMsg) Background() {}

// The confirmation dialog answers itself.
func (confirmResultMsg) Background() {}

// Node action dialogs answer themselves, and a drain reports progress
// while its dialog is open.
func (nodeMenuChosenMsg) Background()     {}
func (nodeDrainOptionsMsg) Background()   {}
func (nodeCordonPreparedMsg) Background() {}
func (nodeDrainPreparedMsg) Background()  {}
func (nodeConfirmResultMsg) Background()  {}
func (nodeCordonDoneMsg) Background()     {}
func (nodeDrainProgressMsg) Background()  {}
func (nodeDrainDoneMsg) Background()      {}
func (nodeDrainCloseMsg) Background()     {}

// The workload dialogs answer themselves.
func (workloadStepMsg) Background()    {}
func (workloadInputMsg) Background()   {}
func (workloadConfirmMsg) Background() {}
func (workloadDoneMsg) Background()    {}

// The copy dialog drives itself; a swallowed tick would freeze its
// progress and a swallowed result would leave it open for good.
func (transferChoiceMsg) Background() {}
func (transferCancelMsg) Background() {}
func (transferCloseMsg) Background()  {}
func (transferTickMsg) Background()   {}
func (transferDoneMsg) Background()   {}

// Function keys and an open access view redraw from the cache.
func (accessResultMsg) Background() {}

// A comparison started from the context picker finishes after the picker
// closed; another dialog may be open by then.
func (setCompareMsg) Background() {}

// The result names its viewer; it must not be lost when another dialog
// (viewer options) is on top while the manifests load.
func (compareResultMsg) Background() {}

// The port forward dialog answers itself; a forward that finished starting
// reports even when another dialog opened meanwhile.
func (portForwardPlanMsg) Background()    {}
func (portForwardInputMsg) Background()   {}
func (portForwardStartedMsg) Background() {}

// C-s keeps the options dialog open; its result must still show.
func (configSavedMsg) Background() {}

// The editor and the check after it run after the configuration file
// dialog closed; another dialog may be open by then.
func (configEditReadyMsg) Background()    {}
func (configEditFinishedMsg) Background() {}
func (configCheckedMsg) Background()      {}
