//go:build darwin || linux

package filestore_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/filestore"
)

// Independent Go acquisition supplies the platform-owned errno for a replaced
// regular entry. No Primitive classifier participates in the expected cause.
func nativeWalkDirectoryReopen(root *os.Root, path string) error {
	file, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	return file.Close()
}

func TestWalkInvalidNameDoesNotHideAdmittedSiblings(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("fixture requires a filesystem that preserves arbitrary filename bytes")
	}
	directory := t.TempDir()
	for _, name := range []string{"first", string([]byte{0xff}), "second"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root := requireTestRoot(t, directory)
	var visited []string
	request := filestore.WalkRequest{
		Location: filestore.Location{Root: root, Path: mustRelativePath(t, ".")},
		Visit: func(entry filestore.WalkEntry) (filestore.WalkDirective, error) {
			visited = append(visited, entry.Path.String())
			return filestore.WalkSkipDirectory, nil
		},
	}
	if err := filestore.Walk(t.Context(), request); !errors.Is(err, core.ErrFilestoreContract) {
		t.Fatalf("default walk = %v, want strict invalid-name refusal", err)
	}
	visited = nil
	invalid := 0
	request.OnInvalidName = func() error {
		invalid++
		return nil
	}
	if err := filestore.Walk(t.Context(), request); err != nil || invalid != 1 || len(visited) != 2 ||
		!((visited[0] == "first" && visited[1] == "second") || (visited[0] == "second" && visited[1] == "first")) {
		t.Fatalf("walk = %v with %d invalid names and error %v, want both admitted siblings and one invalid name", visited, invalid, err)
	}
	refusal := errors.New("walk callback refused")
	request.OnInvalidName = func() error { return refusal }
	if err := filestore.Walk(t.Context(), request); !errors.Is(err, refusal) {
		t.Fatalf("callback refusal = %v, want %v", err, refusal)
	}
}
