package mcpserver_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/mcpserver"
)

const (
	revisionSelfDescribed = "2026-07-28"
	revisionHandshake     = "2025-11-25"
	revisionFirst         = "2025-06-18"
)

// serveCase is one request and the complete reply the protocol requires.
// wantCalls lists every tool call as "name arguments"; an empty list proves
// that no tool ran.
type serveCase struct {
	name        string
	in          post
	wantStatus  mcpserver.Status
	wantOutcome mcpserver.Outcome
	wantBody    string
	wantCalls   []string
	wantFault   error
}

func runServeCases(t *testing.T, cases []serveCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var gotCalls []string
			server, err := mcpserver.NewServer(salonDefinition(t, func(tool string, arguments []byte) {
				gotCalls = append(gotCalls, tool+" "+string(arguments))
			}))
			if err != nil {
				t.Fatalf("NewServer() error = %v, want nil", err)
			}
			got := server.Serve(context.Background(), tc.in.header(), []byte(tc.in.body))
			if got.Status != tc.wantStatus || got.Outcome != tc.wantOutcome {
				t.Fatalf("Serve() status/outcome = %v/%v, want %v/%v; body %s", got.Status, got.Outcome, tc.wantStatus, tc.wantOutcome, got.Body)
			}
			if string(got.Body) != tc.wantBody {
				t.Fatalf("Serve() body = %s, want %s", got.Body, tc.wantBody)
			}
			if !slices.Equal(gotCalls, tc.wantCalls) {
				t.Fatalf("tool calls = %q, want %q", gotCalls, tc.wantCalls)
			}
			if !errors.Is(got.Fault, tc.wantFault) || (tc.wantFault == nil) != (got.Fault == nil) {
				t.Fatalf("Serve() fault = %v, want %v", got.Fault, tc.wantFault)
			}
			if gotErr := got.Validate(); gotErr != nil {
				t.Fatalf("Reply.Validate() error = %v, want nil", gotErr)
			}
		})
	}
}

