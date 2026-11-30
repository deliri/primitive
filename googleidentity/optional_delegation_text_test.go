package googleidentity

import (
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func TestOptionalDelegationTextValidatesBeforeMarshal(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text optionalDelegationText
		ok   bool
	}{
		{text: optionalDelegationText{}, ok: true},
		{text: optionalDelegationText{value: "owner@deliri.com", present: true}, ok: true},
		{text: optionalDelegationText{present: true}},
		{text: optionalDelegationText{value: "stray"}},
		{text: optionalDelegationText{value: "bad\xff", present: true}},
	} {
		err := tc.text.Validate()
		encoded, marshalErr := tc.text.MarshalJSON()
		if (err == nil) != tc.ok || (marshalErr == nil) != tc.ok || !tc.ok && (!errors.Is(err, core.ErrGoogleIdentityContract) || encoded != nil) {
			t.Fatalf("%+v: Validate=%v Marshal=(%s,%v), want ok=%t", tc.text, err, encoded, marshalErr, tc.ok)
		}
	}
}
