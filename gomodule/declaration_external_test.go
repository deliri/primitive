package gomodule_test

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/filestore"
	"github.com/deliri/primitive/v2026/gomodule"
)

func TestModuleDeclarationNativeReadPreservesClosureRefusal(t *testing.T) {
	t.Parallel()
	parent, err := core.ParseAbsolutePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	err = filestore.WithScratchScope(t.Context(), filestore.ScratchScopeRequest{
		Parent: parent,
		Use: func(ctx context.Context, root *os.Root) error {
			path, err := core.ParseRelativePath("go.mod")
			if err != nil {
				return err
			}
			temporary, err := core.ParseRelativePath("go.mod.stage")
			if err != nil {
				return err
			}
			location := filestore.Location{Root: root, Path: path}
			if _, err := filestore.Write(ctx, filestore.WriteRequest{
				Location: location, Temporary: temporary, Mode: 0o600, Install: filestore.InstallCreate,
				Source: strings.NewReader("// native source\nmodule example.com/app\n"),
			}); err != nil {
				return err
			}
			var borrowed io.Reader
			result, err := filestore.WithReadScope(ctx, filestore.ReadScopeRequest{
				Location: location,
				Use: func(ctx context.Context, source io.ReadSeeker) error {
					borrowed = source
					got, err := gomodule.ObserveDeclaration(ctx, gomodule.DeclarationRequest{Source: source})
					if err != nil {
						return err
					}
					if got.Presence != gomodule.DeclarationPresent || got.Path.String() != "example.com/app" {
						t.Errorf("native module projection = %+v", got)
					}
					return nil
				},
			})
			if err != nil {
				return err
			}
			if err := errors.Join(result.OperationError(), result.CleanupError()); err != nil {
				return err
			}
			// Deliberately probe the invalid borrowed lifetime after Primitive closes it.
			got, err := gomodule.ObserveDeclaration(ctx, gomodule.DeclarationRequest{Source: borrowed})
			if !errors.Is(err, fs.ErrClosed) || !errors.Is(err, core.ErrGoModuleContract) || got.Validate() == nil {
				t.Errorf("closed native source fabricated an observation: %+v/%v", got, err)
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestModuleDeclarationStreamsIgnoredExtentAndRefusesInvalidIdentity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		refusal  error
		name     string
		source   string
		path     string
		presence gomodule.DeclarationPresence
	}{
		{name: "canonical directive", source: "module example.com/app\n", path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "identity at EOF", source: "module example.com/app", path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "quoted identity", source: "module \"example.com/app\"\n", path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "quoted escape", source: "module \"example.com/\\x61pp\"\n", path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "initial BOM", source: "\uFEFFmodule example.com/app\n", path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "CRLF and tab separator", source: "module\texample.com/app\r\n", path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "comment after identity", source: "module example.com/app // note\n", path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "comment ending at EOF", source: "module example.com/app // note", path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "first declaration owns projection", source: "module example.com/first\nmodule example.com/second\n", path: "example.com/first", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "huge ignored token before declaration", source: strings.Repeat("x", 2<<20) + "\nmodule example.com/app\n", path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "huge comment before declaration", source: "// " + strings.Repeat("x", 2<<20) + "\nmodule example.com/app\n", path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "huge comment after identity", source: "module example.com/app // " + strings.Repeat("x", 2<<20), path: "example.com/app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "empty source reaches EOF", source: "", path: "", presence: gomodule.DeclarationAbsent, refusal: nil},
		{name: "other directive has no identity", source: "go 1.27\n", path: "", presence: gomodule.DeclarationAbsent, refusal: nil},
		{name: "comment is not a directive", source: "// module example.com/app\n", path: "", presence: gomodule.DeclarationAbsent, refusal: nil},
		{name: "foreign keyword is not a directive", source: "modules example.com/app\n", path: "", presence: gomodule.DeclarationAbsent, refusal: nil},
		{name: "missing identity at newline", source: "module\n", path: "", presence: 0, refusal: core.ErrGoModuleContract},
		{name: "missing identity at EOF", source: "module", path: "", presence: 0, refusal: core.ErrGoModuleContract},
		{name: "additional identity is refused", source: "module example.com/app extra\n", path: "", presence: 0, refusal: core.ErrGoModuleContract},
		{name: "unterminated quote is refused", source: "module \"example.com/app\n", path: "", presence: 0, refusal: core.ErrGoModuleContract},
		{name: "invalid quoted escape is refused", source: "module \"example.com/app\\q\"\n", path: "", presence: 0, refusal: core.ErrGoModuleContract},
		{name: "absent quoted identity is refused", source: "module \"\"\n", path: "", presence: 0, refusal: core.ErrGoModuleContract},
		{name: "local module identity is preserved", source: "module app\n", path: "app", presence: gomodule.DeclarationPresent, refusal: nil},
		{name: "path traversal is refused", source: "module example.com/app/../other\n", path: "", presence: 0, refusal: core.ErrGoModuleContract},
		{name: "NUL is refused", source: "module example.com/\x00app\n", path: "", presence: 0, refusal: core.ErrGoModuleContract},
		{name: "malformed UTF8 is refused", source: "module example.com/\xffapp\n", path: "", presence: 0, refusal: core.ErrGoModuleContract},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := gomodule.ObserveDeclaration(t.Context(), gomodule.DeclarationRequest{Source: strings.NewReader(tc.source)})
			if !errors.Is(err, tc.refusal) || got.Path.String() != tc.path || got.Presence != tc.presence {
				t.Fatalf("declaration = %+v, %v; want %q, %v, %v", got, err, tc.path, tc.presence, tc.refusal)
			}
			if err == nil && got.Validate() != nil {
				t.Fatal("successful projection returned an invalid observation")
			}
			if err != nil && got.Validate() == nil {
				t.Fatal("refused projection returned an admitted observation")
			}
		})
	}
}

func TestModuleDeclarationIngressPreservesCancellationAndZeroMeaning(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		ctx    context.Context
		source io.Reader
		cause  error
		name   string
	}{
		{name: "nil reader", ctx: t.Context(), source: nil, cause: core.ErrGoModuleContract},
		{name: "typed nil reader", ctx: t.Context(), source: (*strings.Reader)(nil), cause: core.ErrGoModuleContract},
		{name: "nil context", ctx: nil, source: strings.NewReader(""), cause: core.ErrNilContext},
		{name: "cancelled context", ctx: ctx, source: strings.NewReader("module example.com/app\n"), cause: context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := gomodule.ObserveDeclaration(tc.ctx, gomodule.DeclarationRequest{Source: tc.source})
			if !errors.Is(err, tc.cause) || got.Validate() == nil {
				t.Fatalf("refused ingress = %+v/%v, want %v and invalid zero", got, err, tc.cause)
			}
		})
	}
	for _, presence := range []gomodule.DeclarationPresence{0, 3, 255} {
		if !errors.Is(presence.Validate(), core.ErrGoModuleContract) {
			t.Fatalf("foreign presence %d acquired authority", presence)
		}
	}
	declared, err := gomodule.ObserveDeclaration(t.Context(), gomodule.DeclarationRequest{Source: strings.NewReader("module example.com/app\n")})
	if err != nil {
		t.Fatal(err)
	}
	if err := (gomodule.DeclarationObservation{Presence: gomodule.DeclarationAbsent, Path: declared.Path}).Validate(); !errors.Is(err, core.ErrGoModuleContract) {
		t.Fatalf("absent observation admitted a path: %v", err)
	}
}