// TestServeAnswersHandshakeRevisions covers the 2025 revisions: the
// initialize negotiation, and requests that follow it with or without the
// version header.
func TestServeAnswersHandshakeRevisions(t *testing.T) {
	t.Parallel()
	runServeCases(t, []serveCase{
		{
			name:       "initialize naming the newest handshake revision is answered with it",
			in:         post{body: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{"elicitation":{}},"clientInfo":{"name":"ExampleClient","version":"1.0.0"}}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("1", wantHandshakeResult(revisionHandshake)),
		},
		{
			name:       "initialize naming the first served revision is answered with it",
			in:         post{body: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{}}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("1", wantHandshakeResult(revisionFirst)),
		},
		{
			name:       "initialize naming an older revision is answered with the newest handshake revision",
			in:         post{body: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{}}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("1", wantHandshakeResult(revisionHandshake)),
		},
		{
			name:       "initialize naming the self-described revision is answered with a handshake revision",
			in:         post{body: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2026-07-28","capabilities":{}}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("1", wantHandshakeResult(revisionHandshake)),
		},
		{
			name:       "initialize negotiates from its body even when the header names an unserved revision",
			in:         post{version: []string{"2024-11-05"}, body: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{}}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("1", wantHandshakeResult(revisionFirst)),
		},
		{
			name:       "initialize without a requested revision is invalid params",
			in:         post{body: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{}}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "initialize without params is invalid params",
			in:         post{body: `{"jsonrpc":"2.0","id":1,"method":"initialize"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "initialized notification is accepted without a body",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","method":"notifications/initialized"}`},
			wantStatus: mcpserver.StatusAccepted, wantOutcome: mcpserver.OutcomeAccepted,
		},
		{
			name:       "ping is answered with an empty result",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":"ping-1","method":"ping"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody(`"ping-1"`, `{}`),
		},
		{
			name:       "tool list is answered under the newest handshake revision",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("2", wantListResult),
		},
		{
			name:       "tool list is answered under the first served revision",
			in:         post{version: []string{revisionFirst}, body: `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("2", wantListResult),
		},
		{
			name:       "tool list without a version header is answered as a handshake revision",
			in:         post{body: `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("2", wantListResult),
		},
		{
			name:       "tool list with a cursor is invalid params because no cursor is issued",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{"cursor":"next"}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantInvalidParams),
		},
		{
			name:       "tool call passes the arguments object to the named tool exactly",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"bookings_for_day","arguments":{"date":"2026-12-15","limit":5}}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeCalled,
			wantBody:  wantResultBody("3", wantTextResult("Two bookings.", false)),
			wantCalls: []string{`bookings_for_day {"date":"2026-12-15","limit":5}`},
		},
		{
			name:       "tool call without arguments passes the empty object",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"bookings_for_day"}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeCalled,
			wantBody:  wantResultBody("3", wantTextResult("Two bookings.", false)),
			wantCalls: []string{`bookings_for_day {}`},
		},
		{
			name:       "tool failure is a result the model can read, not a protocol error",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"cancel_booking","arguments":{"reference":"B-404"}}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeToolFailed,
			wantBody:  wantResultBody("3", wantTextResult("No booking has that reference.", true)),
			wantCalls: []string{`cancel_booking {"reference":"B-404"}`},
		},
		{
			name:       "structured result is published as an object and as the same text",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"month_summary"}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeCalled,
			wantBody: wantResultBody("3", `{"resultType":"complete","content":[{"type":"text","text":"{\"bookings\":12}"}],`+
				`"structuredContent":{"bookings":12},"isError":false,`+wantMeta+`}`),
			wantCalls: []string{`month_summary {}`},
		},
		{
			name:       "tool error is an internal error that keeps the cause off the wire",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"send_reminder"}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeFaulted,
			wantBody:  wantErrorBody("3", wantInternalError),
			wantCalls: []string{`send_reminder {}`},
			wantFault: context.DeadlineExceeded,
		},
		{
			name:       "tool returning no result is an internal error",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"blank_result"}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeFaulted,
			wantBody:  wantErrorBody("3", wantInternalError),
			wantCalls: []string{`blank_result {}`},
			wantFault: core.ErrMCPServerContract,
		},
		{
			name:       "tool returning text that is not UTF-8 is an internal error",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"broken_text"}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeFaulted,
			wantBody:  wantErrorBody("3", wantInternalError),
			wantCalls: []string{`broken_text {}`},
			wantFault: core.ErrMCPServerContract,
		},
		{
			name:       "unknown tool is invalid params and runs nothing",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"bookings_for_week"}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("3", wantInvalidParams),
		},
		{
			name:       "tool name differing only in case is unknown",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"Bookings_For_Day"}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("3", wantInvalidParams),
		},
		{
			name:       "tool call without a name is invalid params",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"arguments":{}}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("3", wantInvalidParams),
		},
		{
			name:       "arguments given as an array are invalid params and run nothing",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"bookings_for_day","arguments":["2026-12-15"]}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("3", wantInvalidParams),
		},
		{
			name:       "arguments given as null are invalid params and run nothing",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"bookings_for_day","arguments":null}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("3", wantInvalidParams),
		},
		{
			name:       "unknown method is refused in-band, because 404 means a lost session to these revisions",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":4,"method":"resources/list"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("4", wantMethodNotFound),
		},
		{
			name:       "discovery without per-request metadata is not a handshake-revision method",
			in:         post{version: []string{revisionHandshake}, method: []string{"server/discover"}, body: `{"jsonrpc":"2.0","id":4,"method":"server/discover"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("4", wantMethodNotFound),
		},
		{
			name:       "method name differing only in case is unknown",
			in:         post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":4,"method":"Tools/List"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("4", wantMethodNotFound),
		},
	})
}

// TestServeAnswersSelfDescribedRevision covers revision 2026-07-28: version,
// method and tool name are mirrored in headers that must equal the body.
func TestServeAnswersSelfDescribedRevision(t *testing.T) {
	t.Parallel()
	current := []string{revisionSelfDescribed}
	discover := `{"jsonrpc":"2.0","id":"discover-1","method":"server/discover","params":{` + selfDescribed + `}}`
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + selfDescribed + `}}`
	call := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"bookings_for_day","arguments":{"date":"2026-12-15"},` + selfDescribed + `}}`
	called := []string{`bookings_for_day {"date":"2026-12-15"}`}
	runServeCases(t, []serveCase{
		{
			name:       "discovery lists every served revision, the capabilities and the cache hints",
			in:         post{version: current, method: []string{"server/discover"}, body: discover},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody(`"discover-1"`, wantDiscoverResult),
		},
		{
			name:       "tool list is the same result the handshake revisions receive",
			in:         post{version: current, method: []string{"tools/list"}, body: list},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("1", wantListResult),
		},
		{
			name:       "tool call with the tool name mirrored in plain text runs the tool",
			in:         post{version: current, method: []string{"tools/call"}, toolName: []string{"bookings_for_day"}, body: call},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeCalled,
			wantBody: wantResultBody("2", wantTextResult("Two bookings.", false)), wantCalls: called,
		},
		{
			name:       "tool call with the tool name mirrored in Base64 runs the tool",
			in:         post{version: current, method: []string{"tools/call"}, toolName: []string{"=?base64?Ym9va2luZ3NfZm9yX2RheQ==?="}, body: call},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeCalled,
			wantBody: wantResultBody("2", wantTextResult("Two bookings.", false)), wantCalls: called,
		},
		{
			name: "members the server does not read are ignored",
			in: post{version: current, method: []string{"tools/list"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{` +
				`"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{"elicitation":{"form":{}}},` +
				`"progressToken":"p-1","traceparent":"00-0af7651916cd43dd8448eb211c80319c-00f067aa0ba902b7-01"},"inputResponses":{}}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("1", wantListResult),
		},
		{
			name:       "unknown tool with a matching mirrored name is invalid params in-band",
			in:         post{version: current, method: []string{"tools/call"}, toolName: []string{"bookings_for_week"}, body: `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"bookings_for_week",` + selfDescribed + `}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantInvalidParams),
		},
		{
			name:       "tool list with a cursor is invalid params in-band",
			in:         post{version: current, method: []string{"tools/list"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":"",` + selfDescribed + `}}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "method the server does not implement is not found",
			in:         post{version: current, method: []string{"resources/list"}, body: `{"jsonrpc":"2.0","id":1,"method":"resources/list","params":{` + selfDescribed + `}}`},
			wantStatus: mcpserver.StatusNotFound, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantMethodNotFound),
		},
		{
			name:       "ping was removed from this revision and is not found",
			in:         post{version: current, method: []string{"ping"}, body: `{"jsonrpc":"2.0","id":1,"method":"ping","params":{` + selfDescribed + `}}`},
			wantStatus: mcpserver.StatusNotFound, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantMethodNotFound),
		},
		{
			name:       "initialize carrying per-request metadata is not a method of this revision",
			in:         post{version: current, method: []string{"initialize"}, body: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25",` + selfDescribed + `}}`},
			wantStatus: mcpserver.StatusNotFound, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantMethodNotFound),
		},
		{
			name:       "version header absent while the body names a version is a header mismatch",
			in:         post{method: []string{"tools/list"}, body: list},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantHeaderMismatch),
		},
		{
			name:       "version header differing from the body is a header mismatch",
			in:         post{version: []string{revisionHandshake}, method: []string{"tools/list"}, body: list},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantHeaderMismatch),
		},
		{
			name:       "version header with a trailing space differs from the body",
			in:         post{version: []string{revisionSelfDescribed + " "}, method: []string{"tools/list"}, body: list},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantHeaderMismatch),
		},
		{
			name:       "version header sent twice is a header mismatch even when both agree",
			in:         post{version: []string{revisionSelfDescribed, revisionSelfDescribed}, method: []string{"tools/list"}, body: list},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantHeaderMismatch),
		},
		{
			name: "unserved version agreed by header and body is refused with the served list",
			in: post{version: []string{"2027-01-01"}, method: []string{"tools/list"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{` +
				`"io.modelcontextprotocol/protocolVersion":"2027-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantUnsupportedBody("1", "2027-01-01"),
		},
		{
			name: "handshake revision named in per-request metadata is refused, because its requests carry none",
			in: post{version: []string{revisionHandshake}, method: []string{"tools/list"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{` +
				`"io.modelcontextprotocol/protocolVersion":"2025-11-25","io.modelcontextprotocol/clientCapabilities":{}}}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantUnsupportedBody("1", revisionHandshake),
		},
		{
			name:       "version header naming this revision without the body's version is invalid params",
			in:         post{version: current, method: []string{"tools/list"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/clientCapabilities":{}}}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "client capabilities absent is invalid params",
			in:         post{version: current, method: []string{"tools/list"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "client capabilities given as null is invalid params",
			in:         post{version: current, method: []string{"tools/list"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":null}}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "client capabilities given as an array is invalid params",
			in:         post{version: current, method: []string{"tools/list"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":[]}}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "method header absent is a header mismatch",
			in:         post{version: current, body: list},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantHeaderMismatch),
		},
		{
			name:       "method header naming another method is a header mismatch and runs nothing",
			in:         post{version: current, method: []string{"tools/list"}, toolName: []string{"bookings_for_day"}, body: call},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantHeaderMismatch),
		},
		{
			name:       "method header differing only in case is a header mismatch",
			in:         post{version: current, method: []string{"Tools/List"}, body: list},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantHeaderMismatch),
		},
		{
			name:       "method header sent twice is a header mismatch",
			in:         post{version: current, method: []string{"tools/list", "tools/list"}, body: list},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantHeaderMismatch),
		},
		{
			name:       "mismatched method header outranks an unimplemented method",
			in:         post{version: current, method: []string{"tools/list"}, body: `{"jsonrpc":"2.0","id":1,"method":"resources/list","params":{` + selfDescribed + `}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantHeaderMismatch),
		},
		{
			name:       "tool name header absent is a header mismatch and runs nothing",
			in:         post{version: current, method: []string{"tools/call"}, body: call},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantHeaderMismatch),
		},
		{
			name:       "tool name header naming another real tool is a header mismatch and runs neither",
			in:         post{version: current, method: []string{"tools/call"}, toolName: []string{"cancel_booking"}, body: call},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantHeaderMismatch),
		},
		{
			name:       "tool name header in Base64 naming another real tool is a header mismatch",
			in:         post{version: current, method: []string{"tools/call"}, toolName: []string{"=?base64?Y2FuY2VsX2Jvb2tpbmc=?="}, body: call},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantHeaderMismatch),
		},
		{
			name:       "tool name header with malformed Base64 is a header mismatch",
			in:         post{version: current, method: []string{"tools/call"}, toolName: []string{"=?base64?Ym9va2luZ3NfZm9yX2RheQ?="}, body: call},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantHeaderMismatch),
		},
		{
			name:       "tool name header whose Base64 is not UTF-8 is a header mismatch",
			in:         post{version: current, method: []string{"tools/call"}, toolName: []string{"=?base64?//4=?="}, body: call},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantHeaderMismatch),
		},
		{
			name:       "tool name header holding only the Base64 markers decodes to no name",
			in:         post{version: current, method: []string{"tools/call"}, toolName: []string{"=?base64??="}, body: call},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantHeaderMismatch),
		},
		{
			name:       "tool name header sent twice is a header mismatch even when both agree",
			in:         post{version: current, method: []string{"tools/call"}, toolName: []string{"bookings_for_day", "bookings_for_day"}, body: call},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantHeaderMismatch),
		},
		{
			name:       "tool call naming no tool in body or header is a header mismatch",
			in:         post{version: current, method: []string{"tools/call"}, body: `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{` + selfDescribed + `}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("2", wantHeaderMismatch),
		},
	})
}

// TestServeRefusesMalformedMessages covers the JSON-RPC envelope, whose
// refusals do not depend on the protocol revision.
func TestServeRefusesMalformedMessages(t *testing.T) {
	t.Parallel()
	handshake := []string{revisionHandshake}
	runServeCases(t, []serveCase{
		{
			name:       "empty body is a parse error",
			in:         post{version: handshake, body: ``},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantParseError),
		},
		{
			name:       "whitespace-only body is a parse error",
			in:         post{version: handshake, body: " \n\t"},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantParseError),
		},
		{
			name:       "truncated object is a parse error",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list"`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantParseError),
		},
		{
			name:       "second value after the message is a parse error",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list"}{"jsonrpc":"2.0","id":2,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantParseError),
		},
		{
			name:       "duplicate member name is a parse error, so no reader can pick a different one",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","method":"tools/call"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantParseError),
		},
		{
			name:       "duplicate tool name member inside params is a parse error and runs nothing",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"bookings_for_day","name":"cancel_booking"}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantParseError),
		},
		{
			name:       "invalid UTF-8 in a string is a parse error",
			in:         post{version: handshake, body: "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/\xff\"}"},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantParseError),
		},
		{
			name:       "batch array is an invalid request",
			in:         post{version: handshake, body: `[{"jsonrpc":"2.0","id":1,"method":"tools/list"}]`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "bare string is an invalid request",
			in:         post{version: handshake, body: `"tools/list"`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "null is an invalid request",
			in:         post{version: handshake, body: `null`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "empty object is an invalid request",
			in:         post{version: handshake, body: `{}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "JSON-RPC version 1.0 is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"1.0","id":1,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "JSON-RPC version given as a number is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":2.0,"id":1,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "missing JSON-RPC version is an invalid request",
			in:         post{version: handshake, body: `{"id":1,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "missing method is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "empty method is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":""}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "method given as a number is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":7}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "posted response is an invalid request, because this server asks clients nothing",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"result":{}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "member outside the request object is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","extra":true}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "notification with JSON-RPC version 1.0 is an invalid request, not accepted",
			in:         post{version: handshake, body: `{"jsonrpc":"1.0","method":"notifications/initialized"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "notification naming a tool call is accepted and runs nothing",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"cancel_booking","arguments":{"reference":"B-1"}}}`},
			wantStatus: mcpserver.StatusAccepted, wantOutcome: mcpserver.OutcomeAccepted,
		},
		{
			name:       "identifier given as null is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":null,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "identifier with a fraction is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1.5,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "identifier with a zero fraction is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1.0,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "identifier with an exponent is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1E3,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "identifier given as a boolean is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":true,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "identifier given as an object is an invalid request",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":{"n":1},"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("", wantInvalidRequest),
		},
		{
			name:       "zero identifier is echoed",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":0,"method":"ping"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("0", `{}`),
		},
		{
			name:       "negative identifier is echoed",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":-7,"method":"ping"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("-7", `{}`),
		},
		{
			name:       "integer identifier beyond 64 bits is echoed digit for digit",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":123456789012345678901234567890,"method":"ping"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("123456789012345678901234567890", `{}`),
		},
		{
			name:       "empty string identifier is echoed",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":"","method":"ping"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody(`""`, `{}`),
		},
		{
			name:       "string identifier is echoed with its own escapes",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":"aA\"\n","method":"ping"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody(`"aA\"\n"`, `{}`),
		},
		{
			name:       "message surrounded by whitespace is answered",
			in:         post{version: handshake, body: " \n{ \"jsonrpc\" : \"2.0\" , \"id\" : 9 , \"method\" : \"ping\" }\n "},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("9", `{}`),
		},
		{
			name:       "members in another order are answered",
			in:         post{version: handshake, body: `{"method":"ping","id":9,"jsonrpc":"2.0"}`},
			wantStatus: mcpserver.StatusOK, wantOutcome: mcpserver.OutcomeDescribed,
			wantBody: wantResultBody("9", `{}`),
		},
		{
			name:       "params given as an array are invalid params with the request's identifier",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":["bookings_for_day"]}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "params given as null are invalid params",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":null}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "tool name given as a number is invalid params and runs nothing",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":7}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "per-request metadata given as an array is invalid params",
			in:         post{version: handshake, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":[]}}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantInvalidParams),
		},
		{
			name:       "unserved version in the header is refused with the served list",
			in:         post{version: []string{"2025-03-26"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantUnsupportedBody("1", "2025-03-26"),
		},
		{
			name:       "served version cut one character short is refused as unserved",
			in:         post{version: []string{"2025-11-2"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantUnsupportedBody("1", "2025-11-2"),
		},
		{
			name:       "version header that needs escaping is reported as JSON text",
			in:         post{version: []string{`"quoted"`}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantUnsupportedBody("1", `\"quoted\"`),
		},
		{
			name:       "version header that is not UTF-8 is reported as empty",
			in:         post{version: []string{"\xff"}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantUnsupportedBody("1", ""),
		},
		{
			name:       "two version headers on a handshake-revision request are a header mismatch",
			in:         post{version: []string{revisionHandshake, revisionFirst}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`},
			wantStatus: mcpserver.StatusBadRequest, wantOutcome: mcpserver.OutcomeRefused,
			wantBody: wantErrorBody("1", wantHeaderMismatch),
		},
	})
}

// TestServeFailsClosedWithoutAServerOrContext proves the zero Server and a
// missing context answer an internal error and run nothing.
func TestServeFailsClosedWithoutAServerOrContext(t *testing.T) {
	t.Parallel()
	request := post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"bookings_for_day"}}`}
	gotZero := mcpserver.Server{}.Serve(context.Background(), request.header(), []byte(request.body))
	if gotZero.Status != mcpserver.StatusOK || gotZero.Outcome != mcpserver.OutcomeFaulted || !errors.Is(gotZero.Fault, core.ErrMCPServerContract) ||
		string(gotZero.Body) != wantErrorBody("", wantInternalError) {
		t.Fatalf("zero Server Serve() = %v/%v fault %v body %s, want an internal error with the contract cause", gotZero.Status, gotZero.Outcome, gotZero.Fault, gotZero.Body)
	}
	gotCalls := 0
	server, err := mcpserver.NewServer(salonDefinition(t, func(string, []byte) { gotCalls++ }))
	if err != nil {
		t.Fatalf("NewServer() error = %v, want nil", err)
	}
	var missing context.Context
	gotNil := server.Serve(missing, request.header(), []byte(request.body))
	if gotNil.Outcome != mcpserver.OutcomeFaulted || !errors.Is(gotNil.Fault, core.ErrNilContext) || gotCalls != 0 {
		t.Fatalf("nil context Serve() = %v fault %v calls %d, want a fault with the nil-context cause and no call", gotNil.Outcome, gotNil.Fault, gotCalls)
	}
}

// TestServerKeepsItsOwnToolList proves that changing the definition after
// construction cannot change what the server lists or runs.
func TestServerKeepsItsOwnToolList(t *testing.T) {
	t.Parallel()
	definition := salonDefinition(t, func(string, []byte) {})
	server, err := mcpserver.NewServer(definition)
	if err != nil {
		t.Fatalf("NewServer() error = %v, want nil", err)
	}
	definition.Tools[0].Name = "renamed"
	list := post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`}
	if got := server.Serve(context.Background(), list.header(), []byte(list.body)); string(got.Body) != wantResultBody("2", wantListResult) {
		t.Fatalf("tool list after mutating the definition = %s, want the original list", got.Body)
	}
	call := post{version: []string{revisionHandshake}, body: `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"renamed"}}`}
	if got := server.Serve(context.Background(), call.header(), []byte(call.body)); got.Outcome != mcpserver.OutcomeRefused {
		t.Fatalf("call of the renamed tool = %v, want refused", got.Outcome)
	}
}
