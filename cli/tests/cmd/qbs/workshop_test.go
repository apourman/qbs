package qbs_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// besideHarbor adds a project with one item to folder.
func besideHarbor(t *testing.T, folder, name, item string) lanes.Project {
	t.Helper()
	code := filepath.Join(folder, name)
	for path, text := range map[string]string{".backlog/items/001-first.md": "---\ntitle: " + item + "\nstatus: open\n---\n", "README.md": "# " + name + "\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(code, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(code, path), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	machine.Git(t, code, "init", "-q", "-b", "next")
	machine.Git(t, code, "add", "README.md")
	machine.Git(t, code, "-c", "user.name=Sam", "-c", "user.email=sam@example.com", "commit", "-qm", "Start")
	return laneAt(t, folder, name)
}

func laneAt(t *testing.T, folder, name string) lanes.Project {
	t.Helper()
	code, err := filepath.EvalSymlinks(filepath.Join(folder, name))
	if err != nil {
		t.Fatal(err)
	}
	return lanes.Project{Name: name, Code: code}
}

func keptLanes(t *testing.T) *lanefiles.Folder {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	return &lanefiles.Folder{Dir: filepath.Join(home, ".local", "share", "qbs", "lanes")}
}

// workshop plays the user on Home. messages are what say(i, project) says there.
func workshop(t *testing.T, folder, script string, messages ...string) {
	t.Helper()
	data, _ := json.Marshal(messages)
	wrong := browser.Play(t, `const messages = `+string(data)+`;
	const lane = name => $('.lane[data-project="' + name + '"]'), has = (name, text) => lane(name).textContent.includes(text), top = () => $('#home-head').textContent;
	const press = (box, text) => [...box.querySelectorAll('button')].find(b => b.textContent === text).click();
	const key = (box, key) => box.dispatchEvent(new f.contentWindow.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
	const say = (i, name) => { type(lane(name).querySelector('textarea'), messages[i]); key(lane(name).querySelector('textarea'), 'Enter'); };
	const visit = async path => { f.src = path; await new Promise(r => { f.onload = r; }); };
	await until('the lanes', () => lane('harbor').querySelector('.say') && has('harbor', 'Nobody working') || has('harbor', 'working'));
	try { `+script+` } catch (e) { throw new Error(e.message + '. The page says: ' + $('#lists')?.textContent); }`, func() http.Handler { return page(t, program, folder) })
	if wrong != "" {
		t.Error(wrong)
	}
}

func TestALaneTakesAMessageShowsItsWorkersAndAsksItsQuestion(t *testing.T) {
	folder := harbor(t, someday)
	besideHarbor(t, folder, "recipes", "Print a recipe")
	signedIn(t)
	workshop(t, folder, `
		check('what is next is not in each lane', has('harbor', 'Add a crane') && has('recipes', 'Print a recipe') && !has('recipes', 'Add a crane'));
		check('it does not say where the code is', has('recipes', 'Only on this computer'));
		say(0, 'harbor');
		await until('a worker in the lane', () => has('harbor', 'Paint the boat') && has('harbor', 'Mixing blue') && has('harbor', '1 working'));
		check('the top does not count it: ' + top(), top().includes('1 worker busy') && top().includes('No question waits for you'));
		// What is typed stays while lanes change around it.
		const box = lane('recipes').querySelector('textarea');
		type(box, 'Half a thou');
		say(1, 'harbor');
		await until('the question', () => lane('harbor').querySelector('.ask'));
		check('typing was interrupted', lane('recipes').querySelector('textarea') === box && box.value === 'Half a thou');
		check('it is only told by its colour', $('[data-marks=harbor]').textContent.includes('A question waits') && top().includes('1 question waits for you') && !$('[data-marks=recipes]').textContent);
		$('[data-jump=question]').click();
		check('the top does not lead to it', f.contentDocument.activeElement.textContent === 'Dark');
		press(lane('harbor').querySelector('.ask'), 'Light');
		await until('the answer to be passed on', () => has('harbor', 'Light it is.'));
		check('the question still waits', !lane('harbor').querySelector('.ask') && top().includes('No question waits for you') && !$('[data-marks=harbor]').textContent);
		lane('harbor').querySelector('h2 a').click();
		await until('the same in the chat', () => $('.log .me:last-of-type') && [...$$('.log .me')].at(-1).textContent === 'Light' && $('.ask.over'));
		check('its other pages are not there: ' + $('.views').textContent, ['Chat', 'Backlog', 'Notes', 'Releases'].every(tab => $('.views').textContent.includes(tab)));
		await visit('/');
		await until('what was typed', () => lane('recipes').querySelector('textarea').value === 'Half a thou');`,
		starts("Paint the boat", "!say Mixing blue", "!wait"),
		"!on Light! !say Light it is.\n"+`!use ask {"question": "Which blue?", "choices": ["Dark", "Light"]}`)
}

// Two windows may show one question, and only one answer counts.
func TestAnAnswerInTheChatAndOneInTheLaneAreTheSame(t *testing.T) {
	folder := harbor(t, someday)
	signedIn(t)
	if _, err := keptLanes(t).UpdateChat(laneAt(t, folder, "harbor"), func(c *lanes.Chat) { c.Ask("Which blue?", []string{"Dark", "Light"}) }); err != nil {
		t.Fatal(err)
	}
	workshop(t, folder, `
		const ask = await until('the question', () => lane('harbor').querySelector('.ask'));
		const other = await f.contentWindow.fetch('/api/lanes/harbor/chat', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ text: 'Dark', question: +ask.dataset.n }) });
		check('the chat did not take it', (await other.json()).refusal === '');
		press(ask, 'Light');
		await until('that it was answered', () => has('harbor', 'This question was answered already.') && !lane('harbor').querySelector('.ask'));`)
}

func TestALaneTellsChecksFromQuestionsAndSaysWhatCannotBeBuilt(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "Lift."})
	old, kept := besideHarbor(t, folder, "old-printer", "A label"), keptLanes(t)
	if _, err := kept.Add(laneAt(t, folder, "harbor"), lanes.Worker{Item: "001-crane", Title: "Add a crane", State: lanes.Finished, Made: "abc", Brought: lanes.Brought{Branch: "next", Commit: "def"},
		Changes: []lanes.Change{{Path: "crane.js", Kind: "new"}}, Report: lanes.Report{Left: []string{"The crane on Windows"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := kept.Add(old, lanes.Worker{Title: "Find out what it needs", State: lanes.Finished, Ended: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := kept.SaveLane(old, lanes.Lane{Known: true, Missing: "it needs Windows"}); err != nil {
		t.Fatal(err)
	}
	workshop(t, folder, `
		await until('the check', () => lane('harbor').querySelector('.card-w.waits'));
		check('it does not say so in words', has('harbor', 'Waiting for your check') && top().includes('1 check waits for you') && top().includes('No question waits') === false && $('[data-marks=harbor]').textContent.includes('1 check waits for you'));
		check('it counts as a question', !lane('harbor').querySelector('.ask') && !top().includes('question waits for you'));
		check('it does not say why it has no workers', has('old-printer', "This project can't be built in a sandbox: it needs Windows. So it has no workers. Chat, notes and backlog still work.") && !lane('old-printer').querySelector('.card-w'));
		press(lane('old-printer'), 'Try again');
		await until('it to be tried again', () => !has('old-printer', "can't be built"));
		$('[data-jump=check]').click();
		f.contentDocument.activeElement.click();
		await until('what to check', () => ['The crane on Windows', 'crane.js', 'I checked it'].every(x => $('.worker-box').textContent.includes(x)));
		press($('.worker-box'), 'I checked it');
		await until('that nothing waits', () => !lane('harbor').querySelector('.waits') && !top().includes('check waits'));`)
	if item := fileIn(t, folder, ".backlog/items/001-crane.md"); !strings.Contains(item, "status: done") {
		t.Errorf("the user checked it, and the item says %s", item)
	}
}

func TestHomeRemembersHowLanesStandAndKeepsWhatItHad(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "Lift."})
	machine.Git(t, filepath.Join(folder, "harbor"), "tag", "v0.1.0")
	workshop(t, folder, `
		press($('#home-head'), 'One under another');
		check('they do not stand so', $('#lanes').matches('.stacked'));
		await visit('/');
		await until('the lanes again', () => $('#lanes').matches('.stacked') && lane('harbor'));
		check('something of Home is gone', ['In progress', 'Up next', 'Latest notes', 'Your notes'].every(x => $('#home-rest').textContent.includes(x)) && $('#q'));
		await visit('/?project=harbor');
		await until('what its page showed', () => ['To do', 'Done', 'Where everything is', 'What Claude remembers'].every(x => $('#lists').textContent.includes(x)));
		$('.views [data-value=releases]').click();
		await until('its releases', () => $('#releases').textContent.includes('v0.1.0'));`)
}

// Home asks for all lanes at once, however many there are.
func TestHomeAsksOnceForAllLanes(t *testing.T) {
	folder := harbor(t, someday)
	for _, name := range []string{"one", "two", "three"} {
		besideHarbor(t, folder, name, "x")
	}
	workshop(t, folder, `
		const asked = f.contentWindow.performance.getEntriesByType('resource').map(r => new URL(r.name).pathname).filter(path => path.startsWith('/api/lanes'));
		check('it asks for ' + asked, asked.length > 0 && asked.every(path => path === '/api/lanes'));
		check('a lane is missing', ['one', 'two', 'three', 'harbor'].every(name => lane(name)));`)
}

// The chat's form and a lane's stand where the New project form does, and must not send that one.
func TestAMessageInALaneLeavesAFilledNewProjectFormAlone(t *testing.T) {
	folder := harbor(t, someday)
	signedIn(t)
	workshop(t, folder, `
		$('#new').click();
		await until('the form', () => $('#form') && f.contentWindow.eval('!!setup'));
		type($('#form').elements.name, 'lighthouse');
		$('#nav [data-value=""]').click();
		await until('the lanes', () => lane('harbor'));
		const sent = [], real = f.contentWindow.fetch.bind(f.contentWindow);
		f.contentWindow.fetch = (path, how) => { if (how?.method === 'POST') sent.push(String(path)); return real(path, how); };
		say(0, 'harbor');
		await until('the answer', () => has('harbor', 'Good day.'));
		check('it sent ' + sent, sent.join() === '/api/lanes/harbor/chat');`,
		"!say Good day.")
}
