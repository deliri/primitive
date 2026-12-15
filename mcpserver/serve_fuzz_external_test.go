package mcpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/deliri/primitive/v2026/jsonio"
	"github.com/deliri/primitive/v2026/mcpserver"
)

// seedCapabilities, seedMeta, seedArguments, seedParams and seedRequest are
// the typed client side of the exchange. Canonical seeds are encoded from
// them, never written as JSON text.
type seedCapabilities struct{}

type seedMeta struct {
	ProtocolVersion    string           `json:"io.modelcontextprotocol/protocolVersion"`
	ClientCapabilities seedCapabilities `json:"io.modelcontextprotocol/clientCapabilities"`
}

type seedArguments struct {
	Date      string `json:"date,omitempty"`
	Reference string `json:"reference,omitempty"`
}

type seedParams struct {
	ProtocolVersion string         `json:"protocolVersion,omitempty"`
	Name            string         `json:"name,omitempty"`
	Arguments       *seedArguments `json:"arguments,omitempty"`
	Meta            *seedMeta      `json:"_meta,omitempty"`
}

type seedRequest struct {
	JSONRPC string     `json:"jsonrpc"`
	ID      int64      `json:"id"`
	Method  string     `json:"method"`
	Params  seedParams `json:"params"`
}

// observedRequest is the request as the oracle reads it: every member kept
// as sent, members the oracle does not name ignored, no type required.
type observedRequest struct {
	ID     jsontext.Value `json:"id"`
	Method jsontext.Value `json:"method"`
	Params jsontext.Value `json:"params"`
}

type observedParams struct {
	Name      jsontext.Value `json:"name"`
	Arguments jsontext.Value `json:"arguments"`
}

// unquoted returns the text of one JSON string, or empty for any other value.
func unquoted(value jsontext.Value) string {
	if value.Kind() != jsontext.KindString {
		return ""
	}
	text, err := jsontext.AppendUnquote(nil, value)
	if err != nil {
		return ""
	}
	return string(text)
}

// replyDocument is one JSON-RPC response read back with no member ignored.
type replyDocument struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id"`
	Result  jsontext.Value `json:"result"`
	Error   *replyError    `json:"error"`
}

type replyError struct {
	Code    int64             `json:"code"`
	Message string            `json:"message"`
	Data    *replyUnsupported `json:"data"`
}

type replyUnsupported struct {
	Supported []string `json:"supported"`
	Requested string   `json:"requested"`
}

func canonicalSeed(f *testing.F, request seedRequest) []byte {
	f.Helper()
	encoded, err := jsonio.MarshalProjection(request, jsonio.OwnedCodecPolicy{})
	if err != nil {
		f.Fatalf("MarshalProjection(seed) error = %v, want nil", err)
	}
	return encoded
}

