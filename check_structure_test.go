package qbs

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const skillCheck = ".agents/skills/project-structure/check-structure.sh"

// checkRepo writes files into a fresh Git repository and runs the
// project-structure skill's root check there, returning its output and
// whether it passed.
func checkRepo(t *testing.T, files map[string]string) (string, bool) {
	t.Helper()
	script, err := filepath.Abs(skillCheck)
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	for name, body := range files {
		path := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("sh", script)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// adr is a project-structure ADR recording app/ as a package, the reserved
// directories, and the other top-level directories the cases use, with the
// given structure block lines.
func adr(block ...string) string {
	return "`app/` the package. `docs/` `tools/` `infra/` reserved. `lib/` `mobile/` `vendor/` others.\n\n```structure\npackage app/\n" +
		strings.Join(block, "\n") + "\n```\n"
}

// TestCheckStructureFlagsPackagesInReservedDirs runs the root check on a
// repository holding an Ansible collection under infra/: it fails until the
// ADR's structure block declares the collection.
func TestCheckStructureFlagsPackagesInReservedDirs(t *testing.T) {
	files := map[string]string{
		"infra/ansible/galaxy.yml":           "namespace: example\n",
		"docs/adr/0001-project-structure.md": "`docs/` ADRs. `infra/` shared provisioning.\n\n```structure\n```\n",
	}
	if out, ok := checkRepo(t, files); ok || !strings.Contains(out, "infra/ansible/galaxy.yml") {
		t.Errorf("check passed, or did not name the build file, with infra/ansible/ undeclared:\n%s", out)
	}
	files["docs/adr/0001-project-structure.md"] = "`docs/` ADRs. `infra/` shared provisioning.\n\n```structure\ninherited infra/ansible/ an Ansible collection keeps its own layout\n```\n"
	if out, ok := checkRepo(t, files); !ok {
		t.Errorf("check failed with infra/ansible/ declared:\n%s", out)
	}
}

// Some Windows editors start a file with a byte order mark and end its lines
// with CRLF.
func TestCheckStructureReadsWindowsFiles(t *testing.T) {
	files := map[string]string{
		"docs/adr/0001-project-structure.md": "\ufeff```structure\r\npackage app/\r\n```\r\n\r\n`app/` and `docs/`.\r\n",
		"app/orders/domain/order.ts":         "",
	}
	if out, ok := checkRepo(t, files); !ok {
		t.Errorf("check failed on an ADR saved with a byte order mark and CRLF:\n%s", out)
	}
}

// TestCheckStructurePlacement checks that every file sits in a feature's
// layer, a recorded non-package directory, or an allow line's path.
func TestCheckStructurePlacement(t *testing.T) {
	cases := []struct {
		name   string
		block  []string
		files  []string
		ok     bool
		listed []string // paths the failure must name
	}{
		{name: "file in a layer directory", files: []string{"app/orders/domain/order.go", "app/orders/data/sql/schema.sql"}, ok: true},
		{name: "layer kept as one file", files: []string{"app/orders/domain.ts", "app/orders/data.test.ts", "app/shared/Presentation.kt"}, listed: []string{"app/orders/domain.ts", "app/orders/data.test.ts", "app/shared/Presentation.kt"}},
		{name: "layer names in each language's spelling", files: []string{"app/Orders/UseCases/Place.cs", "app/orders/use_cases/place.py", "app/shared/Presentation/Header.kt"}, ok: true},
		{name: "Rust layers as <layer>/mod.rs", block: []string{"package lib/ lib/src/", "allow lib/src/*/mod.rs feature modules"}, files: []string{"lib/src/orders/mod.rs", "lib/src/orders/domain/mod.rs", "lib/src/orders/use_cases/mod.rs"}, ok: true},
		{name: "file directly in a feature", files: []string{"app/orders/helpers.ts", "app/orders/helpers/format.ts"}, listed: []string{"app/orders/helpers.ts", "app/orders/helpers/format.ts"}},
		{name: "file directly in a package", files: []string{"app/main.ts"}, listed: []string{"app/main.ts"}},
		{name: "allowed file directly in a package", block: []string{"allow app/main.ts composition root"}, files: []string{"app/main.ts"}, ok: true},
		{name: "root file", files: []string{"Makefile"}, listed: []string{"Makefile"}},
		{name: "allowed root file", block: []string{"# root build", "", "allow Makefile the build and test commands"}, files: []string{"Makefile"}, ok: true},
		{name: "file in a recorded non-package directory", files: []string{"tools/release.sh", "docs/guide.md"}, ok: true},
		{name: "star stays in one segment", block: []string{"allow app/*.ts loose package files"}, files: []string{"app/main.ts", "app/orders/helpers.ts"}, listed: []string{"app/orders/helpers.ts"}},
		{name: "double star spans segments", block: []string{"allow **/README.md docs", "allow app/cmd/** composition root"}, files: []string{"README.md", "app/orders/README.md", "app/cmd/app/main.go"}, ok: true},
		{name: "allow line without a reason", block: []string{"allow Makefile"}, files: []string{"Makefile"}, listed: []string{"allow Makefile"}},
		{name: "unknown block line", block: []string{"bogus app/ reason"}, listed: []string{"bogus app/ reason"}},
		{name: "hidden and ignored paths", files: []string{".github/workflows/ci.yml", "app/orders/.eslintrc", ".gitignore", "app/dist/bundle.js"}, ok: true},
		{name: "inherited package", block: []string{"inherited vendor/upstream/ a fork that keeps upstream's layout"}, files: []string{"vendor/upstream/go.mod", "vendor/upstream/lib/x.c"}, ok: true},
		{name: "inherited package inside a package", block: []string{"inherited app/vendor/ third-party code, kept as shipped"}, files: []string{"app/vendor/x.js"}, ok: true},
		{name: "integration line without a reason", block: []string{"integration app/tick/"}, listed: []string{"integration app/tick/"}},
		{name: "inherited line without a reason", block: []string{"inherited vendor/upstream/"}, listed: []string{"inherited vendor/upstream/"}},
		{name: "deeper feature root", block: []string{"package mobile/ mobile/src/main/kotlin/com/example/", "allow mobile/build.gradle.kts the Gradle build", "allow mobile/src/test/** Gradle's test source set"},
			files: []string{"mobile/build.gradle.kts", "mobile/src/main/kotlin/com/example/orders/domain/Order.kt", "mobile/src/test/kotlin/OrderTest.kt"}, ok: true},
		{name: "file outside a deeper feature root", block: []string{"package mobile/ mobile/src/main/kotlin/com/example/"},
			files: []string{"mobile/src/main/kotlin/com/example/Helpers.kt", "mobile/src/main/res/layout.xml"}, listed: []string{"mobile/src/main/kotlin/com/example/Helpers.kt", "mobile/src/main/res/layout.xml"}},
		{name: "deepest package wins", block: []string{"package app/plugins/pay/"}, files: []string{"app/plugins/pay/checkout/domain/cart.ts"}, ok: true},
		{name: "package line with extra words", block: []string{"package mobile/ mobile/src/ extra"}, listed: []string{"package mobile/ mobile/src/ extra"}},
		{name: "package line without a directory", block: []string{"package"}, listed: []string{"package"}},
		{name: "build file outside every package", files: []string{"lib/go.mod", "lib/parse.go"}, listed: []string{"lib/go.mod"}},
		{name: "build file in a declared package", block: []string{"package lib/", "allow lib/go.mod the module file"}, files: []string{"lib/go.mod", "lib/parse/domain/parse.go"}, ok: true},
		{name: "allowed build file outside every package", block: []string{"allow lib/go.mod a tool module, not a package"}, files: []string{"lib/go.mod"}, ok: true},
		{name: "Godot project outside every package", files: []string{"lib/project.godot", "lib/main.gd"}, listed: []string{"lib/project.godot"}},
		{name: "Godot package", block: []string{"package lib/", "allow lib/project.godot project file", "allow lib/main.tscn main scene", "allow lib/main.gd composition root", "allow lib/main.gd.uid composition root's uid", "allow lib/tests/** the test runner, the layer guard and the conventions check"},
			files: []string{"lib/project.godot", "lib/main.tscn", "lib/main.gd", "lib/main.gd.uid", "lib/tests/run.gd", "lib/orders/domain/order.gd", "lib/orders/domain/order.gd.uid"}, ok: true},
		{name: "non-ASCII file directly in a feature", files: []string{"app/orders/hélpers.ts"}, listed: []string{"app/orders/hélpers.ts"}},
		{name: "build file under a non-ASCII directory", files: []string{"lib/café/go.mod"}, listed: []string{"lib/café/go.mod"}},
		{name: "non-ASCII file in a layer", files: []string{"app/commandes/domain/reçu.go"}, ok: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"docs/adr/0001-project-structure.md": adr(c.block...)}
			for _, f := range c.files {
				files[f] = "x\n"
			}
			if _, ok := files[".gitignore"]; ok {
				files[".gitignore"] = "dist/\n"
			}
			out, ok := checkRepo(t, files)
			if ok != c.ok {
				t.Fatalf("passed = %v, want %v:\n%s", ok, c.ok, out)
			}
			for _, p := range c.listed {
				if !strings.Contains(out, p) {
					t.Errorf("output does not name %q:\n%s", p, out)
				}
			}
		})
	}
}

