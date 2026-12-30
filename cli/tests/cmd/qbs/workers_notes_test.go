package qbs_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// itemText is a whole item, on one line for printf.
func itemText(title, status, body string) string {
	return `---\ntitle: ` + title + `\nstatus: ` + status + `\n---\n\n` + body + `\n`
}

// nine logs so many items at once, and says why one was not.
func nine(what string) string {
	return `!run for i in $(seq 9); do qbs backlog new "` + what + ` $i" >"$HOME/said$i" 2>&1 || echo failed >"$HOME/failed" & done; wait; [ ! -e "$HOME/failed" ] || { cat "$HOME"/said*; false; }`
}

// A worker reaches the backlog only by asking the qbs outside its sandbox, and cannot say there that
// something is finished.
func TestWorkersLogItemsAndNeverFinishOne(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the qbs for a sandbox is one for Linux, which the stand-in for a sandbox cannot start here")
	}
	// ask puts a question past the command, as a worker could that was misled.
	const ask = `ask() { echo "$2" >"$HOME/.qbs-desk/$1.part"; mv "$HOME/.qbs-desk/$1.part" "$HOME/.qbs-desk/$1.ask"; until [ -f "$HOME/.qbs-desk/$1.answer" ]; do sleep 0.05; done; cat "$HOME/.qbs-desk/$1.answer"; }; `
	task := []string{
		`!run test "$(qbs notes backlog)" = "$HOME/qbs-notes/project/backlog" && mkdir -p "$(qbs notes research)/cranes" && echo tall >"$(qbs notes research)/cranes/height.md"`,
		// Nine at once from here, and nine more from the other worker.
		nine("Crane"),
		`!run qbs backlog new "Paint the crane" >"$HOME/new" && printf -- '---\ntitle: Paint the crane\nkind: polish\narea: cranes\n---\n\nRed.\n' >"$HOME/text" && qbs backlog write "$(basename "$(cat "$HOME/new")" .md)" "$HOME/text" && printf 'It rusts.\n' >"$HOME/more" && qbs backlog add "$(basename "$(cat "$HOME/new")" .md)" "$HOME/more"`,
		`!run printf 'It lifts.\n' >"$HOME/lifts" && qbs backlog add 001 "$HOME/lifts" && qbs backlog add 003 "$HOME/lifts"`,
	}
	for _, status := range []string{"done", "dropped", "open"} {
		for _, number := range []string{"001", "003"} { // its own, and another one
			task = append(task, `!run printf -- '`+itemText("Add a crane", status, "Mine now.")+`' >"$HOME/mine" && ! qbs backlog write `+number+` "$HOME/mine"`)
		}
	}
	task = append(task,
		`!run `+ask+`version=$(ask a '{"do":"get","item":{"id":"001-crane"}}' | sed 's/.*"version":"\([^"]*\)".*/\1/'); ask b '{"do":"save","item":{"id":"001-crane","title":"x","status":"done","version":"'$version'"}}' | grep -q 'not a worker'`,
		`!run `+ask+`ask c '{"do":"save","item":{"title":"Finished","status":"done"}}' | grep -q 'not a worker'`,
		`!run `+ask+`ask d '{"do":"save","item":{"id":"../../../main","title":"x"}}' | grep -q refused`,
		`!report {"summary": "", "checked": ["All"], "left": ["The crane on Windows"]}`)
	folder := harbor(t, map[string]string{
		"001-crane": strings.Join(task, "\n"),
		"002-rope":  nine("Rope") + "\n" + `!report {"summary": "", "checked": ["All"], "left": []}`,
		"003-boat":  "A boat.",
	})
	signedIn(t)
	open(t, folder, "001-crane", `
		const go = async id => { f.src = '/p/harbor/items/' + id; await new Promise(r => { f.onload = r; }); };
		await until('a button', () => says('Give it to a worker'));
		press('Give it to a worker');
		await until('it at work', () => status() === 'doing');
		await go('002-rope');
		await until('a button', () => says('Give it to a worker'));
		press('Give it to a worker');
		await until('the other to end', () => says('Give it to a worker again'));
		check('the other did not end well: ' + box().textContent, says('It changed nothing.'));
		await go('001-crane');
		await until('the first to end', () => says('Give it to a worker again'));
		check('it did not end well: ' + box().textContent, says('It changed nothing.'));
		$('.close').click(); await until('the board', () => $('.card[data-id="001-crane"]'));
		const logged = [...$$('.card')].filter(card => Number(card.dataset.id.slice(0, 3)) > 3).length;
		check('the board shows ' + logged + ' of what they logged', logged === 19);`)
	entries, err := os.ReadDir(filepath.Join(folder, "harbor", ".backlog", "items"))
	if err != nil {
		t.Fatal(err)
	}
	var numbers []string
	for _, entry := range entries {
		number, name, _ := strings.Cut(entry.Name(), "-")
		numbers = append(numbers, number)
		text := fileIn(t, folder, ".backlog/items/"+entry.Name())
		if strings.Contains(text, "\nstatus: done") || strings.Contains(text, "\nstatus: dropped") {
			t.Errorf("%s says\n%s", entry.Name(), text)
		}
		switch name {
		case "crane.md":
			if !strings.Contains(text, "It lifts.") && !strings.HasSuffix(text, "Mine now.") {
				t.Errorf("its own item says\n%s", text)
			}
		case "boat.md":
			if !strings.HasSuffix(text, "A boat.\n\nIt lifts.") {
				t.Errorf("another one says\n%s", text)
			}
		case "paint-the-crane.md":
			if !strings.Contains(text, "area: cranes\nstatus: open\n") || !strings.HasSuffix(text, "Red.\n\nIt rusts.") {
				t.Errorf("the new one says\n%s", text)
			}
		}
	}
	if len(numbers) != 22 || len(slices.Compact(numbers)) != 22 {
		t.Errorf("the numbers are %v", numbers)
	}
	if got := fileIn(t, folder, ".research/cranes/height.md"); got != "tall" {
		t.Errorf("the research says %q", got)
	}
}

