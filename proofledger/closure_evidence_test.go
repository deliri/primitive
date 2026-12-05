package proofledger

import (
	"bytes"
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/controlwire"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

func closureEvidenceFixture() ClosureEvidence {
	return ClosureEvidence{
		FailedAt:      temporal.InstantFromNanoseconds(1827964800000000000),
		CorrectedAt:   temporal.InstantFromNanoseconds(1827964800000000001),
		Repository:    core.SHA256Of([]byte("isolated random namespace fixture")),
		FailedSHA256:  core.SHA256Of([]byte("failed operation")),
		FixedSHA256:   core.SHA256Of([]byte("fixed operation")),
		ClosureSHA256: core.SHA256Of([]byte("complete synthetic private proof")),
		Revision:      controlwire.Revision2026V1,
	}
}

func TestClosureEvidenceLayerTriad(t *testing.T) {
	t.Parallel()
	baseline := closureEvidenceFixture()
	data, err := baseline.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	name, err := baseline.EntryName()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := baseline.ClosureSHA256.Hex()
	if err != nil || name.String() != "closure-"+digest+".json" {
		t.Fatalf("catalog name = %v with %v, want proof-derived name", name, err)
	}
	var restored ClosureEvidence
	if err := restored.UnmarshalJSON(data); err != nil || restored != baseline {
		t.Fatalf("round trip = %v with %v, want exact closure", restored, err)
	}
	for _, row := range []struct {
		name string
		data []byte
	}{
		{name: "absent document preserves the prior record", data: nil},
		{name: "extra private command field is refused", data: append([]byte(`{"command":"private",`), data[1:]...)},
		{name: "canonical framing cannot be padded", data: append(bytes.Repeat([]byte(" "), ClosureEvidenceMaximumBytes), data...)},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			got := baseline
			if err := got.UnmarshalJSON(row.data); !errors.Is(err, core.ErrJSONContract) || got != baseline {
				t.Fatalf("decode = %v with %v, want refused and original", got, err)
			}
		})
	}
	repeated := baseline
	repeated.FixedSHA256 = repeated.FailedSHA256
	reversed := baseline
	reversed.CorrectedAt, reversed.FailedAt = reversed.FailedAt, reversed.CorrectedAt
	for _, malformed := range []ClosureEvidence{repeated, reversed, {}} {
		if err := malformed.Validate(); !errors.Is(err, core.ErrProofLedgerContract) {
			t.Fatalf("invalid closure validation = %v, want closed contract error", err)
		}
	}
}

func FuzzClosureEvidenceCanonicalClosure(f *testing.F) {
	original := closureEvidenceFixture()
	canonical, err := original.MarshalJSON()
	if err != nil {
		f.Fatal(err)
	}
	f.Add(canonical)
	f.Add([]byte{})
	f.Add([]byte(`{"command":"private"}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		got := original
		if err := got.UnmarshalJSON(data); err != nil {
			if !errors.Is(err, core.ErrJSONContract) || got != original {
				t.Fatalf("rejected document = %v with %v, want original and typed refusal", got, err)
			}
			return
		}
		again, err := got.MarshalJSON()
		if err != nil || !bytes.Equal(again, data) || len(again) > ClosureEvidenceMaximumBytes {
			t.Fatalf("accepted projection = %d bytes with %v, want bounded canonical bytes", len(again), err)
		}
		var roundTrip ClosureEvidence
		if err := roundTrip.UnmarshalJSON(again); err != nil || roundTrip != got {
			t.Fatalf("second decode = %v with %v, want identical closure", roundTrip, err)
		}
	})
}
