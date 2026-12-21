package runworkspace

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/runnercontrol"
	"github.com/deliri/primitive/v2026/temporal"
)

type archiveMemberFixture struct {
	name    string
	content string
	mode    int64
	// lie changes the bytes the signed tree claims for this member.
	lie bool
}

// archiveMembersRequest signs an archive of the exact members in order and a
// tree computed here, independently of the extraction under test.
func archiveMembersRequest(t testing.TB, unit Unit, members []archiveMemberFixture) SourceArchiveAcquisitionRequest {
	t.Helper()
	_, seed, grant, trusted := sourceArchiveFixture(t, unit, nil)
	checkout, checkoutErr := joinLiteral(unit.Root, "checkout")
	var archive bytes.Buffer
	writer := tar.NewWriter(&archive)
	tree := sha256.New()
	setup := checkoutErr
	for _, member := range members {
		header := tar.Header{Name: member.name, Typeflag: tar.TypeReg, Mode: member.mode, Size: int64(len(member.content))}
		entry := treeEntry{destination: tree, mode: 0o400, size: uint64(len(member.content)), digest: core.SHA256Of([]byte(member.content))}
		if member.lie {
			entry.digest = core.SHA256Of([]byte(member.content + "x"))
		}
		if member.mode&0o111 != 0 {
			entry.mode = 0o500
		}
		if member.name[len(member.name)-1] == '/' {
			header.Typeflag, entry.mode = tar.TypeDir, 0o500
		}
		path, pathErr := core.ParseRelativePath(checkout.String() + "/" + string(bytes.TrimSuffix([]byte(member.name), []byte("/"))))
		entry.path = path
		_, contentErr := writerEntry(writer, &header, member.content)
		setup = errors.Join(setup, pathErr, contentErr, writeTreeEntry(entry))
	}
	setup = errors.Join(setup, writer.Close())
	manifest := seed.Manifest
	manifest.Tree = digestFromHash(tree)
	manifest.ArchiveDigest = core.SHA256Of(archive.Bytes())
	manifest.ArchiveBytes = sourceByteLength(t, uint64(archive.Len()))
	manifest.EntryMaximum = uint32(len(members))
	grant.Source.Tree = manifest.Tree
	key, _ := sourceSignerFixture(t)
	document, issueErr := runnercontrol.IssueSourceArchive(manifest, key)
	if err := errors.Join(setup, issueErr); err != nil {
		t.Fatalf("signed archive fixture error = %v, want nil", err)
	}
	return SourceArchiveAcquisitionRequest{Unit: unit, Grant: grant, Document: document, Trusted: trusted, ObservedAt: temporal.InstantFromNanoseconds(10), Source: bytes.NewReader(archive.Bytes())}
}

func writerEntry(writer *tar.Writer, header *tar.Header, content string) (int, error) {
	if err := writer.WriteHeader(header); err != nil {
		return 0, err
	}
	return writer.Write([]byte(content))
}

func TestSourceArchiveExtractionLayerTriad(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		members []archiveMemberFixture
		wantErr error
	}{
		{name: "positive files directories and executables keep exact bytes and sealed modes", members: []archiveMemberFixture{
			{name: "a.go", content: "package a\n", mode: 0o644}, {name: "bin/", mode: 0o755}, {name: "bin/run", content: "#!/bin/sh\n", mode: 0o755}, {name: "bin/run.txt", content: "z", mode: 0o600},
		}},
		{name: "neutral empty file is created empty", members: []archiveMemberFixture{{name: "empty", mode: 0o644}}},
		{name: "positive file wider than the copy window is whole", members: []archiveMemberFixture{{name: "wide", content: string(bytes.Repeat([]byte("0123456789"), 20_000)), mode: 0o644}}},
		{name: "negative signed tree that names other bytes removes the checkout", members: []archiveMemberFixture{{name: "a", content: "left", mode: 0o644}, {name: "b", content: "right", mode: 0o644, lie: true}}, wantErr: core.ErrPrimitiveContract},
		{name: "negative repeated member never replaces the first file", members: []archiveMemberFixture{{name: "a", content: "first", mode: 0o644}, {name: "a", content: "second", mode: 0o644}}, wantErr: core.ErrPrimitiveContract},
		{name: "negative file used as a directory is refused", members: []archiveMemberFixture{{name: "a", content: "file", mode: 0o644}, {name: "a/b", content: "child", mode: 0o644}}, wantErr: core.ErrFilestoreActivation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			manager, unit := sourceWorkspaceFixture(t)
			defer closeSourceManager(t, manager)
			defer cleanupSourceUnit(t, manager, unit)
			request := archiveMembersRequest(t, unit, tt.members)
			checkout := unit.Checkout.String()

			got, gotErr := manager.AcquireSourceArchive(t.Context(), request)
			if tt.wantErr != nil {
				_, statErr := manager.root.Lstat(checkout)
				if !errors.Is(gotErr, tt.wantErr) || got != (VerifiedSource{}) || !errors.Is(statErr, fs.ErrNotExist) {
					t.Fatalf("AcquireSourceArchive() = (%+v, %v), checkout stat %v, want zero, errors.Is(..., %v) and an absent checkout", got, gotErr, statErr, tt.wantErr)
				}
				return
			}
			if gotErr != nil {
				t.Fatalf("AcquireSourceArchive() error = %v, want nil", gotErr)
			}
			for _, member := range tt.members {
				assertExtractedMember(t, manager, checkout, member)
			}
		})
	}
}

