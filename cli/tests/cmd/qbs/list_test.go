package qbs_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// logs writes an item into the backlog of harbor. fields are lines of its front matter.
func logs(t *testing.T, folder, id, title, fields string, body ...string) {
	t.Helper()
	path := filepath.Join(folder, "harbor", ".backlog", "items", id+".md")
	if err := os.WriteFile(path, []byte("---\ntitle: "+title+"\nstatus: open\n"+fields+"---\n\n"+strings.Join(body, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// lists has the stand-in for the chat put items on its list, each with one file that it touches.
func lists(items ...string) string {
	var list []map[string]any
	for i := 0; i < len(items); i += 2 {
		list = append(list, map[string]any{"item": items[i], "touches": []string{items[i+1]}})
	}
	data, _ := json.Marshal(map[string]any{"items": list})
	return "!use list " + string(data)
}

// takes has it start a worker for an item, and say what it is answered.
func takes(items ...string) string {
	var lines []string
	for _, item := range items {
		lines = append(lines, use("start_worker", "title", "x", "item", item, "task", "", "model", "haiku"), "!answer")
	}
	return strings.Join(lines, "\n")
}

// when has it do lines once it is told text.
func when(text string, lines ...string) string {
	var all []string
	for line := range strings.SplitSeq(strings.Join(lines, "\n"), "\n") {
		all = append(all, "!on "+text+"! "+line)
	}
	return strings.Join(all, "\n")
}

func TestTheChatWorksThroughAListOfItems(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "!run echo crane >crane.txt\n" + itsThere})
	logs(t, folder, "002-rope", "Tie a rope to it", "blocked-by: 001\n", "!run test -f crane.txt && echo rope >rope.txt", itsThere)
	logs(t, folder, "003-paint", "Paint the crane", "", "!run echo blue >>crane.txt", itsThere)
	logs(t, folder, "004-boat", "Build a boat", "area: harbour\n", "!run echo boat >boat.txt", `!report {"summary": "It floats.", "checked": ["It floats"], "left": ["The boat on Windows"], "look": ["Its colour: artifacts/boat.png"]}`)
	logs(t, folder, "005-sail", "Sew a sail", "blocked-by: 004\ntags: harbour\n", "!run echo sail >sail.txt", itsThere)
	code := filepath.Join(folder, "harbor")
	machine.Git(t, code, "branch", "main")
	started := gitSays(t, code, "rev-parse", "main")
	signedIn(t)
	item := func(id string) string { return fileIn(t, folder, ".backlog/items/"+id+".md") }
	chat(t, folder, `const list = () => $('qbs-list').textContent, row = title => [...$$('.listed li')].find(li => li.textContent.includes(title))?.textContent ?? '';
		say(0);
		await until('the items with a word', () => says('2 items with that word are not done.') && says('004-boat (open, area harbour): Build a boat') && says('waits on 004): Sew a sail'));
		say(1);
		await until('that two are refused', () => says('Refused: This item waits for 001, which has to be done first.') && says('Refused: This item touches the same files as 001, whose work is not in the project yet.'));
		await until('the first four to be over', () => ['Add a crane', 'Tie a rope to it', 'Paint the crane'].every(title => row(title).includes('Done')) && row('Build a boat').includes('Waiting for your check'));
		check('it says that it is done: ' + log(), says('It is NOT done: the user has to check what no worker could.') && list().includes('3 of 5 done'));
		check('what waits for the check does not wait: ' + row('Sew a sail'), row('Sew a sail').includes('Waits for 004'));
		await until('that it is refused', () => says('Refused: This item waits for 004'));
		[...$$('.left button')].find(b => b.textContent === 'See what changed').click();
		await until('what to check', () => $('dialog').textContent.includes('The boat on Windows'));
		[...$$('dialog button')].find(b => b.textContent === 'I checked it').click();
		await until('the last one, without a word to the chat', () => row('Sew a sail').includes('Done') && list().includes('5 of 5 done'));
		await until('that it is over', () => says('The list is over. Tell the user how each item ended'));
		press('Clear the list');
		await until('it to be gone', () => !list());`,
		"!use backlog {\"match\": \"Harbour\"}\n!answer",
		strings.Join([]string{
			lists("1", "crane.txt", "2", "rope.txt", "3", "./crane.txt", "4", "boat.txt", "5", "sail.txt"), takes("1", "2", "3", "4"),
			checksAndBringsIn("1", "test -f crane.txt"), when("Worker 1 ended", takes("2", "3")),
			checksAndBringsIn("2", "test -f boat.txt"), when("Worker 2 ended", takes("5")),
			checksAndBringsIn("3", "test -f rope.txt"), checksAndBringsIn("4", "grep -q blue crane.txt"),
			when("Something of the list can go on now", takes("5")), checksAndBringsIn("5", "test -f sail.txt"),
		}, "\n"))
	for _, id := range []string{"001-crane", "002-rope", "003-paint", "005-sail"} {
		if got := item(id); !strings.Contains(got, "status: done") || !strings.Contains(got, "## Built by a worker (") || !strings.Contains(got, "Nothing is left to check.") {
			t.Errorf("item %s says %s", id, got)
		}
	}
	if got := item("004-boat"); !strings.Contains(got, "status: done") || !strings.Contains(got, "- The boat on Windows") || !strings.Contains(got, "For you to judge:\n\n- Its colour: artifacts/boat.png") || !strings.Contains(got, "You checked what was left on ") {
		t.Errorf("the item with something to check says %s", got)
	}
	// Nothing is released: all of it is on the staging branch, and what the others see is as it was.
	if tags := gitSays(t, code, "tag"); tags != "" || gitSays(t, code, "rev-parse", "main") != started {
		t.Errorf("main moved, or there are the tags %q", tags)
	}
	if fileIn(t, folder, "crane.txt") != "crane\nblue" || fileIn(t, folder, "sail.txt") != "sail" {
		t.Error("not all of it is in the project")
	}
}

func TestTheUserStopsTheListChangesItsOrderAndTakesAnItemOut(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "!say Lifting.\n!wait"})
	for _, name := range []string{"002-rope", "003-paint", "004-boat"} {
		logs(t, folder, name, "Make "+name[4:], "", "!run echo "+name[4:]+" >"+name[4:]+".txt", itsThere)
	}
	signedIn(t)
	chat(t, folder, `const row = title => [...$$('.listed li')].find(li => li.textContent.includes(title)), order = () => [...$$('.listed a')].map(a => a.textContent).join();
		const on = (title, text) => [...row(title).querySelectorAll('button')].find(b => b.textContent === text).click();
		await f.contentWindow.fetch('/api/lanes/at-once', { method: 'POST', headers: { 'content-type': 'application/json' }, body: '{"workers": 1}' });
		say(0);
		await until('a worker, and no more than the user wants', () => row('Add a crane').textContent.includes('A worker is at it') && says('Refused: As many workers are at work as the user wants at once.'));
		on('Make paint', 'Move up');
		await until('the new order', () => order() === 'Add a crane,Make paint,Make rope,Make boat');
		check('what is at work can be moved', ![...row('Make paint').querySelectorAll('button')].some(b => b.textContent === 'Move up'));
		on('Make boat', 'Take out');
		await until('it to be out', () => row('Make boat').textContent.includes('You took it out'));
		check('one cannot be moved past what is over', [...row('Make rope').querySelectorAll('button')].some(b => b.textContent === 'Move up'));
		f.contentWindow.confirm = () => true;
		on('Add a crane', 'Take out');
		await until('that its worker is stopped, and the order holds', () => says('Stopped: Add a crane') && says('Refused: Item 003 comes first on the list.'));
		check('the chat took up what is out: ' + log(), (log().match(/Refused: The user took this item out of the list/g) ?? []).length === 2);
		await until('the next one', () => row('Make paint').textContent.includes('Done'));
		press('Stop the list');
		await until('it to be stopped', () => $('qbs-list').textContent.includes('1 of 4 done, stopped'));
		say(1);
		await until('that nothing of it starts', () => says('Refused: The list is stopped'));
		on('Make boat', 'Put back');
		await until('it to be back', () => row('Make boat').textContent.includes('Can start'));
		press('Go on');
		await until('the rest', () => row('Make rope').textContent.includes('Done') && row('Make boat').textContent.includes('Not built. It needs a key.'));`,
		strings.Join([]string{
			lists("1", "crane.txt", "2", "rope.txt", "3", "paint.txt", "4", "boat.txt"), takes("1", "2"),
			when("Worker 1 ended", takes("1", "4", "2", "3")),
			checksAndBringsIn("2", "test -f paint.txt"),
			when("The user has the list go on", takes("2")),
			checksAndBringsIn("3", "test -f rope.txt"), when("Worker 3 ended", use("leave_item", "item", "4", "why", "It needs a key."), "!answer"),
		}, "\n"),
		takes("2"))
	if got := fileIn(t, folder, ".backlog/items/001-crane.md"); !strings.Contains(got, "status: open") {
		t.Errorf("nothing came of the one that was taken out, and it says %s", got)
	}
	if got := fileIn(t, folder, ".backlog/items/004-boat.md"); !strings.Contains(got, "status: open") || !strings.HasSuffix(got, "It needs a key.") {
		t.Errorf("the one that was left says %s", got)
	}
}

func TestAProjectThatCannotBeBuiltGetsNoList(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": `!report {"summary": "", "left": [], "missing": "it needs Windows"}`})
	logs(t, folder, "002-rope", "Tie a rope to it", "")
	logs(t, folder, "003-paint", "Paint it", "triage: needs-triage\n")
	signedIn(t)
	chat(t, folder, `say(0);
		await until('that one is not cleared yet', () => says('Refused: Nothing is put on the list, because of item 003. Nobody has looked at it yet.'));
		await until('why the next one is not taken', () => says("Refused: No worker can take this: the project can't be built in a sandbox."));
		say(1);
		await until('why there is no list', () => says("Refused: No worker can take this: the project can't be built in a sandbox. Tell the user why.") && says('| it needs Windows'));
		check('the list it had before says that it can go on: ' + $('qbs-list').textContent, $('qbs-list').textContent.includes("No worker can take this") && ![...$$('qbs-list button')].some(b => b.textContent === 'Go on'));`,
		lists("2", "rope.txt", "3", ".")+"\n!answer\n"+lists("1", "crane.txt", "2", "rope.txt")+"\n"+takes("1")+"\n"+when("Worker 1 ended", takes("2")),
		lists("2", "rope.txt")+"\n!answer")
}
