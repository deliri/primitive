package proofledger

import (
	"bytes"
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/controlplane"
	"github.com/deliri/primitive/v2026/controlwire"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

func fuzzEffortFixture(t testing.TB) FuzzEffortEvidence {
	t.Helper()
	cpu, err := temporal.DurationFromSeconds(7)
	if err != nil {
		t.Fatal(err)
	}
	return FuzzEffortEvidence{
		RunSHA256:       core.SHA256Of([]byte("random local run identity")),
		StatementSHA256: core.SHA256Of([]byte("private signed statement")),
		Start:           temporal.InstantFromNanoseconds(1827964800000000000),
		End:             temporal.InstantFromNanoseconds(1827964801000000000),
		CPU:             cpu, Outcome: controlplane.OutcomeClass(2), Revision: controlwire.Revision2026V1,
		Executions: 240, CandidateSightings: 3, UniqueCandidates: 2,
	}
}

func TestFuzzEffortEvidenceLayerTriad(t *testing.T) {
	t.Parallel()
	original := fuzzEffortFixture(t)
	canonical, err := original.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var restored FuzzEffortEvidence
	if err := restored.UnmarshalJSON(canonical); err != nil || restored != original {
		t.Fatalf("restored effort = %v with %v, want exact counts, time and digests", restored, err)
	}
	sum := core.SHA256Of(canonical)
	hash, err := sum.Hex()
	if err != nil {
		t.Fatal(err)
	}
	name, err := FuzzEffortEntryName(sum)
	if err != nil || name.String() != hash+".work-statement.input" {
		t.Fatalf("entry name = %v with %v, want canonical object-bound name", name, err)
	}

	for _, row := range []struct {
		name string
		edit func(*FuzzEffortEvidence)
		want error
	}{
		{name: "unknown executions preserve absence", edit: func(e *FuzzEffortEvidence) { e.Executions = -1 }},
		{name: "zero observed executions are exact", edit: func(e *FuzzEffortEvidence) { e.Executions = 0 }},
		{name: "execution count below the unknown sentinel", edit: func(e *FuzzEffortEvidence) { e.Executions = -2 }, want: core.ErrProofLedgerContract},
		{name: "unique candidates cannot exceed sightings", edit: func(e *FuzzEffortEvidence) { e.UniqueCandidates = e.CandidateSightings + 1 }, want: core.ErrProofLedgerContract},
		{name: "current highest product outcome", edit: func(e *FuzzEffortEvidence) { e.Outcome = FuzzEffortMaximumOutcomeClass }},
		{name: "foreign product outcome", edit: func(e *FuzzEffortEvidence) { e.Outcome = FuzzEffortMaximumOutcomeClass + 1 }, want: core.ErrProofLedgerContract},
		{name: "ending time reversed", edit: func(e *FuzzEffortEvidence) { e.End, e.Start = e.Start, e.End }, want: core.ErrProofLedgerContract},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			value := original
			row.edit(&value)
			if err := value.Validate(); !errors.Is(err, row.want) {
				t.Fatalf("Validate = %v, want %v", err, row.want)
			}
		})
	}
	for _, invalid := range [][]byte{nil, append([]byte(`{"package":"private",`), canonical[1:]...), append(canonical, ' ')} {
		reused := original
		if err := reused.UnmarshalJSON(invalid); !errors.Is(err, core.ErrJSONContract) || reused != original {
			t.Fatalf("rejected statement = %v with %v, want original and JSON contract error", reused, err)
		}
	}
}

func FuzzEffortEvidenceCanonicalClosure(f *testing.F) {
	original := fuzzEffortFixture(f)
	canonical, err := original.MarshalJSON()
	if err != nil {
		f.Fatal(err)
	}
	f.Add(canonical)
	f.Add([]byte{})
	f.Add([]byte(`{"module":"private"}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		value := original
		if err := value.UnmarshalJSON(data); err != nil {
			if !errors.Is(err, core.ErrJSONContract) || value != original {
				t.Fatalf("rejected value = %v with %v, want original and typed error", value, err)
			}
			return
		}
		encoded, err := value.MarshalJSON()
		if err != nil || len(encoded) > FuzzEffortEvidenceMaximumBytes || !bytes.Equal(data, encoded) {
			t.Fatalf("canonical output = %d bytes with %v, want unchanged bounded body", len(encoded), err)
		}
		var restored FuzzEffortEvidence
		if err := restored.UnmarshalJSON(encoded); err != nil || restored != value {
			t.Fatalf("restored evidence = %v with %v, want exact typed facts", restored, err)
		}
	})
}
