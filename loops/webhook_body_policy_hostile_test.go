package loops

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/exchange"
)

// The sender is unknown until the last body byte has been hashed, so the
// caller's policy alone bounds what a forged delivery can put on disk.
func TestLoopsWebhookBodyPolicyLayerTriad(t *testing.T) {
	t.Parallel()
	body := []byte(officialWebhookBody)
	extent := uint64(len(body))
	for _, tc := range []struct {
		wantErr   error
		name      string
		signature string
		maximum   uint64
		declared  int64
		wantRead  int
	}{
		{name: "positive published vector at the exact policy", signature: officialWebhookSignature, maximum: extent, declared: int64(extent), wantRead: len(body)},
		{name: "positive published vector undeclared at the exact policy", signature: officialWebhookSignature, maximum: extent, declared: -1, wantRead: len(body)},
		{name: "negative published vector declared over the policy is refused unread", signature: officialWebhookSignature, maximum: extent - 1, declared: int64(extent), wantErr: core.ErrExchangeBodyLimit},
		{name: "negative published vector undeclared over the policy", signature: officialWebhookSignature, maximum: extent - 1, declared: -1, wantRead: len(body), wantErr: core.ErrExchangeBodyLimit},
		{name: "negative forged delivery stops at the policy", signature: "v1,AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", maximum: 1, declared: -1, wantRead: 2, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative missing policy refuses the published vector unread", signature: officialWebhookSignature, declared: int64(extent), wantErr: core.ErrLoopsContract},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source := bytes.NewReader(body)
			request := httptest.NewRequest(http.MethodPost, "https://example.test/loops", nil)
			request.Body, request.ContentLength = io.NopCloser(source), tc.declared
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set(core.LoopsWebhookIDHeaderName, officialWebhookID)
			request.Header.Set(core.LoopsWebhookTimestampHeaderName, officialWebhookTimestamp)
			request.Header.Set(core.LoopsWebhookSignatureHeaderName, tc.signature)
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
			directory := t.TempDir()
			parent, err := core.ParseAbsolutePath(directory)
			if err != nil {
				t.Fatal(err)
			}
			var destination bytes.Buffer
			_, gotErr := loopsWebhookReceiver(t, officialWebhookSecret).Receive(WebhookReceiveRequest{ScratchParent: parent, Call: call, Destination: &destination, ObservedAt: loopsSeconds(t, 1_614_265_330)})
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
			requireLoopsScratchEmpty(t, directory)
		})
	}
}
