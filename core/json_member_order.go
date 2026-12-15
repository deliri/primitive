package core

import (
	"encoding"
	jsontext "encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	// jsonMemberOrderTag names the struct tag that lists the Go field names of
	// a declaring struct in the order their JSON members are written.
	jsonMemberOrderTag                 = "members"
	jsonMemberOrderSeparator           = ","
	jsonMemberOrderEmbeddedErrorText   = "json member order must be embedded once, directly in the struct it orders"
	jsonMemberOrderCompositionText     = "json member order admits an embedded struct by value only"
	jsonMemberOrderDeclarationText     = "json member order must name every encoded field exactly once"
	jsonMemberOrderUnknownMemberPrefix = "json member order names an absent or repeated field "
	jsonFieldTag                       = "json"
	jsonFieldOmitted                   = "-"
)

// JSONMemberOrder declares the JSON member order of the struct that embeds it,
// independently of the order of the struct's Go fields. A struct can then lay
// its fields out for memory while every byte it writes stays the same.
//
// Embed it once, directly, and list every encoded Go field name in wire order:
//
//	type Record struct {
//		core.JSONMemberOrder `members:"Kind,Tenant,Revision"`
//		Tenant   string `json:"tenant"`
//		Revision uint64 `json:"revision"`
//		Kind     uint8  `json:"kind"`
//	}
//
// The declaration covers exactly the fields Go's encoder would write: exported
// and not tagged `json:"-"`. An embedded struct that Go inlines contributes its
// promoted fields, each named like any other; its own declaration orders it
// only where it is encoded alone. A missing, repeated or unknown name, a struct
// embedded by pointer, two promoted fields of one name, or an order inherited
// through an embedded struct is refused with ErrJSONContract when the value is
// encoded; nothing is guessed. Field tags keep their meaning, so names,
// omission and formats are unchanged.
//
// Go's own encoder does not read the declaration. It takes effect only at an
// encoder configured with JSONMemberOrderMarshalers, which every declaration
// order door in this repository is. A type that owns MarshalJSON, MarshalJSONTo,
// MarshalText or AppendText keeps its own codec. Decoding is unaffected.
type JSONMemberOrder struct{}

func (JSONMemberOrder) jsonMemberOrder() {}

// jsonMemberOrdered is sealed: only a struct that embeds JSONMemberOrder has it.
type jsonMemberOrdered interface{ jsonMemberOrder() }

// jsonMemberOrderPlan is the immutable encoding decision for one struct type.
type jsonMemberOrderPlan struct {
	err        error
	projection reflect.Type
	fields     [][]int
	owned      bool
}

var (
	jsonMemberOrderType = reflect.TypeFor[JSONMemberOrder]()
	// jsonMemberOrderPlans holds one derived plan per declaring struct type.
	// Go's encoder caches its own field analysis per type in the same way.
	jsonMemberOrderPlans      sync.Map
	jsonMemberOrderMarshalers = jsonv2.MarshalToFunc(marshalJSONMemberOrder)
	jsonMemberOrderOption     = jsonv2.WithMarshalers(jsonMemberOrderMarshalers)
)

// JSONMemberOrderMarshalers returns the encoder hook that writes a declaring
// struct's members in its declared order. The hook is stateless and shared, so
// Go's per-hook type cache survives across encoders. A caller that encodes
// with Go's encoder directly passes it through json.WithMarshalers.
// Source: https://pkg.go.dev/encoding/json/v2#MarshalToFunc
func JSONMemberOrderMarshalers() *jsonv2.Marshalers { return jsonMemberOrderMarshalers }

func marshalJSONMemberOrder(encoder *jsontext.Encoder, value jsonMemberOrdered) error {
	observed := reflect.ValueOf(value)
	for observed.Kind() == reflect.Pointer {
		if observed.IsNil() {
			return errors.ErrUnsupported
		}
		observed = observed.Elem()
	}
	if observed.Kind() != reflect.Struct || observed.Type() == jsonMemberOrderType {
		return errors.ErrUnsupported
	}
	plan := jsonMemberOrderPlanFor(observed.Type())
	if plan.err != nil {
		return plan.err
	}
	if plan.owned {
		return errors.ErrUnsupported
	}
	ordered := reflect.New(plan.projection)
	for position, index := range plan.fields {
		ordered.Elem().Field(position).Set(observed.FieldByIndex(index))
	}
	return jsonv2.MarshalEncode(encoder, ordered.Interface())
}

func jsonMemberOrderPlanFor(owner reflect.Type) *jsonMemberOrderPlan {
	if cached, found := jsonMemberOrderPlans.Load(owner); found {
		if plan, typed := cached.(*jsonMemberOrderPlan); typed {
			return plan
		}
	}
	plan := newJSONMemberOrderPlan(owner)
	jsonMemberOrderPlans.Store(owner, plan)
	return plan
}

