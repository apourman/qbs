package qbs_test

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/apourman/qbs"

// holds lists the layers each package may have. A front end has only presentation/.
var holds = map[string][]string{
	"core": {"domain", "usecases", "data"},
	"cli":  {"presentation"},
	"app":  {"presentation"},
	"qbs":  {"domain", "usecases", "data", "presentation"}, // until it is empty
}

// inward lists each layer and the layers it may import.
var inward = map[string][]string{
	"domain":       {"domain"},
	"usecases":     {"domain", "usecases"},
	"data":         {"domain", "data"},
	"presentation": {"domain", "usecases", "presentation"},
}

const (
	// integration runs several features' use cases in order; the ADR's structure block
	// names it.
	integration = "core/workflows"
	// wiring is the composition root, which alone brings the packages together.
	wiring = "cli/cmd/qbs"
)

func under(path, dir string) bool { return path == dir || strings.HasPrefix(path, dir+"/") }

func rel(path string) string {
	if path == module {
		return "."
	}
	return strings.TrimPrefix(path, module+"/")
}

// place is where a Go package sits: <pkg>/<feature>/<layer>.
type place struct{ pkg, feature, layer string }

// placeOf places a Go package of the module. The root one, which embeds .agents/skills,
// sits in no layer, so it may import no other.
func placeOf(path string) (at place, ok bool) {
	if path == "." {
		return place{}, true
	}
	parts := strings.Split(path, "/")
	if len(parts) >= 3 && slices.Contains(holds[parts[0]], parts[2]) {
		return place{parts[0], parts[1], parts[2]}, true
	}
	return place{}, false
}

// forTests reports whether path is a test, or what only tests use.
func forTests(path string) bool {
	return under(path, "core/tests") || under(path, "cli/tests") || under(path, "app/tests") || under(path, "tools/testkit") || under(path, "qbs/tests")
}

// violations lists the rules of docs/adr/0001-project-structure.md that the Go package
// path (relative, "." for the root) breaks by importing imports (full import paths).
func violations(path string, imports []string) []string {
	if forTests(path) {
		return nil // tests may cross layers
	}
	wires := under(path, wiring) || under(path, "qbs/cmd")
	from, ok := placeOf(path)
	if !ok && !wires {
		return []string{path + " is outside the layers: put it in core/<feature>/{domain,usecases,data}, cli/<feature>/presentation or app/<feature>/presentation"}
	}
	var errs []string
	for _, imp := range imports {
		if imp != module && !strings.HasPrefix(imp, module+"/") {
			if from.layer == "domain" && strings.Contains(strings.Split(imp, "/")[0], ".") {
				errs = append(errs, fmt.Sprintf("%s imports %s: domain uses the standard library only", path, imp))
			}
			continue
		}
		target := rel(imp)
		to, ok := placeOf(target)
		switch {
		case forTests(target):
			errs = append(errs, fmt.Sprintf("%s may not import %s: only tests do", path, target))
		case wires:
		case !ok || !slices.Contains(inward[from.layer], to.layer):
			errs = append(errs, fmt.Sprintf("%s may not import %s", path, target))
		case to.pkg != from.pkg && to.pkg != "core" && to.pkg != "qbs":
			errs = append(errs, fmt.Sprintf("%s may not import %s: cli/ and app/ meet only in %s/", path, target, wiring))
		case to.feature == from.feature:
		case under(path, integration) || under(path, "qbs/workflows"):
		case from.feature == "shared":
			errs = append(errs, fmt.Sprintf("%s may not import %s: shared/ never uses a feature", path, target))
		case to.feature == "shared":
		case from.layer != "presentation":
			errs = append(errs, fmt.Sprintf("%s may not import %s: features never reach each other; only presentation/ may call another feature's use cases", path, target))
		case to.layer != "domain" && to.layer != "usecases":
			errs = append(errs, fmt.Sprintf("%s may not import %s: presentation/ reaches another feature only through its usecases/ and domain/", path, target))
		}
	}
	return errs
}

