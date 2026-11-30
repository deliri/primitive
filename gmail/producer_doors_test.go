package gmail

import (
	"errors"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func TestGmailProducerDoorsValidateAtIngress(t *testing.T) {
	t.Parallel()
	if name, err := ParsePDFName("Addendum 2.pdf"); err != nil || name != "Addendum 2.pdf" {
		t.Fatalf("ParsePDFName = (%q, %v)", name, err)
	}
	for _, bad := range []string{"", "x.pd", "../a.pdf", strings.Repeat("a", 165) + ".pdf"} {
		if name, err := ParsePDFName(bad); !errors.Is(err, core.ErrGmailContract) || name != "" {
			t.Fatalf("ParsePDFName(%q) = (%q, %v), want refusal", bad, name, err)
		}
	}
	if id, err := ParseSearchMessageID("<bid-12.reply@deliri.com>"); err != nil || id != "<bid-12.reply@deliri.com>" {
		t.Fatalf("ParseSearchMessageID = (%q, %v)", id, err)
	}
	for _, bad := range []string{"", "bid@deliri.com", "<a b@deliri.com>", "<a+b@deliri.com>"} {
		if id, err := ParseSearchMessageID(bad); err == nil || id != "" {
			t.Fatalf("ParseSearchMessageID(%q) = (%q, %v), want refusal", bad, id, err)
		}
	}
}
