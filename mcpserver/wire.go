package mcpserver

import "encoding/json/jsontext"

// envelope is one JSON-RPC message as a client posts it. A request has an id;
// a notification has none. No other member is admitted.
type envelope struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id"`
	Method  string         `json:"method"`
	Params  jsontext.Value `json:"params"`
}

// parameters holds the request members this package reads. The protocol
// leaves the object open, so members it does not read are ignored.
type parameters struct {
	Meta            parametersMeta `json:"_meta"`
	Name            string         `json:"name"`
	Arguments       jsontext.Value `json:"arguments"`
	Cursor          jsontext.Value `json:"cursor"`
	ProtocolVersion string         `json:"protocolVersion"`
}

// parametersMeta holds the per-request protocol facts of revision 2026-07-28.
type parametersMeta struct {
	ProtocolVersion    string         `json:"io.modelcontextprotocol/protocolVersion"`
	ClientCapabilities jsontext.Value `json:"io.modelcontextprotocol/clientCapabilities"`
}

type wireImplementation struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Version string `json:"version"`
}

// wireToolsCapability is the empty object that declares tools without change
// notifications.
type wireToolsCapability struct{}

type wireCapabilities struct {
	Tools wireToolsCapability `json:"tools"`
}

type wireResultMeta struct {
	ServerInfo wireImplementation `json:"io.modelcontextprotocol/serverInfo"`
}

type wireDiscover struct {
	ResultType        string           `json:"resultType"`
	SupportedVersions []string         `json:"supportedVersions"`
	Capabilities      wireCapabilities `json:"capabilities"`
	Instructions      string           `json:"instructions,omitempty"`
	TTLMs             int64            `json:"ttlMs"`
	CacheScope        string           `json:"cacheScope"`
	Meta              wireResultMeta   `json:"_meta"`
}

type wireInitialize struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    wireCapabilities   `json:"capabilities"`
	ServerInfo      wireImplementation `json:"serverInfo"`
	Instructions    string             `json:"instructions,omitempty"`
}

type wireList struct {
	ResultType string         `json:"resultType"`
	Tools      []wireTool     `json:"tools"`
	TTLMs      int64          `json:"ttlMs"`
	CacheScope string         `json:"cacheScope"`
	Meta       wireResultMeta `json:"_meta"`
}

type wireTool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	InputSchema wireSchema      `json:"inputSchema"`
	Annotations wireAnnotations `json:"annotations"`
}

// wireSchema is a closed JSON Schema object: only declared arguments are
// admitted. Properties is encoded apart so arguments keep their authored order.
type wireSchema struct {
	Type                 string         `json:"type"`
	Properties           jsontext.Value `json:"properties"`
	Required             []string       `json:"required,omitempty"`
	AdditionalProperties bool           `json:"additionalProperties"`
}

type wireProperty struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Enum        []string `json:"enum,omitempty"`
}

type wireAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
	IdempotentHint  bool `json:"idempotentHint"`
	OpenWorldHint   bool `json:"openWorldHint"`
}

type wireCallResult struct {
	ResultType        string         `json:"resultType"`
	Content           []wireText     `json:"content"`
	StructuredContent jsontext.Value `json:"structuredContent,omitzero"`
	IsError           bool           `json:"isError"`
	Meta              wireResultMeta `json:"_meta"`
}

type wireText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// wireUnsupportedVersion is the data of an unsupported-version refusal.
type wireUnsupportedVersion struct {
	Supported []string `json:"supported"`
	Requested string   `json:"requested"`
}
