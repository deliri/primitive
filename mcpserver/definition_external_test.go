package mcpserver_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/mcpserver"
	"github.com/deliri/primitive/v2026/temporal"
)

// bookingCount is a validated document that encodes as a bare number.
type bookingCount int64

func (c bookingCount) Validate() error {
	if c < 0 {
		return core.ErrNumericOverflow
	}
	return nil
}

func (c bookingCount) MarshalJSON() ([]byte, error) { return []byte(`12`), nil }

// unencodable is a validated document whose encoder fails.
type unencodable struct{}

func (unencodable) Validate() error              { return nil }
func (unencodable) MarshalJSON() ([]byte, error) { return nil, core.ErrJSONContract }

func answer(context.Context, []byte) (mcpserver.ToolResult, error) {
	return mcpserver.Text("ok"), nil
}

// plainDefinition is the smallest valid server: one read tool, one argument.
func plainDefinition() mcpserver.Definition {
	return mcpserver.Definition{
		Implementation: mcpserver.Implementation{Name: "site", Title: "Site", Version: "1"},
		CacheScope:     mcpserver.CacheScopePublic,
		Tools: []mcpserver.Tool{{
			Name: "open_hours", Title: "Opening hours", Description: "Lists the opening hours.",
			Effect:     mcpserver.EffectRead,
			Properties: []mcpserver.Property{{Name: "day", Kind: mcpserver.PropertyText, Description: "The weekday."}},
			Call:       answer,
		}},
	}
}

