package filestore_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"iter"
	"os"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/filestore"
)

func TestContentStreamOwnedLifetime(t *testing.T) {
	t.Parallel()
	refusal := errors.New("source refused")
	one, err := core.NewByteLength(1)
	if err != nil {
		t.Fatal(err)
	}
	two, err := core.NewByteLength(2)
	if err != nil {
		t.Fatal(err)
	}
	a := filestore.ContentIndexEntry{Digest: core.SHA256Of([]byte("a")), Extent: one}
	b := filestore.ContentIndexEntry{Digest: core.SHA256Of([]byte("b")), Extent: one}
	cases := []struct {
		fail     error
		want     error
		name     string
		records  []filestore.ContentIndexEntry
		observed uint64
		unique   uint64
	}{
		{name: "empty admitted stream", records: nil, fail: nil, want: nil, observed: 0, unique: 0},
		{name: "unique records", records: []filestore.ContentIndexEntry{a, b}, fail: nil, want: nil, observed: 2, unique: 2},
		{name: "repeated record", records: []filestore.ContentIndexEntry{b, a, b}, fail: nil, want: nil, observed: 3, unique: 2},
		{name: "conflicting extent", records: []filestore.ContentIndexEntry{a, {Digest: a.Digest, Extent: two}}, fail: nil, want: core.ErrFilestoreConflict, observed: 0, unique: 0},
		{name: "source fails after prefix", records: []filestore.ContentIndexEntry{a}, fail: refusal, want: refusal, observed: 0, unique: 0},
		{name: "invalid source record", records: []filestore.ContentIndexEntry{{}}, fail: nil, want: core.ErrFilestoreContract, observed: 0, unique: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			directory := t.TempDir()
			parent, err := core.ParseAbsolutePath(directory)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			source := func(yield func(filestore.ContentIndexEntry, error) bool) {
				for _, record := range tc.records {
					if !yield(record, nil) {
						return
					}
				}
				if tc.fail != nil {
					yield(filestore.ContentIndexEntry{}, tc.fail)
				}
			}
			got, err := filestore.SortContentStream(t.Context(), filestore.ContentStreamRequest{Parent: parent, Source: source, Destination: &output})
			if !errors.Is(err, tc.want) {
				t.Fatalf("SortContentStream() = %v, want %v", err, tc.want)
			}
			if got.Observed != tc.observed || got.Unique.Entries != tc.unique {
				t.Fatalf("summary = %+v, want observed=%d unique=%d", got, tc.observed, tc.unique)
			}
			if tc.want != nil && output.Len() != 0 {
				t.Fatalf("failed source/sort emitted %d destination bytes", output.Len())
			}
			if tc.want == nil {
				var emitted uint64
				for {
					_, err := filestore.ReadContentIndexEntry(&output)
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					emitted++
				}
				if emitted != tc.unique {
					t.Fatalf("emitted = %d, want %d", emitted, tc.unique)
				}
			}
			entries, err := os.ReadDir(directory)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Fatalf("owned sort left %d scratch entries", len(entries))
			}
		})
	}
}

func TestContentStreamTrustBoundary(t *testing.T) {
	t.Parallel()
	parent, err := core.ParseAbsolutePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	empty := iter.Seq2[filestore.ContentIndexEntry, error](func(func(filestore.ContentIndexEntry, error) bool) {})
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	cases := []struct {
		request filestore.ContentStreamRequest
		ctx     context.Context
		want    error
		name    string
	}{
		{name: "nil context", ctx: nil, request: filestore.ContentStreamRequest{Parent: parent, Source: empty, Destination: io.Discard}, want: core.ErrNilContext},
		{name: "canceled admission", ctx: canceled, request: filestore.ContentStreamRequest{Parent: parent, Source: empty, Destination: io.Discard}, want: context.Canceled},
		{name: "missing parent", ctx: t.Context(), request: filestore.ContentStreamRequest{Source: empty, Destination: io.Discard}, want: core.ErrFilestoreContract},
		{name: "missing source", ctx: t.Context(), request: filestore.ContentStreamRequest{Parent: parent, Destination: io.Discard}, want: core.ErrFilestoreContract},
		{name: "missing destination", ctx: t.Context(), request: filestore.ContentStreamRequest{Parent: parent, Source: empty}, want: core.ErrFilestoreContract},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := filestore.SortContentStream(tc.ctx, tc.request)
			if !errors.Is(err, tc.want) || got != (filestore.ContentStreamSummary{}) {
				t.Fatalf("got (%+v,%v), want zero and %v", got, err, tc.want)
			}
		})
	}
}
