package usecases

import (
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ShownNumbers are what the agent's own command said, for the pages of one project.
type ShownNumbers struct {
	// Agent is what the chat's agent is called.
	Agent string
	// Running is what the chat really ran on last, and Chosen what the user chose.
	Running lanes.Running
	Chosen  lanes.Choice
	// Next is what is chosen and not in use yet.
	Next   lanes.Choice
	Offers []lanes.Offer
	// Today is what the project's chat and workers used today.
	Today lanes.Spent
	Plan  lanes.Plan
}

// ShowNumbersUseCase shows the model, the tokens and what is left of the plan.
type ShowNumbersUseCase struct {
	lanes  lanes.Lanes
	talker lanes.Talker
}

// NewShowNumbersUseCase returns the use case for chats that are talker.
func NewShowNumbersUseCase(kept lanes.Lanes, talker lanes.Talker) ShowNumbersUseCase {
	return ShowNumbersUseCase{kept, talker}
}

// Execute reads them.
func (u ShowNumbersUseCase) Execute(project lanes.Project) (ShownNumbers, error) {
	chat, err := u.lanes.Chat(project)
	if err != nil {
		return ShownNumbers{}, err
	}
	account, err := u.lanes.Account(u.talker.Name())
	if err != nil {
		return ShownNumbers{}, err
	}
	counted, err := u.lanes.Counted(project)
	return ShownNumbers{
		Agent: u.talker.Name(), Running: chat.Running, Chosen: chat.Chosen, Next: chat.Chosen.Next(account.Offers, chat.Running),
		Offers: account.Offers, Today: counted.On(time.Now()), Plan: account.Plan,
	}, err
}
