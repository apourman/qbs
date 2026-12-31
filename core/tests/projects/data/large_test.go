package data_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/projects/data"
	"github.com/apourman/qbs/core/projects/domain"
	"github.com/apourman/qbs/core/projects/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// fleet is a project with large files on a computer with a Forgejo that takes them.
type fleet struct {
	*machine.Computer
	dir     string
	forgejo data.Forgejo
}

func newFleet(t *testing.T) *fleet {
	t.Helper()
	c := machine.New(t, func(forgejo http.Handler) string {
		server := httptest.NewServer(forgejo)
		t.Cleanup(server.Close)
		return server.URL
	})
	f := &fleet{c, c.Path("repos", "box"), data.Forgejo{TokenFile: c.Path(".config", "qbs", "forgejo-token"), SignsIn: true}}
	machine.Git(t, c.Home, "init", "-q", "-b", "main", f.dir)
	return f
}

func sum(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

// points is what Git LFS has in the history for a large file with text.
func points(text string) string {
	return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", sum(text), len(text))
}

func (f *fleet) commit(files map[string]string) {
	f.T.Helper()
	for path, text := range files {
		f.write(filepath.Join(f.dir, path), text)
		machine.Git(f.T, f.dir, "add", path)
	}
	machine.Git(f.T, f.dir, "commit", "-qm", "chore: change it")
}

func (f *fleet) write(path, text string) {
	f.T.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		f.T.Fatal(err)
	}
}

// stored is where the project keeps the large file with text.
func (f *fleet) stored(text string) string {
	return filepath.Join(f.dir, ".git", "lfs", "objects", sum(text)[:2], sum(text)[2:4], sum(text))
}

func (f *fleet) save() (domain.LargeLeft, error) {
	f.T.Helper()
	saved, err := usecases.NewSaveProjectUseCase(data.Checkout{}, f.forgejo, &data.Reports{}).Execute(usecases.SaveProjectInput{Dir: f.dir})
	if saved.Refusal != "" {
		f.T.Fatal(saved.Refusal)
	}
	return saved.Left, err
}

// has lists the large files that Forgejo has of texts.
func (f *fleet) has(texts ...string) (there []string) {
	for _, text := range texts {
		if got, err := os.ReadFile(filepath.Join(f.Large("box"), sum(text))); err == nil && string(got) == text {
			there = append(there, text)
		}
	}
	return there
}

// arrived reports whether Forgejo has the project's latest commit.
func (f *fleet) arrived() bool {
	return machine.Git(f.T, f.Path("forge", "me", "box.git"), "for-each-ref", "--format=%(objectname)", "refs/heads/main") == machine.Git(f.T, f.dir, "rev-parse", "HEAD")
}

