package keygen

import (
	"embed"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/deliri/primitive/v2026/core"
)

type (
	operationRequest[T any]  struct{}
	capabilityWrapper[T any] struct{}
)

// keygenContractInventory classifies every production struct by its actual
// data-flow role. OpenSSH framing is transient native execution; persistence
// remains owned by the caller.
type keygenContractInventory struct {
	OAuthBrowserProof       capabilityWrapper[OAuthBrowserProof]
	PublicKeyHexReadRequest operationRequest[PublicKeyHexReadRequest]
	EntropyReader           capabilityWrapper[EntropyReader]
	SecretRequest           operationRequest[SecretRequest]
	RandomTokenRequest      operationRequest[RandomTokenRequest]
	SigningKey              capabilityWrapper[SigningKey]
	Token                   capabilityWrapper[Token]
	OpenSSHReadRequest      operationRequest[OpenSSHReadRequest]
	OpenSSHWriteRequest     operationRequest[OpenSSHWriteRequest]
	keyStream               capabilityWrapper[keyStream]
	keyPEMBody              capabilityWrapper[keyPEMBody]
	keyPEMLines             capabilityWrapper[keyPEMLines]
}

var _ = keygenContractInventory{}

//go:embed *.go
var keygenSources embed.FS

func TestKeygenProductionStructsHaveCompilerVisibleDataFlowRoles(t *testing.T) {
	t.Parallel()

	gotScan, gotErr := scanKeygenArchitecture(keygenSources)
	if gotErr != nil {
		t.Fatalf("scanKeygenArchitecture() error = %v, want nil", gotErr)
	}
	wantClassified, gotClassifiedErr := classifiedKeygenStructs()
	if gotClassifiedErr != nil {
		t.Fatalf("classifiedKeygenStructs() error = %v, want nil", gotClassifiedErr)
	}
	if !slices.Equal(gotScan.structs, wantClassified) {
		t.Fatalf("Keygen production structs = %q, want classified %q", gotScan.structs, wantClassified)
	}
}

func TestKeygenExactPublicSurfaceFieldsAndNoAliases(t *testing.T) {
	t.Parallel()

	gotScan, gotErr := scanKeygenArchitecture(keygenSources)
	if gotErr != nil {
		t.Fatalf("scanKeygenArchitecture() error = %v, want nil", gotErr)
	}
	wantSurface := []string{
		"type OAuthBrowserProof",
		"func GenerateOAuthBrowserProof",
		"method OAuthBrowserProof.Validate",
		"method OAuthBrowserProof.Format",
		"const OpenSSHPrivateKeyLabel",
		"func ReadOpenSSH",
		"func ReadPublicKeyHex",
		"type PublicKeyHexReadRequest",
		"method PublicKeyHexReadRequest.Validate",
		"func WriteOpenSSH",
		"method PEMLabel.Validate",
		"method PEMLabel.String",
		"method OpenSSHReadRequest.Validate",
		"method OpenSSHWriteRequest.Validate",
		"type PEMLabel",
		"type OpenSSHReadRequest",
		"type OpenSSHWriteRequest",
		"const RandomTokenMaximumBytes",
		"const SeedSize",
		"func AdoptPrivateKey",
		"func AdoptSigningKey",
		"func GenerateSecret",
		"func GenerateSigningKey",
		"func NewEntropyReader",
		"func RandomToken",
		"func RandomUint64",
		"method EntropyReader.Read",
		"method EntropyReader.Validate",
		"method RandomTokenRequest.Validate",
		"method SecretRequest.Validate",
		"method SigningKey.Destroy",
		"method SigningKey.Format",
		"method SigningKey.PrivateKey",
		"method SigningKey.PublicKey",
		"method SigningKey.Seed",
		"method SigningKey.Validate",
		"method Token.Bytes",
		"method Token.Validate",
		"type EntropyReader",
		"type RandomTokenRequest",
		"type SecretRequest",
		"type SigningKey",
		"type Token",
	}
	slices.Sort(wantSurface)
	wantFields := []string{"OAuthBrowserProof.Nonce", "OAuthBrowserProof.State", "OAuthBrowserProof.Verifier", "OpenSSHReadRequest.AdditionalLabel", "OpenSSHReadRequest.Source", "OpenSSHWriteRequest.Comment", "OpenSSHWriteRequest.Destination", "OpenSSHWriteRequest.Key", "OpenSSHWriteRequest.Label", "PublicKeyHexReadRequest.Source", "RandomTokenRequest.Size", "SecretRequest.Size"}
	if !slices.Equal(gotScan.surface, wantSurface) {
		t.Fatalf("Keygen public surface = %q, want %q", gotScan.surface, wantSurface)
	}
	if !slices.Equal(gotScan.exportedFields, wantFields) {
		t.Fatalf("Keygen exported struct fields = %q, want %q", gotScan.exportedFields, wantFields)
	}
	if len(gotScan.aliases) != 0 {
		t.Fatalf("Keygen production type aliases = %q, want none", gotScan.aliases)
	}
}

