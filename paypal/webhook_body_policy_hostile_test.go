package paypal

import (
	"bytes"
	"errors"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
	"github.com/deliri/primitive/v2026/temporal"
)

// PayPal authenticates a delivery by posting the whole body back, so a forged
// one costs memory and a provider call unless the caller's policy stops it.
func TestPayPalWebhookBodyPolicyLayerTriad(t *testing.T) {
	t.Parallel()
	body := []byte(`{"id":"WH-123","event_type":"PAYMENT.CAPTURE.COMPLETED"}`)
	extent := uint64(len(body))
	for _, tc := range []struct {
		wantErr   error
		name      string
		maximum   uint64
		declared  int64
		wantCalls uint64
		wantRead  int
	}{
		{name: "positive event at the exact policy", maximum: extent, declared: int64(extent), wantRead: len(body), wantCalls: 1},
		{name: "negative declaration over the policy is refused unread and unposted", maximum: extent - 1, declared: int64(extent), wantErr: core.ErrExchangeBodyLimit},
		{name: "negative undeclared body over the policy is never posted", maximum: extent - 1, declared: -1, wantRead: len(body), wantErr: core.ErrExchangeBodyLimit},
		{name: "negative understated declaration is never posted", maximum: extent - 1, declared: 1, wantRead: len(body), wantErr: core.ErrExchangeBodyLimit},
		{name: "negative missing policy is refused unread and unposted", declared: int64(extent), wantErr: core.ErrExchangeContract},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls uint64
			receiver, client, token := payPalWebhookTestReceiver(t, &calls, payPalWebhookVerificationSuccessText)
			defer func() { _ = errors.Join(receiver.Close(), client.Close(), token.Close()) }()
			source := bytes.NewReader(body)
			request := payPalIncomingWebhookRequest(t, nil, true)
			request.Body, request.ContentLength = io.NopCloser(source), tc.declared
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
			observed, err := temporal.ParseRFC3339("2026-09-02T12:00:00Z")
			if err != nil {
				t.Fatal(err)
			}
			tolerance, err := temporal.DurationFromMinutes(5)
			if err != nil {
				t.Fatal(err)
			}
			var destination bytes.Buffer
			_, gotErr := receiver.Receive(PayPalWebhookReceiveRequest{Call: call, Destination: &destination, ObservedAt: observed, Tolerance: tolerance, Policy: payPalOAuthTestPolicy(t)})
			if !errors.Is(gotErr, tc.wantErr) {
				t.Fatalf("Receive() error = %v, want %v", gotErr, tc.wantErr)
			}
			want := body
			if tc.wantErr != nil {
				want = nil
			}
			if gotRead := len(body) - source.Len(); calls != tc.wantCalls || !bytes.Equal(destination.Bytes(), want) || gotRead != tc.wantRead {
				t.Fatalf("released %q after %d bytes and %d provider calls, want %q after %d and %d", destination.Bytes(), gotRead, calls, want, tc.wantRead, tc.wantCalls)
			}
		})
	}
}
