package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Finding is something in a file that seems to be a key or a password, or that qbs cannot
// look into.
type Finding struct {
	// What says what it seems to be, in plain words, and never holds it.
	What string
	// Line is where it begins, or 0 when that is nowhere in the text.
	Line int
	// Mark stands for exactly this finding, so that the user can say that it is none.
	Mark string
}

// AwayIn is the Finding of each file whose note folder really is folder. The user's word for one
// counts for all of them, until it is another folder.
func AwayIn(folder string) Finding {
	sum := sha256.Sum256([]byte(Away + "\x00" + folder))
	return Finding{Away, 0, hex.EncodeToString(sum[:])}
}

// SecretRule tells one kind of key or password.
type SecretRule struct {
	// What it finds, in plain words.
	What  string
	Match *regexp.Regexp
	// Near are words in small letters of which a text has one, or it is not looked through.
	Near []string
	// Group is the part of Match that is the secret itself. With 0 it is the first one that
	// has anything, or all of it.
	Group int
	// Entropy is how mixed the secret is at least.
	Entropy float64
	Never   []NoSecret
}

// NoSecret tells what looks like a secret and is none, such as a placeholder.
type NoSecret struct {
	// Of is what it looks at: "secret", "match" or "line".
	Of    string
	Match []*regexp.Regexp
	// Has are words in small letters that are in no secret.
	Has []string
}

const (
	aPassword = "a password"
	aKey      = "a private key"
	// Closed is what a Finding says of a file that qbs cannot look into.
	Closed = "nothing qbs can look into"
	// Away is what it says of a file in a note folder that is not the project's own, by a link
	// or by Claude's settings.
	Away = "a file in a folder that is not the project's own"
)

// passwords matches what people write beside one, such as "Password: x", "**PIN**: `x`" and
// a row of a table. An address can have one too: https://me:x@host.
var (
	passwords = regexp.MustCompile("(?i)(?:pass(?:word|wort|phrase|code|wd)|(?:^|[^a-z0-9])(?:ssh)?pass|(?:^|[^a-z0-9])(?:pwd|pw|kennwort|contraseña|mot de passe))s?[*_`\"')\\]]*[ \\t]*(?:is\\b|=>|[:=|])[ \\t*_`\"'(\\[|]*([^\\s|]{4,})")
	// beneath is a password in the line below, and alone one that is all of the rest of its line.
	beneath = regexp.MustCompile("(?im)pass(?:word|wort|phrase|code)s?[*_`\"']*[ \\t]*:[*_`]*[ \\t]*\\r?\\n(?:[ \\t]*\\r?\\n)?[ \\t>*_`-]*([^\\s|]{4,})[ \\t]*$")
	alone   = regexp.MustCompile("(?im)(?:^|[^a-z0-9])(?:pass(?:word|wort|phrase)|kennwort)[*_`\"']*[ \\t]*:[ \\t*_`\"']*(\\pL{6,})[ \\t*_`\"'.]*$")
	// noPassword are words that people write there about one.
	noPassword = regexp.MustCompile(`(?i)^(?:required|optional|string|unknown|missing|changed|expired|invalid|correct|incorrect|hidden|secret|stored|encrypted|generated|random|default|see\b.*|same.*|none|.*pass.*)$`)
	pins       = regexp.MustCompile("(?i)(?:^|[^a-z0-9])pin(?: ?code)?[*_`\")]*[ \\t]*(?:is\\b|[:=|])[ \\t*_`\"|]*([0-9]{4,8})(?:[^0-9]|$)")
	inAddress  = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://[^\s/:@]*:([^\s/@]{3,})@`)
	keyHeader  = regexp.MustCompile(`-----BEGIN[ A-Z0-9_-]{0,100}PRIVATE KEY`)
	// keyFiles are the names of files that programs keep keys and passwords in.
	keyFiles = regexp.MustCompile(`(?i)(?:^|/)(?:\.env(?:\..+)?|.+\.env|\.netrc|_netrc|\.npmrc|\.pypirc|\.pgpass|\.htpasswd|\.git-credentials|id_(?:rsa|dsa|ecdsa|ed25519)|.+\.(?:pem|key|p12|pfx|ppk|jks|keystore|kdbx?|agekey|ovpn))$`)
	heading  = regexp.MustCompile("(?i)^[ \\t*_`]*(?:pass(?:word|wort|phrase|code)s?|kennwort|pwd|pw|pin)[ \\t*_`]*$")
	// placeholder is what stands where a password would be.
	placeholder = regexp.MustCompile(`^[<{]|^[$%]\{?[A-Za-z_]+[%}]?$|^(?:x+|\*+|\.+|_+|-+)$|(?i)^your[-_]|^(?:https?|file)://|^\d{1,2}[-–+]\d{0,3}$`)
)

