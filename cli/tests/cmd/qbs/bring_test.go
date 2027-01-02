package qbs_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func TestBringShowsWhatItWouldDoAndDoesItWhenAsked(t *testing.T) {
	c := newComputer(t)
	old := machine.MakeOriginal(t, c.Home, c.Path("old", "Lantern"))
	bring := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := runQbs(c.Path("repos"), append([]string{"bring"}, args...), nil, &out, &bytes.Buffer{})
		return out.String(), err
	}
	// More settings than a list shows of what a build makes: each must be named, to be taken.
	if err := os.WriteFile(filepath.Join(old.Dir, ".git", "info", "exclude"), []byte("*.local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields("a b c d e f g h i j k l") {
		if err := os.WriteFile(filepath.Join(old.Dir, name+".local"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	said, err := bring(old.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"4 branches", "3 files of notes", "2 files that Claude remembers", "Unsaved work, 2 files", "new.txt", "1 stash", "Lantern-tree, whose branch feat/oil comes along, with 1 file of unsaved work", ".env", "data/map/", "node_modules/", "l.local", "Nothing was copied"} {
		if !strings.Contains(said, want) {
			t.Errorf("no %q in\n%s", want, said)
		}
	}
	if list, _ := os.ReadDir(c.Path("repos")); len(list) > 0 {
		t.Errorf("only looking made %v", list)
	}
	if _, err := bring(old.Dir, "--with", "nothing", "--apply"); err == nil || !strings.Contains(err.Error(), "Git leaves out nothing called nothing") {
		t.Errorf("a file that is not there: %v", err)
	}
	said, err = bring(old.Dir, "lamp", "--with", ".env", "--apply")
	if err != nil || !strings.Contains(said, "lamp is one of your projects now") {
		t.Fatalf("%s\n%v", said, err)
	}
	if got := c.Read("repos", "lamp", ".env"); got != "PASSWORD=wick\n" {
		t.Errorf(".env = %q", got)
	}
	if got := c.notes("lamp", "specs"); got != c.Path("vault", "lamp", "specs") {
		t.Errorf("its notes are in %s", got)
	}
	for _, args := range [][]string{{}, {"--apply"}, {"a", "b", "c"}, {old.Dir, "--all"}} {
		if _, err := bring(args...); err == nil {
			t.Errorf("qbs bring %v did not say how it is called", args)
		}
	}
}

func TestBringingInOnThePage(t *testing.T) {
	var c *computer
	var from string
	wrong := browser.Play(t, `
		(await until('the button', () => $('#bring'))).click();
		const box = await until('the question', () => $('#bring-from'));
		type(box, 'lantern');
		$('#look-there').click();
		await until('why not', () => $('#bring-problem').textContent.includes('Write the whole path'));
		type($('#bring-from'), await (await fetch('/from')).text());
		$('#look-there').click();
		await until('what is there', () => $('#bring-form'));
		const text = () => $('#bring-page').textContent;
		for (const want of ['4 branches', '3 files', 'Unsaved work, 2 files', 'new.txt', '1 stash', 'Lantern-tree', '1 file of unsaved work does not', 'Other files'])
			check('it says ' + want, text().includes(want));
		const pick = path => $('[name=pick][value="' + path + '"]');
		check('settings are picked, and nothing else', pick('.env').checked && !pick('data/map/').checked && !pick('node_modules/').checked);
		pick('data/map/').click();
		type($('#bring-name'), 'taken');
		await until('a name that is taken', () => $('#bring-refusal').textContent.includes('already a project called taken') && $('#bring-in').disabled);
		type($('#bring-name'), 'lamp');
		await until('a free one', () => !$('#bring-refusal').textContent && !$('#bring-in').disabled);
		check('what was picked stays', pick('data/map/').checked);
		$('#nav button').click();
		await until('Home', () => $('.projects'));
		$('#bring').click();
		await until('the same again', () => $('#bring-name')?.value === 'lamp' && pick('data/map/').checked);
		$('#bring-in').click();
		await until('the end', () => $('#open-brought'));
		check('it is among the projects', $('#nav').textContent.includes('lamp'));
		$('#open-brought').click();
		await until('its page', () => $('h1').textContent === 'lamp');
		check('its work is there', $('.cols').textContent.includes('Light it'));
		$('#bring').click();
		await until('an empty question', () => $('#bring-from')?.value === '');`, func() http.Handler {
		c = newComputer(t)
		from = machine.MakeOriginal(t, c.Home, c.Path("old", "Lantern")).Dir
		if err := os.MkdirAll(c.Path("repos", "taken", ".specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/from" {
				_, _ = w.Write([]byte(from))
				return
			}
			c.Page.ServeHTTP(w, r)
		})
	})
	if wrong != "" {
		t.Fatal(wrong)
	}
	if got := c.Read("repos", "lamp", "data", "map", "one.bin") + c.Read("repos", "lamp", ".env"); got != "\x00\x01\x02PASSWORD=wick\n" {
		t.Errorf("the picked files hold %q", got)
	}
	if _, err := os.Stat(filepath.Join(c.Path("repos", "lamp"), "node_modules")); err == nil {
		t.Error("node_modules came along")
	}
}

func TestAProjectWithoutNotesIsInTheMenuOnceBroughtIn(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, `
		const [folder, address] = (await (await fetch('/from')).text()).split('\n');
		for (const [from, name] of [[folder, 'box'], [address, 'jar']]) {
			(await until('the button', () => $('#bring'))).click();
			type(await until('an empty question', () => $('#bring-from')?.value === '' && $('#bring-from')), from);
			$('#look-there').click();
			(await until('what is there', () => $('#bring-in'))).click();
			(await until('the end', () => $('#open-brought'))).click();
			await until('the page of ' + name, () => $('h1').textContent === name && $('.cols'));
			check(name + ' is in the menu', !!$('#nav [data-value=' + name + ']'));
		}
		check('a stray empty folder is not', !$('#nav [data-value=stray]'));`, func() http.Handler {
		c = newComputer(t)
		old := c.Path("old", "box")
		machine.Git(t, c.Home, "init", "-q", "-b", "main", old)
		machine.Git(t, old, "commit", "-q", "--allow-empty", "-m", "feat: start")
		machine.Git(t, c.Home, "clone", "-q", "--bare", old, c.Path("forge", "me", "jar.git"))
		if err := os.MkdirAll(c.Path("repos", "stray", ".specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/from" {
				_, _ = w.Write([]byte(old + "\n" + c.URL + "/me/jar"))
				return
			}
			c.Page.ServeHTTP(w, r)
		})
	})
	if wrong != "" {
		t.Fatal(wrong)
	}
}
