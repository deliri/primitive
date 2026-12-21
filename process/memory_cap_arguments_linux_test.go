//go:build linux

package process_test

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/process"
)

// A memory limit changes how much the child may hold, never what it is asked
// to do. systemd-run expands variables in its command line unless told not to.
func TestMemoryMaxKeepsArgumentsVerbatim(t *testing.T) {
	t.Parallel()
	want := []string{
		"plain", "", "two words", "${SECRET}", "$SECRET", "a$SECRET", "$$", "$$$$", "cost$5",
		"${UNSET}", "$UNSET", "^TestA$/^sub$", "%h", "--scope", `back\slash "quote"`,
	}
	for _, row := range []struct {
		name string
		max  uint64
	}{{name: "neutral/no limit", max: 0}, {name: "positive/limited", max: 1 << 30}} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			limit, err := core.NewByteLength(row.max)
			if err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			request := processRequest(t, "copy", process.Streams{Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr})
			request.Command = absolutePath(t, "/usr/bin/printf")
			request.Environment = process.Environment{Mode: process.EnvironmentModeExact, Variables: []process.EnvironmentVariable{
				environmentVariable(t, "XDG_RUNTIME_DIR", "/run/user/"+strconv.Itoa(os.Getuid())),
				environmentVariable(t, "SECRET", "leaked value"),
			}}
			request.Arguments = arguments(t, append([]string{`%s\0`}, want...)...)
			request.Containment = process.Containment{Isolation: process.IsolationGroup, CancelSignal: process.CancelSignalKill, MemoryMax: limit}
			execution, err := process.Begin(t.Context(), request)
			if err != nil {
				t.Fatalf("Begin() error = %v (stderr %q), want nil", err, stderr.String())
			}
			_, waitErr := execution.Wait()
			if err := errors.Join(waitErr, execution.Sweep()); err != nil {
				t.Fatalf("Wait() error = %v (stderr %q), want nil", err, stderr.String())
			}
			got := strings.Split(strings.TrimSuffix(stdout.String(), "\x00"), "\x00")
			if !slices.Equal(got, want) {
				t.Fatalf("child arguments = %q (stderr %q), want %q", got, stderr.String(), want)
			}
		})
	}
}
