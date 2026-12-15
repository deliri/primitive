package runprotocol

import (
	"bytes"
	"errors"
	"github.com/deliri/primitive/v2026/core"
	"testing"
)

// Every row changes only native evidence or the claim it is meant to support;
// the compact bytes are honestly resealed, so a stale digest cannot reject it.
func TestCompactReceiptExecutedFactsConsistency(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		edit func(testing.TB, *RunReceipt, []RunFact) []RunFact
		name string
	}{
		{name: "native nonzero exit cannot support claimed success", edit: func(_ testing.TB, _ *RunReceipt, f []RunFact) []RunFact { f[1].Execution.ExitCode = 1; return f }},
		{name: "completed execution cannot omit actual command", edit: func(_ testing.TB, _ *RunReceipt, f []RunFact) []RunFact { return f[1:] }},
		{name: "empty test evidence cannot claim a passing target", edit: func(_ testing.TB, r *RunReceipt, f []RunFact) []RunFact {
			r.Summary.Tests = RunCounts{}
			return append(f[:2], f[3:]...)
		}},
		{name: "missing benchmark measurements cannot claim measured pass", edit: func(t testing.TB, r *RunReceipt, f []RunFact) []RunFact {
			r.Kind = RunKindBenchmark
			r.Summary.Tests = RunCounts{StartedCount: 1}
			r.Summary.Benchmarks = &RunBenchmarkCounts{Rows: 1}
			f[2].Result = &RunResult{Kind: RunResultBenchmark, Suite: receiptLabel(t, "example.org/project/pkg"), Benchmark: &GoBenchmarkRow{Kind: GoBenchmarkRowMetricsMissing}}
			return f
		}},
		{name: "zero fuzz executions cannot claim measured campaign pass", edit: func(t testing.TB, r *RunReceipt, f []RunFact) []RunFact {
			r.Kind = RunKindFuzz
			zero := uint64(0)
			r.Summary.Fuzz = &RunFuzzCounts{Executions: &zero}
			f[2].Result.Kind = RunResultFuzz
			name := receiptLabel(t, "FuzzNative")
			f[2].Result.Name = &name
			return f
		}},
		{name: "unobserved fuzz executions cannot claim measured campaign pass", edit: func(_ testing.TB, r *RunReceipt, f []RunFact) []RunFact {
			r.Kind = RunKindFuzz
			r.Summary.Fuzz = nil
			return f
		}},
		{name: "fuzz executions cannot borrow an ordinary test terminal", edit: func(_ testing.TB, r *RunReceipt, f []RunFact) []RunFact {
			r.Kind = RunKindFuzz
			count := uint64(10)
			r.Summary.Fuzz = &RunFuzzCounts{Executions: &count}
			return f
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, f, _ := compactReceiptFixture(t)
			f = tc.edit(t, &r, f)
			for i := range f {
				f[i].Ordinal = uint64(i + 1)
			}
			var body bytes.Buffer
			sequence, err := WriteRunFacts(t.Context(), RunFactWriteRequest{Destination: &body, Facts: receiptFacts(f)})
			if err != nil {
				t.Fatal(err)
			}
			r.Facts = sequence
			err = VerifyRunFacts(t.Context(), RunFactStreamRequest{Source: bytes.NewReader(body.Bytes()), Receipt: r})
			if !errors.Is(err, core.ErrRunProtocolConflict) {
				t.Fatalf("resealed contradictory execution = %v, want conflict", err)
			}
		})
	}
}

func TestCompactReceiptPartialExecutionLayerTriad(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		wantErr error
		edit    func(*RunReceipt, []RunFact) []RunFact
		name    string
	}{
		{name: "cancelled process retains command without aggregate exit", edit: func(_ *RunReceipt, f []RunFact) []RunFact { return f }, wantErr: nil},
		{name: "cancelled process cannot discard actual command", edit: func(_ *RunReceipt, f []RunFact) []RunFact { return f[1:] }, wantErr: core.ErrRunProtocolConflict},
		{name: "pre execution cancellation has no invented command", edit: func(r *RunReceipt, _ []RunFact) []RunFact {
			r.Source.Captured = nil
			r.Worker = nil
			r.Budget = nil
			return nil
		}, wantErr: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, facts, _ := compactReceiptFixture(t)
			r.Outcome = OutcomeCancelled
			r.Terminal = TerminalCancelled
			r.Summary = RunSummary{}
			facts = tc.edit(&r, facts[:2])
			for i := range facts {
				facts[i].Ordinal = uint64(i + 1)
			}
			var body bytes.Buffer
			sequence, err := WriteRunFacts(t.Context(), RunFactWriteRequest{Destination: &body, Facts: receiptFacts(facts)})
			if err != nil {
				t.Fatal(err)
			}
			r.Facts = sequence
			err = VerifyRunFacts(t.Context(), RunFactStreamRequest{Source: bytes.NewReader(body.Bytes()), Receipt: r})
			if !errors.Is(err, tc.wantErr) || r.Summary.ExitCode != nil {
				t.Fatalf("partial cancelled execution = (%v,%v), want %v/unknown aggregate exit", err, r.Summary.ExitCode, tc.wantErr)
			}
		})
	}
}
