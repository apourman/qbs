package tests

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

// Windows shows a program's version in its properties, so the script the release
// builds the window with writes the release's there.
func TestTheBuiltWindowShowsTheReleaseVersion(t *testing.T) {
	built := filepath.Join(t.TempDir(), "qbs-window.exe")
	if out, err := exec.Command("sh", "../../tools/build-window.sh", "amd64", built, "12.34.56").CombinedOutput(); err != nil {
		t.Fatalf("build the window: %v\n%s", err, out)
	}
	program, err := os.ReadFile(built)
	if err != nil {
		t.Fatal(err)
	}
	// The words of the properties are in the file as UTF-16, each name before its value.
	wide := func(words string) []byte {
		out, _ := binary.Append(nil, binary.LittleEndian, utf16.Encode([]rune(words)))
		return out
	}
	for _, name := range []string{"FileVersion", "ProductVersion"} {
		at := bytes.Index(program, wide(name+"\x00"))
		if at < 0 || !bytes.Contains(program[at:min(at+80, len(program))], wide("12.34.56\x00")) {
			t.Errorf("the built window has no %s of 12.34.56", name)
		}
	}
}
