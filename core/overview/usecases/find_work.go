package usecases

import (
	"slices"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// FindWorkUseCase finds who is at work in the qbs apps that run.
type FindWorkUseCase struct {
	instances overview.Instances
	listing   overview.Listing
	usual     string
}

// NewFindWorkUseCase returns the use case over instances. Listing has the ports that apps
// recorded, and usual is the port an app takes when it is free.
func NewFindWorkUseCase(instances overview.Instances, listing overview.Listing, usual string) FindWorkUseCase {
	return FindWorkUseCase{instances, listing, usual}
}

// Execute returns what each app with somebody at work says of them.
func (u FindWorkUseCase) Execute() (atWork []string) {
	ports := append(u.listing.Ports(), u.usual)
	slices.Sort(ports)
	for _, port := range slices.Compact(ports) {
		if running, ok := u.instances.Find(port); ok && running.AtWork != "" {
			atWork = append(atWork, running.AtWork)
		}
	}
	return atWork
}
