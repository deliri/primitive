package gmail

import (
	"encoding/base64"
	"testing"
)

// Counterexample: body projection of existing reads is unchanged by
// attachment listing. The same file passes on the unmodified base.
func TestGmailBodyProjectionGolden(t *testing.T) {
	t.Parallel()
	b64 := func(s string) base64URLWire { return base64URLWire(base64.RawURLEncoding.EncodeToString([]byte(s))) }
	html := mimePartWire{Type: "text/html", Body: mimeBodyWire{Data: b64("<p>Bid ✓</p>")}}
	text := mimePartWire{Type: "text/plain", Body: mimeBodyWire{Data: b64("Bid ✓\n")}}
	named := mimePartWire{Type: "text/plain", Filename: "addendum.txt", Body: mimeBodyWire{Data: b64("not the body")}}
	for _, tc := range []struct {
		name string
		part mimePartWire
		kind BodyKind
		text PlainText
		html HTMLText
	}{
		{name: "existing fixture", part: fixtureMessageWire().Payload, kind: BodyPlainText, text: "Hello ✓\n", html: "<p>Hello</p>"},
		{name: "plain only", part: text, kind: BodyPlainText, text: "Bid ✓\n"},
		{name: "HTML only", part: html, kind: BodyHTML, html: "<p>Bid ✓</p>"},
		{name: "named text part first", part: mimePartWire{Type: "multipart/mixed", Parts: []mimePartWire{named, {Type: "multipart/alternative", Parts: []mimePartWire{text, html}}}}, kind: BodyPlainText, text: "Bid ✓\n", html: "<p>Bid ✓</p>"},
		{name: "only a named part", part: named, kind: BodyUnavailable},
	} {
		got, err := messageWire{ID: fixtureMessage, Thread: fixtureThread, Payload: tc.part}.project(MessageReadRequest{Thread: fixtureThread, Message: fixtureMessage})
		if err != nil || got.Kind != tc.kind || got.Text != tc.text || got.HTML != tc.html {
			t.Fatalf("%s: body = (%v, %q, %q, %v), want (%v, %q, %q)", tc.name, got.Kind, got.Text, got.HTML, err, tc.kind, tc.text, tc.html)
		}
	}
}
