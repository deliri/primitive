package mcpserver

import (
	"context"
	"unicode"
	"unicode/utf8"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/jsonio"
)

const (
	// toolNameMaximumBytes is the longest tool name the protocol recommends.
	toolNameMaximumBytes = 128
	// propertyNameMaximumBytes is the longest argument name model providers admit.
	propertyNameMaximumBytes = 64
)

// Effect states what calling a tool can change. The zero value is invalid, so
// every tool declares its effect instead of inheriting the protocol's
// permissive defaults.
type Effect uint8

const (
	// EffectUnknown is the invalid zero value.
	EffectUnknown Effect = iota
	// EffectRead means the tool changes nothing.
	EffectRead
	// EffectAdd means the tool only adds; it never overwrites or removes.
	EffectAdd
	// EffectChange means the tool may overwrite or remove what exists.
	EffectChange
	effectLimit
)

// Validate rejects the zero value and values outside the closed set.
func (e Effect) Validate() error {
	if e == EffectUnknown || e >= effectLimit {
		return core.ErrMCPServerContract
	}
	return nil
}

// IsValid reports whether e is one declared effect.
func (e Effect) IsValid() bool { return e.Validate() == nil }

// OffWireEnum marks Effect as projected to hint booleans, never encoded itself.
func (Effect) OffWireEnum() {}

func (e Effect) String() string {
	if !e.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return [...]string{"", "read", "add", "change"}[e]
}

// PropertyKind is the JSON type of one tool argument.
type PropertyKind uint8

const (
	// PropertyUnknown is the invalid zero value.
	PropertyUnknown PropertyKind = iota
	// PropertyText is a JSON string.
	PropertyText
	// PropertyInteger is a JSON number without a fraction.
	PropertyInteger
	// PropertyBoolean is a JSON true or false.
	PropertyBoolean
	propertyKindLimit
)

// Validate rejects the zero value and values outside the closed set.
func (k PropertyKind) Validate() error {
	if k == PropertyUnknown || k >= propertyKindLimit {
		return core.ErrMCPServerContract
	}
	return nil
}

// IsValid reports whether k is one declared kind.
func (k PropertyKind) IsValid() bool { return k.Validate() == nil }

// OffWireEnum marks PropertyKind as projected to a JSON Schema type name.
func (PropertyKind) OffWireEnum() {}

// String returns the JSON Schema type name published for k.
func (k PropertyKind) String() string {
	if !k.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return [...]string{"", "string", "integer", "boolean"}[k]
}

// Property declares one named argument of a tool. Choices, when present,
// closes a text argument to the listed values.
type Property struct {
	Name        string
	Kind        PropertyKind
	Description string
	Required    bool
	Choices     []string
}

// Validate checks the name grammar, the kind, the description and that
// choices are distinct non-empty text on a text argument.
func (p Property) Validate() error {
	if !admittedName(p.Name, propertyNameMaximumBytes) || !admittedProse(p.Description) {
		return core.ErrMCPServerContract
	}
	if err := p.Kind.Validate(); err != nil {
		return err
	}
	if len(p.Choices) != 0 && p.Kind != PropertyText {
		return core.ErrMCPServerContract
	}
	for index, choice := range p.Choices {
		if !admittedProse(choice) {
			return core.ErrMCPServerContract
		}
		for _, earlier := range p.Choices[:index] {
			if earlier == choice {
				return core.ErrMCPServerContract
			}
		}
	}
	return nil
}

// ToolCall runs one tool. Arguments is one JSON object, borrowed for the call,
// that the application decodes and validates with its own typed contract.
// A refusal the caller can correct is a Failure result. A returned error is
// answered as an internal error and handed back on the Reply, never sent.
type ToolCall func(ctx context.Context, arguments []byte) (ToolResult, error)

// Tool is one action a model may call. Repeatable declares that calling again
// with the same arguments changes nothing more. OpenWorld declares that the
// tool reaches parties outside the application's own records.
type Tool struct {
	Name        string
	Title       string
	Description string
	Effect      Effect
	Repeatable  bool
	OpenWorld   bool
	Properties  []Property
	Call        ToolCall
}

// Validate checks the tool's name grammar, display text, declared effect,
// distinct arguments and the presence of its call.
func (t Tool) Validate() error {
	if !admittedName(t.Name, toolNameMaximumBytes) || !admittedProse(t.Title) || !admittedProse(t.Description) || t.Call == nil {
		return core.ErrMCPServerContract
	}
	if err := t.Effect.Validate(); err != nil {
		return err
	}
	for index, property := range t.Properties {
		if err := property.Validate(); err != nil {
			return err
		}
		for _, earlier := range t.Properties[:index] {
			if earlier.Name == property.Name {
				return core.ErrMCPServerContract
			}
		}
	}
	return nil
}

// ToolResult is what one tool call tells the model. Build it with Text,
// Structured or Failure; the zero value is invalid.
type ToolResult struct {
	text       string
	structured []byte
	failed     bool
}

// Text is a successful result the model reads as prose.
func Text(text string) ToolResult {
	return ToolResult{text: text}
}

// Failure is a refusal the model can read and correct, such as an argument
// outside the admitted range or a record that does not exist.
func Failure(text string) ToolResult {
	return ToolResult{text: text, failed: true}
}

// Structured is a successful result carried as the document's own JSON object,
// published both as structured content and as the same text for clients that
// read only text. A document that does not encode as a JSON object is refused.
func Structured[Document core.ValidatedJSONMarshaler](document Document) (ToolResult, error) {
	if err := document.Validate(); err != nil {
		return ToolResult{}, err
	}
	encoded, err := document.MarshalJSON()
	if err != nil {
		return ToolResult{}, err
	}
	if !isObject(encoded) {
		return ToolResult{}, core.ErrMCPServerContract
	}
	return ToolResult{text: string(encoded), structured: encoded}, nil
}

// Validate rejects the zero value, text that is not valid UTF-8 and a failure
// that also claims structured content.
func (r ToolResult) Validate() error {
	if r.text == "" || !utf8.ValidString(r.text) || (r.failed && r.structured != nil) {
		return core.ErrMCPServerContract
	}
	if r.structured != nil && !isObject(r.structured) {
		return core.ErrMCPServerContract
	}
	return nil
}

// isObject reports whether data is exactly one valid JSON object.
func isObject(data []byte) bool {
	return len(data) != 0 && data[0] == '{' && jsonio.ValidateBytes(data) == nil
}

// admittedName reports whether name is 1 through maximum bytes of ASCII
// letters, digits, underscore, hyphen and dot: the characters the protocol
// admits in a tool name and that travel unencoded in an HTTP header.
func admittedName(name string, maximum int) bool {
	if name == "" || len(name) > maximum {
		return false
	}
	for index := range len(name) {
		character := name[index]
		letter := character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z'
		digit := character >= '0' && character <= '9'
		if !letter && !digit && character != '_' && character != '-' && character != '.' {
			return false
		}
	}
	return true
}

// admittedProse reports whether text is non-empty valid UTF-8 without control
// characters other than a line break or tab.
func admittedProse(text string) bool {
	if text == "" || !utf8.ValidString(text) {
		return false
	}
	for _, character := range text {
		if unicode.IsControl(character) && character != '\n' && character != '\t' {
			return false
		}
	}
	return true
}
