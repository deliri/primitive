package mcpserver

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

var (
	_ core.Validatable = Property{}
	_ core.Validatable = Tool{}
	_ core.Validatable = ToolResult{}
	_ core.Validatable = Implementation{}
	_ core.Validatable = Definition{}
	_ core.Validatable = Reply{}
)

// TestProductionStructInventory classifies every production struct by its
// role, so a new data carrier cannot compile unreviewed.
func TestProductionStructInventory(t *testing.T) {
	t.Parallel()
	want := []string{
		// Caller-authored definitions, validated before a Server exists.
		"Definition", "Implementation", "Property", "Tool",
		// Sealed values this package constructs: the encoded server, one tool
		// result and one complete answer.
		"Reply", "Server", "ToolResult",
		// Receive-only wire documents admitted from a client.
		"envelope", "parameters", "parametersMeta",
		// Emit-only wire projections of replies.
		"wireAnnotations", "wireCallResult", "wireCapabilities", "wireDiscover",
		"wireImplementation", "wireInitialize", "wireList", "wireProperty",
		"wireResultMeta", "wireSchema", "wireText", "wireTool",
		"wireToolsCapability", "wireUnsupportedVersion",
	}
	slices.Sort(want)
	var got []string
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir error = %v, want nil", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("ParseFile(%q) error = %v, want nil", name, err)
		}
		for _, declaration := range file.Decls {
			decl, ok := declaration.(*ast.GenDecl)
			if !ok || decl.Tok != token.TYPE {
				continue
			}
			for _, spec := range decl.Specs {
				typ := spec.(*ast.TypeSpec)
				if _, ok := typ.Type.(*ast.StructType); ok {
					got = append(got, typ.Name.Name)
				}
			}
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("production structs = %v, want classified %v", got, want)
	}
}

// TestServedVersionsRoundTripTheirText exhausts the closed revision domain:
// each served revision parses back from its own text, and nothing else does.
func TestServedVersionsRoundTripTheirText(t *testing.T) {
	t.Parallel()
	for candidate := versionUnknown + 1; candidate < versionLimit; candidate++ {
		if got := parseVersion(candidate.text()); got != candidate {
			t.Fatalf("parseVersion(%q) = %d, want %d", candidate.text(), got, candidate)
		}
	}
	for _, text := range []string{"", "2026-07-2", "2026-07-28 ", " 2025-11-25", "2025-03-26", "2024-11-05", "draft", "2026-07-29"} {
		if got := parseVersion(text); got != versionUnknown {
			t.Fatalf("parseVersion(%q) = %d, want unknown", text, got)
		}
	}
	if got := versionLimit.text(); got != "" {
		t.Fatalf("versionLimit.text() = %q, want empty", got)
	}
	gotSupported := supportedVersionTexts()
	wantSupported := []string{"2026-07-28", "2025-11-25", "2025-06-18"}
	if !slices.Equal(gotSupported, wantSupported) {
		t.Fatalf("supportedVersionTexts() = %v, want newest first %v", gotSupported, wantSupported)
	}
	gotHandshake := [versionLimit]bool{versionUnknown.handshake(), version20250618.handshake(), version20251125.handshake(), version20260728.handshake()}
	wantHandshake := [versionLimit]bool{false, true, true, false}
	if gotHandshake != wantHandshake {
		t.Fatalf("handshake() by revision = %v, want %v", gotHandshake, wantHandshake)
	}
}

// TestErrorObjectsCarryTheAllocatedCodes pins each emitted code to the number
// JSON-RPC 2.0 or the protocol allocates for it.
func TestErrorObjectsCarryTheAllocatedCodes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		want string
		code errorCode
	}{
		{name: "parse error is JSON-RPC -32700", code: errorCodeParse, want: `{"code":-32700,"message":"Parse error"}`},
		{name: "invalid request is JSON-RPC -32600", code: errorCodeInvalidRequest, want: `{"code":-32600,"message":"Invalid request"}`},
		{name: "method not found is JSON-RPC -32601", code: errorCodeMethodNotFound, want: `{"code":-32601,"message":"Method not found"}`},
		{name: "invalid params is JSON-RPC -32602", code: errorCodeInvalidParams, want: `{"code":-32602,"message":"Invalid params"}`},
		{name: "internal error is JSON-RPC -32603", code: errorCodeInternal, want: `{"code":-32603,"message":"Internal error"}`},
		{name: "header mismatch is protocol -32020", code: errorCodeHeaderMismatch, want: `{"code":-32020,"message":"Header mismatch"}`},
		{name: "unsupported version is protocol -32022", code: errorCodeUnsupportedVersion, want: `{"code":-32022,"message":"Unsupported protocol version"}`},
		{name: "zero code falls back to internal error", code: errorCodeUnknown, want: `{"code":-32603,"message":"Internal error"}`},
		{name: "code past the closed set falls back to internal error", code: errorCodeLimit, want: `{"code":-32603,"message":"Internal error"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.code.object(); got != tc.want {
				t.Fatalf("object() = %s, want %s", got, tc.want)
			}
		})
	}
}
