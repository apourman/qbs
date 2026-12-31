package usecases_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
)

// reports remembers why the last try to save failed, and under "doing" and the folder what is done.
type reports map[string]string

func (r reports) Report(dir, why string)     { r[dir] = why }
func (r reports) Why(dir string) string      { return r[dir] }
func (r reports) SetDoing(dir, doing string) { r["doing"+dir] = doing }
func (r reports) Doing(dir string) string    { return r["doing"+dir] }

type folders []string

func (f folders) Folders() ([]string, error) { return f, nil }

func TestSaveProjectSavesEverythingOnceAndWhatIsNewLater(t *testing.T) {
	mine := projects.Repository{Name: "me/box", Private: true, Address: "at/box"}
	public := projects.Repository{Name: "me/box", Empty: true, Address: "at/box"}
	for name, c := range map[string]struct {
		code    checkout
		host    host
		sent    []string
		refused bool
		problem string
	}{
		"only on this computer":       {checkout{"branches": "main topic"}, host{}, []string{"main topic +all"}, false, ""},
		"nothing committed":           {checkout{}, host{}, nil, true, ""},
		"one of another project":      {checkout{"branches": "main"}, host{has: &mine, heads: map[string]string{"main": "theirs"}}, nil, true, ""},
		"one with other branches":     {checkout{"branches": "main"}, host{has: &mine, heads: map[string]string{"old": "abc"}}, nil, true, ""},
		"one from an earlier try":     {checkout{"branches": "main", "holds": "abc"}, host{has: &mine, heads: map[string]string{"main": "abc"}}, []string{"main +all"}, false, ""},
		"one everyone can see":        {checkout{"branches": "main"}, host{has: &public}, nil, true, ""},
		"saved, with work since":      {checkout{"origin": "at/box", "branches": "main next topic", "unsent next": "2", "unsent topic": "1"}, host{}, []string{"next +reached"}, false, ""},
		"saved, with all of it":       {checkout{"origin": "at/box", "branches": "main"}, host{}, []string{"+reached"}, false, ""},
		"its code goes elsewhere":     {checkout{"origin": "git@github.com:me/box.git", "branches": "main"}, host{}, nil, true, ""},
		"the server has other things": {checkout{"branches": "main"}, host{refuses: errors.New("! [rejected] main -> main (fetch first)")}, []string{"main +all"}, false, "git pull"},
	} {
		at, said := c.host, reports{}
		saved, err := making.NewSaveProjectUseCase(c.code, &at, said).Execute(making.SaveProjectInput{Dir: "/box"})
		if !reflect.DeepEqual(at.sent, c.sent) || (saved.Refusal != "") != c.refused || (err != nil) != (c.problem != "") {
			t.Errorf("%s: sent %q, %+v, %v", name, at.sent, saved, err)
		}
		if why := said["/box"]; (why != "") != (c.problem != "") || c.problem != "" && !strings.Contains(why, c.problem) {
			t.Errorf("%s: the page says %q", name, why)
		}
		// Only once the code is there does the project say so.
		if has := c.code["origin"] != ""; name == "only on this computer" && !has || (c.refused && name != "its code goes elsewhere" || c.problem != "") && has {
			t.Errorf("%s: origin is %q", name, c.code["origin"])
		}
	}
}

// A project that came back from its copy on GitHub gets its home in Forgejo with all branches and
// tags. When that does not work, it still knows where it came from.
func TestSaveProjectMovesOneThatCameBackFromItsCopy(t *testing.T) {
	const copied = "https://github.com/me/box.git"
	for name, c := range map[string]struct {
		refuses error
		origin  string
	}{"it works": {nil, "at/box"}, "Forgejo is off": {errors.New("Forgejo does not answer"), copied}} {
		code, at := checkout{"origin": copied, "branches": "main", "only there": "next"}, &host{refuses: c.refuses}
		_, err := making.NewSaveProjectUseCase(code, at, reports{}).Execute(making.SaveProjectInput{Dir: "/box", Moves: true})
		if (err != nil) != (c.refuses != nil) || code["origin"] != c.origin || !slices.Equal(at.sent, []string{"main next +all"}) {
			t.Errorf("%s: origin is %q, sent %q, %v", name, code["origin"], at.sent, err)
		}
	}
}

