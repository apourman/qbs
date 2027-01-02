package presentation

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	shared "github.com/apourman/qbs/cli/shared/presentation"
	notes "github.com/apourman/qbs/core/notes/domain"
	moving "github.com/apourman/qbs/core/notes/usecases"
	domain "github.com/apourman/qbs/core/shared/domain"
)

// The use cases behind qbs notes move. Each takes the folder of the project's code.
type (
	// ShowMove says what moving the notes would do.
	ShowMove interface {
		Execute(project string) (moving.ShownMove, error)
	}
	// MoveNotes moves them to the notes folder.
	MoveNotes interface {
		Execute(project string) (moving.MovedNotes, error)
	}
	// MoveNotesBack has the project use its old folder again.
	MoveNotesBack interface {
		Execute(project string) (moving.MovedBack, error)
	}
	// LetOldNotesGo deletes the old folder.
	LetOldNotesGo interface {
		Execute(moving.LetOldNotesGoInput) (moving.LetGo, error)
	}
)

// move runs qbs notes move args from the directory cwd returns.
func (c Commands) move(args []string, cwd func() (string, error), stdout io.Writer) error {
	var does func(string) (string, error)
	if len(args) > 0 && args[0] == domain.Memory {
		does = c.Memories.does(strings.Join(args[1:], " "))
	} else {
		does = map[string]func(string) (string, error){"": c.show, "--apply": c.moves(stdout), "--back": c.back, "--delete-old": c.deleteOld(false), "--delete-old --with-missing": c.deleteOld(true)}[strings.Join(args, " ")]
	}
	if does == nil {
		return errors.New("notes move accepts only one of --apply, --back and --delete-old, the last also with --with-missing, and memory before it for what Claude remembers")
	}
	dir, err := cwd()
	if err != nil {
		return err
	}
	root, err := c.FindProject.Execute(dir)
	if err != nil {
		return err
	}
	said, err := does(root)
	_, wrote := fmt.Fprint(stdout, said)
	return errors.Join(err, wrote)
}

func (c Commands) show(project string) (string, error) {
	found, err := c.ShowMove.Execute(project)
	if err != nil {
		return "", err
	}
	var said strings.Builder
	say := func(format string, args ...any) { fmt.Fprintf(&said, format+"\n", args...) }
	where := func() { said.WriteString(besides(found)) }
	switch {
	case found.Refusal != "":
		return "", refused(found.Refusal)
	case found.State == notes.NoNotes:
		return "", fmt.Errorf("no notes for %s; run qbs init first", project)
	case found.State == notes.InNotes:
		say("The notes are in the notes folder already: %s", shared.Printable(found.Home))
	case found.State == notes.OldKept:
		say("The notes are in %s. The old ones are still there too, %s:", shared.Printable(found.Home), amount(found))
		where()
		if len(found.Changed) > 0 {
			say("\nWritten there since the move. Your notes get it, beside what is there, before the old ones are deleted:")
			for _, path := range found.Changed {
				say("  %s", shared.Printable(path))
			}
		}
		if len(found.Missing) > 0 {
			say("\nNot in the notes folder any more. Deleting the old folder with --with-missing deletes them for good:")
			for _, path := range found.Missing {
				say("  %s", shared.Printable(path))
			}
		}
		say("\nWhile they are there, an agent with a qbs from before this, or with none, still uses them.")
		say("To use the old folder again: qbs notes move --back")
		say("To delete it: qbs notes move --delete-old")
	default:
		said.WriteString(what(found))
		say("\nNothing was moved. Run qbs notes move --apply to move them. The old folder stays until you delete it.")
	}
	return said.String(), nil
}

// besides lists the folders beside the code.
func besides(found moving.ShownMove) string {
	list := ""
	for _, folder := range found.Beside {
		list += "  " + shared.Printable(folder)
		if at := found.Links[folder]; at != "" {
			list += ", a link to " + shared.Printable(at)
		}
		list += "\n"
	}
	return list
}

