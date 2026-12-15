package mcpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/jsonio"
)

const (
	jsonRPCVersion = "2.0"

	methodInitialize = "initialize"
	methodPing       = "ping"
	methodDiscover   = "server/discover"
	methodListTools  = "tools/list"
	methodCallTool   = "tools/call"

	// Header names are in net/http's canonical form; lookups are
	// case-insensitive because http.Header canonicalizes the key.
	headerProtocolVersion = "Mcp-Protocol-Version"
	headerMethod          = "Mcp-Method"
	headerName            = "Mcp-Name"

	// A header value that is not plain visible ASCII travels as Base64 of its
	// UTF-8 bytes between these two markers.
	encodedValuePrefix = "=?base64?"
	encodedValueSuffix = "?="

	emptyObject = "{}"
)

// errorCode is one JSON-RPC error code this package emits. The first five are
// JSON-RPC's own; the last two are allocated by the protocol.
type errorCode uint8

const (
	errorCodeUnknown errorCode = iota
	errorCodeParse
	errorCodeInvalidRequest
	errorCodeMethodNotFound
	errorCodeInvalidParams
	errorCodeInternal
	errorCodeHeaderMismatch
	errorCodeUnsupportedVersion
	errorCodeLimit
)

// object returns the error member for code without data. The numbers and
// their meanings are fixed by JSON-RPC 2.0 and the protocol's allocation.
func (c errorCode) object() string {
	if c >= errorCodeLimit {
		c = errorCodeInternal
	}
	return [...]string{
		`{"code":-32603,"message":"Internal error"}`,
		`{"code":-32700,"message":"Parse error"}`,
		`{"code":-32600,"message":"Invalid request"}`,
		`{"code":-32601,"message":"Method not found"}`,
		`{"code":-32602,"message":"Invalid params"}`,
		`{"code":-32603,"message":"Internal error"}`,
		`{"code":-32020,"message":"Header mismatch"}`,
		`{"code":-32022,"message":"Unsupported protocol version"}`,
	}[c]
}

// Status is the HTTP status of one reply.
type Status uint8

const (
	// StatusUnknown is the invalid zero value.
	StatusUnknown Status = iota
	// StatusOK carries a result or a refusal the protocol answers in-band.
	StatusOK
	// StatusAccepted acknowledges a notification and carries no body.
	StatusAccepted
	// StatusBadRequest carries a refusal of a malformed or mismatched request.
	StatusBadRequest
	// StatusNotFound carries the refusal of a method this server does not
	// implement, for a request of revision 2026-07-28.
	StatusNotFound
	statusLimit
)

// Validate rejects the zero value and values outside the closed set.
func (s Status) Validate() error {
	if s == StatusUnknown || s >= statusLimit {
		return core.ErrMCPServerContract
	}
	return nil
}

// IsValid reports whether s is one declared status.
func (s Status) IsValid() bool { return s.Validate() == nil }

// OffWireEnum marks Status as projected to an HTTP status code, never encoded.
func (Status) OffWireEnum() {}

func (s Status) String() string {
	if !s.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return [...]string{"", "ok", "accepted", "bad request", "not found"}[s]
}

// Code returns the HTTP status code the caller writes.
func (s Status) Code() (core.HTTPStatusCode, error) {
	if err := s.Validate(); err != nil {
		return core.HTTPStatusCode{}, err
	}
	var code core.HTTPStatusCode
	err := code.AdmitInt([...]int{0, http.StatusOK, http.StatusAccepted, http.StatusBadRequest, http.StatusNotFound}[s])
	return code, err
}

// Outcome classifies one reply for the caller's own logging and limits.
type Outcome uint8

