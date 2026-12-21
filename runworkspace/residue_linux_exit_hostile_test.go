//go:build linux

package runworkspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// Unrelated processes end while the table is being read. The kernel answers a
// read of an ended process with ESRCH and a lookup with a missing file; neither
// is a failure to observe the host. Every error here comes from the kernel.
func TestResidueRecognizesProcessThatEndedMidRead(t *testing.T) {
	t.Parallel()
	command := exec.CommandContext(t.Context(), "/bin/sleep", "60")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join("/proc", strconv.Itoa(command.Process.Pid))
	status, err := os.Open(filepath.Join(directory, "status"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := status.Close(); err != nil {
			t.Error(err)
		}
	}()
	live, err := os.Open(filepath.Join(directory, "status"))
	if err != nil {
		t.Fatal(err)
	}
	owned, liveErr := statusOwnedBy(live, uint32(os.Getuid()))
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}
	if liveErr != nil || !owned {
		t.Fatalf("statusOwnedBy(live process) = (%t, %v), want (true, nil)", owned, liveErr)
	}
	if err := command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err == nil {
		t.Fatal("Wait(killed process) error = nil, want the kill reported")
	}
	if _, err := statusOwnedBy(status, uint32(os.Getuid())); err == nil || !processGone(err) {
		t.Errorf("read of ended process = %v, processGone = %t, want an error recognized as gone", err, processGone(err))
	}
	if _, err := os.Open(filepath.Join(directory, "status")); err == nil || !processGone(err) {
		t.Errorf("lookup of ended process = %v, processGone = %t, want an error recognized as gone", err, processGone(err))
	}
	if _, err := statusOwnedBy(directoryReader(t), 0); err == nil || processGone(err) {
		t.Errorf("read of a directory = %v, processGone = %t, want an unrelated failure kept", err, processGone(err))
	}
}

func directoryReader(t *testing.T) *os.File {
	t.Helper()
	file, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	return file
}
