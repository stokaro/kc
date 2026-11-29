package pagedfile_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/stokaro/kc/tui/pagedfile"
)

// writeLog writes a file of n numbered lines into a new temporary directory
// and returns its path and a function that removes the directory.
func writeLog(n int) (string, func()) {
	dir, err := os.MkdirTemp("", "pagedfile-example-")
	if err != nil {
		panic(err)
	}
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %02d: request served\n", i)
	}
	path := filepath.Join(dir, "app.log")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		panic(err)
	}
	return path, func() { _ = os.RemoveAll(dir) }
}

// fill reads the blocks a Document asks for and hands them to it. A viewer
// runs the reads in a tea.Cmd and calls Put when their message arrives.
func fill(ctx context.Context, src pagedfile.Source, doc *pagedfile.Document, missing []int64) error {
	size, _ := src.Size()
	for _, idx := range missing {
		buf := make([]byte, doc.BlockSize())
		n, err := src.ReadAt(ctx, buf, idx*doc.BlockSize())
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		doc.Put(idx, buf[:n], size)
	}
	return nil
}

// This example shows lines 41 to 44 of a log file of 100 lines, with small
// blocks so that the file takes ten. Only the blocks under those lines are
// read.
func ExampleDocument() {
	ctx := context.Background()
	path, cleanup := writeLog(100)
	defer cleanup()
	file, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	src := pagedfile.NewFileSource(file)
	defer func() { _ = src.Close() }()

	size, _ := src.Size()
	doc := pagedfile.NewDocument(size, pagedfile.Options{BlockSize: 256})

	// A viewer keeps the offset of its top line. Each line here is 24
	// bytes long, so line 41 starts at 40*24.
	top, missing := doc.LineStartAt(40 * 24)
	for missing != nil {
		if err := fill(ctx, src, doc, missing); err != nil {
			panic(err)
		}
		top, missing = doc.LineStartAt(40 * 24)
	}
	for s, shown := top, 0; shown < 4 && s < doc.Size(); {
		text, next, missing := doc.Line(s)
		if missing != nil {
			if err := fill(ctx, src, doc, missing); err != nil {
				panic(err)
			}
			continue
		}
		fmt.Printf("%q\n", text)
		s, shown = next, shown+1
	}
	cached, _ := doc.CachedBlocks()
	fmt.Println("blocks read:", len(cached), "of", (size+255)/256)
	// Output:
	// "line 41: request served"
	// "line 42: request served"
	// "line 43: request served"
	// "line 44: request served"
	// blocks read: 2 of 10
}

// This example finds the first line from the top that contains "line 1",
// streaming over the file. Each line is 24 bytes long, so the match is in
// line 10.
func ExampleSearch() {
	ctx := context.Background()
	path, cleanup := writeLog(20)
	defer cleanup()
	file, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	src := pagedfile.NewFileSource(file)
	defer func() { _ = src.Close() }()

	needle := []byte("line 1")
	m, err := pagedfile.Search(ctx, src, pagedfile.SearchRequest{
		Match: func(text []byte) [][2]int {
			if i := bytes.Index(text, needle); i >= 0 {
				return [][2]int{{i, i + len(needle)}}
			}
			return nil
		},
		Line: 0,
	})
	if err != nil {
		panic(err)
	}
	fmt.Printf("line at offset %d, bytes %d to %d\n", m.Line, m.Start, m.End)
	// Output:
	// line at offset 216, bytes 0 to 6
}
