package proofledger

import (
	"bytes"
	"os"
	"testing"

	"github.com/deliri/primitive/v2026/controlwire"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/id"
	"github.com/deliri/primitive/v2026/timeproof"
)

func sealedEvidenceFixture(t testing.TB) SealedEvidence {
	t.Helper()
	encoded, err := os.ReadFile("testdata/ledger_timestamp_digicert.json")
	if err != nil {
		t.Fatal(err)
	}
	var timestamp timeproof.TimestampSource
	if err := timestamp.UnmarshalJSON(encoded); err != nil {
		t.Fatal(err)
	}
	run, err := id.ParseUUIDv7("019de232-2328-7167-a1d5-7c9e9823da7b")
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := NewLedgerIdentity(run)
	if err != nil {
		t.Fatal(err)
	}
	var chain core.SHA256Digest
	encodedChain := []byte(`"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`)
	if err := chain.UnmarshalJSON(encodedChain); err != nil {
		t.Fatal(err)
	}
	return SealedEvidence{
		Ledger: ledger, ChainSHA256: chain, Timestamp: timestamp, Revision: controlwire.Revision2026V1,
		ManifestSHA256: core.SHA256Of([]byte("manifest")), IndexSHA256: core.SHA256Of([]byte("index")),
		ReportSHA256: core.SHA256Of([]byte("report")), AttestationSHA256: core.SHA256Of([]byte("attestation")),
	}
}

func TestSealedEvidenceAuthenticatesExactLedgerTimestamp(t *testing.T) {
	t.Parallel()
	evidence := sealedEvidenceFixture(t)
	canonical, err := evidence.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var decoded SealedEvidence
	if err := decoded.UnmarshalJSON(canonical); err != nil {
		t.Fatal(err)
	}
	timestamp, err := decoded.VerifyTimestamp()
	if err != nil || timestamp.Validate() != nil {
		t.Fatalf("verified timestamp error = %v", err)
	}
	for _, row := range []struct {
		mutate func(*SealedEvidence)
		name   string
	}{
		{name: "signed timestamp from a different ledger", mutate: func(value *SealedEvidence) {
			value.ChainSHA256 = core.SHA256Of([]byte("another ledger"))
		}},
		{name: "altered response", mutate: func(value *SealedEvidence) {
			value.Timestamp.Response = append([]byte(nil), value.Timestamp.Response...)
			value.Timestamp.Response[0] ^= 1
		}},
		{name: "missing timestamp", mutate: func(value *SealedEvidence) { value.Timestamp = timeproof.TimestampSource{} }},
	} {
		t.Run(row.name, func(t *testing.T) {
			changed := evidence
			row.mutate(&changed)
			if proof, err := changed.VerifyTimestamp(); err == nil || proof.Validate() == nil {
				t.Fatal("altered evidence yielded an authoritative timestamp")
			}
		})
	}
}

func FuzzSealedEvidenceCanonicalClosure(f *testing.F) {
	evidence := sealedEvidenceFixture(f)
	canonical, err := evidence.MarshalJSON()
	if err != nil {
		f.Fatal(err)
	}
	f.Add(canonical)
	f.Add(append([]byte(" "), canonical...))
	f.Add(append([]byte(`{"source":"foreign",`), canonical[1:]...))
	f.Add(append([]byte(`{"ledger":null,`), canonical[1:]...))
	f.Add([]byte(`{}{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		decoded := evidence
		if err := decoded.UnmarshalJSON(data); err != nil {
			retained, err := decoded.MarshalJSON()
			if err != nil || !bytes.Equal(retained, canonical) {
				t.Fatal("refused bytes changed the caller's prior evidence")
			}
			return
		}
		encoded, err := decoded.MarshalJSON()
		if err != nil || !bytes.Equal(encoded, data) {
			t.Fatal("admitted evidence failed canonical round trip")
		}
	})
}
