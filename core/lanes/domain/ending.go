package domain

import (
	"regexp"
	"strings"
	"time"
)

// pictures begin like this in Markdown.
var pictures = regexp.MustCompile(`!+\[`)

// WithoutPictures makes each picture in text that an AI wrote a link. A page shows an item's pictures,
// which the browser would fetch from wherever they are said to be.
func WithoutPictures(text string) string {
	return pictures.ReplaceAllString(strings.ReplaceAll(text, "\r", ""), "[")
}

// Ending is what the backlog item of w says at its end once its work is in the project: what was
// done, and what is left for the user. What the worker says of it is a quotation, so that it cannot
// pass for qbs.
func (w *Worker) Ending(now time.Time) string {
	said := "## Built by a worker (" + now.Format(time.DateOnly) + ")\n\n> " + strings.ReplaceAll(strings.TrimSpace(w.Report.Summary), "\n", "\n> ") +
		"\n\nIt is in the project, on the branch " + w.Brought.Branch + " (" + w.Brought.Commit[:min(len(w.Brought.Commit), 8)] + ")."
	if w.WaitsForCheck() {
		said += " It is not done yet." + bullets("Waiting for your check, since no sandbox can", w.Report.Left)
	} else {
		said += " Nothing is left to check."
	}
	return WithoutPictures(said + bullets("For you to judge", w.Report.Look) + bullets("What the worker checked", w.Report.Checked))
}

func bullets(title string, list []string) string {
	if len(list) == 0 {
		return ""
	}
	said := "\n\n" + title + ":\n"
	for _, one := range list {
		said += "\n- " + strings.Join(strings.Fields(one), " ")
	}
	return said
}
