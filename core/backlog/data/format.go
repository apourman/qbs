package data

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"sort"
	"strings"

	backlog "github.com/apourman/qbs/core/backlog/domain"
)

// An item's file has simple `key: value` frontmatter and a Markdown body.
var frontmatter = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n?(.*)$`)

// fields are written first, in this order; any other frontmatter keys follow.
var fields = []string{"title", "kind", "area", "status", "source", "created"}

// derived keys describe an item and are never read from or saved as frontmatter.
// backlog.MarkWaiting sets "waits-on"; parse sets the others.
var derived = []string{"id", "body", "version", "waits-on"}

// parse reads the item file text stored under id. A byte order mark and CRLF line
// endings, which some Windows editors write, are not part of the item, so a save
// writes neither.
func parse(id, text string) backlog.Item {
	plain := strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	item := backlog.Item{"body": strings.TrimSpace(plain)}
	if m := frontmatter.FindStringSubmatch(plain); m != nil {
		item["body"] = strings.TrimSpace(m[2])
		for _, line := range strings.Split(m[1], "\n") {
			k, v, ok := strings.Cut(line, ":")
			if k = strings.TrimSpace(k); ok && k != "" && !slices.Contains(derived, k) {
				item[k] = strings.TrimSpace(v)
			}
		}
	}
	item["id"] = id
	item["version"] = version([]byte(text))
	return item
}

// version identifies a file's content, so a save made from a stale copy can
// be refused instead of overwriting newer edits.
func version(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// serialize writes item as file text, leaving out empty optional keys.
func serialize(item backlog.Item) []byte {
	var extra []string
	for k := range item {
		if !slices.Contains(derived, k) && item[k] != "" && !slices.Contains(fields, k) {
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
