package presentation

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	shared "github.com/apourman/qbs/cli/shared/presentation"
	notes "github.com/apourman/qbs/core/notes/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// The use cases behind qbs bring.
type (
	// LookAtOriginal says what bringing in a project copies.
	LookAtOriginal interface {
		Execute(making.LookAtOriginalInput) (workflows.LookedAtOriginal, error)
	}
	// BringInProject brings it in.
	BringInProject interface {
		Execute(workflows.BringInProjectInput) workflows.BroughtInProject
	}
)

// usage is how it is called.
const usage = "bring takes the project's folder, or the address of its repository, then a name for it if it is to have another, --with <path> for each file or folder to take that Git leaves out, --notes-from <folder> for each folder outside it to take as its notes, and --apply to start"

// Bring runs qbs bring args. The project goes beside the one that the directory cwd returns is in,
// or into that directory when it is in none.
func (c Commands) Bring(args []string, cwd func() (string, error), stdout io.Writer) error {
	var words, with, folders []string
	apply := false
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--apply":
			apply = true
		case arg == "--with" && i+1 < len(args):
			i++
			with = append(with, args[i])
		case arg == "--notes-from" && i+1 < len(args):
			i++
			folders = append(folders, args[i])
		case strings.HasPrefix(arg, "-"):
			return errors.New(usage)
		default:
			words = append(words, arg)
		}
	}
	if len(words) == 0 || len(words) > 2 {
		return errors.New(usage)
	}
	folder, err := cwd()
	if err != nil {
		return err
	}
	in := making.LookAtOriginalInput{From: words[0]}
	// A path from here is what a terminal gives, and an address has a colon in it.
	if _, err := os.Stat(filepath.Join(folder, in.From)); err == nil && !filepath.IsAbs(in.From) {
		in.From = filepath.Join(folder, in.From)
	}
	if len(words) == 2 {
		in.Name = words[1]
	}
	if root, err := c.FindProject.Execute(folder); err == nil {
		folder = filepath.Dir(root)
	}
	lookAtOriginal, bringInProject := c.Bringing(folder)
	found, err := lookAtOriginal.Execute(in)
	if err != nil {
		return err
	}
	if found.Name == "" { // there is nothing to show
		return errors.New(shared.Printable(found.Refusal))
	}
	paths, err := picked(found.Original.Ignored, with)
	if err != nil {
		return err
	}
	if folders, err = said(found.Notes.Pointed, folders); err != nil {
		return err
	}
	if _, err := io.WriteString(stdout, shown(found, paths, folders)); err != nil {
		return err
	}
	if found.Refusal != "" {
		return errors.New(shared.Printable(found.Refusal))
	}
	if !apply {
		_, err := fmt.Fprintf(stdout, "\nNothing was copied. Run the same with --apply to bring it in to %s.\n", shared.Printable(found.Folder))
		return err
	}
	return c.bring(bringInProject, workflows.BringInProjectInput{LookAtOriginalInput: in, Paths: paths, Folders: folders}, stdout)
}

// picked returns those of ignored that with names.
func picked(ignored []projects.Ignored, with []string) ([]string, error) {
	var paths []string
	for _, wanted := range with {
		wanted = strings.TrimSuffix(filepath.ToSlash(wanted), "/")
		found := false
		for _, one := range ignored {
			if strings.TrimSuffix(one.Path, "/") != wanted {
				continue
			}
			if one.Refusal != "" {
				return nil, errors.New(shared.Printable(one.Refusal))
			}
			found = true
			paths = append(paths, one.Path)
		}
		if !found {
			return nil, fmt.Errorf("Git leaves out nothing called %s there. Name one of those that qbs bring lists", shared.Printable(wanted))
		}
	}
	return paths, nil
}

// said returns those of pointed that folders says yes to.
func said(pointed []notes.PointedFolder, folders []string) ([]string, error) {
	var yes []string
	for _, wanted := range folders {
		i := slices.IndexFunc(pointed, func(one notes.PointedFolder) bool { return filepath.Clean(one.Folder) == filepath.Clean(wanted) })
		if i < 0 {
			return nil, fmt.Errorf("the project's files lead to no folder called %s. Name one of those that qbs bring lists", shared.Printable(wanted))
		}
		yes = append(yes, pointed[i].Folder)
	}
	return yes, nil
}

