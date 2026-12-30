package presentation_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
)

// writeItems puts an item with each title in dir, under its id.
func writeItems(t *testing.T, dir string, titles map[string]string) {
	t.Helper()
	for id, title := range titles {
		if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte("---\ntitle: "+title+"\nkind: bug\nstatus: open\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// The script opens an item, types a #fragment into the address bar, closes the
// drawer and presses Back. A typed fragment adds a history entry with no state of
// its own, as here.
func TestBackOntoHandTypedFragmentRestoresThatView(t *testing.T) {
	got := browser.Play(t, `
		(await until('the board', () => $('.card[data-id="001-a"]'))).click();
		f.contentWindow.location.hash = 'typed';
		await wait(200);
		$('.close').click();
		await wait(200);
		f.contentWindow.history.back();
		await wait(500);
		return $('#drawer').hidden ? 'closed' : $('#rFile').textContent;`, func() http.Handler {
		h, dir := serve(t, t.TempDir())
		writeItems(t, dir, map[string]string{"001-a": "First", "002-b": "Second"})
		return h
	})
	if got != "001-a.md" {
		t.Errorf("Back onto the typed #fragment should reopen item 001-a, got %q", got)
	}
}

func TestTitlesShowWithoutTheQuotesTheirFileNeeds(t *testing.T) {
	got := browser.Play(t, `
		(await until('the board', () => $('.card'))).click();
		const said = $('.card .t').textContent + ' | ' + $('#rTitle').textContent;
		$('#toEdit').click();
		return said + ' | ' + $('input[name=title]').value;`, func() http.Handler {
		h, dir := serve(t, t.TempDir())
		writeItems(t, dir, map[string]string{"001-a": `"Add: a \"link\""`})
		return h
	})
	// The form keeps them, so saving leaves the title as the file has it.
	if want := `Add: a "link" | Add: a "link" | "Add: a \"link\""`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
