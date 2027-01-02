package data_test

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// large is the file with text at path, as Git LFS keeps it.
func large(path, text string) domain.LargeFile {
	return domain.LargeFile{Path: path, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(text))), Size: int64(len(text))}
}

// points is the pointer that Git LFS has in the history for a file with text.
func points(text string) string {
	file := large("", text)
	return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", file.SHA256, file.Size)
}

// stored is the path of the large file with text below the folder of a repository.
func stored(repository, text string) string {
	return filepath.Join(repository, "lfs", "objects", filepath.FromSlash(large("", text).At()))
}

// keeps has the project's own Git LFS keep text.
func (l lane) keeps(text string) {
	l.Helper()
	at := stored(filepath.Join(l.project.Code, ".git"), text)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		l.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o444); err != nil {
		l.Fatal(err)
	}
}

// holds expects the file at path to be text, or not to be there when text is "".
func holds(t *testing.T, path, text string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if text == "" && !os.IsNotExist(err) || text != "" && (err != nil || string(got) != text) {
		t.Errorf("%s says %q, %v, and not %q", path, got, err, text)
	}
}

const tracked = "*.png filter=lfs diff=lfs merge=lfs -text\n"

// A worker gets the large files of the project themselves, and what it makes of them comes back.
func TestLargeFilesGoToAWorkerAndComeBack(t *testing.T) {
	l := newLane(t)
	l.keeps("a ship")
	l.commit(map[string]string{".gitattributes": tracked, "ship.png": points("a ship"), "twin.png": points("a ship"), "far.png": points("far away"), "gone.png": points("gone")})
	l.git(l.project.Code, "rm", "-q", "gone.png")
	l.git(l.project.Code, "commit", "-qm", "Without it")
	l.git(l.project.Code, "push", "-q", "origin", "next")

	id := l.start("012-crane", `!run test "$(cat ship.png)" = "a ship" && test "$(cat twin.png)" = "a ship"`, "!run grep -q '^oid sha256' far.png",
		// It also moves one that is not here, and has one back that the project had before.
		"!run printf 'a crane' >crane.png; printf ' with sails' >>ship.png; mv far.png near.png; git show HEAD~1:gone.png >gone.png", allChecked)
	worker, _ := l.run(id)
	if worker.State != domain.Finished || len(worker.Changes) != 5 {
		t.Fatalf("it ended as %+v", worker)
	}
	said := ""
	for _, step := range worker.Steps {
		said += step.Text + "\n"
	}
	if !strings.Contains(said, "1 large file is not on this computer") || !strings.Contains(said, "git lfs pull") {
		t.Errorf("the steps do not say what it did not get:\n%s", said)
	}
	own := filepath.Join(l.project.Code, ".git")
	holds(t, stored(own, "a crane"), "") // the project is as it was

	if _, err := usecases.NewCopyWorkUseCase(l.kept, l.code).Execute(t.Context(), usecases.CopyWorkInput{Project: l.project, ID: id}); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"crane.png": "a crane", "ship.png": "a ship with sails", "twin.png": "a ship", "near.png": points("far away")} {
		holds(t, filepath.Join(l.worker(id).Copy, name), text)
	}

	brought := l.bringIn(id)
	if brought.Done == nil || brought.Worker.Brought.Large != 4 || !strings.Contains(brought.Worker.Brought.LargeNote(), "4 large files show as small text files") {
		t.Fatalf("bringing it in: %+v", brought)
	}
	l.says("crane.png", points("a crane"))
	holds(t, stored(own, "a crane"), "a crane")
	holds(t, stored(own, "a ship with sails"), "a ship with sails")
	holds(t, stored(own, "a ship"), "a ship")
	for path := range everything(t, l.project.Code) {
		if strings.Contains(path, ".qbs-") {
			t.Errorf("it left %s", path)
		}
	}
	// The next worker, and what the chat runs, have it.
	if next, _ := l.run(l.start("013-rope", `!run test "$(cat crane.png)" = "a crane"`, allChecked)); next.State != domain.Finished || next.Made != "" {
		t.Errorf("the next one: %+v", next)
	}
	tries := usecases.NewTryWorkUseCase(l.kept, l.shift, l.code, l.rooms, "Claude")
	tried, err := tries.Execute(t.Context(), usecases.TryWorkInput{Project: l.project, Command: "cat crane.png"})
	if err != nil || !strings.HasPrefix(tried.Said, "a crane\n2 large files are not on this computer") {
		t.Errorf("what the chat ran: %+v, %v", tried, err)
	}
	if tried, err = tries.Execute(t.Context(), usecases.TryWorkInput{Project: l.project, ID: id, Command: "cat crane.png"}); err != nil || !strings.HasPrefix(tried.Said, "a crane\n") {
		t.Errorf("what it ran on work that is in the project: %+v, %v", tried, err)
	}
}

