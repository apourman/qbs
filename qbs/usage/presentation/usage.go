// Package presentation runs qbs usage.
package presentation

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	domain "github.com/apourman/qbs/qbs/usage/domain"
	usage "github.com/apourman/qbs/qbs/usage/usecases"
)

// ReportUsage is the use case this command calls.
type ReportUsage interface {
	Execute(usage.ReportUsageInput) ([]usage.Row, error)
}

// Commands runs qbs usage.
type Commands struct{ ReportUsage ReportUsage }

// Usage runs qbs usage args: it prints the tokens used by project, agent and
// model, the most first, and their total. When reading takes long, it says so on
// stderr.
func (c Commands) Usage(args []string, stdout, stderr io.Writer) error {
	days := 7
	if len(args) > 0 {
		var err error
		if len(args) == 2 && args[0] == "--days" {
			days, err = strconv.Atoi(args[1])
		}
		if len(args) != 2 || args[0] != "--days" || err != nil || days < 1 || days > 36500 {
			return errors.New("usage accepts only --days and a number from 1 to 36500")
		}
	}
	slow := time.AfterFunc(2*time.Second, func() { fmt.Fprintln(stderr, "Reading the logs. This can take a while.") })
	defer slow.Stop()
	rows, err := c.ReportUsage.Execute(usage.ReportUsageInput{Days: days})
	if err != nil {
		return err
	}
	period := fmt.Sprintf("Last %d days", days)
	if days == 1 {
		period = "Last 24 hours"
	}
	if _, err := fmt.Fprintf(stdout, "%s, from the Claude Code and Codex logs on this computer. Chats and sessions run on the Windows side are not counted.\n\n", period); err != nil {
		return err
	}
	if len(rows) == 0 {
		_, err := fmt.Fprintln(stdout, "No tokens used.")
		return err
	}
	table := [][]string{{"PROJECT", "AGENT", "MODEL", "INPUT", "OUTPUT", "CACHE READ", "CACHE WRITE"}}
	var total domain.Tokens
	for _, row := range rows {
		table = append(table, append([]string{printable(row.Project), string(row.Agent), printable(row.Model)}, counts(row.Tokens)...))
		total = total.Plus(row.Tokens)
	}
	table = append(table, append([]string{"Total", "", ""}, counts(total)...))
	return writeTable(table, stdout)
}

// writeTable puts the three names to the left of their column and the counts to
// the right.
func writeTable(table [][]string, stdout io.Writer) error {
	widths := make([]int, len(table[0]))
	for _, cells := range table {
		for i, cell := range cells {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}
	for i := range 3 {
		widths[i] = -widths[i]
	}
	for _, cells := range table {
		for i, cell := range cells {
			cells[i] = fmt.Sprintf("%*s", widths[i], cell)
		}
		if _, err := fmt.Fprintln(stdout, strings.Join(cells, "  ")); err != nil {
			return err
		}
	}
	return nil
}

func counts(t domain.Tokens) []string {
	return []string{thousands(t.Input), thousands(t.Output), thousands(t.CacheRead), thousands(t.CacheWrite)}
}

// thousands writes 1234567 as 1,234,567.
func thousands(n int64) string {
	digits := strconv.FormatInt(n, 10)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}

// printable keeps what a log says from steering the terminal.
func printable(name string) string {
	if name == "" {
		return "unknown"
	}
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, name)
}