func TestKeygenProductionImportsStayOnExactStandardLibraryAndCoreSubstrate(t *testing.T) {
	t.Parallel()

	gotScan, gotErr := scanKeygenArchitecture(keygenSources)
	if gotErr != nil {
		t.Fatalf("scanKeygenArchitecture() error = %v, want nil", gotErr)
	}
	wantImports := []string{
		"bufio",
		"bytes",
		"context",
		"crypto/ed25519",
		"crypto/rand",
		"crypto/subtle",
		"encoding/base64",
		"encoding/binary",
		"errors",
		"fmt",
		"github.com/deliri/primitive/v2026/core",
		"io",
		"math",
		"unicode",
	}
	if !slices.Equal(gotScan.imports, wantImports) {
		t.Fatalf("Keygen production imports = %q, want %q", gotScan.imports, wantImports)
	}
	if len(gotScan.importAliases) != 0 {
		t.Fatalf("Keygen production import aliases = %q, want none", gotScan.importAliases)
	}
}

func TestKeygenUsesGoProductionEntropyEffects(t *testing.T) {
	t.Parallel()

	gotScan, gotErr := scanKeygenArchitecture(keygenSources)
	if gotErr != nil {
		t.Fatalf("scanKeygenArchitecture() error = %v, want nil", gotErr)
	}
	wantSelectors := []string{
		"entropy_reader.go:rand.Read",
		"random.go:rand.Read",
		"random.go:rand.Read",
		"secret.go:rand.Read",
		"signing.go:ed25519.GenerateKey",
		"signing.go:ed25519.NewKeyFromSeed",
		"signing.go:ed25519.NewKeyFromSeed",
		"signing.go:ed25519.NewKeyFromSeed",
		"signing.go:subtle.ConstantTimeCompare",
	}
	if !slices.Equal(gotScan.cryptographicSelectors, wantSelectors) {
		t.Fatalf("Keygen cryptographic selectors = %q, want %q", gotScan.cryptographicSelectors, wantSelectors)
	}
	if len(gotScan.globalRandomSelectors) != 0 {
		t.Fatalf("Keygen mutable global random selectors = %q, want none", gotScan.globalRandomSelectors)
	}
}

func TestKeygenProductionOwnsNoMapBasedProtocolOrState(t *testing.T) {
	t.Parallel()

	gotScan, gotErr := scanKeygenArchitecture(keygenSources)
	if gotErr != nil {
		t.Fatalf("scanKeygenArchitecture() error = %v, want nil", gotErr)
	}
	if len(gotScan.maps) != 0 {
		t.Fatalf("Keygen production map types = %q, want none", gotScan.maps)
	}
}

func TestKeygenProductionDeclaresNoSecretContentPredicate(t *testing.T) {
	t.Parallel()

	gotScan, gotErr := scanKeygenArchitecture(keygenSources)
	if gotErr != nil {
		t.Fatalf("scanKeygenArchitecture() error = %v, want nil", gotErr)
	}
	if len(gotScan.bytePredicates) != 0 {
		t.Fatalf(
			"Keygen production byte-slice predicates = %q, want none; Core owns secret-content rejection",
			gotScan.bytePredicates,
		)
	}
}

