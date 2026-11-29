// Package navigation is kc's side of panel navigation: the Location a
// panel returns to, and kc's names for the navigator, GoTo and the
// history of tui/nav.
package navigation

import (
	"context"
	"slices"

	"github.com/stokaro/kc/internal/models"
	"github.com/stokaro/kc/tui/nav"
)

// Navigator is a panel's stack of folders; see nav.Navigator.
type Navigator = nav.Navigator

// NewNavigator returns a navigator with root as its only folder, or an
// empty one when root is nil.
func NewNavigator(root models.Folder) *Navigator { return nav.NewNavigator(root) }

// GoToStep is a row to select and maybe enter; see nav.GoToStep.
type GoToStep = nav.GoToStep

// GoToResult lists the folders GoTo entered; see nav.GoToResult.
type GoToResult = nav.GoToResult

// ItemNotFoundError is a GoTo step whose row is not in its folder; see
// nav.ItemNotFoundError.
type ItemNotFoundError = nav.ItemNotFoundError

// GoTo walks n through steps; see nav.GoTo.
func GoTo(ctx context.Context, n *Navigator, steps []GoToStep) (GoToResult, error) {
	return nav.GoTo(ctx, n, steps)
}

// DefaultHistoryLimit is how many locations a History keeps when no limit
// is given.
const DefaultHistoryLimit = nav.DefaultHistoryLimit

// History is a panel's list of visited locations; see nav.History. The
// zero value is ready to use.
type History struct {
	nav.History[Location]
}

// NewHistory returns a History that keeps at most limit locations; a limit
// below 1 means DefaultHistoryLimit.
func NewHistory(limit int) *History {
	return &History{History: *nav.NewHistory[Location](limit)}
}

// Record adds loc as the current location. It copies loc's steps, so the
// caller may reuse the slice.
func (h *History) Record(loc Location) {
	loc.Steps = slices.Clone(loc.Steps)
	h.History.Record(loc)
}
