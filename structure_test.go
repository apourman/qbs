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
	"data":         {"domain", "data"},
	"presentation": {"domain", "usecases", "presentation"},
}

// integration is the feature directory that runs several features' use cases in
// order; the ADR's structure block names it.
const integration = "workflows"

func under(path, dir string) bool { return path == dir || strings.HasPrefix(path, dir+"/") }

func rel(path string) string {
	if path == module {
		return "."
	}
	return strings.TrimPrefix(path, module+"/")
}

// layerOf places a module package at qbs/<feature>/<layer>. The root
// package, which embeds .agents/skills, sits in no layer, so it may import no
// module package.
func layerOf(pkg string) (feature, layer string, ok bool) {
	if pkg == "." {
		return "", "", true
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
	if under(pkg, "qbs/cmd") || under(pkg, "qbs/tests") {
		return nil // the composition root wires everything, and tests may cross layers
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
		case toFeature == feature:
		case feature == integration:
		case feature == "shared":
			errs = append(errs, fmt.Sprintf("%s may not import %s: shared/ never uses a feature", pkg, to))
		case toFeature == "shared":
		case layer != "presentation":
			errs = append(errs, fmt.Sprintf("%s may not import %s: features never reach each other; only presentation/ may call another feature's use cases", pkg, to))
		case toLayer != "domain" && toLayer != "usecases":
			errs = append(errs, fmt.Sprintf("%s may not import %s: presentation/ reaches another feature only through its usecases/ and domain/", pkg, to))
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

// TestSharedContextIsUntracked guards the shared, Git-ignored context dirs:
// they live in the primary checkout and never in version control.
func TestSharedContextIsUntracked(t *testing.T) {
	out, err := exec.Command("git", "ls-files", "--", ".specs", ".research", ".backlog", ".artifacts").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	if tracked := strings.TrimSpace(string(out)); tracked != "" {
		t.Errorf("shared context is tracked; run git rm -r --cached on:\n%s", tracked)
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
		{"qbs/skills/usecases", m + "qbs/agents/usecases", false},
		{"qbs/skills/data", m + "qbs/agents/domain", false},
		{"qbs/skills/usecases", m + "qbs/shared/usecases", true},
		{"qbs/skills/data", m + "qbs/shared/data", true},
		{"qbs/skills/data", m + "qbs/skills/domain", true},
		{"qbs/skills/data", m + "qbs/skills/usecases", false},
		{"qbs/shared/data", m + "qbs/skills/domain", false},
		{"qbs/skills/usecases", m + "qbs/skills/data", false},
		{"qbs/workflows/usecases", m + "qbs/skills/usecases", true},
		{"qbs/workflows/usecases", m + "qbs/skills/data", false},
		{"qbs/skills/usecases", m + "qbs/workflows/usecases", false},
		{"qbs/skills/domain", "golang.org/x/text", false},
		{"qbs/skills/data", m + "qbs/tests/skills", false},
		{"qbs/tests/skills/presentation", m + "qbs/skills/data", true},
		{"internal/app/skills", "fmt", false},
		{"qbs/skills/helpers", "fmt", false},
		{".", m + "qbs/skills/domain", false},
	}
	for _, c := range cases {
		if got := violations(c.pkg, []string{c.imp}); (len(got) == 0) != c.ok {
			t.Errorf("%s importing %s: got %v, want ok=%v", c.pkg, c.imp, got, c.ok)
		}
	}
}