func newJSONMemberOrderPlan(owner reflect.Type) *jsonMemberOrderPlan {
	if jsonMemberOrderOwnedCodec(owner) {
		return &jsonMemberOrderPlan{owned: true}
	}
	declaration, encoded, err := jsonMemberOrderFields(owner)
	if err != nil {
		return &jsonMemberOrderPlan{err: errors.Join(ErrJSONContract, err)}
	}
	var names []string
	if declaration != "" {
		names = strings.Split(declaration, jsonMemberOrderSeparator)
	}
	if len(names) != len(encoded) {
		return &jsonMemberOrderPlan{err: errors.Join(ErrJSONContract, errors.New(jsonMemberOrderDeclarationText))}
	}
	plan := &jsonMemberOrderPlan{fields: make([][]int, 0, len(names))}
	projection := make([]reflect.StructField, 0, len(names))
	taken := make([]bool, len(encoded))
	for _, name := range names {
		// A repeated name finds its field already taken, so two promoted
		// fields of one name can never both be placed.
		position := slices.IndexFunc(encoded, func(field reflect.StructField) bool { return field.Name == name })
		if position < 0 || taken[position] {
			return &jsonMemberOrderPlan{err: errors.Join(ErrJSONContract, errors.New(jsonMemberOrderUnknownMemberPrefix+strconv.Quote(name)))}
		}
		taken[position] = true
		field := encoded[position]
		projection = append(projection, reflect.StructField{Name: field.Name, Type: field.Type, Tag: field.Tag})
		plan.fields = append(plan.fields, field.Index)
	}
	plan.projection = reflect.StructOf(projection)
	return plan
}

// jsonMemberOrderFields returns the declaration and the fields Go would encode,
// each with its index path from the declaring struct.
func jsonMemberOrderFields(owner reflect.Type) (string, []reflect.StructField, error) {
	declaration, declared := "", false
	encoded := make([]reflect.StructField, 0, owner.NumField())
	for index := range owner.NumField() {
		field := owner.Field(index)
		if field.Type == jsonMemberOrderType {
			if declared || !field.Anonymous {
				return "", nil, errors.New(jsonMemberOrderEmbeddedErrorText)
			}
			declaration, declared = field.Tag.Get(jsonMemberOrderTag), true
			continue
		}
		var err error
		if encoded, err = appendJSONMemberOrderFields(encoded, field, nil); err != nil {
			return "", nil, err
		}
	}
	if !declared {
		return "", nil, errors.New(jsonMemberOrderEmbeddedErrorText)
	}
	return declaration, encoded, nil
}

// appendJSONMemberOrderFields appends what Go's encoder writes for one field:
// the field itself, or the promoted fields of an embedded struct it inlines.
func appendJSONMemberOrderFields(encoded []reflect.StructField, field reflect.StructField, embedding []int) ([]reflect.StructField, error) {
	tag := field.Tag.Get(jsonFieldTag)
	if tag == jsonFieldOmitted {
		return encoded, nil
	}
	field.Index = append(slices.Clone(embedding), field.Index...)
	// Go inlines an embedded struct unless its tag gives it a member name.
	if name, _, _ := strings.Cut(tag, jsonMemberOrderSeparator); field.Anonymous && name == "" {
		switch field.Type.Kind() {
		case reflect.Pointer:
			return nil, errors.New(jsonMemberOrderCompositionText)
		case reflect.Struct:
			for index := range field.Type.NumField() {
				// An inlined struct's own declaration promotes nothing: it
				// orders that struct only where it is encoded alone.
				var err error
				if encoded, err = appendJSONMemberOrderFields(encoded, field.Type.Field(index), field.Index); err != nil {
					return nil, err
				}
			}
			return encoded, nil
		}
	}
	if field.IsExported() {
		encoded = append(encoded, field)
	}
	return encoded, nil
}

// jsonMemberOrderOwnedCodec reports whether the type or its pointer owns an
// encoding method that Go's encoder would call in place of its field codec.
func jsonMemberOrderOwnedCodec(owner reflect.Type) bool {
	for _, candidate := range [...]reflect.Type{owner, reflect.PointerTo(owner)} {
		for _, hook := range [...]reflect.Type{
			reflect.TypeFor[jsonv2.Marshaler](), reflect.TypeFor[jsonv2.MarshalerTo](),
			reflect.TypeFor[encoding.TextMarshaler](), reflect.TypeFor[encoding.TextAppender](),
		} {
			if candidate.Implements(hook) {
				return true
			}
		}
	}
	return false
}