func (c Commands) bring(bringInProject BringInProject, in workflows.BringInProjectInput, stdout io.Writer) error {
	names := map[string]string{"code": "Code and history", "files": "What you picked", "notes": "Notes", "memories": "What Claude remembers"}
	fmt.Fprintln(stdout)
	var problem error
	in.Report = func(step workflows.Step) {
		switch step.State {
		case workflows.Done:
			fmt.Fprintf(stdout, "%s: %s\n", names[step.Name], shared.Printable(step.Text))
		case workflows.Failed:
			problem = fmt.Errorf("%s: %s What is done stays, and the same command goes on from there", names[step.Name], shared.Printable(step.Text))
		}
	}
	done := bringInProject.Execute(in)
	if done.Refusal != "" {
		return errors.New(shared.Printable(done.Refusal))
	}
	if problem != nil {
		return problem
	}
	var said strings.Builder
	for _, branch := range done.Code.Updated {
		fmt.Fprintf(&said, "%s has %s from the code server that the folder did not have.\n", shared.Printable(branch.Name), counted(branch.Behind, "commit"))
	}
	for _, branch := range done.Code.Apart {
		fmt.Fprintf(&said, "%s is as in the folder, with %s that the code server lacks. The server has %s that it lacks, as origin/%[1]s.\n", shared.Printable(branch.Name), counted(branch.Ahead, "commit"), counted(branch.Behind, "commit"))
	}
	if n := done.Code.Texts; n > 0 {
		fmt.Fprintf(&said, "Windows made %s in the code a small text file, since it lets only some users make links. Git keeps them as links.\n", counted(n, "link"))
	}
	if note := projects.SmallNote(done.Code.Small); note != "" {
		fmt.Fprintln(&said, note)
	}
	for _, link := range done.Left {
		fmt.Fprintf(&said, "Not made here: %s\n", shared.Printable(link))
	}
	for _, folder := range done.Stayed {
		fmt.Fprintf(&said, "Not taken as its notes, since it is outside the project: %s\n", shared.Printable(folder))
	}
	switch code := done.Code; {
	case code.Problem != "":
		fmt.Fprintf(&said, "Git cannot reach its code server from here yet. %s\n", shared.Printable(code.Problem))
	case code.Server != "":
		fmt.Fprintf(&said, "Git reaches it on %s from here.\n", shared.Printable(code.Server))
	}
	_, err := fmt.Fprintf(stdout, "%s%s is one of your projects now. Nothing changed in the original.\n", said.String(), shared.Printable(done.Name))
	return err
}

