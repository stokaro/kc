package list

import (
	"github.com/stokaro/kc/tui/panel"
)

// Item mirrors panel row metadata stored in list widgets.
type Item struct {
	panel.Item
	Name     string
	Selected bool
}

// PositionInfo tracks scroll/selection for restoring per path.
type PositionInfo struct {
	Selected  int
	ScrollTop int
}
