package data_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/sandboxes/data"
	"github.com/apourman/qbs/core/sandboxes/domain"
	files "github.com/apourman/qbs/core/shared/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// packed is a release with files in it, each with its name as content.
func packed(t *testing.T, names ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	to := tar.NewWriter(zipped)
	for _, name := range names {
		if err := to.WriteHeader(&tar.Header{Name: name, Size: int64(len(name)), Mode: 0o644, Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := to.Write([]byte(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(to.Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// maker downloads what serve answers, and expects release.
func maker(t *testing.T, release []byte, serve http.HandlerFunc) (data.Maker, string) {
	t.Helper()
	server := httptest.NewServer(serve)
	t.Cleanup(server.Close)
	sum, dir := sha256.Sum256(release), filepath.Join(t.TempDir(), "sandboxes")
	return data.Maker{Sandboxes: files.Microsandbox{Dir: dir}, Client: server.Client(), Release: data.Release{URL: server.URL, SHA256: hex.EncodeToString(sum[:])}}, dir
}

func TestFetchInstallsOnlyTheFileThatWasTested(t *testing.T) {
	good := packed(t, "msb", "libkrunfw.so.5")
	asked := 0
	m, dir := maker(t, good, func(w http.ResponseWriter, _ *http.Request) { asked++; _, _ = w.Write(good) })
	last := 0
	for range 2 {
		if err := m.Fetch(t.Context(), func(percent int) { last = percent }); err != nil {
			t.Fatal(err)
		}
	}
	if asked != 1 || last != 100 {
		t.Errorf("it was asked for %d times, and got to %d%%", asked, last)
	}
	for _, name := range []string{"bin/msb", "lib/libkrunfw.so.5"} {
		if got, err := os.ReadFile(filepath.Join(dir, "program-"+data.Version, name)); string(got) != filepath.Base(name) || err != nil {
			t.Errorf("%s holds %q, %v", name, got, err)
		}
	}
	if ready, err := m.Ready(); ready != domain.No || err != nil {
		t.Errorf("without an image it is %q, %v", ready, err)
	}

	for name, c := range map[string]struct {
		expected []byte
		serve    http.HandlerFunc
	}{
		"another file":       {good, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(packed(t, "msb", "libkrunfw.so.6")) }},
		"half of it":         {good, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(good[:len(good)/2]) }},
		"no such file":       {good, http.NotFound},
		"no library":         {packed(t, "msb"), nil},
		"a file outside":     {packed(t, "msb", "../libkrunfw.so"), nil},
		"a file in a folder": {packed(t, "msb", "lib/libkrunfw.so"), nil},
	} {
		if c.serve == nil {
			c.serve = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(c.expected) }
		}
		m, dir := maker(t, c.expected, c.serve)
		if err := m.Fetch(t.Context(), func(int) {}); err == nil {
			t.Errorf("%s was installed", name)
		}
		if left, err := os.ReadDir(dir); len(left) > 0 || err != nil {
			t.Errorf("%s left %v, %v", name, left, err)
		}
	}
}

func TestReadyKnowsWhatAnOlderQbsSetUp(t *testing.T) {
	made := files.Microsandbox{Dir: t.TempDir()}
	m := data.NewMaker(made)
	if err := made.Use(files.InUse{Program: "program-0.1.0", Image: "qbs-old"}); err != nil {
		t.Fatal(err)
	}
	if ready, err := m.Ready(); ready != domain.Older || err != nil {
		t.Errorf("it is %q, %v", ready, err)
	}
	if err := os.WriteFile(filepath.Join(made.Dir, "in-use.json"), []byte(`{"program":"../elsewhere","image":"qbs-old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if ready, err := m.Ready(); ready != domain.No || err == nil {
		t.Errorf("a program outside the folder: %q, %v", ready, err)
	}
}

func TestDiskCountsWhatIsUsed(t *testing.T) {
	made := files.Microsandbox{Dir: filepath.Join(t.TempDir(), "sandboxes")}
	m := data.NewMaker(made)
	if disk, err := m.Disk(); disk != 0 || err != nil {
		t.Errorf("before anything is there: %d, %v", disk, err)
	}
	if err := os.MkdirAll(made.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(made.Dir, "file"), bytes.Repeat([]byte("qbs"), 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if disk, err := m.Disk(); disk < 3<<20 || disk > 4<<20 || err != nil {
		t.Errorf("a file of 3 MB takes %d, %v", disk, err)
	}
}

// broken has a program in place of msb that says answers.
func broken(t *testing.T, script string) (data.Maker, string) {
	t.Helper()
	made := files.Microsandbox{Dir: filepath.Join(t.TempDir(), "sandboxes")}
	bin := filepath.Join(made.Dir, "program-"+data.Version, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	machine.Script(t, filepath.Join(bin, "msb"), "#!/bin/sh\n"+script)
	return data.NewMaker(made), made.Dir
}

func TestRemoveDeletesWhatIsBroken(t *testing.T) {
	const listed = `case $1 in list) echo '[{"name":"good","status":"Running"},{"name":"stuck","status":"Running"}]' ;; `
	for name, c := range map[string]struct {
		script string
		want   error
	}{
		"nothing is wrong":          {listed + `remove) ;; *) exit 1 ;; esac`, nil},
		"one cannot be looked into": {listed + `inspect) exit 1 ;; esac`, nil},
		"one cannot be ended":       {listed + `remove) [ "$4" != stuck ] ;; esac`, domain.Unended{"stuck"}},
		"they cannot be listed":     {`exit 1`, domain.Unended(nil)},
		"the list cannot be read":   {`echo nonsense`, domain.Unended(nil)},
		"the program does not run":  {`kill -9 $$`, domain.Unended(nil)},
	} {
		t.Run(name, func(t *testing.T) {
			m, dir := broken(t, c.script)
			if err := m.Remove(t.Context()); !reflect.DeepEqual(err, c.want) {
				t.Errorf("Remove: %v, want %v", err, c.want)
			}
			if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the folder is still there: %v", err)
			}
		})
	}
}

func TestRemoveSaysWhenNothingTellsWhichRun(t *testing.T) {
	m, dir := broken(t, `exit 0`)
	if err := os.WriteFile(filepath.Join(dir, "in-use.json"), []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "program-"+data.Version)
	if err := os.RemoveAll(program); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove(t.Context()); !reflect.DeepEqual(err, domain.Unended(nil)) {
		t.Errorf("Remove: %v", err)
	}
}

func TestRemoveThatCannotDeleteDoesNotSayThatItDid(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("no folder can be made that this user cannot delete")
	}
	m, dir := broken(t, `case $1 in list) echo '[{"name":"stuck","status":"Running"}]' ;; *) exit 1 ;; esac`)
	locked := filepath.Join(dir, "locked")
	if err := errors.Join(os.Mkdir(locked, 0o700), os.WriteFile(filepath.Join(locked, "file"), nil, 0o600), os.Chmod(locked, 0o500)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	err := m.Remove(t.Context())
	if _, all := errors.AsType[domain.Unended](err); all || err == nil || !strings.Contains(err.Error(), "could not end stuck, so not everything could be deleted") {
		t.Errorf("Remove: %v", err)
	}
}
