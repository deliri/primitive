package exchange

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/deliri/primitive/v2027/core"
)

func TestWholeBodySourceLayerTriad(t *testing.T) {
	t.Parallel()
	var typedNil *bytes.Reader
	for _, tc := range []struct {
		source  io.Reader
		wantErr error
		name    string
		want    string
		wantNil bool
	}{
		{name: "positive undeclared body is owned whole", source: bytes.NewBufferString("body"), want: "body"},
		{name: "neutral empty body is absent rather than an empty allocation", source: bytes.NewReader(nil), wantNil: true},
		{name: "negative missing source is refused", wantNil: true, wantErr: core.ErrExchangeContract},
		{name: "negative typed nil source is refused before a read", source: typedNil, wantNil: true, wantErr: core.ErrExchangeContract},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, gotErr := readWholeBody(wholeBodyRead{context: t.Context(), source: tc.source})
			if !errors.Is(gotErr, tc.wantErr) || string(got) != tc.want || (got == nil) != tc.wantNil {
				t.Fatalf("readWholeBody() = (%q, nil=%t, %v), want (%q, nil=%t, %v)", got, got == nil, gotErr, tc.want, tc.wantNil, tc.wantErr)
			}
		})
	}
}
