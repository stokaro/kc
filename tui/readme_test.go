package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadmeQuickStart keeps the quick start in README.md the same as
// ExampleBigTable, which go test runs and whose output it checks: the
// imports, the body of main and the output the README shows.
func TestReadmeQuickStart(t *testing.T) {
	readme := readFile(t, "README.md")
	example := readFile(t, filepath.Join("table", "example_test.go"))

	code := cut(t, "README.md", readme, "```go\npackage main\n", "```\n")
	exampleBody := cut(t, "table/example_test.go", example, "func ExampleBigTable() {\n", "\t// Output:\n")

	if got, want := cut(t, "README.md", code, "import (\n", ")\n"), cut(t, "table/example_test.go", example, "import (\n", ")\n"); got != want {
		t.Errorf("the README imports\n%s\ndiffer from the example's\n%s", got, want)
	}
	if got := cut(t, "README.md", code, "func main() {\n", "\n}\n") + "\n"; got != exampleBody {
		t.Errorf("the body of main in the README\n%s\ndiffers from ExampleBigTable\n%s", got, exampleBody)
	}

	var want strings.Builder
	for line := range strings.Lines(cut(t, "table/example_test.go", example, "\t// Output:\n", "}\n")) {
		want.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "\t//"), " "))
	}
	if got := cut(t, "README.md", readme, "It prints:\n\n```text\n", "```\n"); got != want.String() {
		t.Errorf("the README shows the output\n%s\nExampleBigTable prints\n%s", got, want.String())
	}
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// cut returns the text of s between the first start and the first end
// after it.
func cut(t *testing.T, name, s, start, end string) string {
	t.Helper()
	_, after, ok := strings.Cut(s, start)
	if !ok {
		t.Fatalf("%s: no %q", name, start)
	}
	between, _, ok := strings.Cut(after, end)
	if !ok {
		t.Fatalf("%s: no %q after %q", name, end, start)
	}
	return between
}
