package qbs

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestPackageLayers guards docs/adr/0001-project-structure.md: layers point
// inward, domain uses the standard library only, and packages outside the
// layers keep the module imports they had on adoption.
func TestPackageLayers(t *testing.T) {
	const module = "github.com/apourman/qbs"

	// Each layer and the layers it may import. cmd/ may import anything.
	layers := map[string][]string{
		"internal/domain":       {"internal/domain"},
		"internal/app":          {"internal/domain", "internal/app"},
		"internal/adapters/in":  {"internal/domain", "internal/app", "internal/adapters/in"},
		"internal/adapters/out": {"internal/domain", "internal/app", "internal/adapters/out"},
	}
	// Packages outside the layers and the module packages each may import.
	// "." is the root package, which embeds .agents/skills. The rest predate
	// the layers; each project-structure move item deletes its entries.
	outside := map[string][]string{
		".":            {},
		"internal/cli": {".", "internal/adapters/in/backlogweb", "internal/adapters/out/agentfiles", "internal/adapters/out/backlogfiles", "internal/adapters/out/git", "internal/adapters/out/skillfiles", "internal/adapters/out/templates", "internal/app/agents", "internal/app/backlog", "internal/app/skills", "internal/domain/backlog"},
	}

	rel := func(path string) string {
		if path == module {
			return "."
		}
		return strings.TrimPrefix(path, module+"/")
	}
	under := func(path, dir string) bool { return path == dir || strings.HasPrefix(path, dir+"/") }

	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}}{{range .Imports}} {{.}}{{end}}", "./...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		pkg := rel(fields[0])
		if under(pkg, "cmd") {
			continue
		}
		var allowed []string
		layer := ""
		for l, inner := range layers {
			if under(pkg, l) {
				layer, allowed = l, inner
			}
		}
		if layer == "" {
			var ok bool
			if allowed, ok = outside[pkg]; !ok {
				t.Errorf("%s is outside the layers: put it under internal/{domain,app,adapters/in,adapters/out}", pkg)
				continue
			}
		}
		for _, imp := range fields[1:] {
			if imp != module && !strings.HasPrefix(imp, module+"/") {
				if layer == "internal/domain" && strings.Contains(strings.Split(imp, "/")[0], ".") {
					t.Errorf("%s imports %s: domain uses the standard library only", pkg, imp)
				}
				continue
			}
			to := rel(imp)
			if !slices.ContainsFunc(allowed, func(l string) bool { return under(to, l) }) {
				t.Errorf("%s may not import %s", pkg, to)
			}
		}
	}
}
