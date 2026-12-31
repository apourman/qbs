package domain

import (
	"fmt"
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

// LargeAway says what whoever works on a copy of the project finds in place of n large files that
// are not on this computer, or "".
func LargeAway(n int) string {
	return counted(n, "1 large file is not on this computer, so the copy has a small text file in its place. To get it, run git lfs pull in the project's folder.",
		"%d large files are not on this computer, so the copy has small text files in their place. To get them, run git lfs pull in the project's folder.")
}

// LargeNote says how the large files show that b added or changed, or is "".
func (b Brought) LargeNote() string {
	return counted(b.Large, "1 large file shows as a small text file until you run git lfs pull in the project's folder.",
		"%d large files show as small text files until you run git lfs pull in the project's folder.")
}

// counted is one for an n of 1, many with n in it for more, and "" for none.
func counted(n int, one, many string) string {
	switch n {
	case 0:
		return ""
	case 1:
		return one
	}
	return fmt.Sprintf(many, n)
}

// MissingRefusal says why work is not brought in that has only pointers to the large files at paths.
func MissingRefusal(paths []string) string {
	files, it := "The large file "+named(paths[0])+" is", "it"
	if more := len(paths) - 1; more > 0 {
		files, it = fmt.Sprintf("The large files %s and %d more are", named(paths[0]), more), "them"
	}
	return "qbs did not bring this in. " + files + " missing: the work only names " + it + ", and nobody could get " + it + " later. Have the worker add " + it + " again."
}

// ServerRefusal says why work that adds, changes or deletes path is not brought in, or "". Git LFS
// reads there where it sends the project's large files and gets them from.
func ServerRefusal(path string) string {
	if name := strings.Join(spelled(path), "/"); name == ".lfsconfig" || strings.HasPrefix(name, "lfscon~") {
		return "qbs did not bring this in. It changes " + named(path) + ", which says to which server Git LFS sends this project's large files. Have the worker undo that, and change it yourself if you want it."
	}
	return ""
}

// StorageRefusal is why work with new large files is not brought into a project that has them elsewhere.
const StorageRefusal = "qbs did not bring this in. The Git setting lfs.storage has this project's large files outside its .git folder, where qbs writes nothing. " +
	"Put a copy in a folder and take the files from there."

// named is path for a sentence of qbs's. A worker chose it, and it can hold lines of text, which the
// chat that reads the sentence must not take for more of it.
func named(path string) string { return fmt.Sprintf("%q", Cut(path, 200)) }