// What a worker brought in goes by itself. What the user committed by hand is theirs to send.
func TestSendBroughtWorkSendsOnlyBranchesWithIt(t *testing.T) {
	for name, c := range map[string]struct {
		code checkout
		host host
		sent []string
		says string
	}{
		"nothing new":            {checkout{"origin": "at/box", "branches": "main next"}, host{}, nil, ""},
		"the user's own commits": {checkout{"origin": "at/box", "branches": "main next", "unsent next": "1"}, host{}, nil, "before"},
		"brought work":           {checkout{"origin": "at/box", "branches": "main next", "unsent next": "3", "marked next": "yes", "unsent main": "1"}, host{}, []string{"next"}, ""},
		"brought work on both":   {checkout{"origin": "at/box", "branches": "main next", "unsent next": "1", "marked next": "yes", "unsent main": "1", "marked main": "yes"}, host{}, []string{"next main"}, ""},
		"into the main branch":   {checkout{"origin": "at/box", "branches": "trunk", "default": "trunk", "unsent trunk": "1", "marked trunk": "yes"}, host{}, []string{"trunk"}, ""},
		"a branch of the user's": {checkout{"origin": "at/box", "branches": "main mine", "unsent mine": "1", "marked mine": "yes"}, host{}, nil, ""},
		"that does not arrive":   {checkout{"origin": "at/box", "branches": "next", "unsent next": "1", "marked next": "yes"}, host{refuses: errors.New("Forgejo does not answer")}, []string{"next"}, "Forgejo does not answer"},
		"code somewhere else":    {checkout{"origin": "git@github.com:me/box.git", "branches": "next", "unsent next": "1", "marked next": "yes"}, host{}, nil, "before"},
		"only on this computer":  {checkout{"branches": "next", "unsent next": "1", "marked next": "yes"}, host{}, nil, "before"},
	} {
		at, said := c.host, reports{"/box": "before"}
		err := making.NewSendBroughtWorkUseCase(c.code, &at, folders{"/box"}, said, "by a worker").Execute(func() bool { return false })
		if err != nil || !slices.Equal(at.sent, c.sent) || said["/box"] != c.says {
			t.Errorf("%s: sent %q, says %q, %v", name, at.sent, said["/box"], err)
		}
	}
	at := host{}
	code := checkout{"origin": "at/box", "branches": "next", "unsent next": "1", "marked next": "yes"}
	if err := making.NewSendBroughtWorkUseCase(code, &at, folders{"/box"}, reports{}, "by a worker").Execute(func() bool { return true }); err != nil || at.sent != nil {
		t.Errorf("when qbs leaves: sent %q, %v", at.sent, err)
	}
}

// The history is saved whatever becomes of the large files. What is left of them is told, and how far
// they are while they go.
func TestSavingSaysWhichLargeFilesAreLeft(t *testing.T) {
	left := projects.LargeLeft{All: 3, Here: 1, Away: 1, Why: "Forgejo answered 413: too large"}
	code, at, said := checkout{"branches": "main"}, &host{left: left}, reports{}
	var heard []string
	saved, err := making.NewSaveProjectUseCase(code, at, said).Execute(making.SaveProjectInput{Dir: "/box", Report: func(doing string) {
		if said.Doing("/box") != doing {
			t.Errorf("the page says %q during %q", said.Doing("/box"), doing)
		}
		heard = append(heard, doing)
	}})
	if err != nil || saved.Left != left || code["origin"] != "at/box" || len(at.sent) != 1 || said.Doing("/box") != "" {
		t.Errorf("%+v, %v, origin is %q, sent %q", saved, err, code["origin"], at.sent)
	}
	if len(heard) != 100 || heard[7] != "Sending 3 large files, 7%" { // each once
		t.Errorf("it heard %q", heard)
	}
	// Those of a project that moved can still be where it came from.
	moved := checkout{"origin": "https://github.com/me/box.git", "branches": "main"}
	if saved, err := making.NewSaveProjectUseCase(moved, at, said).Execute(making.SaveProjectInput{Dir: "/box", Moves: true}); err != nil || saved.Left.From != "https://github.com/me/box.git" {
		t.Errorf("after moving: %+v, %v", saved, err)
	}
}

// Large files can take hours, and qbs is not to wait for them when it ends.
func TestLeavingCutsOffTheLargeFilesOfBroughtWork(t *testing.T) {
	code, at, said := checkout{"origin": "at/box", "branches": "next", "unsent next": "1", "marked next": "yes"}, &host{left: projects.LargeLeft{All: 1}}, reports{}
	asked := 0
	leaving := func() bool { asked++; return asked > 21 }
	if err := making.NewSendBroughtWorkUseCase(code, at, folders{"/box"}, said, "by a worker").Execute(leaving); err != nil || at.sent != nil || at.most != 10 || said.Why("/box") != "cut off" || said.Doing("/box") != "" {
		t.Errorf("sent %q after %d%%, says %v, %v", at.sent, at.most, said, err)
	}
}

