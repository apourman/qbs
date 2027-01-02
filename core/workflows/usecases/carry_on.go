package usecases

import (
	"cmp"
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

type (
	// ShowCutOff says what of a lane was interrupted.
	ShowCutOff interface {
		Execute(project lanes.Project) (workers.CutOff, error)
	}
	// PassOnToWorker has a worker go on, with its item.
	PassOnToWorker interface {
		Execute(in workers.TellWorkerInput) (workers.ToldWorker, error)
	}
	// TryChatAgain has a chat that could not go on try once more.
	TryChatAgain interface{ Execute(project lanes.Project) }
)

// CarryOnInput names a worker, or without one all that was interrupted in a lane.
type CarryOnInput struct {
	Project lanes.Project
	Worker  string
}

// CarryOnUseCase has work go on from where it was interrupted.
type CarryOnUseCase struct {
	showCutOff     ShowCutOff
	passOnToWorker PassOnToWorker
	tryChatAgain   TryChatAgain
}

// NewCarryOnUseCase returns the use case.
func NewCarryOnUseCase(showCutOff ShowCutOff, passOnToWorker PassOnToWorker, tryChatAgain TryChatAgain) CarryOnUseCase {
	return CarryOnUseCase{showCutOff, passOnToWorker, tryChatAgain}
}

// Execute has the workers go on first, so that the chat knows of it when it does.
func (u CarryOnUseCase) Execute(in CarryOnInput) (refusal string, err error) {
	cut := workers.CutOff{Workers: []string{in.Worker}}
	if in.Worker == "" {
		if cut, err = u.showCutOff.Execute(in.Project); err != nil {
			return "", err
		}
	}
	for _, id := range cut.Workers {
		told, problem := u.passOnToWorker.Execute(workers.TellWorkerInput{Project: in.Project, ID: id, CarryOn: true})
		refusal, err = cmp.Or(refusal, told.Refusal), errors.Join(err, problem)
	}
	if cut.Chat {
		u.tryChatAgain.Execute(in.Project)
	}
	return refusal, err
}
