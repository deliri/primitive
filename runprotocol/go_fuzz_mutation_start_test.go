package runprotocol

import (
	"errors"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

const (
	mutationProgressInitial = "fuzz: elapsed: 0s, gathering baseline coverage: 0/3 completed\n"
	mutationProgressFinal   = "fuzz: elapsed: 12s, gathering baseline coverage: 3/3 completed, now fuzzing with 1 workers\n"
	mutationProgressRunning = "fuzz: elapsed: 15s, execs: 5 (1/sec), new interesting: 0 (total: 3)\n"
)

func TestGoFuzzMutationStartObservesOneNativeTransition(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		want   error
		name   string
		output string
		calls  int
	}{
		{name: "complete covered baseline", output: mutationProgressInitial + mutationProgressFinal + mutationProgressRunning, calls: 1},
		{name: "uncovered seed phase", output: strings.ReplaceAll(mutationProgressInitial+mutationProgressFinal, "gathering baseline coverage", "testing seed corpus"), calls: 1},
		{name: "unrelated records are not retained", output: mutationProgressInitial + strings.Repeat("x", 1<<15) + "\n" + mutationProgressFinal, calls: 1},
		{name: "empty corpus", output: "warning: starting with empty corpus\nfuzz: elapsed: 0s, execs: 0 (0/sec), new interesting: 0 (total: 0)\n", calls: 1},
		{name: "missing completion", output: mutationProgressInitial, want: core.ErrGoToolchainOutput},
		{name: "premature announcement", output: mutationProgressFinal + mutationProgressInitial + mutationProgressFinal, want: core.ErrGoToolchainOutput},
		{name: "second completion", output: mutationProgressInitial + mutationProgressFinal + mutationProgressFinal, calls: 1, want: core.ErrGoToolchainOutput},
		{name: "incomplete count", output: mutationProgressInitial + strings.Replace(mutationProgressFinal, "3/3", "2/3", 1), want: core.ErrGoToolchainOutput},
		{name: "changed corpus", output: mutationProgressInitial + strings.Replace(mutationProgressFinal, "3/3", "4/4", 1), want: core.ErrGoToolchainOutput},
		{name: "unfinished record", output: mutationProgressInitial + strings.TrimSuffix(mutationProgressFinal, "\n"), want: core.ErrGoToolchainOutput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			start, err := NewGoFuzzMutationStart(func() { calls++ })
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < len(tc.output); i += 17 {
				chunk := []byte(tc.output[i:min(i+17, len(tc.output))])
				if written, err := start.Write(chunk); err != nil || written != len(chunk) {
					t.Fatalf("write = (%d, %v), want (%d, nil)", written, err, len(chunk))
				}
			}
			if err := start.Check(); calls != tc.calls || !errors.Is(err, tc.want) {
				t.Fatalf("starts = %d, error = %v, want %d and %v", calls, err, tc.calls, tc.want)
			}
		})
	}
}

func FuzzGoFuzzMutationStartConservesChunkedProgress(f *testing.F) {
	for _, text := range []string{
		"",
		mutationProgressInitial + mutationProgressFinal,
		mutationProgressFinal + mutationProgressInitial,
		mutationProgressInitial + mutationProgressFinal + mutationProgressFinal,
		"warning: starting with empty corpus\nfuzz: elapsed: 0s, execs: 0 (0/sec)\n",
		strings.Repeat("x", GoFuzzProgressLineBytes+1) + "\n" + mutationProgressInitial + mutationProgressFinal,
	} {
		f.Add(text, uint8(17))
	}
	f.Fuzz(func(t *testing.T, text string, chunk uint8) {
		whole, wholeErr := mutationStartFromChunks(t, text, max(1, len(text)))
		split, splitErr := mutationStartFromChunks(t, text, int(chunk)+1)
		if split != whole || split > 1 || !errors.Is(splitErr, wholeErr) {
			t.Fatalf("chunked transition = (%d, %v), want whole observation (%d, %v)", split, splitErr, whole, wholeErr)
		}
	})
}

func mutationStartFromChunks(t *testing.T, raw string, step int) (int, error) {
	t.Helper()
	calls := 0
	start, err := NewGoFuzzMutationStart(func() { calls++ })
	if err != nil {
		t.Fatal(err)
	}
	for offset := 0; offset < len(raw); offset += step {
		data := raw[offset:min(len(raw), offset+step)]
		if _, err := start.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	return calls, start.Check()
}

func TestFuzzMutationAfterBaseline(t *testing.T) {
	t.Parallel()
	const seeds = mutationProgressInitial + mutationProgressFinal
	const justSeeds = "fuzz: elapsed: 12s, execs: 3 (0/sec)\n"
	const empty = "warning: starting with empty corpus\nfuzz: elapsed: 0s, execs: 0 (0/sec)\n"
	for _, tc := range []struct {
		name, transcript string
		want             bool
	}{
		{"absent", "", false},
		{"partial", mutationProgressInitial + mutationProgressRunning, false},
		{"worker only", seeds, false},
		{"seeds only", seeds + justSeeds, false},
		{"one mutation", seeds + "fuzz: elapsed: 13s, execs: 4 (1/sec)\n", true},
		{"native progress", seeds + justSeeds + mutationProgressRunning, true},
		{"unrelated", seeds + "log " + mutationProgressRunning, false},
		{"overflow", seeds + "fuzz: elapsed: 18s, execs: 18446744073709551616 (0/sec)\n", false},
		{"regression", seeds + mutationProgressRunning + justSeeds, false},
		{"late contradiction", seeds + mutationProgressRunning + mutationProgressInitial, false},
		{"empty", empty, false},
		{"empty advanced", empty + mutationProgressRunning, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			observer, err := NewGoFuzzMutationStart(func() {})
			if err != nil {
				t.Fatalf("observer: %v", err)
			}
			for i := 0; i < len(tc.transcript); i++ {
				if _, err := observer.Write([]byte(tc.transcript[i : i+1])); err != nil {
					t.Fatalf("write %d: %v", i, err)
				}
			}
			if got := observer.ObservedMutation(); got != tc.want {
				t.Fatalf("mutation=%t, want %t", got, tc.want)
			}
		})
	}
}
