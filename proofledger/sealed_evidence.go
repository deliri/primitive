package proofledger

import (
	"bytes"
	"errors"

	"github.com/deliri/primitive/v2026/controlwire"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/timeproof"
)

const ledgerTimestampDomain = "rfc3161-sha256:"

// SealedEvidence is a detached set of commitments to a local ledger and its
// sealed artifacts. The underlying files stay with their owner.
type SealedEvidence struct {
	Timestamp         timeproof.TimestampSource `json:"timestamp"`
	Ledger            LedgerIdentity            `json:"ledger"`
	ChainSHA256       core.SHA256Digest         `json:"chain_sha256"`
	ManifestSHA256    core.SHA256Digest         `json:"manifest_sha256"`
	IndexSHA256       core.SHA256Digest         `json:"index_sha256"`
	ReportSHA256      core.SHA256Digest         `json:"report_sha256"`
	AttestationSHA256 core.SHA256Digest         `json:"attestation_sha256"`
	Revision          controlwire.Revision      `json:"revision"`
}

type sealedEvidenceWire SealedEvidence

// TimestampDigest derives the RFC 3161 subject from the canonical chain hash.
func TimestampDigest(chain core.SHA256Digest) (core.SHA256Digest, error) {
	encoded, err := chain.Hex()
	if err != nil {
		return core.SHA256Digest{}, contractError(err)
	}
	return core.SHA256Of([]byte(ledgerTimestampDomain + encoded)), nil
}

func (e SealedEvidence) Validate() error {
	if err := errors.Join(
		e.Revision.Validate(), e.Ledger.Validate(), e.ChainSHA256.Validate(),
		e.ManifestSHA256.Validate(), e.IndexSHA256.Validate(),
		e.ReportSHA256.Validate(), e.AttestationSHA256.Validate(), e.Timestamp.Validate(),
	); err != nil {
		return contractError(err)
	}
	return nil
}

// VerifyTimestamp authenticates the original timestamp response using the
// independently derived ledger subject. The other commitments describe
// artifacts which a holder can compare against their local copies.
func (e SealedEvidence) VerifyTimestamp() (timeproof.AuthoritativeTimestamp, error) {
	if err := e.Validate(); err != nil {
		return timeproof.AuthoritativeTimestamp{}, err
	}
	expected, err := TimestampDigest(e.ChainSHA256)
	if err != nil {
		return timeproof.AuthoritativeTimestamp{}, err
	}
	return timeproof.Verify(timeproof.VerifyRequest{
		Request: e.Timestamp.Request, Response: e.Timestamp.Response, ExpectedDigest: expected,
	})
}

func (e SealedEvidence) MarshalJSON() ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, jsonError(err)
	}
	return core.MarshalCanonicalJSONDocument(sealedEvidenceWire(e))
}

func (e *SealedEvidence) UnmarshalJSON(data []byte) error {
	if e == nil {
		return jsonError()
	}
	wire, err := core.DecodeStrictJSONStructure[sealedEvidenceWire](data, core.DefaultStrictJSONLimits())
	if err != nil {
		return jsonError(err)
	}
	candidate := SealedEvidence(wire)
	canonical, err := candidate.MarshalJSON()
	if err != nil || !bytes.Equal(canonical, data) {
		return jsonError(err)
	}
	*e = candidate
	return nil
}
