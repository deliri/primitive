package searchconsole

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestSearchConsoleProductionStructRoles(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("SDK source read = %v, want nil", err)
	}
	var files []*ast.File
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), entry.Name(), nil, parser.SkipObjectResolution)
		if err != nil || file.Name.Name != "searchconsole" {
			t.Fatalf("SDK source parse %s = %v, want package searchconsole", entry.Name(), err)
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		t.Fatal("SDK source parse found no production files")
	}
	var structs, classified []string
	for _, file := range files {
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if named, ok := spec.(*ast.TypeSpec); ok {
						if _, ok := named.Type.(*ast.StructType); ok {
							structs = append(structs, named.Name.Name)
						}
					}
				}
			case *ast.FuncDecl:
				if d.Recv != nil && slices.Contains([]string{"searchProtocolFact", "searchSealedProjection", "searchCapability", "searchInternalFlow"}, d.Name.Name) {
					receiver := d.Recv.List[0].Type
					if indexed, ok := receiver.(*ast.IndexListExpr); ok {
						receiver = indexed.X
					}
					if name, ok := receiver.(*ast.Ident); ok {
						classified = append(classified, name.Name)
					}
				}
			}
		}
	}
	slices.Sort(structs)
	slices.Sort(classified)
	if !slices.Equal(structs, classified) {
		t.Fatalf("SDK struct roles = %q, want exactly %q", classified, structs)
	}
}
