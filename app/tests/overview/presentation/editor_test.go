package presentation_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The bundle of the editor is committed, so what it is made from could change without it, and
// a package in it could go without its licence.
func TestTheEditorIsBuiltFromWhatIsHereAndNamedInTheNotices(t *testing.T) {
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("../../../..", path))
		if err != nil {
			t.Fatal(err)
		}
		return bytes.ReplaceAll(data, []byte("\r"), nil)
	}
	lock := read("tools/editor/package-lock.json")
	sum := sha256.Sum256(append(read("tools/editor/editor.js"), lock...))
	first, _, _ := strings.Cut(string(read("app/overview/presentation/codemirror.js")), "\n")
	if !strings.HasSuffix(first, hex.EncodeToString(sum[:])) {
		t.Error("codemirror.js was made from other files: run tools/build-editor.sh")
	}
	var locked struct {
		Packages map[string]struct {
			Version, License string
			Dev              bool
		}
	}
	if err := json.Unmarshal(lock, &locked); err != nil {
		t.Fatal(err)
	}
	notices, found := string(read("THIRD_PARTY_NOTICES.md")), 0
	for path, pkg := range locked.Packages {
		if path == "" || pkg.Dev {
			continue
		}
		found++
		if name := strings.TrimPrefix(path, "node_modules/"); pkg.License != "MIT" || !strings.Contains(notices, fmt.Sprintf("`%s` %s", name, pkg.Version)) {
			t.Errorf("THIRD_PARTY_NOTICES.md does not name %s %s, or its licence is not MIT: %s", name, pkg.Version, pkg.License)
		}
	}
	if found == 0 {
		t.Error("no package was found")
	}
}
