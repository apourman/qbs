package usecases

import (
	"strings"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ShownChat is a project's chat as it is now.
type ShownChat struct {
	Chat lanes.Chat
	Now  lanes.Now
}

// ShowChatUseCase shows the conversation of a project.
type ShowChatUseCase struct {
	lanes lanes.Lanes
	calls lanes.Calls
}

// NewShowChatUseCase returns the use case over kept.
func NewShowChatUseCase(kept lanes.Lanes, calls lanes.Calls) ShowChatUseCase {
	return ShowChatUseCase{kept, calls}
}

// Execute reads it.
func (u ShowChatUseCase) Execute(project lanes.Project) (ShownChat, error) {
	now := u.calls.Now(project) // first, so that what it was typing shows at least once
	chat, err := u.lanes.Chat(project)
	if n := len(chat.Entries); n > 0 && chat.Entries[n-1].Kind == lanes.FromChat && strings.HasPrefix(chat.Entries[n-1].Text, strings.TrimSpace(now.Typing)) {
		now.Typing = "" // it has been said since
	}
	return ShownChat{Chat: chat, Now: now}, err
}
