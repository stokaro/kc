package viewer

import "github.com/stokaro/kc/tui/pagedfile"

// File is what F3 shows of a file. A small file comes whole in Body, for
// Widget.SetContent with syntax highlighting; a larger one comes as a
// Source that NewPaged reads in blocks.
type File struct {
	Title    string
	Filename string
	Body     string
	// Source is nil when Body holds the whole file. The PagedWidget that
	// reads it closes it.
	Source pagedfile.Source
	// Size is the size of the file when it was opened.
	Size int64
}
