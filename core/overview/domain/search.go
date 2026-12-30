package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// around is how much text a snippet shows on each side of the match.
const around = 80

// Match looks for every word of query in title, about (such as the project and
// area) and text, ignoring case. It reports whether the title alone holds them
// all, with the text around the first word found there.
func Match(query, title, about, text string) (snippet string, inTitle, ok bool) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return "", false, false
	}
	lowTitle := strings.ToLower(title)
	flat := strings.Join(strings.Fields(text), " ")
	low := strings.ToLower(flat)
	all := lowTitle + "\n" + strings.ToLower(about) + "\n" + low
	inTitle = true
	for _, word := range words {
		if !strings.Contains(all, word) {
			return "", false, false
		}
		inTitle = inTitle && strings.Contains(lowTitle, word)
	}
	if len(low) != len(flat) {
		flat = low // Lowering changed byte lengths, so positions only fit low.
	}
	for _, word := range words {
		if at := strings.Index(low, word); at >= 0 {
			return cut(flat, at-around, at+len(word)+around), inTitle, true
		}
	}
	return "", inTitle, true
}

// cut returns text[from:to], kept inside text and on whole characters, with an
// ellipsis where something was left out.
func cut(text string, from, to int) string {
	before, after := "…", "…"
	if from <= 0 {
		from, before = 0, ""
	}
	if to >= len(text) {
		to, after = len(text), ""
	}
	for from > 0 && !utf8.RuneStart(text[from]) {
		from--
	}
	for to < len(text) && !utf8.RuneStart(text[to]) {
		to++
	}
	return before + text[from:to] + after
}

// link matches a Markdown link or picture, keeping a link's words.
var link = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)|\[([^\]]*)\]\([^)]*\)`)

// Excerpt returns the first plain paragraph of Markdown text. A long one ends
// at the last sentence that fits.
func Excerpt(text string) string {
	var words []string
	for _, line := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		line = strings.TrimSpace(link.ReplaceAllString(line, "$1"))
		if line == "" || strings.ContainsAny(line[:1], "#|><-*") || strings.HasPrefix(line, "```") {
			if words != nil {
				break
			}
			continue
		}
		words = append(words, line)
	}
	text = marks.Replace(strings.Join(words, " "))
	if len(text) > 200 {
		if end := strings.LastIndex(text[:200], ". "); end > 0 {
			return text[:end+1]
		}
	}
	return cut(text, 0, 200)
}
