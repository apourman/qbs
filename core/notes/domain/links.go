package domain

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Links says how links between notes change when the folders of notes are called something
// else, as .specs is called specs in the notes folder.
type Links struct {
	// from and to are what each kind of note's folder is called.
	from, to map[string]string
	// code is the folder that a link may name as a whole path, with slashes, or "".
	code string
}

// NewLinks returns how they change from beside the code in the folder code to the notes folder.
func NewLinks(beside Folders, code string) Links {
	links := Links{map[string]string{}, map[string]string{}, filepath.ToSlash(code)}
	for kind, folder := range beside {
		links.from[kind], links.to[kind] = filepath.Base(folder), kind
	}
	return links
}

// Back returns how they change on the way back.
func (l Links) Back() Links { return Links{l.to, l.from, ""} }

var (
	attribute = `(?i:\b(?:href|src)\s*=\s*["'])`
	address   = "([^)\\s<>\"'|\\]`]+)"
	// Code is matched first, since a link shown in it is none.
	inMarkdown = regexp.MustCompile("(?ms)^[ \t>]*```.*?(?:^[ \t>]*```|\\z)|^[ \t>]*~~~.*?(?:^[ \t>]*~~~|\\z)|`[^`\n]+`|" + `(\]\(\s*<?|^ {0,3}\[[^\]\n]+\]:\s*<?|\[\[|` + attribute + ")" + address)
	inHTML     = regexp.MustCompile("(" + attribute + ")" + address)
	elsewhere  = regexp.MustCompile(`^(?:[a-zA-Z][a-zA-Z+.-]*:|#|//)`)
)

// Linking reports whether the note at path is of a kind that links to others.
func Linking(at string) bool {
	switch strings.ToLower(path.Ext(at)) {
	case ".md", ".html", ".htm":
		return true
	}
	return false
}

// Change returns the content of the note at path, with its links to other notes changed.
func (l Links) Change(at string, content []byte) []byte {
	links := inHTML
	if strings.EqualFold(path.Ext(at), ".md") {
		links = inMarkdown
	}
	var changed []byte
	last := 0
	for _, found := range links.FindAllSubmatchIndex(content, -1) {
		if found[4] < 0 {
			continue // code
		}
		changed = append(changed, content[last:found[4]]...)
		changed = append(changed, l.lead(at, string(content[found[4]:found[5]]))...)
		last = found[5]
	}
	return append(changed, content[last:]...)
}

// lead returns the address of a link in the note at path so that it leads where it led. One
// that names a hidden folder may start at the project's folder, as qbs's own page takes it.
func (l Links) lead(at, address string) string {
	target := address
	if i := strings.IndexAny(target, "?#"); i >= 0 {
		target = target[:i]
	}
	kind, name, _ := strings.Cut(at, "/")
	to := strings.TrimPrefix(target, "./")
	rooted := strings.HasPrefix(to, ".") && l.kind(to) != ""
	if whole, ok := strings.CutPrefix(target, l.code+"/"); ok && l.code != "" {
		to, rooted = whole, l.kind(whole) != ""
	}
	if !rooted {
		if elsewhere.MatchString(target) || strings.HasPrefix(target, "/") || l.from[kind] == "" {
			return address
		}
		to = path.Join(l.from[kind], path.Dir(name), target)
		// One that stays in its folder needs no name of it.
		if l.kind(to) == "" || l.kind(to) == kind && !strings.Contains(target, l.from[kind]+"/") {
			return address
		}
	}
	_, rest, _ := strings.Cut(path.Clean(to), "/")
	lead, err := filepath.Rel(path.Join(l.to[kind], path.Dir(name)), path.Join(l.to[l.kind(to)], rest))
	if err != nil {
		return address
	}
	lead = filepath.ToSlash(lead)
	if strings.HasSuffix(target, "/") {
		lead += "/"
	}
	return lead + address[len(target):]
}

// kind returns the kind of notes in the folder that the path to starts with, or "".
func (l Links) kind(to string) string {
	first, _, _ := strings.Cut(to, "/")
	for kind, name := range l.from {
		if first == name {
			return kind
		}
	}
	return ""
}
