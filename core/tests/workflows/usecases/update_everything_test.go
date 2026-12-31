package usecases_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	updating "github.com/apourman/qbs/core/selfupdate/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

type showsCheck updating.ShownCheck

func (s showsCheck) Execute() updating.ShownCheck { return updating.ShownCheck(s) }

// updatesQbs fails with err, and notes in did what it was asked to install.
type updatesQbs struct {
	err error
	did *[]string
}

func (u updatesQbs) Execute(version string) (updating.UpdatedQbs, error) {
	*u.did = append(*u.did, "install "+version)
	return updating.UpdatedQbs{Version: version, Replaced: true}, u.err
}

type handsOver struct {
	updating.HandedOver
	did *[]string
}

func (h handsOver) Execute(report func(string)) updating.HandedOver {
	*h.did = append(*h.did, "hand over")
	report("updating the skills")
	return h.HandedOver
}

func TestUpdateEverythingInstallsOnlyWhatWasOffered(t *testing.T) {
	check := selfupdate.Check{Latest: "1.3.0"}
	offer, none := showsCheck{check, true}, showsCheck{check, false}
	fine := updating.HandedOver{Lines: "updated the skills\nthe agents were up to date\n"}
	const qbs, rest = "updating qbs to 1.3.0", "checking the other parts"
	install, handOver, skills := "install 1.3.0", "hand over", "updating the skills"
	for name, c := range map[string]struct {
		offer   showsCheck
		version string
		qbsErr  error
		rest    updating.HandedOver
		did     []string // with what it reported
		want    workflows.UpdatedEverything
	}{
		"everything": {offer, "1.3.0", nil, fine, []string{qbs, install, rest, handOver, skills},
			workflows.UpdatedEverything{Lines: []string{"updated qbs to 1.3.0", "updated the skills", "the agents were up to date"}}},
		"only the other parts": {offer, "", nil, fine, []string{rest, handOver, skills},
			workflows.UpdatedEverything{Lines: []string{"updated the skills", "the agents were up to date"}}},
		"a part fails": {offer, "1.3.0", nil, updating.HandedOver{Lines: "could not update the skills: broken\n", Finish: selfupdate.FinishedInPart}, []string{qbs, install, rest, handOver, skills},
			workflows.UpdatedEverything{Lines: []string{"updated qbs to 1.3.0", "could not update the skills: broken"}, Failed: true}},
		"the installed qbs breaks off": {offer, "", nil, updating.HandedOver{Finish: selfupdate.Unfinished}, []string{rest, handOver, skills},
			workflows.UpdatedEverything{Lines: []string{"could not update the other parts; run qbs update in a terminal to see why"}, Failed: true}},
		"qbs fails": {offer, "1.3.0", errors.New("broken"), fine, []string{qbs, install},
			workflows.UpdatedEverything{Lines: []string{"could not update qbs: broken"}, Failed: true}},
		"offline": {offer, "1.3.0", fmt.Errorf("download it: %w", shared.Unreachable{Err: errors.New("no route")}), fine, []string{qbs, install},
			workflows.UpdatedEverything{Lines: []string{"could not update qbs: " + selfupdate.Offline}, Failed: true}},
		"Windows takes the new qbs for a virus": {offer, "1.3.0", fmt.Errorf("replace it: %w", shared.TakenForVirus{Err: errors.New("no")}), fine, []string{qbs, install},
			workflows.UpdatedEverything{Refusal: selfupdate.TakenForVirus}},
		"Windows takes it once it is in place": {offer, "1.3.0", nil, updating.HandedOver{Finish: selfupdate.PutBack}, []string{qbs, install, rest, handOver, skills},
			workflows.UpdatedEverything{Refusal: selfupdate.TakenForVirus}},
		"another version than the one offered": {offer: offer, version: "1.2.9"},
		"none was offered":                     {offer: none, version: "1.3.0"},
		"never checked":                        {version: "1.3.0"},
	} {
		var did []string
		got := workflows.NewUpdateEverythingUseCase(c.offer, updatesQbs{c.qbsErr, &did}, handsOver{c.rest, &did}).
			Execute(workflows.UpdateEverythingInput{Version: c.version, Report: func(doing string) { did = append(did, doing) }})
		if refused := c.did == nil; refused {
			if got.Refusal == "" {
				t.Errorf("%s: it does not refuse", name)
			}
			got.Refusal = ""
		}
		if !reflect.DeepEqual(got, c.want) || !reflect.DeepEqual(did, c.did) {
			t.Errorf("%s: did %q and says %+v, want %q and %+v", name, did, got, c.did, c.want)
		}
	}
}
