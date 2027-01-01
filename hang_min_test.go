package qbs_test

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/browser"
)

const minPage = `<!doctype html><style>#log{height:800px;overflow:auto} STYLE @keyframes turning{to{transform:rotate(360deg)}} .at::before{content:'';display:block;width:12px;height:12px;border:2px solid;animation:turning 1s linear infinite}</style><div id="log"></div><script>
const log = document.getElementById('log');
const add = n => { for (let i = 0; i < n; i++) log.insertAdjacentHTML('beforeend', '<p>A line</p>'); fetch('/slow'); document.querySelector('.at')?.remove(); log.insertAdjacentHTML('beforeend', '<div class="at">Thinking</div>'); log.scrollTop = log.scrollHeight; };
window.more = async n => { await (await fetch('/line')).text(); add(n); };
AUTO
</script>`

func TestMin(t *testing.T) {
	kind := os.Getenv("MIN")
	scripts := map[string]string{
		// opened again and again, filled, then one line more
		"d": `for (let i = 0; i < 60; i++) { f.src = '/chat?' + i; await new Promise(r => { f.onload = r; }); await until('lines', () => $$('p').length >= 14); f.contentWindow.more(1); await until('more', () => $$('p').length >= 15); }`,
		// one page, filled while the clock stands
		"e": `for (let i = 0; i < 60; i++) { f.src = '/chat?' + i; await new Promise(r => { f.onload = r; }); await f.contentWindow.more(14); await f.contentWindow.more(1); await tick(); }`,
	}
	auto := ""
	if kind == "d" {
		auto = "more(14);"
	}
	began := time.Now()
	got := browser.Play(t, scripts[kind], func() http.Handler {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `<!doctype html><p>Start`) })
		mux.HandleFunc("GET /chat", func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, strings.NewReplacer("AUTO", auto, "STYLE", os.Getenv("STYLE")).Replace(minPage))
		})
		mux.HandleFunc("GET /line", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "A line") })
		mux.HandleFunc("GET /slow", func(w http.ResponseWriter, _ *http.Request) { time.Sleep(25 * time.Millisecond); fmt.Fprint(w, "A line") })
		return mux
	})
	t.Logf("said %q after %.1f s", got, time.Since(began).Seconds())
}