// shown says what would be copied and what stays.
func shown(found workflows.LookedAtOriginal, paths, folders []string) string {
	var said strings.Builder
	say := func(format string, args ...any) { fmt.Fprintf(&said, format+"\n", args...) }
	list := func(names []string, few int) {
		for i, name := range names {
			if i == few {
				say("    and %d more", len(names)-few)
				break
			}
			say("    %s", shared.Printable(name))
		}
	}
	code, kept := found.Original, found.Notes
	say("%s\n\nComes along:", shared.Printable(found.Source.String()))
	if found.Source.Address != "" {
		say("  Its code and whole history, from the code server")
		return said.String()
	}
	say("  Its code with %s and the whole history", counted(len(code.Branches), "branch"))
	say("  %s of notes, %s", counted(kept.Files-kept.Kinds["memory"], "file"), shared.Size(kept.Bytes))
	if n := kept.Kinds["memory"]; n > 0 {
		say("  %s that Claude remembers", counted(n, "file"))
		if len(kept.Others) > 0 {
			say("    Claude has that folder for %s too, so some of it can be theirs.", shared.Printable(strings.Join(kept.Others, ", ")))
		}
	}
	for _, path := range paths {
		say("  %s, which Git leaves out", shared.Printable(path))
	}
	for _, folder := range folders {
		say("  All that is in %s, as its notes", shared.Printable(folder))
	}
	var outside []string
	for _, one := range kept.Pointed {
		if !slices.Contains(folders, one.Folder) {
			outside = append(outside, one.Folder)
		}
	}
	if len(outside) > 0 {
		say("\nThe project's own files lead to folders outside it, which are not taken as its notes:")
		for _, folder := range outside {
			say("    %s", shared.Printable(folder))
		}
		say("  To take one that holds this project's notes: --notes-from <folder>")
	}
	switch {
	case code.Server.Problem != "":
		say("\nThe folder may be behind, since its code server could not be asked. %s", shared.Printable(code.Server.Problem))
	default:
		for _, branch := range code.Branches {
			if branch.FromServer() {
				say("\nThe folder is behind its code server: %s has %s there that the folder lacks. qbs takes the server's.", shared.Printable(branch.Name), newer(branch))
			}
			if branch.Apart() {
				say("\nBoth the folder and the code server have commits of their own on %s: the folder %d, the server %s. qbs takes the folder's, and keeps the server's as origin/%[1]s.", shared.Printable(branch.Name), branch.Ahead, newer(branch))
			}
		}
	}
	if kept.Working {
		say("\nA session seems to work in this project now. Best wait until it is done.")
	}
	stays := code.Behind
	say("\nStays there:")
	before := said.Len()
	if n := len(stays.Unsaved); n > 0 {
		say("  Unsaved work, %s that no commit has:", counted(n, "file"))
		list(stays.Unsaved, 10)
	}
	if stays.Stashes > 0 {
		say("  %s", counted(stays.Stashes, "stash"))
	}
	if stays.Loose > 0 {
		say("  %s that no branch has", counted(stays.Loose, "commit"))
	}
	for _, tree := range stays.Trees {
		on := "on no branch"
		if tree.Branch != "" {
			on = "whose branch " + tree.Branch + " comes along"
		}
		if tree.Unsaved > 0 {
			on += ", with " + counted(tree.Unsaved, "file") + " of unsaved work"
		}
		if tree.Loose > 0 {
			on += ", with " + counted(tree.Loose, "commit") + " that no branch has"
		}
		say("  Worktree %s, %s", shared.Printable(tree.Folder), shared.Printable(on))
	}
	if len(stays.Hooks) > 0 {
		say("  Programs that Git runs there: %s", shared.Printable(strings.Join(stays.Hooks, ", ")))
	}
	if len(stays.Settings) > 0 {
		say("  Its own Git settings: %s", shared.Printable(strings.Join(stays.Settings, ", ")))
	}
	if len(code.Modules) > 0 {
		say("  Other repositories in it. Get them with git submodule update --init: %s", shared.Printable(strings.Join(code.Modules, ", ")))
	}
	if len(kept.LeadOut) > 0 {
		say("  Links among the notes that lead elsewhere:")
		list(kept.LeadOut, 10)
	}
	if kept.ForAll || kept.Unseen {
		say("  What Claude remembers, which it keeps in a folder that is not only this project's")
	}
	if said.Len() == before {
		say("  Nothing but what Git leaves out")
	}
	left := map[projects.IgnoredKind][]string{}
	for _, one := range code.Ignored {
		if !slices.Contains(paths, one.Path) {
			left[one.Kind] = append(left[one.Kind], fmt.Sprintf("%s, %s", one.Path, shared.Size(one.Bytes)))
		}
	}
	for _, kind := range []struct {
		kind  projects.IgnoredKind
		title string
	}{
		{projects.IsSettings, "Settings that Git leaves out, which can hold a password. The project may need them:"},
		{projects.IsOther, "Other files that Git leaves out. Look whether the project needs them:"},
		{projects.IsMade, "What a build or tool makes again:"},
	} {
		if names := left[kind.kind]; len(names) > 0 {
			say("\n  %s", kind.title)
			// One is taken by its name, so each that may be needed is named.
			few := len(names)
			if kind.kind == projects.IsMade {
				few = 10
			}
			list(names, few)
		}
	}
	if len(left[projects.IsSettings])+len(left[projects.IsOther]) > 0 {
		say("\n  To take one of these too: --with <path>")
	}
	return said.String()
}

// newer says how many commits the server has that the folder lacks.
func newer(branch projects.Branch) string {
	if branch.Newer {
		return "newer commits"
	}
	return counted(branch.Behind, "commit")
}

func counted(n int, of string) string {
	switch {
	case n == 1:
		return "1 " + of
	case strings.HasSuffix(of, "h"):
		return fmt.Sprintf("%d %ses", n, of)
	}
	return fmt.Sprintf("%d %ss", n, of)
}
