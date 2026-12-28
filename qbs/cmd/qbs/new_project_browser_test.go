package main

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/apourman/qbs/qbs/tests/browser"
)

// fillIn opens the form and fills it in, as each of these tests begins.
const fillIn = `
	(await until('the New project button', () => $('#new'))).click();
	await until('the switches', () => !$('[name=forgejo]').disabled);
	const create = $('#create'), steps = () => $$('#plan li').length;
	type($('[name=name]'), 'Recipe box');
	type($('[name=about]'), 'Keeps our recipes.');
`

func TestNewProjectScreenFromFormToFirstItem(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, fillIn+`
		check('the plan names the folder', $('#plan').textContent.includes('~/repos/recipe-box'));

		type($('[name=about]'), '');
		create.click();
		check('it asks what the project is', !$('#form').checkValidity() && !$('#plan .doing'));
		type($('[name=about]'), 'Keeps our recipes.');

		type($('[name=name]'), 'socorro');
		create.click();
		await until('a refusal', () => $('#refusal').textContent.includes('already a project called Socorro'));
		$('[name=saveOnline]').click();
		check('the refusal stays while the name does', $('#refusal').textContent);
		$('[name=saveOnline]').click();
		type($('[name=name]'), 'Recipe box');
		check('the refusal goes with the name', !$('#refusal').textContent);

		check('five steps with everything on', steps() === 5);
		$('[name=forgejo]').click();
		check('three without Forgejo', steps() === 3);
		check('no GitHub copy without Forgejo', $('[name=github]').disabled && !$('[name=github]').checked);
		$('[name=forgejo]').click();
		check('the GitHub copy comes back', steps() === 5 && $('[name=github]').checked);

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

		await until('the switches again', () => !$('#create').disabled);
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
		for _, dir := range []string{"Socorro", "a/.specs", "b/.specs", "c/.specs", "d/.specs", "e/.specs", "s/.specs", "t/.specs", "z/.specs"} {
			if err := os.MkdirAll(c.path("repos", dir), 0o755); err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(dir, ".specs") {
				if err := os.WriteFile(c.path("repos", dir, "spec.md"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		return c.page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestNewProjectScreenAfterAFailure(t *testing.T) {
	wrong := browser.Play(t, fillIn+`
		create.click();
		const failed = await until('a failed step', () => $('#plan .failed'));
		check('it says which step and why', failed.textContent.includes('GitHub copy') && failed.textContent.includes('Forgejo answered 500'));
		check('what is done stays ticked off', $$('#plan .done').length === 3);
		check('it offers another try', $('#create').textContent === 'Try again' && !$('#create').disabled);
		check('the name is settled', $('[name=name]').disabled);
		$('[name=github]').click();
		$('#create').click();
		await until('the project', () => $('.made'));
		check('it claims no copy', !$('.made').textContent.includes('GitHub'));
		$('#nav button').click();
		await until('the warning on Home', () => $('#lists').textContent.includes('The code of recipe-box is only on this computer'));`, func() http.Handler {
		c := newComputer(t)
		c.fail["POST /api/v1/repos/me/recipe-box/push_mirrors"] = http.StatusInternalServerError
		return c.page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}
