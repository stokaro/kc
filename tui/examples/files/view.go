package main

import (
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/viewer"
)

// maxView is how much of a file F3 reads.
const maxView = 1 << 20

// closeViewMsg closes the viewer.
type closeViewMsg struct{}

// fileView is the content of the F3 window: a viewer over the start of a
// file. F3, F10 and q close it.
type fileView struct {
	w             *viewer.Widget
	width, height int
}

// newFileView reads up to maxView bytes of the file at path. Bytes that
// are not UTF-8 text show as a binary preview.
func newFileView(path string) (*fileView, error) {
	f, err := os.Open(path) // #nosec G304 -- the user picked the file in the panel.
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxView))
	if cerr := f.Close(); err == nil && cerr != nil {
		err = cerr
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	meta := viewer.Metadata{Title: path, Filename: path}
	if !utf8.Valid(data) {
		meta.MimeType = viewer.BinaryMIME
	}
	w := viewer.New("")
	w.SetContent(string(data), meta)
	w.SetCallbacks(nil, nil, func() tea.Cmd {
		return func() tea.Msg { return closeViewMsg{} }
	})
	return &fileView{w: w}, nil
}

func (v *fileView) Init() tea.Cmd { return nil }

// SetDimensions takes the size the window gives the viewer.
func (v *fileView) SetDimensions(width, height int) {
	v.width, v.height = width, height
	v.w.Resize(width, height)
}

func (v *fileView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd, _ := v.w.Update(msg)
	return v, cmd
}

func (v *fileView) View() tea.View {
	return tea.NewView(v.w.View(viewer.Frame{Width: v.width, Height: v.height}))
}

// FooterStatus shows the position in the window's key bar.
func (v *fileView) FooterStatus(width int) string { return v.w.FooterStatusText(width) }
