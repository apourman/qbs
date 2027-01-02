package qbs_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
)

// built is a report with nothing left to check.
const built = `!report {"summary": "It is built.", "checked": [], "left": []}`

// A worker asks, and the chat passes the question on. While it waits, another worker has its
// place, and qbs is closed. The answer then has the first one carry on from where it was.
func TestAWorkersQuestionReachesTheUserAndTheAnswerGoesBack(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "!run echo half >crane.txt\n" + `!report {"summary": "Half of it.", "checked": [], "left": [], "question": "Which colour shall the crane be?"}`})
	signedIn(t)
	when := "!on Worker 1 asks something! "
	said, _ := json.Marshal(strings.Join([]string{
		use("start_worker", "title", "The crane", "item", "1", "task", "", "model", "haiku"),
		when + use("look_at_worker", "worker", "1"),
		when + starts("A rope", "!run echo rope >rope.txt", built),
		when + `!use ask {"question": "The crane needs a colour. Which?", "choices": ["Blue", "Red"]}`,
	}, "\n"))
	a := startServing(t, program, folder)
	pages, err := a.letIn()
	if err != nil {
		t.Fatal(err)
	}
	wrong := browser.Play(t, `await until('the lane', () => $('.lane[data-project=harbor] textarea'));
		const lane = () => $('.lane[data-project=harbor]');
		await f.contentWindow.fetch('/api/lanes/at-once', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ workers: 1 }) });
		await f.contentWindow.fetch('/api/lanes/harbor/chat', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ text: `+string(said)+` }) });
		await until('the question', () => lane().querySelector('.ask')?.textContent.includes('The crane needs a colour.'));
		await until('that the worker waits, and for what', () => lane().querySelector('.card-w.asks')?.textContent.includes('Waiting for an answer: Which colour shall the crane be?'));
		await until('the other one to have had its place', () => [...lane().querySelectorAll('.card-w')].some(c => c.textContent.includes('A rope') && c.textContent.includes('Ready to bring in')));
		f.src = '/p/harbor/items/001-crane'; await new Promise(r => { f.onload = r; });
		await until('the question on the item', () => $('qbs-worker')?.textContent.includes('It asks') && $('qbs-worker').textContent.includes('Which colour shall the crane be?'));
		check('the item is over: ' + $('#rProps .status').textContent, $('#rProps .status').textContent === 'doing');`, func() http.Handler { return pages })
	if wrong != "" {
		t.Fatal(wrong)
	}
	a.stop(t)

	answer := use("tell_worker", "worker", "1", "message", "Blue.\n!run echo blue >colour.txt\n"+built) + "\n" + checksAndBringsIn("1", "test -f crane.txt -a -f colour.txt")
	chat(t, folder, `await until('the question, after a restart', () => $('.ask.waits')?.textContent.includes('The crane needs a colour.'));
		await until('the worker that still waits', () => aside().includes('Waiting for an answer: Which colour shall the crane be?'));
		say(0);
		await until('what was answered', () => says('Answered the worker on “Add a crane”, which asked “Which colour shall the crane be?”: Blue.'));
		await until('it in the project', () => says('Brought into the project: Add a crane'));`, answer)
	if got := fileIn(t, folder, "crane.txt") + " " + fileIn(t, folder, "colour.txt"); got != "half blue" {
		t.Errorf("the project has %q", got)
	}
}