func TestKeygenArchitectureMatcherClassifiesSyntheticBoundaries(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		code string
		want keygenArchitectureScan
	}{
		{
			name: "exported function enters public surface",
			code: "package synthetic\nfunc Generate() {}\n",
			want: keygenArchitectureScan{surface: []string{"func Generate"}},
		},
		{
			name: "private function stays outside public surface",
			code: "package synthetic\nfunc generate() {}\n",
		},
		{
			name: "exported value receiver method enters public surface",
			code: "package synthetic\ntype Request struct{}\nfunc (Request) Validate() {}\n",
			want: keygenArchitectureScan{
				structs: []string{"Request"},
				surface: []string{"method Request.Validate", "type Request"},
			},
		},
		{
			name: "exported pointer receiver method enters public surface",
			code: "package synthetic\ntype Request struct{}\nfunc (*Request) Destroy() {}\n",
			want: keygenArchitectureScan{
				structs: []string{"Request"},
				surface: []string{"method Request.Destroy", "type Request"},
			},
		},
		{
			name: "method on private receiver stays outside public surface",
			code: "package synthetic\ntype request struct{}\nfunc (request) Validate() {}\n",
			want: keygenArchitectureScan{structs: []string{"request"}},
		},
		{
			name: "locally named struct cannot evade data-flow classification",
			code: "package synthetic\ntype base struct{ Size uint64 }; type wrapped base\n",
			want: keygenArchitectureScan{structs: []string{"base", "wrapped"}, exportedFields: []string{"base.Size", "wrapped.Size"}},
		},
		{
			name: "generic struct projection cannot evade classification",
			code: "package synthetic\ntype base[T any] struct{ Value T }; type wrapped base[uint64]\n",
			want: keygenArchitectureScan{structs: []string{"base", "wrapped"}, exportedFields: []string{"base.Value", "wrapped.Value"}},
		},
		{
			name: "cyclic invalid declarations terminate the syntax scan",
			code: "package synthetic\ntype first second; type second first\n",
		},
		{
			name: "exported nominal type enters public surface",
			code: "package synthetic\ntype Kind uint8\n",
			want: keygenArchitectureScan{surface: []string{"type Kind"}},
		},
		{
			name: "exported alias is classified and enters public surface",
			code: "package synthetic\ntype Alias = uint8\n",
			want: keygenArchitectureScan{
				surface: []string{"type Alias"},
				aliases: []string{"Alias"},
			},
		},
		{
			name: "private alias is still classified as forbidden structure",
			code: "package synthetic\ntype alias = uint8\n",
			want: keygenArchitectureScan{aliases: []string{"alias"}},
		},
		{
			name: "exported constant enters public surface",
			code: "package synthetic\nconst Maximum = 1\n",
			want: keygenArchitectureScan{surface: []string{"const Maximum"}},
		},
		{
			name: "exported variable enters public surface",
			code: "package synthetic\nvar Provider = 1\n",
			want: keygenArchitectureScan{surface: []string{"var Provider"}},
		},
		{
			name: "exported struct field is inventoried",
			code: "package synthetic\ntype Request struct{ Size uint64 }\n",
			want: keygenArchitectureScan{
				structs:        []string{"Request"},
				surface:        []string{"type Request"},
				exportedFields: []string{"Request.Size"},
			},
		},
		{
			name: "private struct field stays outside exported field inventory",
			code: "package synthetic\ntype request struct{ size uint64 }\n",
			want: keygenArchitectureScan{structs: []string{"request"}},
		},
		{
			name: "ordinary import enters exact import inventory",
			code: "package synthetic\nimport \"crypto/rand\"\n",
			want: keygenArchitectureScan{imports: []string{"crypto/rand"}},
		},
		{
			name: "named import alias enters alias inventory",
			code: "package synthetic\nimport entropy \"crypto/rand\"\n",
			want: keygenArchitectureScan{
				imports:       []string{"crypto/rand"},
				importAliases: []string{"entropy=crypto/rand"},
			},
		},
		{
			name: "dot import enters alias inventory",
			code: "package synthetic\nimport . \"crypto/rand\"\n",
			want: keygenArchitectureScan{
				imports:       []string{"crypto/rand"},
				importAliases: []string{".=crypto/rand"},
			},
		},
		{
			name: "standard random read call enters effect inventory",
			code: "package synthetic\nimport \"crypto/rand\"\nfunc generate(b []byte) { _, _ = rand.Read(b) }\n",
			want: keygenArchitectureScan{
				imports:                []string{"crypto/rand"},
				cryptographicSelectors: []string{"synthetic.go:rand.Read"},
			},
		},
		{
			name: "aliased random read call enters effect inventory",
			code: "package synthetic\nimport entropy \"crypto/rand\"\nfunc generate(b []byte) { _, _ = entropy.Read(b) }\n",
			want: keygenArchitectureScan{
				imports:                []string{"crypto/rand"},
				importAliases:          []string{"entropy=crypto/rand"},
				cryptographicSelectors: []string{"synthetic.go:entropy.Read"},
			},
		},
		{
			name: "mutable random Reader reference enters global inventory but not call inventory",
			code: "package synthetic\nimport entropy \"crypto/rand\"\nfunc generate() { _ = entropy.Reader }\n",
			want: keygenArchitectureScan{
				imports:               []string{"crypto/rand"},
				importAliases:         []string{"entropy=crypto/rand"},
				globalRandomSelectors: []string{"synthetic.go:entropy.Reader"},
			},
		},
		{
			name: "Ed25519 generation call enters effect inventory",
			code: "package synthetic\nimport \"crypto/ed25519\"\nfunc generate() { _, _, _ = ed25519.GenerateKey(nil) }\n",
			want: keygenArchitectureScan{
				imports:                []string{"crypto/ed25519"},
				cryptographicSelectors: []string{"synthetic.go:ed25519.GenerateKey"},
			},
		},
		{
			name: "parentheses cannot hide a Go entropy call",
			code: "package synthetic\nimport \"crypto/rand\"\nfunc draw(b []byte) { _, _ = (rand.Read)(b) }\n",
			want: keygenArchitectureScan{imports: []string{"crypto/rand"}, cryptographicSelectors: []string{"synthetic.go:rand.Read"}},
		},
		{
			name: "cryptographic selector reference is not misclassified as a call",
			code: "package synthetic\nimport \"crypto/ed25519\"\nfunc generate() { _ = ed25519.GenerateKey }\n",
			want: keygenArchitectureScan{imports: []string{"crypto/ed25519"}},
		},
		{
			name: "map field enters forbidden map inventory",
			code: "package synthetic\ntype request struct{ values map[string]string }\n",
			want: keygenArchitectureScan{
				structs: []string{"request"},
				maps:    []string{"synthetic.go"},
			},
		},
		{
			name: "two map types preserve nonvacuous occurrence count",
			code: "package synthetic\nvar first map[string]string\nvar second map[uint8]uint8\n",
			want: keygenArchitectureScan{
				maps: []string{"synthetic.go", "synthetic.go"},
			},
		},
		{
			name: "renamed byte-slice predicate enters secret-content inventory",
			code: "package synthetic\nfunc locallyClassify(value []byte) bool { return len(value) == 0 }\n",
			want: keygenArchitectureScan{
				bytePredicates: []string{"synthetic.go:locallyClassify"},
			},
		},
		{
			name: "uint8 spelling of byte-slice predicate enters secret-content inventory",
			code: "package synthetic\nfunc locallyClassify(value []uint8) bool { return len(value) == 0 }\n",
			want: keygenArchitectureScan{
				bytePredicates: []string{"synthetic.go:locallyClassify"},
			},
		},
		{
			name: "byte-slice transformer is not a content predicate",
			code: "package synthetic\nfunc copyValue(value []byte) []byte { return append([]byte(nil), value...) }\n",
		},
		{
			name: "string predicate is not a secret-byte predicate",
			code: "package synthetic\nfunc empty(value string) bool { return value == \"\" }\n",
		},
		{
			name: "two-byte-slice relation is not a unary content rule",
			code: "package synthetic\nfunc equal(left, right []byte) bool { return len(left) == len(right) }\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			source := fstest.MapFS{"synthetic.go": &fstest.MapFile{Data: []byte(tc.code)}}
			got, gotErr := scanKeygenArchitecture(source)
			if gotErr != nil {
				t.Fatalf("scanKeygenArchitecture(synthetic) error = %v, want nil", gotErr)
			}
			if !keygenArchitectureScansEqual(got, tc.want) {
				t.Fatalf("synthetic architecture scan = %+v, want %+v", got, tc.want)
			}
		})
	}
}

