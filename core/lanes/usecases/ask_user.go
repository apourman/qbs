package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// AskUserInput is a question of a project's chat.
type AskUserInput struct {
	Project  lanes.Project
	Question string
	Choices  []string
}

// AskUserUseCase puts a question of the chat to the user, with choices to press.
type AskUserUseCase struct{ lanes lanes.Lanes }

// NewAskUserUseCase returns the use case over kept.
func NewAskUserUseCase(kept lanes.Lanes) AskUserUseCase { return AskUserUseCase{kept} }

// Execute returns at once. The answer is the next message of the user.
func (u AskUserUseCase) Execute(in AskUserInput) (refusal string, err error) {
	_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { refusal = c.Ask(in.Question, in.Choices) })
	return refusal, err
}
