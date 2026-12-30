package usecases

import (
	"slices"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// Found is what a search matched, best first. Each Text is the part around the
// match.
type Found struct {
	Items []overview.Item
	Notes []overview.Note
}

// SearchEverythingUseCase searches the work and notes of every project on the list, and
// the notes of none.
type SearchEverythingUseCase struct {
	store overview.Store
	work  overview.Work
}

// NewSearchEverythingUseCase returns the use case over store and work.
func NewSearchEverythingUseCase(store overview.Store, work overview.Work) SearchEverythingUseCase {
	return SearchEverythingUseCase{store, work}
}

// Execute returns what holds every word of query. Unfinished work comes before
// finished work, and legacy tickets come last; within those, a match in the
// title comes first. What cannot be read is left out: the page that searches
// already reports it.
//
// ponytail: reads every file on each search, about 9 MB for 900 notes; keep an
// index if that stops feeling instant.
func (u SearchEverythingUseCase) Execute(query string) (Found, error) {
	projects, err := u.store.Projects()
	if err != nil {
		return Found{}, err
	}
	var items [4][]overview.Item
	var notes [4][]overview.Note
	for _, project := range append(projects, overview.Project{Name: overview.Loose}) {
		if project.Removed {
			continue
		}
		work, papers, _ := read(u.store, u.work, project)
		for _, item := range work {
			snippet, inTitle, ok := overview.Match(query, item.Title, project.Name+" "+item.ID+" "+item.Area, item.Text)
			if ok {
				item.Text = snippet
				at := rank(item.Finished(), inTitle)
				items[at] = append(items[at], item)
			}
		}
		for _, note := range papers {
			about := project.Name + " " + note.Path
			if project.Name == overview.Loose {
				about = note.Path // or every one of them would match "notes"
			}
			snippet, inTitle, ok := overview.Match(query, note.Title, about, note.Text)
			if ok {
				note.Text = snippet
				at := rank(note.Kind == overview.Ticket, inTitle)
				notes[at] = append(notes[at], note)
			}
		}
	}
	for i := range items {
		slices.SortStableFunc(items[i], newest)
		slices.SortStableFunc(notes[i], latest)
	}
	return Found{Items: slices.Concat(items[:]...), Notes: slices.Concat(notes[:]...)}, nil
}

func rank(old, inTitle bool) int {
	at := 0
	if old {
		at += 2
	}
	if !inTitle {
		at++
	}
	return at
}
