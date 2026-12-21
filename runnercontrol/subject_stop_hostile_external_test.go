//go:build unix

package runnercontrol_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/process"
	"github.com/deliri/primitive/v2027/runnercontrol"
)

type refusingWriter struct{ err error }

func (w refusingWriter) Write([]byte) (int, error) { return 0, w.err }

// The transient service lives in its own cgroup, so it survives a supervisor
// that ends any other way than by waiting for it. Each row ends a real
// supervisor process and reads what the real stop controller was asked to do.
func TestRunSubjectStopsServiceItsSupervisorAbandoned(t *testing.T) {
	t.Parallel()
	errRefused := errors.New("caller refused output")
	for _, row := range []struct {
		name           string
		supervisor     string
		controllerExit string
		cancel         bool
		refuseOutput   bool
		wantStop       bool
		wantErrs       []error
	}{
		{name: "neutral/clean exit already waited for the service", supervisor: "exit 0\n", controllerExit: "0"},
		{name: "neutral/failed test exit already waited for the service", supervisor: "exit 1\n", controllerExit: "0"},
		{name: "hostile/supervisor killed from outside", supervisor: "kill -KILL $$\n", controllerExit: "0", wantStop: true},
		{name: "hostile/caller refuses output", supervisor: "while :; do printf 'ready\\n'; done\n", controllerExit: "0", refuseOutput: true, wantStop: true, wantErrs: []error{errRefused}},
		{name: "positive/cancelled run", supervisor: "while :; do printf 'ready\\n'; done\n", controllerExit: "0", cancel: true, wantStop: true, wantErrs: []error{context.Canceled}},
		{name: "positive/service already gone is stopped", supervisor: "kill -KILL $$\n", controllerExit: "5", wantStop: true},
		{name: "negative/controller failure is reported", supervisor: "kill -KILL $$\n", controllerExit: "1", wantStop: true, wantErrs: []error{core.ErrProcessContract}},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			directory := t.TempDir()
			record := filepath.Join(directory, "stopped")
			capability := runnableSubjectCapability(t, subjectScript(t, directory, "supervisor", row.supervisor))
			capability.Execution.Subject.Controller = mustProfileAbsolutePath(t, subjectScript(t, directory, "controller", "printf '%s\\n' \"$*\" >> '"+record+"'\nexit "+row.controllerExit+"\n"))
			var stdout io.Writer = io.Discard
			if row.refuseOutput {
				stdout = refusingWriter{err: errRefused}
			}
			if row.cancel {
				stdout = &subjectCancellationWriter{cancel: cancel}
			}
			got, gotErr := runnercontrol.RunSubject(ctx, capability, process.Streams{Stdin: bytes.NewReader(nil), Stdout: stdout, Stderr: io.Discard})
			if err := got.Validate(); err != nil {
				t.Fatalf("RunSubject() result validation error = %v, want reaped evidence", err)
			}
			if len(row.wantErrs) == 0 && gotErr != nil {
				t.Fatalf("RunSubject() error = %v, want nil", gotErr)
			}
			for _, wantErr := range row.wantErrs {
				if !errors.Is(gotErr, wantErr) {
					t.Fatalf("RunSubject() error = %v, want errors.Is %v", gotErr, wantErr)
				}
			}
			want := ""
			if row.wantStop {
				want = "stop primitive-run-" + capability.Experiment.String() + ".service\n"
			}
			gotStop, err := os.ReadFile(record)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if string(gotStop) != want {
				t.Fatalf("stop controller was asked %q, want %q", gotStop, want)
			}
		})
	}
}
