package gmail

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/deliri/primitive/v2026/core"
)

const fixtureAttachment AttachmentID = "ANGjdJ8_attachment-0123456789"

func readMessageFixture(t *testing.T, payload mimePartWire) (Message, error) {
	t.Helper()
	wire := encodeFixture(t, messageWire{ID: fixtureMessage, Thread: fixtureThread, Payload: payload})
	server := fixtureServer(t, func(w http.ResponseWriter, _ *http.Request) { nativeFixtureWrite(t, w, http.StatusOK, wire) })
	return server.ReadMessage().Execute(t.Context(), MessageReadRequest{Access: fixtureAccess(t), Policy: fixturePolicy(t), Thread: fixtureThread, Message: fixtureMessage})
}

func header(name, value string) headerWire {
	return headerWire{Name: headerNameWire(name), Value: headerValueWire(value)}
}

func filePart(kind, name string, id AttachmentID, size int64, headers ...headerWire) mimePartWire {
	return mimePartWire{Type: mimeTypeWire(kind), Filename: fileNameWire(name), Headers: headers, Body: mimeBodyWire{AttachmentID: id, Size: size}}
}

func TestGmailAttachmentMetadataFromNestedParts(t *testing.T) {
	t.Parallel()
	text := mimePartWire{Type: "text/plain", Body: mimeBodyWire{Data: base64URLWire(base64.RawURLEncoding.EncodeToString([]byte("Please see the addendum.")))}}
	html := mimePartWire{Type: "text/html", Body: mimeBodyWire{Data: base64URLWire(base64.RawURLEncoding.EncodeToString([]byte(`<p>See <img src="cid:logo"></p>`)))}}
	logo := filePart("image/png", "logo.png", "ANGlogo", 900, header("Content-ID", "<logo>"), header("Content-Disposition", "inline; filename=logo.png"))
	signedChart := filePart("image/png", "chart.png", "ANGchart", 1200, header("Content-ID", "<chart>"), header("Content-Disposition", "attachment; filename=chart.png"))
	payload := mimePartWire{Type: "multipart/mixed", Parts: []mimePartWire{
		{Type: "multipart/related", Parts: []mimePartWire{
			{Type: "multipart/alternative", Parts: []mimePartWire{text, html}},
			logo, signedChart,
		}},
		// Apple Mail sends real files as Content-Disposition inline.
		filePart("application/pdf", "Addendum 2.pdf", "ANGaddendum", 48213, header("Content-Disposition", "inline; filename=\"Addendum 2.pdf\"")),
		{Type: "multipart/mixed", Parts: []mimePartWire{
			filePart("APPLICATION/VND.OPENXMLFORMATS-OFFICEDOCUMENT.WORDPROCESSINGML.DOCUMENT", "Pricing form.docx", "ANGform", 20480),
			filePart("not a media type", "notes", "ANGnotes", 12),
		}},
	}}
	got, err := readMessageFixture(t, payload)
	want := []Attachment{
		{ID: "ANGchart", Name: "chart.png", Type: "image/png", DeclaredBytes: 1200},
		{ID: "ANGaddendum", Name: "Addendum 2.pdf", Type: "application/pdf", DeclaredBytes: 48213},
		{ID: "ANGform", Name: "Pricing form.docx", Type: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", DeclaredBytes: 20480},
		{ID: "ANGnotes", Name: "notes", Type: "application/octet-stream", DeclaredBytes: 12},
	}
	if err != nil || got.Text != "Please see the addendum." || got.Kind != BodyPlainText || !reflect.DeepEqual(got.Attachments, want) {
		t.Fatalf("ReadMessage = (%+v, %v), want body plus %+v without the cid: logo", got, err, want)
	}
}

func TestGmailAttachmentNamesAreBoundedDisplayText(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", 150) // 300 bytes
	payload := mimePartWire{Type: "multipart/mixed", Parts: []mimePartWire{
		filePart("application/pdf", "../../etc/passwd", "ANGa", 1),
		filePart("application/pdf", `C:\bids\a.pdf`, "ANGb", 1),
		filePart("application/pdf", "bid\x00\x1b[31m\u0085.pdf", "ANGc", 1),
		filePart("application/pdf", long, "ANGd", 1),
		// A name and no body: listed, nothing to fetch.
		filePart("application/pdf", "empty.pdf", "", 0),
	}}
	got, err := readMessageFixture(t, payload)
	if err != nil || len(got.Attachments) != 5 {
		t.Fatalf("ReadMessage = (%+v, %v), want five attachments", got, err)
	}
	names := []AttachmentName{"../../etc/passwd", `C:\bids\a.pdf`, "bid\uFFFD\uFFFD[31m\uFFFD.pdf", AttachmentName(strings.Repeat("é", 127)), "empty.pdf"}
	for i, want := range names {
		if got.Attachments[i].Name != want || got.Attachments[i].Name.Validate() != nil {
			t.Fatalf("name %d = %q, want %q", i, got.Attachments[i].Name, want)
		}
	}
	if long := got.Attachments[3].Name; len(long) != 254 || !utf8.ValidString(string(long)) {
		t.Fatalf("300-byte name cut to %d bytes, want 254 at a rune boundary", len(long))
	}
	if empty := got.Attachments[4]; empty.ID != "" || empty.DeclaredBytes != 0 {
		t.Fatalf("bodiless part = %+v, want no ID and zero size", empty)
	}
}

func TestGmailAttachmentMetadataRefusals(t *testing.T) {
	t.Parallel()
	plain := mimePartWire{Type: "text/plain", Body: mimeBodyWire{Data: base64URLWire(base64.RawURLEncoding.EncodeToString([]byte("Hi")))}}
	if got, err := readMessageFixture(t, plain); err != nil || got.Attachments != nil {
		t.Fatalf("no attachments = (%+v, %v), want nil list", got, err)
	}
	for name, part := range map[string]mimePartWire{
		"negative declared size":     filePart("application/pdf", "a.pdf", "ANGa", -1),
		"attachment ID with a slash": filePart("application/pdf", "a.pdf", "ANG/../x", 1),
		"oversized attachment ID":    filePart("application/pdf", "a.pdf", AttachmentID(strings.Repeat("a", attachmentIDMaximum+1)), 1),
	} {
		if got, err := readMessageFixture(t, mimePartWire{Type: "multipart/mixed", Parts: []mimePartWire{plain, part}}); !errors.Is(err, core.ErrGmailResponse) || !reflect.DeepEqual(got, Message{}) {
			t.Fatalf("%s = (%+v, %v), want response refusal", name, got, err)
		}
	}
}

type attachmentFixture struct {
	body   string
	status int
	chunks int
}

func readAttachmentFixture(t *testing.T, fixture attachmentFixture, limit uint64, destination *bytes.Buffer) (AttachmentReceipt, []*http.Request, error) {
	t.Helper()
	var requests []*http.Request
	server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r)
		status := fixture.status
		if status == 0 {
			status = http.StatusOK
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		// Deliver in pieces so framing and windows straddle writes.
		chunks := max(fixture.chunks, 1)
		size := len(fixture.body)/chunks + 1
		for start := 0; start < len(fixture.body); start += size {
			_, _ = w.Write([]byte(fixture.body[start:min(start+size, len(fixture.body))]))
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}
	})
	receipt, err := server.ReadAttachment().Execute(t.Context(), AttachmentReadRequest{Access: fixtureAccess(t), Policy: fixturePolicy(t), Message: fixtureMessage, Attachment: fixtureAttachment, Limit: limit, Destination: destination})
	return receipt, requests, err
}

