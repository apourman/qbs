// Package domain holds a backlog's items and their rules: numbering, defaults, what
// each waits on and which saves are refused.
package domain

import (
	"fmt"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	number  = regexp.MustCompile(`\d+`)
	nonSlug = regexp.MustCompile(`[^a-z0-9]+`)
)

// Item is one backlog entry: its frontmatter keys, custom ones included, plus "id",
// "body", "version" and, set by MarkWaiting, "waits-on". A save made from another
// version than the stored one is refused.
type Item map[string]string

// Refusal says why an item was not saved, or is "".
type Refusal string

const (
	NoTitle Refusal = "title required"
	Unknown Refusal = "not found"
	Stale   Refusal = "this item changed since you opened it; copy your edits, reload, and save again"
	// BadField is for a name that a file could not hold: it would write other fields too.
	BadField Refusal = "the name of a field has no colon and no line break"
	// AtWork and Unchecked keep an item from being done.
	AtWork    Refusal = "A worker is at this. Wait until it is finished, or stop it first."
	Unchecked Refusal = `This waits for your check. Open it, and press "I checked it" once you did.`
)

// New checks a new item and fills its defaults: status open, created today.
func New(item Item) (Item, Refusal) {
	if strings.TrimSpace(item["title"]) == "" {
		return nil, NoTitle
	}
	if item["status"] == "" {
		item["status"] = "open"
	}
	if item["created"] == "" {
		item["created"] = time.Now().Format("2006-01-02")
	}
	return item, ""
}

// Change applies changes to i, which keeps its id. Changes made from another
// version of i are refused, so newer edits are not overwritten.
func (i Item) Change(changes Item) Refusal {
	if v := changes["version"]; v != "" && v != i["version"] {
		return Stale
	}
	id := i["id"]
	for field, value := range changes {
		if strings.ContainsAny(field, ":\n") {
			return BadField
		}
		i[strings.TrimSpace(field)] = value
	}
	i["id"] = id
	return ""
}

// Named returns i with the names of its fields as a file has them, or one like "status " would not
// be seen for what it is. It refuses two of one name.
func (i Item) Named() (Item, Refusal) {
	named := Item{}
	for field, value := range i {
		field = strings.TrimSpace(field)
		if _, twice := named[field]; twice {
			return nil, BadField
		}
		named[field] = value
	}
	return named, ""
}

// Put makes i what whole says, but for its id: fields that whole has not are gone.
func (i Item) Put(whole Item) Refusal {
	changes := Item{}
	for field := range i {
		if field != "id" && field != "version" {
			changes[field] = ""
		}
	}
	maps.Copy(changes, whole)
	return i.Change(changes)
}

// Numbered returns the item in items with the number or the id called name, or nil.
func Numbered(items []Item, name string) Item {
	for _, item := range items {
		if n := Number(name); item["id"] == name || n > 0 && Number(item["id"]) == n {
			return item
		}
	}
	return nil
}

// Done reports whether i is marked as done, as its file will say it.
func (i Item) Done() bool { return strings.TrimSpace(i["status"]) == "done" }

// Closed reports whether i is over with, so that nobody is to work on it.
func (i Item) Closed() bool { return i["status"] == "done" || i["status"] == "dropped" }

// Title is what i is called, without the quotes that its file may need.
func (i Item) Title() string {
	if plain, err := strconv.Unquote(i["title"]); err == nil {
		return plain
	}
	return i["title"]
}

// Untriaged reports whether i came from outside and nobody has looked at it yet.
func (i Item) Untriaged() bool { return i["status"] == "triage" || i["triage"] == "needs-triage" }

// Matches reports whether word is in i: its text, its title or any other field.
func (i Item) Matches(word string) bool {
	word = strings.ToLower(strings.TrimSpace(word))
	for field, value := range i {
		if field != "version" && strings.Contains(strings.ToLower(value), word) {
			return true
		}
	}
	return false
}

// BeingBuilt reports whether i is marked as being worked on.
func (i Item) BeingBuilt() bool { return i["status"] == "doing" }

// MarkWaiting sets "waits-on" on each unfinished item to the numbers in its
// blocked-by that are not done in items, which are all of one project's.
func MarkWaiting(items []Item) {
	done := map[int]bool{}
	for _, item := range items {
		if item["status"] == "done" {
			done[Number(item["id"])] = true
		}
	}
	for _, item := range items {
		delete(item, "waits-on")
		if item["status"] == "done" || item["status"] == "dropped" {
			continue
		}
		var waits []string
		for _, n := range number.FindAllString(item["blocked-by"], -1) {
			if !done[Number(n)] {
				waits = append(waits, n)
			}
		}
		if waits != nil {
			item["waits-on"] = strings.Join(waits, ", ")
		}
	}
}

// QuotedTitle puts title in the quotes YAML needs around one that would
// otherwise mean something else, as the backlog's own items have them.
func QuotedTitle(title string) string {
	if strings.ContainsAny(title, `:#"\`) || title != "" && strings.ContainsAny(title[:1], "'[]{}&*!|>%@`-?,") {
		return strconv.Quote(title)
	}
	return title
}

// ID names item number n after its title: 013-chat-fades.
func ID(n int, title string) string {
	return fmt.Sprintf("%03d-%s", n, slug(title))
}

// Number reads the item number that starts name, or 0 when it has none, or one
// too large to count on from.
func Number(name string) int {
	digits, _, _ := strings.Cut(name, "-")
	n, err := strconv.ParseInt(digits, 10, 31)
	if err != nil {
		return 0
	}
	return int(n)
}

func slug(title string) string {
	s := nonSlug.ReplaceAllString(strings.ToLower(title), "-")
	if len(s) > 50 {
		s = s[:50]
	}
	if s = strings.Trim(s, "-"); s == "" {
		return "item"
	}
	return s
}