type keygenArchitectureScan struct {
	structs                []string
	surface                []string
	exportedFields         []string
	aliases                []string
	imports                []string
	importAliases          []string
	cryptographicSelectors []string
	globalRandomSelectors  []string
	maps                   []string
	bytePredicates         []string
}

func scanKeygenArchitecture(source fs.FS) (keygenArchitectureScan, error) {
	files, err := keygenProductionGoFiles(source)
	if err != nil {
		return keygenArchitectureScan{}, err
	}
	var scan keygenArchitectureScan
	fileSet := token.NewFileSet()
	var parsed []*ast.File
	for _, name := range files {
		data, readErr := fs.ReadFile(source, name)
		if readErr != nil {
			return keygenArchitectureScan{}, readErr
		}
		file, parseErr := parser.ParseFile(
			fileSet,
			name,
			data,
			parser.SkipObjectResolution,
		)
		if parseErr != nil {
			return keygenArchitectureScan{}, parseErr
		}
		scanKeygenFile(name, file, &scan)
		parsed = append(parsed, file)
	}
	scanKeygenProjectedStructs(parsed, &scan)
	sortKeygenArchitectureScan(&scan)
	return scan, nil
}

func scanKeygenFile(name string, file *ast.File, scan *keygenArchitectureScan) {
	scanKeygenImports(file, scan)
	for _, declaration := range file.Decls {
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			scanKeygenFunction(name, typed, scan)
		case *ast.GenDecl:
			scanKeygenDeclaration(typed, scan)
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		if _, ok := node.(*ast.MapType); ok {
			scan.maps = append(scan.maps, name)
		}
		if call, ok := node.(*ast.CallExpr); ok {
			scanKeygenCryptographicCall(name, call, scan)
		}
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		owner, ok := ast.Unparen(selector.X).(*ast.Ident)
		if !ok {
			return true
		}
		if (owner.Name == "rand" || owner.Name == "entropy") &&
			selector.Sel.Name == "Reader" {
			scan.globalRandomSelectors = append(
				scan.globalRandomSelectors,
				name+":"+owner.Name+".Reader",
			)
		}
		return true
	})
}

