package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// StopChatUseCase ends what a project's chat is at. Its workers go on.
type StopChatUseCase struct {
	lanes lanes.Lanes
	calls lanes.Calls
}

// NewStopChatUseCase returns the use case over calls.
func NewStopChatUseCase(kept lanes.Lanes, calls lanes.Calls) StopChatUseCase {
	return StopChatUseCase{kept, calls}
}

// Execute returns when nothing of it runs any more. The next message has it go on.
func (u StopChatUseCase) Execute(project lanes.Project) error {
	return stopChat(u.lanes, u.calls, project)
}

func stopChat(kept lanes.Lanes, calls lanes.Calls, project lanes.Project) error {
	busy := calls.Now(project).Busy
	calls.End(project)
	if !busy {
		return nil
	}
	_, err := kept.UpdateChat(project, (*lanes.Chat).Halt)
	return err
}
