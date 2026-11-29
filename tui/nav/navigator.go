package nav

import (
	"context"
	"slices"
	"strings"

	"github.com/stokaro/kc/tui/panel"
)

// Navigator is the stack of folders a panel has entered, from the root to
// the folder it shows, with the row each folder was left through. Push
// enters a folder and Back returns to the one before; a panel shows the
// current folder and a ".." row when HasBack. Back closes the folder it
// leaves when the folder has a Close method, so a folder can stop its
// background work.
type Navigator struct {
	stack []frame
	// marked, saved and kept hold a checkpoint: the stack as it was, and
	// how many of its frames are still at the bottom of the stack. Back
	// keeps those frames' folders open until Commit or Rollback.
	marked bool
	saved  []frame
	kept   int
}

type frame struct {
	f     panel.Folder
	selID string
}

// NewNavigator constructs a navigator with an optional root folder.
func NewNavigator(root panel.Folder) *Navigator {
	n := &Navigator{}
	if root != nil {
		n.stack = []frame{{f: root}}
	}
	return n
}

// Current returns the top-most folder (or nil if empty).
func (n *Navigator) Current() panel.Folder {
	if len(n.stack) == 0 {
		return nil
	}
	return n.stack[len(n.stack)-1].f
}

// Push appends a new folder if non-nil and returns it.
func (n *Navigator) Push(f panel.Folder) panel.Folder {
	if f == nil {
		return n.Current()
	}
	n.stack = append(n.stack, frame{f: f})
	return f
}

// Back pops one folder if possible and returns the resulting current folder.
func (n *Navigator) Back() panel.Folder {
	if len(n.stack) == 0 {
		return nil
	}
	if len(n.stack) == 1 {
		return n.stack[0].f
	}
	top := len(n.stack) - 1
	if n.marked && top < n.kept {
		// A frame of the checkpoint: Rollback may need it again.
		n.kept = top
	} else {
		closeFolder(n.stack[top].f)
	}
	n.stack = n.stack[:top]
	return n.stack[len(n.stack)-1].f
}

// Checkpoint marks the stack so that Rollback can put it back. Until
// Commit or Rollback, Back leaves the folders of the marked stack open.
// A second Checkpoint commits the first.
func (n *Navigator) Checkpoint() {
	n.Commit()
	n.marked = true
	n.saved = slices.Clone(n.stack)
	n.kept = len(n.stack)
}

// Commit ends the checkpoint and keeps the stack as it is: it closes the
// folders of the marked stack that Back has popped since.
func (n *Navigator) Commit() {
	if !n.marked {
		return
	}
	for _, fr := range n.saved[n.kept:] {
		closeFolder(fr.f)
	}
	n.endCheckpoint()
}

// Rollback ends the checkpoint and puts the stack back as it was, with
// the selections it had: it closes the folders pushed since.
func (n *Navigator) Rollback() {
	if !n.marked {
		return
	}
	for _, fr := range n.stack[n.kept:] {
		closeFolder(fr.f)
	}
	n.stack = n.saved
	n.endCheckpoint()
}

func (n *Navigator) endCheckpoint() {
	n.marked = false
	n.saved = nil
	n.kept = 0
}

// Close closes every folder on the stack, and those a checkpoint keeps
// open. Call it when the navigator is replaced; the folders must not be
// used afterwards. Closing twice does nothing more.
func (n *Navigator) Close() {
	if n == nil {
		return
	}
	n.Commit()
	for _, fr := range n.stack {
		closeFolder(fr.f)
	}
	n.stack = nil
}

// closeFolder stops a folder's background work when it supports that.
func closeFolder(f panel.Folder) {
	if c, ok := f.(interface{ Close() }); ok {
		c.Close()
	}
}

