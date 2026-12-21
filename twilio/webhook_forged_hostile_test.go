package twilio

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/exchange"
	"github.com/deliri/primitive/v2027/temporal"
)

// scratchWatchingReader reports whether the receiver had already created
// scratch when it asked for the sender's bytes.
type scratchWatchingReader struct {
	source  io.Reader
	parent  string
	reads   int
	scratch bool
}

func (r *scratchWatchingReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	r.reads += n
	entries, dirErr := os.ReadDir(r.parent)
	r.scratch = r.scratch || dirErr != nil || len(entries) != 0
	return n, err
}

// Everything here arrives before the sender is authenticated.
func TestTwilioForgedDeliveryCostLayerTriad(t *testing.T) {
	t.Parallel()
	const endpoint = "https://hooks.example.test/sms?tenant=7"
	form := []byte("z=last&a=first&Body=hello+world")
	document := []byte(`{"message":"hello"}`)
	manyFields := func(count int) []byte {
		var body strings.Builder
		for index := range count {
			fmt.Fprintf(&body, "%x&", index)
		}
		return []byte(body.String())
	}
	signedJSON := func(body []byte) string {
		digest := sha256.Sum256(body)
		return endpoint + "&" + core.TwilioWebhookBodySHA256QueryName + "=" + hex.EncodeToString(digest[:])
	}
	forged := strings.Repeat("A", core.TwilioWebhookSignatureBytes-1) + "="
	for _, tc := range []struct {
		wantErr     error
		name        string
		target      string
		signature   string
		body        []byte
		maximum     uint64
		wantRead    int
		json        bool
		unbounded   bool
		wantScratch bool
	}{
		{name: "positive genuine form at the exact policy never uses scratch", target: endpoint, body: form, maximum: uint64(len(form)), wantRead: len(form)},
		{name: "positive genuine JSON uses scratch only after its signature", target: signedJSON(document), body: document, json: true, maximum: uint64(len(document)), wantRead: len(document), wantScratch: true},
		{name: "negative forged form never uses scratch", target: endpoint, signature: forged, body: form, maximum: 1 << 20, wantRead: len(form), wantErr: core.ErrTwilioVerification},
		{name: "negative forged JSON is refused unread", target: signedJSON(document), signature: forged, body: document, json: true, maximum: 1 << 20, wantErr: core.ErrTwilioVerification},
		{name: "negative genuine form one byte over the policy", target: endpoint, body: form, maximum: uint64(len(form) - 1), wantRead: len(form), wantErr: core.ErrExchangeBodyLimit},
		{name: "negative genuine JSON one byte over the policy", target: signedJSON(document), body: document, json: true, maximum: uint64(len(document) - 1), wantRead: len(document), wantScratch: true, wantErr: core.ErrExchangeBodyLimit},
		{name: "negative missing policy refuses a genuine form unread", target: endpoint, body: form, unbounded: true, wantErr: core.ErrTwilioContract},
		{name: "negative missing policy refuses genuine JSON unread", target: signedJSON(document), body: document, json: true, unbounded: true, wantErr: core.ErrTwilioContract},
		{name: "negative field flood is refused by Go's own count limit", target: endpoint, signature: forged, body: manyFields(10_001), maximum: 1 << 20, wantRead: len(manyFields(10_001)), wantErr: core.ErrTwilioBinding},
		{name: "negative swapped JSON body under a genuine URL signature", target: signedJSON([]byte(`{"message":"other"}`)), body: document, json: true, maximum: 1 << 20, wantRead: len(document), wantScratch: true, wantErr: core.ErrTwilioVerification},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			representation, media := WebhookRepresentationForm, core.HTTPMediaTypeFormURLEncoded()
			if tc.json {
				representation, media = WebhookRepresentationJSON, core.HTTPMediaTypeJSON()
			}
			signature := tc.signature
			if signature == "" {
				signature = nativeTwilioSignature(t, tc.target, tc.body, representation)
			}
			receiver, _ := nativeTwilioReceiver(t, endpoint, representation)
			directory := t.TempDir()
			source := &scratchWatchingReader{source: bytes.NewReader(tc.body), parent: directory}
			request := httptest.NewRequest(http.MethodPost, tc.target, source)
			request.Header.Set("Content-Type", media.String())
			request.Header.Set(core.TwilioWebhookSignatureHeaderName, signature)
			call, err := exchange.NewSocketServerCall(httptest.NewRecorder(), request)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.unbounded {
				maximum, err := core.NewByteCount(tc.maximum)
				if err != nil {
					t.Fatal(err)
				}
				if call, err = call.WithBodyMaximum(maximum); err != nil {
					t.Fatal(err)
				}
			}
			parent, err := core.ParseAbsolutePath(directory)
			if err != nil {
				t.Fatal(err)
			}
			var destination bytes.Buffer
			_, gotErr := receiver.Receive(WebhookReceiveRequest{ScratchParent: parent, Call: call, Destination: &destination, ObservedAt: temporal.InstantFromNanoseconds(1)})
			if !errors.Is(gotErr, tc.wantErr) {
				t.Fatalf("Receive() error = %v, want %v", gotErr, tc.wantErr)
			}
			want := tc.body
			if tc.wantErr != nil {
				want = nil
			}
			if !bytes.Equal(destination.Bytes(), want) || source.reads != tc.wantRead || source.scratch != tc.wantScratch {
				t.Fatalf("released %q after %d bytes with scratch %t, want %q after %d with %t", destination.Bytes(), source.reads, source.scratch, want, tc.wantRead, tc.wantScratch)
			}
			assertNativeTwilioScratchEmpty(t, directory)
		})
	}
}

