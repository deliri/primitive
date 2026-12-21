package stripe

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/exchange"
	"github.com/deliri/primitive/v2027/temporal"
	stripesdk "github.com/stripe/stripe-go/v86"
)

// The sender is unknown until the last body byte has been hashed, so the
// caller's policy alone bounds what a forged delivery can put on disk.
func TestStripeWebhookBodyPolicyLayerTriad(t *testing.T) {
	t.Parallel()
	body := []byte(`{"id":"evt_1"}`)
	extent := uint64(len(body))
	for _, tc := range []struct {
		wantErr  error
		name     string
		maximum  uint64
		declared int64
		wantRead int
		forged   bool
	}{
		{name: "positive genuine event at the exact policy", maximum: extent, declared: int64(extent), wantRead: len(body)},
		{name: "positive genuine undeclared event at the exact policy", maximum: extent, declared: -1, wantRead: len(body)},
		{name: "negative genuine event declared over the policy is refused unread", maximum: extent - 1, declared: int64(extent), wantErr: core.ErrExchangeBodyLimit},
		{name: "negative genuine undeclared event over the policy", maximum: extent - 1, declared: -1, wantRead: len(body), wantErr: core.ErrExchangeBodyLimit},
		{name: "negative forged event over the policy stops at the policy", maximum: 1, declared: -1, wantRead: 2, forged: true, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative forged event inside the policy", maximum: extent, declared: -1, wantRead: len(body), forged: true, wantErr: core.ErrStripeVerification},
		{name: "negative missing policy refuses a genuine event unread", declared: int64(extent), wantErr: core.ErrStripeContract},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			receiver, secret := stripeWebhookTestReceiver(t)
			defer func() {
				if err := errors.Join(receiver.Close(), secret.Close()); err != nil {
					t.Error(err)
				}
			}()
			signed := stripesdk.GenerateTestSignedPayload(&stripesdk.UnsignedPayload{Payload: body, Secret: "whsec_test_123", Timestamp: time.Unix(1_800_000_000, 0)})
			header := signed.Header
			if tc.forged {
				header = header[:strings.LastIndex(header, "=")+1] + strings.Repeat("0", 64)
			}
			source := bytes.NewReader(body)
			request := httptest.NewRequest(http.MethodPost, "https://example.test/stripe", nil)
			request.Body, request.ContentLength = io.NopCloser(source), tc.declared
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set(core.StripeWebhookSignatureHeaderName, header)
			call, err := exchange.NewSocketServerCall(httptest.NewRecorder(), request)
			if err != nil {
				t.Fatal(err)
			}
			if tc.maximum != 0 {
				maximum, err := core.NewByteCount(tc.maximum)
				if err != nil {
					t.Fatal(err)
				}
				if call, err = call.WithBodyMaximum(maximum); err != nil {
					t.Fatal(err)
				}
			}
			tolerance, err := temporal.DurationFromSeconds(1)
			if err != nil {
				t.Fatal(err)
			}
			parent := stripeScratchParent(t, t.TempDir())
			var destination bytes.Buffer
			_, gotErr := receiver.Receive(WebhookReceiveRequest{ScratchParent: parent, Call: call, Destination: &destination, ObservedAt: temporal.InstantFromNanoseconds(1_800_000_000 * int64(temporal.NanosecondsPerSecond)), Tolerance: tolerance})
			if !errors.Is(gotErr, tc.wantErr) {
				t.Fatalf("Receive() error = %v, want %v", gotErr, tc.wantErr)
			}
			want := body
			if tc.wantErr != nil {
				want = nil
			}
			if gotRead := len(body) - source.Len(); !bytes.Equal(destination.Bytes(), want) || gotRead != tc.wantRead {
				t.Fatalf("released %q after %d bytes, want %q after %d", destination.Bytes(), gotRead, want, tc.wantRead)
			}
			if entries, err := os.ReadDir(parent.String()); err != nil || len(entries) != 0 {
				t.Fatalf("scratch entries = %d, error = %v, want empty", len(entries), err)
			}
		})
	}
}
