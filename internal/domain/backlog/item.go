// Package backlog holds the backlog item format and numbering rules. Each item
// is NNN-slug.md with simple `key: value` frontmatter and a Markdown body.
package backlog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// fields are written first, in this order; any other frontmatter keys follow.
var fields = []string{"title", "kind", "area", "status", "source", "created"}

var (
	frontmatter = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n?(.*)$`)
	nonSlug     = regexp.MustCompile(`[^a-z0-9]+`)
)

// ErrNoTitle refuses a new item without a title.
var ErrNoTitle = errors.New("title required")

// Item is one backlog entry: its frontmatter keys plus "id", "body" and
// "version".
type Item map[string]string

// New checks a new item and fills its defaults: status open, created today.
func New(item Item) (Item, error) {
	if strings.TrimSpace(item["title"]) == "" {
		return nil, ErrNoTitle
	}
	if item["status"] == "" {
		item["status"] = "open"
	}
	if item["created"] == "" {
		item["created"] = time.Now().Format("2006-01-02")
	}
	return item, nil
}

// Parse reads the item file text stored under id.
func Parse(id, text string) Item {
	item := Item{"body": strings.TrimSpace(text)}
	if m := frontmatter.FindStringSubmatch(text); m != nil {
		item["body"] = strings.TrimSpace(m[2])
		for _, line := range strings.Split(m[1], "\n") {
			if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) != "" {
				item[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	item["id"] = id
	item["version"] = Version([]byte(text))
	return item
}

// Version identifies a file's content, so a save made from a stale copy can
// be refused instead of overwriting newer edits.
func Version(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// Serialize writes item as file text, leaving out empty optional keys.
func Serialize(item Item) []byte {
	var extra []string
	for k := range item {
		if k != "id" && k != "body" && k != "version" && item[k] != "" && !slices.Contains(fields, k) {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	var b strings.Builder
	b.WriteString("---\n")
	for _, k := range append(append([]string{}, fields...), extra...) {
		b.WriteString(k + ": " + strings.ReplaceAll(item[k], "\n", " ") + "\n")
	}
	b.WriteString("---\n\n" + strings.TrimSpace(item["body"]) + "\n")
	return []byte(b.String())
}

// ID names item number n after its title: 013-chat-fades.
func ID(n int, title string) string {
	return fmt.Sprintf("%03d-%s", n, slug(title))
}

// Number reads the item number that starts name, or 0 when it has none.
func Number(name string) int {
	n, _ := strconv.Atoi(strings.SplitN(name, "-", 2)[0])
	return n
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
