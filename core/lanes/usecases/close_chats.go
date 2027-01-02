package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// CloseChatsUseCase closes every chat before qbs ends. Each goes on with the next message.
type CloseChatsUseCase struct{ calls lanes.Calls }

// NewCloseChatsUseCase returns the use case over calls.
func NewCloseChatsUseCase(calls lanes.Calls) CloseChatsUseCase { return CloseChatsUseCase{calls} }

// Execute returns when nothing of them runs any more.
func (u CloseChatsUseCase) Execute() { u.calls.End(lanes.Project{}) }