// FuzzServeAnswersEveryPostInProtocolTerms mutates the three mirrored headers
// and the body. The oracle checks syntax against Go's first JSON package,
// reads the request and the reply with its own decoders, and binds what the
// server did to both.
func FuzzServeAnswersEveryPostInProtocolTerms(f *testing.F) {
	current := &seedMeta{ProtocolVersion: revisionSelfDescribed}
	f.Add("", "", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 1, Method: "initialize", Params: seedParams{ProtocolVersion: revisionHandshake}}))
	f.Add(revisionHandshake, "", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list"}))
	f.Add(revisionFirst, "", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 3, Method: "tools/call", Params: seedParams{Name: "bookings_for_day", Arguments: &seedArguments{Date: "2026-12-15"}}}))
	f.Add(revisionHandshake, "", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 4, Method: "tools/call", Params: seedParams{Name: "cancel_booking", Arguments: &seedArguments{Reference: "B-404"}}}))
	f.Add(revisionHandshake, "", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 5, Method: "tools/call", Params: seedParams{Name: "send_reminder"}}))
	f.Add(revisionHandshake, "", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 6, Method: "tools/call", Params: seedParams{Name: "month_summary"}}))
	f.Add(revisionHandshake, "", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 7, Method: "ping"}))
	f.Add(revisionSelfDescribed, "server/discover", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 8, Method: "server/discover", Params: seedParams{Meta: current}}))
	f.Add(revisionSelfDescribed, "tools/list", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 9, Method: "tools/list", Params: seedParams{Meta: current}}))
	f.Add(revisionSelfDescribed, "tools/call", "bookings_for_day", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 10, Method: "tools/call", Params: seedParams{Name: "bookings_for_day", Arguments: &seedArguments{Date: "2026-12-15"}, Meta: current}}))
	f.Add(revisionSelfDescribed, "tools/call", "=?base64?Y2FuY2VsX2Jvb2tpbmc=?=", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 11, Method: "tools/call", Params: seedParams{Name: "cancel_booking", Meta: current}}))
	f.Add(revisionSelfDescribed, "tools/call", "cancel_booking", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 12, Method: "tools/call", Params: seedParams{Name: "bookings_for_day", Meta: current}}))
	f.Add(revisionSelfDescribed, "resources/list", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 13, Method: "resources/list", Params: seedParams{Meta: current}}))
	f.Add("2027-01-01", "tools/list", "", canonicalSeed(f, seedRequest{JSONRPC: "2.0", ID: 14, Method: "tools/list", Params: seedParams{Meta: &seedMeta{ProtocolVersion: "2027-01-01"}}}))
	for _, hostile := range []string{
		``, ` `, `null`, `[]`, `{}`, `{"jsonrpc":"2.0"`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":1.5,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":"aA","method":"ping"}`,
		`{"jsonrpc":"2.0","ID":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","method":"ping"}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"bookings_for_day","name":"cancel_booking"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"bookings_for_day","arguments":[1]}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"NAME":"cancel_booking"}}`,
		`{"jsonrpc":"2.0","id":1,"result":{}}`,
		"{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/\xff\"}",
	} {
		f.Add(revisionHandshake, "", "", []byte(hostile))
	}
	f.Fuzz(func(t *testing.T, version, method, toolName string, body []byte) {
		header := http.Header{}
		if version != "" {
			header.Set("MCP-Protocol-Version", version)
		}
		if method != "" {
			header.Set("Mcp-Method", method)
		}
		if toolName != "" {
			header.Set("Mcp-Name", toolName)
		}
		var gotCalls, gotArguments []string
		serve := func() mcpserver.Reply {
			server, err := mcpserver.NewServer(salonDefinition(t, func(tool string, arguments []byte) {
				gotCalls = append(gotCalls, tool)
				gotArguments = append(gotArguments, string(arguments))
			}))
			if err != nil {
				t.Fatalf("NewServer() error = %v, want nil", err)
			}
			return server.Serve(context.Background(), header, bytes.Clone(body))
		}
		got := serve()
		if err := got.Validate(); err != nil {
			t.Fatalf("Reply.Validate() error = %v, want nil; reply %v/%v %s", err, got.Status, got.Outcome, got.Body)
		}

		// The server holds no state: a second server given the same request
		// gives the same answer and makes the same call.
		firstCalls := slices.Clone(gotCalls)
		gotCalls, gotArguments = nil, nil
		if again := serve(); again.Status != got.Status || again.Outcome != got.Outcome || !bytes.Equal(again.Body, got.Body) || !slices.Equal(gotCalls, firstCalls) {
			t.Fatalf("second Serve() = %v/%v %s, want the first answer %v/%v %s", again.Status, again.Outcome, again.Body, got.Status, got.Outcome, got.Body)
		}

		ran := got.Outcome == mcpserver.OutcomeCalled || got.Outcome == mcpserver.OutcomeToolFailed || got.Outcome == mcpserver.OutcomeFaulted
		wantCalls := 0
		if ran {
			wantCalls = 1
		}
		if len(gotCalls) != wantCalls {
			t.Fatalf("tool calls = %q under outcome %v, want %d", gotCalls, got.Outcome, wantCalls)
		}
		if !json.Valid(body) && (got.Status != mcpserver.StatusBadRequest || string(got.Body) != wantErrorBody("", wantParseError)) {
			t.Fatalf("reply to invalid JSON = %v %s, want a parse error", got.Status, got.Body)
		}

		// A body the oracle cannot read leaves observed empty, so any identifier
		// or tool call the server derived from it fails the checks below.
		var observed observedRequest
		if err := jsonv2.Unmarshal(body, &observed); err != nil {
			observed = observedRequest{}
		}
		if got.Outcome == mcpserver.OutcomeAccepted {
			if len(observed.ID) != 0 {
				t.Fatalf("accepted a message carrying identifier %s as a notification", observed.ID)
			}
			return
		}
		var reply replyDocument
		if err := jsonv2.Unmarshal(got.Body, &reply, jsonv2.RejectUnknownMembers(true)); err != nil {
			t.Fatalf("reply body %s does not decode as a response: %v", got.Body, err)
		}
		if reply.JSONRPC != "2.0" || (len(reply.Result) == 0) == (reply.Error == nil) {
			t.Fatalf("reply %s must be version 2.0 with exactly one of result and error", got.Body)
		}
		if len(reply.ID) != 0 && !bytes.Equal(reply.ID, observed.ID) {
			t.Fatalf("reply identifier = %s, want the request's own %s", reply.ID, observed.ID)
		}
		if reply.Error == nil {
			if got.Status != mcpserver.StatusOK || len(reply.ID) == 0 || reply.Result.Kind() != jsontext.KindBeginObject {
				t.Fatalf("result reply = %v %s, want 200 with the request's identifier and an object", got.Status, got.Body)
			}
		} else {
			checkRefusal(t, got, reply, version)
		}
		if !ran {
			return
		}
		var params observedParams
		if err := jsonv2.Unmarshal(observed.Params, &params); err != nil {
			t.Fatalf("a tool ran for params %s that do not decode: %v", observed.Params, err)
		}
		if unquoted(observed.Method) != "tools/call" || unquoted(params.Name) != gotCalls[0] {
			t.Fatalf("tool %q ran for method %s and name %s", gotCalls[0], observed.Method, params.Name)
		}
		wantArguments := "{}"
		if len(params.Arguments) != 0 {
			wantArguments = string(params.Arguments)
		}
		if gotArguments[0] != wantArguments || !strings.HasPrefix(wantArguments, "{") {
			t.Fatalf("tool arguments = %s, want the request's own object %s", gotArguments[0], wantArguments)
		}
		if version == revisionSelfDescribed && (method != "tools/call" || (toolName != gotCalls[0] && !strings.HasPrefix(toolName, "=?base64?"))) {
			t.Fatalf("tool %q ran under mirrored method %q and name %q", gotCalls[0], method, toolName)
		}
	})
}

