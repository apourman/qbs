package qbs

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/apourman/qbs"

// inward lists each layer and the layers it may import.
var inward = map[string][]string{
	"domain":       {"domain"},
	"usecases":     {"domain", "usecases"},
	"data":         {"domain", "usecases", "data"},
	"presentation": {"domain", "usecases", "presentation"},
}

// legacy maps the layer-first internal/ tree to the feature layers until
// Backlog 039 removes it.
var legacy = map[string]string{
	"internal/domain":       "domain",
	"internal/app":          "usecases",
	"internal/adapters/out": "data",
	"internal/adapters/in":  "presentation",
}

func under(path, dir string) bool { return path == dir || strings.HasPrefix(path, dir+"/") }

func rel(path string) string {
	if path == module {
		return "."
	}
	return strings.TrimPrefix(path, module+"/")
}

// layerOf places a module package: qbs/<feature>/<layer>, or a legacy
// internal/ layer with no feature. The root package, which embeds
// .agents/skills, sits in no layer, so it may import no module package.
func layerOf(pkg string) (feature, layer string, ok bool) {
	if pkg == "." {
		return "", "", true
	}
	for dir, l := range legacy {
		if under(pkg, dir) {
			return "", l, true
		}
	}
	parts := strings.Split(pkg, "/")
	if len(parts) >= 3 && parts[0] == "qbs" && inward[parts[2]] != nil {
		return parts[1], parts[2], true
	}
	return "", "", false
}

// violations lists the rules of docs/adr/0001-project-structure.md that the
// module package pkg (relative, "." for the root) breaks by importing imports
// (full import paths).
func violations(pkg string, imports []string) []string {
	if under(pkg, "qbs/cmd") {
		return nil // the composition root wires everything
	}
	feature, layer, ok := layerOf(pkg)
	if !ok {
		return []string{pkg + " is outside the layers: put it in qbs/<feature>/{domain,usecases,data,presentation}"}
	}
	var errs []string
	for _, imp := range imports {
		if imp != module && !strings.HasPrefix(imp, module+"/") {
			if layer == "domain" && strings.Contains(strings.Split(imp, "/")[0], ".") {
				errs = append(errs, fmt.Sprintf("%s imports %s: domain uses the standard library only", pkg, imp))
			}
			continue
		}
		to := rel(imp)
		toFeature, toLayer, ok := layerOf(to)
		switch {
		case !ok || !slices.Contains(inward[layer], toLayer):
			errs = append(errs, fmt.Sprintf("%s may not import %s", pkg, to))
		case feature == "" || toFeature == "" || toFeature == feature:
		case feature == "shared":
			errs = append(errs, fmt.Sprintf("%s may not import %s: shared/ never uses a feature", pkg, to))
		case toFeature != "shared" && toLayer != "domain" && toLayer != "usecases":
			errs = append(errs, fmt.Sprintf("%s may not import %s: a feature reaches another only through its usecases/ and domain/", pkg, to))
		}
	}
	return errs
}

// TestPackageLayers guards docs/adr/0001-project-structure.md on every
// package. It skips test imports: the ADR lets tests cross layers.
func TestPackageLayers(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}}{{range .Imports}} {{.}}{{end}}", "./...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		for _, v := range violations(rel(fields[0]), fields[1:]) {
			t.Error(v)
		}
	}
}

func TestLayerRules(t *testing.T) {
	const m = "github.com/apourman/qbs/"
	cases := []struct {
		pkg, imp string
		ok       bool
	}{
		{"qbs/skills/presentation", m + "qbs/agents/usecases", true},
		{"qbs/skills/presentation", m + "qbs/agents/data", false},
		{"qbs/skills/data", m + "qbs/shared/data", true},
		{"qbs/shared/data", m + "qbs/skills/domain", false},
		{"qbs/skills/usecases", m + "qbs/skills/data", false},
		{"qbs/skills/domain", "golang.org/x/text", false},
		{"internal/adapters/in/cli", m + "qbs/skills/presentation", true},
		{"internal/app/skills", m + "qbs/skills/data", false},
		{"qbs/skills/helpers", "fmt", false},
		{".", m + "qbs/skills/domain", false},
	}
	for _, c := range cases {
		if got := violations(c.pkg, []string{c.imp}); (len(got) == 0) != c.ok {
			t.Errorf("%s importing %s: got %v, want ok=%v", c.pkg, c.imp, got, c.ok)
		}
	}
}
