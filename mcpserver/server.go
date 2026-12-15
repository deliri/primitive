package mcpserver

import (
	"bytes"
	"encoding/json/jsontext"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/jsonio"
	"github.com/deliri/primitive/v2026/temporal"
)

const (
	resultTypeComplete   = "complete"
	schemaTypeObject     = "object"
	contentTypeText      = "text"
	cacheScopePublicText = "public"
	cacheScopePrivate    = "private"
)

// CacheScope states who may reuse a discovery or tool-list reply.
type CacheScope uint8

const (
	// CacheScopeUnknown is the invalid zero value.
	CacheScopeUnknown CacheScope = iota
	// CacheScopePublic means the reply is the same for every caller.
	CacheScopePublic
	// CacheScopePrivate means the reply may differ by the caller's credential.
	CacheScopePrivate
	cacheScopeLimit
)

// Validate rejects the zero value and values outside the closed set.
func (s CacheScope) Validate() error {
	if s == CacheScopeUnknown || s >= cacheScopeLimit {
		return core.ErrMCPServerContract
	}
	return nil
}

// IsValid reports whether s is one declared scope.
func (s CacheScope) IsValid() bool { return s.Validate() == nil }

// OffWireEnum marks CacheScope as projected to the protocol's text by String.
func (CacheScope) OffWireEnum() {}

// String returns the protocol's spelling of s.
func (s CacheScope) String() string {
	if !s.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return [...]string{"", cacheScopePublicText, cacheScopePrivate}[s]
}

// Implementation names the server to clients. It is display and diagnostic
// text; the protocol does not verify it.
type Implementation struct {
	Name    string
	Title   string
	Version string
}

// Validate requires all three display facts.
func (i Implementation) Validate() error {
	if !admittedProse(i.Name) || !admittedProse(i.Title) || !admittedProse(i.Version) {
		return core.ErrMCPServerContract
	}
	return nil
}

// Definition is everything a server publishes. Instructions is optional
// guidance for the model. Freshness is how long a client may reuse the
// discovery and tool-list replies; zero means it asks every time.
type Definition struct {
	Implementation Implementation
	Instructions   string
	Tools          []Tool
	Freshness      temporal.Duration
	CacheScope     CacheScope
}

// Validate checks the identity, optional instructions, cache hints and that
// every tool is valid and uniquely named.
func (d Definition) Validate() error {
	if err := d.Implementation.Validate(); err != nil {
		return err
	}
	if d.Instructions != "" && !admittedProse(d.Instructions) {
		return core.ErrMCPServerContract
	}
	if err := d.Freshness.Validate(); err != nil {
		return err
	}
	if err := d.CacheScope.Validate(); err != nil {
		return err
	}
	for index, tool := range d.Tools {
		if err := tool.Validate(); err != nil {
			return err
		}
		for _, earlier := range d.Tools[:index] {
			if earlier.Name == tool.Name {
				return core.ErrMCPServerContract
			}
		}
	}
	return nil
}

// Server answers requests for one validated Definition. Its replies that do
// not depend on the request are encoded once, at construction. The zero
// value answers every request as an internal error.
type Server struct {
	tools          []Tool
	implementation wireImplementation
	discover       []byte
	list           []byte
	initialize     [versionLimit][]byte
}

