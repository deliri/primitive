package gmail

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/deliri/primitive/v2026/temporal"
)

// Counterexample: the RFC 5322 Date header bytes are those Go's RFC1123Z
// layout gives for the same UTC instant. Passes before and after routing the
// format through Temporal.
func TestGmailSendDateHeaderBytes(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"2026-11-27T12:30:00Z", "2026-01-02T03:04:05Z", "2026-12-31T23:59:59.999Z"} {
		request := sendFixtureRequest(t, false)
		at, err := temporal.ParseRFC3339(text)
		if err != nil {
			t.Fatal(err)
		}
		request.At = at
		var out bytes.Buffer
		if err := writeMessageHeaders(&out, request); err != nil {
			t.Fatal(err)
		}
		native, err := time.Parse(time.RFC3339Nano, text)
		if err != nil {
			t.Fatal(err)
		}
		want := "Date: " + native.UTC().Format(time.RFC1123Z) + "\r\n"
		if !strings.Contains(out.String(), want) {
			t.Fatalf("%s headers = %q, want %q", text, out.String(), want)
		}
	}
}