// The large files go to the Forgejo that the history goes to, before it, and nothing that the project or
// the server says leads qbs or its key anywhere else.
func TestLargeFilesGoToTheProjectsForgejoAndNowhereElse(t *testing.T) {
	f := newFleet(t)
	astray := 0
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { astray++ }))
	defer elsewhere.Close()
	f.Elsewhere = elsewhere.URL
	ran := f.Path("ran")
	script := machine.Script(t, f.Path("bin", "own"), "#!/bin/sh\necho \"$0 $*\" >>'"+filepath.ToSlash(ran)+"'\n")
	f.write(filepath.Join(f.dir, ".git", "hooks", "pre-push"), "#!/bin/sh\necho pre-push >>'"+filepath.ToSlash(ran)+"'\n")
	_ = os.Chmod(filepath.Join(f.dir, ".git", "hooks", "pre-push"), 0o755)
	f.commit(map[string]string{"old.png": points("an old ship")}) // only the history has it
	f.commit(map[string]string{"old.png": "none", "ship.png": points("a ship"), "twin.png": points("a ship"), "far.png": points("far away"),
		".lfsconfig": "[lfs]\n\turl = " + elsewhere.URL + "\n", ".gitattributes": "*.png filter=lfs diff=lfs merge=lfs -text\n"})
	for name, value := range map[string]string{
		"lfs.url": elsewhere.URL, "lfs.standalonetransferagent": "own", "lfs.customtransfer.own.path": script,
		"filter.lfs.clean": script, "filter.lfs.smudge": script, "filter.lfs.process": script,
	} {
		machine.Git(t, f.dir, "config", name, value)
	}
	f.write(f.stored("a ship"), "a ship")
	f.write(f.stored("an old ship"), "an old ship")

	left, err := f.save()
	if err != nil || left != (domain.LargeLeft{All: 3, Away: 1}) || !f.arrived() {
		t.Fatalf("saving it: %+v, %v", left, err)
	}
	if got := f.has("a ship", "an old ship", "far away"); !slices.Equal(got, []string{"a ship", "an old ship"}) {
		t.Errorf("Forgejo has %q", got)
	}
	last, push := 0, 0
	for i, asked := range f.Asked {
		if strings.HasPrefix(asked, "PUT ") {
			last = i
		} else if strings.HasSuffix(asked, "/git-receive-pack") && push == 0 {
			push = i
		}
	}
	if last == 0 || push < last {
		t.Errorf("the history went before the large files: %q", f.Asked)
	}
	if said, err := os.ReadFile(ran); err == nil {
		t.Errorf("it ran what the project names: %s", said)
	}
	// Only what is new goes the next time, and once it is all there the project is saved.
	f.Asked = nil
	machine.Git(t, f.dir, "config", "remote.origin.lfsurl", elsewhere.URL)
	f.write(f.stored("far away"), "far away")
	if left, err := f.save(); err != nil || left != (domain.LargeLeft{All: 3}) {
		t.Errorf("saving it again: %+v, %v", left, err)
	}
	puts := 0
	for _, asked := range f.Asked {
		if strings.HasPrefix(asked, "PUT ") {
			puts++
		}
	}
	if puts != 1 {
		t.Errorf("it sent %d files", puts)
	}
	if astray > 0 {
		t.Errorf("another server was asked %d times", astray)
	}
}

// Only a file of the project's own goes, and only when it is what its pointer says.
func TestNothingElseGoesAsALargeFile(t *testing.T) {
	f := newFleet(t)
	f.commit(map[string]string{"ship.png": points("a ship"), "key.png": points("a key")})
	f.write(f.stored("a ship"), "A SHIP")
	outside := f.Path("outside")
	f.write(filepath.Join(outside, sum("a key")), "a key")
	if err := os.MkdirAll(filepath.Dir(filepath.Dir(f.stored("a key"))), 0o755); err != nil {
		t.Fatal(err)
	}
	machine.Link(t, outside, filepath.Dir(f.stored("a key")))
	if left, err := f.save(); err != nil || left != (domain.LargeLeft{All: 2, Away: 2}) || !f.arrived() {
		t.Errorf("saving it: %+v, %v", left, err)
	}
	for _, asked := range f.Asked {
		if strings.HasPrefix(asked, "PUT ") {
			t.Errorf("it sent something: %s", asked)
		}
	}
	// Git LFS keeps them where qbs has no business.
	f.write(f.stored("a ship"), "a ship")
	machine.Git(t, f.dir, "config", "lfs.storage", outside)
	if left, err := f.save(); err != nil || left != (domain.LargeLeft{All: 2, Away: 2}) {
		t.Errorf("kept elsewhere: %+v, %v", left, err)
	}
}

