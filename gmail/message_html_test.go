package gmail

import (
	"encoding/base64"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func TestGmailMessageHTMLThroughServer(t *testing.T) {
	t.Parallel()
	const markup = `<p>Hello ✓</p><script>fixture()</script>`
	const plain = "Hello ✓"
	part := func(kind mimeTypeWire, contentType headerValueWire, body string) mimePartWire {
		p := mimePartWire{Type: kind, Body: mimeBodyWire{Data: base64URLWire(base64.RawURLEncoding.EncodeToString([]byte(body)))}}
		if contentType != "" {
			p.Headers = []headerWire{{Name: "Content-Type", Value: contentType}}
		}
		return p
	}
	html := part("text/html", "text/html; charset=UTF-8", markup)
	text := part("text/plain", "text/plain; charset=utf-8", plain)
	both := mimePartWire{Type: "multipart/related", Headers: []headerWire{{Name: "content-type", Value: "multipart/related; boundary=outer"}}, Parts: []mimePartWire{
		{Type: "multipart/alternative", Headers: []headerWire{{Name: "Content-Type", Value: "multipart/alternative; boundary=inner"}}, Parts: []mimePartWire{html, text}},
	}}
	attachment := html
	attachment.Filename = "attachment.html"
	for _, tc := range []struct {
		name    string
		part    mimePartWire
		kind    BodyKind
		text    PlainText
		html    HTMLText
		files   []Attachment
		wantErr error
	}{
		{name: "HTML only verbatim", part: html, kind: BodyHTML, html: markup},
		{name: "plain text only", part: text, kind: BodyPlainText, text: plain},
		{name: "nested alternatives retain both", part: both, kind: BodyPlainText, text: plain, html: markup},
		{name: "legacy reply without headers", part: part("text/html", "", markup), kind: BodyHTML, html: markup},
		{name: "named attachment listed, never read as body", part: attachment, kind: BodyUnavailable, files: []Attachment{{Name: "attachment.html", Type: "text/html"}}},
		{name: "explicit wrong charset", part: part("text/html", "text/html; charset=iso-8859-1", "<p>ASCII</p>"), wantErr: core.ErrGmailResponse},
		{name: "invalid UTF-8", part: part("text/html", "", "<p>\xff</p>"), wantErr: core.ErrGmailResponse},
		{name: "missing declared multipart boundary", part: mimePartWire{Type: "multipart/alternative", Headers: []headerWire{{Name: "Content-Type", Value: "multipart/alternative"}}, Parts: []mimePartWire{html, text}}, wantErr: core.ErrGmailResponse},
		{name: "exact HTML byte limit", part: part("text/html", "", strings.Repeat("x", MessageTextMaximumBytes)), kind: BodyHTML, html: HTMLText(strings.Repeat("x", MessageTextMaximumBytes))},
		{name: "oversized part", part: part("text/html", "", strings.Repeat("x", MessageTextMaximumBytes+1)), wantErr: core.ErrExchangeBodyLimit},
		{name: "malformed inline data", part: mimePartWire{Type: "text/html", Body: mimeBodyWire{Data: "****"}}, wantErr: core.ErrGmailResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wire := encodeFixture(t, messageWire{ID: fixtureMessage, Thread: fixtureThread, Payload: tc.part})
			server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				if r.Method != http.MethodGet || r.URL.Path != "/gmail/v1/users/me/messages/"+string(fixtureMessage) ||
					query.Get("format") != "full" || !strings.Contains(query.Get("fields"), "headers(name,value)") ||
					!strings.Contains(query.Get("fields"), "body(data,attachmentId,size)") {
					t.Errorf("unexpected full-message request: %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				nativeFixtureWrite(t, w, http.StatusOK, wire)
			})
			got, err := server.ReadMessage().Execute(t.Context(), MessageReadRequest{Access: fixtureAccess(t), Policy: fixtureRefresh(t).Policy, Thread: fixtureThread, Message: fixtureMessage})
			if tc.wantErr != nil {
				if !reflect.DeepEqual(got, Message{}) || !errors.Is(err, tc.wantErr) {
					t.Fatalf("refusal = (%+v,%v), want zero message and %v", got, err, tc.wantErr)
				}
				return
			}
			want := Message{ID: fixtureMessage, Thread: fixtureThread, Kind: tc.kind, Text: tc.text, HTML: tc.html, Attachments: tc.files}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("message kind=%v, plain bytes=%d, HTML bytes=%d, error=%v", got.Kind, len(got.Text), len(got.HTML), err)
			}
		})
	}
}
