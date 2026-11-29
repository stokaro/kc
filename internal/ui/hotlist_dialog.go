package ui

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/hotlist"
	navui "github.com/stokaro/kc/internal/navigation"
	tuimodal "github.com/stokaro/kc/tui/modal"
)

const (
	// hotlistKey is C-\, mc's hotlist key.
	hotlistKey      = "ctrl+\\"
	hotlistModalKey = "hotlist"
	historyModalKey = "history_list"
	// hotlistUndoKey puts back the entry the last Del removed, or the
	// settings the last F4 replaced.
	hotlistUndoKey = "ctrl+z"
)

// hotlistUndo is the hotlist before a removal or a view update.
type hotlistUndo struct {
	entries []hotlist.Entry
	at      int    // the entry to highlight once it is back
	what    string // what comes back, for the message
}

// hotlistEmptyText stands in the empty hotlist for the entries.
const hotlistEmptyText = "No entries yet. Ins adds the active panel's place, F2 saves it as a view."

// locationChoice shows a location as the path, with "context : namespace"
// as the note. Value is the index into the list the choices came from.
func locationChoice(i int, loc navui.Location) scopeChoice {
	label := loc.Path
	if label == "" {
		label = "/"
	}
	note := namespaceScopeLabel(loc.Namespace)
	if loc.Context != "" {
		note = loc.Context + " : " + note
	}
	return scopeChoice{Label: label, Value: strconv.Itoa(i), Note: note}
}

func locationChoices(locs []navui.Location) []scopeChoice {
	out := make([]scopeChoice, 0, len(locs))
	for i, loc := range locs {
		out = append(out, locationChoice(i, loc))
	}
	return out
}

func choiceIndex(c *scopeChoice, n int) (int, bool) {
	if c == nil {
		return 0, false
	}
	i, err := strconv.Atoi(c.Value)
	return i, err == nil && i >= 0 && i < n
}

// hotlistChoices shows bookmarks as their location and saved views by name,
// with the path in the note.
func hotlistChoices(entries []hotlist.Entry) []scopeChoice {
	out := make([]scopeChoice, 0, len(entries))
	for i, e := range entries {
		c := locationChoice(i, e.Location)
		if e.Name != "" {
			c.Label = e.Name
			path := e.Path
			if path == "" {
				path = "/"
			}
			c.Note = path + "  " + c.Note
		}
		if e.View != nil {
			c.Note = "view  " + c.Note
		}
		out = append(out, c)
	}
	return out
}

// loadHotlist reads the hotlist file. A broken file is reported and left
// alone: kc does not overwrite it until the user changes the hotlist.
func (a *App) loadHotlist() tea.Cmd {
	if a.hotlistPath == "" {
		p, err := hotlist.DefaultPath()
		if err != nil {
			return a.ShowToast(err.Error(), 5*time.Second)
		}
		a.hotlistPath = p
	}
	entries, err := hotlist.Load(a.hotlistPath)
	if err != nil {
		return a.ShowToast(err.Error(), 5*time.Second)
	}
	a.hotlist = entries
	return nil
}

// setHotlist saves entries and keeps them when the save works. A change
// ends the undo of the one before: putting the old list back would undo
// this change too.
func (a *App) setHotlist(entries []hotlist.Entry) error {
	if a.hotlistPath == "" {
		return fmt.Errorf("hotlist: no file path")
	}
	if err := hotlist.Save(a.hotlistPath, entries); err != nil {
		return err
	}
	a.hotlist = entries
	a.hotlistUndo = nil
	return nil
}

// changeHotlistUndoably runs change, which saves a new hotlist, and keeps
// the list from before it for C-z. The list operations copy, so the old
// slice stays as it was.
func (a *App) changeHotlistUndoably(at int, what string, change func() error) error {
	before := a.hotlist
	if err := change(); err != nil {
		return err
	}
	a.hotlistUndo = &hotlistUndo{entries: before, at: at, what: what}
	return nil
}

// undoHotlist puts back the hotlist from before the last removal or view
// update.
func (a *App) undoHotlist() tea.Cmd {
	u := a.hotlistUndo
	if u == nil {
		return a.ShowInfo("Nothing to undo: C-z puts back what Del removed or F4 replaced", 3*time.Second)
	}
	if err := a.setHotlist(u.entries); err != nil {
		return a.ShowToast("Cannot undo: "+err.Error(), 3*time.Second)
	}
	a.refreshHotlistDialog(u.at)
	return a.ShowInfo("Put back "+u.what, 2*time.Second)
}

// addCurrentToHotlist adds the active panel's location to the hotlist.
func (a *App) addCurrentToHotlist() (string, error) {
	loc, ok := a.panelLocation(a.activeIndex())
	if !ok {
		return "", fmt.Errorf("the panel has no location")
	}
	entries, added := hotlist.Add(a.hotlist, loc)
	if !added {
		return loc.Path + " is already in the hotlist", nil
	}
	if err := a.setHotlist(entries); err != nil {
		return "", err
	}
	return "Added " + loc.Path, nil
}

// removeFromHotlist removes hotlist entry i and keeps it for C-z.
func (a *App) removeFromHotlist(i int) (string, error) {
	if i < 0 || i >= len(a.hotlist) {
		return "", nil
	}
	label := a.hotlist[i].Label()
	err := a.changeHotlistUndoably(i, label, func() error {
		return a.setHotlist(hotlist.Remove(a.hotlist, i))
	})
	if err != nil {
		return "", err
	}
	return "Removed " + label + "; C-z puts it back", nil
}