func attachmentBody(data []byte) string {
	return "{\n  \"data\": \"" + base64.URLEncoding.EncodeToString(data) + "\"\n}\n"
}

func requireReceipt(t *testing.T, receipt AttachmentReceipt, want []byte) {
	t.Helper()
	sum, err := receipt.SHA256.Bytes()
	if err != nil || sum != sha256.Sum256(want) || receipt.Bytes.Uint64() != uint64(len(want)) {
		t.Fatalf("receipt = %d bytes %x (%v), want %d bytes %x", receipt.Bytes.Uint64(), sum, err, len(want), sha256.Sum256(want))
	}
}

func TestGmailReadAttachmentStreamsExactBytes(t *testing.T) {
	t.Parallel()
	known := []byte("%PDF-1.7 addendum\x00\xff\n")
	var out bytes.Buffer
	receipt, requests, err := readAttachmentFixture(t, attachmentFixture{body: attachmentBody(known), chunks: 7}, uint64(len(known)), &out)
	if err != nil || !bytes.Equal(out.Bytes(), known) || len(requests) != 1 {
		t.Fatalf("ReadAttachment = (%v) wrote %q after %d requests, want exact bytes once", err, out.Bytes(), len(requests))
	}
	requireReceipt(t, receipt, known)
	if r := requests[0]; r.Method != http.MethodGet || r.URL.Path != "/gmail/v1/users/me/messages/"+string(fixtureMessage)+"/attachments/"+string(fixtureAttachment) || r.URL.RawQuery != "fields=data" {
		t.Fatalf("request = %s %s?%s, want GET attachments.get with fields=data", r.Method, r.URL.Path, r.URL.RawQuery)
	}
	// Known SHA-256 of the three bytes "abc" (FIPS 180-2 example).
	out.Reset()
	receipt, _, err = readAttachmentFixture(t, attachmentFixture{body: `{"data":"YWJj"}`}, 3, &out)
	if hex, hexErr := receipt.SHA256.Hex(); err != nil || hexErr != nil || hex != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" || out.String() != "abc" {
		t.Fatalf("abc digest = %s (%v %v), want the FIPS 180-2 value", hex, err, hexErr)
	}
	large := bytes.Repeat([]byte("0123456789abcdef\x00\x01\xfe"), 60000) // 1,140,000 bytes, many windows
	out.Reset()
	receipt, _, err = readAttachmentFixture(t, attachmentFixture{body: attachmentBody(large), chunks: 333}, AttachmentMaximumBytes, &out)
	if err != nil || !bytes.Equal(out.Bytes(), large) {
		t.Fatalf("large ReadAttachment = %v, %d bytes, want %d exact", err, out.Len(), len(large))
	}
	requireReceipt(t, receipt, large)
	out.Reset()
	receipt, _, err = readAttachmentFixture(t, attachmentFixture{body: "{ }"}, 1, &out)
	if err != nil || out.Len() != 0 {
		t.Fatalf("empty attachment = %v, %d bytes, want zero bytes", err, out.Len())
	}
	requireReceipt(t, receipt, nil)
}

