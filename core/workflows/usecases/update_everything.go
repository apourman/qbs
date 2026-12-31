package usecases

import (
	"errors"
	"strings"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	updating "github.com/apourman/qbs/core/selfupdate/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// The use cases UpdateEverythingUseCase runs.
type (
	// ShowCheck says which release the user was offered.
	ShowCheck interface{ Execute() updating.ShownCheck }
	// UpdateQbs replaces qbs itself.
	UpdateQbs interface {
		Execute(version string) (updating.UpdatedQbs, error)
	}
	// HandOverUpdate has the installed qbs update the other parts.
	HandOverUpdate interface {
		Execute(report func(doing string)) updating.HandedOver
	}
)

// UpdateEverythingInput is what to update to.
type UpdateEverythingInput struct {
	// Version is the release that the user was shown, or "" to leave qbs itself as it is.
	Version string
	// Report hears what is being done, such as "updating the skills".
	Report func(doing string)
}

// UpdatedEverything is what came of it.
type UpdatedEverything struct {
	// Refusal says why nothing was done, or is "".
	Refusal string
	// Lines says what happened to each part.
	Lines []string
	// Failed says that a part could not be updated.
	Failed bool
}

// UpdateEverythingUseCase updates qbs and all that it installed, for a user without a
// terminal. It can be run again after a failure.
type UpdateEverythingUseCase struct {
	showCheck      ShowCheck
	updateQbs      UpdateQbs
	handOverUpdate HandOverUpdate
}

// NewUpdateEverythingUseCase returns the use case over the use cases it runs.
func NewUpdateEverythingUseCase(showCheck ShowCheck, updateQbs UpdateQbs, handOverUpdate HandOverUpdate) UpdateEverythingUseCase {
	return UpdateEverythingUseCase{showCheck, updateQbs, handOverUpdate}
}

// Execute installs no other version than the one that was offered. When qbs cannot be
// replaced, the rest stays as it is, as with qbs update.
func (u UpdateEverythingUseCase) Execute(in UpdateEverythingInput) UpdatedEverything {
	var done UpdatedEverything
	if in.Version != "" {
		if offered := u.showCheck.Execute(); !offered.Offers(in.Version, offered.Newer) {
			return UpdatedEverything{Refusal: "This is not the release that qbs found last. Look at what is new, then press Update again."}
		}
		in.Report("updating qbs to " + in.Version)
		qbs, err := u.updateQbs.Execute(in.Version)
		if errors.As(err, new(shared.TakenForVirus)) {
			return UpdatedEverything{Refusal: selfupdate.TakenForVirus}
		}
		if err != nil {
			why := err.Error()
			if errors.As(err, new(shared.Unreachable)) {
				why = selfupdate.Offline
			}
			return UpdatedEverything{Lines: []string{"could not update qbs: " + why}, Failed: true}
		}
		done.Lines = []string{"updated qbs to " + qbs.Version}
	}
	in.Report("checking the other parts")
	rest := u.handOverUpdate.Execute(in.Report)
	if rest.Finish == selfupdate.PutBack {
		return UpdatedEverything{Refusal: selfupdate.TakenForVirus}
	}
	for line := range strings.Lines(rest.Lines) {
		done.Lines = append(done.Lines, strings.TrimSuffix(line, "\n"))
	}
	done.Failed = rest.Finish != selfupdate.Finished
	if done.Failed && rest.Finish != selfupdate.FinishedInPart { // no line says why
		done.Lines = append(done.Lines, "could not update the other parts; run qbs update in a terminal to see why")
	}
	return done
}
