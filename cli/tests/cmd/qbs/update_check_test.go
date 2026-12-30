package qbs_test

import (
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// checking is what the page says of the last check for updates, and a click that checks.
const checking = comeBack + `const button = () => $('#check-updates'), says = () => $('#checked')?.textContent, box = () => $('.updates'), problem = () => box().querySelector('[role=alert]')?.textContent;
	const news = () => [...box().querySelectorAll('.new li')].map(li => li.textContent), copies = () => box().querySelector('[data-copy]')?.dataset.copy;
	// The button comes with what qbs says of the last check, which it asks for beside everything else.
	const click = async () => { (await until('the button', button)).click(); await until('the answer', () => !button().disabled && button().textContent === 'Check for updates'); };
	const asked = async want => { const n = await (await fetch('/test/asked')).text(); check('GitHub was asked ' + n + ' times, not ' + want, n === String(want)); };
`

// restarts has the page's qbs start anew, as page does when the environment changed.
func restarts(t *testing.T) func() {
	n := 0
	return func() {
		n++
		t.Setenv("QBS_TEST_START", strconv.Itoa(n))
	}
}

// answersAsked tells a script of the page how often GitHub was asked.
func answersAsked(page http.Handler, github *machine.Release) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/test/asked" {
			_, _ = w.Write([]byte(strconv.Itoa(len(github.Asked))))
			return
		}
		page.ServeHTTP(w, r)
	})
}

