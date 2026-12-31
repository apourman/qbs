package usecases

import projects "github.com/apourman/qbs/core/projects/domain"

// SendBroughtWorkUseCase sends what was brought into the projects to the Forgejo that they are
// saved in. It runs again and again, so what did not arrive is tried again.
type SendBroughtWorkUseCase struct {
	checkout projects.Checkout
	forgejo  projects.Forgejo
	folders  projects.Folders
	reports  projects.Reports
	// brought is in the message of every commit that holds brought work.
	brought string
}

// NewSendBroughtWorkUseCase returns the use case over checkout, forgejo, folders and reports.
func NewSendBroughtWorkUseCase(checkout projects.Checkout, forgejo projects.Forgejo, folders projects.Folders, reports projects.Reports, brought string) SendBroughtWorkUseCase {
	return SendBroughtWorkUseCase{checkout, forgejo, folders, reports, brought}
}

// Execute sends a branch only when work was brought into it, since what the user committed
// by hand is theirs to send, on the main branch too. It stops between projects once leaving says so.
func (u SendBroughtWorkUseCase) Execute(leaving func() bool) error {
	folders, err := u.folders.Folders()
	for _, dir := range folders {
		if leaving() {
			break
		}
		u.send(dir)
	}
	return err
}

// send says nothing about a folder without a repository, or whose code goes elsewhere.
func (u SendBroughtWorkUseCase) send(dir string) {
	origin, err := u.checkout.Remote(dir, "origin")
	if err != nil || origin == "" {
		return
	}
	repository, ours := u.forgejo.Named(origin)
	if !ours {
		return
	}
	branches, byDefault, err := u.checkout.Branches(dir)
	if err != nil {
		return
	}
	var send []string
	waits := false
	for _, branch := range projects.Watched(branches, byDefault) {
		unsent, err := u.checkout.Unsent(dir, branch, u.brought)
		if err != nil {
			return
		}
		if unsent.Count > 0 {
			waits = true
			if unsent.Marked {
				send = append(send, branch)
			}
		}
	}
	switch {
	case !waits: // it has all, however it got there
		u.reports.Report(dir, "")
	case send != nil:
		u.reports.Report(dir, why(u.forgejo.Send(dir, repository, send, projects.NoTags)))
	}
}