func scanKeygenCryptographicCall(
	name string,
	call *ast.CallExpr,
	scan *keygenArchitectureScan,
) {
	selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return
	}
	owner, ok := ast.Unparen(selector.X).(*ast.Ident)
	if !ok {
		return
	}
	switch owner.Name {
	case "ed25519", "rand", "subtle", "entropy":
		scan.cryptographicSelectors = append(
			scan.cryptographicSelectors,
			name+":"+owner.Name+"."+selector.Sel.Name,
		)
	}
}

func scanKeygenImports(file *ast.File, scan *keygenArchitectureScan) {
	for _, declaration := range file.Imports {
		path, err := strconv.Unquote(declaration.Path.Value)
		if err != nil {
			continue
		}
		if !slices.Contains(scan.imports, path) {
			scan.imports = append(scan.imports, path)
		}
		if declaration.Name != nil {
			scan.importAliases = append(scan.importAliases, declaration.Name.Name+"="+path)
		}
	}
}

func scanKeygenFunction(
	name string,
	function *ast.FuncDecl,
	scan *keygenArchitectureScan,
) {
	if keygenFunctionIsBytePredicate(function) {
		scan.bytePredicates = append(
			scan.bytePredicates,
			name+":"+function.Name.Name,
		)
	}
	if !function.Name.IsExported() {
		return
	}
	if function.Recv == nil {
		scan.surface = append(scan.surface, "func "+function.Name.Name)
		return
	}
	receiver := keygenReceiverName(function.Recv.List[0].Type)
	if ast.IsExported(receiver) {
		scan.surface = append(scan.surface, "method "+receiver+"."+function.Name.Name)
	}
}

