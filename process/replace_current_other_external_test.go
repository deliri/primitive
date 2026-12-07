//go:build !unix

package process_test

import (
	"errors"
	"os"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/process"
)

// A host with no image replacement refuses a valid request. The test
// continuing is the proof no child was started under the caller's name.
func TestReplaceCurrentIsRefusedWithoutNativeReplacement(t *testing.T) {
	t.Parallel()

	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v, want nil", err)
	}
	request := process.ReplaceRequest{Command: absolutePath(t, executable), Environment: process.Environment{Mode: process.EnvironmentModeExact}}
	if err := request.Validate(); err != nil {
		t.Fatalf("valid replacement request validation = %v, want nil", err)
	}
	if err := process.ReplaceCurrent(request); !errors.Is(err, core.ErrProcessUnsupported) {
		t.Fatalf("replacement on this host = %v, want %v", err, core.ErrProcessUnsupported)
	}
}