// TestPackageLayers guards docs/adr/0001-project-structure.md on every
// package. It skips test imports: the ADR lets tests cross layers.
func TestPackageLayers(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}}{{range .Imports}} {{.}}{{end}}", module+"/...").Output()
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
		{"cli/skills/presentation", m + "core/agents/usecases", true},
		{"cli/skills/presentation", m + "core/agents/data", false},
		{"core/skills/usecases", m + "core/agents/usecases", false},
		{"core/skills/data", m + "core/agents/domain", false},
		{"core/skills/usecases", m + "core/shared/usecases", true},
		{"core/skills/data", m + "core/shared/data", true},
		{"core/skills/data", m + "core/skills/domain", true},
		{"core/skills/data", m + "core/skills/usecases", false},
		{"core/shared/data", m + "core/skills/domain", false},
		{"core/skills/usecases", m + "core/skills/data", false},
		{"core/workflows/usecases", m + "core/skills/usecases", true},
		{"core/workflows/usecases", m + "core/skills/data", false},
		{"core/skills/usecases", m + "core/workflows/usecases", false},
		{"core/skills/domain", "golang.org/x/text", false},
		{"core/skills/data", m + "core/tests/skills", false},
		{"cli/tests/skills/presentation", m + "core/skills/data", true},
		{"internal/app/skills", "fmt", false},
		{"core/skills/helpers", "fmt", false},
		{".", m + "core/skills/domain", false},

		// core/ imports neither front end, from any layer.
		{"core/overview/domain", m + "cli/overview/presentation", false},
		{"core/overview/usecases", m + "cli/overview/presentation", false},
		{"core/overview/data", m + "cli/overview/presentation", false},
		{"core/workflows/usecases", m + "cli/overview/presentation", false},
		{"core/overview/domain", m + "app/overview/presentation", false},
		{"core/overview/usecases", m + "app/overview/presentation", false},
		{"core/overview/data", m + "app/overview/presentation", false},
		{"core/workflows/usecases", m + "app/overview/presentation", false},
		{"core/shared/data", m + "app/shared/presentation", false},
		{"core/skills/usecases", m + "cli/cmd/qbs", false},

		// The front ends use the core's use cases and domain, never its data.
		{"cli/usage/presentation", m + "core/usage/usecases", true},
		{"cli/usage/presentation", m + "core/usage/domain", true},
		{"cli/usage/presentation", m + "core/usage/data", false},
		{"cli/shared/presentation", m + "core/shared/data", false},
		{"app/overview/presentation", m + "core/overview/usecases", true},
		{"app/overview/presentation", m + "core/overview/domain", true},
		{"app/overview/presentation", m + "core/overview/data", false},
		{"app/overview/presentation", m + "core/projects/usecases", true},
		{"app/overview/presentation", m + "core/projects/data", false},
		{"app/overview/presentation", m + "core/workflows/usecases", true},
		{"app/shared/presentation", m + "core/shared/data", false},

		// Only cli/cmd/qbs/ imports app/, and app/ never imports cli/.
		{"cli/cmd/qbs", m + "app/overview/presentation", true},
		{"cli/cmd/qbs", m + "cli/overview/presentation", true},
		{"cli/cmd/qbs", m + "core/overview/data", true},
		{"cli/cmd/qbs", module, true},
		{"cli/cmd/other", m + "app/overview/presentation", false},
		{"cli/overview/presentation", m + "app/overview/presentation", false},
		{"cli/overview/presentation", m + "app/shared/presentation", false},
		{"cli/shared/presentation", m + "app/shared/presentation", false},
		{"cli/skills/presentation", module, false},
		{"app/overview/presentation", m + "cli/overview/presentation", false},
		{"app/overview/presentation", m + "cli/shared/presentation", false},
		{"app/shared/presentation", m + "cli/shared/presentation", false},
		{"app/overview/presentation", m + "cli/cmd/qbs", false},

		// Within a front end, one feature's presentation never uses another's.
		{"cli/overview/presentation", m + "cli/backlog/presentation", false},
		{"cli/overview/presentation", m + "cli/shared/presentation", true},
		{"app/overview/presentation", m + "app/backlog/presentation", false},
		{"app/overview/presentation", m + "app/shared/presentation", true},
		{"app/shared/presentation", m + "app/backlog/presentation", false},

		// Each package has its own layers, and app/ builds no program.
		{"core/skills/presentation", "fmt", false},
		{"cli/skills/domain", "fmt", false},
		{"cli/skills/usecases", "fmt", false},
		{"cli/skills/data", "fmt", false},
		{"app/overview/domain", "fmt", false},
		{"app/overview/usecases", "fmt", false},
		{"app/overview/data", "fmt", false},
		{"app/cmd/qbs-app", "fmt", false},

		// The Windows window is a module of its own, which nothing here uses.
		{"app/overview/presentation", m + "app/windows/page/domain", false},
		{"cli/overview/presentation", m + "app/windows/page/usecases", false},

		// Only tests use the test helpers.
		{"cli/tests/cmd/qbs", m + "tools/testkit/machine", true},
		{"core/skills/data", m + "tools/testkit/machine", false},
		{"cli/cmd/qbs", m + "tools/testkit/machine", false},
	}
	for _, c := range cases {
		if got := violations(c.pkg, []string{c.imp}); (len(got) == 0) != c.ok {
			t.Errorf("%s importing %s: got %v, want ok=%v", c.pkg, c.imp, got, c.ok)
		}
	}
}