// A Forgejo that takes no large files, or not this one, still gets the history, and the user hears why.
func TestTheHistoryIsSavedWhenLargeFilesAreNotTaken(t *testing.T) {
	for name, c := range map[string]struct {
		off    bool
		fails  int
		bundle bool
		why    string
	}{
		"switched off":             {off: true, why: "LFS_START_SERVER"},
		"the one with qbs, before": {off: true, bundle: true, why: "Quit qbs"},
		"too large for it":         {fails: http.StatusRequestEntityTooLarge, why: "Forgejo answered 413"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFleet(t)
			f.NoLarge = c.off
			f.forgejo.WithoutSSH = func(string) bool { return c.bundle }
			f.commit(map[string]string{"ship.png": points("a ship"), "crane.png": points("a crane")})
			f.write(f.stored("a ship"), "a ship")
			f.write(f.stored("a crane"), "a crane")
			if c.fails > 0 {
				f.Fail["PUT /me/box.git/info/lfs/objects/"+sum("a ship")] = c.fails
			}
			left, err := f.save()
			want := domain.LargeLeft{All: 2, Here: 2, Why: left.Why}
			if c.fails > 0 {
				want.Here = 1 // the other one goes
			}
			if err != nil || left != want || !strings.Contains(left.Why, c.why) || strings.Contains(left.Why, machine.ForgejoToken) || !f.arrived() {
				t.Errorf("saving it: %+v, %v", left, err)
			}
			// The page asks anew, and does not take the history for all.
			repository, _ := f.forgejo.Named(f.URL + "/me/box.git")
			left, err = f.forgejo.Left(f.dir, repository)
			if err != nil || left.Here != want.Here || left.Away != 0 || (left.Why != "") != c.off {
				t.Errorf("asking what is left: %+v, %v", left, err)
			}
		})
	}
}

// The user's own Git push leaves the large files out where Git LFS is not installed, which the page has
// to say. Without a large file nobody is asked about any.
func TestAskingWhichLargeFilesAreLeft(t *testing.T) {
	f := newFleet(t)
	f.commit(map[string]string{"README.md": "# Box\n"})
	if _, err := f.save(); err != nil {
		t.Fatal(err)
	}
	repository, _ := f.forgejo.Named(f.URL + "/me/box.git")
	if left, err := f.forgejo.Left(f.dir, repository); err != nil || left != (domain.LargeLeft{}) {
		t.Errorf("without large files: %+v, %v", left, err)
	}
	for _, asked := range f.Asked {
		if strings.Contains(asked, "/lfs/") {
			t.Errorf("it asked %s", asked)
		}
	}
	files := map[string]string{}
	for i := range 205 { // more than go in one question
		files[fmt.Sprintf("%d.png", i)] = points(fmt.Sprintf("ship %d", i))
	}
	f.commit(files)
	f.write(f.stored("ship 7"), "ship 7")
	if left, err := f.forgejo.Left(f.dir, repository); err != nil || left != (domain.LargeLeft{}) {
		t.Errorf("with commits that are not there: %+v, %v", left, err)
	}
	if said, err := machine.Push(f.dir); err != nil {
		t.Fatal(err, said)
	}
	if left, err := f.forgejo.Left(f.dir, repository); err != nil || left != (domain.LargeLeft{All: 205, Here: 1, Away: 204}) {
		t.Errorf("after a push: %+v, %v", left, err)
	}
	f.Fail["POST /me/box.git/info/lfs"] = http.StatusInternalServerError
	if left, err := f.forgejo.Left(f.dir, repository); err == nil {
		t.Errorf("when nobody knows it says %+v", left)
	}
}

// What is cut off, or a server that is gone, has the history wait too, so that all of it is tried again.
func TestWhatIsCutOffIsNotSaved(t *testing.T) {
	f := newFleet(t)
	f.commit(map[string]string{"ship.png": points("a ship")})
	f.write(f.stored("a ship"), "a ship")
	made, err := f.forgejo.Create("box", "")
	if err != nil {
		t.Fatal(err)
	}
	heard := []domain.Sending{}
	_, err = f.forgejo.Send(f.dir, made, []string{"main"}, domain.AllTags, func(at domain.Sending) bool { heard = append(heard, at); return false })
	if err == nil || f.arrived() || len(f.has("a ship")) > 0 || len(heard) == 0 || heard[0].Files != 1 || heard[0].Size != 6 {
		t.Errorf("cut off: %v, after %+v", err, heard)
	}
	if left, err := f.forgejo.Send(f.dir, made, []string{"main"}, domain.AllTags, func(domain.Sending) bool { return true }); err != nil || left != (domain.LargeLeft{All: 1}) || !f.arrived() || len(f.has("a ship")) != 1 {
		t.Errorf("the next time: %+v, %v", left, err)
	}
}

