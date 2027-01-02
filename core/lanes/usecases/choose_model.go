package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// ChooseModelInput is the model and effort that the user wants of a project's chat.
type ChooseModelInput struct {
	Project lanes.Project
	Choice  lanes.Choice
}

// ChooseModelUseCase sets them, from the chat's next answer on.
type ChooseModelUseCase struct {
	lanes  lanes.Lanes
	talker lanes.Talker
}

// NewChooseModelUseCase returns the use case for chats that are talker.
func NewChooseModelUseCase(kept lanes.Lanes, talker lanes.Talker) ChooseModelUseCase {
	return ChooseModelUseCase{kept, talker}
}

// Execute takes only what the agent's command offered. The refusal says why not, or is "".
func (u ChooseModelUseCase) Execute(in ChooseModelInput) (refusal string, err error) {
	account, err := u.lanes.Account(u.talker.Name())
	if err != nil {
		return "", err
	}
	_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
		if refusal = in.Choice.Refusal(account.Offers, c.Running.Model); refusal == "" {
			c.Chosen = in.Choice
		}
	})
	return refusal, err
}
