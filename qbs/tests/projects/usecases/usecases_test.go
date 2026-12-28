package usecases_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	projects "github.com/apourman/qbs/qbs/projects/domain"
	making "github.com/apourman/qbs/qbs/projects/usecases"
)

// host is a Forgejo or GitHub holding at most one repository.
type host struct {
	has             *projects.Repository
	heads           map[string]string
	arrivesAt       int // the look at which the code is there, or 0 for never
	looked, updated int
	allowed         string
	problem         string
	away            error // why it has no account
	address         string
	refuses         error // the code
}

func (h *host) Account() (string, error) {
	if h.away != nil {
		return "", h.away
	}
	return "me", nil
}
func (h *host) Address() string         { return h.address }
func (h *host) Nearby() projects.Server { return projects.Server{Address: "here"} }
func (h *host) Repository(string) (projects.Repository, error) {
	if h.has == nil {
		return projects.Repository{}, fs.ErrNotExist
	}
	return *h.has, nil
}
func (h *host) Create(slug, _ string) (projects.Repository, error) {
	h.has = &projects.Repository{Name: "me/" + slug, Private: true, Empty: true, Address: "at/" + slug}
	return *h.has, nil
}
func (h *host) Push(string, projects.Repository) error {
	h.updated++
	return h.refuses
}
func (h *host) Copy(projects.Repository, string) (projects.Copy, error) {
	return projects.Copy{Key: "key", Problem: h.problem}, nil
}
func (h *host) Update(projects.Repository) error { return nil }
func (h *host) Uncopy(projects.Repository) error { return nil }
func (h *host) Allow(_ projects.Repository, key string) error {
	h.allowed = key
	return nil
}
func (h *host) Head(_ projects.Repository, branch string) (string, error) {
	if h.looked++; branch == "next" && h.arrivesAt > 0 && h.looked >= h.arrivesAt {
		h.heads = map[string]string{"main": "abc", "next": "abc"}
	}
	return h.heads[branch], nil
}

type checkout map[string]string

func (checkout) Head(string) (string, error)             { return "abc", nil }
func (c checkout) Remote(_, name string) (string, error) { return c[name], nil }
func (c checkout) AddRemote(_, name, at string) error    { c[name] = at; return nil }
func (c checkout) DeclineCopy(_ string, no bool) error {
	c["declined"] = map[bool]string{true: "yes"}[no]
	return nil
}

var box = making.HostCodeInput{Project: projects.NewProject{Name: "Box"}, Dir: "/box"}

func TestHostCodeUsesOnlyItsOwnRepository(t *testing.T) {
	theirs := projects.Repository{Name: "me/box", Private: true, Address: "at/box"}
	public := projects.Repository{Name: "me/box", Empty: true, Address: "at/box"}
	for name, c := range map[string]struct {
		has    *projects.Repository
		origin string
		ok     bool
	}{
		"none yet":             {nil, "", true},
		"one with other code":  {&theirs, "", false},
		"one from another run": {&theirs, "at/box", true},
		"one everyone can see": {&public, "at/box", false},
		"connected to another": {&theirs, "at/elsewhere", false},
	} {
		forge, code := &host{has: c.has}, checkout{}
		if c.origin != "" {
			code["origin"] = c.origin
		}
		_, err := making.NewHostCodeUseCase(code, forge).Execute(box)
		if (err == nil) != c.ok || (forge.updated > 0) != c.ok {
			t.Errorf("%s: %v, %d pushes, want ok=%v", name, err, forge.updated, c.ok)
		}
		if c.ok && (code["origin"] != "at/box" || code["declined"] != "yes") {
			t.Errorf("%s: %v", name, code)
		}
	}
}

