package data_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/core/sandboxes/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestSizesAreKept(t *testing.T) {
	sizes := data.Sizes{Path: filepath.Join(t.TempDir(), "qbs", "sandboxes.json")}
	if size, err := sizes.Size(); size != shared.UsualSandboxSize || err != nil {
		t.Errorf("before a choice: %+v, %v", size, err)
	}
	want := shared.SandboxSize{Memory: 2, MostMemory: 3, Disk: 20}
	if err := sizes.Keep(want); err != nil {
		t.Fatal(err)
	}
	if size, err := sizes.Size(); size != want || err != nil {
		t.Errorf("after one: %+v, %v", size, err)
	}
	if err := os.WriteFile(sizes.Path, []byte(`{"memoryGB":0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := sizes.Size(); err == nil {
		t.Error("a sandbox without memory was taken")
	}
}
