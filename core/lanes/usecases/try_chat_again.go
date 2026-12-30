package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// TryChatAgainUseCase has a chat that could not go on try once more, after the user signed in or
// set sandboxes up.
type TryChatAgainUseCase struct{ calls lanes.Calls }

// NewTryChatAgainUseCase returns the use case over calls.
func NewTryChatAgainUseCase(calls lanes.Calls) TryChatAgainUseCase { return TryChatAgainUseCase{calls} }

// Execute returns at once.
func (u TryChatAgainUseCase) Execute(project lanes.Project) { u.calls.Wake(project) }
