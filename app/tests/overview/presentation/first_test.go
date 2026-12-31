package presentation_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apourman/qbs/app/overview/presentation"
	forgejo "github.com/apourman/qbs/core/forgejo/usecases"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	"github.com/apourman/qbs/core/sandboxes/domain"
	sandboxes "github.com/apourman/qbs/core/sandboxes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
	"github.com/apourman/qbs/tools/testkit/browser"
)

// newcomer is somebody who has never seen qbs, with a computer that has nothing yet.
type newcomer struct {
	mu       sync.Mutex
	setup    making.Setup
	lack     domain.Lack
	ready    domain.Ready
	signedIn time.Time
	// fails is what getting sandboxes fails with, and doing what it says it does.
	fails, doing string
	// did is what qbs was told to do, in order.
	did []string
	// goOn lets what runs end.
	goOn chan struct{}
}

func aNewcomer() *newcomer {
	setup := simpleSetup{}.Execute()
	setup.Code, setup.Chosen, setup.Author, setup.Bundled.Possible = projects.WithQbs, false, projects.Author{}, true
	setup.Git, setup.GitProblem = shared.GitState{Missing: true, Download: 53 << 20}, "the program git is not installed on this computer"
	return &newcomer{setup: setup, doing: "Step 2 of 3: preparing the starting image, 40%", goOn: make(chan struct{}, 10)}
}

func (n *newcomer) change(did string, how func()) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.did = append(n.did, did)
	how()
}

type (
	setupFor     struct{ *newcomer }
	getGit       struct{ *newcomer }
	sandboxesFor struct{ *newcomer }
	getSandboxes struct{ *newcomer }
	forgejoFor   struct{ *newcomer }
	getForgejo   struct{ *newcomer }
	keepStart    struct{ *newcomer }
	codeHome     struct{ *newcomer }
	nameAuthor   struct{ *newcomer }
	signIn       struct{ *newcomer }
	showSignIn   struct{ *newcomer }
	create       struct{ *newcomer }
)

func (n setupFor) Execute() making.Setup {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.setup
}

func (n getGit) Execute(context.Context) string {
	n.change("Git", func() { n.setup.Git, n.setup.GitProblem = shared.GitState{Brought: "2.56.1"}, "" })
	return ""
}

func (n sandboxesFor) Execute(context.Context) (sandboxes.ShownSandboxes, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return sandboxes.ShownSandboxes{Help: n.lack.Help(), Ready: n.ready, Size: shared.UsualSandboxSize}, nil
}

func (n getSandboxes) Execute(_ context.Context, in sandboxes.SetUpSandboxesInput) (string, error) {
	in.Report(n.doing)
	<-n.goOn
	n.change("sandboxes", func() {
		if n.fails == "" {
			n.ready = domain.Current
		}
	})
	return n.fails, nil
}

func (n forgejoFor) Execute(context.Context) (forgejo.ShownForgejo, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return forgejo.ShownForgejo{Address: n.setup.Forgejo.Address, Connected: n.setup.Bundled.Connected, Running: n.setup.Bundled.Connected}, nil
}

func (n getForgejo) Execute(ctx context.Context, in workflows.StartForgejoInput) (string, error) {
	if refusal, err := (getSandboxes{n.newcomer}).Execute(ctx, sandboxes.SetUpSandboxesInput{Report: in.Report}); refusal != "" || err != nil {
		return refusal, err
	}
	n.change("Forgejo", func() {
		n.setup.Forgejo, n.setup.Bundled.Connected = making.Ready{Account: "me", Address: itsAddress}, true
	})
	return "", nil
}

func (n keepStart) Execute(start projects.FirstStart) (string, error) {
	n.change(string(start), func() { n.setup.FirstStart = start })
	return "", nil
}

func (n codeHome) Execute(home projects.CodeHome) (string, error) {
	n.change("code "+string(home), func() { n.setup.Code, n.setup.Chosen = home, true })
	return "", nil
}

func (n nameAuthor) Execute(author projects.Author) (string, error) {
	n.change("author", func() { n.setup.Author = author })
	return "", nil
}

func (n signIn) Execute(ctx context.Context, in workers.SignInToAgentInput) (bool, error) {
	in.ShowLink("https://claude.example/authorize")
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-n.goOn:
	}
	n.change("signed in", func() { n.signedIn = time.Now() })
	return true, nil
}

func (n showSignIn) Execute() (workers.ShownSignIn, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return workers.ShownSignIn{Agent: "Claude", At: n.signedIn}, nil
}

func (n create) Execute(_ context.Context, in workflows.CreateProjectInput) workflows.CreatedProject {
	n.change("project in "+string(in.Project.Code), func() {})
	return workflows.CreatedProject{Refusal: "There is already a project called " + in.Project.Name + ". Choose another name."}
}

func (n *newcomer) page() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", presentation.Handler(presentation.Page{
		Lanes: noLanes{}.Handler(), Changing: &sync.Mutex{}, ShowOverview: noProjects{}, ListLostNotes: noneLost{}, ShowSetup: setupFor{n},
		GetGit: getGit{n}, ChooseCodeHome: codeHome{n}, NameAuthor: nameAuthor{n}, CreateProject: create{n}, KeepFirstStart: keepStart{n},
		SigningIn: []*presentation.SigningIn{presentation.NewSigningIn("Claude", signIn{n}, showSignIn{n}, time.Hour)},
		Saving:    presentation.NoteSaving{ShowSaving: nothingSaved{}},
		Sandboxes: presentation.SandboxSetup{ShowSandboxes: sandboxesFor{n}, SetUpSandboxes: getSandboxes{n}},
		Forgejo:   presentation.ForgejoSetup{ShowForgejo: forgejoFor{n}, StartForgejo: presentation.NewStarter(getForgejo{n})},
	}))
	mux.HandleFunc("GET /go-on", func(http.ResponseWriter, *http.Request) { n.goOn <- struct{}{} })
	return mux
}