// What a worker went on with after it ended has its large files too, though the project does not.
func TestAWorkerThatGoesOnHasItsLargeFiles(t *testing.T) {
	l := newLane(t)
	l.calls.Run = func(context.Context, domain.Project, <-chan struct{}) error { return nil } // the chat that hears of it
	l.commit(map[string]string{".gitattributes": tracked})
	id := l.start("012-crane", "!run printf 'a crane' >crane.png", allChecked)
	l.run(id)
	if told, err := usecases.NewTellWorkerUseCase(l.kept, l.shift, nil).Execute(usecases.TellWorkerInput{Project: l.project, ID: id, Message: `!run test "$(cat crane.png)" = "a crane" && printf ' with a rope' >>crane.png`}); err != nil || !told.Again {
		t.Fatal(told, err)
	}
	l.run(id)
	if brought := l.bringIn(id); brought.Merged.Brought.Large != 1 {
		t.Fatalf("bringing it in: %+v", brought)
	}
	holds(t, stored(filepath.Join(l.project.Code, ".git"), "a crane with a rope"), "a crane with a rope")
}

// The user's own Git LFS has the files themselves in the folder, not their pointers. A worker's change of
// one comes in all the same, and only what the user did not change goes.
func TestAChangedLargeFileComesInWhereTheUserHasIt(t *testing.T) {
	for name, c := range map[string]struct {
		folder  map[string]string // what is there when the work comes in
		gone    bool              // the folder has the only copy
		unsaved string
	}{
		"as it was":                    {folder: map[string]string{"ship.png": "a ship"}},
		"changed by the user":          {folder: map[string]string{"ship.png": "my own"}, unsaved: "ship.png"},
		"with another file in the way": {folder: map[string]string{"ship.png": "a ship", "main.txt": "mine\n"}, unsaved: "main.txt"},
		"as the only copy of it":       {folder: map[string]string{"ship.png": "a ship"}, gone: true, unsaved: "ship.png"},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLane(t)
			own := filepath.Join(l.project.Code, ".git")
			l.keeps("a ship")
			l.commit(map[string]string{".gitattributes": tracked, "ship.png": points("a ship")})
			id := l.start("012-crane", "!run printf ' with sails' >>ship.png; echo four >>main.txt", allChecked)
			l.run(id)
			for path, text := range c.folder {
				l.write(path, text)
			}
			if c.gone {
				if err := os.Remove(stored(own, "a ship")); err != nil {
					t.Fatal(err)
				}
			}
			brought := l.bringIn(id)
			if c.unsaved != "" {
				if len(brought.Merged.Unsaved) != 1 || brought.Merged.Unsaved[0] != c.unsaved {
					t.Errorf("bringing it in: %+v", brought.Merged)
				}
				for path, text := range c.folder {
					l.says(path, text)
				}
				return
			}
			if brought.Done == nil {
				t.Fatalf("bringing it in: %+v", brought.Merged)
			}
			l.says("ship.png", points("a ship with sails"))
			holds(t, stored(own, "a ship with sails"), "a ship with sails")
			if said := l.git(l.project.Code, "status", "--porcelain"); said != "" {
				t.Errorf("the folder is not what its history says: %s", said)
			}
		})
	}
}

