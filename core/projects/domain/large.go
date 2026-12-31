package domain

import (
	"fmt"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// LargeLeft are the large files, those that Git LFS keeps beside a project's history, that a project's
// Forgejo does not have, so that they are not saved though the history is.
type LargeLeft struct {
	// All counts the large files that the saved history points at, those that Forgejo has too.
	All int
	// Here counts those that Forgejo lacks and the project's folder has, and Away those that it does not
	// have either.
	Here, Away int
	// Why says why those that are here did not arrive, or is "" when nobody tried or knows.
	Why string
	// From is where the project came from, which may have those that are away, or "".
	From string
}

// Note says it in words for the user, or is "".
func (l LargeLeft) Note() string {
	left := l.Here + l.Away
	said := shared.Counted(left, "1 large file is not in Forgejo.", "%d large files are not in Forgejo.")
	if l.Why != "" && l.Here > 0 {
		said += " " + strings.TrimSuffix(l.Why, ".") + "."
	}
	switch {
	case l.Away == 0:
		return said
	case l.Here > 0:
		said += shared.Counted(l.Away, " 1 of them is not in the project's folder either, so qbs cannot send it.", " %d of them are not in the project's folder either, so qbs cannot send them.")
	default:
		said += shared.Counted(l.Away, " It is not in the project's folder either, so qbs cannot send it.", " They are not in the project's folder either, so qbs cannot send them.")
	}
	if l.From != "" {
		return said + " Run git lfs fetch --all " + l.From + " in that folder, then save again."
	}
	return said + " If another computer has " + shared.Counted(l.Away, "it", "them") + ", copy .git/lfs from the project's folder there into this one's, then save again."
}

// CanSend reports whether saving again may send some of them.
func (l LargeLeft) CanSend() bool { return l.Here > 0 && l.Why == "" }

// SmallNote says that n large files are only pointers in a project that came from somewhere else, and
// how to get them, or is "".
func SmallNote(n int) string {
	return shared.Counted(n, "1 large file is only a small text file here. To get it, install Git LFS from git-lfs.com, then run git lfs install and git lfs pull in the project's folder.",
		"%d large files are only small text files here. To get them, install Git LFS from git-lfs.com, then run git lfs install and git lfs pull in the project's folder.")
}

// Sending says how far the sending of a project's large files is.
type Sending struct {
	Files int
	// Sent and Size count bytes.
	Sent, Size int64
}

func (s Sending) String() string {
	return fmt.Sprintf("Sending %s, %d%%", shared.Counted(s.Files, "1 large file", "%d large files"), 100*s.Sent/max(s.Size, 1))
}
