package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// SayToChatInput is what the user says to a project's chat.
type SayToChatInput struct {
	Project lanes.Project
	Text    string
	// Question is the number of the one that it answers, or 0.
	Question int
}

// SayToChatUseCase takes a message of the user, wherever they wrote it or pressed an answer.
type SayToChatUseCase struct {
	lanes lanes.Lanes
	calls lanes.Calls
}

// NewSayToChatUseCase returns the use case over kept.
func NewSayToChatUseCase(kept lanes.Lanes, calls lanes.Calls) SayToChatUseCase {
	return SayToChatUseCase{kept, calls}
}

// Execute keeps the message first, so that nothing that happens to the chat loses it.
func (u SayToChatUseCase) Execute(in SayToChatInput) (refusal string, err error) {
	if _, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { refusal = c.Say(in.Text, in.Question) }); err == nil && refusal == "" {
		u.calls.Wake(in.Project)
	}
	return refusal, err
}
