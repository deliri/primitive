package proofledger

import (
	"errors"
	"github.com/deliri/primitive/v2026/attest"
	"github.com/deliri/primitive/v2026/core"
)

// MLDSA87ReceiptDocument is a distinct wire contract. It cannot carry an
// older signed receipt, and the identifier alone never establishes trust.
type MLDSA87ReceiptDocument struct {
	Receipt   AppendReceipt           `json:"receipt"`
	Signature attest.MLDSA87Signature `json:"mldsa87_signature"`
}

func (MLDSA87ReceiptDocument) proofLedgerProtocolFact() {}

func (d MLDSA87ReceiptDocument) Validate() error {
	return errors.Join(d.Receipt.Validate(), d.Receipt.ProducerKeyID.Validate(), d.Signature.Validate())
}

func IssueMLDSA87Receipt[P CanonicalPayload](event Envelope[P], key attest.MLDSA87Key) (MLDSA87ReceiptDocument, error) {
	if err := event.Validate(); err != nil {
		return MLDSA87ReceiptDocument{}, err
	}
	public, err := key.PublicKey()
	if err != nil {
		return MLDSA87ReceiptDocument{}, contractError(err)
	}
	id, err := public.ID()
	if err != nil || event.ActorKeyID != id {
		return MLDSA87ReceiptDocument{}, errors.Join(core.ErrProofLedgerAppendReceiptMismatch, contractError(err))
	}
	receipt := AppendReceipt{Ledger: event.Ledger, Event: event.Event, Request: event.Request, Sequence: event.Sequence, PreviousHash: event.PreviousHash, Hash: event.Hash, RecordedAt: event.RecordedAt, ProducerKeyID: id}
	signature, err := attest.SignMLDSA87(receipt, key)
	if err != nil {
		return MLDSA87ReceiptDocument{}, contractError(err)
	}
	return MLDSA87ReceiptDocument{Receipt: receipt, Signature: signature}, nil
}

func VerifyMLDSA87Receipt[P CanonicalPayload](event Envelope[P], document MLDSA87ReceiptDocument, trusted attest.MLDSA87PublicKey) error {
	if err := document.Validate(); err != nil {
		return contractError(err)
	}
	if err := VerifyAppendReceipt(event, document.Receipt); err != nil {
		return err
	}
	id, err := trusted.ID()
	if err != nil || id != document.Receipt.ProducerKeyID {
		return errors.Join(core.ErrProofLedgerAppendReceiptMismatch, contractError(err))
	}
	if err := attest.VerifyMLDSA87(document.Receipt, document.Signature, trusted); err != nil {
		return errors.Join(core.ErrProofLedgerAppendReceiptMismatch, contractError(err))
	}
	return nil
}
