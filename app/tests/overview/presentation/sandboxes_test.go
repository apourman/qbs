package presentation_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/apourman/qbs/app/overview/presentation"
	notes "github.com/apourman/qbs/core/notes/domain"
	saving "github.com/apourman/qbs/core/notes/usecases"
	overview "github.com/apourman/qbs/core/overview/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	"github.com/apourman/qbs/core/sandboxes/domain"
	sandboxes "github.com/apourman/qbs/core/sandboxes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/browser"
)

type noProjects struct{}

func (noProjects) Execute() (overview.Overview, error) { return overview.Overview{}, nil }

type noneLost struct{}

func (noneLost) Execute(saving.ListLostNotesInput) ([]string, error) { return nil, nil }

type simpleSetup struct{}

func (simpleSetup) Execute() making.Setup {
	return making.Setup{Places: projects.Places{Folder: "/home/sam/repos", Notes: "/home/sam/qbs-notes"}, Code: projects.OnlyHere, Chosen: true, Author: projects.Author{Name: "Sam", Email: "sam@example.com"}}
}

// computer is one with sandboxes that take no space.
type computer struct {
	mu      sync.Mutex
	shown   sandboxes.ShownSandboxes
	refusal string
	// left is what a removal fails with.
	left error
	// goOn lets a setup end.
	goOn chan struct{}
}

type (
	show    struct{ *computer }
	setUp   struct{ *computer }
	remove  struct{ *computer }
	resizes struct{ *computer }
)

func (c show) Execute(context.Context) (sandboxes.ShownSandboxes, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.shown, nil
}

func (c setUp) Execute(_ context.Context, input sandboxes.SetUpSandboxesInput) (string, error) {
	input.Report("Step 2 of 3: preparing the starting image")
	<-c.goOn
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.refusal == "" {
		c.shown.Ready, c.shown.Disk = domain.Current, 1843<<20
	}
	return c.refusal, nil
}

func (c remove) Execute(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.shown = sandboxes.ShownSandboxes{Size: c.shown.Size}
	return c.left
}

func (c resizes) Execute(size shared.SandboxSize) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if size.Memory > 14 {
		return "This computer has 16 GB of memory.", nil
	}
	c.shown.Size = size
	return "", nil
}

// nothingSaved says that the notes are saved nowhere.
type nothingSaved struct{}

func (nothingSaved) Execute() (saving.ShownSaving, error) {
	return saving.ShownSaving{Places: []saving.ShownPlace{{Place: notes.InForgejo}, {Place: notes.OnGitHub}}}, nil
}

func (c *computer) page() http.Handler {
	c.goOn = make(chan struct{}, 10)
	page := presentation.Handler(presentation.Page{
		Lanes: noLanes{}.Handler(), Changing: &sync.Mutex{}, ShowOverview: noProjects{}, ListLostNotes: noneLost{}, ShowSetup: simpleSetup{},
		Saving:    presentation.NoteSaving{ShowSaving: nothingSaved{}},
		Sandboxes: presentation.SandboxSetup{ShowSandboxes: show{c}, SetUpSandboxes: setUp{c}, RemoveSandboxes: remove{c}, ChangeSandboxSize: resizes{c}},
		Forgejo:   presentation.ForgejoSetup{ShowForgejo: showForgejo{&host{}}, StartForgejo: presentation.NewStarter(startForgejo{&host{}})},
	})
	mux := http.NewServeMux()
	mux.Handle("/", page)
	mux.HandleFunc("GET /go-on", func(http.ResponseWriter, *http.Request) { c.goOn <- struct{}{} })
	return mux
}

// open shows Setup, and has what tells whether the part about sandboxes says something.
const open = `
	(await until('the way to Setup', () => $('[data-to=setup]'))).click();
	const says = text => until(text, () => $('#setup').textContent.includes(text));
`

func TestSetupMakesSandboxesReadyAndRemovesThem(t *testing.T) {
	c := &computer{shown: sandboxes.ShownSandboxes{Size: shared.UsualSandboxSize}}
	if wrong := browser.Play(t, open+`
		await says('downloads about 0.9 GB');
		$('#set-up-sandboxes').click();
		// The clock of this browser stands still until the setup answers, so nothing looks by itself.
		for (let doing = ''; !doing.startsWith('Step 2');) ({ doing } = await (await fetch('/api/sandboxes')).json());
		f.contentWindow.onfocus();
		await says('Step 2 of 3: preparing the starting image');
		check('it can be started twice', !$('#set-up-sandboxes'));
		await fetch('/go-on');
		await says('Everything takes 1.8 GB on this computer');
		await says('4 GB of memory, up to 8 GB while it runs, and at most 32 GB of disk');
		await until('the focus', () => f.contentDocument.activeElement.id === 'change-remove-sandboxes');

		$('#change-sandbox-size').click();
		type(await until('the fields', () => $('#edit-memory')), '40'); type($('#edit-mostMemory'), '40');
		$('#edit .btn.primary').click();
		await says('This computer has 16 GB of memory.');
		type($('#edit-memory'), '2'); type($('#edit-mostMemory'), '6'); type($('#edit-disk'), '16');
		$('#edit .btn.primary').click();
		await says('2 GB of memory, up to 6 GB while it runs, and at most 16 GB of disk');

		$('#change-remove-sandboxes').click();
		await says('Remove sandboxes?');
		$('#edit .btn.primary').click();
		await says('downloads about 0.9 GB');
	`, c.page); wrong != "" {
		t.Error(wrong)
	}
}

func TestSetupSaysWhatSandboxesNeed(t *testing.T) {
	c := &computer{shown: sandboxes.ShownSandboxes{Size: shared.UsualSandboxSize, Help: domain.NoHypervisor.Help()}}
	if wrong := browser.Play(t, open+`
		await says('Windows Hypervisor Platform is switched off');
		check('no steps', $$('.lacks li').length === 4);
		check('it can be set up all the same', !$('#set-up-sandboxes'));
	`, c.page); wrong != "" {
		t.Error("on Windows: ", wrong)
	}
	c = &computer{refusal: "the first sandbox did not work: <b>it broke</b>", shown: sandboxes.ShownSandboxes{Size: shared.UsualSandboxSize}}
	if wrong := browser.Play(t, open+`
		(await until('the button', () => $('#set-up-sandboxes'))).click();
		await fetch('/go-on');
		await says('The first sandbox did not work: <b>it broke</b>');
		check('it cannot be tried again', $('#set-up-sandboxes').textContent === 'Try again');
	`, c.page); wrong != "" {
		t.Error("a setup that fails: ", wrong)
	}
}

func TestSetupSaysWhichSandboxCouldNotBeEnded(t *testing.T) {
	c := &computer{shown: sandboxes.ShownSandboxes{Ready: domain.Current, Size: shared.UsualSandboxSize}, left: domain.Unended{"stuck"}}
	if wrong := browser.Play(t, open+`
		(await until('the button', () => $('#change-remove-sandboxes'))).click();
		$('#edit .btn.primary').click();
		await says('qbs could not end stuck.');
		check('they cannot be made ready again', $('#set-up-sandboxes').textContent === 'Make ready');
	`, c.page); wrong != "" {
		t.Error(wrong)
	}
}
