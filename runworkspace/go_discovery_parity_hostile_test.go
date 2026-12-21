package runworkspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2027/runprotocol"
)

// go test is the authority on which declarations run. A declaration it runs
// that discovery misses is evidence nobody asked for and nobody notices.
func TestParseGoDeclarationsMatchesGoTestList(t *testing.T) {
	t.Parallel()
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, source string }{
		{name: "positive/renamed testing import", source: "package p\nimport tt \"testing\"\nfunc TestRenamed(t *tt.T) {}\nfunc BenchmarkRenamed(b *tt.B) {}\nfunc FuzzRenamed(f *tt.F) {}\n"},
		{name: "positive/dot testing import", source: "package p\nimport . \"testing\"\nfunc TestDotted(t *T) {}\nfunc BenchmarkDotted(b *B) {}\n"},
		{name: "positive/lowercase output marker", source: "package p\nimport \"fmt\"\nfunc ExampleLower() {\nfmt.Println(1)\n// output: 1\n}\n"},
		{name: "positive/unordered marker in any case", source: "package p\nimport \"fmt\"\nfunc ExampleUnordered() {\nfmt.Println(1)\n// UNORDERED OUTPUT: 1\n}\n"},
		{name: "positive/block comment marker", source: "package p\nimport \"fmt\"\nfunc ExampleBlock() {\nfmt.Println(1)\n/* Output: 1 */\n}\n"},
		{name: "positive/marker requires empty output", source: "package p\nfunc ExampleSilent() {\n// Output:\n}\n"},
		{name: "negative/earlier marker is not the last comment", source: "package p\nimport \"fmt\"\nfunc ExampleEarly() {\n// Output: 1\nfmt.Println(1)\n// trailing remark\n}\n"},
		{name: "negative/marker on a later comment line", source: "package p\nimport \"fmt\"\nfunc ExampleSecond() {\nfmt.Println(1)\n// remark\n// Output: 1\n}\n"},
		{name: "negative/no marker", source: "package p\nfunc ExampleNone() {}\n"},
		{name: "neutral/TestMain is harness setup", source: "package p\nimport (\"os\"; \"testing\")\nfunc TestMain(m *testing.M) { os.Exit(m.Run()) }\nfunc TestReal(t *testing.T) {}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			directory := t.TempDir()
			for name, content := range map[string]string{"go.mod": "module p\n\ngo 1.27\n", "p_test.go": tc.source} {
				if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			command := exec.CommandContext(t.Context(), goTool, "test", "-vet=off", "-list", ".", ".")
			command.Dir = directory
			listed, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("go test -list error = %v, output %s", err, listed)
			}
			want := []string{}
			for line := range strings.Lines(string(listed)) {
				if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "ok") && !strings.HasPrefix(line, "?") {
					want = append(want, line)
				}
			}
			declarations, err := ParseGoDeclarations([]byte(tc.source), []runprotocol.ProbeKind{runprotocol.ProbeKindGoTest, runprotocol.ProbeKindGoBenchmark, runprotocol.ProbeKindGoFuzz})
			if err != nil {
				t.Fatalf("ParseGoDeclarations() error = %v, want nil", err)
			}
			got := make([]string, len(declarations))
			for index := range declarations {
				got[index] = declarations[index].Symbol.String()
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("ParseGoDeclarations() = %v, want go test's own list %v", got, want)
			}
		})
	}
}
