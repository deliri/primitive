package filestore_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/filestore"
)

func TestWalkIncludingStartUsesHeldDirectoryAndHonorsFirstDecision(t *testing.T) {
	t.Parallel()
	const start = "start"
	const child = "child"
	refused := errors.New("refused starting directory")
	for _, row := range []struct {
		name      string
		include   bool
		directive filestore.WalkDirective
		visitErr  error
		wantErr   error
		wantPaths []string
	}{
		{name: "old walk visits only descendants", wantPaths: []string{filepath.Join(start, child)}},
		{name: "start precedes descendants", include: true, directive: filestore.WalkContinue, wantPaths: []string{start, filepath.Join(start, child)}},
		{name: "skip start leaves descendants unread", include: true, directive: filestore.WalkSkipDirectory, wantPaths: []string{start}},
		{name: "start refusal retains native cause", include: true, visitErr: refused, wantErr: refused, wantPaths: []string{start}},
		{name: "unknown start directive refuses", include: true, wantErr: core.ErrFilestoreContract, wantPaths: []string{start}},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			request := filestore.WalkRequest{
				Location: walkStartLocation(t, start, child),
				Visit: func(entry filestore.WalkEntry) (filestore.WalkDirective, error) {
					path := entry.Path.String()
					got = append(got, path)
					if path == start {
						if err := entry.Validate(); err != nil || !entry.Entry.IsDir() || entry.Entry.Name() != start {
							t.Fatalf("starting entry = %v/%v, want held directory", entry, err)
						}
						return row.directive, row.visitErr
					}
					return filestore.WalkContinue, nil
				},
			}
			walk := filestore.Walk
			if row.include {
				walk = filestore.WalkIncludingStart
			}
			if err := walk(t.Context(), request); !errors.Is(err, row.wantErr) || !slices.Equal(got, row.wantPaths) {
				t.Fatalf("walk = %v/%v, want %v/%v", got, err, row.wantPaths, row.wantErr)
			}
		})
	}
}

func walkStartLocation(t *testing.T, start, child string) filestore.Location {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, start), 0o700); err != nil {
		t.Fatalf("create start = %v, want nil", err)
	}
	if err := os.WriteFile(filepath.Join(root, start, child), nil, 0o600); err != nil {
		t.Fatalf("write child = %v, want nil", err)
	}
	return filestore.Location{Root: requireTestRoot(t, root), Path: mustRelativePath(t, start)}
}
