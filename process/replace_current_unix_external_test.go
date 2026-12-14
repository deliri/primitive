//go:build unix

package process_test

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/process"
)

// The parent starts the original image as its direct child and compares the
// identity the kernel gave that child with the identity the reporting image
// observes for itself. Equality is the replacement; a relayed child differs.
func TestReplaceCurrentNativeLayerTriad(t *testing.T) {
	t.Parallel()

	rows := []struct {
		name            string
		behavior        string
		forwarded       []string
		wantEnvironment []string
		wantSameProcess bool
	}{
		{
			name: "positive/exact argv and environment reach the same process", behavior: "replace-image:exact",
			forwarded: []string{"first", "", "two words", "-flag=value"}, wantSameProcess: true,
			wantEnvironment: []string{replacedImageMarker + "=exact=value"},
		},
		{
			name: "neutral/empty environment without arguments", behavior: "replace-image:empty",
			wantSameProcess: true, wantEnvironment: []string{},
		},
		{name: "negative/a relayed child is a different process", behavior: "relay-image", forwarded: []string{"relayed"}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			directory, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatalf("EvalSymlinks(temporary directory) error = %v, want nil", err)
			}
			var stdout, stderr bytes.Buffer
			request := withArguments(t, processRequest(t, row.behavior, process.Streams{Stdin: bytes.NewReader(nil), Stdout: &stdout, Stderr: &stderr}), row.forwarded...)
			request.WorkingDirectory = absolutePath(t, directory)
			execution, err := process.Begin(t.Context(), request)
			if err != nil {
				t.Fatalf("process.Begin(%s) error = %v, want nil", row.behavior, err)
			}
			started, identityErr := execution.Identity()
			result, waitErr := execution.Wait()
			if identityErr != nil || waitErr != nil {
				t.Fatalf("started image = (identity %v, wait %v), want nil; stderr %q", identityErr, waitErr, stderr.String())
			}
			observed, err := result.Observation()
			if err != nil || observed.ExitCode != replacedImageStatus || observed.TerminationSignal != nil || stderr.Len() != 0 {
				t.Fatalf("observation = (%+v, %v, stderr %q), want the reporting image's own status %d", observed, err, stderr.String(), replacedImageStatus)
			}
			var report replacedImageReport
			// Gob type IDs are local to each process. The bytes.Reader implements
			// io.ByteReader, so the decoder leaves any trailing output in it.
			wire := bytes.NewReader(stdout.Bytes())
			if err := gob.NewDecoder(wire).Decode(&report); err != nil {
				t.Fatalf("report decode error = %v, want nil; stdout %q", err, stdout.String())
			}
			if wire.Len() != 0 {
				t.Fatalf("extra stdout after report = %d bytes, want 0", wire.Len())
			}
			if same := report.Identity == int(started); same != row.wantSameProcess {
				t.Fatalf("reporting identity = %d beside started %d, want same process %t", report.Identity, started, row.wantSameProcess)
			}
			wantArguments := row.forwarded
			if wantArguments == nil {
				wantArguments = []string{}
			}
			if !slices.Equal(report.Arguments, wantArguments) || report.WorkingDirectory != directory {
				t.Fatalf("reporting image = (argv %q, directory %q), want (%q, %q)", report.Arguments, report.WorkingDirectory, wantArguments, directory)
			}
			if row.wantEnvironment == nil {
				return
			}
			if !slices.Equal(report.Environment, row.wantEnvironment) {
				t.Fatalf("reporting environment = %q, want exactly %q", report.Environment, row.wantEnvironment)
			}
		})
	}
}

// A kernel refusal returns to the caller with its native cause. This test
// process is the caller: reaching each next row proves it was not replaced.
func TestReplaceCurrentNativeRefusalLeavesCallerRunning(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	unmarked := filepath.Join(directory, "unmarked")
	if err := os.WriteFile(unmarked, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(unmarked) error = %v, want nil", err)
	}
	cases := []struct {
		name string
		path string
		want error
	}{
		{name: "absent command", path: filepath.Join(directory, "absent"), want: fs.ErrNotExist},
		{name: "file without execute permission", path: unmarked, want: fs.ErrPermission},
		{name: "directory", path: directory, want: fs.ErrPermission},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := process.ReplaceCurrent(process.ReplaceRequest{Command: absolutePath(t, tc.path), Environment: process.Environment{Mode: process.EnvironmentModeExact}})
			if !errors.Is(err, core.ErrProcessStart) || !errors.Is(err, tc.want) {
				t.Fatalf("native refusal = %v, want %v with cause %v", err, core.ErrProcessStart, tc.want)
			}
		})
	}
}

// The original image demonstrably catches the terminate signal. After the
// replacement the same signal must end the process with the default action,
// reported to the parent as the new image's own termination signal.
func TestReplaceCurrentReturnsCaughtSignalsToTheNewImage(t *testing.T) {
	t.Parallel()

	ready := make(chan struct{})
	var stderr bytes.Buffer
	request := processRequest(t, "replace-image:caught-signal", process.Streams{Stdin: bytes.NewReader(nil), Stdout: &readyWriter{ready: ready}, Stderr: &stderr})
	// The backstop kills an image that survives the signal, so a relay that
	// keeps catching it fails here instead of blocking the suite.
	ctx, cancel := context.WithTimeout(t.Context(), processTestBackstop)
	defer cancel()
	execution, err := process.Begin(ctx, request)
	if err != nil {
		t.Fatalf("process.Begin(caught-signal) error = %v, want nil", err)
	}
	select {
	case <-ready:
		if err := execution.Deliver(process.CancelSignalTerminate); err != nil {
			t.Errorf("Execution.Deliver(terminate) error = %v, want nil", err)
		}
	case <-ctx.Done():
	}
	result, err := execution.Wait()
	if err != nil {
		t.Fatalf("Execution.Wait(replaced image) error = %v, want the terminate signal to end it; stderr %q", err, stderr.String())
	}
	signal, err := result.TerminationSignal()
	if err != nil || signal != process.SignalNumber(syscall.SIGTERM) {
		t.Fatalf("replaced image termination = (%d, %v), want default terminate signal %d; stderr %q", signal, err, syscall.SIGTERM, stderr.String())
	}
}
