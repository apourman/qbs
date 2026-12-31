package qbs_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// pointsAt is what Git LFS has in the history for a large file with text, and named what it calls that.
func pointsAt(text string) string {
	return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", named(text), len(text))
}
func named(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

// keepLarge has the project in dir keep the large file with text as Git LFS does.
func keepLarge(t *testing.T, dir, text string) {
	t.Helper()
	at := filepath.Join(dir, ".git", "lfs", "objects", named(text)[:2], named(text)[2:4], named(text))
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o444); err != nil {
		t.Fatal(err)
	}
}

// fleet is a project with two large files, of which this computer has one.
func (c *computer) fleet() (dir string) {
	c.T.Helper()
	dir = c.Path("repos", "fleet")
	machine.Git(c.T, c.Home, "init", "-q", "-b", "main", dir)
	c.put("repos/fleet/.gitattributes", "*.png filter=lfs diff=lfs merge=lfs -text\n")
	c.put("repos/fleet/ship.png", pointsAt("a ship"))
	c.put("repos/fleet/far.png", pointsAt("far away"))
	c.put("repos/fleet/.backlog/items/001-crane.md", "---\ntitle: Paint a crane\nstatus: open\n---\n")
	keepLarge(c.T, dir, "a ship")
	machine.Git(c.T, dir, "add", ".gitattributes", "ship.png", "far.png")
	machine.Git(c.T, dir, "commit", "-qm", "Two ships")
	return dir
}

// Forgejo gets the large files too, and qbs never says that a project is saved while one is not there.
func TestAProjectIsSavedWithItsLargeFiles(t *testing.T) {
	c := newComputer(t)
	dir := c.fleet()
	var out bytes.Buffer
	if err := runQbs(dir, []string{"save"}, nil, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(c.Forge, "large", "fleet", named("a ship"))); err != nil || string(got) != "a ship" {
		t.Errorf("Forgejo has %q, %v", got, err)
	}
	if said := out.String(); strings.HasPrefix(said, "Saved in Forgejo") || !strings.Contains(said, "1 large file is not in Forgejo") {
		t.Errorf("with a large file missing it says:\n%s", said)
	}
	if said := machine.Request(c.Page, "GET", "http://localhost/api/copies/fleet", "").Body.String(); !strings.Contains(said, "1 large file is not in Forgejo") {
		t.Errorf("the project's page gets %s", said)
	}
	out.Reset()
	if err := runQbs(dir, []string{"bring", dir, "again", "--apply"}, nil, &out, &bytes.Buffer{}); err != nil || !strings.Contains(out.String(), "2 large files are only small text files here.") {
		t.Errorf("without Git LFS a copy of it is brought in with %v, and\n%s", err, out.String())
	}
}

// toFleet opens the page of that project, and box has what it says of where the code is saved.
const toFleet = `
	await until('the workshop', () => $('#nav [data-value=fleet]'));
	f.contentWindow.location.href = '/?project=fleet';
	const box = () => $('#copies').textContent;
`

// The page says how far the large files are while they go, and then that the project is not all saved, for
// as long as one is missing.
func TestThePageSaysWhichLargeFilesAreNotSaved(t *testing.T) {
	browser.Find(t)
	saved := make(chan string, 1)
	wrong := browser.Play(t, toFleet+`
		await until('how far it is', () => box().includes('Sending 1 large file, ') && $('#copies [role=status] .spin'));
		check('it says nothing of a saved project meanwhile', !box().includes('Saved') && !$('#save-code'));
		await fetch('/arrive');
		await until('that one is missing', () => box().includes('The history is saved. 1 large file is not in Forgejo. It is not in the project\'s folder either, so qbs cannot send it.'));
		check('it does not say that all is saved: ' + box(), !box().includes('Saved.') && $('#copies [aria-label="Needs attention"]'));
		check('no button for what it cannot send: ' + box(), !box().includes('Press Save now'));
		await fetch('/get');
		$('#save-code').click();
		await until('that all of it is there', () => box().includes('Saved. Work that is brought in goes there by itself.') && $('#copies [aria-label=Ready]'));
	`, func() http.Handler {
		c := newComputer(t)
		dir := c.fleet()
		arrive, begun := make(chan struct{}), make(chan struct{})
		come := sync.OnceFunc(func() { close(arrive) })
		t.Cleanup(come)
		c.OnLarge = sync.OnceFunc(func() { close(begun); <-arrive })
		go func() {
			saved <- machine.Request(c.Page, "POST", "http://localhost/api/copies/fleet/save", "{}").Body.String()
		}()
		<-begun
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/arrive":
				come()
				if said := <-saved; said != nothingWrong {
					t.Errorf("saving it: %s", said)
				}
			case "/get":
				keepLarge(t, dir, "far away")
			default:
				c.Page.ServeHTTP(w, r)
			}
		})
	})
	if wrong != "" {
		t.Error(wrong)
	}
}

