package presentation_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/apourman/qbs/app/overview/presentation"
	forgejofacts "github.com/apourman/qbs/core/forgejo/domain"
	forgejo "github.com/apourman/qbs/core/forgejo/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	"github.com/apourman/qbs/core/sandboxes/domain"
	sandboxes "github.com/apourman/qbs/core/sandboxes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
	"github.com/apourman/qbs/tools/testkit/browser"
)

const itsAddress = "http://127.0.0.1:20431"

// host is a computer on which a Forgejo that comes with qbs can be started.
type host struct {
	mu       sync.Mutex
	shown    forgejo.ShownForgejo
	password string
	// refusal is why a start fails, and goOn lets one end.
	refusal string
	goOn    chan struct{}
}

type (
	showForgejo    struct{ *host }
	startForgejo   struct{ *host }
	readPassword   struct{ *host }
	changePassword struct{ *host }
	setupOf        struct{ *host }
	stopUsing      struct{ *host }
	chooseHome     struct{}
)

func (h showForgejo) Execute(context.Context) (forgejo.ShownForgejo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.shown, nil
}

func (h startForgejo) Execute(_ context.Context, in workflows.StartForgejoInput) (string, error) {
	in.Report("Starting Forgejo. The first time, this takes about a minute")
	<-h.goOn
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.refusal == "" {
		h.shown = forgejo.ShownForgejo{Address: itsAddress, User: "me", Connected: true, Running: true, Use: forgejofacts.Use{MemoryMB: 233, MostMemoryMB: 1024, Disk: 61 << 20}}
	}
	return h.refusal, nil
}

func (h readPassword) Execute(context.Context) (forgejo.ReadForgejoPasswordOutput, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return forgejo.ReadForgejoPasswordOutput{User: "me", Password: h.password}, nil
}

func (h changePassword) Execute(_ context.Context, password string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if refusal := forgejofacts.PasswordRefusal(password); refusal != "" {
		return refusal, nil
	}
	h.password = password
	return "", nil
}

func (h setupOf) Execute() making.Setup {
	h.mu.Lock()
	defer h.mu.Unlock()
	setup := simpleSetup{}.Execute()
	setup.Code = projects.WithQbs
	if h.shown.Connected {
		setup.Forgejo = making.Ready{Account: "me", Address: itsAddress}
	}
	return setup
}

func (h stopUsing) Execute() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.shown.Connected, h.shown.Running = false, false
	return nil
}

func (chooseHome) Execute(projects.CodeHome) (string, error) { return "", nil }

func (h *host) page() http.Handler {
	h.goOn = make(chan struct{}, 10)
	c := &computer{shown: sandboxes.ShownSandboxes{Ready: domain.Current, Disk: 1843 << 20, Size: shared.UsualSandboxSize}}
	mux := http.NewServeMux()
	mux.Handle("/", presentation.Handler(presentation.Page{
		Lanes: noLanes{}.Handler(), Changing: &sync.Mutex{}, ShowOverview: noProjects{}, ListLostNotes: noneLost{}, ShowSetup: setupOf{h}, DisconnectForgejo: stopUsing{h}, ChooseCodeHome: chooseHome{},
		Saving:    presentation.NoteSaving{ShowSaving: nothingSaved{}},
		Sandboxes: presentation.SandboxSetup{ShowSandboxes: show{c}},
		Forgejo:   presentation.ForgejoSetup{ShowForgejo: showForgejo{h}, StartForgejo: presentation.NewStarter(startForgejo{h}), ReadForgejoPassword: readPassword{h}, ChangeForgejoPassword: changePassword{h}},
	}))
	mux.HandleFunc("GET /go-on", func(http.ResponseWriter, *http.Request) { h.goOn <- struct{}{} })
	return mux
}

