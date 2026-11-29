package ui

import (
	"sync"
	"testing"

	"github.com/stokaro/kc/internal/ui/viewer"
)

// The help renderer and the viewers share chroma's style registry, a plain
// map. glamour wrote its code block colors into it on its first code block
// and a viewer read it at the same time; under -race this test failed
// when it ran before any other help page with a code block. Both now
// register their styles while the program starts, so the registry is only
// read later.
func TestHelpCodeBlocksAndViewerColorsShareTheRegistry(t *testing.T) {
	t.Parallel()
	var wg sync.WaitGroup
	wg.Go(func() {
		renderHelpPage("```yaml\nkind: Pod\n```", 40)
	})
	wg.Go(func() {
		viewer.New("dracula").SetContent("kind: Pod\n", viewer.Metadata{Language: "yaml"})
	})
	wg.Go(func() {
		viewer.New("turbo-pascal").SetContent("kind: Pod\n", viewer.Metadata{Language: "yaml"})
	})
	wg.Wait()
}
