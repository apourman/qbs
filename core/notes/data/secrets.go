package data

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
	"sync"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// secretRules are those of gitleaks, made by tools/build-secret-rules.sh.
//
//go:embed secrets.json
var secretRules []byte

type noSecret struct {
	Of    string
	Match []string
	Has   []string
}

func (n noSecret) domain() notes.NoSecret {
	is := notes.NoSecret{Of: n.Of, Has: n.Has}
	for _, by := range n.Match {
		is.Match = append(is.Match, regexp.MustCompile(by))
	}
	return is
}

// readSecretRules takes a moment, so it happens once, and only when something is to be saved.
var readSecretRules = sync.OnceValues(func() (rules []notes.SecretRule, common []notes.NoSecret) {
	var file struct {
		Never []noSecret
		Rules []struct {
			ID, Match string
			Near      []string
			Group     int
			Entropy   float64
			Never     []noSecret
		}
	}
	if err := json.Unmarshal(secretRules, &file); err != nil {
		panic(err) // it is part of the program, and a test reads it
	}
	for _, never := range file.Never {
		common = append(common, never.domain())
	}
	for _, r := range file.Rules {
		rule := notes.SecretRule{What: calledSecret(r.ID), Match: regexp.MustCompile(r.Match), Near: r.Near, Group: r.Group, Entropy: r.Entropy}
		for _, never := range r.Never {
			rule.Never = append(rule.Never, never.domain())
		}
		rules = append(rules, rule)
	}
	return rules, common
})

// calledSecret is the name of a rule for people: stripe-access-token is Stripe access token.
func calledSecret(id string) string {
	if id == "generic-api-key" {
		return "a key or a password"
	}
	words := strings.ReplaceAll(id, "-", " ")
	return strings.ToUpper(words[:1]) + words[1:]
}

// secretsIn returns what in the file at path seems to be a key or a password.
func secretsIn(path string, content []byte) []notes.Finding {
	rules, common := readSecretRules()
	return notes.Secrets(path, content, rules, common)
}