func TestGmailReadAttachmentBound(t *testing.T) {
	t.Parallel()
	data := bytes.Repeat([]byte{0xA5}, 10000)
	var out bytes.Buffer
	receipt, _, err := readAttachmentFixture(t, attachmentFixture{body: attachmentBody(data), chunks: 5}, uint64(len(data)), &out)
	if err != nil || out.Len() != len(data) {
		t.Fatalf("at the bound = %v, %d bytes, want all %d", err, out.Len(), len(data))
	}
	requireReceipt(t, receipt, data)
	out.Reset()
	receipt, _, err = readAttachmentFixture(t, attachmentFixture{body: attachmentBody(data), chunks: 5}, uint64(len(data)-1), &out)
	if !errors.Is(err, core.ErrExchangeBodyLimit) || !errors.Is(err, core.ErrGmailResponse) || receipt != (AttachmentReceipt{}) || out.Len() > len(data)-1 {
		t.Fatalf("one byte past the bound = (%v, %v), wrote %d, want body-limit refusal and at most %d bytes", receipt, err, out.Len(), len(data)-1)
	}
	// The overflow arrives as a single byte after a full window.
	over := bytes.Repeat([]byte{0x5A}, 3073)
	out.Reset()
	receipt, _, err = readAttachmentFixture(t, attachmentFixture{body: attachmentBody(over)}, 3072, &out)
	if !errors.Is(err, core.ErrExchangeBodyLimit) || receipt != (AttachmentReceipt{}) || out.Len() != 3072 {
		t.Fatalf("one-byte overflow = (%v, %v), wrote %d, want body-limit refusal after 3072", receipt, err, out.Len())
	}
	// A declared size is a claim: the metadata said 10, the provider sends more.
	out.Reset()
	receipt, _, err = readAttachmentFixture(t, attachmentFixture{body: attachmentBody(data[:20])}, 10, &out)
	if !errors.Is(err, core.ErrExchangeBodyLimit) || receipt != (AttachmentReceipt{}) {
		t.Fatalf("lying size under a 10-byte limit = (%v, %v), want body-limit refusal", receipt, err)
	}
	out.Reset()
	receipt, _, err = readAttachmentFixture(t, attachmentFixture{body: attachmentBody(data[:20])}, 1000, &out)
	if err != nil {
		t.Fatalf("lying size under a 1000-byte limit = %v, want the true 20 bytes", err)
	}
	requireReceipt(t, receipt, data[:20])
	for name, request := range map[string]AttachmentReadRequest{
		"zero limit":            {Limit: 0, Attachment: fixtureAttachment, Destination: &out},
		"limit past ceiling":    {Limit: AttachmentMaximumBytes + 1, Attachment: fixtureAttachment, Destination: &out},
		"no destination":        {Limit: 1, Attachment: fixtureAttachment},
		"attachment ID missing": {Limit: 1, Destination: &out},
	} {
		calls := 0
		server := fixtureServer(t, func(w http.ResponseWriter, _ *http.Request) { calls++; w.WriteHeader(http.StatusOK) })
		request.Access, request.Policy, request.Message = fixtureAccess(t), fixturePolicy(t), fixtureMessage
		if _, err := server.ReadAttachment().Execute(t.Context(), request); !errors.Is(err, core.ErrGmailContract) || calls != 0 {
			t.Fatalf("%s = %v after %d requests, want contract refusal before HTTP", name, err, calls)
		}
	}
}

