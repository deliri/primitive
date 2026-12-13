package hostfacts_test

import (
	"github.com/deliri/primitive/v2026/hostfacts"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Darwin can return an absolute executable path containing the caller's "..".
func TestExecutableFromParentDirectory(t *testing.T) {
	t.Parallel()
	const marker = "PRIMITIVE_TEST_EXECUTABLE"
	if expected := os.Getenv(marker); expected != "" {
		got, err := hostfacts.Executable()
		if err != nil || got.String() != expected {
			t.Fatalf("executable = %q, %v, want %q", got.String(), err, expected)
		}
		return
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	self, err = filepath.EvalSymlinks(self)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = os.Mkdir(filepath.Join(dir, "child"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(self, filepath.Join(dir, "binary")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "../binary", "-test.run=^TestExecutableFromParentDirectory$")
	cmd.Dir = filepath.Join(dir, "child")
	cmd.Env = append(os.Environ(), marker+"="+self)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v %s", err, out)
	}
}
