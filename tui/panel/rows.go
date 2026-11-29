package panel

import (
	"context"
	"time"

	"github.com/stokaro/kc/tui/table"
)

// BackID is the row ID of the synthetic ".." row, the row a panel shows
// at the top of every folder below the root, as mc shows "/.." for the
// parent directory.
const BackID = "__back__"

// Item is a row of a folder: a table row, the line the panel shows about
// it below the list, and the path it names.
type Item interface {
	table.Row
	// Details is the one line the panel shows about the row under the
	// cursor, below the list, as mc's mini status shows the file.
	Details() string
	// Path is the path of the row from the root, one segment per folder.
	// A row that is not a place, such as the ".." row, returns nil.
	Path() []string
}

// Folder is a list of rows that a panel shows and the user moves through:
// the table's windowed list, its columns, the path the panel title shows
// and a lookup of a row by its ID.
type Folder interface {
	table.List
	Columns() []table.Column
	// Path is the path of the folder from the root.
	Path() []string
	// ItemByID returns the listed row with the ID, the ".." row included.
	ItemByID(ctx context.Context, id string) (Item, bool)
}

// Enterable is a row that opens a folder on Enter, as a directory does.
type Enterable interface {
	Item
	Enter() (Folder, error)
}

// Back is the synthetic ".." row: Enter on it goes back to the folder the
// panel came from. Its row ID is BackID.
type Back interface {
	Item
	IsBack() bool
}

// ExplicitFinder is a folder that knows rows it does not list, such as
// rows it hides because they are empty. Folder.ItemByID finds only listed
// rows, which is right while browsing; a jump that names a row on purpose,
// such as a bookmark or a history entry, looks it up here when ItemByID
// misses. The ID must match exactly: a hidden row is never replaced by
// another row.
type ExplicitFinder interface {
	ExplicitItemByID(ctx context.Context, id string) (Item, bool)
}

// FolderRereader is a folder the user can ask to read again, as C-r does
// in mc. Reread drops what the folder keeps between reads and its change
// notices do not keep current, so the next read starts afresh; merely
// marking the rows stale is a refresh, not a reread. (The name keeps the
// folder's reread apart from the widget's, which returns a command.)
type FolderRereader interface {
	Reread(ctx context.Context)
}

// DirtyObservable is a folder that tells listeners when its rows change,
// so the panel can draw them again. fn may be called from any goroutine,
// so it should only hand the notice to the update loop, for example as a
// message. RegisterDirtyListener returns the function that unregisters fn.
type DirtyObservable interface {
	RegisterDirtyListener(fn func()) (unregister func())
}

// Viewable is a row whose content F3 shows in the viewer. The results are
// the viewer's title, the text, and the Language, MimeType and Filename
// of viewer.Metadata, which choose the syntax highlighting.
type Viewable interface {
	ViewContent() (title, body, lang, mime, filename string, err error)
}

// ProblemFolder is a folder that can say why it lists nothing, or nothing
// of what the user looked for, such as the error of its last read. The
// list draws it where the rows would be, instead of an empty list that
// reads as "there is nothing here". ListProblem reads memory only; the
// list calls it while drawing. It is nil when there is nothing to say.
type ProblemFolder interface {
	ListProblem() error
}

// StaleFolder is a folder that can say that the rows it shows are left
// from an earlier read: the reads since then failed. The list keeps the
// rows, draws them grey and names the outage in the frame. Stale reads
// memory only; the list calls it while drawing.
type StaleFolder interface {
	// Stale returns when the reads began to fail and the last error, or
	// the zero time while the rows are current.
	Stale() (since time.Time, err error)
}

// SortMark is the column a folder is sorted by.
type SortMark struct {
	// Column is the index into Folder.Columns.
	Column int
	Desc   bool
}

// Sorted is a folder sorted by one of its columns: the list marks that
// column's title with an arrow, as mc marks the sort column.
type Sorted interface {
	// SortMark returns the sorted column, or false when no shown column
	// is the sort key.
	SortMark() (SortMark, bool)
}