// What was written since the last look is kept too, before a worker can touch it.
func TestANoteThatAWorkerSpoiltComesBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the qbs for a sandbox is one for Linux, which the stand-in for a sandbox cannot start here")
	}
	folder := harbor(t, map[string]string{"001-crane": `!run echo spoilt >"$(qbs notes research)/plan.md"` + "\n" + `!report {"summary": "", "checked": ["All"], "left": []}`})
	signedIn(t)
	research := filepath.Join(folder, "harbor", ".research")
	if err := os.MkdirAll(research, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(research, "plan.md"), []byte("the plan"), 0o600); err != nil {
		t.Fatal(err)
	}
	open(t, folder, "001-crane", `
		await until('a button', () => says('Give it to a worker'));
		press('Give it to a worker');
		await until('it to end', () => says('Give it to a worker again'));
		const got = await (await f.contentWindow.fetch('/api/versions/harbor/research/plan.md')).json();
		check('its versions are ' + JSON.stringify(got), JSON.stringify(got).match(/"at"/g)?.length === 2);`)
	if got := fileIn(t, folder, ".research/plan.md"); got != "spoilt" {
		t.Errorf("the note says %q", got)
	}
}

func TestWritingAnItemFromTheCommandLine(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "Old."})
	code := filepath.Join(folder, "harbor")
	file := filepath.Join(t.TempDir(), "text.md")
	const start = "---\ntitle: A new crane\nkind: \narea: \nstatus: done\nsource: \ncreated: \n---\n\nNew."
	for _, step := range []struct{ command, text, want string }{
		{"write", "---\ntitle: A new crane\nstatus: done\n---\n\nNew.\n", start},
		{"add", "More.\n", start + "\n\nMore."},
	} {
		if err := os.WriteFile(file, []byte(step.text), 0o600); err != nil {
			t.Fatal(err)
		}
		var said strings.Builder
		if err := runQbs(code, []string{"backlog", step.command, "1", file}, nil, &said, &said); err != nil || !strings.HasSuffix(strings.TrimSpace(said.String()), "001-crane.md") {
			t.Fatalf("%s: %v, %s", step.command, err, &said)
		}
		if got := fileIn(t, folder, ".backlog/items/001-crane.md"); got != step.want {
			t.Errorf("after %s it says\n%s", step.command, got)
		}
	}
	if err := runQbs(code, []string{"backlog", "add", "7", file}, nil, &strings.Builder{}, &strings.Builder{}); err == nil || !strings.Contains(err.Error(), `no item "7"`) {
		t.Errorf("an item that is not there: %v", err)
	}
}