func TestGmailReadAttachmentRefusesMalformedData(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"one padding for a two-character tail": `{"data":"QQ="}`,
		"three padding characters":             `{"data":"QQ==="}`,
		"padding after a whole quantum":        `{"data":"QUJD="}`,
		"data after padding":                   `{"data":"QQ==QQ=="}`,
		"padding inside the data":              `{"data":"QQ=Q"}`,
		"single-character tail":                `{"data":"QUJDR"}`,
		"nonzero trailing bits":                `{"data":"QR=="}`,
		"standard alphabet plus":               `{"data":"a+8="}`,
		"standard alphabet slash":              `{"data":"a/8="}`,
		"JSON escape inside data":              `{"data":"QU\u004aD"}`,
		"missing closing brace":                `{"data":"QUJD"`,
		"second member":                        `{"data":"QUJD","size":3}`,
		"other member first":                   `{"size":3,"data":"QUJD"}`,
		"not JSON":                             `QUJD`,
		"null data":                            `{"data":null}`,
		"oversized framing":                    "{" + strings.Repeat(" ", 100) + `"data":"QUJD"}`,
	} {
		var out bytes.Buffer
		receipt, _, err := readAttachmentFixture(t, attachmentFixture{body: body}, 100, &out)
		if !errors.Is(err, core.ErrGmailResponse) || receipt != (AttachmentReceipt{}) {
			t.Fatalf("%s: ReadAttachment = (%+v, %v), want response refusal", name, receipt, err)
		}
	}
	var out bytes.Buffer
	if _, _, err := readAttachmentFixture(t, attachmentFixture{body: `{"error":{"code":404}}`, status: http.StatusNotFound}, 100, &out); !errors.Is(err, core.ErrGmailResponse) || out.Len() != 0 {
		t.Fatalf("provider 404 = %v wrote %d, want response refusal and nothing written", err, out.Len())
	}
}

var errDiskFull = errors.New("disk full")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errDiskFull }

