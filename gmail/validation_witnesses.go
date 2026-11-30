package gmail

import "github.com/deliri/primitive/v2026/core"

// Every production JSON marshaler is a compiler-visible validated marshaler.
// Credential-bearing values refuse serialization; the witness binds that
// refusal to the same Validate contract as every other marshaler.
var (
	_ core.ValidatedJSONMarshaler = RefreshToken{}
	_ core.ValidatedJSONMarshaler = Access{}
	_ core.ValidatedJSONMarshaler = SendAccess{}
	_ core.ValidatedJSONMarshaler = PreparedMessage{}
)
