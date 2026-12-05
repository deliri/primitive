package proofledger

import (
	"bytes"
	"errors"

	"github.com/deliri/primitive/v2026/chit"
	"github.com/deliri/primitive/v2026/controlwire"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

// ClosureEvidenceMaximumBytes bounds one canonical custody record.
const ClosureEvidenceMaximumBytes = 1024

// ClosureEvidenceMediaType identifies a source-free closure in custody.
const ClosureEvidenceMediaType = "application/vnd.offgridsoftware.bug-closure+json"

// ClosureEvidencePartitionDomain identifies the Bug closure custody catalog.
const ClosureEvidencePartitionDomain = "bug/custody-closure/v1"

// ClosureEvidence commits to a private before-and-after proof. Repository
// identifies the proof's random namespace. The records, signatures and
// independently verifiable source material stay in the owner's private proof.
type ClosureEvidence struct {
	FailedAt      temporal.Instant     `json:"failed_at"`
	CorrectedAt   temporal.Instant     `json:"corrected_at"`
	Repository    core.SHA256Digest    `json:"repository"`
	FailedSHA256  core.SHA256Digest    `json:"failed_operation_sha256"`
	FixedSHA256   core.SHA256Digest    `json:"corrected_operation_sha256"`
	ClosureSHA256 core.SHA256Digest    `json:"closure_sha256"`
	Revision      controlwire.Revision `json:"revision"`
}

type closureEvidenceWire ClosureEvidence

func (e ClosureEvidence) Validate() error {
	if err := errors.Join(
		e.FailedAt.Validate(), e.CorrectedAt.Validate(), e.Repository.Validate(),
		e.FailedSHA256.Validate(), e.FixedSHA256.Validate(), e.ClosureSHA256.Validate(),
		e.Revision.Validate(),
	); err != nil {
		return contractError(err)
	}
	before, err := e.FailedAt.Compare(e.CorrectedAt)
	if err != nil || before != core.ComparisonLess || e.FailedSHA256 == e.FixedSHA256 {
		return contractError(err)
	}
	return nil
}

// EntryName binds the catalog's logical filename to the complete private proof.
func (e ClosureEvidence) EntryName() (chit.EntryName, error) {
	if err := e.Validate(); err != nil {
		return chit.EntryName{}, err
	}
	digest, err := e.ClosureSHA256.Hex()
	if err != nil {
		return chit.EntryName{}, contractError(err)
	}
	return chit.ParseEntryName("closure-" + digest + ".json")
}

func (e ClosureEvidence) MarshalJSON() ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, jsonError(err)
	}
	data, err := core.MarshalCanonicalJSONDocument(closureEvidenceWire(e))
	if err != nil || len(data) > ClosureEvidenceMaximumBytes {
		return nil, jsonError(err)
	}
	return data, nil
}

func (e *ClosureEvidence) UnmarshalJSON(data []byte) error {
	if e == nil || len(data) == 0 || len(data) > ClosureEvidenceMaximumBytes {
		return jsonError()
	}
	limits := core.DefaultStrictJSONLimits()
	limits.DocumentMaximumBytes, _ = core.NewByteCount(ClosureEvidenceMaximumBytes)
	wire, err := core.DecodeStrictJSONStructure[closureEvidenceWire](data, limits)
	if err != nil {
		return jsonError(err)
	}
	candidate := ClosureEvidence(wire)
	canonical, err := candidate.MarshalJSON()
	if err != nil || !bytes.Equal(canonical, data) {
		return jsonError(err)
	}
	*e = candidate
	return nil
}
