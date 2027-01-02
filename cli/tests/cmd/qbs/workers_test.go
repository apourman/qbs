package qbs_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
	"github.com/apourman/qbs/tools/testkit/sandboxes"
)

// harbor is a folder with one project, whose items tell the stand-in for Claude what to do.
func harbor(t *testing.T, items map[string]string) (folder string) {
	t.Helper()
	t.Setenv("QBS_TEST_CHROME", browser.Find(t)) // before HOME changes
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	machine.Home(t, home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	sandboxes.StandIn(t, filepath.Join(home, ".qbs", "sandboxes"))
	files := map[string]string{"harbor/main.txt": "one\n", "harbor/.gitignore": ".backlog/\n"}
	for name, body := range items {
		files["harbor/.backlog/items/"+name+".md"] = "---\ntitle: Add a crane\nstatus: open\n---\n\n" + body + "\n"
	}
	folder = machine.Projects(t, files)
	code := filepath.Join(folder, "harbor")
	machine.Git(t, code, "init", "-q", "-b", "next")
	machine.Git(t, code, "add", "-A")
	machine.Git(t, code, "-c", "user.name=Sam", "-c", "user.email=sam@example.com", "commit", "-qm", "Start")
	return folder
}

const worker = `const box = () => $('qbs-worker'), says = text => box().textContent.includes(text), press = text => [...box().querySelectorAll('button')].find(b => b.textContent === text).click();
	const status = () => $('#rProps .status').textContent;
	f.contentWindow.confirm = () => true;
	`

func open(t *testing.T, folder, item, script string) {
	t.Helper()
	wrong := browser.Play(t, `f.src = '/p/harbor/items/`+item+`'; await new Promise(r => { f.onload = r; });`+worker+script, func() http.Handler { return page(t, program, folder) })
	if wrong != "" {
		t.Error(wrong)
	}
}

func TestAWorkerBuildsAnItemFromItsPage(t *testing.T) {
	folder := harbor(t, map[string]string{
		"001-crane": "!say Looking around.\n!run echo crane >>main.txt; mkdir -p tests; echo t >tests/crane.sh\n" + `!report {"summary": "There is a crane.", "checked": ["It lifts"], "left": ["The crane on Windows"], "look": ["Its colour"], "limits": ["Anything on Windows"]}`,
		"002-rope":  "!run echo rope >rope.txt; echo x >.mcp.json\n" + `!report {"summary": "There is a rope.", "checked": ["It holds"], "left": []}`,
		"003-boat":  `!report {"summary": "", "left": [], "missing": "it needs .NET Framework, which is for Windows only"}`,
	})
	code := filepath.Join(folder, "harbor")
	// Nobody is signed in, and the page says how.
	open(t, folder, "001-crane", `
		await until('a button', () => says('Give it to a worker'));
		press('Give it to a worker');
		await until('that nobody is signed in', () => says('Claude is not signed in yet.') && $('qbs-worker a[href="/?page=setup"]'));
		await until('the item to be open again', () => status() === 'open');`)
	var said bytes.Buffer
	if err := runQbs("", []string{"workers", "sign-in"}, strings.NewReader("wrong\n"), &said, &said); err == nil || strings.Contains(said.String(), "You are signed in") {
		t.Errorf("a wrong code: %v, %s", err, &said)
	}
	if err := runQbs("", []string{"workers", "sign-in"}, strings.NewReader("right\n"), &said, &said); err != nil || !strings.Contains(said.String(), "You are signed in") {
		t.Fatalf("signing in: %v, %s", err, &said)
	}
	open(t, folder, "001-crane", `
		await until('a button', () => says('Give it to a worker again'));
		press('Give it to a worker again');
		// The item's status comes with a later look than its work does.
		await until('the work', () => says('What it changed') && status() !== 'open');
		check('it does not say what it changed: ' + box().textContent, says('main.txt') && says('tests/crane.sh') && says('There is a crane.') && says('Its colour') && says('It lifts') && says('Looking around.'));
		check('a test script is not marked', [...$$('.runs')].length === 1);
		check('it does not say what waits', says('Waiting for your check') && says('Not done yet. Check these yourself:') && says('The crane on Windows') && says('This runs code a worker wrote on your computer, outside the sandbox. Look at what changed first.'));
		check('the item is ' + status(), status() === 'doing');
		$('.files details').open = true;
		await until('what changed in the file', () => says('+crane'));
		press('Put a copy in a folder');
		await until('the copy', () => /copies[\\/]001-crane/.test(box().textContent));
		press('Bring it into the project');
		await until('it in the project', () => says('In the project, on the branch next'));
		await wait(50);
		check('it is done before the user checked it', status() === 'doing' && says('Waiting for your check'));
		$('.close').click(); await until('the board', () => $('.card[data-id="001-crane"]'));
		check('the board does not say that it waits', $('.card[data-id="001-crane"]').textContent.includes('waiting for your check'));
		const put = async body => { const got = await f.contentWindow.fetch('/p/harbor/api/items/001-crane', { method: 'PUT', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) }); return got.status + ' ' + (await got.json()).error; };
		for (const body of [{ status: 'done' }, { 'status ': 'done' }]) { const said = await put(body); check('it can be marked as done: ' + said, said.startsWith('409') && said.includes('I checked it')); }
		$('.card[data-id="001-crane"]').click(); await until('the item', () => says('I checked it'));
		$('#toEdit').click(); $('#form [name=status]').value = 'done'; $('#form').requestSubmit();
		await until('why it is not done', () => !$('#fBanner').hidden && $('#fBanner').textContent.includes('This waits for your check'));
		$('#cancel').click(); await until('the item again', () => says('I checked it') && status() === 'doing');
		press('I checked it');
		await until('it to be done', () => status() === 'done');`)
	if got, err := os.ReadFile(filepath.Join(code, "main.txt")); err != nil || string(got) != "one\ncrane\n" {
		t.Errorf("main.txt says %q, %v", got, err)
	}
	// Nothing is left to check, so bringing it in is all. The page knows the limit by now.
	open(t, folder, "002-rope", `
		await until('the limit', () => says("Part of this project can't be checked in a sandbox: Anything on Windows."));
		press('Give it to a worker');
		await until('the work', () => says('Ready to bring in'));
		check('a file that starts programs is not marked: ' + box().textContent, [...$$('.starts')].length === 1 && says('The chat cannot bring this in.'));
		press('Bring it into the project');
		await until('it to be done', () => status() === 'done');`)
	open(t, folder, "003-boat", `
		await until('a button', () => says('Give it to a worker'));
		press('Give it to a worker');
		await until('why not', () => says('.NET Framework') && says("No worker can take this: the project can't be built in a sandbox."));
		await until('the item to be open again', () => status() === 'open');
		check('it can be given again', !says('Give it to a worker again'));
		f.src = '/?project=harbor'; await new Promise(r => { f.onload = r; });
		const lane = () => $('qbs-lane').textContent;
		await until('the project to say so', () => lane().includes("This project can't be built in a sandbox: it needs .NET Framework, which is for Windows only. So it has no workers. Chat, notes and backlog still work."));
		[...$$('qbs-lane button')].find(b => b.textContent === 'Try again').click();
		f.src = '/?project=harbor&open=harbor/backlog/items/003-boat.md'; await new Promise(r => { f.onload = r; });
		await until('the item to offer a worker beside the project too', () => says('Give it to a worker again'));
		await until('it to try again', () => lane().includes('No worker has reported on this project yet'));
		f.contentWindow.confirm = () => true;
		[...$$('qbs-lane button')].find(b => b.textContent === 'Clear it').click();
		await until('the sandbox to be gone', () => !lane().includes('kept for the next worker'));`)
	if left, _ := os.ReadDir(filepath.Join(os.Getenv("HOME"), ".qbs", "sandboxes", "boxes")); len(left) != 0 {
		t.Errorf("there is still %v", left)
	}
}

// The page says which large files of Git LFS a worker did not get, and how those show that came in.
func TestThePageSaysWhatBecomesOfLargeFiles(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "!run printf 'a crane' >crane.png\n" + `!report {"summary": "There is a crane.", "checked": ["It lifts"], "left": []}`})
	code := filepath.Join(folder, "harbor")
	for name, text := range map[string]string{".gitattributes": "*.png filter=lfs -text\n", "ship.png": "version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat("ab", 32) + "\nsize 9\n"} {
		if err := os.WriteFile(filepath.Join(code, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	machine.Git(t, code, "add", "-A")
	machine.Git(t, code, "-c", "user.name=Sam", "-c", "user.email=sam@example.com", "commit", "-qm", "A ship")
	var said bytes.Buffer
	if err := runQbs("", []string{"workers", "sign-in"}, strings.NewReader("right\n"), &said, &said); err != nil {
		t.Fatalf("signing in: %v, %s", err, &said)
	}
	open(t, folder, "001-crane", `
		await until('a button', () => says('Give it to a worker'));
		press('Give it to a worker');
		await until('the work', () => says('Ready to bring in'));
		check('it does not say what the worker did not get', says("1 large file is not on this computer, so the copy has a small text file in its place. To get it, run git lfs pull in the project's folder."));
		press('Bring it into the project');
		await until('how it came in', () => says('In the project, on the branch next') && says("1 large file shows as a small text file until you run git lfs pull in the project's folder."));`)
}

// The item is open again only once the sandbox of its worker is closed, which takes a while.
func TestThePageFollowsAnItemUntilItIsOpenAgain(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "Nobody is signed in."})
	slow := filepath.Join(os.Getenv("HOME"), ".qbs", "sandboxes", "slow-stop")
	if err := os.WriteFile(slow, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(slow) })
	wrong := browser.Play(t, `f.src = '/p/harbor/items/001-crane'; await new Promise(r => { f.onload = r; });`+worker+`
		await until('a button', () => says('Give it to a worker'));
		press('Give it to a worker');
		await until('that nobody is signed in', () => says('Claude is not signed in yet.') && status() === 'doing');
		// The page draws its board anew for news, which is the worker's end, and not each time it looks.
		let drawn = 0;
		new f.contentWindow.MutationObserver(() => drawn++).observe($('#board'), { childList: true });
		await wait(10000);
		check('without news the board was drawn ' + drawn + ' times', drawn < 4);
		await fetch('/test/closed');
		await until('the item to be open again', () => status() === 'open');`, func() http.Handler {
		return does(page(t, program, folder), "/test/closed", func() {
			if err := os.Remove(slow); err != nil {
				t.Error(err)
			}
		})
	})
	if wrong != "" {
		t.Error(wrong)
	}
}

