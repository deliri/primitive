package release

import (
	"bytes"
	"errors"
	"testing"

	"github.com/deliri/primitive/v2027/core"
)

func TestRepositoryIndexVerdictSurvivesEverySplit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		wantErr     error
		name, input string
	}{
		{name: "clean entries", input: "H a\x00H dir/b\x00"},
		{name: "space and tag bytes inside a path", input: "H H S h\x00H  \x00"},
		{name: "assume-unchanged second entry", input: "H a\x00h b\x00", wantErr: errRepositoryStatusObserved},
		{name: "skip-worktree second entry", input: "H a\x00S b\x00", wantErr: errRepositoryStatusObserved},
		{name: "missing separator", input: "H a\x00Hb\x00", wantErr: core.ErrReleaseContract},
		{name: "empty path", input: "H a\x00H \x00", wantErr: core.ErrReleaseContract},
		{name: "truncated path", input: "H a\x00H b", wantErr: core.ErrReleaseContract},
		{name: "truncated tag", input: "H a\x00H", wantErr: core.ErrReleaseContract},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for split := range len(tc.input) + 1 {
				w := &repositoryIndexWriter{}
				_, err := w.Write([]byte(tc.input[:split]))
				if err == nil {
					_, err = w.Write([]byte(tc.input[split:]))
				}
				if err == nil {
					err = w.finish()
				}
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("split %d error = %v, want %v", split, err, tc.wantErr)
				}
			}
		})
	}
}

func BenchmarkRepositoryIndexWriter(b *testing.B) {
	data := bytes.Repeat([]byte("H internal/service/customer/invoice_projection_test.go\x00"), 600)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	w := &repositoryIndexWriter{}
	for b.Loop() {
		if _, err := w.Write(data); err != nil {
			b.Fatal(err)
		}
	}
}
