package usecases

import selfupdate "github.com/apourman/qbs/core/selfupdate/domain"

// ClearReplacedUseCase clears away the qbs that updates replaced. An update cannot do that
// itself on Windows, which keeps the file of a program that runs.
type ClearReplacedUseCase struct{ executable selfupdate.Executable }

// NewClearReplacedUseCase returns the use case over executable.
func NewClearReplacedUseCase(executable selfupdate.Executable) ClearReplacedUseCase {
	return ClearReplacedUseCase{executable}
}

// Execute leaves what it cannot delete to the next time.
func (u ClearReplacedUseCase) Execute() { u.executable.ClearReplaced() }