func keygenFunctionIsBytePredicate(function *ast.FuncDecl) bool {
	if function.Type.Params == nil ||
		len(function.Type.Params.List) != 1 ||
		function.Type.Results == nil ||
		len(function.Type.Results.List) != 1 {
		return false
	}
	parameter := function.Type.Params.List[0]
	if len(parameter.Names) != 1 {
		return false
	}
	slice, ok := parameter.Type.(*ast.ArrayType)
	if !ok || slice.Len != nil {
		return false
	}
	element, ok := slice.Elt.(*ast.Ident)
	if !ok || (element.Name != "byte" && element.Name != "uint8") {
		return false
	}
	result, ok := function.Type.Results.List[0].Type.(*ast.Ident)
	return ok && result.Name == "bool"
}

func scanKeygenDeclaration(declaration *ast.GenDecl, scan *keygenArchitectureScan) {
	for _, raw := range declaration.Specs {
		switch spec := raw.(type) {
		case *ast.TypeSpec:
			if spec.Assign.IsValid() {
				scan.aliases = append(scan.aliases, spec.Name.Name)
			}
			structure, isStruct := spec.Type.(*ast.StructType)
			if isStruct {
				scan.structs = append(scan.structs, spec.Name.Name)
				scanKeygenExportedFields(spec.Name.Name, structure, scan)
			}
			if spec.Name.IsExported() {
				scan.surface = append(scan.surface, "type "+spec.Name.Name)
			}
		case *ast.ValueSpec:
			for _, name := range spec.Names {
				if name.IsExported() {
					scan.surface = append(
						scan.surface,
						strings.ToLower(declaration.Tok.String())+" "+name.Name,
					)
				}
			}
		}
	}
}

func scanKeygenExportedFields(
	typeName string,
	structure *ast.StructType,
	scan *keygenArchitectureScan,
) {
	for _, field := range structure.Fields.List {
		for _, name := range field.Names {
			if name.IsExported() {
				scan.exportedFields = append(scan.exportedFields, typeName+"."+name.Name)
			}
		}
	}
}

func keygenReceiverName(expression ast.Expr) string {
	switch typed := ast.Unparen(expression).(type) {
	case *ast.Ident:
		return typed.Name
	case *ast.StarExpr:
		return keygenReceiverName(typed.X)
	default:
		return ""
	}
}

func sortKeygenArchitectureScan(scan *keygenArchitectureScan) {
	slices.Sort(scan.structs)
	slices.Sort(scan.surface)
	slices.Sort(scan.exportedFields)
	slices.Sort(scan.aliases)
	slices.Sort(scan.imports)
	slices.Sort(scan.importAliases)
	slices.Sort(scan.cryptographicSelectors)
	slices.Sort(scan.globalRandomSelectors)
	slices.Sort(scan.maps)
	slices.Sort(scan.bytePredicates)
}