const onFirst = `const says = text => until(text, () => $('#first-page').textContent.includes(text)), press = id => $('#' + id).click();
	await until('the first start by itself', () => $('#get-ready'));
	// The clock of this browser stands still while an answer is due, so nothing looks by itself.
	const look = async start => { for (let doing = ''; !doing.startsWith(start);) ({ doing } = await (await fetch('/api/sandboxes')).json()); f.contentWindow.onfocus(); };
`

func TestTheFirstStartGetsEverythingAtOnePress(t *testing.T) {
	n := aNewcomer()
	if wrong := browser.Play(t, onFirst+`
		check('it says what it gets', ['Git', '56 MB', '900 MB', '80 MB'].every(text => $('#first-steps').textContent.includes(text)));
		await says('When you press the button, qbs downloads 1 GB and takes about 2 GB of your disk.');
		check('nobody is led round it', $('.side').offsetWidth === 0 && $('#skip-first'));
		press('get-ready');
		await look('Step 2');
		await says('Getting ready');
		await until('how far it is', () => $('progress').value === 38);
		await says('You can close this page');
		check('a sign-in without a sandbox', $('#sign-in').disabled && $('#first-sign-in').textContent.includes('once the sandboxes are ready'));
		type($('#first-project [name=name]'), 'Recipe box');
		type($('#first-project [name=about]'), 'Keeps our recipes.');
		check('a project before Forgejo', $('#make-first').disabled);
		await says('This waits for Forgejo. You can fill it in already.');
		await fetch('/go-on');
		await until('all of it', () => !$('progress') && !$('#sign-in').disabled && !$('#make-first').disabled);
		check('what was typed stays', $('#first-project [name=name]').value === 'Recipe box');
		press('sign-in');
		await until('the link', () => $('#open-sign-in').href === 'https://claude.example/authorize');
		await fetch('/go-on');
		await says('You are signed in');
		type($('#first-project [name=author-name]'), 'Sam');
		type($('#first-project [name=author-email]'), 'sam@example.com');
		press('make-first');
		await says('There is already a project called Recipe box. Choose another name.');
		check('the focus is on the name', f.contentDocument.activeElement.name === 'name');
		check('it asks again who the user is', $('#first-author').hidden && $('#first-project').checkValidity());
		press('skip-first');
		await until('the workshop', () => $('#new-first'));`, n.page); wrong != "" {
		t.Error(wrong)
	}
	if did := strings.Join(n.did, ", "); did != "begun, code qbs, Git, sandboxes, Forgejo, signed in, author, project in qbs, over" {
		t.Error("it did", did)
	}
}

func TestTheFirstStartGoesOnWhereItBrokeOff(t *testing.T) {
	n := aNewcomer()
	n.setup.FirstStart, n.setup.Chosen, n.setup.Code = projects.Begun, true, projects.OnlyHere
	n.setup.Git, n.setup.GitProblem, n.fails = shared.GitState{}, "", "the download did not work: GitHub did not answer"
	if wrong := browser.Play(t, onFirst+`
		await says('Still to come: Sandboxes, 900 MB to download.');
		check('it goes on by itself', !$('progress') && $('#get-ready').textContent === 'Carry on');
		check('code that stays here waits for no sandbox', !$('#make-first').disabled);
		press('get-ready');
		await look('Step 2');
		await fetch('/go-on');
		await says('The download did not work: GitHub did not answer.');
		await says('Claude’s chats and workers, and the Forgejo that comes with qbs');
		check('it can be tried again', $('#get-ready').textContent === 'Try again');
		press('change-place');
		$('#code-qbs').click();
		await says('This waits for Forgejo.');`, n.page); wrong != "" {
		t.Error(wrong)
	}
	if did := strings.Join(n.did, ", "); did != "sandboxes, code qbs" {
		t.Error("it did", did)
	}
}

func TestTheFirstStartWithoutSandboxes(t *testing.T) {
	n := aNewcomer()
	n.lack, n.setup.Code, n.setup.Bundled.Possible, n.setup.Git.Missing = domain.NoHypervisor, projects.OnGitHub, false, false
	n.setup.GitProblem, n.setup.GitHub = "", making.Ready{Account: "sam"}
	if wrong := browser.Play(t, onFirst+`
		await says('This computer cannot run sandboxes yet');
		await says('Tick “Windows Hypervisor Platform” and press OK.');
		await says('Making projects, with their backlog and notes');
		check('it can be asked again', $('#check'));
		press('get-ready');
		await says('Claude works in sandboxes, and this computer cannot run one yet.');
		check('a project needs none', !$('#make-first').disabled);`, n.page); wrong != "" {
		t.Error(wrong)
	}
	if did := strings.Join(n.did, ", "); did != "begun, code github" {
		t.Error("it did", did)
	}
}

func TestAFirstStartThatNobodyNeeds(t *testing.T) {
	n := aNewcomer()
	n.setup.FirstStart = projects.Over
	if wrong := browser.Play(t, `
		await until('the workshop', () => $('#new-first'));
		await wait(500);
		check('it opens by itself', !$('#first-page'));`, n.page); wrong != "" {
		t.Error(wrong)
	}
}
