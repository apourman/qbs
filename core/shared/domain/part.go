package domain

// Part is something that qbs installs beside itself, compared with what the qbs that runs
// ships.
type Part struct {
	// Installed says that it was ever installed. One that was not is never behind.
	Installed bool
	// Behind says that installing it again would change something without a question.
	Behind bool
	// Changed names what the user changed, which stays as it is.
	Changed []string
}