// what says what a move is about.
func what(found moving.ShownMove) string {
	var said strings.Builder
	say := func(format string, args ...any) { fmt.Fprintf(&said, format+"\n", args...) }
	if found.CutOff {
		say("An earlier move was not finished. The notes are where they were, and it can start again.\n")
	}
	say("To copy to %s, %s:", shared.Printable(found.Home), amount(found))
	said.WriteString(besides(found))
	if found.Here > 0 {
		say("%s there already, by a link.", files(found.Here, "is", "are"))
	}
	if found.Tracked > 0 {
		say("Git keeps %s of these in the project. Once the old folder is deleted, Git shows them as deleted until that is committed.", files(found.Tracked, "", ""))
	}
	if found.Working {
		say("\nA session seems to work in this project now: something was written %s. Best wait until it is done.", ago(time.Since(found.Last)))
	}
	return said.String()
}

// moves returns what moves the notes, once it has said to stdout what that is about.
func (c Commands) moves(stdout io.Writer) func(string) (string, error) {
	return func(project string) (string, error) {
		found, err := c.ShowMove.Execute(project)
		if err != nil {
			return "", err
		}
		if found.State == notes.WithCode && found.Refusal == "" {
			if _, err := fmt.Fprintln(stdout, what(found)); err != nil {
				return "", err
			}
		}
		return c.apply(project)
	}
}

func (c Commands) apply(project string) (string, error) {
	moved, err := c.MoveNotes.Execute(project)
	if err != nil || moved.Refusal != "" {
		return "", errors.Join(err, refused(moved.Refusal))
	}
	links := ""
	if moved.Relinked > 0 {
		links = fmt.Sprintf(" but for links in %s, which lead to the new place now", files(moved.Relinked, "", ""))
	}
	said := fmt.Sprintf("Compared %s, dates included: all are the same%s.\nThe notes are now in %s\n", files(moved.Compared, "", ""), links, shared.Printable(moved.Home))
	if moved.Here > 0 {
		said += files(moved.Here, "was", "were") + " there already.\n"
	}
	return said + "\nThe old folder is still there, and an agent with a qbs from before this, or with none, still uses it.\nTo use it again: qbs notes move --back\nTo delete it: qbs notes move --delete-old\n", nil
}

func (c Commands) back(project string) (string, error) {
	back, err := c.MoveNotesBack.Execute(project)
	if err != nil || back.Refusal != "" {
		return "", errors.Join(err, refused(back.Refusal))
	}
	said := "The project uses its old folder again.\n"
	if back.Brought > 0 {
		said += files(back.Brought, "", "") + " written since the move came along.\n"
	}
	if len(back.Left) > 0 {
		said += "Still in the notes folder, since something wrote there just now: " + shared.Printable(strings.Join(back.Left, ", ")) + "\n"
	}
	return said, nil
}

// deleteOld returns what deletes the old notes, also those that are missing in the notes folder.
func (c Commands) deleteOld(missing bool) func(string) (string, error) {
	return func(project string) (string, error) {
		return deleted(c.LetOldNotesGo, "qbs notes move", moving.LetOldNotesGoInput{Project: project, AllMissing: missing})
	}
}

// deleted has letGo delete an old folder, for the command that shows it.
func deleted(letGo LetOldNotesGo, command string, in moving.LetOldNotesGoInput) (string, error) {
	gone, err := letGo.Execute(in)
	if err != nil {
		return "", err
	}
	if gone.Refusal != "" {
		if len(gone.Missing) > 0 {
			gone.Refusal += fmt.Sprintf(" See them all with %s, and delete them too with %s --delete-old --with-missing", command, command)
		}
		return "", refused(gone.Refusal)
	}
	said := fmt.Sprintf("The old folder is deleted, with %s.\n", files(gone.Deleted, "", ""))
	if gone.Brought > 0 {
		said += files(gone.Brought, "", "") + " written there since the move came to the notes folder first.\n"
	}
	return said, nil
}

func refused(refusal string) error {
	if refusal == "" {
		return nil
	}
	return errors.New(shared.Printable(refusal))
}

func amount(found moving.ShownMove) string {
	return files(found.Files, "", "") + ", " + shared.Size(found.Bytes)
}

// files counts files, with one or more after it as their number asks.
func files(count int, one, more string) string {
	said := fmt.Sprintf("%d files %s", count, more)
	if count == 1 {
		said = "1 file " + one
	}
	return strings.TrimSpace(said)
}

func ago(since time.Duration) string {
	if since < time.Minute {
		return "less than a minute ago"
	}
	if minutes := int(since.Minutes()); minutes > 1 {
		return fmt.Sprintf("%d minutes ago", minutes)
	}
	return "a minute ago"
}
