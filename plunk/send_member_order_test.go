package plunk

import (
	"encoding/json/v2"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

// sendOrderedData keeps its Go fields in a different order from its wire
// order; sendOrderedDataTwin has the wire order and no declaration.
type sendOrderedData struct {
	core.JSONMemberOrder `members:"Plan,Account"`
	Account              string `json:"account"`
	Plan                 string `json:"plan"`
}

type sendOrderedDataTwin struct {
	Plan    string `json:"plan"`
	Account string `json:"account"`
}

func TestEncodeSendRequestWritesCallerDataInItsDeclaredMemberOrder(t *testing.T) {
	t.Parallel()

	const want = `{"data":{"plan":"pro","account":"acct-1"},"to":"recipient@example.test","subject":"Fixture","body":"Fixture"}`
	twin, err := json.Marshal(SendRequest[sendOrderedDataTwin]{
		Data: &sendOrderedDataTwin{Plan: "pro", Account: "acct-1"}, To: "recipient@example.test", Subject: "Fixture", Body: "Fixture",
	})
	if err != nil || string(twin) != want {
		t.Fatalf("wire-order twin = %s, %v; want %s, nil", twin, err, want)
	}
	got, err := EncodeSendRequest(SendRequest[sendOrderedData]{
		Data: &sendOrderedData{Account: "acct-1", Plan: "pro"}, To: "recipient@example.test", Subject: "Fixture", Body: "Fixture",
	})
	if err != nil || string(got) != want {
		t.Fatalf("EncodeSendRequest() = %s, %v; want %s, nil", got, err, want)
	}
}
