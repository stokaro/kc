package nav

import (
	"context"
	"fmt"

	"github.com/stokaro/kc/tui/panel"
)

// GoToStep describes a selection to apply on the current folder and whether to
// enter the selected row to push a child folder on the navigator stack.
type GoToStep struct {
	SelectionID string
	Enter       bool
}

// GoToResult reports the folders entered while executing GoTo. The list is in
// the same order as the steps that requested Enter=true.
type GoToResult struct {
	Entered []panel.Folder
}

// ItemNotFoundError reports a GoTo step whose row is not in the folder. The
// row may still be loading, so callers that wait for data can retry.
type ItemNotFoundError struct {
	ID string
}

func (e *ItemNotFoundError) Error() string {
	return fmt.Sprintf("navigation: item %q not found", e.ID)
}

// GoTo walks the navigator through the provided steps by selecting rows and, if
// requested, entering the selected row to push a child folder. A step may
// enter a row the folder knows but hides (see panel.ExplicitFinder). It
// returns an error if any step cannot be satisfied (missing row,
// non-enterable row, or nil navigator/folder); the folders entered before
// the error stay on the stack and in the result. The error texts start
// with "navigation:".
func GoTo(ctx context.Context, nav *Navigator, steps []GoToStep) (GoToResult, error) {
	var res GoToResult
	if nav == nil {
		return res, fmt.Errorf("navigation: nil navigator")
	}
	cur := nav.Current()
	if cur == nil && len(steps) > 0 {
		return res, fmt.Errorf("navigation: empty stack")
	}
	for idx, step := range steps {
		if cur == nil {
			return res, fmt.Errorf("navigation: nil folder at step %d", idx)
		}
		if step.SelectionID == "" {
			return res, fmt.Errorf("navigation: empty selection id at step %d", idx)
		}
		// Ensure rows are populated before lookup; Len triggers lazy evaluation.
		cur.Len(ctx)
		nav.SetSelectionID(step.SelectionID)
		if !step.Enter {
			continue
		}
		item, ok := lookupStep(ctx, cur, step.SelectionID)
		if !ok {
			return res, &ItemNotFoundError{ID: step.SelectionID}
		}
		enterable, ok := item.(panel.Enterable)
		if !ok {
			return res, fmt.Errorf("navigation: item %q cannot be entered", step.SelectionID)
		}
		next, err := enterable.Enter()
		if err != nil {
			return res, fmt.Errorf("navigation: entering %q: %w", step.SelectionID, err)
		}
		if next == nil {
			return res, fmt.Errorf("navigation: item %q returned nil folder", step.SelectionID)
		}
		nav.Push(next)
		res.Entered = append(res.Entered, next)
		cur = next
	}
	return res, nil
}

// lookupStep finds the row a step enters. A step names its row on purpose,
// so a row the folder knows but does not list is entered too.
func lookupStep(ctx context.Context, folder panel.Folder, id string) (panel.Item, bool) {
	if item, ok := folder.ItemByID(ctx, id); ok {
		return item, true
	}
	if ef, ok := folder.(panel.ExplicitFinder); ok {
		return ef.ExplicitItemByID(ctx, id)
	}
	return nil, false
}
