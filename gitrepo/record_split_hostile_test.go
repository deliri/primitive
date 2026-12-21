package gitrepo

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2027/core"
)

type collectedPaths struct {
	refuse error
	paths  []string
}

func (c *collectedPaths) ConsumeWorktreeEntry(entry WorktreeEntry) error {
	if entry.Path.String() == "refuse" {
		return c.refuse
	}
	c.paths = append(c.paths, entry.Path.String())
	return nil
}

// A record means the same wherever the pipe happens to split it.
func TestGitRecordsSurviveEverySplit(t *testing.T) {
	t.Parallel()
	const stream = "a\x00dir/b c\x00d\x00"
	want := []string{"a", "dir/b c", "d"}
	for first := 0; first <= len(stream); first++ {
		for second := first; second <= len(stream); second++ {
			consumer := &collectedPaths{}
			entries := worktreeEntryWriter{consumer: consumer}
			var got []string
			records := recordWriter{separator: 0, record: func(line []byte) error { got = append(got, string(line)); return nil }}
			for _, part := range []string{stream[:first], stream[first:second], stream[second:]} {
				if n, err := entries.Write([]byte(part)); n != len(part) || err != nil {
					t.Fatalf("split %d,%d entries Write() = %d/%v, want %d/nil", first, second, n, err, len(part))
				}
				if n, err := records.Write([]byte(part)); n != len(part) || err != nil {
					t.Fatalf("split %d,%d records Write() = %d/%v, want %d/nil", first, second, n, err, len(part))
				}
			}
			summary, err := entries.finish()
			if err != nil || summary.Entries != 3 || summary.Bytes.Uint64() != uint64(len(stream)) || !slices.Equal(consumer.paths, want) {
				t.Fatalf("split %d,%d entries = %q/%+v/%v, want %q", first, second, consumer.paths, summary, err, want)
			}
			if err := records.finish(); err != nil || records.records != 3 || !slices.Equal(got, want) {
				t.Fatalf("split %d,%d records = %q/%v, want %q", first, second, got, err, want)
			}
		}
	}
}

// The count returned with a refusal names the bytes consumed up to it.
func TestGitRecordRefusalKeepsItsPosition(t *testing.T) {
	t.Parallel()
	refusal := errors.New("consumer refused")
	atBound := strings.Repeat("x", inventoryRecordMaximum)
	entry := func() writerUnderTest {
		w := &worktreeEntryWriter{consumer: &collectedPaths{refuse: refusal}}
		return writerUnderTest{write: w.Write, finish: func() error { _, err := w.finish(); return err }}
	}
	record := func() writerUnderTest {
		w := &recordWriter{separator: '\n', record: func(line []byte) error {
			if string(line) == "refuse" {
				return refusal
			}
			return nil
		}}
		return writerUnderTest{write: w.Write, finish: w.finish}
	}
	for _, tc := range []struct {
		name    string
		open    func() writerUnderTest
		input   string
		wantErr error
		wantN   int
	}{
		{name: "path refused mid-write", open: entry, input: "ok\x00refuse\x00later\x00", wantN: 10, wantErr: refusal},
		{name: "empty path", open: entry, input: "ok\x00\x00later\x00", wantN: 4, wantErr: core.ErrGitRepositoryOutput},
		{name: "unfinished path", open: entry, input: "ok\x00tail", wantN: 7, wantErr: core.ErrGitRepositoryOutput},
		{name: "record refused mid-write", open: record, input: "ok\nrefuse\nlater\n", wantN: 10, wantErr: refusal},
		{name: "record exactly at its bound", open: record, input: atBound + "\n", wantN: inventoryRecordMaximum + 1},
		{name: "record one byte past its bound", open: record, input: "ok\n" + atBound + "x\n", wantN: 3 + inventoryRecordMaximum, wantErr: core.ErrGitRepositoryOutput},
		{name: "unfinished record", open: record, input: "ok\ntail", wantN: 7, wantErr: core.ErrGitRepositoryOutput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := tc.open()
			n, err := w.write([]byte(tc.input))
			if n != tc.wantN {
				t.Fatalf("Write() = %d/%v, want %d bytes consumed", n, err, tc.wantN)
			}
			if err == nil {
				err = w.finish()
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				if err := w.finish(); !errors.Is(err, tc.wantErr) {
					t.Fatalf("finish() after refusal = %v, want %v", err, tc.wantErr)
				}
			}
		})
	}
}

type writerUnderTest struct {
	write  func([]byte) (int, error)
	finish func() error
}

type discardPaths struct{}

func (discardPaths) ConsumeWorktreeEntry(WorktreeEntry) error { return nil }

func BenchmarkGitRecordSplit(b *testing.B) {
	path := []byte("internal/service/customer/invoice_projection_test.go")
	b.Run("worktree entries", func(b *testing.B) {
		data := bytes.Repeat(append(slices.Clone(path), 0), 600)
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		w := worktreeEntryWriter{consumer: discardPaths{}}
		for b.Loop() {
			if _, err := w.Write(data); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("inventory records", func(b *testing.B) {
		data := bytes.Repeat(append(slices.Clone(path), '\n'), 600)
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		w := recordWriter{separator: '\n', record: func([]byte) error { return nil }}
		for b.Loop() {
			if _, err := w.Write(data); err != nil {
				b.Fatal(err)
			}
		}
	})
}