// checkRefusal binds each error code to the HTTP status and data the
// protocol assigns it.
func checkRefusal(t *testing.T, got mcpserver.Reply, reply replyDocument, version string) {
	t.Helper()
	if reply.Error.Message == "" {
		t.Fatalf("error reply %s has no message", got.Body)
	}
	switch reply.Error.Code {
	case -32700, -32600:
		if got.Status != mcpserver.StatusBadRequest || len(reply.ID) != 0 {
			t.Fatalf("envelope refusal = %v %s, want 400 without an identifier", got.Status, got.Body)
		}
	case -32601:
		wantStatus := mcpserver.StatusOK
		if version == revisionSelfDescribed {
			wantStatus = mcpserver.StatusNotFound
		}
		if got.Status != wantStatus {
			t.Fatalf("method-not-found status = %v under version header %q, want %v", got.Status, version, wantStatus)
		}
	case -32602:
		if got.Status != mcpserver.StatusOK && got.Status != mcpserver.StatusBadRequest {
			t.Fatalf("invalid-params status = %v, want 200 or 400", got.Status)
		}
	case -32603:
		if got.Status != mcpserver.StatusOK || got.Outcome != mcpserver.OutcomeFaulted {
			t.Fatalf("internal error = %v/%v, want 200 and a fault", got.Status, got.Outcome)
		}
	case -32020:
		if got.Status != mcpserver.StatusBadRequest {
			t.Fatalf("header-mismatch status = %v, want 400", got.Status)
		}
	case -32022:
		wantRequested := version
		if !utf8.ValidString(version) {
			wantRequested = ""
		}
		if got.Status != mcpserver.StatusBadRequest || reply.Error.Data == nil ||
			!slices.Equal(reply.Error.Data.Supported, []string{revisionSelfDescribed, revisionHandshake, revisionFirst}) ||
			reply.Error.Data.Requested != wantRequested {
			t.Fatalf("unsupported-version reply = %v %s, want 400 naming the served revisions and %q", got.Status, got.Body, wantRequested)
		}
	default:
		t.Fatalf("error code %d is not one this server emits", reply.Error.Code)
	}
	if (reply.Error.Code == -32603) != (got.Outcome == mcpserver.OutcomeFaulted) || (got.Status == mcpserver.StatusNotFound && reply.Error.Code != -32601) {
		t.Fatalf("reply %v/%v %s mixes a fault, a 404 and its error code", got.Status, got.Outcome, got.Body)
	}
}
