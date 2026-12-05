package proofledger

import (
	"bytes"
	"errors"

	"github.com/deliri/primitive/v2026/chit"
	"github.com/deliri/primitive/v2026/controlplane"
	"github.com/deliri/primitive/v2026/controlwire"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

const (
	FuzzEffortEvidenceMaximumBytes                              = 1024
	FuzzEffortEvidencePartitionDomain                           = "peachfuzz/custody-effort/v1"
	FuzzEffortEvidenceEntrySuffix                               = ".work-statement.input"
	FuzzEffortExecutionsUnknown                                 = -1
	FuzzEffortMaximumOutcomeClass     controlplane.OutcomeClass = 8
)

// FuzzEffortEvidence describes measured work and commits to the privately
// retained signed run statement. The underlying target, revision, inputs and
// run record remain with the producer.
type FuzzEffortEvidence struct {
	RunSHA256          core.SHA256Digest         `json:"run_sha256"`
	StatementSHA256    core.SHA256Digest         `json:"statement_sha256"`
	Start              temporal.Instant          `json:"start"`
	End                temporal.Instant          `json:"end"`
	CPU                temporal.Duration         `json:"cpu"`
	Executions         int64                     `json:"executions"`
	CandidateSightings uint32                    `json:"candidate_sightings"`
	UniqueCandidates   uint32                    `json:"unique_candidates"`
	Outcome            controlplane.OutcomeClass `json:"outcome"`
	Revision           controlwire.Revision      `json:"revision"`
}

type fuzzEffortEvidenceWire FuzzEffortEvidence

func (e FuzzEffortEvidence) Validate() error {
	if err := errors.Join(e.RunSHA256.Validate(), e.StatementSHA256.Validate(), e.CPU.Validate(), e.Outcome.Validate(), e.Revision.Validate()); err != nil {
		return contractError(err)
	}
	if _, err := temporal.IntervalFromBounds(temporal.IntervalBounds{Start: e.Start, End: e.End}); err != nil {
		return contractError(err)
	}
	if e.Executions < FuzzEffortExecutionsUnknown || e.UniqueCandidates > e.CandidateSightings || e.Outcome > FuzzEffortMaximumOutcomeClass {
		return contractError()
	}
	return nil
}

// FuzzEffortEntryName binds the one catalog member to its canonical bytes.
func FuzzEffortEntryName(digest core.SHA256Digest) (chit.EntryName, error) {
	hex, err := digest.Hex()
	if err != nil {
		return chit.EntryName{}, contractError(err)
	}
	return chit.ParseEntryName(hex + FuzzEffortEvidenceEntrySuffix)
}

func (e FuzzEffortEvidence) MarshalJSON() ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, jsonError(err)
	}
	data, err := core.MarshalCanonicalJSONDocument(fuzzEffortEvidenceWire(e))
	if err != nil || len(data) > FuzzEffortEvidenceMaximumBytes {
		return nil, jsonError(err)
	}
	return data, nil
}

func (e *FuzzEffortEvidence) UnmarshalJSON(data []byte) error {
	if e == nil || len(data) == 0 || len(data) > FuzzEffortEvidenceMaximumBytes {
		return jsonError()
	}
	limits := core.DefaultStrictJSONLimits()
	limits.DocumentMaximumBytes, _ = core.NewByteCount(FuzzEffortEvidenceMaximumBytes)
	wire, err := core.DecodeStrictJSONStructure[fuzzEffortEvidenceWire](data, limits)
	if err != nil {
		return jsonError(err)
	}
	candidate := FuzzEffortEvidence(wire)
	canonical, err := candidate.MarshalJSON()
	if err != nil || !bytes.Equal(canonical, data) {
		return jsonError(err)
	}
	*e = candidate
	return nil
}
