package qbs_test

import (
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// fillIn opens the form and fills it in, as each of these tests begins.
const fillIn = `
	(await until('the New project button', () => $('#new'))).click();
	await until('the question', () => !$('#code').disabled);
	const create = $('#create'), steps = () => $$('#plan li').length, note = () => $('#code-note').textContent;
	const pick = code => { $('#code').value = code; $('#code').dispatchEvent(new f.contentWindow.Event('input', { bubbles: true })); };
	type($('[name=name]'), 'Recipe box');
	type($('[name=about]'), 'Keeps our recipes.');
`

func TestNewProjectScreenFromFormToFirstItem(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, fillIn+`
		check('the plan names the folder', $('#plan').textContent.includes('~/repos/recipe-box'));
		check('it says what it writes for Claude', $('#plan').textContent.includes('Writes one line in Claude’s settings for this project, on this computer only'));

		type($('[name=about]'), '');
		create.click();
		check('it asks what the project is', !$('#form').checkValidity() && !$('#plan .doing'));
		type($('[name=about]'), 'Keeps our recipes.');

		type($('[name=name]'), 'lantern');
		create.click();
		await until('a refusal', () => $('#refusal').textContent.includes('already a project called Lantern'));
		$('[name=saveOnline]').click();
		check('the refusal stays while the name does', $('#refusal').textContent);
		$('[name=saveOnline]').click();
		type($('[name=name]'), 'Recipe box');
		check('the refusal goes with the name', !$('#refusal').textContent);

		check('it starts with the answer on Setup', $('#code').selectedOptions[0].textContent === 'On my own server, with a GitHub copy' && steps() === 6);
		pick('alone');
		check('one step less without the copy', steps() === 5 && note().includes('only copy'));
		pick('github');
		check('GitHub needs no server', steps() === 5 && $('#plan').textContent.includes('Creates its GitHub repository') && !$('#plan').textContent.includes('Forgejo'));
		pick('here');
		check('four on this computer', steps() === 4 && note().includes('If this computer breaks'));
		pick('server');
		check('the copy comes back', steps() === 6);
		f.contentWindow.eval('setup = null; showPlan()');
		check('it waits while Setup is unknown', $('#create').disabled && $('#code').disabled);
		f.contentWindow.dispatchEvent(new Event('focus'));
		await until('Setup again', () => !$('#create').disabled && $('#code').value === 'server');

		type($$('[name=first]').at(-1), 'Add a recipe: paste a link');
		type($$('[name=first]').at(-1), 'List <b>"all"</b> recipes');
		check('there is always an empty line', $$('[name=first]').length === 3 && !$$('[name=first]')[2].value);
		check('the plan counts them', $('#plan').textContent.includes('Your 2 items'));
		const key = new f.contentWindow.KeyboardEvent('keydown', { key: '/', bubbles: true, cancelable: true });
		$('[name=about]').dispatchEvent(key);
		check('a slash can be typed', !key.defaultPrevented);

		const colours = () => $$('#nav .sq').map(s => s.style.cssText + s.nextSibling.textContent).filter(s => !s.includes('recipe-box')).join('|'), before = colours();
		check('there are projects to compare', before.split('|').length === 8);
		$('#nav button').click();
		await until('Home', () => $('.projects'));
		$('#new').click();
		check('looking elsewhere keeps the form', $('[name=name]').value === 'Recipe box' && $$('[name=first]').length === 3);

		await until('the question again', () => !$('#create').disabled);
		$('#create').click();
		check('the form waits', $('#create').disabled && $('[name=name]').disabled);
		await until('the project', () => $('.made'));
		check('the other projects keep their colours', colours() === before);
		check('it is ready', $('h1').textContent === 'recipe-box is ready');
		check('it lists what was made', ['Home for its notes', 'Code folder', 'Forgejo', 'GitHub copy', '3 items'].every(x => $('.made').textContent.includes(x)));
		check('titles read as they were typed', $$('.col .t').map(t => t.textContent).join('|') === 'Set up the code structure and checks|Add a recipe: paste a link|List <b>"all"</b> recipes');

		let copied = '';
		Object.defineProperty(f.contentWindow.navigator, 'clipboard', { value: { writeText: async text => { copied = text; } } });
		const copy = $('.next .btn');
		copy.click(); await wait(10); copy.click(); await wait(10);
		check('it copies the message for Claude', copied === '/backlog-session 001' && copy.textContent === 'Copied');
		await wait(4000);
		check('the button is itself again', copy.textContent === 'Copy for Claude');
		let shown = '';
		f.contentWindow.prompt = (_, text) => { shown = text; };
		f.contentWindow.navigator.clipboard.writeText = async () => { throw new Error('not allowed'); };
		copy.click(); await wait(10);
		check('a browser that refuses to copy shows it instead', shown === '/backlog-session 001');

		$('#new').click();
		check('the next form is empty', !$('[name=name]').value && $$('[name=first]').length === 1);`, func() http.Handler {
		c = newComputer(t)
		c.savesNotes()
		// Enough others to want the new one's colour, whatever its name gives.
		for _, dir := range []string{"Lantern", "a/.specs", "b/.specs", "c/.specs", "d/.specs", "e/.specs", "s/.specs", "t/.specs", "z/.specs"} {
			if err := os.MkdirAll(c.Path("repos", dir), 0o755); err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(dir, ".specs") {
				if err := os.WriteFile(c.Path("repos", dir, "spec.md"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestNewProjectScreenAfterAFailure(t *testing.T) {
	wrong := browser.Play(t, fillIn+`
		create.click();
		// A step shows as failed while the answer still streams; the name is free once it ended.
		const failed = await until('a failed step, and the end of the run', () => !$('[name=name]').disabled && $('#plan .failed'));
		check('it says which step and why', failed.textContent.includes('GitHub copy') && failed.textContent.includes('Forgejo answered 500'));
		check('what is done stays ticked off', $$('#plan .done').length === 4);
		check('it offers another try', $('#create').textContent === 'Try again' && !$('#create').disabled);
		type($('[name=name]'), 'Another');
		check('another name starts a different project', !$('[name=name]').disabled && !$('#plan .done, #plan .failed') && $('#create').textContent === 'Create project' && !$('#code :disabled'));
		check('it says what is left of the first', $('#after').textContent.includes('What was made for recipe-box stays'));
		type($('[name=name]'), 'Recipe box');
		check('the first name carries on', $$('#plan .done').length === 4 && $('#plan .failed') && $('#create').textContent === 'Try again');
		await fetch('/api/setup/code', { method: 'POST', headers: { 'content-type': 'application/json' }, body: '{"code":"here"}' });
		f.contentWindow.dispatchEvent(new Event('focus'));
		await until('the new answer on Setup', () => f.contentWindow.eval('setup.code') === 'here');
		check('it does not change the project that was begun', $('#code').value === 'server');
		check('the code stays on the server', $$('#code :disabled').map(o => o.value).join() === 'github,here');
		pick('alone');
		check('the copy is no problem any more', !$('#plan .failed') && $$('#plan .done').length === 4);
		$('#create').click();
		await until('the project', () => $('.made'));
		check('it claims no copy', !$('.made').textContent.includes('GitHub'));
		$('#nav button').click();
		await until('the warning on Home', () => $('#lists').textContent.includes('The code of recipe-box is only on this computer'));`, func() http.Handler {
		c := newComputer(t)
		c.Fail["POST /api/v1/repos/me/recipe-box/push_mirrors"] = http.StatusInternalServerError
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestNewProjectScreenWithANameGitHubHas(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, fillIn+`
		pick('github');
		create.click();
		await until('a refusal', () => $('#refusal').textContent.includes('GitHub already has a repository called octo/recipe-box'));
		check('nothing was made, and the name can be changed', !$('#plan .done') && f.contentDocument.activeElement === $('[name=name]'));
		type($('[name=name]'), 'Recipe box two');
		create.click();
		await until('the project', () => $('.made'));
		check('it is on GitHub', $('.made a').href === 'https://github.com/octo/recipe-box-two');`, func() http.Handler {
		c = newComputer(t)
		c.gitHubHas("recipe-box")
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	if made, _ := os.ReadDir(c.Path("repos")); len(made) != 1 {
		t.Errorf("made %v", made)
	}
}

// Where this computer can run the Forgejo that comes with qbs, a new project is saved there
// without any setup.
func TestNewProjectScreenStartsWithTheForgejoWithQbs(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, `
		`+onSetup+`await until('Setup', () => $('#change-github'));
		check('Setup says what qbs will do', $('.do').textContent.includes('Put their code in Forgejoqbs sets it up with your first project'));`+fillIn+`
		check('it starts there', $('#code').value === 'qbs' && $('#code').selectedOptions[0].textContent === 'In the Forgejo that comes with qbs' && !$('#code-note .bad'));
		check('and says what that sets up', $('#plan').textContent.includes('Sets up the Forgejo that comes with qbs') && !create.disabled);
		check('a server that the user does not have is not offered', $$('#code option').map(o => o.value).join() === 'github,qbs,here');
		pick('here');
		check('and only here sets nothing up', !$('#plan').textContent.includes('Sets up the Forgejo'));`, func() http.Handler {
		c = newComputer(t)
		for _, name := range []string{".config", "vault"} {
			if err := os.RemoveAll(c.Path(name)); err != nil {
				t.Fatal(err)
			}
		}
		c.Version = ""
		machine.Git(t, c.Home, "config", "--global", "--remove-section", "forgejo")
		c.write("", "github", "signed-out")
		runs := sync.OnceValues(func() (string, error) {
			return build(version, usual.url, taken, nil, "-X main.canRunForgejo=yes")
		})
		c.Page = page(t, runs, c.Path("repos"))
		return c.answers()
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestNewProjectScreenWithOnlyGitHub(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, `
		`+onSetup+`await until('Setup', () => $('#change-github'));
		check('Setup says what it needs', $('.do').textContent.includes('Put their code on GitHubNeeds GitHub'));`+fillIn+`
		check('it starts with GitHub and says what is missing', $('#code').value === 'github' && $('#code-note .bad').textContent === 'GitHub is not connected.' && create.disabled);
		pick('server');
		check('so does a server', $('#code-note .bad').textContent === 'Forgejo is not connected.' && create.disabled);
		pick('here');
		check('this computer needs nothing', !$('#code-note .bad') && !create.disabled);
		pick('github');
		$('#code-note [data-to=setup]').click();
		(await until('Setup', () => $('#change-github'))).click();
		await until('the code', () => $('.code'));
		await fetch('/answer?at=answer');
		await until('the connection', () => $('.do').textContent.includes('Put their code on GitHubPrivate, under octo'));

		$('#new').click();
		await until('the account', () => $('#code').selectedOptions[0].textContent === 'On GitHub, under octo');
		check('what was typed is still there', $('[name=name]').value === 'Recipe box' && !$('#code-note .bad'));
		await fetch('/answer?at=fail&text=repo+create');
		$('#create').click();
		// A step shows as failed while the answer still streams; the name is free once it ended.
		const failed = await until('a failed step, and the end of the run', () => !$('[name=name]').disabled && $('#plan .failed'));
		check('it says which step and why', failed.textContent.includes('GitHub repository') && failed.textContent.includes('octo/recipe-box was not made on GitHub'));
		check('it offers another try', $('#create').textContent === 'Try again');
		await fetch('/answer?at=fail&text=nothing');
		$('#create').click();
		await until('the project', () => $('.made'));
		const link = $('.made a');
		check('it leads to the repository', $$('.made a').length === 1 && link.textContent === 'Open repository' && link.href === 'https://github.com/octo/recipe-box');
		$('#nav button').click();
		await until('Home', () => $('.projects'));
		check('Home says where it is', $('.lane').textContent.includes('On GitHub') && !$('#lists').textContent.includes('only on this computer'));`, func() http.Handler {
		c = newComputer(t)
		for _, name := range []string{".config", "vault"} {
			if err := os.RemoveAll(c.Path(name)); err != nil {
				t.Fatal(err)
			}
		}
		c.Version = ""
		machine.Git(t, c.Home, "config", "--global", "--remove-section", "forgejo")
		c.write("", "github", "signed-out")
		return c.answers()
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	if len(c.Asked) > 0 && strings.Contains(strings.Join(c.Asked, " "), "/api/v1/") {
		t.Errorf("Forgejo was asked %v", c.Asked)
	}
}
