// Package usecases holds what the user does on the Overview page.
package usecases

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// Overview is all work and notes, without their text.
type Overview struct {
	// Projects are those with any item or note.
	Projects []Listed
	// Empty are those with none whose notes have a home, such as one just brought in. Empty
	// folders beside the code make no project.
	Empty []Listed
	// Removed names the projects the user took off the list. Nothing else here is theirs.
	Removed []string
	// Items are newest first.
	Items []overview.Item
	// Notes are latest changed first.
	Notes []overview.Note
	// Loose are the notes of no project, latest changed first.
	Loose []overview.Note
	// Saved is the last automatic save of each folder of notes that has a report of one.
	Saved []overview.Saved
	// Problem names what could not be read, or is nil.
	Problem error
}

// Listed is a project with what is known about it.
type Listed struct {
	overview.Project
	overview.Profile
}

// ShowOverviewUseCase lists every project's work and notes.
type ShowOverviewUseCase struct {
	store  overview.Store
	work   overview.Work
	saving overview.Saving
}

// NewShowOverviewUseCase returns the use case over store, work and
// saving.
func NewShowOverviewUseCase(store overview.Store, work overview.Work, saving overview.Saving) ShowOverviewUseCase {
	return ShowOverviewUseCase{store, work, saving}
}

// Execute reads everything it can and reports the rest in Problem.
func (u ShowOverviewUseCase) Execute() (Overview, error) {
	projects, err := u.store.Projects()
	if err != nil {
		return Overview{}, err
	}
	var all Overview
	for _, project := range projects {
		if project.Removed {
			all.Removed = append(all.Removed, project.Name)
			continue
		}
		items, notes, problem := read(u.store, u.work, project)
		all.Problem = errors.Join(all.Problem, problem)
		if len(items) == 0 && len(notes) == 0 && problem == nil {
			if project.Apart {
				all.Empty = append(all.Empty, Listed{project, u.store.Profile(project)})
			}
			continue
		}
		all.Projects = append(all.Projects, Listed{project, u.store.Profile(project)})
		for _, item := range items {
			item.Text = ""
			all.Items = append(all.Items, item)
		}
		for _, note := range notes {
			if note.Kind != overview.Ticket {
				note.Text = ""
				all.Notes = append(all.Notes, note)
			}
		}
	}
	_, loose, problem := read(u.store, u.work, overview.Project{Name: overview.Loose})
	all.Problem = errors.Join(all.Problem, problem)
	for _, note := range loose {
		note.Text = ""
		all.Loose = append(all.Loose, note)
	}
	slices.SortStableFunc(all.Items, newest)
	slices.SortStableFunc(all.Notes, latest)
	slices.SortStableFunc(all.Loose, latest)
	all.Saved = u.saving.Saved()
	for i, saved := range all.Saved {
		all.Saved[i].Old = saved.OldAt(time.Now())
	}
	return all, nil
}

// read returns project's items and notes, with an error for what it could not
// read of them.
func read(store overview.Store, work overview.Work, project overview.Project) ([]overview.Item, []overview.Note, error) {
	items, itemsErr := work.Items(project)
	notes, notesErr := store.Notes(project)
	err := errors.Join(itemsErr, notesErr)
	if err != nil { // Home shows a line for each file, so each line names the project
		prefix := project.Name + ": "
		if project.Name == overview.Loose {
			prefix = "Your notes: "
		}
		err = errors.New(prefix + strings.ReplaceAll(err.Error(), "\n", "\n"+prefix))
	}
	return items, notes, err
}

func newest(a, b overview.Item) int {
	return cmp.Or(cmp.Compare(b.Created, a.Created), cmp.Compare(a.Project, b.Project), cmp.Compare(b.ID, a.ID))
}

func latest(a, b overview.Note) int {
	return cmp.Or(b.Changed.Compare(a.Changed), cmp.Compare(a.Project+a.Path, b.Project+b.Path))
}