func TestShowCopiesSaysWhereTheCodeIs(t *testing.T) {
	own := "http://127.0.0.1:25000"
	mirror := []projects.Copy{{To: "me/box"}}
	repository := &projects.Repository{}
	for name, c := range map[string]struct {
		code          checkout
		forge, github host
		why           string
		want          making.ShownCopies
	}{
		"no repository":    {checkout{"broken": "not a git repository"}, host{}, host{}, "", making.ShownCopies{}},
		"only here":        {checkout{"branches": "main"}, host{}, host{}, "", making.ShownCopies{In: making.NowhereElse}},
		"qbs's turned off": {checkout{"origin": own + "/me/box.git"}, host{}, host{}, "", making.ShownCopies{In: making.InQbsOff}},
		"elsewhere":        {checkout{"origin": "git@github.com:me/box.git"}, host{}, host{}, "", making.ShownCopies{In: making.Elsewhere}},
		"saved": {checkout{"origin": "at/box", "branches": "main"}, host{address: own}, host{}, "an old reason",
			making.ShownCopies{In: making.InForgejo, Qbs: true}},
		"behind here": {checkout{"origin": "at/box", "branches": "main next mine", "unsent next": "2", "unsent main": "1", "unsent mine": "9"}, host{address: "https://forge"}, host{}, "it did not answer",
			making.ShownCopies{In: making.InForgejo, Unsent: 2, Problem: "it did not answer"}},
		"copied": {checkout{"origin": "at/box", "branches": "main"}, host{copies: mirror, heads: full()}, host{has: repository, heads: full()}, "",
			making.ShownCopies{In: making.InForgejo, Copy: making.ShownCopy{On: true, To: "me/box"}}},
		"a copy that is behind": {checkout{"origin": "at/box", "branches": "main"}, host{copies: mirror, heads: full()}, host{has: repository, heads: map[string]string{"main": "old"}}, "",
			making.ShownCopies{In: making.InForgejo, Copy: making.ShownCopy{On: true, To: "me/box", Behind: true}}},
		"a copy that failed": {checkout{"origin": "at/box", "branches": "main"}, host{copies: []projects.Copy{{To: "me/box", Problem: "host key"}}, heads: full()}, host{has: repository, heads: full()}, "",
			making.ShownCopies{In: making.InForgejo, Copy: making.ShownCopy{On: true, To: "me/box", Failed: "host key"}}},
		"Forgejo cannot be asked": {checkout{"origin": "at/box", "branches": "main"}, host{silent: true}, host{}, "",
			making.ShownCopies{In: making.InForgejo, Unreachable: "Forgejo does not answer"}},
		"a copy made public": {checkout{"origin": "at/box", "branches": "main"}, host{copies: mirror, heads: full()}, host{has: repository, heads: full(), public: true}, "",
			making.ShownCopies{In: making.InForgejo, Copy: making.ShownCopy{On: true, To: "me/box", Public: true}}},
		"large files missing": {checkout{"origin": "at/box", "branches": "main", "from": "elsewhere"}, host{left: projects.LargeLeft{All: 3, Away: 1}}, host{}, "",
			making.ShownCopies{In: making.InForgejo, Left: projects.LargeLeft{All: 3, Away: 1, From: "elsewhere"}}},
		"a copy that gets no large files": {checkout{"origin": "at/box", "branches": "main"}, host{left: projects.LargeLeft{All: 3}, copies: []projects.Copy{{To: "me/box", Key: "key"}}, heads: full()}, host{has: repository, heads: full()}, "",
			making.ShownCopies{In: making.InForgejo, Left: projects.LargeLeft{All: 3}, Copy: making.ShownCopy{On: true, To: "me/box", NoLarge: 3}}},
		"a copy that gets them": {checkout{"origin": "at/box", "branches": "main"}, host{left: projects.LargeLeft{All: 3}, copies: mirror, heads: full()}, host{has: repository, heads: full()}, "",
			making.ShownCopies{In: making.InForgejo, Left: projects.LargeLeft{All: 3}, Copy: making.ShownCopy{On: true, To: "me/box"}}},
		"a copy that is gone": {checkout{"origin": "at/box", "branches": "main"}, host{copies: mirror}, host{}, "",
			making.ShownCopies{In: making.InForgejo, Copy: making.ShownCopy{On: true, To: "me/box", Unchecked: "GitHub has no repository me/box any more, or this sign-in cannot see it."}}},
	} {
		forge, github := c.forge, c.github
		got, err := making.NewShowCopiesUseCase(c.code, &forge, &github, bundled{own, true}, reports{"/box": c.why}).Execute("/box")
		if err != nil || got != c.want {
			t.Errorf("%s: %+v, %v, want %+v", name, got, err, c.want)
		}
		// GitHub is asked only for a project whose copy is on.
		if !c.want.Copy.On && github.looked != 0 {
			t.Errorf("%s: GitHub was asked", name)
		}
	}
}

