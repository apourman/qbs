package qbs_test

import (
	"bytes"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
	"github.com/apourman/qbs/tools/testkit/sandboxes"
)

// hideGit returns a PATH of this computer on which there is no Git.
func hideGit(t *testing.T) string {
	t.Helper()
	dirs := filepath.SplitList(os.Getenv("PATH"))
	if runtime.GOOS == "windows" {
		// The stand-in for a sandbox needs a sh, which Git for Windows has apart from its git.
		said, err := exec.Command("git", "--exec-path").Output()
		if err != nil {
			t.Fatal(err)
		}
		shell := filepath.Join(strings.TrimSpace(string(said)), "..", "..", "..", "usr", "bin")
		var without []string
		for _, dir := range dirs {
			if _, err := os.Stat(filepath.Join(dir, "git.exe")); err != nil {
				without = append(without, dir)
			}
		}
		return strings.Join(append(without, shell), ";")
	}
	// Git sits among the system's programs, so all of those but it are linked into one folder.
	without := t.TempDir()
	for _, dir := range dirs {
		programs, _ := os.ReadDir(dir)
		for _, program := range programs {
			if !strings.HasPrefix(program.Name(), "git") {
				_ = os.Symlink(filepath.Join(dir, program.Name()), filepath.Join(without, program.Name())) // the first wins
			}
		}
	}
	return without
}

// From a computer without Git to a finished item: Setup gets one, and with it a project is made,
// saved on a code server, worked on and finished.
func TestAComputerWithoutGit(t *testing.T) {
	if os.Getenv("QBS_TEST_GIT") == "" {
		t.Skip("it downloads Git from GitHub: set QBS_TEST_GIT=1")
	}
	t.Setenv("QBS_TEST_CHROME", browser.Find(t)) // before HOME changes
	var c *computer
	wrong := browser.Play(t, `
		f.src = '/?page=setup'; await new Promise(r => { f.onload = r; });
		const setup = () => $('#setup').textContent;
		await until('that there is no Git', () => setup().includes('The program git is not installed') && $('#get-git'));
		check('new projects do not wait for it', setup().includes('Needs Git'));
		$('#get-git').click();
		await until('the Git that qbs got', () => setup().includes('which qbs got for its own use'));
		await until('the question for a name', () => $('#edit-name'));
		type($('#edit-name'), 'Sam');
		type($('#edit-email'), 'sam@example.com');
		$('#edit-name').form.requestSubmit();
		await until('the name', () => setup().includes('Sam, sam@example.com'));`+fillIn+`
		await until('the answer on Setup', () => !$('#create').disabled);
		$('#create').click();
		await until('the project', () => $('.made'));`, func() http.Handler {
		c = newComputer(t)
		// The test's own Git stays, for what stands in for the code server.
		t.Setenv("QBS_TEST_PATH", c.Path("bin")+string(os.PathListSeparator)+hideGit(t))
		t.Setenv("GIT_CONFIG_NOSYSTEM", "") // the settings that come with the brought Git apply
		// Where Git's installer for Windows puts it, which qbs looks in too.
		t.Setenv("ProgramFiles", c.Path("programs"))
		t.Setenv("ProgramW6432", c.Path("programs"))
		config := strings.Replace(c.Read(".gitconfig"), "[user]\n\tname = me\n\temail = me@example.com\n", "", 1)
		c.write(config, ".gitconfig")
		sandboxes.StandIn(t, c.Path(".qbs", "sandboxes"))
		return c.Page
	})
	if wrong != "" {
		t.Fatal(wrong)
	}
	if brought, _ := filepath.Glob(c.Path(".qbs", "git", "*", "cmd", "git*")); len(brought) == 0 {
		t.Fatal("qbs brought no Git")
	}

	items := c.notes("recipe-box", "backlog")
	item := "---\ntitle: Add a recipe\nstatus: open\n---\n\n!run echo soup >soup.txt\n" + `!report {"summary": "There is soup.", "checked": ["It is hot"], "left": []}` + "\n"
	if err := os.WriteFile(filepath.Join(items, "items", "009-soup.md"), []byte(item), 0o600); err != nil {
		t.Fatal(err)
	}
	var said bytes.Buffer
	if err := runQbs("", []string{"workers", "sign-in"}, strings.NewReader("right\n"), &said, &said); err != nil {
		t.Fatalf("signing in: %v, %s", err, &said)
	}
	if wrong := browser.Play(t, `f.src = '/p/recipe-box/items/009-soup'; await new Promise(r => { f.onload = r; });`+worker+`
		await until('a button', () => says('Give it to a worker'));
		press('Give it to a worker');
		await until('the work', () => says('Ready to bring in'));
		press('Bring it into the project');
		await until('it to be done', () => status() === 'done');`, func() http.Handler { return c.Page }); wrong != "" {
		t.Fatal(wrong)
	}
	code := c.Path("repos", "recipe-box")
	if got := machine.Git(t, code, "show", "next:soup.txt"); got != "soup\n" {
		t.Errorf("soup.txt says %q", got)
	}
	// What a worker brought in goes to the code server by itself, within a minute.
	there := filepath.Join(c.Forge, "me", "recipe-box.git")
	for began := time.Now(); machine.Git(t, there, "ls-tree", "--name-only", "next", "soup.txt") == ""; time.Sleep(time.Second) {
		if time.Since(began) > time.Minute+machine.Patience { // qbs looks once a minute
			t.Fatal("the code server never got the work")
		}
	}
}
