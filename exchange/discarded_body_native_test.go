package exchange_test

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
)

// A response whose status was refused has no destination. A real server must
// not be able to make the client download the rest of it.
func TestDiscardedResponseBodyLayerTriad(t *testing.T) {
	t.Parallel()
	const endlessBytes = 256 << 20 // far beyond the socket buffers of one loopback connection
	for _, tc := range []struct {
		name          string
		body          int
		roundTrip     bool
		wantComplete  bool
		wantConnected int32
	}{
		{name: "negative download leaves an endless refused body on the wire", body: endlessBytes, wantConnected: 2},
		{name: "negative round trip leaves an endless refused body on the wire", body: endlessBytes, roundTrip: true, wantConnected: 2},
		{name: "positive short refused body returns its connection", body: 512, wantComplete: true, wantConnected: 1},
		{name: "neutral empty refused body returns its connection", wantComplete: true, wantConnected: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var connected atomic.Int32
			written := make(chan bool, 2)
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(http.StatusConflict)
				window := make([]byte, 1<<20)
				for remaining := tc.body; remaining > 0; remaining -= len(window) {
					if _, err := writer.Write(window[:min(remaining, len(window))]); err != nil {
						written <- false
						return
					}
				}
				written <- true
			}))
			server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
				if state == http.StateNew {
					connected.Add(1)
				}
			}
			server.Start()
			defer server.Close()
			client := mustExchangeClient(t, server.Client())
			for range 2 {
				err := discardRefusedBody(t, client, server.URL, tc.roundTrip)
				if status, ok := errors.AsType[exchange.StatusError](err); !ok || status.Status() != mustHTTPStatus(t, http.StatusConflict) {
					t.Fatalf("refused status = %v, want conflict", err)
				}
				if gotComplete := <-written; gotComplete != tc.wantComplete {
					t.Fatalf("server wrote the complete %d-byte body = %t, want %t", tc.body, gotComplete, tc.wantComplete)
				}
			}
			if got := connected.Load(); got != tc.wantConnected {
				t.Fatalf("connections = %d, want %d", got, tc.wantConnected)
			}
		})
	}
}

func discardRefusedBody(t *testing.T, client exchange.Client, address string, roundTrip bool) error {
	t.Helper()
	target, policy := mustEndpoint(t, address), singleAttemptStreamPolicy(t)
	if roundTrip {
		_, err := exchange.RoundTripStream(exchange.StreamRoundTripCall{Context: t.Context(), Client: client, Policy: policy, Request: exchange.StreamRoundTripRequest{
			Target: target, Source: bytes.NewReader(nil), Destination: io.Discard,
			RequestContentLength: new(mustByteLength(t, 0)), RequestContentType: core.HTTPMediaTypeOctetStream(),
			Semantics: exchange.RequestSemantics{Method: exchange.MethodPost, Replay: exchange.ReplaySingleAttempt}, ExpectedStatus: core.HTTPStatusOK()}})
		return err
	}
	_, err := exchange.Download(exchange.DownloadCall{Context: t.Context(), Client: client, Policy: policy, Request: exchange.DownloadRequest{
		Target: target, Destination: io.Discard,
		Semantics: exchange.RequestSemantics{Method: exchange.MethodGet, Replay: exchange.ReplaySingleAttempt}, ExpectedStatus: core.HTTPStatusOK()}})
	return err
}
