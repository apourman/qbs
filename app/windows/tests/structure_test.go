// Package tests_test checks what spans the window's features.
package tests_test

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/apourman/qbs/app/windows/"

// inward lists each layer and the layers it may import.
var inward = map[string][]string{
	"domain":       {"domain"},
	"usecases":     {"domain", "usecases"},
	"data":         {"domain", "data"},
	"presentation": {"domain", "usecases", "presentation"},
}

// broken says which rule of docs/adr/0001-project-structure.md the package pkg breaks by
// importing imp, both relative to the module when they are its own; "" when none.
func broken(pkg, imp string) string {
	if strings.HasPrefix(imp+"/", "github.com/apourman/qbs/") && !strings.HasPrefix(imp, module) {
		return "the window uses nothing else of qbs"
	}
	if strings.HasPrefix(pkg, "cmd/") || strings.HasPrefix(pkg, "tests") {
		return "" // the composition root wires everything, and tests may cross layers
	}
	feature, layer, _ := strings.Cut(pkg, "/")
	if inward[layer] == nil {
		return "is outside the layers"
	}
	own, isOwn := strings.CutPrefix(imp, module)
	if !isOwn {
		if layer == "domain" && strings.Contains(strings.Split(imp, "/")[0], ".") {
			return "domain uses the standard library only"
		}
		return ""
	}
	toFeature, toLayer, _ := strings.Cut(own, "/")
	switch {
	case !slices.Contains(inward[layer], toLayer):
		return "points outward"
	case toFeature == feature || toFeature == "shared":
		return ""
	case feature == "shared":
		return "shared/ never uses a feature"
	case layer != "presentation" || toLayer == "presentation":
		return "features meet only in presentation/, through usecases/ and domain/"
	}
	return ""
}

func TestPackageLayers(t *testing.T) {
	cmd := exec.Command("go", "list", "-f", "{{.ImportPath}}{{range .Imports}} {{.}}{{end}}", module+"...")
	cmd.Env = append(os.Environ(), "GOOS=windows", "CGO_ENABLED=0") // much of it is built only for Windows
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		words := strings.Fields(line)
		pkg := strings.TrimPrefix(words[0], module)
		for _, imp := range append(words[1:], "fmt") { // one import at least, so that every package is placed
			if why := broken(pkg, imp); why != "" {
				t.Errorf("%s imports %s: %s", pkg, imp, why)
			}
		}
	}
}

func TestLayerRules(t *testing.T) {
	cases := []struct {
		pkg, imp string
		ok       bool
	}{
		{"page/domain", "strings", true},
		{"page/domain", "golang.org/x/sys/windows", false},
		{"page/domain", module + "page/usecases", false},
		{"page/domain", module + "page/data", false},
		{"page/domain", module + "page/presentation", false},
		{"page/usecases", module + "page/domain", true},
		{"page/usecases", module + "page/data", false},
		{"page/usecases", module + "page/presentation", false},
		{"page/data", module + "page/domain", true},
		{"page/data", module + "page/usecases", false},
		{"page/data", module + "page/presentation", false},
		{"page/presentation", module + "page/usecases", true},
		{"page/presentation", module + "page/data", false},
		{"page/presentation", module + "links/usecases", true},
		{"page/presentation", module + "links/presentation", false},
		{"page/usecases", module + "links/usecases", false},
		{"page/data", module + "links/domain", false},
		{"page/data", module + "shared/data", true},
		{"shared/data", module + "page/domain", false},
		{"page/helpers", "fmt", false},
		{"cmd/qbs-window", module + "page/data", true},
		{"cmd/qbs-window", "github.com/apourman/qbs/core/overview/domain", false},
		{"page/presentation", "github.com/apourman/qbs/app/shared/presentation", false},
		{"cmd/qbs-window", "github.com/apourman/qbs", false},
	}
	for _, c := range cases {
		if why := broken(c.pkg, c.imp); (why == "") != c.ok {
			t.Errorf("%s importing %s: got %q, want ok=%v", c.pkg, c.imp, why, c.ok)
		}
	}
}
