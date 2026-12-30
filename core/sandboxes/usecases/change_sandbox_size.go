package usecases

import (
	"github.com/apourman/qbs/core/sandboxes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ChangeSandboxSizeUseCase changes what each new sandbox gets.
type ChangeSandboxSizeUseCase struct {
	sizes    domain.Sizes
	computer domain.Computer
}

// NewChangeSandboxSizeUseCase returns the use case over sizes and computer.
func NewChangeSandboxSizeUseCase(sizes domain.Sizes, computer domain.Computer) ChangeSandboxSizeUseCase {
	return ChangeSandboxSizeUseCase{sizes, computer}
}

// Execute returns why size cannot be, or "". Sandboxes that are there keep theirs.
func (u ChangeSandboxSizeUseCase) Execute(size shared.SandboxSize) (refusal string, err error) {
	memory, err := u.computer.Memory()
	if err != nil {
		return "", err
	}
	if refusal := size.Refusal(memory); refusal != "" {
		return refusal, nil
	}
	return "", u.sizes.Keep(size)
}