// Secrets returns what in the file at path seems to be a key or a password, by rules and by
// what people write beside one. Common are what no rule finds. It rather names something that
// is none, which the user can say, than misses one.
func Secrets(at string, content []byte, rules []SecretRule, common []NoSecret) []Finding {
	var found []Finding
	say := func(what string, line int, of string) {
		sum := sha256.Sum256([]byte(what + "\x00" + of))
		one := Finding{what, line, hex.EncodeToString(sum[:])}
		if !slices.ContainsFunc(found, func(had Finding) bool { return had.Mark == one.Mark }) {
			found = append(found, one)
		}
	}
	if keyFiles.MatchString(at) {
		say("a file that programs keep keys or passwords in", 0, at)
	}
	if !utf8.Valid(content) && !strings.HasPrefix(http.DetectContentType(content), "image/") {
		say(Closed, 0, PastID(content))
		return found
	}
	// Names can hold one too. The name goes last, so that it moves no line.
	text := string(content) + "\n" + strings.TrimSuffix(at, path.Ext(at)) + "\n"
	line := func(i int) int {
		if i > len(content) {
			return 0
		}
		return 1 + bytes.Count(content[:i], []byte("\n"))
	}
	for _, i := range keyHeader.FindAllStringIndex(text, -1) {
		// What follows is the key, and another key has another mark.
		say(aKey, line(i[0]), text[i[0]:min(len(text), i[1]+200)])
	}
	for _, by := range []*regexp.Regexp{passwords, pins, inAddress} {
		for _, i := range by.FindAllStringSubmatchIndex(text, -1) {
			if secret := strings.TrimRight(text[i[2]:i[3]], "*_`\"'.,;:)]"); by == inAddress && !placeholder.MatchString(secret) || passwordLike(secret) {
				say(aPassword, line(i[2]), secret)
			}
		}
	}
	for _, i := range beneath.FindAllStringSubmatchIndex(text, -1) {
		if secret := strings.Trim(text[i[2]:i[3]], "*_`\"'.,;:)]"); passwordLike(secret) {
			say(aPassword, line(i[2]), secret)
		}
	}
	for _, i := range alone.FindAllStringSubmatchIndex(text, -1) {
		if secret := text[i[2]:i[3]]; !noPassword.MatchString(secret) {
			say(aPassword, line(i[2]), secret)
		}
	}
	inTables(text, func(at int, cell string) { say(aPassword, line(at), cell) })
	small := strings.ToLower(text)
	for _, rule := range rules {
		if !slices.ContainsFunc(rule.Near, func(word string) bool { return strings.Contains(small, word) }) {
			continue
		}
		for _, i := range rule.Match.FindAllStringSubmatchIndex(text, -1) {
			group := rule.Group
			for n := 1; group == 0 && n < len(i)/2; n++ {
				if i[2*n] < i[2*n+1] {
					group = n
				}
			}
			if 2*group >= len(i) || i[2*group] < 0 {
				group = 0
			}
			secret := text[i[2*group]:i[2*group+1]]
			if rule.Entropy > 0 && entropy(secret) <= rule.Entropy {
				continue
			}
			start, end := strings.LastIndexByte(text[:i[0]], '\n')+1, len(text)
			if n := strings.IndexByte(text[i[1]:], '\n'); n >= 0 {
				end = i[1] + n
			}
			of := map[string]string{"secret": secret, "match": text[i[0]:i[1]], "line": text[start:end]}
			none := func(never NoSecret) bool { return never.tells(of[never.Of]) }
			if !slices.ContainsFunc(rule.Never, none) && !slices.ContainsFunc(common, none) {
				say(rule.What, line(i[2*group]), secret)
			}
		}
	}
	return found
}

// inTables calls say with each cell that seems to be a password below a heading that says so,
// and where its line begins.
func inTables(text string, say func(at int, cell string)) {
	column, at := -1, 0
	for line := range strings.Lines(text) {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		switch {
		case len(cells) < 2:
			column = -1
		case column < 0:
			column = slices.IndexFunc(cells, func(cell string) bool { return heading.MatchString(cell) })
		case column < len(cells):
			if cell := strings.Trim(cells[column], " \t*_`"); len(cell) >= 4 && !strings.Contains(cell, " ") && passwordLike(cell) {
				say(at, cell)
			}
		}
		at += len(line)
	}
}

func (n NoSecret) tells(text string) bool {
	small := strings.ToLower(text)
	return slices.ContainsFunc(n.Has, func(word string) bool { return strings.Contains(small, word) }) ||
		slices.ContainsFunc(n.Match, func(by *regexp.Regexp) bool { return by.MatchString(text) })
}

// passwordLike tells a password from the words, names in code and placeholders that people write
// after "password:". Letters alone count as one of those.
func passwordLike(text string) bool {
	return !placeholder.MatchString(text) && strings.ContainsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !strings.ContainsRune("-_./'’(),;", r)
	})
}

// entropy is Shannon's, in bits for each letter.
func entropy(text string) float64 {
	count := map[rune]float64{}
	for _, r := range text {
		count[r]++
	}
	sum := 0.0
	for _, n := range count {
		p := n / float64(len(text))
		sum -= p * math.Log2(p)
	}
	return sum
}
