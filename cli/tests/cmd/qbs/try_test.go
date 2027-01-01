package qbs_test

import (
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/browser"
)

func TestTryTheFormWhileSomebodyReadsTheSettings(t *testing.T) {
	wrong := browser.Play(t, `
		`+onSetup+`(await until('the folder', () => $('.do') && $('#change-notes'))).click();
		type($('#edit [name=folder]'), '~/third');
		$('#edit .btn.primary').click();
		await until('no backup for it', () => $('#setup').textContent.includes('The notes in ~/third are on this computer only.'));`, func() http.Handler {
		c := newComputer(t)
		c.reported(0, "**No problems.**\n", "notes")
		if got := c.change("notes", `{"folder":"~/notes"}`); got != nothingWrong {
			t.Fatal(got)
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/setup/notes" {
				held, err := os.Open(c.Path(".config", "qbs", "settings.json"))
				if err != nil {
					t.Error(err)
				}
				time.AfterFunc(300*time.Millisecond, func() { held.Close() })
			}
			c.Page.ServeHTTP(w, r)
		})
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}