func TestSetupStartsTheForgejoThatComesWithQbs(t *testing.T) {
	h := &host{password: "first one 1"}
	if wrong := browser.Play(t, open+`
		await says('A code server for you alone');
		check('its choice is not picked', $('#code-qbs').checked);
		$('#start-forgejo').click();
		// The clock of this browser stands still until the start answers, so nothing looks by itself.
		for (let doing = ''; !doing.startsWith('Starting Forgejo');) ({ doing } = await (await fetch('/api/forgejo')).json());
		f.contentWindow.onfocus();
		await says('Starting Forgejo. The first time, this takes about a minute');
		check('it can be started twice', !$('#start-forgejo'));
		await until('sandboxes that cannot be removed under it', () => !$('#change-remove-sandboxes'));
		await fetch('/go-on');
		await says('Running at http://127.0.0.1:20431, for this computer only.');
		await says('It uses 233 MB of memory, and can take 1.0 GB. What is saved in it takes 61.0 MB on this computer.');
		check('it cannot be opened', $('#open-forgejo').href === 'http://127.0.0.1:20431/');
		await says('Private, under me');
		check('the password is on the page', !$('#setup').innerHTML.includes('first one 1'));

		$('#change-forgejo-password').click();
		await until('the password', () => $('#forgejo-password').textContent === 'first one 1');
		check('the name', $('#forgejo-user').textContent === 'me');
		type($('#edit-password'), 'another <one>');
		$('#edit .btn.primary').click();
		await until('the end of the change', () => !$('#edit'));
		$('#change-forgejo-password').click();
		await until('the new password', () => $('#forgejo-password').textContent === 'another <one>');
		$('#cancel').click();

		$('#change-disconnect-forgejo').click();
		await says('Turn off Forgejo?');
		$('#edit .btn.primary').click();
		await says('Turned off. Everything that was saved in it is still there.');
		check('it cannot be turned on', $('#start-forgejo').textContent === 'Turn on');
	`, h.page); wrong != "" {
		t.Error(wrong)
	}
}

func TestSetupSaysWhyThereIsNoForgejo(t *testing.T) {
	h := &host{refusal: "another program uses port 20431"}
	if wrong := browser.Play(t, open+`
		(await until('the button', () => $('#start-forgejo'))).click();
		await fetch('/go-on');
		await says('Another program uses port 20431');
		check('it cannot be tried again', $('#start-forgejo').textContent === 'Try again');
	`, h.page); wrong != "" {
		t.Error("a start that fails: ", wrong)
	}
	h = &host{shown: forgejo.ShownForgejo{Address: itsAddress, User: "me", Connected: true, Running: true, Use: forgejofacts.Use{MemoryMB: 233, MostMemoryMB: 1024, Disk: 61 << 20},
		Release: forgejofacts.Release{Version: "15.0.15", Held: &forgejofacts.Held{Version: "15.0.16", Why: "Forgejo does not answer. It last said:\na line of its log"}}}}
	if wrong := browser.Play(t, open+`
		await says('The update to version 15.0.16 did not work, so it goes on with 15.0.15, with everything that was saved. qbs tries again when it starts, from tomorrow on. Forgejo does not answer.');
		await says('Version 15.0.15. It uses 233 MB of memory');
		check('its log is on the page', !$('#setup').innerHTML.includes('a line of its log'));
	`, h.page); wrong != "" {
		t.Error("after an update that failed: ", wrong)
	}
	h = &host{shown: forgejo.ShownForgejo{Address: itsAddress, User: "me", Connected: true, Release: forgejofacts.Release{Version: "15.0.15", Updating: "15.0.16"}}}
	if wrong := browser.Play(t, open+`
		await says('Updating it to version 15.0.16. What is saved in it is copied first');
		check('it can be started meanwhile', !$('#start-forgejo'));
	`, h.page); wrong != "" {
		t.Error("while it is updated: ", wrong)
	}
	h = &host{shown: forgejo.ShownForgejo{Own: "https://git.example.com"}}
	if wrong := browser.Play(t, open+`
		await says('You have connected a Forgejo of your own, at https://git.example.com, so qbs starts no second one.');
		check('a second one can be started', !$('#start-forgejo'));
	`, h.page); wrong != "" {
		t.Error("beside a user's own: ", wrong)
	}
}
