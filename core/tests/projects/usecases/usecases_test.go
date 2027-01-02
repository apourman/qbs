package usecases_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// host is a Forgejo or GitHub holding at most one repository.
type host struct {
	has             *projects.Repository
	heads           map[string]string
	arrivesAt       int // the look at which the code is there, or 0 for never
	looked, updated int
	allowed         string
	away            error // why it has no account
	address         string
	refuses         error // the code
	// copies are its sendings to GitHub, stopped and sent what was done to them and to it,
	// knows the commits it has, and public says that GitHub shows the repository to all.
	copies        []projects.Copy
	stopped, sent []string
	knows         map[string]bool
	public        bool
	silent        bool // it cannot be asked about its copies
	tags          map[string]string
	// copiedTo is where Copy was last told to keep one.
	copiedTo string
	// left are the large files that it lacks, and most how many percent of them it got when it was told
	// to end.
	left projects.LargeLeft
	most int64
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
func (h *host) Copy(_ projects.Repository, address string) (projects.Copy, error) {
	h.copiedTo = address
	return projects.Copy{Key: "key"}, nil
}
func (h *host) Update(projects.Repository) error { return nil }
func (h *host) Uncopy(projects.Repository) error { return nil }
func (h *host) Allow(_ projects.Repository, key string) error {
	h.allowed = key
	return nil
}
func (h *host) Head(_ projects.Repository, branch string) (string, error) {
	return h.heads[branch], nil
}

// full is what a repository holds once a new project's code is there.
func full() map[string]string { return map[string]string{"main": "abc", "next": "abc"} }

func (h *host) Branches(projects.Repository) (map[string]string, error) {
	if h.looked++; h.arrivesAt > 0 && h.looked >= h.arrivesAt {
		h.heads = full()
	}
	return h.heads, nil
}

func (h *host) Tags(projects.Repository) (map[string]string, error) { return h.tags, nil }

// Named takes what starts with at/ for its own.
func (h *host) Named(address string) (projects.Repository, bool) {
	name, ours := strings.CutPrefix(address, "at/")
	return projects.Repository{Name: "me/" + name, Private: true, Address: address}, ours
}
func (h *host) Has(_ projects.Repository, commit string) (bool, error) { return h.knows[commit], nil }
func (h *host) Send(_ string, _ projects.Repository, branches []string, tags projects.Tags, going func(projects.Sending) bool) (projects.LargeLeft, error) {
	for h.most = 0; h.left.All > 0 && h.most < 100; h.most++ {
		for range 2 {
			if !going(projects.Sending{Files: h.left.All, Sent: h.most, Size: 100}) {
				return h.left, errors.New("cut off")
			}
		}
	}
	if tags != projects.NoTags {
		branches = append(slices.Clone(branches), "+"+string(tags))
	}
	h.sent = append(h.sent, strings.Join(branches, " "))
	return h.left, h.refuses
}
func (h *host) Left(string, projects.Repository) (projects.LargeLeft, error) { return h.left, nil }
func (h *host) Copies(projects.Repository) ([]projects.Copy, error) {
	if h.silent {
		return nil, errors.New("Forgejo does not answer")
	}
	return h.copies, nil
}
func (h *host) StopCopy(_ projects.Repository, one projects.Copy) error {
	h.stopped = append(h.stopped, one.To)
	return nil
}
func (h *host) Look(name string) (projects.Repository, error) {
	if h.has == nil {
		return projects.Repository{}, fs.ErrNotExist
	}
	return projects.Repository{Name: name, Private: !h.public, Address: "at/copy"}, nil
}

type checkout map[string]string

func (checkout) Head(string) (string, error)             { return "abc", nil }
func (c checkout) Remote(_, name string) (string, error) { return c[name], nil }
func (c checkout) AddRemote(_, name, at string) error    { c[name] = at; return nil }
func (c checkout) MoveRemote(_, name, at string) error {
	c["from"], c[name] = c[name], at
	return nil
}
func (c checkout) CameFrom(string) string { return c["from"] }
func (c checkout) DeclineCopy(_ string, no bool) error {
	c["declined"] = map[bool]string{true: "yes"}[no]
	return nil
}
func (c checkout) RemoveRemote(_, name string) error { delete(c, name); return nil }

// Branches, Unsent and Holds say what the map holds: "branches", "unsent next" with a count,
// "marked next", and "holds" with the commits of this project.
func (c checkout) Branches(string) ([]string, string, error) {
	if c["broken"] != "" {
		return nil, "", errors.New(c["broken"])
	}
	return strings.Fields(c["branches"]), c["default"], nil
}

// TakeBranches takes those of "only there".
func (c checkout) TakeBranches(string) error {
	c["branches"] += " " + c["only there"]
	return nil
}
func (c checkout) Unsent(_, branch, mark string) (projects.Unsent, error) {
	count, _ := strconv.Atoi(c["unsent "+branch])
	return projects.Unsent{Count: count, Marked: mark != "" && c["marked "+branch] != ""}, nil
}
func (c checkout) Holds(_, _, commit string) (bool, error) {
	return slices.Contains(strings.Fields(c["holds"]), commit), nil
}

var box = making.HostCodeInput{Project: projects.NewProject{Name: "Box"}, Dir: "/box"}

func TestBothHostsUseOnlyTheProjectsOwnRepository(t *testing.T) {
	private := projects.Repository{Name: "me/box", Private: true, Address: "at/box"}
	public := projects.Repository{Name: "me/box", Empty: true, Address: "at/box"}
	for name, c := range map[string]struct {
		host   host
		pushes int
		ok     bool
	}{
		"none yet":             {host{}, 1, true},
		"one with other code":  {host{has: &private, heads: map[string]string{"main": "other"}}, 0, false},
		"one from another run": {host{has: &private, heads: map[string]string{"main": "abc"}}, 1, true},
		"one everyone can see": {host{has: &public}, 0, false},
		"the code is refused":  {host{refuses: errors.New("no")}, 1, false},
	} {
		for on, execute := range map[string]func(checkout, *host) error{
			"Forgejo": func(code checkout, at *host) error {
				_, err := making.NewHostCodeUseCase(code, at, bundled{}).Execute(box)
				return err
			},
			"GitHub": func(code checkout, at *host) error {
				_, err := making.NewHostCodeOnGitHubUseCase(code, at).Execute(making.HostCodeOnGitHubInput(box))
				return err
			},
		} {
			code, at := checkout{}, c.host
			err := execute(code, &at)
			if (err == nil) != c.ok || at.updated != c.pushes {
				t.Errorf("%s, %s: %v, %d pushes, want ok=%v and %d", on, name, err, at.updated, c.ok, c.pushes)
			}
			// The page and a later try take origin for where the code is.
			if named := code["origin"] == "at/box"; named != c.ok {
				t.Errorf("%s, %s: the project says its code is there: %v", on, name, named)
			}
			if on == "Forgejo" && c.ok && code["declined"] != "yes" {
				t.Errorf("%s: ship-staged would offer a copy: %v", name, code)
			}
		}
	}
}

func TestHostCodeSaysWhetherTheCodeIsInTheForgejoThatComesWithQbs(t *testing.T) {
	const own = "http://127.0.0.1:20000"
	for name, c := range map[string]struct {
		connected, bundled string
		withQbs            bool
	}{
		"the one with qbs":             {own, own, true},
		"the user's own":               {"https://forge", "", false},
		"the user's own, beside qbs's": {"https://forge", own, false},
	} {
		repository, err := making.NewHostCodeUseCase(checkout{}, &host{address: c.connected}, bundled{c.bundled, true}).Execute(box)
		if err != nil || repository.WithQbs != c.withQbs {
			t.Errorf("%s: %v, with qbs %v, want %v", name, err, repository.WithQbs, c.withQbs)
		}
	}
}

func TestCopyCodeIsDoneOnlyOnceTheCodeIsThere(t *testing.T) {
	for name, c := range map[string]struct {
		github host
		forge  host
		want   string // in the error, or "" for none
	}{
		"arrives after a while": {host{arrivesAt: 3}, host{heads: full()}, ""},
		"never arrives":         {host{}, host{heads: full()}, "not reached GitHub"},
		"Forgejo is refused":    {host{}, host{heads: full(), copies: []projects.Copy{{To: "me/box", Key: "key", Problem: "host key"}}}, "host key"},
	} {
		code, pauses := checkout{}, 0
		_, err := making.NewCopyCodeUseCase(code, &c.forge, &c.github, func() { pauses++ }).Execute(making.CopyCodeInput{HostCodeInput: box, Repository: projects.Repository{Name: "me/box"}})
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
	return projects.Places{Folder: machine.Rooted("/repos"), Notes: machine.Rooted("/notes")}, nil
}
func (disk) MakeNotes(path string) error {
	if filepath.ToSlash(path) == filepath.VolumeName(path)+"/locked" {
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