// Forgejo does not take one: the page says why, that it is there to send, and that a copy on GitHub does not
// get any.
func TestThePageSaysWhyALargeFileIsNotSaved(t *testing.T) {
	browser.Find(t)
	wrong := browser.Play(t, toFleet+`
		(await until('the button', () => $('#save-code'))).click();
		await until('why', () => $('#copies [role=alert]')?.textContent.includes('Forgejo answered 413'));
		check('it does not say what is left: ' + box(), box().includes('2 large files are not in Forgejo. 1 of them is not in the project\'s folder either, so qbs cannot send it.') && box().includes('Press Save now to send what is here.'));
		check('it does not say what the copy lacks: ' + box(), box().includes('Forgejo does not send the 2 large files of this project there'));
	`, func() http.Handler {
		c := newComputer(t)
		dir := c.fleet()
		c.Fail["PUT /me/fleet.git/info/lfs/"] = http.StatusRequestEntityTooLarge
		if err := runQbs(dir, []string{"save"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "Forgejo answered 413") {
			t.Errorf("a script hears nothing of it: %v", err)
		}
		if said := machine.Request(c.Page, "POST", "http://localhost/api/copies/fleet/copy", "{}").Body.String(); said != nothingWrong {
			t.Error(said)
		}
		return c.Page
	})
	if wrong != "" {
		t.Error(wrong)
	}
}

// A project that comes back from GitHub without its large files says so, and where they still are once its
// home is Forgejo.
func TestBringingBackSaysWhichLargeFilesDidNotCome(t *testing.T) {
	browser.Find(t)
	var c *computer
	wrong := browser.Play(t, `
		await until('the workshop', () => $('#nav'));
		f.contentWindow.location.href = '/?page=back';
		(await until('the button', () => $('#back-look'))).click();
		(await until('the project', () => $('[name=back][value=fleet]'))).click();
		$('#back-go').click();
		const row = await until('that it is here', () => $$('#back-form .r').find(r => r.textContent.includes('It is here')));
		for (const said of ['2 large files are only small text files here. To get them, install Git LFS from git-lfs.com, then run git lfs pull', '2 large files are not in Forgejo.', 'Run git lfs fetch --all https://github.com/octo/fleet.git in that folder, then save again'])
			check(said + ' is not in: ' + row.textContent, row.textContent.includes(said));
	`, func() http.Handler {
		c = newComputer(t)
		dir := c.fleet()
		machine.Git(t, c.Home, "clone", "-q", "--bare", dir, filepath.Join(c.GitHub, "octo", "fleet"))
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		return c.Page
	})
	if wrong != "" {
		t.Fatal(wrong)
	}
	if origin := gitSays(t, c.Path("repos", "fleet"), "remote", "get-url", "origin"); !strings.Contains(origin, "localhost:2222") {
		t.Errorf("its home is %s", origin)
	}
	if said := machine.Request(c.Page, "GET", "http://localhost/api/copies/fleet", "").Body.String(); !strings.Contains(said, "git lfs fetch --all https://github.com/octo/fleet.git") {
		t.Errorf("later the project's page forgets where they are: %s", said)
	}
}
