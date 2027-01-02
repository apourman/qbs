package domain

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"time"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Kind says what a note is.
type Kind string

const (
	Spec     Kind = "spec"
	Research Kind = "research"
	Page     Kind = "page"
	// Remembered is a memory Claude keeps about the project.
	Remembered Kind = "memory"
	// Ticket is a legacy ticket file kept under a spec. It is only searched.
	Ticket Kind = "ticket"
	// Own is a note that belongs to no project.
	Own Kind = "own"
)

// Loose stands in place of a project for the notes that belong to none. No project is
// listed under this name, which Windows allows no folder.
const Loose = ":notes"

// Note is one Markdown or HTML file in a project's specs, research, artifacts
// or memory, or of no project.
type Note struct {
	Project string
	// Path is where the note is in its project, without a leading dot:
	// specs/auth/spec.md. That of a Loose one is below the notes folder.
	Path string
	// Area is the directory the note sits in below its folder, or "".
	Area    string
	Title   string
	Kind    Kind
	Changed time.Time
	// Text is the Markdown below the title. An HTML note has none.
	Text string
}

var (
	frontmatter = regexp.MustCompile(`(?s)^---\r?\n(.*?)\r?\n---[ \t]*(\r?\n|$)`)
	titleField  = regexp.MustCompile(`(?m)^title:[ \t]*(.+)$`)
	description = regexp.MustCompile(`(?m)^description:[ \t]*(.+)$`)
	htmlTitle   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	marks       = strings.NewReplacer("`", "", "**", "")
)

// Shows reports whether a note of no project may show the file at path below the notes
// folder, such as a picture: one that is not hidden, and not in a folder of left, which
// names those at the top that hold no such note. Some disks take App for app, so case makes
// no difference.
func Shows(path string, left []string) bool {
	parts := strings.Split(path, "/")
	out := func(folder string) bool { return strings.EqualFold(folder, parts[0]) }
	return !slices.ContainsFunc(parts, Hidden) && (len(parts) == 1 || !slices.ContainsFunc(left, out))
}

// IsNote reports whether the file at path, as in Note.Path, is a note.
func IsNote(path string) bool {
	folder, name, _ := strings.Cut(path, "/")
	switch {
	case folder == "backlog" || slices.Contains(shared.NoteLists, path):
		return false
	case strings.HasSuffix(name, ".md"):
		return true
	}
	return folder == "artifacts" && strings.HasSuffix(name, ".html")
}

// NewNote reads the note at path from its file's content.
func NewNote(project, path string, changed time.Time, content string) Note {
	parts := strings.Split(path, "/")
	file := parts[len(parts)-1]
	note := Note{Project: project, Path: path, Changed: changed}
	if len(parts) > 2 {
		note.Area = parts[1]
	}
	folder := parts[0]
	if project == Loose {
		// Its area is the folder it is in, unless that is the one new notes go to.
		folder, note.Area = Loose, ""
		if dir := strings.Join(parts[:len(parts)-1], "/"); dir != shared.LooseFolder {
			note.Area = dir
		}
	}
	switch folder {
	case Loose:
		note.Kind = Own
	case "specs":
		note.Kind = Spec
		if strings.Contains(path, "/tickets/") {
			note.Kind = Ticket
		}
	case "research":
		note.Kind = Research
	case shared.Memory:
		note.Kind = Remembered
	default:
		note.Kind = Page
	}

	if strings.HasSuffix(file, ".html") {
		if m := htmlTitle.FindStringSubmatch(content); m != nil {
			note.Title = strings.Join(strings.Fields(html.UnescapeString(m[1])), " ")
		}
	} else {
		// Some Windows editors start a file with a byte order mark.
		content = strings.TrimPrefix(content, "\ufeff")
		if m := frontmatter.FindStringSubmatch(content); m != nil {
			content = content[len(m[0]):]
			field := titleField
			if note.Kind == Remembered {
				field = description // A memory's own name is only a slug.
			}
			if t := field.FindStringSubmatch(m[1]); t != nil {
				note.Title = strings.Trim(strings.TrimSpace(t[1]), `"'`)
			}
		}
		note.Text = strings.TrimSpace(content)
		if heading, rest, ok := heading(note.Text); ok {
			named := marks.Replace(heading)
			if note.Title == "" {
				note.Title = named
			}
			// A note of no project may become an item, which must lose no line of it.
			if note.Kind != Own || note.Title == named {
				note.Text = rest
			}
		}
	}
	if note.Title == "" {
		note.Title = file
		if file == "spec.md" && note.Area != "" {
			note.Title = note.Area + " spec"
		}
		if note.Kind == Own {
			note.Title = strings.TrimSuffix(file, ".md")
		}
	}
	return note
}

// heading splits off the "# Title" line that text opens with.
func heading(text string) (title, rest string, ok bool) {
	line, rest, _ := strings.Cut(text, "\n")
	title, ok = strings.CutPrefix(line, "# ")
	return strings.TrimSpace(title), strings.TrimSpace(rest), ok
}