const (
	// OutcomeUnknown is the invalid zero value.
	OutcomeUnknown Outcome = iota
	// OutcomeDescribed answered discovery, a handshake, a ping or a tool list.
	OutcomeDescribed
	// OutcomeCalled ran a tool that returned a successful result.
	OutcomeCalled
	// OutcomeToolFailed ran a tool that returned a Failure result.
	OutcomeToolFailed
	// OutcomeAccepted acknowledged a notification.
	OutcomeAccepted
	// OutcomeRefused answered a request the protocol does not admit.
	OutcomeRefused
	// OutcomeFaulted answered an internal error; Reply.Fault holds the cause.
	OutcomeFaulted
	outcomeLimit
)

// Validate rejects the zero value and values outside the closed set.
func (o Outcome) Validate() error {
	if o == OutcomeUnknown || o >= outcomeLimit {
		return core.ErrMCPServerContract
	}
	return nil
}

// IsValid reports whether o is one declared outcome.
func (o Outcome) IsValid() bool { return o.Validate() == nil }

// OffWireEnum marks Outcome as a local classification that is never encoded.
func (Outcome) OffWireEnum() {}

func (o Outcome) String() string {
	if !o.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return [...]string{"", "described", "called", "tool failed", "accepted", "refused", "faulted"}[o]
}

// Reply is the complete answer to one request. Body is one JSON-RPC response
// the caller writes as application/json, or nil when Status is
// StatusAccepted. Fault is set only when Outcome is OutcomeFaulted and is
// never part of Body.
type Reply struct {
	Status  Status
	Body    []byte
	Outcome Outcome
	Fault   error
}

// Validate checks that the status, body and fault agree with the outcome.
func (r Reply) Validate() error {
	if err := errors.Join(r.Status.Validate(), r.Outcome.Validate()); err != nil {
		return err
	}
	if (r.Status == StatusAccepted) != (r.Body == nil) || (r.Outcome == OutcomeAccepted) != (r.Status == StatusAccepted) {
		return core.ErrMCPServerContract
	}
	if (r.Outcome == OutcomeFaulted) != (r.Fault != nil) {
		return core.ErrMCPServerContract
	}
	return nil
}

// Serve answers one POST to the server's endpoint. Header is the request's
// HTTP header and body its complete, caller-bounded content. Every input
// yields a Reply: a malformed, mismatched or unsupported request is refused
// in the protocol's own terms and no tool runs. Ctx reaches the tool's call.
func (s Server) Serve(ctx context.Context, header http.Header, body []byte) Reply {
	if s.list == nil {
		return faulted(nil, core.ErrMCPServerContract)
	}
	if ctx == nil {
		return faulted(nil, core.ErrNilContext)
	}
	if jsonio.ValidateBytes(body) != nil {
		return refused(nil, StatusBadRequest, errorCodeParse)
	}
	request, err := jsonio.DecodeProjection[envelope](body, jsonio.MembersDeclaredOnly)
	if err != nil || request.JSONRPC != jsonRPCVersion || request.Method == "" {
		return refused(nil, StatusBadRequest, errorCodeInvalidRequest)
	}
	if len(request.ID) == 0 {
		return Reply{Status: StatusAccepted, Outcome: OutcomeAccepted}
	}
	if !admittedID(request.ID) {
		return refused(nil, StatusBadRequest, errorCodeInvalidRequest)
	}
	id := []byte(request.ID)
	var params parameters
	if len(request.Params) != 0 {
		if request.Params.Kind() != jsontext.KindBeginObject {
			return refused(id, StatusBadRequest, errorCodeInvalidParams)
		}
		params, err = jsonio.DecodeProjection[parameters](request.Params, jsonio.MembersIgnoreExtra)
		if err != nil {
			return refused(id, StatusBadRequest, errorCodeInvalidParams)
		}
	}
	if request.Method == methodInitialize && params.Meta.ProtocolVersion == "" {
		return s.handshake(id, params)
	}
	if params.Meta.ProtocolVersion != "" {
		return s.serveSelfDescribed(ctx, header, request, params)
	}
	declared, single := headerValue(header, headerProtocolVersion)
	if !single {
		return refused(id, StatusBadRequest, errorCodeHeaderMismatch)
	}
	if declared == "" {
		return s.serveHandshaken(ctx, id, request.Method, params)
	}
	switch served := parseVersion(declared); {
	case served == versionUnknown:
		return unsupported(id, declared)
	case served.handshake():
		return s.serveHandshaken(ctx, id, request.Method, params)
	default:
		// The header names a revision whose requests carry their version in
		// _meta, and this one does not.
		return refused(id, StatusBadRequest, errorCodeInvalidParams)
	}
}

