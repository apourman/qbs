// Package usecases holds the use case that reports what coding agents used.
package usecases

import (
	"cmp"
	"slices"
	"time"

	usage "github.com/apourman/qbs/core/usage/domain"
)

// ReportUsageInput says how many times 24 hours to look back.
type ReportUsageInput struct{ Days int }

// Row is what one agent used on one project through one model.
type Row struct {
	Project string
	Agent   usage.Agent
	Model   string
	Tokens  usage.Tokens
}

// ReportUsageUseCase adds up the tokens by project, agent and model.
type ReportUsageUseCase struct{ logs usage.Logs }

// NewReportUsageUseCase returns the use case for the usage in logs.
func NewReportUsageUseCase(logs usage.Logs) ReportUsageUseCase { return ReportUsageUseCase{logs} }

// Execute returns the rows, the one with the most tokens first.
func (u ReportUsageUseCase) Execute(input ReportUsageInput) ([]Row, error) {
	// In UTC every day has 24 hours.
	entries, err := u.logs.Entries(time.Now().UTC().AddDate(0, 0, -input.Days))
	if err != nil {
		return nil, err
	}
	counted, projects, sums := map[string]bool{}, map[string]string{}, map[Row]usage.Tokens{}
	for _, entry := range entries {
		if !entry.Counts() || counted[entry.ID] {
			continue
		}
		if entry.ID != "" {
			counted[entry.ID] = true
		}
		project, known := projects[entry.Folder]
		if !known {
			project = u.logs.Project(entry.Folder)
			projects[entry.Folder] = project
		}
		key := Row{Project: project, Agent: entry.Agent, Model: entry.Model}
		sums[key] = sums[key].Plus(entry.Tokens)
	}
	rows := make([]Row, 0, len(sums))
	for row, tokens := range sums {
		row.Tokens = tokens
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b Row) int {
		return cmp.Or(cmp.Compare(b.Tokens.Total(), a.Tokens.Total()), cmp.Compare(a.Project, b.Project), cmp.Compare(a.Agent, b.Agent), cmp.Compare(a.Model, b.Model))
	})
	return rows, nil
}
