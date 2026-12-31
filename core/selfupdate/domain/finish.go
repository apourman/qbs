package domain

import "strconv"

// contracts/finish-update.md describes these, which every later qbs keeps.
const (
	// FinishCommand has a qbs that was just installed update the other parts.
	FinishCommand = "finish-update"
	// PartFailed is its exit status when it could not update one of them. One that does
	// not know the command ends with another.
	PartFailed = 3
	// Doing begins each line on standard error with which it says what it is doing.
	Doing = "updating "
)

// Finish is how far an update came after qbs itself.
type Finish int

const (
	// Finished says that every part is updated.
	Finished Finish = iota
	// FinishedInPart says that at least one failed.
	FinishedInPart
	// Unfinished says that the installed qbs cannot finish an update.
	Unfinished
	// NotAsRoot says that the user has to finish it without sudo.
	NotAsRoot
	// PutBack says that Windows took the new qbs away or refuses it, and that the earlier one is
	// in its place again.
	PutBack
)

// FinishOf reads the exit status of a qbs that ran FinishCommand.
func FinishOf(status int) Finish {
	switch status {
	case 0:
		return Finished
	case PartFailed:
		return FinishedInPart
	}
	return Unfinished
}

// BySudo reports whether root, with the user ID uid, runs qbs for another user. sudoUID is
// what sudo says of them, or "". The other parts would then go into root's home folder.
func BySudo(uid int, sudoUID string) bool {
	return uid == 0 && sudoUID != "" && sudoUID != strconv.Itoa(uid)
}
