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

// reports remembers why the last try to save failed.
type reports map[string]string

func (r reports) Report(dir, why string) { r[dir] = why }
func (r reports) Why(dir string) string  { return r[dir] }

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
