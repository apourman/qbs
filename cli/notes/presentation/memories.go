package presentation

import (
	"errors"
	"fmt"
	"strings"
	"time"

	shared "github.com/apourman/qbs/cli/shared/presentation"
	notes "github.com/apourman/qbs/core/notes/domain"
	moving "github.com/apourman/qbs/core/notes/usecases"
)

// The use cases behind qbs notes move memory. Each takes the folder of the project's code.
type (
	// ShowMemories says where Claude keeps what it remembers, and what a change would do.
	ShowMemories interface {
		Execute(project string) (moving.ShownMemories, error)
	}
	// KeepMemories has Claude keep it with the project's notes.
	KeepMemories interface {
		Execute(project string) (moving.KeptMemories, error)
	}
	// UseOldMemories puts Claude's settings back.
	UseOldMemories interface {
		Execute(project string) (moving.OldMemories, error)
	}
	// LetOldMemoriesGo deletes the folder they were copied from.
	LetOldMemoriesGo interface {
		Execute(moving.LetOldMemoriesGoInput) (moving.LetGo, error)
	}
)

// Memories runs qbs notes move memory.
type Memories struct {
	ShowMemories     ShowMemories
	KeepMemories     KeepMemories
	UseOldMemories   UseOldMemories
	LetOldMemoriesGo LetOldMemoriesGo
}

const moveMemory = "qbs notes move memory"

func (m Memories) does(args string) func(string) (string, error) {
	return map[string]func(string) (string, error){
		"": m.show, "--apply": m.keep, "--back": m.back,
		"--delete-old": m.deleteOld(false), "--delete-old --with-missing": m.deleteOld(true),
	}[args]
}

func (m Memories) show(project string) (string, error) {
	found, err := m.ShowMemories.Execute(project)
	if err != nil {
		return "", err
	}
	var said strings.Builder
	say := func(format string, args ...any) { fmt.Fprintf(&said, format+"\n", args...) }
	held := files(found.Files, "", "") + ", " + shared.Size(found.Bytes)
	if found.State == notes.WithNotes {
		say("Claude keeps what it remembers about this project with its notes: %s", shared.Printable(found.Home))
		if len(found.Others) > 0 {
			say("Claude has the old folder for %s too, so what is in it can be theirs. qbs never deletes it.", folders(found.Others))
		}
		if found.Old != "" {
			say("The old ones are still there too, %s: %s", held, shared.Printable(found.Old))
		}
		for _, list := range []struct {
			title string
			paths []string
		}{
			{"Written there since. Your notes get it with " + moveMemory + " --apply, or before the old ones are deleted:", found.Changed},
			{"Not with the notes any more. Deleting the old ones with --with-missing deletes these for good:", found.Missing},
		} {
			if len(list.paths) > 0 {
				say("\n%s", list.title)
				for _, path := range list.paths {
					say("  %s", shared.Printable(path))
				}
			}
		}
	} else if !found.Unseen {
		say("Claude keeps what it remembers about this project in %s, %s.", shared.Printable(found.Now), held)
		if found.ForAll {
			say("That is one folder for all your projects. qbs would copy all of it, and never delete it.")
		}
		if len(found.Others) > 0 {
			say("Claude has that folder for %s too, so what is in it can be theirs. qbs would copy all of it, and never delete it.", folders(found.Others))
		}
	}
	switch {
	case found.Refusal != "":
		return said.String(), refused(found.Refusal)
	case found.State == notes.NoPlace:
		say("To keep it with the notes, move those to the notes folder first: qbs notes move")
		return said.String(), nil
	case found.State == notes.InOwnFolder && found.Linked:
		say("That is a link to %s. Claude reads through it, but may refuse to write.", shared.Printable(found.Home))
	case found.State == notes.InOwnFolder:
		say("To copy to %s", shared.Printable(found.Home))
	}
	if len(found.Settings) > 0 {
		say("\nWhat changes, so that Claude %s:", map[bool]string{true: "does so in every worktree", false: "uses that folder"}[found.State == notes.WithNotes])
		said.WriteString(lines(found.Settings))
	}
	if found.Working && found.State == notes.InOwnFolder {
		say("\nA session seems to work in this project now: something was written %s. It goes on using the old folder until it ends.", ago(time.Since(found.Last)))
	}
	if found.State == notes.InOwnFolder {
		say("\nNothing was changed. Run %s --apply to do it. The old folder stays until you delete it.", moveMemory)
		return said.String(), nil
	}
	if len(found.Settings) > 0 {
		say("Run %s --apply to do it.", moveMemory)
	}
	if found.Back {
		say("\nTo put Claude's settings back and use the old folder again: %s --back", moveMemory)
	}
	if found.Old != "" && len(found.Others) == 0 {
		say("To delete the old ones: %s --delete-old", moveMemory)
	}
	return said.String(), nil
}

