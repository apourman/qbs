package usecases_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	shared "github.com/apourman/qbs/core/shared/domain"
	skills "github.com/apourman/qbs/core/skills/domain"
	syncing "github.com/apourman/qbs/core/skills/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// installedPart is a part and what updating it comes to. It notes in did that it was.
type installedPart struct {
	name         string
	was          shared.Part
	unread, fail error
	did          *[]string
}

type (
	updatesWindow   struct{ installedPart }
	compared        struct{ installedPart }
	syncsSkills     struct{ installedPart }
	installsAgents  struct{ installedPart }
	syncsGuidelines struct{ installedPart }
)

func (p installedPart) update() error { *p.did = append(*p.did, p.name); return p.fail }

func (c compared) Execute() (shared.Part, error) { return c.was, c.unread }

// The window's use case compares and replaces in one.
func (u updatesWindow) Execute(begin func()) (shared.Part, error) {
	if u.unread != nil || !u.was.Behind {
		return u.was, u.unread
	}
	begin()
	return u.was, u.update()
}

func (s syncsSkills) Execute(confirm skills.ConfirmReplacement) (syncing.SyncSkillsResult, error) {
	if replace, err := confirm("ponytail", "claude"); replace || err != nil {
		return syncing.SyncSkillsResult{}, errors.New("it replaces a changed skill")
	}
	return syncing.SyncSkillsResult{}, s.update()
}
func (i installsAgents) Execute() (int, error)       { return 0, i.update() }
func (s syncsGuidelines) Execute() ([]string, error) { return nil, s.update() }

func TestFinishUpdateGoesOnPastAPartThatFails(t *testing.T) {
	broken := errors.New("broken")
	behind, current := shared.Part{Installed: true, Behind: true}, shared.Part{Installed: true}
	changed := shared.Part{Installed: true, Behind: true, Changed: []string{"ponytail"}}
	for name, c := range map[string]struct {
		window, skills, agents, instructions installedPart
		did                                  []string
		want                                 []workflows.FinishedPart
	}{
		"everything": {
			installedPart{was: behind}, installedPart{was: changed}, installedPart{was: behind}, installedPart{was: behind},
			[]string{"window", "skills", "agents", "instructions"},
			[]workflows.FinishedPart{{Name: "Windows window", Updated: true}, {Name: "skills", Updated: true, Changed: []string{"ponytail"}}, {Name: "agents", Updated: true}, {Name: "shared instructions", Updated: true}},
		},
		"only what is older": {
			installedPart{was: current}, installedPart{was: current}, installedPart{}, installedPart{was: behind},
			[]string{"instructions"},
			[]workflows.FinishedPart{{Name: "Windows window"}, {Name: "skills"}, {Name: "shared instructions", Updated: true}},
		},
		"one fails": {
			installedPart{}, installedPart{was: behind, fail: broken}, installedPart{unread: broken}, installedPart{was: behind},
			[]string{"skills", "instructions"},
			[]workflows.FinishedPart{{Name: "skills", Err: broken}, {Name: "agents", Err: broken}, {Name: "shared instructions", Updated: true}},
		},
		"the window fails": {
			installedPart{was: behind, fail: broken}, installedPart{was: behind}, installedPart{}, installedPart{},
			[]string{"window", "skills"},
			[]workflows.FinishedPart{{Name: "Windows window", Err: broken}, {Name: "skills", Updated: true}},
		},
		"nothing installed": {},
	} {
		var did []string
		for part, called := range map[*installedPart]string{&c.window: "window", &c.skills: "skills", &c.agents: "agents", &c.instructions: "instructions"} {
			part.name, part.did = called, &did
		}
		got := workflows.NewFinishUpdateUseCase(
			updatesWindow{c.window},
			compared{c.skills}, syncsSkills{c.skills},
			compared{c.agents}, installsAgents{c.agents},
			compared{c.instructions}, syncsGuidelines{c.instructions},
		).Execute(func(part string) { did = append(did, "begin "+part) })
		// Each part is named just before it is updated.
		for i := 0; i < len(did); i += 2 {
			if i+1 == len(did) || !strings.HasSuffix(did[i], did[i+1]) || !strings.HasPrefix(did[i], "begin ") {
				t.Errorf("%s: in order, %q", name, did)
			}
		}
		did = slices.DeleteFunc(did, func(what string) bool { return strings.HasPrefix(what, "begin ") })
		if !reflect.DeepEqual(got, c.want) || !slices.Equal(did, c.did) {
			t.Errorf("%s: did %v and says %+v, want %v and %+v", name, did, got, c.did, c.want)
		}
	}
}