// handshake answers an initialize request with the requested revision when
// it is served, and otherwise with the newest handshake revision, as the
// 2025 revisions require. The client decides whether to continue.
func (s Server) handshake(id []byte, params parameters) Reply {
	if params.ProtocolVersion == "" {
		return refused(id, StatusOK, errorCodeInvalidParams)
	}
	served := parseVersion(params.ProtocolVersion)
	if !served.handshake() {
		// A revision this package does not serve is answered with the
		// latest handshake revision it does.
		served = version20251125
	}
	return described(id, s.initialize[served])
}

// serveSelfDescribed answers a request of revision 2026-07-28: the version in
// the body must equal the header, the mirrored method and tool name must
// equal the body, and the client's capabilities must be present.
func (s Server) serveSelfDescribed(ctx context.Context, header http.Header, request envelope, params parameters) Reply {
	id, method := []byte(request.ID), request.Method
	// A repeated header reads as empty, which no body version equals.
	declared, _ := headerValue(header, headerProtocolVersion)
	if declared != params.Meta.ProtocolVersion {
		return refused(id, StatusBadRequest, errorCodeHeaderMismatch)
	}
	if parseVersion(declared) != version20260728 {
		return unsupported(id, declared)
	}
	if mirrored, single := headerValue(header, headerMethod); !single || mirrored != method {
		return refused(id, StatusBadRequest, errorCodeHeaderMismatch)
	}
	if len(params.Meta.ClientCapabilities) == 0 || params.Meta.ClientCapabilities.Kind() != jsontext.KindBeginObject {
		return refused(id, StatusBadRequest, errorCodeInvalidParams)
	}
	switch method {
	case methodDiscover:
		return described(id, s.discover)
	case methodListTools:
		return s.listTools(id, params)
	case methodCallTool:
		mirrored, single := headerValue(header, headerName)
		name, decoded := decodeHeaderValue(mirrored)
		if !single || !decoded || mirrored == "" || name != params.Name {
			return refused(id, StatusBadRequest, errorCodeHeaderMismatch)
		}
		return s.callTool(ctx, id, params)
	default:
		return refused(id, StatusNotFound, errorCodeMethodNotFound)
	}
}

// serveHandshaken answers a request of the 2025 revisions after their
// handshake. No session is kept, so the handshake itself is not required.
func (s Server) serveHandshaken(ctx context.Context, id []byte, method string, params parameters) Reply {
	switch method {
	case methodPing:
		return described(id, []byte(emptyObject))
	case methodListTools:
		return s.listTools(id, params)
	case methodCallTool:
		return s.callTool(ctx, id, params)
	default:
		return refused(id, StatusOK, errorCodeMethodNotFound)
	}
}

// listTools answers the whole tool list as one page. No cursor is ever
// issued, so any cursor a client presents is not one of this server's.
func (s Server) listTools(id []byte, params parameters) Reply {
	if len(params.Cursor) != 0 {
		return refused(id, StatusOK, errorCodeInvalidParams)
	}
	return described(id, s.list)
}

// callTool runs the named tool with its arguments object. Absent arguments
// are the empty object.
func (s Server) callTool(ctx context.Context, id []byte, params parameters) Reply {
	tool, found := s.tool(params.Name)
	if !found {
		return refused(id, StatusOK, errorCodeInvalidParams)
	}
	arguments := []byte(emptyObject)
	if len(params.Arguments) != 0 {
		if params.Arguments.Kind() != jsontext.KindBeginObject {
			return refused(id, StatusOK, errorCodeInvalidParams)
		}
		arguments = params.Arguments
	}
	result, err := tool.Call(ctx, arguments)
	if err != nil {
		return faulted(id, err)
	}
	encoded, err := s.encodeResult(result)
	if err != nil {
		return faulted(id, err)
	}
	outcome := OutcomeCalled
	if result.failed {
		outcome = OutcomeToolFailed
	}
	return Reply{Status: StatusOK, Body: resultBody(id, encoded), Outcome: outcome}
}

