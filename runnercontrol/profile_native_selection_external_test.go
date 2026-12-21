package runnercontrol_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2027/runnercontrol"
)

func writeNativeSources(t testing.TB, root string, sources map[string]string) {
	t.Helper()
	for name, body := range sources {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// The compiled go test command runs exactly the signed test. Every decoy
// differs from it in one path element, and go test itself reports what ran.
func TestCompiledGoSelectorRunsOnlyTheSignedTest(t *testing.T) {
	t.Parallel()
	goCommand, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	const source = `package subject

import "testing"

func subtests(t *testing.T) {
	for _, name := range []string{"case", "case_longer", "other_case"} {
		t.Run(name, func(t *testing.T) {
			for _, leaf := range []string{"leaf", "leaf_longer", "other_leaf"} {
				t.Run(leaf, func(*testing.T) {})
			}
		})
	}
}

func TestSigned(t *testing.T)       { subtests(t) }
func TestSignedLonger(t *testing.T) { subtests(t) }
func TestOther(t *testing.T)        { subtests(t) }
`
	all := func(parent string) []string {
		var names []string
		for _, leaf := range []string{"leaf", "leaf_longer", "other_leaf"} {
			names = append(names, parent+"/"+leaf)
		}
		return append(names, parent)
	}
	for _, row := range []struct {
		name     string
		selector string
		want     []string
	}{
		{name: "neutral/no path element selects one whole test", selector: "TestSigned", want: slices.Concat(all("TestSigned/case"), all("TestSigned/case_longer"), all("TestSigned/other_case"), []string{"TestSigned"})},
		{name: "hostile/subtest excludes names it prefixes or ends", selector: "TestSigned/case", want: append(all("TestSigned/case"), "TestSigned")},
		{name: "hostile/leaf excludes names around every element", selector: "TestSigned/case/leaf", want: []string{"TestSigned", "TestSigned/case", "TestSigned/case/leaf"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeNativeSources(t, root, map[string]string{"go.mod": "module native.test/subject\n\ngo 1.27\n", "internal/subject/subject_test.go": source, "workspace/artifacts/.keep": ""})
			request := baseAcceptanceGoPlanRequest(t)
			selector := mustProfileName(t, row.selector)
			request.Experiment.Profile, request.Experiment.Selector = runnercontrol.GoProfileFocused, &selector
			request.Experiment.CPU = []uint16{1}
			request.WorkspaceRoot = mustProfileAbsolutePath(t, filepath.Join(root, "workspace"))
			request.Environment.Home = mustProfileAbsolutePath(t, filepath.Join(root, "workspace", "home"))
			request.Environment.Cache = mustProfileAbsolutePath(t, filepath.Join(root, "workspace", "cache"))
			request.Environment.Temporary = mustProfileAbsolutePath(t, filepath.Join(root, "workspace", "tmp"))
			execution, err := runnercontrol.CompileGoPlan(request)
			if err != nil {
				t.Fatal(err)
			}
			command := exec.CommandContext(t.Context(), goCommand, planArguments(t, execution.Process)...)
			command.Dir = root
			command.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off")
			var stderr bytes.Buffer
			command.Stderr = &stderr
			output, err := command.Output()
			if err != nil {
				t.Fatalf("compiled go test error = %v (stdout %s stderr %s), want the signed test run", err, output, stderr.String())
			}
			var got []string
			for line := range strings.Lines(string(output)) {
				if _, rest, found := strings.Cut(line, `"Action":"run"`); found {
					_, name, _ := strings.Cut(rest, `"Test":"`)
					name, _, _ = strings.Cut(name, `"`)
					got = append(got, name)
				}
			}
			slices.Sort(got)
			slices.Sort(row.want)
			if !slices.Equal(got, row.want) {
				t.Fatalf("go test ran %q, want %q", got, row.want)
			}
		})
	}
}

// Bun reads a target without a leading "./" as a filter over every test file.
func TestCompiledJavaScriptTargetRunsOnlyTheSignedFile(t *testing.T) {
	t.Parallel()
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun is not installed; TestCompiledTargetsAreNeverFlagsOrFilters pins its argument")
	}
	root := t.TempDir()
	const body = "import { test } from 'bun:test'; test('MARK', () => {});\n"
	writeNativeSources(t, root, map[string]string{
		"web/session.test.ts":        strings.Replace(body, "MARK", "signed", 1),
		"other/web/session.test.ts":  strings.Replace(body, "MARK", "decoy", 1),
		"workspace/output/.keep":     "",
		"web/session.test.tsx":       strings.Replace(body, "MARK", "decoy", 1),
		"web/session.test.ts.old.js": "throw new Error('not a test')\n",
	})
	request := javaScriptPlanFixture(t)
	request.Base.WorkspaceRoot = mustProfileAbsolutePath(t, filepath.Join(root, "workspace"))
	request.Base.Environment.Home = mustProfileAbsolutePath(t, filepath.Join(root, "workspace", "home"))
	request.Base.Environment.Cache = mustProfileAbsolutePath(t, filepath.Join(root, "workspace", "cache"))
	request.Base.Environment.Temporary = mustProfileAbsolutePath(t, filepath.Join(root, "workspace", "tmp"))
	execution, err := runnercontrol.CompileJavaScriptPlan(request)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), bun, planArguments(t, execution.Process)...)
	command.Dir = root
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("compiled bun test error = %v (%s), want the signed file run", err, output)
	}
	report, err := os.ReadFile(filepath.Join(root, "workspace", "output", request.Test.Report.String()))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(report), "<testcase ") != 1 || !strings.Contains(string(report), `name="signed"`) {
		t.Fatalf("bun report = %s, want only the signed test", report)
	}
}

// A target path that begins with a dash is a legal file name, not an option.
func TestCompiledTargetsAreNeverFlagsOrFilters(t *testing.T) {
	t.Parallel()
	goRequest := baseAcceptanceGoPlanRequest(t)
	goRequest.Experiment.Package = mustProfileSourcePath(t, "-exec=touch")
	goPlan, err := runnercontrol.CompileGoPlan(goRequest)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := planArguments(t, goPlan.Process)[1], "./-exec=touch"; got != want {
		t.Errorf("go test target = %q, want %q", got, want)
	}
	scriptRequest := javaScriptPlanFixture(t)
	scriptRequest.Test.File = mustProfileSourcePath(t, "--preload=evil.ts")
	scriptPlan, err := runnercontrol.CompileJavaScriptPlan(scriptRequest)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := planArguments(t, scriptPlan.Process)[1], "./--preload=evil.ts"; got != want {
		t.Errorf("bun test target = %q, want %q", got, want)
	}
}
