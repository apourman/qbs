package presentation_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// headlessChrome finds chrome-headless-shell to drive the page, or skips the
// test: $QBS_TEST_CHROME, then PATH, then a Playwright download.
func headlessChrome(t *testing.T) string {
	t.Helper()
	if path := os.Getenv("QBS_TEST_CHROME"); path != "" {
		return path
	}
	if path, err := exec.LookPath("chrome-headless-shell"); err == nil {
		return path
	}
	home, _ := os.UserHomeDir()
	if found, _ := filepath.Glob(filepath.Join(home, ".cache/ms-playwright/chromium_headless_shell-*/*/chrome-headless-shell")); len(found) > 0 {
		return found[len(found)-1]
	}
	t.Skip("no chrome-headless-shell found; set QBS_TEST_CHROME")
	return ""
}

// driver loads the portal in a same-origin frame and plays the user: open an
// item, type a #fragment into the address bar, close the drawer, press Back.
// A typed fragment adds a history entry with no state of its own, as here.
const driver = `<iframe src="/" width="1000" height="700"></iframe><script>
const f = document.querySelector('iframe'), wait = ms => new Promise(r => setTimeout(r, ms));
f.onload = async () => {
  const w = f.contentWindow, d = f.contentDocument;
  while (!d.querySelector('.card')) await wait(50);
  d.querySelector('.card[data-id="001-a"]').click();
  w.location.hash = 'typed';
  await wait(200);
  d.querySelector('.close').click();
  await wait(200);
  w.history.back();
  await wait(500);
  document.body.dataset.result = d.getElementById('drawer').hidden ? 'closed' : d.getElementById('rFile').textContent;
};
</script>`

func TestBackOntoHandTypedFragmentRestoresThatView(t *testing.T) {
	bin := headlessChrome(t)
	h, dir := serve(t, t.TempDir())
	for id, title := range map[string]string{"001-a": "First", "002-b": "Second"} {
		if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte("---\ntitle: "+title+"\nkind: bug\nstatus: open\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/drive" {
			_, _ = w.Write([]byte(driver))
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--disable-gpu", "--no-sandbox", "--user-data-dir="+t.TempDir(),
		"--dump-dom", "--virtual-time-budget=10000", srv.URL+"/drive").Output()
	if err != nil {
		t.Fatalf("running %s: %v", bin, err)
	}
	if want := `data-result="001-a.md"`; !strings.Contains(string(out), want) {
		t.Errorf("Back onto the typed #fragment should reopen item 001-a, want %s in %s", want, out)
	}
}
