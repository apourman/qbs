package domain

import (
	"slices"
	"time"
)

// Every number here comes from the agent's own command. What it does not say stays empty, and
// no page shows it as zero. Tokens and plan limits are never turned into each other, and there
// is no money in any of them.

// Tokens counts what a model read and wrote, as the agent's command counts them. In is what it
// read anew, CacheRead what it read again, and CacheWritten what it kept to read again.
type Tokens struct{ In, Out, CacheRead, CacheWritten int }

// Spent are tokens by the model that they went to.
type Spent map[string]Tokens

// Add returns both together.
func (s Spent) Add(more Spent) Spent {
	if len(more) == 0 {
		return s
	}
	sum := Spent{}
	for _, part := range []Spent{s, more} {
		for model, t := range part {
			have := sum[model]
			sum[model] = Tokens{have.In + t.In, have.Out + t.Out, have.CacheRead + t.CacheRead, have.CacheWritten + t.CacheWritten}
		}
	}
	return sum
}

// Since returns what s has more than earlier, which counted the same conversation.
func (s Spent) Since(earlier Spent) Spent {
	more := Spent{}
	for model, t := range s {
		was := earlier[model]
		since := Tokens{max(t.In-was.In, 0), max(t.Out-was.Out, 0), max(t.CacheRead-was.CacheRead, 0), max(t.CacheWritten-was.CacheWritten, 0)}
		if since != (Tokens{}) {
			more[model] = since
		}
	}
	return more
}

// Counts are what a project's chat and workers used on one day.
type Counts struct {
	Day   string
	Spent Spent
}

func day(at time.Time) string { return at.Local().Format(time.DateOnly) }

// Add counts what was used at a time. A new day begins anew.
func (c *Counts) Add(at time.Time, used Spent) {
	if c.Day != day(at) {
		c.Day, c.Spent = day(at), nil
	}
	c.Spent = c.Spent.Add(used)
}

// On returns what was used on the day of at.
func (c Counts) On(at time.Time) Spent {
	if c.Day != day(at) {
		return nil
	}
	return c.Spent
}

// Context is how full a conversation is, in tokens. Window is 0 where the agent does not say.
type Context struct{ Used, Window int }

// Running is what a conversation really runs on. Effort, how hard it thinks, is "" for a model
// that has no such thing.
type Running struct {
	Model, Effort string
	Context       Context
}

// Learn takes what the agent said now, and keeps what it did not speak of.
func (r *Running) Learn(said Running) {
	if said.Model != "" {
		r.Model, r.Effort = said.Model, said.Effort
	}
	if said.Context.Window > 0 {
		r.Context = said.Context
	}
}

// Offer is a model that the agent can be set to.
type Offer struct {
	// Value is what its command takes, and Model the one that it then runs on.
	Value, Model string
	// Efforts are how hard it can be set to think, the least first.
	Efforts []string
}

// Choice is the model and effort that the user chose. "" leaves the agent's usual one.
type Choice struct{ Model, Effort string }

// offer returns the offer of the model that runs under c.
func (c Choice) offer(offers []Offer, running string) (Offer, bool) {
	i := slices.IndexFunc(offers, func(o Offer) bool {
		if c.Model != "" {
			return o.Value == c.Model
		}
		return o.Model == running
	})
	if i < 0 {
		return Offer{}, false
	}
	return offers[i], true
}

// Refusal says why the agent cannot be set to c, or "". Its command takes any name, so only
// what it named itself goes through.
func (c Choice) Refusal(offers []Offer, running string) string {
	offer, known := c.offer(offers, running)
	switch {
	case c.Model != "" && !known:
		return "There is no such model."
	case c.Effort != "" && !slices.Contains(offer.Efforts, c.Effort):
		return "This model has no such effort."
	}
	return ""
}

// Next returns what of c is not in use yet: the model that the next answer runs on, and how
// hard it then thinks.
func (c Choice) Next(offers []Offer, running Running) (next Choice) {
	offer, known := c.offer(offers, running.Model)
	if c.Model != "" && known && offer.Model != running.Model {
		next.Model = offer.Model
	}
	if c.Effort != "" && c.Effort != running.Effort && slices.Contains(offer.Efforts, c.Effort) {
		next.Effort = c.Effort
	}
	return next
}

// PlanState says what is known of the limits of the user's plan. "" says that the agent was
// not asked yet.
type PlanState string

const (
	PlanKnown PlanState = "known"
	// PlanNone says that the agent has no limits for this sign-in.
	PlanNone PlanState = "none"
	// PlanUnknown says that it did not say them, or in a way that qbs does not know.
	PlanUnknown PlanState = "unknown"
)

// Window is the time that a limit holds for.
type Window string

const (
	Session Window = "session"
	Week    Window = "week"
)

// Limit is one of a plan.
type Limit struct {
	Window Window
	// For is the model that it holds for, or "" for all.
	For string
	// Used is how much of it is used, of 100.
	Used float64
	// Resets is when it starts anew, or zero.
	Resets time.Time
}

// Lapsed says that it started anew before at, so that what is used of it is not known.
func (l Limit) Lapsed(at time.Time) bool { return !l.Resets.IsZero() && l.Resets.Before(at) }

// Plan is what is left of what the user pays for.
type Plan struct {
	State PlanState
	// Name is what the plan is called, or "".
	Name   string
	Limits []Limit
	// At is when the agent said so.
	At time.Time
}

// Account is what holds for the user with one agent, in every project.
type Account struct {
	Plan   Plan
	Offers []Offer
	// SignedIn is when the user last signed in, or the zero time. A sign-in can have ended since:
	// only the agent's command knows.
	SignedIn time.Time
}

// Measure is what the agent's command answered when asked. Only what it answered is set.
type Measure struct {
	// Used is what was used since the measure before.
	Used    Spent
	Running Running
	Plan    *Plan
	Offers  []Offer
}
