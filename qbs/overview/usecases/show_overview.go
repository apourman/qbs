// Package usecases holds what the user does on the Overview page.
package usecases

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	overview "github.com/apourman/qbs/qbs/overview/domain"
)

// Overview is all work and notes, without their text.
type Overview struct {
	// Projects are those with any item or note.
	Projects []overview.Project
	// Items are newest first. One in progress has an excerpt as its Text.
	Items []overview.Item
	// Notes are latest changed first.
	Notes []overview.Note
	// Problem names what could not be read, or is nil.
	Problem error
}

// ShowOverviewUseCase lists every project's work and notes.
type ShowOverviewUseCase struct {
	store overview.Store
	work  overview.Work
}

// NewShowOverviewUseCase returns the use case over store and work.
func NewShowOverviewUseCase(store overview.Store, work overview.Work) ShowOverviewUseCase {
	return ShowOverviewUseCase{store, work}
}

// Execute reads everything it can and reports the rest in Problem.
func (u ShowOverviewUseCase) Execute() (Overview, error) {
	projects, err := u.store.Projects()
	if err != nil {
		return Overview{}, err
	}
	var all Overview
	for _, project := range projects {
		items, notes, problem := read(u.store, u.work, project)
		all.Problem = errors.Join(all.Problem, problem)
		if len(items) == 0 && len(notes) == 0 && problem == nil {
			continue
		}
		all.Projects = append(all.Projects, project)
		for _, item := range items {
			if item.Status == "doing" {
				item.Text = overview.Excerpt(item.Text)
			} else {
				item.Text = ""
			}
			all.Items = append(all.Items, item)
		}
		for _, note := range notes {
			if note.Kind != overview.Ticket {
				note.Text = ""
				all.Notes = append(all.Notes, note)
			}
		}
	}
	slices.SortStableFunc(all.Items, newest)
	slices.SortStableFunc(all.Notes, latest)
	return all, nil
}

// read returns project's items and notes, with an error for what it could not
// read of them.
func read(store overview.Store, work overview.Work, project overview.Project) ([]overview.Item, []overview.Note, error) {
	items, itemsErr := work.Items(project)
	notes, notesErr := store.Notes(project)
	err := errors.Join(itemsErr, notesErr)
	if err != nil {
		err = fmt.Errorf("%s: %w", project.Name, err)
	}
	return items, notes, err
}

func newest(a, b overview.Item) int {
	return cmp.Or(cmp.Compare(b.Created, a.Created), cmp.Compare(a.Project, b.Project), cmp.Compare(b.ID, a.ID))
}

func latest(a, b overview.Note) int {
	return cmp.Or(b.Changed.Compare(a.Changed), cmp.Compare(a.Project+a.Path, b.Project+b.Path))
}