// What would leave the project without a large file, or have the user's Git LFS talk to another
// server, does not come in, and the project stays as it is.
func TestWorkThatWouldLoseLargeFilesStaysOut(t *testing.T) {
	const elsewhere = "[lfs]\n\turl = https://elsewhere.example/lfs\n"
	for name, c := range map[string]struct {
		task, says string
		before     map[string]string
		storage    string
	}{
		"a pointer to nothing":             {task: "printf '" + points("made up") + "' >a.png", says: `The large file "a.png" is missing`},
		"several of them":                  {task: "printf '" + points("made up") + "' >a.png; printf '" + points("this too") + "' >b.png", says: `The large files "a.png" and 1 more are missing`},
		"one that Git LFS reads too":       {task: "printf '" + strings.Replace(points("made up"), "size ", "ext-0-a sha256:"+strings.Repeat("b", 64)+"\n\nsize 0", 1) + "' >a.png", says: `The large file "a.png" is missing`},
		"one larger than any file":         {task: "printf '" + strings.Replace(points("made up"), "size 7", "size 1000000000000000000", 1) + "' >a.png", says: `The large file "a.png" is missing`},
		"another server":                   {task: "printf '[lfs]' >.lfsconfig", says: `It changes ".lfsconfig"`},
		"another server in place of one":   {task: "echo >>.lfsconfig", says: `It changes ".lfsconfig"`, before: map[string]string{".lfsconfig": elsewhere}},
		"no server any more":               {task: "rm .lfsconfig", says: `It changes ".lfsconfig"`, before: map[string]string{".lfsconfig": elsewhere}},
		"another spelling of its settings": {task: "printf '[lfs]' >.LFSconfig", says: `It changes ".LFSconfig"`},
		"files kept outside the project":   {task: "printf 'a crane' >crane.png", says: "lfs.storage", storage: "elsewhere"},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLane(t)
			l.commit(map[string]string{".gitattributes": tracked})
			if c.before != nil {
				l.commit(c.before)
			}
			if c.storage != "" {
				l.git(l.project.Code, "config", "lfs.storage", filepath.Join(l.home, c.storage))
			}
			id := l.start("012-crane", "!run "+strings.ReplaceAll(c.task, "\n", `\n`), allChecked)
			l.run(id)
			before := l.git(l.project.Code, "rev-parse", "next")
			if brought := l.bringIn(id); !strings.Contains(brought.Merged.Refusal, c.says) || brought.Merged.Brought.Commit != "" {
				t.Errorf("bringing it in: %+v", brought.Merged)
			}
			if l.git(l.project.Code, "rev-parse", "next") != before || l.git(l.project.Code, "status", "--porcelain") != "" {
				t.Error("the project changed")
			}
			if _, err := os.Stat(filepath.Join(l.home, "elsewhere")); err == nil {
				t.Error("qbs wrote outside the project")
			}
		})
	}
}