func TestHostCodeOnGitHubUsesOnlyItsOwnRepository(t *testing.T) {
	private := projects.Repository{Name: "me/box", Private: true, Address: "at/box"}
	public := projects.Repository{Name: "me/box", Empty: true, Address: "at/box"}
	for name, c := range map[string]struct {
		github host
		pushes int
		ok     bool
	}{
		"none yet":             {host{}, 1, true},
		"one with other code":  {host{has: &private, heads: map[string]string{"main": "other"}}, 0, false},
		"one from another run": {host{has: &private, heads: map[string]string{"main": "abc"}}, 1, true},
		"one everyone can see": {host{has: &public}, 0, false},
		"the code is refused":  {host{refuses: errors.New("no")}, 1, false},
	} {
		code := checkout{}
		_, err := making.NewHostCodeOnGitHubUseCase(code, &c.github).Execute(making.HostCodeOnGitHubInput(box))
		if (err == nil) != c.ok || c.github.updated != c.pushes {
			t.Errorf("%s: %v, %d pushes, want ok=%v and %d", name, err, c.github.updated, c.ok, c.pushes)
		}
		if named := code["origin"] == "at/box"; named != c.ok {
			t.Errorf("%s: the project says its code is there: %v", name, named)
		}
	}
}

func TestCopyCodeIsDoneOnlyOnceTheCodeIsThere(t *testing.T) {
	for name, c := range map[string]struct {
		github host
		forge  host
		want   string // in the error, or "" for none
	}{
		"arrives after a while": {host{arrivesAt: 7}, host{}, ""},
		"never arrives":         {host{}, host{}, "not reached GitHub"},
		"Forgejo is refused":    {host{}, host{problem: "host key"}, "host key"},
	} {
		code, pauses := checkout{}, 0
		_, err := making.NewCopyCodeUseCase(code, &c.forge, &c.github, func() { pauses++ }).Execute(making.CopyCodeInput{HostCodeInput: box})
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
		if c.github.allowed != "key" || pauses == 0 {
			t.Errorf("%s: allowed %q after %d pauses", name, c.github.allowed, pauses)
		}
		if named := code["github"] != ""; named != (c.want == "") {
			t.Errorf("%s: the project says it has a copy: %v", name, named)
		}
	}
}

type disk struct {
	found projects.Found
	made  int
}

func (disk) Places() (projects.Places, error) {
	return projects.Places{Folder: "/repos", Notes: "/notes"}, nil
}
func (disk) MakeNotes(path string) error {
	if path == "/locked" {
		return errors.New("qbs cannot write there")
	}
	return nil
}
func (d disk) Find(string) (projects.Found, error) { return d.found, nil }
func (d *disk) MakeHome(projects.Card) (string, error) {
	d.made++
	return "", nil
}
func (disk) MakeCode(string, string, string) (string, error) { return "", errors.New("not asked") }

func TestMakeHomeMakesNothingForARefusedProject(t *testing.T) {
	here := projects.NewProject{Name: "Box", About: "A box.", Code: projects.OnlyHere}
	onGitHub, onServer := here, here
	onGitHub.Code, onServer.Code = projects.OnGitHub, projects.OnServer
	copied := onServer
	copied.Copy = true
	nothing, started := projects.Found{}, projects.Found{Folder: "box", Commits: []string{projects.FirstCommit}}
	free, full := host{}, host{has: &projects.Repository{Name: "me/box", Private: true}}
	for _, c := range []struct {
		p               projects.NewProject
		found           projects.Found
		forgejo, github host
		made            int
	}{
		{here, nothing, full, full, 1}, {here, projects.Found{Folder: "box"}, free, free, 0}, {projects.NewProject{}, nothing, free, free, 0},
		{onGitHub, nothing, full, free, 1}, {onGitHub, nothing, free, full, 0}, {onGitHub, started, free, full, 1},
		{onServer, nothing, free, full, 1}, {onServer, nothing, full, free, 0}, {copied, nothing, free, full, 0},
	} {
		d := &disk{found: c.found}
		home, err := making.NewMakeHomeUseCase(d, &c.forgejo, &c.github).Execute(c.p)
		if err != nil || d.made != c.made || (home.Refusal == "") != (c.made == 1) {
			t.Errorf("%+v: made %d, %+v, %v", c, d.made, home, err)
		}
	}
}
