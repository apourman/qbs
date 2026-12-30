package qbs_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
)

// numbers are what the page of a chat shows of the model, the tokens and the plan.
const numbers = `const model = () => $('qbs-model select[name=model]'), effort = () => $('qbs-model select[name=effort]'), shown = list => list?.selectedOptions[0]?.textContent;
	const beside = () => $('qbs-model')?.textContent ?? '', plan = () => $('qbs-plan')?.textContent ?? '', today = () => $('qbs-tokens')?.textContent ?? '';
	const card = title => [...$$('.card-w')].find(c => c.querySelector('b').textContent === title);
	const choose = (list, value) => { list.value = value; list.dispatchEvent(new f.contentWindow.Event('change', { bubbles: true })); };
	const post = async (path, body) => (await f.contentWindow.fetch('/api/lanes/harbor/' + path, { method:'POST', headers:{ 'content-type':'application/json' }, body:JSON.stringify(body) })).json();
	`

func TestAChatShowsItsNumbersAndKeepsThemRightThroughARestart(t *testing.T) {
	folder := harbor(t, someday)
	signedIn(t)
	way := page(t, program, folder)
	served := httptest.NewServer(way)
	t.Cleanup(served.Close)
	// used says how many tokens each model was given today, as the page hears it.
	used := func() map[string]int {
		answer, err := http.Get(served.URL + "/api/lanes/harbor/numbers")
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		var said struct {
			Today []struct {
				Model                            string
				In, Out, CacheRead, CacheWritten int
			}
		}
		if err := json.NewDecoder(answer.Body).Decode(&said); err != nil || len(said.Today) == 0 {
			t.Fatalf("no counts: %v, %s", err, answer.Status)
		}
		totals := map[string]int{}
		for _, m := range said.Today {
			totals[m.Model] = m.In + m.Out + m.CacheRead + m.CacheWritten
		}
		return totals
	}

	chatOn(t, way, numbers+`await until('that nothing is known yet', () => beside().includes('after the first answer'));
		check('there is a number before the agent said one', !model() && !today() && !/\d/.test(plan()));
		say(0);
		await until('the worker', () => card('Add a crane')?.textContent.includes('In the project') || says('All done.'));
		await until('its model, time and tokens', () => /Claude Haiku 5\.5, \d+ s, 20k tokens/.test(card('Add a crane').textContent));
		await until('the model and effort', () => shown(model()) === 'Claude Opus 5.5 (usual)' && shown(effort()) === 'Medium effort');
		await until('how full it is', () => /\d+% full/.test(beside()));
		await until('the plan', () => plan().includes('Max') && plan().includes('Five hours18% used') && plan().includes('This week54% used') && plan().includes('Resets'));
		await until('the tokens by model', () => today().includes('Claude Opus 5.5') && today().includes('Claude Haiku 5.5') && today().includes('2.4k in · 1k out · 16k cache read · 600 cache written'));
		check('it shows money: ' + $('.ct').textContent, !/\$|USD|credit|monthly|cost/i.test($('.ct').textContent));

		say(1);
		await until('tokens of a worker that is at work', () => card('Wait for ever')?.classList.contains('on') && card('Wait for ever').textContent.includes('10k tokens'));
		await post('stop', { worker:'2' });

		check('it takes a model that Claude never named', (await post('model', { model:'nonsense', effort:'' })).refusal === 'There is no such model.');
		check('it takes an effort that the model has not', (await post('model', { model:'haiku', effort:'high' })).refusal === 'This model has no such effort.');
		choose(model(), 'sonnet');
		await until('that it holds from the next answer', () => beside().includes('Still Claude Opus 5.5, medium effort. Your choice holds from the next answer.') && shown(model()) === 'Claude Sonnet 5.5');
		say(2);
		await until('the new model in use', () => !beside().includes('Still') && shown(model()) === 'Claude Sonnet 5.5' && today().includes('Claude Sonnet 5.5'));
		choose(effort(), 'high');
		await until('that the effort holds from the next answer', () => beside().includes('Still Claude Sonnet 5.5, medium effort.'));
		say(3);
		await until('the new effort in use', () => !beside().includes('Still') && shown(effort()) === 'High effort');

		say(4);
		await until('the worker at work again and done', () => card('Add a crane').textContent.includes('30k tokens'));
		card('Add a crane').click();
		await until('its tokens in full', () => $('dialog')?.textContent.includes('Claude Haiku 5.5: 3.6k in · 1.5k out · 24k cache read · 900 cache written'));
		// The chat hears of the worker once more. What is counted next must stand still.
		await until('the tokens of all of it', () => today().includes('Claude Sonnet 5.550k') && today().includes('Claude Haiku 5.540k'));`,
		starts("Add a crane", "!run echo crane >crane.txt", itsThere)+"\n!on Worker 1 ended! !say All done.",
		starts("Wait for ever", "!run true", "!wait"),
		"!say Sonnet now.", "!say Harder.",
		use("tell_worker", "worker", "1", "message", "!say Once more.")+"\n!on Worker 1 ended! !say Once more done.")

	// Another qbs runs from here on, since one is started anew when what it runs with changed.
	before := used()
	t.Setenv("QBS_TEST_ANOTHER", "1")
	if after := used(); !maps.Equal(before, after) {
		t.Errorf("a restart changed the counts from %v to %v", before, after)
	}
	chatOn(t, way, numbers+`await until('the numbers as they were', () => shown(model()) === 'Claude Sonnet 5.5' && shown(effort()) === 'High effort' && plan().includes('18% used') && card('Add a crane')?.textContent.includes('30k tokens'));
		say(0);
		await until('the answer, with the model that was chosen', () => says('Still here.'));
		// The words show before the turn ends, and its tokens are counted as it does.
		await until('its tokens', () => today().includes('Claude Sonnet 5.560k'));`, "!say Still here.")
	before["claude-sonnet-5-5"] += 10_000 // one call more, and nothing of the earlier ones again
	chatOn(t, way, numbers+`await until('the box', () => shown(model()) === 'Claude Sonnet 5.5');`)
	if after := used(); !maps.Equal(before, after) {
		t.Errorf("after a restart it counts %v, not %v", after, before)
	}

	// The project's page holds the same chat.
	if wrong := browser.Play(t, `f.src = '/?project=harbor&page=chat'; await new Promise(r => { f.onload = r; });
		await until('the numbers on the page of the project', () => $('qbs-model select[name=model]') && $('qbs-plan').textContent.includes('18% used') && $('qbs-tokens').textContent.includes('Claude Opus 5.5'));
		const list = $('qbs-model select[name=model]'); list.focus();
		list.dispatchEvent(new f.contentWindow.KeyboardEvent('keydown', { key:'/', bubbles:true }));
		check('a slash on a list of the chat goes to the search', f.contentDocument.activeElement === list);`,
		func() http.Handler { return way }); wrong != "" {
		t.Error(wrong)
	}

	// Where Claude gives no limits, or in a form that qbs does not know, the page says so.
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for said, shows := range map[string]string{"none": "Claude gives no plan limits for this sign-in.", `{"something": "else"}`: "The limits are not known: Claude did not say them."} {
		if err := os.WriteFile(filepath.Join(home, ".local", "share", "qbs", "sign-ins", "claude", "plan"), []byte(said), 0o600); err != nil {
			t.Fatal(err)
		}
		text, _ := json.Marshal(shows)
		chatOn(t, way, numbers+`say(0);
			await until('what it says of the plan', () => plan().includes(`+string(text)+`) && !plan().includes('% used'));`, "!say Again.")
	}
}
