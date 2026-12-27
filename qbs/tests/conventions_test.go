// Package tests_test checks what spans qbs's features.
package tests_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// reshape lists the files that predate the use case rule, each with the
// backlog item that reshapes it. docs/adr/0001-project-structure.md lists them
// too. Add none: a new use case follows the rule.
var reshape = map[string]string{
	"agents/usecases/implement_spec.go":  "Backlog 085",
	"agents/usecases/sync.go":            "Backlog 109",
	"backlog/usecases/backlog.go":        "Backlog 107",
	"selfupdate/usecases/update.go":      "Backlog 108",
	"skills/usecases/catalog.go":         "Backlog 106",
	"workspace/usecases/init.go":         "Backlog 105",
	"workspace/usecases/instructions.go": "Backlog 105",
}

// breaks lists the conventions the Go file at path, relative to qbs/, breaks.
func breaks(path string, file *ast.File) []string {
	return append(dotImports(file), shapeBreaks(path, file)...)
}

// dotImports is the rule no file is excused from, those in reshape included.
func dotImports(file *ast.File) []string {
	var errs []string
	for _, spec := range file.Imports {
		if spec.Name != nil && spec.Name.Name == "." {
			errs = append(errs, "dot-imports "+spec.Path.Value+"; call it through its package name")
		}
	}
	return errs
}

// shapeBreaks is the use case rule, the one the files in reshape break.
func shapeBreaks(path string, file *ast.File) []string {
	if !strings.Contains(path, "/usecases/") || strings.HasSuffix(path, "_test.go") {
		return nil
	}
	name := "" // clean_leftovers.go holds CleanLeftoversUseCase
	for _, word := range strings.Split(strings.TrimSuffix(filepath.Base(path), ".go"), "_") {
		name += strings.ToUpper(word[:1]) + word[1:]
	}
	name += "UseCase"
	var receivers, methods, funcs []string
	isStruct := false
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok {
			for _, spec := range gen.Specs {
				if t, ok := spec.(*ast.TypeSpec); ok && t.Name.Name == name {
					_, isStruct = t.Type.(*ast.StructType)
				}
			}
		}
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fn.Recv == nil {
			if fn.Name.IsExported() {
				funcs = append(funcs, fn.Name.Name)
			}
			continue
		}
		receiver := fn.Recv.List[0].Type
		if star, ok := receiver.(*ast.StarExpr); ok {
			receiver = star.X
		}
		if id, ok := receiver.(*ast.Ident); ok {
			receivers = append(receivers, id.Name)
		}
		if fn.Name.IsExported() {
			methods = append(methods, fn.Name.Name)
		}
	}
	if !isStruct || !slices.Equal(slices.Compact(receivers), []string{name}) || !slices.Equal(methods, []string{"Execute"}) || !slices.Equal(funcs, []string{"New" + name}) {
		return []string{"is not one struct " + name + " whose one exported method is Execute, made by New" + name}
	}
	return nil
}

func TestConventions(t *testing.T) {
	seen := map[string]bool{}
	// Go runs a test in its own directory, qbs/tests.
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		path = strings.TrimPrefix(filepath.ToSlash(path), "../")
		errs := breaks(path, file)
		if item := reshape[path]; item != "" {
			seen[path] = true
			if len(shapeBreaks(path, file)) == 0 {
				t.Errorf("%s follows the conventions now: remove it from reshape and the ADR (%s)", path, item)
			}
			errs = dotImports(file)
		}
		for _, e := range errs {
			t.Errorf("%s %s", path, e)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for path, item := range reshape {
		if !seen[path] {
			t.Errorf("%s is gone: remove it from reshape and the ADR (%s)", path, item)
		}
	}
}

func TestConventionRules(t *testing.T) {
	const good = `package usecases
type PlaceOrderInput struct{}
type PlaceOrderUseCase struct{}
func NewPlaceOrderUseCase() *PlaceOrderUseCase { return nil }
func (u *PlaceOrderUseCase) Execute(in PlaceOrderInput) error { return u.check() }
func (u *PlaceOrderUseCase) check() error { return nil }
`
	const useCase = "orders/usecases/place_order.go"
	cases := []struct {
		name, path, src string
		ok              bool
	}{
		{"one use case", useCase, good, true},
		{"named for another file", "orders/usecases/get_order.go", good, false},
		{"not a struct", useCase, strings.ReplaceAll(good, "PlaceOrderUseCase struct{}", "PlaceOrderUseCase int"), false},
		{"method not called Execute", useCase, strings.ReplaceAll(good, "Execute", "Run"), false},
		{"second exported method", useCase, good + "func (u *PlaceOrderUseCase) Cancel() {}\n", false},
		{"second struct with methods", useCase, good + "type Other struct{}\nfunc (o Other) help() {}\n", false},
		{"exported free function", useCase, good + "func Cancel() {}\n", false},
		{"no constructor", useCase, strings.ReplaceAll(good, "func New", "func new"), false},
		{"free functions outside usecases", "orders/domain/order.go", "package domain\nfunc Refusal() {}\n", true},
		{"dot import", "orders/domain/order.go", "package domain\nimport . \"strings\"\n", false},
	}
	for _, c := range cases {
		file, err := parser.ParseFile(token.NewFileSet(), c.path, c.src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if got := breaks(c.path, file); (len(got) == 0) != c.ok {
			t.Errorf("%s: got %v, want ok=%v", c.name, got, c.ok)
		}
	}
}
