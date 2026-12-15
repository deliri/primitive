package jsonio_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/jsonio"
)

// The ordered documents moved their Go fields; each twin still declares them in
// wire order and carries no declaration. A door must spell both identically.

type memberOrderPart struct {
	core.JSONMemberOrder `members:"Name,Unit,Size"`
	Unit                 string `json:"unit"`
	Name                 string `json:"name"`
	Size                 int64  `json:"size"`
}

type memberOrderPartTwin struct {
	Name string `json:"name"`
	Unit string `json:"unit"`
	Size int64  `json:"size"`
}

type memberOrderLent struct{ Value uint64 }

type memberOrderLentWire struct {
	Lent uint64 `json:"lent"`
}

type memberOrderDocument struct {
	core.JSONMemberOrder `members:"Zone,Parts,Lent,Alpha"`
	Zone                 string            `json:"zone"`
	Parts                []memberOrderPart `json:"parts"`
	Alpha                uint8             `json:"alpha"`
	Lent                 memberOrderLent   `json:"owner"`
}

func (memberOrderDocument) Validate() error { return nil }

type memberOrderDocumentTwin struct {
	Zone  string                `json:"zone"`
	Parts []memberOrderPartTwin `json:"parts"`
	Lent  memberOrderLent       `json:"owner"`
	Alpha uint8                 `json:"alpha"`
}

func (memberOrderDocumentTwin) Validate() error { return nil }

type memberOrderIncomplete struct {
	core.JSONMemberOrder `members:"Zone"`
	Zone                 string `json:"zone"`
	Alpha                uint8  `json:"alpha"`
}

func (memberOrderIncomplete) Validate() error { return nil }

func memberOrderFixtures() (memberOrderDocument, memberOrderDocumentTwin) {
	return memberOrderDocument{
		Zone:  "zone-a",
		Parts: []memberOrderPart{{Unit: "kg", Name: "first", Size: 2}, {Name: "second", Size: -1}},
		Alpha: 3, Lent: memberOrderLent{Value: 9},
	}, memberOrderDocumentTwin{
		Zone:  "zone-a",
		Parts: []memberOrderPartTwin{{Name: "first", Unit: "kg", Size: 2}, {Name: "second", Size: -1}},
		Lent:  memberOrderLent{Value: 9}, Alpha: 3,
	}
}

func memberOrderLentCodec(t *testing.T) jsonio.NativeCodec {
	t.Helper()
	codec, err := jsonio.ProjectNative(
		func(owner memberOrderLent) (memberOrderLentWire, error) {
			return memberOrderLentWire{Lent: owner.Value}, nil
		},
		func(wire memberOrderLentWire) (memberOrderLent, error) { return memberOrderLent{Value: wire.Lent}, nil },
	)
	if err != nil {
		t.Fatalf("ProjectNative() error = %v, want nil", err)
	}
	return codec
}