func FuzzModuleDeclarationProjectionHasExclusivePresenceAndRefusal(f *testing.F) {
	for mode := range uint8(6) {
		f.Add([]byte("ignored source"), mode)
	}
	f.Fuzz(func(t *testing.T, ignored []byte, mode uint8) {
		prefix := "// " + hex.EncodeToString(ignored) + "\n"
		body := "module example.com/app\n"
		presence := gomodule.DeclarationPresent
		var refusal error
		switch mode % 6 {
		case 1:
			body = "go 1.27\n"
			presence = gomodule.DeclarationAbsent
		case 2:
			body = "module example.com/app extra\n"
			presence, refusal = 0, core.ErrGoModuleContract
		case 3:
			body = "module \"example.com/app\" // observation\n"
		case 4:
			body = "modules example.com/app\n"
			presence = gomodule.DeclarationAbsent
		case 5:
			body = "module example.com/../app\n"
			presence, refusal = 0, core.ErrGoModuleContract
		}
		got, err := gomodule.ObserveDeclaration(t.Context(), gomodule.DeclarationRequest{Source: strings.NewReader(prefix + body)})
		if got.Presence != presence || !errors.Is(err, refusal) {
			t.Fatalf("projection acquired wrong authority: %+v/%v", got, err)
		}
		if presence == gomodule.DeclarationPresent && got.Path.String() != "example.com/app" {
			t.Fatalf("ignored extent changed identity: %v", got)
		}
		if presence != gomodule.DeclarationPresent && got.Path.String() != "" {
			t.Fatalf("absence or refusal fabricated identity: %v", got)
		}
	})
}

func BenchmarkModuleDeclarationIgnoredExtent(b *testing.B) {
	for _, size := range []int{2 << 10, 2 << 20} {
		b.Run(fmt.Sprintf("ignored-bytes-%d", size), func(b *testing.B) {
			source := strings.Repeat("x", size) + "\nmodule example.com/app\n"
			b.ReportAllocs()
			b.SetBytes(int64(len(source)))
			for b.Loop() {
				got, err := gomodule.ObserveDeclaration(b.Context(), gomodule.DeclarationRequest{Source: strings.NewReader(source)})
				if err != nil || got.Path.String() != "example.com/app" {
					b.Fatalf("projection = %+v/%v", got, err)
				}
			}
		})
	}
}