func keygenArchitectureScansEqual(
	got keygenArchitectureScan,
	want keygenArchitectureScan,
) bool {
	return slices.Equal(got.structs, want.structs) &&
		slices.Equal(got.surface, want.surface) &&
		slices.Equal(got.exportedFields, want.exportedFields) &&
		slices.Equal(got.aliases, want.aliases) &&
		slices.Equal(got.imports, want.imports) &&
		slices.Equal(got.importAliases, want.importAliases) &&
		slices.Equal(
			got.cryptographicSelectors,
			want.cryptographicSelectors,
		) &&
		slices.Equal(
			got.globalRandomSelectors,
			want.globalRandomSelectors,
		) &&
		slices.Equal(got.maps, want.maps) &&
		slices.Equal(got.bytePredicates, want.bytePredicates)
}

func keygenProductionGoFiles(source fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() ||
			!strings.HasSuffix(entry.Name(), ".go") ||
			strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		files = append(files, entry.Name())
	}
	slices.Sort(files)
	return files, nil
}

func classifiedKeygenStructs() ([]string, error) {
	fileSet := token.NewFileSet()
	data, readErr := keygenSources.ReadFile("architecture_test.go")
	if readErr != nil {
		return nil, readErr
	}
	file, err := parser.ParseFile(
		fileSet,
		"architecture_test.go",
		data,
		parser.SkipObjectResolution,
	)
	if err != nil {
		return nil, err
	}
	for _, declaration := range file.Decls {
		generic, ok := declaration.(*ast.GenDecl)
		if !ok || generic.Tok != token.TYPE {
			continue
		}
		for _, raw := range generic.Specs {
			spec := raw.(*ast.TypeSpec)
			if spec.Name.Name != "keygenContractInventory" {
				continue
			}
			structure, ok := spec.Type.(*ast.StructType)
			if !ok {
				return nil, core.ErrKeygenContract
			}
			var names []string
			for _, field := range structure.Fields.List {
				for _, name := range field.Names {
					names = append(names, name.Name)
				}
			}
			slices.Sort(names)
			return names, nil
		}
	}
	return nil, core.ErrKeygenContract
}

// Resolve local underlying struct declarations, including named generic
// projections. The compiler rejects unresolved/cyclic types; this syntax guard
// stops after the finite declaration count and does not model dependency code.
func scanKeygenProjectedStructs(files []*ast.File, scan *keygenArchitectureScan) {
	declarations := make(map[string]ast.Expr)
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				if spec, ok := spec.(*ast.TypeSpec); ok {
					declarations[spec.Name.Name] = spec.Type
				}
			}
		}
	}
	for name, expression := range declarations {
		if _, direct := expression.(*ast.StructType); direct {
			continue
		}
		if structure := keygenUnderlyingStruct(expression, declarations, len(declarations)); structure != nil {
			scan.structs = append(scan.structs, name)
			scanKeygenExportedFields(name, structure, scan)
		}
	}
}

func keygenUnderlyingStruct(expression ast.Expr, declarations map[string]ast.Expr, remaining int) *ast.StructType {
	if remaining < 0 {
		return nil
	}
	switch value := ast.Unparen(expression).(type) {
	case *ast.StructType:
		return value
	case *ast.Ident:
		return keygenUnderlyingStruct(declarations[value.Name], declarations, remaining-1)
	case *ast.IndexExpr:
		return keygenUnderlyingStruct(value.X, declarations, remaining-1)
	case *ast.IndexListExpr:
		return keygenUnderlyingStruct(value.X, declarations, remaining-1)
	default:
		return nil
	}
}

func classifiedCapabilityName[T any](capabilityWrapper[T]) string {
	return reflect.TypeFor[T]().Name()
}

// Unexported inventory labels must name exactly their classified type.
func TestKeygenUnexportedInventoryLabelsNameTheirType(t *testing.T) {
	t.Parallel()
	inventory := keygenContractInventory{}
	for label, classified := range map[string]string{
		"keyStream":   classifiedCapabilityName(inventory.keyStream),
		"keyPEMBody":  classifiedCapabilityName(inventory.keyPEMBody),
		"keyPEMLines": classifiedCapabilityName(inventory.keyPEMLines),
	} {
		if label != classified {
			t.Errorf("inventory label %s classifies %s, want the same type", label, classified)
		}
	}
}