func TestOnlyAClickAsksGitHubForTheLatestRelease(t *testing.T) {
	var github *machine.Release
	wrong := browser.Play(t, checking+`
		await until('the version', () => line() === 'Version 1.2.3');
		for (const path of ['/?page=new', '/?project=recipes', '/', '/?page=setup']) {
			f.contentWindow.location.href = path;
			await wait(300);
			await until(path, () => line() === 'Version 1.2.3');
		}
		comeBack();
		await until('no check yet', () => says() === 'Not checked');
		check('nothing is offered', !box().querySelector('.new') && !copies() && !$('#update'));
		await fetch('/test/restart');
		comeBack();
		await wait(300);
		await until('still none', () => says() === 'Not checked');
		await fetch('/test/untouched');

		check('the keyboard reaches the button', button().tagName === 'BUTTON' && button().tabIndex === 0 && button().getAttribute('aria-describedby') === 'checked');
		await click();
		check('it is said beside the button: ' + says(), says() === 'Last checked today.');
		check('and in the line: ' + line(), line() === 'Update to 1.3.0' && $('#version svg'));
		check('the button keeps the focus', f.contentDocument.activeElement === button());
		check('its title', box().querySelector('.new b').textContent === 'New in 1.3.0');
		check('three sentences, as text: ' + news().join('|'), news().length === 3 && news()[0] === '<img src=x onerror="document.title=1"> is text.' && news()[1] === 'x'.repeat(199) + '…' && news()[2] === 'Three.');
		check('no HTML of theirs', !box().querySelector('img'));
		const link = box().querySelector('a');
		check('the link: ' + link.href, link.textContent === 'What changed' && link.href === 'https://github.com/apourman/qbs/releases/tag/v1.3.0' && link.target === '_blank' && link.rel === 'noopener');
		await until('the button', () => $('#update'));
		check('the button, in place of a command', $('#update').textContent === 'Update' && !copies());
		await asked(1);

		const same = why => check(why + ' keeps the last answer', says() === 'Last checked today.' && news().length === 3 && line() === 'Update to 1.3.0');
		await fetch('/test/offline');
		await click();
		check('offline: ' + problem(), problem() === 'qbs could not reach GitHub. Check your internet connection and try again.');
		same('offline');
		await fetch('/test/refuse');
		await click();
		check('turned away: ' + problem(), problem() === 'GitHub turned qbs away. Try again later.');
		same('turned away');
		await fetch('/test/restart');
		f.contentWindow.location.reload();
		await wait(300);
		await until('the answer after a restart', () => news().length === 3);
		same('a restart');
		check('but not the problem', !problem());

		await fetch('/test/unwritten');
		await click();
		check('a release without sentences has only the link: ' + box().textContent, !box().querySelector('ul') && box().querySelector('a') && !box().textContent.includes('commit') && !problem());

		await fetch('/test/older-skills');
		comeBack();
		await until('what is unfinished comes first', () => line() === 'Update unfinished' && box().querySelector('.new'));
		await fetch('/test/update');
		comeBack();
		await until('and what is installed before that', () => line() === '1.3.0 is installed. Stop qbs in its terminal and start it again to finish updating.' && !copies() && !$('#update'));
		await fetch('/test/same-skills');
		await fetch('/test/restart');
		comeBack();
		await until('it is gone once it runs', () => line() === 'Version 1.3.0' && !box().querySelector('.new') && !copies() && !$('#update'));
		check('checked: ' + says(), says() === 'Last checked today. You have the latest version.');
		await asked(3);
		await click();
		check('none newer: ' + says(), says() === 'Last checked today. You have the latest version.' && line() === 'Version 1.3.0');
		await asked(4);`, func() http.Handler {
		c := newComputer(t)
		s := newSynced(t, c.Path("."))
		if err := os.Mkdir(c.Path("repos", "recipes"), 0o755); err != nil {
			t.Fatal(err)
		}
		github = machine.Releases(t, newest, nil)
		t.Setenv("HTTP_PROXY", os.Getenv("HTTPS_PROXY"))
		github.Notes = "## What's new\r\n\r\n- <img src=x onerror=\"document.title=1\"> is text.\r\n- " + strings.Repeat("x", 9000) + "\r\n- Three.\r\n- Four.\r\n\r\n## New\r\n"
		qbs := install(t, version)
		restart := restarts(t)
		h := answersAsked(page(t, qbs.bin, c.Path("repos")), github)
		for path, do := range map[string]func(){
			"restart": restart,
			"untouched": func() {
				if github.Ways != 0 {
					t.Errorf("before the first click it left this computer %d times", github.Ways)
				}
			},
			"offline": func() { github.Offline = true; restart() },
			"refuse":  func() { github.Offline, github.Refuses = false, true },
			"unwritten": func() {
				github.Refuses, github.Notes = false, "## [1.3.0](https://github.com/apourman/qbs/compare/v1.2.3...v1.3.0)\n\n### Features\n\n- a commit title\n"
			},
			"older-skills": func() { s.sync(""); s.earlier("wizard") },
			"same-skills":  func() { s.sync("") },
			"update":       func() { qbs.update(newest) },
		} {
			h = does(h, "/test/"+path, do)
		}
		return h
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	asked := regexp.MustCompile(`^GET /repos/apourman/qbs/releases/latest HTTP/1\.1\r\nHost: api\.github\.com\r\nAccept-Encoding: gzip\r\nUser-Agent: Go-http-client/[0-9.]+\r\n\r\n$`)
	for _, request := range github.Asked {
		if !asked.MatchString(request) {
			t.Errorf("the request says more than what it asks for: %q", request)
		}
	}
}

func TestAQbsBuiltFromSourceIsOfferedNoUpdate(t *testing.T) {
	const source = "1.2.4-0.20261229120000-abcdef123456"
	wrong := browser.Play(t, checking+`
		await until('the version', () => line() === 'Version `+source+`');
		$('#version').click();
		await until('no check yet', () => says() === 'Not checked');
		await click();
		check('which is the latest: ' + says(), says() === 'Last checked today. The latest release is 1.3.0.');
		check('no update: ' + line(), line() === 'Version `+source+`' && !$('#update') && !copies() && !box().querySelector('.new'));`, func() http.Handler {
		c := newComputer(t)
		newSynced(t, c.Path("."))
		machine.Releases(t, newest, nil).Notes = "## What's new\n\n- One.\n"
		return page(t, install(t, source).bin, c.Path("repos"))
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}