// Steps returns the row IDs entered from the root to reach the current
// folder, one per folder below the root. Replaying them with GoTo on a fresh
// navigator reaches the same place.
func (n *Navigator) Steps() []string {
	if len(n.stack) < 2 {
		return nil
	}
	steps := make([]string, 0, len(n.stack)-1)
	for _, fr := range n.stack[:len(n.stack)-1] {
		steps = append(steps, fr.selID)
	}
	return steps
}

// BackTo pops folders until only depth steps are left below the root.
func (n *Navigator) BackTo(depth int) {
	for len(n.stack) > max(1, depth+1) {
		n.Back()
	}
}

// HasBack reports whether a back action is possible.
func (n *Navigator) HasBack() bool { return len(n.stack) > 1 }

// SetSelectionID stores the selection ID for the current frame (previous folder).
func (n *Navigator) SetSelectionID(id string) {
	if len(n.stack) > 0 {
		n.stack[len(n.stack)-1].selID = id
	}
}

// CurrentSelectionID returns the remembered selection for the current frame.
func (n *Navigator) CurrentSelectionID() string {
	if len(n.stack) == 0 {
		return ""
	}
	return n.stack[len(n.stack)-1].selID
}

// Path computes the breadcrumb path for the current stack based on the
// selected row IDs in each parent frame and the first column text of those rows.
// It ignores the synthetic back row (panel.BackID). The returned string is an
// absolute path starting with a leading "/". Root with no selections yields "/".
// When the current folder's Path starts with those segments, Path returns
// the folder's own path, which may name more. A folder with a method
// StandalonePath() bool that returns true is not below the row it was
// opened from, and Path is its own path alone.
func (n *Navigator) Path(ctx context.Context) string {
	if len(n.stack) == 0 {
		return "/"
	}
	// A folder that is not below the row it was opened from names its
	// whole path itself.
	if cur, ok := n.Current().(interface{ StandalonePath() bool }); ok && cur.StandalonePath() {
		return "/" + strings.Join(n.Current().Path(), "/")
	}
	segments := make([]string, 0, len(n.stack))
	for _, fr := range n.stack[:len(n.stack)-1] {
		if seg := frameSegment(ctx, fr); seg != "" {
			segments = append(segments, seg)
		}
	}
	cur := n.Current()
	if cur == nil {
		if len(segments) == 0 {
			return "/"
		}
		return "/" + strings.Join(segments, "/")
	}
	curPath := cur.Path()
	if len(segments) == 0 {
		if len(curPath) == 0 {
			return "/"
		}
		return "/" + strings.Join(curPath, "/")
	}
	if len(curPath) >= len(segments) && equalPrefix(curPath, segments) {
		full := make([]string, len(curPath))
		copy(full, curPath)
		return "/" + strings.Join(full, "/")
	}
	return "/" + strings.Join(segments, "/")
}

// frameSegment returns the path segment a stack frame was left through: the
// first cell of its selected row without a leading slash, or "" when there
// is none.
func frameSegment(ctx context.Context, fr frame) string {
	if fr.selID == "" || fr.selID == panel.BackID || fr.f == nil {
		return ""
	}
	_, row, ok := fr.f.Find(ctx, fr.selID)
	if !ok || row == nil {
		return ""
	}
	_, cells, _, ok := row.Columns()
	if !ok || len(cells) == 0 {
		return ""
	}
	seg := strings.TrimPrefix(cells[0], "/")
	if seg == ".." {
		return ""
	}
	return seg
}

func equalPrefix(path, prefix []string) bool {
	if len(prefix) == 0 {
		return true
	}
	if len(path) < len(prefix) {
		return false
	}
	for i := range prefix {
		if path[i] != prefix[i] {
			return false
		}
	}
	return true
}

// ForEach invokes fn for every folder in the navigation stack from root to current.
func (n *Navigator) ForEach(fn func(panel.Folder)) {
	if fn == nil {
		return
	}
	for _, fr := range n.stack {
		if fr.f != nil {
			fn(fr.f)
		}
	}
}