func memberOrderTokenDoor[Document core.Validatable](document Document, encode func(context.Context, *jsonio.TokenEncoder, Document) error) ([]byte, error) {
	var out bytes.Buffer
	encoder, err := jsonio.NewTokenEncoder(jsonio.ObjectDestinationRequest{Destination: &out})
	if err != nil {
		return nil, err
	}
	if err := encode(context.Background(), encoder, document); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func memberOrderWritten(write func(*bytes.Buffer) error) ([]byte, error) {
	var out bytes.Buffer
	if err := write(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func memberOrderObjectDoor[Document core.Validatable](document Document) ([]byte, error) {
	var out bytes.Buffer
	encoder, err := jsonio.NewObjectEncoder[Document](jsonio.ObjectDestinationRequest{Destination: &out})
	if err != nil {
		return nil, err
	}
	if err := encoder.Encode(context.Background(), document); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func TestEveryDeclarationOrderDoorWritesTheDeclaredMemberOrderLayerTriad(t *testing.T) {
	t.Parallel()

	ordered, twin := memberOrderFixtures()
	policy := jsonio.OwnedCodecPolicy{Members: jsonio.MembersDeclaredOnly}
	codec := memberOrderLentCodec(t)
	const compact = `{"zone":"zone-a","parts":[{"name":"first","unit":"kg","size":2},{"name":"second","unit":"","size":-1}],"owner":{"Value":9},"alpha":3}`
	cases := []struct {
		name    string
		ordered func() ([]byte, error)
		twin    func() ([]byte, error)
		want    string
	}{
		{
			name:    "MarshalProjection",
			ordered: func() ([]byte, error) { return jsonio.MarshalProjection(ordered, policy) },
			twin:    func() ([]byte, error) { return jsonio.MarshalProjection(twin, policy) },
			want:    compact,
		},
		{
			name:    "MarshalValidated",
			ordered: func() ([]byte, error) { return jsonio.MarshalValidated(ordered, policy) },
			twin:    func() ([]byte, error) { return jsonio.MarshalValidated(twin, policy) },
			want:    compact,
		},
		{
			name:    "MarshalValidatedWith keeps a lent codec ahead of the declared order",
			ordered: func() ([]byte, error) { return jsonio.MarshalValidatedWith(ordered, policy, codec) },
			twin:    func() ([]byte, error) { return jsonio.MarshalValidatedWith(twin, policy, codec) },
			want:    `{"zone":"zone-a","parts":[{"name":"first","unit":"kg","size":2},{"name":"second","unit":"","size":-1}],"owner":{"lent":9},"alpha":3}`,
		},
		{
			name: "WriteValidated",
			ordered: func() ([]byte, error) {
				return memberOrderWritten(func(out *bytes.Buffer) error {
					return jsonio.WriteValidated(context.Background(), out, ordered, policy)
				})
			},
			twin: func() ([]byte, error) {
				return memberOrderWritten(func(out *bytes.Buffer) error { return jsonio.WriteValidated(context.Background(), out, twin, policy) })
			},
		},
		{
			name: "WriteProjection with an indented layout",
			ordered: func() ([]byte, error) {
				return memberOrderWritten(func(out *bytes.Buffer) error {
					return jsonio.WriteProjection(context.Background(), out, ordered, policy, jsonio.LayoutTwoSpaces)
				})
			},
			twin: func() ([]byte, error) {
				return memberOrderWritten(func(out *bytes.Buffer) error {
					return jsonio.WriteProjection(context.Background(), out, twin, policy, jsonio.LayoutTwoSpaces)
				})
			},
		},
		{
			name: "EncodeOwned",
			ordered: func() ([]byte, error) {
				return memberOrderTokenDoor(ordered, func(ctx context.Context, encoder *jsonio.TokenEncoder, document memberOrderDocument) error {
					return jsonio.EncodeOwned(ctx, encoder, document, policy)
				})
			},
			twin: func() ([]byte, error) {
				return memberOrderTokenDoor(twin, func(ctx context.Context, encoder *jsonio.TokenEncoder, document memberOrderDocumentTwin) error {
					return jsonio.EncodeOwned(ctx, encoder, document, policy)
				})
			},
		},
		{
			name:    "EncodeObject",
			ordered: func() ([]byte, error) { return memberOrderTokenDoor(ordered, jsonio.EncodeObject[memberOrderDocument]) },
			twin: func() ([]byte, error) {
				return memberOrderTokenDoor(twin, jsonio.EncodeObject[memberOrderDocumentTwin])
			},
		},
		{
			name:    "ObjectEncoder.Encode",
			ordered: func() ([]byte, error) { return memberOrderObjectDoor(ordered) },
			twin:    func() ([]byte, error) { return memberOrderObjectDoor(twin) },
		},
		{
			name: "WriteCanonicalProjection sorts names and ignores the declaration",
			ordered: func() ([]byte, error) {
				return memberOrderWritten(func(out *bytes.Buffer) error {
					return jsonio.WriteCanonicalProjection(out, ordered.Parts[0], jsonio.OwnedCodecPolicy{Members: jsonio.MembersDeclaredOnly, Root: jsonio.RootOwnedMethods})
				})
			},
			twin: func() ([]byte, error) {
				return memberOrderWritten(func(out *bytes.Buffer) error {
					return jsonio.WriteCanonicalProjection(out, twin.Parts[0], jsonio.OwnedCodecPolicy{Members: jsonio.MembersDeclaredOnly, Root: jsonio.RootOwnedMethods})
				})
			},
			want: `{"name":"first","size":2,"unit":"kg"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			want, err := tc.twin()
			if err != nil || len(want) == 0 {
				t.Fatalf("wire-order twin = %s, %v; want a document and nil", want, err)
			}
			if tc.want != "" && string(want) != tc.want {
				t.Fatalf("wire-order twin = %s, want pinned %s", want, tc.want)
			}
			got, err := tc.ordered()
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("ordered document = %s, %v; want %s, nil", got, err, want)
			}
		})
	}

	t.Run("an incomplete declaration is refused by whole-value and streaming doors", func(t *testing.T) {
		t.Parallel()

		incomplete := memberOrderIncomplete{Zone: "zone-a", Alpha: 3}
		if got, err := jsonio.MarshalProjection(incomplete, policy); !errors.Is(err, core.ErrJSONContract) || got != nil {
			t.Fatalf("MarshalProjection() = %s, %v; want nil, %v", got, err, core.ErrJSONContract)
		}
		if got, err := jsonio.MarshalValidated(incomplete, policy); !errors.Is(err, core.ErrJSONContract) || got != nil {
			t.Fatalf("MarshalValidated() = %s, %v; want nil, %v", got, err, core.ErrJSONContract)
		}
		var out bytes.Buffer
		if err := jsonio.WriteValidated(context.Background(), &out, incomplete, policy); !errors.Is(err, core.ErrJSONContract) {
			t.Fatalf("WriteValidated() error = %v, want %v", err, core.ErrJSONContract)
		}
	})

	t.Run("a cancelled context still stops a declaring document before any member", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var out bytes.Buffer
		if err := jsonio.WriteValidated(ctx, &out, ordered, policy); !errors.Is(err, context.Canceled) || out.Len() != 0 {
			t.Fatalf("WriteValidated(cancelled) = %d bytes, %v; want 0, %v", out.Len(), err, context.Canceled)
		}
	})

	t.Run("the declared order decodes back to the same document in either member order", func(t *testing.T) {
		t.Parallel()

		for _, data := range []string{compact, `{"alpha":3,"owner":{"Value":9},"parts":[{"size":2,"unit":"kg","name":"first"},{"size":-1,"name":"second","unit":""}],"zone":"zone-a"}`} {
			got, err := jsonio.DecodeOwned[memberOrderDocument]([]byte(data), policy)
			if err != nil || got.Zone != ordered.Zone || got.Alpha != ordered.Alpha || got.Lent != ordered.Lent || len(got.Parts) != 2 || got.Parts[0] != ordered.Parts[0] || got.Parts[1] != ordered.Parts[1] {
				t.Fatalf("DecodeOwned(%s) = %+v, %v; want %+v, nil", data, got, err, ordered)
			}
		}
	})
}
