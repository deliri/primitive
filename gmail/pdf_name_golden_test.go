package gmail

import (
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

// Counterexample: SendPDF admits exactly the same names before and after the
// name rule moved to PDFName.Validate. Passes on the unmodified base.
func TestGmailSendPDFNameRuleGolden(t *testing.T) {
	t.Parallel()
	digest := core.NewSHA256Digest([32]byte{1})
	size, err := core.NewByteLength(10)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"proposal.pdf": true, "a.pdf": true, "Bid 12.PDF": true, "café.pdf": true,
		strings.Repeat("a", 164) + ".pdf": true, strings.Repeat("a", 165) + ".pdf": false,
		".pdf": false, "x.pd": false, "../a.pdf": false, `a\b.pdf`: false, "a\x00b.pdf": false, "bad\xff.pdf": false,
	} {
		err := SendPDF{Name: PDFName(name), Size: size, SHA256: digest, Source: strings.NewReader("")}.Validate()
		if (err == nil) != want {
			t.Fatalf("SendPDF name %q admitted=%t, want %t", name, err == nil, want)
		}
	}
}
