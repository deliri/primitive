//go:build linux

package runnercontrol_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2027/process"
	"github.com/deliri/primitive/v2027/runnercontrol"
)

// A signed argument reaches the child byte for byte. The compiled command line
// runs under the real user manager with only the root-only isolation removed.
func TestCompiledSubjectArgumentsReachNativeChildVerbatim(t *testing.T) {
	t.Parallel()
	want := []string{
		"plain", "", "two words", "${SECRET}", "$SECRET", "a$SECRET", "$$", "$$$$",
		"${UNSET}", "$UNSET", "^TestA$/^sub$", "%h", "--wait", `back\slash "quote"`,
	}
	signed, err := process.ParseArguments(append([]string{`%s\0`}, want...))
	if err != nil {
		t.Fatal(err)
	}
	capability := experimentObservationRequestFixture(t).Capability
	capability.Execution.Process.Command = mustProfileAbsolutePath(t, "/usr/bin/printf")
	capability.Execution.Process.Arguments = signed
	plan, err := runnercontrol.CompileSubjectProcess(capability)
	if err != nil {
		t.Fatal(err)
	}
	compiled := planArguments(t, plan)
	separator := slices.Index(compiled, "--")
	if separator < 0 {
		t.Fatalf("compiled arguments = %q, want a command separator", compiled)
	}
	native := []string{"--user", "--setenv=SECRET=leaked value"}
	for _, argument := range compiled[:separator] {
		if strings.HasPrefix(argument, "--property=") || strings.HasPrefix(argument, "--uid=") || strings.HasPrefix(argument, "--unit=") || strings.HasPrefix(argument, "--working-directory=") {
			continue
		}
		native = append(native, argument)
	}
	command := exec.CommandContext(t.Context(), plan.Command.String(), append(native, compiled[separator:]...)...)
	command.Env = []string{fmt.Sprintf("XDG_RUNTIME_DIR=/run/user/%d", os.Getuid()), "SECRET=leaked value"}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("native subject error = %v (stderr %q), want nil", err, stderr.String())
	}
	got := strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00")
	if !slices.Equal(got, want) {
		t.Fatalf("native child arguments = %q, want %q", got, want)
	}
}
