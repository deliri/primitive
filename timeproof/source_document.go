package timeproof

import (
	"bytes"
	json "encoding/json/v2"

	"github.com/deliri/primitive/v2026/core"
)

// TimestampSource carries the exact RFC 3161 request and signed response.
// Verify binds those bytes to the verifier's independently obtained digest.
type TimestampSource struct {
	core.JSONMemberOrder `members:"Request,Response"`
	Response             []byte  `json:"response"`
	Request              Request `json:"request"`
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
	return json.Marshal(wire(s), json.WithMarshalers(core.JSONMemberOrderMarshalers()))
}

func (s *TimestampSource) UnmarshalJSON(data []byte) error {
	if s == nil || len(data) == 0 {
		return errorsJSON()
	}
	type wire TimestampSource
	decoded, err := core.DecodeStrictJSONStructure[wire](data, core.ExtensibleJSONLimits())
	if err != nil {
		return errorsJSON(err)
	}
	candidate := TimestampSource(decoded)
	canonical, err := candidate.MarshalJSON()
	if err != nil || !bytes.Equal(data, canonical) {
		return errorsJSON(err)
	}
	*s = candidate
	return nil
}

var _ core.ValidatedJSONMarshaler = TimestampSource{}