// hotlistTitle names the hotlist keys.
const hotlistTitle = "Hotlist: Enter go, Ins add, F2 save view, F4 update, F6 rename, Del remove, C-z undo"

// showHotlist opens the hotlist (C-\): Enter goes to the entry and applies
// a saved view, Ins adds the active panel's location, F2 saves it as a
// named view with its list settings, F4 stores the current settings in the
// highlighted view, F6 renames, Del removes.
func (a *App) showHotlist() tea.Cmd {
	idx := a.activeIndex()
	picker := NewScopePickerModel(hotlistChoices(a.hotlist), "", func(c scopeChoice) tea.Cmd {
		i, ok := choiceIndex(&c, len(a.hotlist))
		if !ok {
			return nil
		}
		target := a.hotlist[i]
		a.hideModal()
		return a.jumpToView(idx, target.Location, true, target.View)
	}, func() tea.Cmd {
		a.hideModal()
		return nil
	})
	picker.onKey = func(key string, c *scopeChoice) (bool, tea.Cmd) {
		switch key {
		case "insert":
			msg, err := a.addCurrentToHotlist()
			if err != nil {
				return true, a.ShowToast("Cannot add to hotlist: "+err.Error(), 3*time.Second)
			}
			a.refreshHotlistDialog(len(a.hotlist) - 1)
			return true, a.ShowInfo(msg, 2*time.Second)
		case "f2":
			return true, a.promptViewName(idx, -1)
		case "f4":
			i, ok := choiceIndex(c, len(a.hotlist))
			if !ok {
				return true, nil
			}
			var msg string
			err := a.changeHotlistUndoably(i, "the old settings of "+a.hotlist[i].Label(), func() error {
				var err error
				msg, err = a.updateSavedView(idx, i)
				return err
			})
			if err != nil {
				return true, a.ShowToast("Cannot update the view: "+err.Error(), 3*time.Second)
			}
			a.refreshHotlistDialog(i)
			return true, a.ShowInfo(msg+"; C-z puts the old settings back", 3*time.Second)
		case "f6":
			i, ok := choiceIndex(c, len(a.hotlist))
			if !ok {
				return true, nil
			}
			return true, a.promptViewName(idx, i)
		case "delete", "f8":
			i, ok := choiceIndex(c, len(a.hotlist))
			if !ok {
				return true, nil
			}
			msg, err := a.removeFromHotlist(i)
			if err != nil {
				return true, a.ShowToast("Cannot remove from hotlist: "+err.Error(), 3*time.Second)
			}
			a.refreshHotlistDialog(-1)
			return true, a.ShowInfo(msg, 3*time.Second)
		case hotlistUndoKey:
			return true, a.undoHotlist()
		}
		return false, nil
	}
	picker.emptyText = hotlistEmptyText
	modal := NewModal(hotlistTitle, picker)
	modal.SetEsc(tuimodal.EscOnce)
	a.screen.Modals().Register(hotlistModalKey, modal)
	a.configureModalWindow(modal, idx, "", hotlistWidth, hotlistHeight(len(a.hotlist)))
	a.showModal(hotlistModalKey)
	return nil
}

// hotlistWidth fits the title with its keys.
const hotlistWidth = 90

// hotlistHeight is the dialog height for n entries.
func hotlistHeight(n int) int { return min(max(n, 4)+3, 20) }

// refreshHotlistDialog shows the current hotlist in the open hotlist
// dialog, with the cursor on entry at (none when at < 0), and fits the
// dialog to the entries. A change made from a dialog on top of the hotlist
// (F2 save, F6 rename) shows when that dialog closes.
func (a *App) refreshHotlistDialog(at int) {
	modal := a.screen.Modals().Window(hotlistModalKey)
	if modal == nil || !modal.IsVisible() {
		return
	}
	picker, ok := modal.Content().(*ScopePickerModel)
	if !ok {
		return
	}
	picker.SetChoices(hotlistChoices(a.hotlist))
	if at >= 0 {
		picker.selectValue(strconv.Itoa(at))
	}
	a.configureModalWindow(modal, a.activeIndex(), "", hotlistWidth, hotlistHeight(len(a.hotlist)))
	a.invalidateView("hotlist changed")
}

// showHistoryList opens the active panel's history (M-H), newest first.
// Choosing an entry moves the history cursor there, like M-y and M-u.
func (a *App) showHistoryList() tea.Cmd {
	idx := a.activeIndex()
	entries, cur := a.panelHistory(idx).Entries()
	choices := locationChoices(entries)
	if cur >= 0 && cur < len(choices) {
		choices[cur].Note += "  current"
	}
	slices.Reverse(choices)
	picker := NewScopePickerModel(choices, strconv.Itoa(cur), func(c scopeChoice) tea.Cmd {
		a.hideModal()
		i, ok := choiceIndex(&c, len(entries))
		if !ok {
			return nil
		}
		loc, ok := a.panelHistory(idx).Go(i)
		if !ok {
			return nil
		}
		return a.jumpTo(idx, loc, false)
	}, func() tea.Cmd {
		a.hideModal()
		return nil
	})
	modal := NewModal("History", picker)
	modal.SetEsc(tuimodal.EscOnce)
	a.screen.Modals().Register(historyModalKey, modal)
	a.configureModalWindow(modal, idx, "", 70, min(max(len(choices), 4)+3, 20))
	a.showModal(historyModalKey)
	return nil
}
