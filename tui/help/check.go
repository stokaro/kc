package help

import (
	"errors"
	"fmt"
	"strings"
)

// Check renders every page of the book at the text width width, as the
// viewer does, and reports each link to a page the book lacks, each link
// the rendered page does not show where it can be selected, and each
// page with no "# Title" heading. A program calls it from a test of its
// pages.
func (b *Book) Check(width int) error {
	var errs []error
	for _, p := range b.Pages() {
		if p.Title == "" {
			errs = append(errs, fmt.Errorf("page %s: the first line is not a \"# Title\" heading", p.ID))
		}
		want := Links(p.Markdown)
		for _, l := range want {
			if _, ok := b.Lookup(l.Target); !ok {
				errs = append(errs, fmt.Errorf("page %s: link %q goes to missing page %q", p.ID, l.Text, l.Target))
			}
		}
		lines, links := renderPage(p.Markdown, width)
		for n, line := range lines {
			if strings.ContainsAny(line, linkOpen+linkClose) {
				errs = append(errs, fmt.Errorf("page %s at width %d: line %d keeps a link marker", p.ID, width, n+1))
				break
			}
		}
		if len(links) != len(want) {
			errs = append(errs, fmt.Errorf("page %s at width %d: %d links shown, the page has %d", p.ID, width, len(links), len(want)))
			continue
		}
		for i, l := range links {
			if l.target != want[i].Target || len(l.spans) == 0 {
				errs = append(errs, fmt.Errorf("page %s at width %d: link %q to %q does not show", p.ID, width, want[i].Text, want[i].Target))
			}
		}
	}
	return errors.Join(errs...)
}