func TestGmailReadAttachmentDestinationFailureIsTheCallers(t *testing.T) {
	t.Parallel()
	server := fixtureServer(t, func(w http.ResponseWriter, _ *http.Request) {
		nativeFixtureWrite(t, w, http.StatusOK, []byte(`{"data":"YWJj"}`))
	})
	receipt, err := server.ReadAttachment().Execute(t.Context(), AttachmentReadRequest{Access: fixtureAccess(t), Policy: fixturePolicy(t), Message: fixtureMessage, Attachment: fixtureAttachment, Limit: 10, Destination: failingWriter{}})
	// ErrGmailResponse is a child of ErrGmailContract, so prove the cause is
	// the caller's writer and not a provider response.
	if !errors.Is(err, errDiskFull) || !errors.Is(err, core.ErrGmailContract) || errors.Is(err, core.ErrGmailResponse) || receipt != (AttachmentReceipt{}) {
		t.Fatalf("destination failure = (%+v, %v), want caller contract error", receipt, err)
	}
}

// Fuzz the new provider ingress: any admitted body decodes to exactly the
// bytes delivered, within the limit, and the receipt matches them.
func FuzzGmailAttachmentStream(f *testing.F) {
	f.Add([]byte(`{"data":"YWJj"}`), uint16(10), uint8(1))
	f.Add([]byte("{\n  \"data\": \"QQ==\"\n}\n"), uint16(1), uint8(3))
	f.Add([]byte(`{"data":"QR=="}`), uint16(10), uint8(2))
	f.Add([]byte(`{}`), uint16(1), uint8(1))
	f.Add([]byte(`{"data":"QUJD","size":3}`), uint16(10), uint8(1))
	f.Fuzz(func(t *testing.T, body []byte, limit uint16, pieces uint8) {
		if limit == 0 {
			return
		}
		var out bytes.Buffer
		stream := &attachmentStream{destination: &out, limit: uint64(limit)}
		size := len(body)/int(max(pieces, 1)) + 1
		var err error
		for start := 0; start < len(body) && err == nil; start += size {
			_, err = stream.Write(body[start:min(start+size, len(body))])
		}
		if err == nil {
			err = stream.finish()
		}
		if uint64(out.Len()) > uint64(limit) || stream.delivered != uint64(out.Len()) {
			t.Fatalf("delivered %d/%d bytes past limit %d", out.Len(), stream.delivered, limit)
		}
		if err != nil {
			if !errors.Is(err, core.ErrGmailResponse) {
				t.Fatalf("refusal %v, want response error", err)
			}
			return
		}
		// An admitted body is exactly {"data":"<base64url>"} or {}.
		text := strings.Join(strings.Fields(string(body)), "")
		if text == "{}" {
			if out.Len() != 0 {
				t.Fatalf("{} delivered %d bytes", out.Len())
			}
			return
		}
		encoded, ok := strings.CutPrefix(text, `{"data":"`)
		encoded, ok2 := strings.CutSuffix(encoded, `"}`)
		decoded, decodeErr := base64.RawURLEncoding.Strict().DecodeString(strings.TrimRight(encoded, "="))
		if !ok || !ok2 || decodeErr != nil || !bytes.Equal(decoded, out.Bytes()) {
			t.Fatalf("admitted %q delivered %x, independent decode %x (%v)", body, out.Bytes(), decoded, decodeErr)
		}
	})
}

type invalidAttachmentWriter int

func (w invalidAttachmentWriter) Write([]byte) (int, error) { return int(w), errDiskFull }

func TestGmailAttachmentRejectsImpossibleDeliveryCounts(t *testing.T) {
	t.Parallel()
	for _, count := range []invalidAttachmentWriter{-1, 4} {
		stream := attachmentStream{destination: count, window: []byte("YWJj"), limit: 5, delivered: 2}
		err := stream.flush(true)
		if !errors.Is(err, errDiskFull) || !errors.Is(err, io.ErrShortWrite) || !errors.Is(stream.destinationErr, errDiskFull) || stream.delivered != 2 {
			t.Fatalf("writer returned %d, delivered=%d error=%v destination=%v", count, stream.delivered, err, stream.destinationErr)
		}
	}
}