// admittedID reports whether id is a JSON string or a number without a
// fraction or exponent. The protocol admits no other request identifier.
func admittedID(id jsontext.Value) bool {
	switch id.Kind() {
	case jsontext.KindString:
		return true
	case jsontext.KindNumber:
		return !bytes.ContainsAny(id, ".eE")
	default:
		return false
	}
}

// headerValue returns the single value of one header. An absent header is
// the empty value; a header sent more than once is not single.
func headerValue(header http.Header, name string) (string, bool) {
	values := header.Values(name)
	switch len(values) {
	case 0:
		return "", true
	case 1:
		return values[0], true
	default:
		return "", false
	}
}

// decodeHeaderValue returns the text a mirrored header carries. A value
// between the Base64 markers must decode to valid UTF-8; any other value is
// the text itself.
func decodeHeaderValue(value string) (string, bool) {
	if len(value) < len(encodedValuePrefix)+len(encodedValueSuffix) ||
		!strings.HasPrefix(value, encodedValuePrefix) || !strings.HasSuffix(value, encodedValueSuffix) {
		return value, true
	}
	decoded, err := base64.StdEncoding.DecodeString(value[len(encodedValuePrefix) : len(value)-len(encodedValueSuffix)])
	if err != nil || !utf8.Valid(decoded) {
		return "", false
	}
	return string(decoded), true
}

func described(id, result []byte) Reply {
	return Reply{Status: StatusOK, Body: resultBody(id, result), Outcome: OutcomeDescribed}
}

func refused(id []byte, status Status, code errorCode) Reply {
	return Reply{Status: status, Body: errorBody(id, code.object()), Outcome: OutcomeRefused}
}

// unsupported names the revisions this package serves beside the one asked
// for. A requested value that is not valid UTF-8 is reported as empty.
func unsupported(id []byte, requested string) Reply {
	if !utf8.ValidString(requested) {
		requested = ""
	}
	data, err := jsonio.MarshalProjection(wireUnsupportedVersion{Supported: supportedVersionTexts(), Requested: requested}, jsonio.OwnedCodecPolicy{})
	if err != nil {
		return faulted(id, err)
	}
	object := errorCodeUnsupportedVersion.object()
	return Reply{
		Status:  StatusBadRequest,
		Body:    errorBody(id, object[:len(object)-1]+`,"data":`+string(data)+`}`),
		Outcome: OutcomeRefused,
	}
}

// faulted answers an internal error and keeps the cause for the caller.
func faulted(id []byte, cause error) Reply {
	return Reply{Status: StatusOK, Body: errorBody(id, errorCodeInternal.object()), Outcome: OutcomeFaulted, Fault: cause}
}

// resultBody frames one already-encoded result. Id is the request's own
// validated identifier bytes.
func resultBody(id, result []byte) []byte {
	body := make([]byte, 0, len(id)+len(result)+32)
	body = append(body, `{"jsonrpc":"2.0","id":`...)
	body = append(body, id...)
	body = append(body, `,"result":`...)
	body = append(body, result...)
	return append(body, '}')
}

// errorBody frames one error member. A request whose identifier could not be
// read is answered without one.
func errorBody(id []byte, object string) []byte {
	body := make([]byte, 0, len(id)+len(object)+32)
	body = append(body, `{"jsonrpc":"2.0",`...)
	if id != nil {
		body = append(body, `"id":`...)
		body = append(body, id...)
		body = append(body, ',')
	}
	body = append(body, `"error":`...)
	body = append(body, object...)
	return append(body, '}')
}