func assertExtractedMember(t *testing.T, manager Manager, checkout string, member archiveMemberFixture) {
	t.Helper()
	name := checkout + "/" + member.name
	info, err := manager.root.Stat(name)
	if err != nil {
		t.Fatalf("Stat(%s) error = %v, want nil", member.name, err)
	}
	wantMode := fs.FileMode(0o400)
	if info.IsDir() || member.mode&0o111 != 0 {
		wantMode = 0o500
	}
	if info.Mode().Perm() != wantMode {
		t.Fatalf("%s mode = %#o, want %#o", member.name, info.Mode().Perm(), wantMode)
	}
	if info.IsDir() {
		return
	}
	got, err := manager.root.ReadFile(name)
	if err != nil || string(got) != member.content {
		t.Fatalf("%s = %d bytes (%v), want the %d signed bytes", member.name, len(got), err, len(member.content))
	}
}

// TestOccupiedCheckoutIsRefusedUntouched proves that acquisition never
// verifies, overwrites or removes a checkout another acquisition owns.
func TestOccupiedCheckoutIsRefusedUntouched(t *testing.T) {
	t.Parallel()
	member := archiveMemberFixture{name: "a.go", content: "package a\n", mode: 0o644}
	tests := []struct {
		name   string
		occupy func(t *testing.T, manager Manager, unit Unit)
	}{
		{name: "second acquisition keeps the first verified tree", occupy: func(t *testing.T, manager Manager, unit Unit) {
			if got, err := manager.AcquireSourceArchive(t.Context(), archiveMembersRequest(t, unit, []archiveMemberFixture{member})); err != nil {
				t.Fatalf("first AcquireSourceArchive() = (%+v, %v), want nil", got, err)
			}
		}},
		{name: "foreign tree with an unsigned name is not verified", occupy: func(t *testing.T, manager Manager, unit Unit) {
			checkout := unit.Checkout.String()
			if err := errors.Join(manager.root.Mkdir(checkout, 0o700), manager.root.WriteFile(checkout+"/"+member.name, []byte(member.content), 0o400), manager.root.WriteFile(checkout+"/unsigned.go", []byte("package b\n"), 0o400)); err != nil {
				t.Fatalf("foreign checkout setup error = %v, want nil", err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			manager, unit := sourceWorkspaceFixture(t)
			defer closeSourceManager(t, manager)
			defer cleanupSourceUnit(t, manager, unit)
			tt.occupy(t, manager, unit)

			got, gotErr := manager.AcquireSourceArchive(t.Context(), archiveMembersRequest(t, unit, []archiveMemberFixture{{name: "other.go", content: "package other\n", mode: 0o644}}))
			if !errors.Is(gotErr, core.ErrFilestoreConflict) || got != (VerifiedSource{}) {
				t.Fatalf("AcquireSourceArchive(occupied) = (%+v, %v), want zero and errors.Is(..., %v)", got, gotErr, core.ErrFilestoreConflict)
			}
			assertExtractedMember(t, manager, unit.Checkout.String(), member)
			if _, err := manager.root.Lstat(unit.Checkout.String() + "/other.go"); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("refused archive member stat = %v, want absent", err)
			}
		})
	}
}

// BenchmarkAcquireSourceArchive measures one verified checkout of small files.
func BenchmarkAcquireSourceArchive(b *testing.B) {
	for _, files := range []int{1, 32} {
		b.Run(fmt.Sprintf("files=%d", files), func(b *testing.B) {
			members := make([]archiveMemberFixture, files)
			for index := range members {
				members[index] = archiveMemberFixture{name: fmt.Sprintf("file-%03d.go", index), content: "package subject\n", mode: 0o644}
			}
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				manager, unit := sourceWorkspaceFixture(b)
				request := archiveMembersRequest(b, unit, members)
				b.StartTimer()
				got, err := manager.AcquireSourceArchive(b.Context(), request)
				b.StopTimer()
				if err != nil || got.Files != uint32(files) {
					b.Fatalf("AcquireSourceArchive() = (%+v, %v), want %d files and nil", got, err, files)
				}
				cleanupSourceUnit(b, manager, unit)
				closeSourceManager(b, manager)
				b.StartTimer()
			}
		})
	}
}
