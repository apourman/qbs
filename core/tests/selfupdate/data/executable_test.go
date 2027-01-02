package data_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/selfupdate/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// archiveOf is a release archive for this system with content in a file called name.
func archiveOf(t *testing.T, name, content string) []byte {
	t.Helper()
	var archive bytes.Buffer
	if runtime.GOOS == "windows" {
		files := zip.NewWriter(&archive)
		for _, file := range [][2]string{{"README.md", "read me"}, {name, content}} {
			writer, err := files.Create(file[0])
			if err == nil {
				_, err = writer.Write([]byte(file[1]))
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := files.Close(); err != nil {
			t.Fatal(err)
		}
		return archive.Bytes()
	}
	compressed := gzip.NewWriter(&archive)
	writer := tar.NewWriter(compressed)
	for _, file := range [][2]string{{"README.md", "read me"}, {name, content}} {
		if err := writer.WriteHeader(&tar.Header{Name: file[0], Mode: 0o600, Size: int64(len(file[1]))}); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(file[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func TestReplacePutsANewQbsThatStartsWhereTheLinkPoints(t *testing.T) {
	dir, name := t.TempDir(), machine.Exe("qbs")
	path, link := filepath.Join(dir, "bin", name), filepath.Join(dir, name)
	if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("installed"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	executable := data.Executable{Path: func() (string, error) { return link, nil }}
	check := func(want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Errorf("installed qbs = %.40q, %v; want %.40q", got, err, want)
		}
		if info, err := os.Stat(path); err != nil {
			t.Error(err)
		} else if info.Mode() != before.Mode() {
			t.Errorf("mode = %v; want %v", info.Mode(), before.Mode())
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("the link is gone: %v", err)
		}
		if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 1 {
			t.Errorf("%d files beside qbs, %v; want none left over", len(entries), err)
		}
	}

	carrying := func(script string) string { return string(machine.Carrying(t, script)) }
	const script = "#!/bin/sh\necho qbs 1.2.3\n"
	next := carrying(script)
	whole := archiveOf(t, name, next)
	for why, archive := range map[string][]byte{
		"not an archive": []byte("404"),
		"no qbs":         archiveOf(t, "other", "x"),
		"cut short":      whole[:len(whole)/2],
		"does not start": archiveOf(t, name, "not a program"),
		"fails":          archiveOf(t, name, carrying(script+"exit 1\n")),
		"is not qbs":     archiveOf(t, name, carrying("#!/bin/sh\necho hello\n")),
	} {
		if err := executable.Replace(archive); err == nil {
			t.Errorf("%s: Replace worked, want an error", why)
		}
		check("installed")
	}
	if err := executable.Replace(whole); err != nil {
		t.Fatal(err)
	}
	check(next)
}

func TestReplaceableLooksAtTheFolderThatTheLinkPointsTo(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write everywhere")
	}
	dir := t.TempDir()
	path, link := filepath.Join(dir, "bin", "qbs"), filepath.Join(dir, "qbs")
	if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	executable := data.Executable{Path: func() (string, error) { return link, nil }}
	replaceable := func(want bool) {
		t.Helper()
		if got := executable.Replaceable(); got != want {
			t.Errorf("Replaceable = %v, want %v", got, want)
		}
	}
	replaceable(true)
	open := machine.CloseFolder(t, filepath.Dir(path))
	replaceable(false)
	open()
	replaceable(true)
	if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 1 {
		t.Errorf("asking left %d files, %v", len(entries), err)
	}
}

func TestFinishTellsWhatIsBeingDoneFromWhatWasDone(t *testing.T) {
	long := strings.Repeat("x", 1<<20) // more than fits in a pipe
	path := machine.Script(t, filepath.Join(t.TempDir(), "qbs"), "#!/bin/sh\n[ \"$*\" = finish-update ] || exit 9\necho updating the skills >&2\necho updated the skills\necho something else >&2\necho "+long+" >&2\nexit 3\n")
	var doing []string
	report := func(what string) { doing = append(doing, what) }
	executable := data.Executable{Path: func() (string, error) { return path, nil }}
	if lines, status := executable.Finish(report); lines != "updated the skills\n" || status != 3 || !slices.Equal(doing, []string{"updating the skills"}) {
		t.Errorf("Finish = %q, %d and said that it was %q", lines, status, doing)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if lines, status := executable.Finish(report); lines != "" || status != -1 {
		t.Errorf("one that is not there: %q, %d", lines, status)
	}
}