func TestClosingQbsEndsItsWorkers(t *testing.T) {
	t.Run("told to stop", func(t *testing.T) { closing(t, func(a *app) { a.stop(t) }) })
	t.Run("with Ctrl+C", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("no program can press Ctrl+C for another one on Windows")
		}
		closing(t, func(a *app) {
			a.ended = true
			if err := a.cmd.Process.Signal(os.Interrupt); err != nil {
				t.Fatal(err)
			}
			if err := a.cmd.Wait(); a.cmd.ProcessState.ExitCode() != 130 {
				t.Errorf("it ended with %v", err)
			}
		})
	})
}

// closing closes a qbs with a worker that waits, and wants to find what that had made.
func closing(t *testing.T, end func(*app)) {
	folder := harbor(t, map[string]string{"001-crane": "!run echo half >half.txt\n!say Now I wait.\n!wait"})
	if err := runQbs("", []string{"workers", "sign-in"}, strings.NewReader("right\n"), &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	a := startServing(t, program, folder)
	pages, err := a.letIn()
	if err != nil {
		t.Fatal(err)
	}
	wrong := browser.Play(t, `f.src = '/p/harbor/items/001-crane'; await new Promise(r => { f.onload = r; });`+worker+`
		await until('a button', () => says('Give it to a worker'));
		press('Give it to a worker');
		await until('it to work', () => says('Now I wait.') && says('A worker is at this') && status() === 'doing');`, func() http.Handler { return pages })
	if wrong != "" {
		t.Fatal(wrong)
	}
	end(a)
	open(t, folder, "001-crane", `
		await until('what it made', () => says('Waiting for your check') && says('half.txt') && says('Now I wait.'));`)
}

// Whichever way somebody comes to the board, what waits for the user's check is not done.
func TestNoBoardMarksAnItemThatWaitsAsDone(t *testing.T) {
	folder := boards(t, "harbor")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	code, err := filepath.EvalSymlinks(filepath.Join(folder, "harbor"))
	if err != nil {
		t.Fatal(err)
	}
	kept := &lanefiles.Folder{Dir: filepath.Join(home, ".local", "share", "qbs", "lanes")}
	if _, err := kept.Add(lanes.Project{Name: "harbor", Code: code}, lanes.Worker{Item: "001-a", State: lanes.Finished, Made: "abc", Report: lanes.NoReport()}); err != nil {
		t.Fatal(err)
	}
	command, err := openBoard(t, filepath.Join(folder, "harbor")).letIn()
	if err != nil {
		t.Fatal(err)
	}
	ways := map[string]http.Handler{"qbs app": page(t, program, folder), "qbs backlog": command}
	if linked := filepath.Join(t.TempDir(), "linked"); os.Symlink(folder, linked) == nil { // Windows may not allow it
		ways["qbs app through a link"] = page(t, program, linked)
	}
	for name, h := range ways {
		if rec := machine.Request(h, "PUT", "http://localhost/p/harbor/api/items/001-a", `{"status":"done"}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "I checked it") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if text, err := os.ReadFile(filepath.Join(code, ".backlog", "items", "001-a.md")); err != nil || !strings.Contains(string(text), "status: open") {
		t.Errorf("the item says %s, %v", text, err)
	}
}

// A Console account signs in at Claude's own prompt, on a terminal. What it leaves lies where the
// sign-in does, so a worker started afterwards finds it, unless it is a key, which does not.
func TestAWorkerUsesTheSignInOfAConsoleAccount(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "!run echo crane >>main.txt\n" + `!report {"summary": "There is a crane.", "left": []}`})
	signIns := filepath.Join(os.Getenv("HOME"), ".qbs", "sign-ins", "claude")
	sign := func(typed string, args ...string) (string, error) {
		var said bytes.Buffer
		err := runQbs("", append([]string{"workers", "sign-in"}, args...), strings.NewReader(typed+"\n"), &said, &said)
		return said.String(), err
	}
	if said, err := sign("right"); err != nil {
		t.Fatal(said, err)
	}
	// A key that Claude creates goes with the sandbox, and takes the earlier sign-in with it.
	said, err := sign("key", "--console")
	if err == nil || strings.Contains(said, "You are signed in") || !strings.Contains(err.Error(), "Sign in with your Console account") {
		t.Errorf("with a key: %s, %v", said, err)
	}
	said, err = sign("console", "--console")
	if err != nil || !strings.Contains(said, "You are signed in") || !strings.Contains(said, "Anthropic Console account") {
		t.Fatalf("with a Console account: %s, %v", said, err)
	}
	if _, err := os.Stat(filepath.Join(signIns, "signed-in")); err == nil {
		t.Error("the sign-in of the plan is still there")
	}
	open(t, folder, "001-crane", `
		await until('a button', () => says('Give it to a worker'));
		press('Give it to a worker');
		await until('the work', () => says('What it changed'));`)
	// Signing in the other way replaces it.
	if said, err := sign("right"); err != nil {
		t.Fatal(said, err)
	}
	if _, err := os.Stat(filepath.Join(signIns, "configs", "default.json")); err == nil {
		t.Error("the sign-in of the Console account is still there")
	}
	if said, err := sign("console", "codex", "--console"); err == nil || !strings.Contains(err.Error(), "Console") {
		t.Errorf("Codex: %s, %v", said, err)
	}
}