// folders names the folders of code dirs.
func folders(dirs []string) string { return shared.Printable(strings.Join(dirs, ", ")) }

// lines lists what goes in which file.
func lines(settings []notes.Setting) string {
	list := ""
	for _, setting := range settings {
		list += "  " + shared.Printable(setting.File)
		if setting.New {
			list += ", a new file"
		}
		if setting.ForGit {
			list += ", so that Git leaves that file out of the project"
		}
		list += "\n    " + shared.Printable(setting.Line) + "\n"
		if setting.Was != "" {
			list += "    in the place of " + shared.Printable(setting.Was) + "\n"
		}
	}
	return list
}

func (m Memories) keep(project string) (string, error) {
	kept, err := m.KeepMemories.Execute(project)
	if err != nil || kept.Refusal != "" {
		return "", errors.Join(err, refused(kept.Refusal))
	}
	said := fmt.Sprintf("Claude keeps what it remembers about this project with its notes now: %s\n", shared.Printable(kept.Home))
	if kept.Compared > 0 {
		said += fmt.Sprintf("Copied and compared: %s.\n", files(kept.Compared, "", ""))
	}
	if len(kept.Others) > 0 {
		said += "Claude has the old folder for " + folders(kept.Others) + " too, so some of these can be theirs. qbs never deletes it.\n"
	}
	if len(kept.Settings) > 0 {
		said += "Changed:\n" + lines(kept.Settings)
	}
	return said + "\nA session that runs now goes on using the old folder until it ends.\nTo put everything back: " + moveMemory + " --back\n", nil
}

func (m Memories) back(project string) (string, error) {
	back, err := m.UseOldMemories.Execute(project)
	if err != nil || back.Refusal != "" {
		return "", errors.Join(err, refused(back.Refusal))
	}
	said := fmt.Sprintf("Claude's settings are as they were. It keeps what it remembers in %s again.\n", shared.Printable(back.Now))
	if back.Brought > 0 {
		said += files(back.Brought, "", "") + " written since came along.\n"
	}
	if len(back.Left) > 0 {
		said += "Still with the notes, since something wrote there just now: " + shared.Printable(strings.Join(back.Left, ", ")) + "\n"
	}
	if len(back.Others) > 0 {
		said += "Left as they are, since they name another folder by now: " + shared.Printable(strings.Join(back.Others, ", ")) + "\n"
	}
	return said, nil
}

func (m Memories) deleteOld(missing bool) func(string) (string, error) {
	return func(project string) (string, error) {
		return deleted(asNotes{letOldMemoriesGo: m.LetOldMemoriesGo}, moveMemory, moving.LetOldNotesGoInput{Project: project, AllMissing: missing})
	}
}

// asNotes has deleted say how deleting the old memories went, as it does for notes.
type asNotes struct{ letOldMemoriesGo LetOldMemoriesGo }

func (a asNotes) Execute(in moving.LetOldNotesGoInput) (moving.LetGo, error) {
	return a.letOldMemoriesGo.Execute(moving.LetOldMemoriesGoInput(in))
}
