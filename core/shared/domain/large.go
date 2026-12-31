package domain

import (
	"strconv"
	"strings"
)

// LargeFile is one that Git LFS keeps beside a project's history. The history has a pointer in its
// place, a text of three lines that says what the file must be.
type LargeFile struct {
	Path string
	// SHA256 is that of its contents, in hexadecimal digits, and so its name wherever it is kept.
	SHA256 string
	Size   int64
}

// At is where Git LFS keeps f in its folder of such files.
func (f LargeFile) At() string { return f.SHA256[:2] + "/" + f.SHA256[2:4] + "/" + f.SHA256 }

// Counted is one for an n of 1, many for more, with n in the place of its %d, and "" for none.
func Counted(n int, one, many string) string {
	switch n {
	case 0:
		return ""
	case 1:
		return one
	}
	return strings.Replace(many, "%d", strconv.Itoa(n), 1)
}