// TestNewServerAdmitsOnlyCompleteDefinitions presses every authored fact of a
// definition on both sides of its boundary. Each row changes exactly one fact
// of the smallest valid definition.
func TestNewServerAdmitsOnlyCompleteDefinitions(t *testing.T) {
	t.Parallel()
	longestTool := strings.Repeat("t", 128)
	longestProperty := strings.Repeat("p", 64)
	cases := []struct {
		wantErr error
		change  func(*mcpserver.Definition)
		name    string
	}{
		{name: "smallest definition is admitted", change: func(*mcpserver.Definition) {}},
		{name: "no tools is admitted as an empty list", change: func(d *mcpserver.Definition) { d.Tools = nil }},
		{name: "instructions are admitted", change: func(d *mcpserver.Definition) { d.Instructions = "Ask for a day first.\nThen book." }},
		{name: "private cache scope is admitted", change: func(d *mcpserver.Definition) { d.CacheScope = mcpserver.CacheScopePrivate }},
		{name: "tool name of 128 bytes is admitted", change: func(d *mcpserver.Definition) { d.Tools[0].Name = longestTool }},
		{name: "tool name with every admitted punctuation is admitted", change: func(d *mcpserver.Definition) { d.Tools[0].Name = "Admin.tools-list_v2" }},
		{name: "one-character tool name is admitted", change: func(d *mcpserver.Definition) { d.Tools[0].Name = "a" }},
		{name: "argument name of 64 bytes is admitted", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Name = longestProperty }},
		{name: "tool without arguments is admitted", change: func(d *mcpserver.Definition) { d.Tools[0].Properties = nil }},
		{name: "text argument closed to choices is admitted", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Choices = []string{"monday", "tuesday"} }},
		{name: "integer argument is admitted", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Kind = mcpserver.PropertyInteger }},
		{name: "boolean argument is admitted", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Kind = mcpserver.PropertyBoolean }},
		{name: "description with a line break and a tab is admitted", change: func(d *mcpserver.Definition) { d.Tools[0].Description = "Lists hours.\n\tOne line per day." }},
		{name: "title outside ASCII is admitted", change: func(d *mcpserver.Definition) { d.Tools[0].Title = "Heures d’ouverture" }},
		{name: "second tool reusing an argument name under its own tool name is admitted", change: func(d *mcpserver.Definition) {
			second := d.Tools[0]
			second.Name = "closed_days"
			d.Tools = append(d.Tools, second)
		}},

		{name: "missing server name is refused", change: func(d *mcpserver.Definition) { d.Implementation.Name = "" }, wantErr: core.ErrMCPServerContract},
		{name: "missing server title is refused", change: func(d *mcpserver.Definition) { d.Implementation.Title = "" }, wantErr: core.ErrMCPServerContract},
		{name: "missing server version is refused", change: func(d *mcpserver.Definition) { d.Implementation.Version = "" }, wantErr: core.ErrMCPServerContract},
		{name: "server name that is not UTF-8 is refused", change: func(d *mcpserver.Definition) { d.Implementation.Name = "site\xff" }, wantErr: core.ErrMCPServerContract},
		{name: "instructions with a control character are refused", change: func(d *mcpserver.Definition) { d.Instructions = "Ask\x00first." }, wantErr: core.ErrMCPServerContract},
		{name: "undeclared cache scope is refused", change: func(d *mcpserver.Definition) { d.CacheScope = mcpserver.CacheScopeUnknown }, wantErr: core.ErrMCPServerContract},
		{name: "cache scope past the closed set is refused", change: func(d *mcpserver.Definition) { d.CacheScope = mcpserver.CacheScopePrivate + 1 }, wantErr: core.ErrMCPServerContract},
		{name: "empty tool name is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Name = "" }, wantErr: core.ErrMCPServerContract},
		{name: "tool name of 129 bytes is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Name = longestTool + "t" }, wantErr: core.ErrMCPServerContract},
		{name: "tool name with a space is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Name = "open hours" }, wantErr: core.ErrMCPServerContract},
		{name: "tool name with a slash is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Name = "tools/call" }, wantErr: core.ErrMCPServerContract},
		{name: "tool name outside ASCII is refused, so it never needs header encoding", change: func(d *mcpserver.Definition) { d.Tools[0].Name = "heures_d’ouverture" }, wantErr: core.ErrMCPServerContract},
		{name: "tool name shaped like the Base64 marker is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Name = "=?base64?YQ==?=" }, wantErr: core.ErrMCPServerContract},
		{name: "missing tool title is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Title = "" }, wantErr: core.ErrMCPServerContract},
		{name: "missing tool description is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Description = "" }, wantErr: core.ErrMCPServerContract},
		{name: "tool description with an escape character is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Description = "Lists\x1b[31m hours." }, wantErr: core.ErrMCPServerContract},
		{name: "undeclared effect is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Effect = mcpserver.EffectUnknown }, wantErr: core.ErrMCPServerContract},
		{name: "effect past the closed set is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Effect = mcpserver.EffectChange + 1 }, wantErr: core.ErrMCPServerContract},
		{name: "tool without a call is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Call = nil }, wantErr: core.ErrMCPServerContract},
		{name: "two tools with one name are refused", change: func(d *mcpserver.Definition) { d.Tools = append(d.Tools, d.Tools[0]) }, wantErr: core.ErrMCPServerContract},
		{name: "empty argument name is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Name = "" }, wantErr: core.ErrMCPServerContract},
		{name: "argument name of 65 bytes is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Name = longestProperty + "p" }, wantErr: core.ErrMCPServerContract},
		{name: "argument name with a dollar sign is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Name = "$ref" }, wantErr: core.ErrMCPServerContract},
		{name: "undeclared argument kind is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Kind = mcpserver.PropertyUnknown }, wantErr: core.ErrMCPServerContract},
		{name: "argument kind past the closed set is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Kind = mcpserver.PropertyBoolean + 1 }, wantErr: core.ErrMCPServerContract},
		{name: "missing argument description is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Description = "" }, wantErr: core.ErrMCPServerContract},
		{name: "two arguments with one name are refused", change: func(d *mcpserver.Definition) {
			d.Tools[0].Properties = append(d.Tools[0].Properties, d.Tools[0].Properties[0])
		}, wantErr: core.ErrMCPServerContract},
		{name: "choices on an integer argument are refused", change: func(d *mcpserver.Definition) {
			d.Tools[0].Properties[0].Kind = mcpserver.PropertyInteger
			d.Tools[0].Properties[0].Choices = []string{"1"}
		}, wantErr: core.ErrMCPServerContract},
		{name: "empty choice is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Choices = []string{"monday", ""} }, wantErr: core.ErrMCPServerContract},
		{name: "repeated choice is refused", change: func(d *mcpserver.Definition) { d.Tools[0].Properties[0].Choices = []string{"monday", "monday"} }, wantErr: core.ErrMCPServerContract},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := plainDefinition()
			tc.change(&definition)
			got, gotErr := mcpserver.NewServer(definition)
			if !errors.Is(gotErr, tc.wantErr) || (tc.wantErr == nil) != (gotErr == nil) {
				t.Fatalf("NewServer() error = %v, want %v", gotErr, tc.wantErr)
			}
			list := got.Serve(context.Background(), http.Header{}, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
			wantOutcome := mcpserver.OutcomeDescribed
			if tc.wantErr != nil {
				wantOutcome = mcpserver.OutcomeFaulted
			}
			if list.Outcome != wantOutcome {
				t.Fatalf("tool list from the returned server = %v, want %v", list.Outcome, wantOutcome)
			}
		})
	}
}

// TestToolHintsStateEveryEffect exhausts effect, repeatable and open-world:
// every published hint is derived from the declared facts alone.
func TestToolHintsStateEveryEffect(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		want       string
		effect     mcpserver.Effect
		repeatable bool
		openWorld  bool
	}{
		{name: "read", effect: mcpserver.EffectRead, want: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}`},
		{name: "read is repeatable whether declared or not", effect: mcpserver.EffectRead, repeatable: true, want: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}`},
		{name: "read of an outside party", effect: mcpserver.EffectRead, openWorld: true, want: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":true}`},
		{name: "add", effect: mcpserver.EffectAdd, want: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`},
		{name: "repeatable add", effect: mcpserver.EffectAdd, repeatable: true, want: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}`},
		{name: "add reaching an outside party", effect: mcpserver.EffectAdd, openWorld: true, want: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`},
		{name: "change", effect: mcpserver.EffectChange, want: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":false}`},
		{name: "repeatable change", effect: mcpserver.EffectChange, repeatable: true, want: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":true,"openWorldHint":false}`},
		{name: "repeatable change reaching an outside party", effect: mcpserver.EffectChange, repeatable: true, openWorld: true, want: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":true,"openWorldHint":true}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := plainDefinition()
			definition.Tools[0].Effect, definition.Tools[0].Repeatable, definition.Tools[0].OpenWorld = tc.effect, tc.repeatable, tc.openWorld
			server, err := mcpserver.NewServer(definition)
			if err != nil {
				t.Fatalf("NewServer() error = %v, want nil", err)
			}
			got := server.Serve(context.Background(), http.Header{}, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
			want := wantResultBody("1", `{"resultType":"complete","tools":[{"name":"open_hours","title":"Opening hours","description":"Lists the opening hours.",`+
				`"inputSchema":{"type":"object","properties":{"day":{"type":"string","description":"The weekday."}},"additionalProperties":false},`+
				`"annotations":`+tc.want+`}],"ttlMs":0,"cacheScope":"public","_meta":{"io.modelcontextprotocol/serverInfo":{"name":"site","title":"Site","version":"1"}}}`)
			if string(got.Body) != want {
				t.Fatalf("tool list = %s, want %s", got.Body, want)
			}
		})
	}
}

// TestDiscoveryPublishesFreshnessInMilliseconds pins the cache hint's unit at
// zero, below one millisecond and at a whole number of seconds.
func TestDiscoveryPublishesFreshnessInMilliseconds(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		want        string
		nanoseconds int64
	}{
		{name: "zero asks clients to fetch every time", nanoseconds: 0, want: `"ttlMs":0,`},
		{name: "below one millisecond rounds down to zero", nanoseconds: 999_999, want: `"ttlMs":0,`},
		{name: "exactly one millisecond", nanoseconds: 1_000_000, want: `"ttlMs":1,`},
		{name: "one hour", nanoseconds: 3_600_000_000_000, want: `"ttlMs":3600000,`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			freshness, err := temporal.DurationFromNanoseconds(tc.nanoseconds)
			if err != nil {
				t.Fatalf("DurationFromNanoseconds(%d) error = %v, want nil", tc.nanoseconds, err)
			}
			definition := plainDefinition()
			definition.Freshness = freshness
			server, err := mcpserver.NewServer(definition)
			if err != nil {
				t.Fatalf("NewServer() error = %v, want nil", err)
			}
			request := post{version: []string{revisionSelfDescribed}, method: []string{"server/discover"}, body: `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{` + selfDescribed + `}}`}
			got := server.Serve(context.Background(), request.header(), []byte(request.body))
			want := wantResultBody("1", `{"resultType":"complete","supportedVersions":["2026-07-28","2025-11-25","2025-06-18"],"capabilities":{"tools":{}},`+
				tc.want+`"cacheScope":"public","_meta":{"io.modelcontextprotocol/serverInfo":{"name":"site","title":"Site","version":"1"}}}`)
			if string(got.Body) != want {
				t.Fatalf("discovery = %s, want %s", got.Body, want)
			}
		})
	}
}

// TestToolResultsAdmitOnlyReadableContent covers each result constructor.
func TestToolResultsAdmitOnlyReadableContent(t *testing.T) {
	t.Parallel()
	structured, structuredErr := mcpserver.Structured(monthSummary{bookings: 12})
	if structuredErr != nil {
		t.Fatalf("Structured(object) error = %v, want nil", structuredErr)
	}
	cases := []struct {
		wantErr error
		name    string
		in      mcpserver.ToolResult
	}{
		{name: "text is admitted", in: mcpserver.Text("Two bookings.")},
		{name: "failure is admitted", in: mcpserver.Failure("No booking has that reference.")},
		{name: "structured object is admitted", in: structured},
		{name: "zero value is refused", in: mcpserver.ToolResult{}, wantErr: core.ErrMCPServerContract},
		{name: "empty text is refused", in: mcpserver.Text(""), wantErr: core.ErrMCPServerContract},
		{name: "empty failure is refused", in: mcpserver.Failure(""), wantErr: core.ErrMCPServerContract},
		{name: "text that is not UTF-8 is refused", in: mcpserver.Text("caf\xe9"), wantErr: core.ErrMCPServerContract},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if gotErr := tc.in.Validate(); !errors.Is(gotErr, tc.wantErr) || (tc.wantErr == nil) != (gotErr == nil) {
				t.Fatalf("Validate() error = %v, want %v", gotErr, tc.wantErr)
			}
		})
	}
	if got, gotErr := mcpserver.Structured(bookingCount(12)); !errors.Is(gotErr, core.ErrMCPServerContract) || got.Validate() == nil {
		t.Fatalf("Structured(bare number) = valid %t, error %v; want the zero result and the contract error", got.Validate() == nil, gotErr)
	}
	if got, gotErr := mcpserver.Structured(bookingCount(-1)); !errors.Is(gotErr, core.ErrNumericOverflow) || got.Validate() == nil {
		t.Fatalf("Structured(invalid document) = valid %t, error %v; want the zero result and the document's own error", got.Validate() == nil, gotErr)
	}
	if got, gotErr := mcpserver.Structured(unencodable{}); !errors.Is(gotErr, core.ErrJSONContract) || got.Validate() == nil {
		t.Fatalf("Structured(unencodable) = valid %t, error %v; want the zero result and the encoder's own error", got.Validate() == nil, gotErr)
	}
}

// TestClosedDomainsRejectTheirZeroAndOverflow exhausts each exported enum.
func TestClosedDomainsRejectTheirZeroAndOverflow(t *testing.T) {
	t.Parallel()
	domains := []struct {
		name  string
		valid func(uint8) bool
		text  func(uint8) string
		want  []string
	}{
		{name: "effect", valid: func(v uint8) bool { return mcpserver.Effect(v).IsValid() }, text: func(v uint8) string { return mcpserver.Effect(v).String() }, want: []string{"read", "add", "change"}},
		{name: "property kind", valid: func(v uint8) bool { return mcpserver.PropertyKind(v).IsValid() }, text: func(v uint8) string { return mcpserver.PropertyKind(v).String() }, want: []string{"string", "integer", "boolean"}},
		{name: "cache scope", valid: func(v uint8) bool { return mcpserver.CacheScope(v).IsValid() }, text: func(v uint8) string { return mcpserver.CacheScope(v).String() }, want: []string{"public", "private"}},
		{name: "status", valid: func(v uint8) bool { return mcpserver.Status(v).IsValid() }, text: func(v uint8) string { return mcpserver.Status(v).String() }, want: []string{"ok", "accepted", "bad request", "not found"}},
		{name: "outcome", valid: func(v uint8) bool { return mcpserver.Outcome(v).IsValid() }, text: func(v uint8) string { return mcpserver.Outcome(v).String() }, want: []string{"described", "called", "tool failed", "accepted", "refused", "faulted"}},
	}
	for _, domain := range domains {
		t.Run(domain.name, func(t *testing.T) {
			t.Parallel()
			if domain.valid(0) || domain.text(0) != core.UnknownEnumDiagnostic {
				t.Fatalf("zero value valid = %t, text %q; want invalid and %q", domain.valid(0), domain.text(0), core.UnknownEnumDiagnostic)
			}
			for index, want := range domain.want {
				value := uint8(index + 1)
				if !domain.valid(value) || domain.text(value) != want {
					t.Fatalf("value %d valid = %t, text %q; want valid and %q", value, domain.valid(value), domain.text(value), want)
				}
			}
			for _, past := range []uint8{uint8(len(domain.want) + 1), 255} {
				if domain.valid(past) || domain.text(past) != core.UnknownEnumDiagnostic {
					t.Fatalf("value %d valid = %t, text %q; want invalid and %q", past, domain.valid(past), domain.text(past), core.UnknownEnumDiagnostic)
				}
			}
		})
	}
}

// TestStatusCodesAreTheProtocolsHTTPStatuses pins each status to its number.
func TestStatusCodesAreTheProtocolsHTTPStatuses(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   mcpserver.Status
		want int
	}{
		{name: "ok is 200", in: mcpserver.StatusOK, want: 200},
		{name: "accepted is 202", in: mcpserver.StatusAccepted, want: 202},
		{name: "bad request is 400", in: mcpserver.StatusBadRequest, want: 400},
		{name: "not found is 404", in: mcpserver.StatusNotFound, want: 404},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			code, err := tc.in.Code()
			if err != nil {
				t.Fatalf("Code() error = %v, want nil", err)
			}
			if got, gotErr := code.Int(); gotErr != nil || got != tc.want {
				t.Fatalf("Code().Int() = (%d, %v), want (%d, nil)", got, gotErr, tc.want)
			}
		})
	}
	for _, invalid := range []mcpserver.Status{mcpserver.StatusUnknown, mcpserver.StatusNotFound + 1} {
		if code, gotErr := invalid.Code(); !errors.Is(gotErr, core.ErrMCPServerContract) || code.Validate() == nil {
			t.Fatalf("Status(%d).Code() error = %v, want the contract error and no code", invalid, gotErr)
		}
	}
}

// TestReplyValidateBindsBodyAndFaultToTheOutcome covers each way a reply's
// parts can disagree.
func TestReplyValidateBindsBodyAndFaultToTheOutcome(t *testing.T) {
	t.Parallel()
	body := []byte(`{"jsonrpc":"2.0","id":1,"result":{}}`)
	cases := []struct {
		in      mcpserver.Reply
		wantErr error
		name    string
	}{
		{name: "result with a body is valid", in: mcpserver.Reply{Status: mcpserver.StatusOK, Body: body, Outcome: mcpserver.OutcomeDescribed}},
		{name: "accepted notification without a body is valid", in: mcpserver.Reply{Status: mcpserver.StatusAccepted, Outcome: mcpserver.OutcomeAccepted}},
		{name: "fault with its cause is valid", in: mcpserver.Reply{Status: mcpserver.StatusOK, Body: body, Outcome: mcpserver.OutcomeFaulted, Fault: context.Canceled}},
		{name: "zero reply is refused", in: mcpserver.Reply{}, wantErr: core.ErrMCPServerContract},
		{name: "undeclared status is refused", in: mcpserver.Reply{Body: body, Outcome: mcpserver.OutcomeDescribed}, wantErr: core.ErrMCPServerContract},
		{name: "undeclared outcome is refused", in: mcpserver.Reply{Status: mcpserver.StatusOK, Body: body}, wantErr: core.ErrMCPServerContract},
		{name: "result without a body is refused", in: mcpserver.Reply{Status: mcpserver.StatusOK, Outcome: mcpserver.OutcomeDescribed}, wantErr: core.ErrMCPServerContract},
		{name: "accepted notification with a body is refused", in: mcpserver.Reply{Status: mcpserver.StatusAccepted, Body: body, Outcome: mcpserver.OutcomeAccepted}, wantErr: core.ErrMCPServerContract},
		{name: "accepted outcome under another status is refused", in: mcpserver.Reply{Status: mcpserver.StatusOK, Body: body, Outcome: mcpserver.OutcomeAccepted}, wantErr: core.ErrMCPServerContract},
		{name: "accepted status under another outcome is refused", in: mcpserver.Reply{Status: mcpserver.StatusAccepted, Outcome: mcpserver.OutcomeRefused}, wantErr: core.ErrMCPServerContract},
		{name: "fault without a cause is refused", in: mcpserver.Reply{Status: mcpserver.StatusOK, Body: body, Outcome: mcpserver.OutcomeFaulted}, wantErr: core.ErrMCPServerContract},
		{name: "cause without a fault is refused", in: mcpserver.Reply{Status: mcpserver.StatusOK, Body: body, Outcome: mcpserver.OutcomeCalled, Fault: context.Canceled}, wantErr: core.ErrMCPServerContract},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if gotErr := tc.in.Validate(); !errors.Is(gotErr, tc.wantErr) || (tc.wantErr == nil) != (gotErr == nil) {
				t.Fatalf("Validate() error = %v, want %v", gotErr, tc.wantErr)
			}
		})
	}
}
