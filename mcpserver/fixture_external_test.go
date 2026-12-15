package mcpserver_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/mcpserver"
	"github.com/deliri/primitive/v2026/temporal"
)

// The expected replies below are written from the protocol's published
// shapes, not produced by the package under test.
const (
	wantServerInfo = `{"name":"salon-site","title":"Salon Site","version":"2026.12"}`
	wantMeta       = `"_meta":{"io.modelcontextprotocol/serverInfo":` + wantServerInfo + `}`
	wantReadHints  = `"annotations":{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}`
	wantNoInputs   = `"inputSchema":{"type":"object","properties":{},"additionalProperties":false}`

	wantListResult = `{"resultType":"complete","tools":[` +
		`{"name":"bookings_for_day","title":"Bookings for a day","description":"Lists the bookings on one day.",` +
		`"inputSchema":{"type":"object","properties":{` +
		`"date":{"type":"string","description":"The day as YYYY-MM-DD."},` +
		`"limit":{"type":"integer","description":"The most bookings to return."},` +
		`"include_cancelled":{"type":"boolean","description":"Whether cancelled bookings are listed."},` +
		`"state":{"type":"string","description":"Only bookings in this state.","enum":["booked","cancelled"]}},` +
		`"required":["date"],"additionalProperties":false},` + wantReadHints + `},` +
		`{"name":"cancel_booking","title":"Cancel a booking","description":"Cancels one booking by its reference.",` +
		`"inputSchema":{"type":"object","properties":{"reference":{"type":"string","description":"The booking reference."}},` +
		`"required":["reference"],"additionalProperties":false},` +
		`"annotations":{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":true,"openWorldHint":false}},` +
		`{"name":"send_reminder","title":"Send a reminder","description":"Texts a reminder to the client of one booking.",` +
		wantNoInputs + `,"annotations":{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}},` +
		`{"name":"month_summary","title":"Month summary","description":"Counts the bookings in one month.",` + wantNoInputs + `,` + wantReadHints + `},` +
		`{"name":"blank_result","title":"Blank result","description":"Returns no result.",` + wantNoInputs + `,` + wantReadHints + `},` +
		`{"name":"broken_text","title":"Broken text","description":"Returns text that is not UTF-8.",` + wantNoInputs + `,` + wantReadHints + `}` +
		`],"ttlMs":300000,"cacheScope":"private",` + wantMeta + `}`

	wantDiscoverResult = `{"resultType":"complete","supportedVersions":["2026-07-28","2025-11-25","2025-06-18"],` +
		`"capabilities":{"tools":{}},"instructions":"Times are in the salon timezone.",` +
		`"ttlMs":300000,"cacheScope":"private",` + wantMeta + `}`

	wantParseError         = `{"code":-32700,"message":"Parse error"}`
	wantInvalidRequest     = `{"code":-32600,"message":"Invalid request"}`
	wantMethodNotFound     = `{"code":-32601,"message":"Method not found"}`
	wantInvalidParams      = `{"code":-32602,"message":"Invalid params"}`
	wantInternalError      = `{"code":-32603,"message":"Internal error"}`
	wantHeaderMismatch     = `{"code":-32020,"message":"Header mismatch"}`
	wantSupportedRevisions = `"supported":["2026-07-28","2025-11-25","2025-06-18"]`

	// selfDescribed is the per-request metadata of revision 2026-07-28, as the
	// specification's own examples spell it.
	selfDescribed = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28",` +
		`"io.modelcontextprotocol/clientInfo":{"name":"ExampleClient","version":"1.0.0"},` +
		`"io.modelcontextprotocol/clientCapabilities":{}}`
)

func wantHandshakeResult(revision string) string {
	return `{"protocolVersion":"` + revision + `","capabilities":{"tools":{}},"serverInfo":` + wantServerInfo +
		`,"instructions":"Times are in the salon timezone."}`
}

func wantResultBody(id, result string) string {
	return `{"jsonrpc":"2.0","id":` + id + `,"result":` + result + `}`
}

func wantErrorBody(id, object string) string {
	if id == "" {
		return `{"jsonrpc":"2.0","error":` + object + `}`
	}
	return `{"jsonrpc":"2.0","id":` + id + `,"error":` + object + `}`
}

func wantUnsupportedBody(id, requested string) string {
	return wantErrorBody(id, `{"code":-32022,"message":"Unsupported protocol version","data":{`+wantSupportedRevisions+`,"requested":"`+requested+`"}}`)
}

