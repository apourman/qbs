package qbs_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// boxesRun returns the names of the stand-ins for sandboxes that run.
func boxesRun(t *testing.T) (running []string) {
	t.Helper()
	found, _ := filepath.Glob(filepath.Join(os.Getenv("HOME"), ".qbs", "sandboxes", "boxes", "*", "box.json"))
	for _, path := range found {
		var box struct {
			Name    string
			Running bool
		}
		var data []byte
		var err error
		// Windows lets nobody read it while the stand-in puts a newer one in its place.
		machine.Until(func() bool { data, err = os.ReadFile(path); return err == nil })
		if err == nil {
			err = json.Unmarshal(data, &box)
		}
		if err != nil {
			t.Fatal(err)
		}
		if box.Running {
			running = append(running, box.Name)
		}
	}
	return running
}

// Whether qbs was closed or killed, the lane says what was interrupted, and one press has the
// chat and its worker go on from where they were.
func TestInterruptedWorkGoesOnAtOnePressAfterARestart(t *testing.T) {
	for name, end := range map[string]func(*app){"closed": func(a *app) { a.stop(t) }, "killed": func(a *app) { a.kill() }} {
		t.Run(name, func(t *testing.T) {
			folder := harbor(t, someday)
			signedIn(t)
			a := startServing(t, program, folder)
			pages, err := a.letIn()
			if err != nil {
				t.Fatal(err)
			}
			// The chat waits in its answer, and its worker in its work.
			says, _ := json.Marshal(strings.Join([]string{
				starts("Add a crane", "!run echo half >crane.txt", "!later !run echo whole >>crane.txt", "!later "+itsThere, "!say Half of it.", "!wait"),
				"!later !recall", "!say I look at it.", "!wait",
			}, "\n"))
			wrong := browser.Play(t, `await until('the lane', () => $('.lane[data-project=harbor] textarea'));
				const lane = () => $('.lane[data-project=harbor]');
				await f.contentWindow.fetch('/api/lanes/harbor/chat', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ text: `+string(says)+` }) });
				await until('both at work', () => [...lane().querySelectorAll('.card-w')].some(c => c.textContent.includes('Half of it.')) && lane().textContent.includes('I look at it.'));`, func() http.Handler { return pages })
			if wrong != "" {
				t.Fatal(wrong)
			}
			end(a)
			if name == "killed" { // the next one ends what that left, and may be closed again before anybody looks
				if left := boxesRun(t); len(left) != 2 {
					t.Fatalf("a killed qbs left %v, so this test shows nothing", left)
				}
				next := startServing(t, program, folder)
				machine.Until(func() bool { return len(boxesRun(t)) == 0 })
				next.stop(t)
			}
			if left := boxesRun(t); len(left) != 0 {
				t.Errorf("qbs was %s, and %v still run", name, left)
			}
			workshop(t, folder, `
				await until('that work was interrupted', () => lane('harbor').querySelector('.halt')?.textContent.includes('qbs was closed while this was at work.') && has('harbor', 'Interrupted'));
				check('the top does not say so: ' + top(), top().includes('Work was interrupted in 1 lane') && top().includes('Nobody working') && $('[data-marks=harbor]').textContent.includes('Work was interrupted.'));
				check('what was said is gone', has('harbor', 'I look at it.'));
				check('it waits for a check', !top().includes('check waits'));
				$('[data-jump=cut-off]').click();
				check('the top does not lead to it', f.contentDocument.activeElement.textContent === 'Carry on');
				f.contentDocument.activeElement.click();
				await until('that it goes on', () => !lane('harbor').querySelector('.halt'));
				await until('its work', () => has('harbor', 'Ready to bring in'));
				await visit('/chat/harbor');
				await until('the chat to know what happened', () => $('.log')?.textContent.includes('Interrupted: Add a crane') && $('.log').textContent.includes('Carries on: Add a crane') && /I was told [2-9] things/.test($('.log').textContent));`)
			made := keptLanes(t)
			w, err := made.Worker(laneAt(t, folder, "harbor"), "1")
			if err != nil || len(w.Changes) != 1 || w.Changes[0].Added != 2 {
				t.Errorf("it is %+v, %v", w, err)
			}
		})
	}
}

func TestAUsedUpPlanSaysUntilWhenAndTheChatGoesOnAtOnePress(t *testing.T) {
	folder := harbor(t, someday)
	signedIn(t)
	chat(t, folder, `say(0);
		await until('until when', () => /Your plan is used up until (\w+ )?\d\d:\d\d/.test($('.halt')?.textContent) && $('.halt').textContent.includes('What was made is kept'));
		check('Claude says it too: ' + log(), !says('hit your session limit'));
		f.src = '/'; await new Promise(r => { f.onload = r; });
		const lane = await until('the same in the lane', () => $('.lane[data-project=harbor] .halt') && $('.lane[data-project=harbor]'));
		check('it does not say until when', lane.textContent.includes('Your plan is used up until'));
		[...lane.querySelectorAll('button')].find(b => b.textContent === 'Carry on').click();
		await until('the rest of its answer', () => lane.textContent.includes('And now the rest.') && !lane.querySelector('.halt'));`,
		"!later !say And now the rest.\n!limit 5400")
}

func TestStopEndsTheChatAtOnceAndStopAllEverything(t *testing.T) {
	folder := harbor(t, someday)
	signedIn(t)
	chat(t, folder, `const stop = () => $('[data-stop]');
		check('there is something to stop', stop().hidden);
		say(0);
		await until('it to be at it', () => says('I think.') && !stop().hidden);
		let began = await tick();
		stop().click();
		await until('it to end', () => says('You stopped the chat') && stop().hidden);
		check('it took ' + (await tick() - began) + ' ms', await tick() - began < 15000);
		say(1);
		await until('that it knows what it was told', () => /I was told 2 things/.test(log()));`,
		"!say I think.\n!wait", "!recall")
	workshop(t, folder, `
		check('nothing runs, and there is something to stop', !$('#stop-all'));
		$('#at-once').value = '1'; $('#at-once').dispatchEvent(new f.contentWindow.Event('change', { bubbles: true }));
		await until('the choice to hold', async () => (await (await f.contentWindow.fetch('/api/lanes')).json()).atOnce === 1);
		say(0, 'harbor');
		await until('one at work and one that waits', () => has('harbor', '1 working, 1 waiting') && top().includes('1 worker busy, 1 waits its turn') && has('harbor', 'Waiting for another worker to end'));
		await until('that something is made', () => [...lane('harbor').querySelectorAll('.card-w')].some(c => c.textContent.includes('Half of it.')));
		$('#stop-all').click();
		await until('nobody to work', () => has('harbor', 'Nobody working') && top().includes('Nobody working') && !$('#stop-all') && has('harbor', 'Stopped') && [...lane('harbor').querySelectorAll('.card-w')].length === 2);
		check('what the user stopped is called interrupted', !lane('harbor').querySelector('.halt'));
		[...lane('harbor').querySelectorAll('.card-w')].find(c => c.textContent.includes('A crane')).click();
		await until('its worker', () => $('.worker-box').textContent.includes('Stopped') && $('.worker-box').textContent.includes('half.txt'));
		press($('.worker-box'), 'Carry on');
		await until('its work', () => $('.worker-box').textContent.includes('Bring it into the project') && $('.worker-box').textContent.includes('Finished') || $('.worker-box').textContent.includes('Ready to bring in'));`,
		starts("A crane", "!run echo half >half.txt", "!say Half of it.", "!wait")+"\n"+starts("A boat", "!wait"))
}