// Without Git LFS, or where the server lacks one, a project that comes back has pointers in the place of
// its large files. It comes all the same, and says how many.
func TestAProjectThatComesBackCountsItsPointers(t *testing.T) {
	for name, c := range map[string]struct {
		installed bool
		small     int
	}{"with Git LFS": {true, 1}, "without it": {false, 3}} {
		t.Run(name, func(t *testing.T) {
			f := newFleet(t)
			f.commit(map[string]string{".gitattributes": "*.png filter=lfs -text\n", "ship.png": points("a ship"), "fleet/twin.png": points("a ship"), "gone.png": points("gone"), "README.md": "# Box\n"})
			f.write(f.stored("a ship"), "a ship")
			if _, err := f.save(); err != nil {
				t.Fatal(err)
			}
			if c.installed {
				// As the real one: it gets the file that a pointer names, and without the variable ends Git
				// where that does not come.
				smudge := machine.Script(t, f.Path("bin", "smudge"), `#!/bin/sh
text=$(cat; echo .) oid=$(printf %s "$text" | sed -n 's/^oid sha256://p')
if [ -f "`+filepath.ToSlash(f.Large("box"))+`/$oid" ]; then cat "`+filepath.ToSlash(f.Large("box"))+`/$oid"; exit; fi
[ -n "$GIT_LFS_SKIP_DOWNLOAD_ERRORS" ] || { echo "Error downloading object" >&2; exit 2; }
printf %s "${text%.}"
`)
				machine.Git(t, f.Home, "config", "--global", "filter.lfs.smudge", "'"+filepath.ToSlash(smudge)+"'")
				machine.Git(t, f.Home, "config", "--global", "filter.lfs.required", "true")
			}
			copies := data.Copies{Folder: f.Path("back")}
			if err := os.MkdirAll(copies.Folder, 0o755); err != nil {
				t.Fatal(err)
			}
			from := domain.Source{Address: f.URL + "/me/box.git"}
			brought, err := usecases.NewBringCodeUseCase(data.CodeServers{Forgejo: f.forgejo}, copies).Execute(usecases.BringCodeInput{Source: from, Name: "box"})
			if err != nil || brought.Small != c.small {
				t.Fatalf("%+v, %v", brought, err)
			}
			got := f.Read("back", "box", "ship.png")
			if want := map[bool]string{true: "a ship", false: points("a ship")}[c.installed]; got != want {
				t.Errorf("the file has %q", got)
			}
		})
	}
}

// A project that moves to another server remembers where its large files can still be.
func TestAProjectThatMovesRemembersWhereItWas(t *testing.T) {
	f := newFleet(t)
	f.commit(map[string]string{"README.md": "# Box\n"})
	machine.Git(t, f.dir, "remote", "add", "origin", "https://me:secret@example.com/me/box.git")
	if was := (data.Checkout{}).CameFrom(f.dir); was != "" {
		t.Errorf("before that it says %q", was)
	}
	if err := (data.Checkout{}).MoveRemote(f.dir, "origin", f.URL+"/me/box.git"); err != nil {
		t.Fatal(err)
	}
	now, err := data.Checkout{}.Remote(f.dir, "origin")
	if was := (data.Checkout{}).CameFrom(f.dir); err != nil || now != f.URL+"/me/box.git" || was != "https://example.com/me/box.git" {
		t.Errorf("it is at %q now, and was at %q, %v", now, was, err)
	}
}
