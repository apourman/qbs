package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Project is what a lane needs to know of one.
type Project struct {
	Name string
	// Code is the folder of its code.
	Code string
}

var notInNames = regexp.MustCompile(`[^a-z0-9]+`)

// sandboxes is what the names of the project's sandboxes start with. Two projects of one name
// have each their own.
func (p Project) sandboxes() string {
	hash := sha256.Sum256([]byte(p.Code))
	name := strings.Trim(notInNames.ReplaceAllString(strings.ToLower(p.Name), "-"), "-")
	return "qbs-" + strings.TrimLeft(name[:min(len(name), 30)]+"-", "-") + hex.EncodeToString(hash[:4]) + "-"
}

// Sandbox names the nth sandbox of the project's workers that are Claude.
func (p Project) Sandbox(n int) string { return p.sandboxes() + fmt.Sprint(n) }

// SandboxOf names the nth sandbox of those that are the agent called agent. Each agent has its own,
// since each has a sign-in there that is nobody else's business. Claude's have no name in theirs, as
// before there were others.
func (p Project) SandboxOf(agent string, n int) string {
	if agent == "" || agent == "Claude" {
		return p.Sandbox(n)
	}
	return p.sandboxes() + strings.ToLower(agent) + "-" + fmt.Sprint(n)
}

// SandboxTo names the sandbox in which only the command of the agent called agent runs, to do what.
func SandboxTo(what, agent string) string {
	if agent == "Claude" {
		return "qbs-" + what
	}
	return "qbs-" + what + "-" + strings.ToLower(agent)
}

// Sandboxes returns those of kept that are the project's, that of its chat included.
func (p Project) Sandboxes(kept map[string]bool) []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(kept)), func(name string) bool { return !strings.HasPrefix(name, p.sandboxes()) })
}

// Lane is what qbs learned from the workers of a project.
type Lane struct {
	// Known says that a worker reported on the project, so that the rest means something.
	Known bool
	// Limits is what of it cannot be checked in a sandbox.
	Limits []string
	// Missing is why it cannot be built in one, or "". It then gets no workers.
	Missing string
}

// Learn takes what a worker found out about its project. One that names no limit may just not
// have met them, so those known before stay until the user says otherwise.
func (l *Lane) Learn(report Report) {
	l.Known, l.Missing = true, report.Missing
	for _, limit := range report.Limits {
		if !slices.Contains(l.Limits, limit) {
			l.Limits = append(l.Limits, limit)
		}
	}
}

// UsualAtOnce is how many workers work at a time until the user chooses, and MostAtOnce the most
// that they can.
const UsualAtOnce, MostAtOnce = 3, 12

// AtOnceRefusal says why n workers cannot work at a time, or "".
func AtOnceRefusal(n int) string {
	if n < 1 || n > MostAtOnce {
		return fmt.Sprintf("Choose between 1 and %d workers.", MostAtOnce)
	}
	return ""
}

// Refusal says why the lane gets no worker, or "".
func (l Lane) Refusal() string {
	if l.Missing != "" {
		return "No worker can take this: the project can't be built in a sandbox."
	}
	return ""
}

// The domain events of a lane. Whoever keeps the backlog changes the item for them.
type (
	// WorkerEnded says that a worker ended and there is nothing of it to bring in, so its item
	// is as it was before.
	WorkerEnded struct{ Item string }
	// WorkDone says that what the item asks is in the project, and nothing of it is left to
	// check.
	WorkDone struct{ Item string }
)
