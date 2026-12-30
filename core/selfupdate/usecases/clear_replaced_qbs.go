package usecases

import selfupdate "github.com/apourman/qbs/core/selfupdate/domain"

// ClearReplacedQbsUseCase clears away the qbs that updates replaced. An update cannot do that
// itself on Windows, which keeps the file of a program that runs.
type ClearReplacedQbsUseCase struct{ executable selfupdate.Executable }

// NewClearReplacedQbsUseCase returns the use case over executable.
func NewClearReplacedQbsUseCase(executable selfupdate.Executable) ClearReplacedQbsUseCase {
	return ClearReplacedQbsUseCase{executable}
}

// Execute leaves what it cannot delete to the next time.
func (u ClearReplacedQbsUseCase) Execute() { u.executable.ClearReplaced() }
