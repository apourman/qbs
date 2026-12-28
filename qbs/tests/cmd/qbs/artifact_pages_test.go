package qbs_test

import (
	"strings"
	"testing"

	web "github.com/apourman/qbs/qbs/shared/presentation"
	"github.com/apourman/qbs/qbs/tests/browser"
	"github.com/apourman/qbs/qbs/tests/machine"
)

func TestArtifactPagesShowTheirPictures(t *testing.T) {
	bin := browser.Find(t)
	page := `<title>Mock</title><body><img src="pic.png" onload="document.body.dataset.picture = 'shown'" onerror="document.body.dataset.picture = 'missing'">
		<script>fetch('/api/overview').then(r => r.text(), () => 'refused').then(x => { document.body.dataset.notes = x; })</script>`
	folder := machine.Projects(t, map[string]string{"one/.artifacts/ui/mock.html": page, "one/.artifacts/ui/pic.png": string(web.Icon)})
	t.Setenv("HOME", t.TempDir())
	app, err := startApp(program, folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.stop(t) })
	got := browser.Dump(t, bin, strings.Replace(app.opened, "/?", "/files/one/artifacts/ui/mock.html?", 1))
	if !strings.Contains(got, `data-picture="shown"`) || !strings.Contains(got, `data-notes="refused"`) {
		t.Errorf("want the picture shown and the notes refused: %.600s", got)
	}
}