// Of the user's own files only those in the project's .git go to a worker, and only when they are what
// they are called.
func TestNoOtherFileGoesToAWorkerAsALargeOne(t *testing.T) {
	l := newLane(t)
	own := filepath.Join(l.project.Code, ".git")
	l.keeps("a ship")
	if err := errors.Join(os.Chmod(stored(own, "a ship"), 0o644), os.WriteFile(stored(own, "a ship"), []byte("A SHIP"), 0o644)); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(l.home, "outside")
	if err := errors.Join(os.MkdirAll(outside, 0o755), os.WriteFile(filepath.Join(outside, large("", "a key").SHA256), []byte("a key"), 0o644), os.MkdirAll(filepath.Dir(filepath.Dir(stored(own, "a key"))), 0o755)); err != nil {
		t.Fatal(err)
	}
	machine.Link(t, outside, filepath.Dir(stored(own, "a key")))
	l.commit(map[string]string{".gitattributes": tracked, "ship.png": points("a ship"), "key.png": points("a key")})
	base := l.git(l.project.Code, "rev-parse", "next")
	if err := l.code.Pack(t.Context(), l.project, base, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if here, away, err := l.code.Large(t.Context(), l.project, base, base); err != nil || here != nil || len(away) != 2 {
		t.Errorf("here are %v, and away %v, %v", here, away, err)
	}
}

// A worker can write a pointer to a file that it knows from the history alone. It does not get that.
func TestAWorkerGetsNoLargeFileByPointingAtIt(t *testing.T) {
	l := newLane(t)
	l.calls.Run = func(context.Context, domain.Project, <-chan struct{}) error { return nil } // the chat that hears of it
	l.keeps("a key")
	l.keeps("a ship")
	l.commit(map[string]string{".gitattributes": tracked, "ship.png": points("a ship")})
	id := l.start("012-crane", "!run printf '"+strings.ReplaceAll(points("a key"), "\n", `\n`)+"' >key.png; cp ship.png second.png", allChecked)
	l.run(id)
	if told, err := usecases.NewTellWorkerUseCase(l.kept, l.shift, nil).Execute(usecases.TellWorkerInput{Project: l.project, ID: id, Message: `!run cp key.png got.txt; cp second.png second.txt`}); err != nil || !told.Again {
		t.Fatal(told, err)
	}
	worker, _ := l.run(id)
	for path, text := range map[string]string{"got.txt": "sha256", "second.txt": "a ship"} {
		if said, err := l.code.Difference(t.Context(), l.project, worker, path); err != nil || !strings.Contains(said, text) || strings.Contains(said, "a key") {
			t.Errorf("%s says %q, %v", path, said, err)
		}
	}
}

// The archive that comes out of a sandbox is what a worker says. Nothing counts in it but the
// contents of a file that qbs asked for.
func TestWhatASandboxSendsAsLargeFiles(t *testing.T) {
	const crane = "a crane"
	asked := large("crane.png", crane)
	file := func(name, text string) tar.Header {
		return tar.Header{Typeflag: tar.TypeReg, Name: name, Size: int64(len(text)), Mode: 0o644}
	}
	for name, c := range map[string]struct {
		head  tar.Header
		text  string
		kept  bool
		wrong string
	}{
		"the file":                       {head: file(asked.At(), crane), text: crane, kept: true},
		"the file, by a path of its own": {head: file("../../../"+asked.SHA256, crane), text: crane, kept: true},
		"other contents":                 {head: file(asked.At(), crane), text: "a CRANE"},
		"another size":                   {head: file(asked.At(), "a crane and more"), text: "a crane and more"},
		"one that nobody asked for":      {head: file(large("", "a key").At(), "a key"), text: "a key"},
		"a path out of the folder":       {head: file("../../config", "[core]"), text: "[core]"},
		"a link":                         {head: tar.Header{Typeflag: tar.TypeSymlink, Name: asked.At(), Linkname: "/etc/passwd"}},
		"no archive":                     {text: strings.Repeat("no archive", 100), wrong: "does not take"},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLane(t)
			base := l.git(l.project.Code, "rev-parse", "next")
			if err := l.code.Pack(t.Context(), l.project, base, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			before := everything(t, l.home)
			var archive bytes.Buffer
			if c.wrong == "" {
				out := tar.NewWriter(&archive)
				_ = out.WriteHeader(&c.head)
				_, _ = out.Write([]byte(c.text))
				if err := out.Close(); err != nil {
					t.Fatal(err)
				}
			} else {
				archive.WriteString(c.text)
			}
			err := l.code.KeepLarge(t.Context(), l.project, []domain.LargeFile{asked}, &archive)
			if c.wrong == "" && err != nil || c.wrong != "" && (err == nil || !strings.Contains(err.Error(), c.wrong)) {
				t.Fatal(err)
			}
			made, _ := filepath.Glob(filepath.Join(l.home, "lanes", "*", "made.git"))
			if c.kept {
				holds(t, stored(made[0], crane), crane)
				before[stored(made[0], crane)] = true
			}
			for path := range everything(t, l.home) {
				if !before[path] {
					t.Errorf("it wrote %s", path)
				}
			}
		})
	}

	// One that says it is larger than all that qbs takes writes nothing, though little of it is sent.
	l := newLane(t)
	if err := l.code.Pack(t.Context(), l.project, l.git(l.project.Code, "rev-parse", "next"), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	huge := domain.LargeFile{Path: "huge.png", SHA256: asked.SHA256, Size: 5 << 30}
	var archive bytes.Buffer
	if err := tar.NewWriter(&archive).WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: huge.At(), Size: huge.Size}); err != nil {
		t.Fatal(err)
	}
	if err := l.code.KeepLarge(t.Context(), l.project, []domain.LargeFile{huge}, &archive); err == nil || !strings.Contains(err.Error(), "more than 4 GB") {
		t.Error(err)
	}
}

// everything returns the paths of all files below dir.
func everything(t *testing.T, dir string) map[string]bool {
	t.Helper()
	all := map[string]bool{}
	if err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			all[path] = true
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return all
}