// While something is sent, the page asks again and again, so nobody else is asked meanwhile.
func TestShowCopiesAsksNobodyWhileItIsBeingSaved(t *testing.T) {
	said := reports{}
	said.SetDoing("/box", "Sending 1 large file, 7%")
	for origin, want := range map[string]making.ShownCopies{
		"":       {In: making.NowhereElse, Doing: "Sending 1 large file, 7%"},
		"at/box": {In: making.InForgejo, Doing: "Sending 1 large file, 7%"},
	} {
		got, err := making.NewShowCopiesUseCase(checkout{"origin": origin, "branches": "main"}, &host{silent: true}, &host{}, bundled{}, said).Execute("/box")
		if err != nil || got != want {
			t.Errorf("with the origin %q: %+v, %v", origin, got, err)
		}
	}
}

func TestSwitchingTheCopyOnTakesOnlyTheProjectsOwnRepository(t *testing.T) {
	private := &projects.Repository{Name: "me/box", Private: true, Address: "at/copy"}
	public := &projects.Repository{Name: "me/box"}
	for name, c := range map[string]struct {
		github, forge host
		ok            bool
		allowed       string
	}{
		"none yet":                     {host{arrivesAt: 1}, host{heads: full()}, true, "key"},
		"one it had before":            {host{has: private, heads: map[string]string{"main": "old"}, arrivesAt: 2}, host{heads: full(), knows: map[string]bool{"old": true}}, true, "key"},
		"one with work of its own":     {host{has: private, heads: map[string]string{"main": "theirs"}}, host{heads: full()}, false, ""},
		"one with other things":        {host{has: private, heads: map[string]string{"gh-pages": "old"}}, host{heads: full(), knows: map[string]bool{"old": true}}, false, ""},
		"one everyone can see":         {host{has: public}, host{heads: full()}, false, ""},
		"made with a token already":    {host{arrivesAt: 1}, host{heads: full(), copies: []projects.Copy{{To: "me/box"}}}, true, ""},
		"one with a branch of its own": {host{has: private, heads: map[string]string{"main": "old", "gh-pages": "old"}}, host{heads: full(), knows: map[string]bool{"old": true}}, false, ""},
		"one with a tag of its own":    {host{has: private, heads: map[string]string{"main": "old"}, tags: map[string]string{"v1": "old"}}, host{heads: full(), knows: map[string]bool{"old": true}}, false, ""},
		"one with a tag of this one":   {host{has: private, heads: map[string]string{"main": "old"}, tags: map[string]string{"v1": "old"}, arrivesAt: 2}, host{heads: full(), knows: map[string]bool{"old": true}, tags: map[string]string{"v1": "old"}}, true, "key"},
	} {
		code := checkout{"origin": "at/box"}
		at, github := c.forge, c.github
		_, err := making.NewCopyCodeUseCase(code, &at, &github, func() {}).Execute(making.CopyCodeInput{HostCodeInput: making.HostCodeInput{Dir: "/box"}})
		if (err == nil) != c.ok || github.allowed != c.allowed || (code["github"] != "") != c.ok {
			t.Errorf("%s: %v, allowed %q, %v", name, err, github.allowed, code)
		}
	}
	// Sending again goes where the copy goes, and makes nothing in another place.
	theirs := host{copies: []projects.Copy{{To: "org/box", Key: "key"}}, heads: full()}
	there := host{has: private, arrivesAt: 1}
	if _, err := making.NewCopyCodeUseCase(checkout{"origin": "at/box"}, &theirs, &there, func() {}).Execute(making.CopyCodeInput{HostCodeInput: making.HostCodeInput{Dir: "/box"}}); err != nil || theirs.copiedTo != "git@github.com:org/box.git" {
		t.Errorf("a copy that is elsewhere: %v, sent to %q", err, theirs.copiedTo)
	}
	code := checkout{"origin": "git@github.com:me/box.git"}
	if _, err := making.NewCopyCodeUseCase(code, &host{}, &host{}, func() {}).Execute(making.CopyCodeInput{HostCodeInput: making.HostCodeInput{Dir: "/box"}}); err == nil {
		t.Error("code that is not in Forgejo got a copy")
	}
}

func TestStopCopyEndsEverySendingToGitHub(t *testing.T) {
	code := checkout{"origin": "at/box", "github": "https://github.com/me/box.git"}
	at := host{copies: []projects.Copy{{To: "me/box"}, {To: "org/box"}}}
	if err := making.NewStopCopyUseCase(code, &at).Execute("/box"); err != nil || !slices.Equal(at.stopped, []string{"me/box", "org/box"}) || code["github"] != "" || code["declined"] != "yes" {
		t.Errorf("stopped %q, %v, %v", at.stopped, code, err)
	}
	elsewhere := checkout{"origin": "git@github.com:me/box.git"}
	if err := making.NewStopCopyUseCase(elsewhere, &host{}).Execute("/box"); err == nil {
		t.Error("it stopped something for code that is not in Forgejo")
	}
}