func wantTextResult(text string, failed bool) string {
	isError := "false"
	if failed {
		isError = "true"
	}
	return `{"resultType":"complete","content":[{"type":"text","text":"` + text + `"}],"isError":` + isError + `,` + wantMeta + `}`
}

// monthSummary is a validated document a tool returns as structured content.
type monthSummary struct {
	bookings int64
}

func (s monthSummary) Validate() error {
	if s.bookings < 0 {
		return core.ErrMCPServerContract
	}
	return nil
}

func (s monthSummary) MarshalJSON() ([]byte, error) {
	return []byte(`{"bookings":` + strconv.FormatInt(s.bookings, 10) + `}`), nil
}

// salonDefinition is the server every Serve test asks. Record receives the
// name and arguments of each tool call the server makes.
func salonDefinition(t testing.TB, record func(tool string, arguments []byte)) mcpserver.Definition {
	t.Helper()
	freshness, err := temporal.DurationFromMinutes(5)
	if err != nil {
		t.Fatalf("DurationFromMinutes(5) error = %v, want nil", err)
	}
	observe := func(name string, result mcpserver.ToolResult, resultErr error) mcpserver.ToolCall {
		return func(_ context.Context, arguments []byte) (mcpserver.ToolResult, error) {
			record(name, arguments)
			return result, resultErr
		}
	}
	summary, err := mcpserver.Structured(monthSummary{bookings: 12})
	if err != nil {
		t.Fatalf("Structured() error = %v, want nil", err)
	}
	return mcpserver.Definition{
		Implementation: mcpserver.Implementation{Name: "salon-site", Title: "Salon Site", Version: "2026.12"},
		Instructions:   "Times are in the salon timezone.",
		Freshness:      freshness,
		CacheScope:     mcpserver.CacheScopePrivate,
		Tools: []mcpserver.Tool{
			{
				Name: "bookings_for_day", Title: "Bookings for a day", Description: "Lists the bookings on one day.",
				Effect: mcpserver.EffectRead,
				Properties: []mcpserver.Property{
					{Name: "date", Kind: mcpserver.PropertyText, Description: "The day as YYYY-MM-DD.", Required: true},
					{Name: "limit", Kind: mcpserver.PropertyInteger, Description: "The most bookings to return."},
					{Name: "include_cancelled", Kind: mcpserver.PropertyBoolean, Description: "Whether cancelled bookings are listed."},
					{Name: "state", Kind: mcpserver.PropertyText, Description: "Only bookings in this state.", Choices: []string{"booked", "cancelled"}},
				},
				Call: observe("bookings_for_day", mcpserver.Text("Two bookings."), nil),
			},
			{
				Name: "cancel_booking", Title: "Cancel a booking", Description: "Cancels one booking by its reference.",
				Effect: mcpserver.EffectChange, Repeatable: true,
				Properties: []mcpserver.Property{{Name: "reference", Kind: mcpserver.PropertyText, Description: "The booking reference.", Required: true}},
				Call:       observe("cancel_booking", mcpserver.Failure("No booking has that reference."), nil),
			},
			{
				Name: "send_reminder", Title: "Send a reminder", Description: "Texts a reminder to the client of one booking.",
				Effect: mcpserver.EffectAdd, OpenWorld: true,
				Call: observe("send_reminder", mcpserver.ToolResult{}, context.DeadlineExceeded),
			},
			{
				Name: "month_summary", Title: "Month summary", Description: "Counts the bookings in one month.",
				Effect: mcpserver.EffectRead,
				Call:   observe("month_summary", summary, nil),
			},
			{
				Name: "blank_result", Title: "Blank result", Description: "Returns no result.",
				Effect: mcpserver.EffectRead,
				Call:   observe("blank_result", mcpserver.ToolResult{}, nil),
			},
			{
				Name: "broken_text", Title: "Broken text", Description: "Returns text that is not UTF-8.",
				Effect: mcpserver.EffectRead,
				Call:   observe("broken_text", mcpserver.Text("\xff"), nil),
			},
		},
	}
}

// post is one request as the transport delivers it: the mirrored header
// values, each possibly absent or repeated, and the body.
type post struct {
	version  []string
	method   []string
	toolName []string
	body     string
}

func (p post) header() http.Header {
	header := http.Header{}
	for _, value := range p.version {
		header.Add("MCP-Protocol-Version", value)
	}
	for _, value := range p.method {
		header.Add("Mcp-Method", value)
	}
	for _, value := range p.toolName {
		header.Add("Mcp-Name", value)
	}
	return header
}
