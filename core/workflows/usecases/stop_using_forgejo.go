package usecases

import "context"

// StopUsingForgejoUseCase has qbs work with no Forgejo.
type StopUsingForgejoUseCase struct {
	disconnectForgejo DisconnectForgejo
	restForgejo       RestForgejo
}

// NewStopUsingForgejoUseCase returns the use case over the use cases it runs.
func NewStopUsingForgejoUseCase(disconnectForgejo DisconnectForgejo, restForgejo RestForgejo) StopUsingForgejoUseCase {
	return StopUsingForgejoUseCase{disconnectForgejo, restForgejo}
}

// Execute stops the one that comes with qbs, if it was that one. What is on it stays.
func (u StopUsingForgejoUseCase) Execute() error {
	if err := u.disconnectForgejo.Execute(); err != nil {
		return err
	}
	return u.restForgejo.Execute(context.Background())
}
