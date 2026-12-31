package usecases

import (
	"context"
	"errors"
	"fmt"

	"github.com/apourman/qbs/core/sandboxes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// SetUpSandboxesInput is how a setup is followed.
type SetUpSandboxesInput struct {
	// Report is told what happens now, in words for the user.
	Report func(doing string)
}

// setUpMB is what the starting image is made with.
const setUpMB = 2048

// SetUpSandboxesUseCase makes sandboxes ready on this computer.
type SetUpSandboxesUseCase struct {
	maker     domain.Maker
	sandboxes domain.ListSandboxes
	computer  domain.Computer
}

// NewSetUpSandboxesUseCase returns the use case over maker, sandboxes and computer.
func NewSetUpSandboxesUseCase(maker domain.Maker, sandboxes domain.ListSandboxes, computer domain.Computer) SetUpSandboxesUseCase {
	return SetUpSandboxesUseCase{maker, sandboxes, computer}
}

// Execute fetches, prepares and tries. Sandboxes that are there go on as they are. It returns
// why the computer cannot run any, or ""; anything else that goes wrong is an error.
func (u SetUpSandboxesUseCase) Execute(ctx context.Context, input SetUpSandboxesInput) (refusal string, err error) {
	if lack := u.maker.Lacks(); lack != "" {
		return lack.Help().What, nil
	}
	made, err := u.sandboxes.List(ctx)
	if err != nil {
		return "", err
	}
	memory, err := u.computer.Memory()
	if err != nil {
		return "", err
	}
	var full shared.NoRoom
	if err := memory.Room(setUpMB, made); errors.As(err, &full) {
		return full.Error(), nil
	}
	percents := func(doing string) func(percent int) {
		input.Report(doing)
		return func(percent int) { input.Report(fmt.Sprintf("%s, %d%%", doing, percent)) }
	}
	if err := u.maker.Fetch(ctx, percents("Step 1 of 3: downloading what runs sandboxes")); err != nil {
		return "", fmt.Errorf("the download did not work: %w", err)
	}
	if err := u.maker.Prepare(ctx, percents("Step 2 of 3: preparing the starting image. This takes a few minutes")); err != nil {
		return "", fmt.Errorf("the starting image could not be prepared: %w", err)
	}
	input.Report("Step 3 of 3: trying it")
	if err := u.maker.Try(ctx); err != nil {
		return "", fmt.Errorf("the first sandbox did not work: %w", err)
	}
	return "", nil
}