// Twilio adds the digest name once. Each query here would otherwise bind.
func TestTwilioQueryBindingRefusesAmbiguousDigestLayerTriad(t *testing.T) {
	t.Parallel()
	digest := strings.Repeat("a", 64)
	name := core.TwilioWebhookBodySHA256QueryName
	for _, tc := range []struct {
		name       string
		configured string
		observed   string
		wantBound  bool
	}{
		{name: "positive digest beside the configured fields", configured: "a=1&b=2", observed: "b=2&" + name + "=" + digest + "&a=1", wantBound: true},
		{name: "neutral empty configured query", observed: name + "=" + digest, wantBound: true},
		{name: "negative absent digest", configured: "a=1", observed: "a=1"},
		{name: "negative repeated equal digest", configured: "a=1", observed: "a=1&" + name + "=" + digest + "&" + name + "=" + digest},
		{name: "negative second digest differs", observed: name + "=" + digest + "&" + name + "=" + strings.Repeat("b", 64)},
		{name: "negative percent-encoded second name", observed: name + "=" + digest + "&%62odySHA256=" + strings.Repeat("b", 64)},
		{name: "negative uppercase digest spelling", observed: name + "=" + strings.Repeat("A", 64)},
		{name: "negative digest one character short", observed: name + "=" + digest[1:]},
		{name: "negative digest one character long", observed: name + "=" + digest + "a"},
		{name: "negative empty digest", observed: name + "="},
		{name: "negative foreign field", configured: "a=1", observed: "a=1&c=3&" + name + "=" + digest},
		{name: "negative missing configured field", configured: "a=1&b=2", observed: "a=1&" + name + "=" + digest},
		{name: "negative repeated values swapped", configured: "a=1&a=2", observed: "a=2&a=1&" + name + "=" + digest},
		{name: "negative malformed escape", observed: "x=%zz&" + name + "=" + digest},
		{name: "negative configured query already carries the digest name", configured: name + "=" + digest, observed: name + "=" + digest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := bindSignedWebhookQuery(tc.configured, tc.observed)
			if tc.wantBound {
				if text, hexErr := got.Hex(); err != nil || hexErr != nil || text != digest {
					t.Fatalf("binding = (%q, %v), want %q", text, errors.Join(err, hexErr), digest)
				}
				return
			}
			if !errors.Is(err, core.ErrTwilioBinding) || got != (core.SHA256Digest{}) {
				t.Fatalf("binding = (%v, %v), want binding refusal", got, err)
			}
		})
	}
}

// BenchmarkForgedTwilioForm is what an unauthenticated sender can spend.
func BenchmarkForgedTwilioForm(b *testing.B) {
	const endpoint = "https://hooks.example.test/sms"
	var form strings.Builder
	for index := range 9_000 {
		fmt.Fprintf(&form, "%x&", uint32(index)*2_654_435_761)
	}
	body := []byte(form.String())
	receiver, _ := nativeTwilioReceiver(b, endpoint, WebhookRepresentationForm)
	directory := b.TempDir()
	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	for b.Loop() {
		if _, err := nativeTwilioReceive(b, receiver, endpoint, strings.Repeat("A", core.TwilioWebhookSignatureBytes-1)+"=", directory, bytes.NewReader(body), io.Discard, WebhookRepresentationForm); !errors.Is(err, core.ErrTwilioVerification) {
			b.Fatalf("forged form = %v, want verification refusal", err)
		}
	}
}
