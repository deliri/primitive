package googleidentity

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
	"github.com/deliri/primitive/v2026/temporal"
)

type searchAccessReplyFixture struct {
	Token      string `json:"accessToken"`
	ExpireTime string `json:"expireTime"`
}

func TestSearchIAMTokenReplyBoundaries(t *testing.T) {
	t.Parallel()
	start, err := temporal.ParseRFC3339("2026-11-28T12:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		raw       []byte
		wantNanos int64
	}{
		{name: "normal lifetime", raw: providerFixtureJSON(t, searchAccessReplyFixture{wireFixtureToken, "2026-11-28T12:05:00Z"}), wantNanos: 300_000_000_000},
		{name: "fractional expiry and an explicit offset", raw: providerFixtureJSON(t, searchAccessReplyFixture{wireFixtureToken, "2026-11-28T07:05:00.123456789-05:00"}), wantNanos: 300_123_456_789},
		{name: "one nanosecond left", raw: providerFixtureJSON(t, searchAccessReplyFixture{wireFixtureToken, "2026-11-28T12:00:00.000000001Z"}), wantNanos: 1},
		{name: "maximum representable remaining lifetime", raw: providerFixtureJSON(t, searchAccessReplyFixture{wireFixtureToken, "2026-11-28T13:00:00Z"}), wantNanos: 3600_000_000_000},
		{name: "remaining lifetime one nanosecond over", raw: providerFixtureJSON(t, searchAccessReplyFixture{wireFixtureToken, "2026-11-28T13:00:00.000000001Z"})},
		{name: "expiry exactly at observation", raw: providerFixtureJSON(t, searchAccessReplyFixture{wireFixtureToken, "2026-11-28T12:00:00Z"})},
		{name: "already expired", raw: providerFixtureJSON(t, searchAccessReplyFixture{wireFixtureToken, "2026-11-28T11:59:59.999999999Z"})},
		{name: "missing expiry", raw: []byte(`{"accessToken":"fixture"}`)},
		{name: "malformed expiry", raw: providerFixtureJSON(t, searchAccessReplyFixture{wireFixtureToken, "20-Nov-2026 12:05:00"})},
		{name: "injected header newline", raw: providerFixtureJSON(t, searchAccessReplyFixture{"bad\r\ntoken", "2026-11-28T12:05:00Z"})},
		{name: "duplicate expiry", raw: []byte(`{"expireTime":"2026-11-28T12:05:00Z","expireTime":"2026-11-28T12:05:01Z","accessToken":"fixture"}`)},
		{name: "unexpected scope or extra authority", raw: []byte(`{"expireTime":"2026-11-28T12:05:00Z","accessToken":"fixture","scope":"other"}`)},
		{name: "extent one byte over", raw: []byte(strings.Repeat(" ", delegationWireMaximum+1))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := decodeSearchIAMAccessReply(tc.raw, start)
			if tc.wantNanos == 0 {
				if got != (DelegatedAccessToken{}) || !errors.Is(err, core.ErrGoogleDelegationResponse) {
					t.Fatalf("decode refusal = %v/%v, want zero/response error", got, err)
				}
				return
			}
			defer checkBearerClose(t, got.Close)
			if err != nil || got.Validate() != nil || got.Lifetime().Nanoseconds() != tc.wantNanos {
				t.Fatalf("decoded lifetime = %d/%v, want %d/nil", got.Lifetime().Nanoseconds(), err, tc.wantNanos)
			}
		})
	}
}

func FuzzSearchIAMAccessTokenReply(f *testing.F) {
	start := temporal.InstantFromNanoseconds(wireFixtureTime)
	duration, err := temporal.DurationFromSeconds(300)
	if err != nil {
		f.Fatal(err)
	}
	end, err := start.Add(duration)
	if err != nil {
		f.Fatal(err)
	}
	text, err := end.RFC3339Nano()
	if err != nil {
		f.Fatal(err)
	}
	f.Add(providerFixtureJSON(f, searchAccessReplyFixture{wireFixtureToken, text}))
	f.Add([]byte(`{"accessToken":"fixture","expireTime":null}`))
	f.Add([]byte(`{"accessToken":"fixture","accessToken":"second","expireTime":"2026-11-28T12:00:00Z"}`))
	f.Add([]byte(strings.Repeat(" ", delegationWireMaximum+1)))
	f.Fuzz(func(t *testing.T, raw []byte) {
		token, err := decodeSearchIAMAccessReply(raw, start)
		if err != nil {
			if token != (DelegatedAccessToken{}) || !errors.Is(err, core.ErrGoogleDelegationResponse) {
				t.Fatalf("provider refusal = %v/%v, want zero/response error", token, err)
			}
			return
		}
		defer checkBearerClose(t, token.Close)
		var wire searchAccessReplyFixture
		if len(raw) > delegationWireMaximum || json.Unmarshal(raw, &wire, json.RejectUnknownMembers(true)) != nil ||
			(exchange.BearerAuthorization{Token: []byte(wire.Token)}).Validate() != nil || token.Validate() != nil {
			t.Fatal("accepted provider reply violates the bounded token contract")
		}
		expiry, parseErr := time.Parse(time.RFC3339Nano, wire.ExpireTime)
		endNanos, endErr := token.ExpiresAt().Nanoseconds()
		lifetime := expiry.UnixNano() - wireFixtureTime
		if errors.Join(parseErr, endErr) != nil || endNanos != expiry.UnixNano() ||
			lifetime <= 0 || lifetime > int64(time.Hour) || token.Lifetime().Nanoseconds() != lifetime {
			t.Fatalf("accepted expiry/lifetime = %d/%d, want %d/%d", endNanos, token.Lifetime().Nanoseconds(), expiry.UnixNano(), lifetime)
		}
		bearer, copyErr := token.CopyBearer()
		if copyErr != nil {
			t.Fatalf("CopyBearer() = %v, want nil", copyErr)
		}
		defer checkBearerClose(t, bearer.Close)
		got, readErr := bearer.CopyBytes()
		defer clear(got)
		if errors.Join(copyErr, readErr) != nil || !bytes.Equal(got, []byte(wire.Token)) {
			t.Fatalf("provider credential equality = %t, want true", bytes.Equal(got, []byte(wire.Token)))
		}
	})
}
