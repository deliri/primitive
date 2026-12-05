package timeproof

import (
	"bytes"
	json "encoding/json/v2"
	"errors"

	"github.com/deliri/primitive/v2026/core"
)

// TimestampSource carries the exact RFC 3161 request and signed response.
// Verify binds those bytes to the verifier's independently obtained digest.
type TimestampSource struct {
	Request  Request `json:"request"`
	Response []byte  `json:"response"`
}

func (s TimestampSource) Validate() error {
	if len(s.Response) == 0 {
		return contractError(nil)
	}
	return s.Request.Validate()
}

func (s TimestampSource) MarshalJSON() ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	type wire TimestampSource
	return json.Marshal(wire(s))
}

func (s *TimestampSource) UnmarshalJSON(data []byte) error {
	if s == nil || len(data) == 0 {
		return core.ErrTimeProofContract
	}
	type wire TimestampSource
	decoded, err := core.DecodeStrictJSONStructure[wire](data, core.ExtensibleJSONLimits())
	if err != nil {
		return errors.Join(core.ErrJSONContract, err)
	}
	candidate := TimestampSource(decoded)
	canonical, err := candidate.MarshalJSON()
	if err != nil || !bytes.Equal(data, canonical) {
		return errors.Join(core.ErrJSONContract, err)
	}
	*s = candidate
	return nil
}

var _ core.ValidatedJSONMarshaler = TimestampSource{}