// TestCheckStructureWarnsOnCrossings checks the warning, which never fails
// the check, for a file that reaches another feature: from domain/, usecases/
// or data/ at all, from presentation/ into data/ or presentation/, and from
// shared/ into any feature. The integration layer is exempt.
func TestCheckStructureWarnsOnCrossings(t *testing.T) {
	cases := []struct {
		name   string
		block  []string
		files  map[string]string
		warned []string // "<file> -> <feature>/<layer>" the warning must list
	}{
		{name: "use case calls another feature's use case", files: map[string]string{
			"app/orders/usecases/place.ts":   "import { ChargeUseCase } from \"../../billing/usecases/charge\";\n",
			"app/billing/usecases/charge.ts": "x\n",
		}, warned: []string{"app/orders/usecases/place.ts -> billing/usecases"}},
		{name: "presentation calls another feature's use case", files: map[string]string{
			"app/orders/presentation/routes.ts": "import { ChargeUseCase } from \"../../billing/usecases/charge\";\nimport { Money } from \"../../billing/domain/money\";\n",
			"app/billing/usecases/charge.ts":    "x\n",
			"app/billing/domain/money.ts":       "x\n",
		}},
		{name: "presentation reaches another feature's data", files: map[string]string{
			"app/orders/presentation/routes.ts": "import { SqlLedger } from \"../../billing/data/sql-ledger\";\n",
			"app/billing/data/sql-ledger.ts":    "x\n",
		}, warned: []string{"app/orders/presentation/routes.ts -> billing/data"}},
		{name: "namespaces in each language's spelling", files: map[string]string{
			"app/Orders/UseCases/Place.cs":      "using App.Billing.Domain;\n",
			"app/Billing/Domain/Money.cs":       "x\n",
			"app/orders/data/store.rs":          "use crate::order_history::domain::Entry;\n",
			"app/order-history/domain/entry.rs": "x\n",
		}, warned: []string{"app/Orders/UseCases/Place.cs -> billing/domain", "app/orders/data/store.rs -> orderhistory/domain"}},
		{name: "Rust braces and Python from-imports", files: map[string]string{
			"app/orders/usecases/place.rs": "use crate::billing::{domain::Money, usecases::charge::Charge};\n",
			"app/orders/data/store.py":     "from app.billing import data\n",
			"app/billing/domain/money.rs":  "x\n",
			"app/billing/data/ledger.py":   "x\n",
		}, warned: []string{"app/orders/usecases/place.rs -> billing/domain", "app/orders/data/store.py -> billing/data"}},
		{name: "prose in code names no layer", files: map[string]string{
			"app/orders/usecases/place.go": "// sends the billing data later\n",
			"app/billing/data/x.go":        "x\n",
		}},
		{name: "shared uses a feature", files: map[string]string{
			"app/shared/domain/money.go": "import \"example.com/m/app/orders/domain\"\n",
			"app/orders/domain/order.go": "x\n",
		}, warned: []string{"app/shared/domain/money.go -> orders/domain"}},
		{name: "own feature, shared and prose", files: map[string]string{
			"app/orders/usecases/place.go": "import (\n\"example.com/m/app/orders/domain\"\n\"example.com/m/app/shared/domain\"\n)\n",
			"app/orders/domain/README.md":  "See billing/usecases for charges.\n",
			"app/billing/usecases/x.go":    "x\n",
			"app/shared/domain/money.go":   "x\n",
		}},
		{name: "integration layer", block: []string{"integration app/tick/ the game tick sequences features"}, files: map[string]string{
			"app/tick/usecases/step.go": "import (\n\"example.com/m/app/orders/usecases\"\n\"example.com/m/app/billing/usecases\"\n)\n",
			"app/orders/usecases/x.go":  "x\n",
			"app/billing/usecases/x.go": "x\n",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.files["docs/adr/0001-project-structure.md"] = adr(c.block...)
			out, ok := checkRepo(t, c.files)
			if !ok {
				t.Fatalf("check failed; a crossing only warns:\n%s", out)
			}
			if warned := strings.Contains(out, "warning"); warned != (len(c.warned) > 0) {
				t.Fatalf("warned = %v, want %v:\n%s", warned, len(c.warned) > 0, out)
			}
			for _, w := range c.warned {
				if !strings.Contains(out, w) {
					t.Errorf("warning does not list %q:\n%s", w, out)
				}
			}
		})
	}
}

func TestCheckStructureNeedsABlock(t *testing.T) {
	out, ok := checkRepo(t, map[string]string{"docs/adr/0001-project-structure.md": "`docs/` ADRs.\n"})
	if ok || !strings.Contains(out, "project-structure") {
		t.Errorf("check without a structure block: passed = %v, want a failure naming the project-structure skill:\n%s", ok, out)
	}
}

// TestCheckStructureCopiesMatch keeps the repository's root check identical to
// the copy the project-structure skill installs.
func TestCheckStructureCopiesMatch(t *testing.T) {
	skill, err := os.ReadFile(skillCheck)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := os.ReadFile("tools/check-structure.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(skill, repo) {
		t.Error("tools/check-structure.sh differs from " + skillCheck + "; copy the skill's script over it")
	}
}
