package proofledger

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"github.com/deliri/primitive/v2026/attest"
	"github.com/deliri/primitive/v2026/core"
	"testing"
)

func TestMLDSA87AppendContinuity(t *testing.T) {
	t.Parallel()
	legacy := fixtureEvent(t, fixtureGenesis(t), 1, 1)
	old := fixtureReceiptDocument(t, legacy)
	key, err := attest.AdoptMLDSA87Key(bytes.Repeat([]byte{11}, 32))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := key.Destroy(); err != nil {
			t.Errorf("key.Destroy() error = %v, want nil", err)
		}
	}()
	trusted, err := key.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	id, err := trusted.ID()
	if err != nil {
		t.Fatal(err)
	}
	intent := fixtureIntent(t, legacy.Head(), 3, 2)
	intent.ActorKeyID = id
	if err := intent.Validate(); err == nil {
		t.Fatal("mixed actor error = nil, want refusal")
	}
	intent.Actor = core.Ed25519PublicKey{}
	event, err := NewEnvelope(Issue[ledgerTestPayload]{Intent: intent, Event: fixtureEventIdentity(t, 2), RecordedAt: fixtureInstant(t, 3)})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := event.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeEnvelope[ledgerTestPayload, *ledgerTestPayload](encoded)
	if err != nil || restored != event {
		t.Fatalf("event round trip = %t, %v, want true, nil", restored == event, err)
	}
	verifier, err := NewVerifier[ledgerTestPayload](legacy.Head())
	if err != nil {
		t.Fatal(err)
	}
	if err := verifier.Observe(restored); err != nil {
		t.Fatal(err)
	}
	if _, err := NewAppendReceipt(event, old.Receipt.Producer); err == nil {
		t.Fatal("classical issuance error = nil, want refusal")
	}
	if _, err := IssueMLDSA87Receipt(legacy, key); !errors.Is(err, core.ErrProofLedgerAppendReceiptMismatch) {
		t.Fatalf("classical event signing = %v, want mismatch", err)
	}
	doc, err := IssueMLDSA87Receipt(event, key)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var got MLDSA87ReceiptDocument
	if err := json.Unmarshal(wire, &got); err != nil || got != doc {
		t.Fatalf("receipt round trip = %t, %v, want true, nil", got == doc, err)
	}
	if err := VerifyMLDSA87Receipt(event, got, trusted); err != nil {
		t.Fatal(err)
	}
	if err := VerifyMLDSA87Receipt(legacy, got, trusted); !errors.Is(err, core.ErrProofLedgerAppendReceiptMismatch) {
		t.Fatalf("foreign event = %v, want mismatch", err)
	}
	got.Receipt = old.Receipt
	if err := got.Validate(); err == nil {
		t.Fatal("old receipt error = nil, want refusal")
	}
	raw, err := doc.Signature.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	raw[0] ^= 1
	doc.Signature, err = attest.ParseMLDSA87Signature(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyMLDSA87Receipt(event, doc, trusted); !errors.Is(err, core.ErrAttestVerification) {
		t.Fatalf("changed signature = %v, want verification refusal", err)
	}
}