// NewServer validates definition and encodes its discovery, handshake and
// tool-list results. Tools are listed in the order given.
func NewServer(definition Definition) (Server, error) {
	if err := definition.Validate(); err != nil {
		return Server{}, err
	}
	freshness, err := definition.Freshness.Stdlib()
	if err != nil {
		return Server{}, err
	}
	server := Server{
		tools: append([]Tool(nil), definition.Tools...),
		implementation: wireImplementation{
			Name:    definition.Implementation.Name,
			Title:   definition.Implementation.Title,
			Version: definition.Implementation.Version,
		},
	}
	meta := wireResultMeta{ServerInfo: server.implementation}
	scope := definition.CacheScope.String()
	server.discover, err = jsonio.MarshalProjection(wireDiscover{
		ResultType:        resultTypeComplete,
		SupportedVersions: supportedVersionTexts(),
		Instructions:      definition.Instructions,
		TTLMs:             freshness.Milliseconds(),
		CacheScope:        scope,
		Meta:              meta,
	}, jsonio.OwnedCodecPolicy{})
	if err != nil {
		return Server{}, err
	}
	tools := make([]wireTool, 0, len(definition.Tools))
	for _, tool := range definition.Tools {
		projected, projectErr := projectTool(tool)
		if projectErr != nil {
			return Server{}, projectErr
		}
		tools = append(tools, projected)
	}
	server.list, err = jsonio.MarshalProjection(wireList{
		ResultType: resultTypeComplete,
		Tools:      tools,
		TTLMs:      freshness.Milliseconds(),
		CacheScope: scope,
		Meta:       meta,
	}, jsonio.OwnedCodecPolicy{})
	if err != nil {
		return Server{}, err
	}
	for _, served := range []version{version20250618, version20251125} {
		server.initialize[served], err = jsonio.MarshalProjection(wireInitialize{
			ProtocolVersion: served.text(),
			ServerInfo:      server.implementation,
			Instructions:    definition.Instructions,
		}, jsonio.OwnedCodecPolicy{})
		if err != nil {
			return Server{}, err
		}
	}
	return server, nil
}

// tool returns the tool named name.
func (s Server) tool(name string) (Tool, bool) {
	for _, tool := range s.tools {
		if tool.Name == name {
			return tool, true
		}
	}
	return Tool{}, false
}

// encodeResult projects one validated tool result as a call result.
func (s Server) encodeResult(result ToolResult) ([]byte, error) {
	if err := result.Validate(); err != nil {
		return nil, err
	}
	return jsonio.MarshalProjection(wireCallResult{
		ResultType:        resultTypeComplete,
		Content:           []wireText{{Type: contentTypeText, Text: result.text}},
		StructuredContent: jsontext.Value(result.structured),
		IsError:           result.failed,
		Meta:              wireResultMeta{ServerInfo: s.implementation},
	}, jsonio.OwnedCodecPolicy{})
}

// projectTool builds the published definition of one tool. Arguments keep
// their authored order; every behaviour hint is stated, so no client falls
// back to the protocol's defaults.
func projectTool(tool Tool) (wireTool, error) {
	var properties bytes.Buffer
	encoder := jsontext.NewEncoder(&properties)
	if err := encoder.WriteToken(jsontext.BeginObject); err != nil {
		return wireTool{}, err
	}
	var required []string
	for _, property := range tool.Properties {
		encoded, err := jsonio.MarshalProjection(wireProperty{
			Type:        property.Kind.String(),
			Description: property.Description,
			Enum:        property.Choices,
		}, jsonio.OwnedCodecPolicy{})
		if err != nil {
			return wireTool{}, err
		}
		if err := encoder.WriteToken(jsontext.String(property.Name)); err != nil {
			return wireTool{}, err
		}
		if err := encoder.WriteValue(encoded); err != nil {
			return wireTool{}, err
		}
		if property.Required {
			required = append(required, property.Name)
		}
	}
	if err := encoder.WriteToken(jsontext.EndObject); err != nil {
		return wireTool{}, err
	}
	return wireTool{
		Name:        tool.Name,
		Title:       tool.Title,
		Description: tool.Description,
		InputSchema: wireSchema{
			Type:       schemaTypeObject,
			Properties: jsontext.Value(bytes.TrimSpace(properties.Bytes())),
			Required:   required,
		},
		Annotations: wireAnnotations{
			ReadOnlyHint:    tool.Effect == EffectRead,
			DestructiveHint: tool.Effect == EffectChange,
			IdempotentHint:  tool.Effect == EffectRead || tool.Repeatable,
			OpenWorldHint:   tool.OpenWorld,
		},
	}, nil
}
