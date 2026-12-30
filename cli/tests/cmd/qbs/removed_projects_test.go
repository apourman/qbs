package qbs_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func TestARemovedProjectKeepsItsFilesAndCanComeBack(t *testing.T) {
	c := newComputer(t)
	for path, text := range map[string]string{
		"repos/one/.backlog/items/001-a.md": "---\ntitle: A horse\nstatus: open\n---\n",
		"repos/two/.specs/x/spec.md":        "# A horse too",
		"other/one/.specs/x/spec.md":        "# Another one",
	} {
		if err := os.MkdirAll(filepath.Dir(c.Path(path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(c.Path(path), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := page(t, program, c.Path("repos"))
	post := func(does, body string, want int) {
		t.Helper()
		if rec := machine.Request(h, "POST", "http://localhost/api/projects/"+does, body); rec.Code != want {
			t.Errorf("%s %s = %d %s, want %d", does, body, rec.Code, rec.Body, want)
		}
	}
	get := func(h http.Handler, path string) string {
		return machine.Request(h, "GET", "http://localhost"+path, "").Body.String()
	}

	post("remove", `{"project":"one"}`, http.StatusOK)
	post("remove", `{"project":"nothing"}`, http.StatusInternalServerError)
	post("remove", `{"project":"../other/one"}`, http.StatusInternalServerError)
	if err := os.Symlink(c.Path("repos"), c.Path("again")); err != nil {
		t.Skip("no symbolic links here: ", err)
	}
	// Another start of qbs, for the same folder by another name, knows it too.
	for name, h := range map[string]http.Handler{"this qbs": h, "another": page(t, program, c.Path("again"))} {
		all := get(h, "/api/overview")
		if !strings.Contains(all, `"removed":["one"]`) || strings.Contains(all, "A horse\"") || !strings.Contains(all, "A horse too") {
			t.Errorf("%s shows %s", name, all)
		}
		if found := get(h, "/api/search?q=horse"); strings.Contains(found, `"one"`) || !strings.Contains(found, `"two"`) {
			t.Errorf("%s finds %s", name, found)
		}
	}
	if all := get(page(t, program, c.Path("other")), "/api/overview"); !strings.Contains(all, "Another one") {
		t.Errorf("a project of the same name in another folder is gone: %s", all)
	}
	if got := c.Read("repos", "one", ".backlog", "items", "001-a.md"); !strings.Contains(got, "A horse") {
		t.Errorf("its item is %q", got)
	}
	// qbs backlog in its folder still opens this.
	if board := get(h, "/p/one/api/items"); !strings.Contains(board, "A horse") {
		t.Errorf("its board shows %s", board)
	}

	post("restore", `{"project":"one"}`, http.StatusOK)
	post("restore", `{"project":"one"}`, http.StatusOK)
	if all := get(h, "/api/overview"); !strings.Contains(all, `"removed":[]`) || !strings.Contains(all, "A horse\"") {
		t.Errorf("it is not back: %s", all)
	}
}

// Its folder was deleted by hand, and the name is used again.
func TestANewProjectWithTheNameOfARemovedOneShows(t *testing.T) {
	c := newComputer(t)
	c.Create(recipeBox)
	if rec := machine.Request(c.Page, "POST", "http://localhost/api/projects/remove", `{"project":"recipe-box"}`); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if err := os.RemoveAll(c.Path("repos", "recipe-box")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(c.Path("vault", "recipe-box")); err != nil {
		t.Fatal(err)
	}
	if _, last := c.Create(strings.Replace(recipeBox, `"code":"server","copy":true`, `"code":"here"`, 1)); last["project"] != "recipe-box" {
		t.Fatalf("made %v", last)
	}
	if all := machine.Request(c.Page, "GET", "http://localhost/api/overview", "").Body.String(); !strings.Contains(all, `"removed":[]`) || !strings.Contains(all, `"name":"recipe-box"`) {
		t.Errorf("Home shows %s", all)
	}
}

func TestRemovingAProjectOnItsPage(t *testing.T) {
	wrong := browser.Play(t, `
		const nav = () => $('#nav').textContent;
		(await until('the project', () => $('.lane[data-project=one] h2 a'))).click();
		(await until('its backlog', () => $('.views [data-value=""]'))).click();
		const about = await until('its page', () => $('details'));
		check('nothing can be removed by one click', !$('[data-list]').checkVisibility());
		about.querySelector('summary').click();
		check('it says what stays', about.textContent.includes('stay'));
		$('[data-list=remove]').click();
		const back = await until('the way back', () => $('[data-list=restore]'));
		check('the page says it is removed', $('h1').textContent.includes('removed one') && !$('#nav [data-value=one]') && nav().includes('two'));
		check('the keyboard is at the way back', f.contentDocument.activeElement === back);
		$('#nav button').click();
		await until('Home', () => $('.projects'));
		check('Home names it only as removed', !$('.lane[data-project=one]') && $('#lists').textContent.includes('Removed projects'));

		const fetched = f.contentWindow.fetch;
		f.contentWindow.fetch = async () => { throw new TypeError('gone'); };
		$('[data-list=restore]').click();
		await until('why it did not work', () => $('#lists [role=alert]:not([hidden])')?.textContent.includes('stopped answering'));
		f.contentWindow.fetch = fetched;
		$('[data-list=restore]').click();
		await until('the project again', () => $('.lane[data-project=one]'));
		check('nothing is left of it', !$('#lists').textContent.includes('Removed projects') && $('#nav [data-value=one]'));`, func() http.Handler {
		c := newComputer(t)
		for _, name := range []string{"one", "two"} {
			if err := os.MkdirAll(c.Path("repos", name, ".specs"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(c.Path("repos", name, ".specs", "spec.md"), []byte("# About "+name), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}
