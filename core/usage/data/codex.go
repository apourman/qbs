package data

import (
	"bytes"
	"encoding/json"
	"time"

	usage "github.com/apourman/qbs/core/usage/domain"
)

// codexLine is what is taken out of a line of a Codex log.
type codexLine struct {
	Type      string
	Timestamp time.Time
	Payload   struct {
		Type       string
		Cwd        string
		Model      string
		ForkedFrom string `json:"forked_from_id"`
		Info       *struct {
			Total codexTokens `json:"total_token_usage"`
			Last  codexTokens `json:"last_token_usage"`
		}
	}
}

type codexTokens struct {
	Input      int64 `json:"input_tokens"`
	Output     int64 `json:"output_tokens"`
	CacheRead  int64 `json:"cached_input_tokens"`
	CacheWrite int64 `json:"cache_write_input_tokens"`
}

// tokens takes the cached tokens out of the input: "Cached reads and writes are
// part of input", says sdk/typescript/src/cost.ts in openai/codex.
func (t codexTokens) tokens() usage.Tokens {
	return usage.Tokens{Input: max(t.Input-t.CacheRead-t.CacheWrite, 0), Output: t.Output, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite}
}

// copying is how long Codex may take to copy a session's lines into its fork,
// which it stamps with the time of the fork.
// ponytail: a guess; a reply to a fork within it is not counted. Codex marks no
// copied line.
const copying = time.Second

func codexEntries(path string, since time.Time) ([]usage.Entry, error) {
	var entries []usage.Entry
	var folder, model string
	var before usage.Tokens // the running total so far
	var opened time.Time
	fork, known := false, false // known: before holds the total a fork began with
	err := eachLine(path, func(raw []byte) {
		if !bytes.Contains(raw, []byte(`"session_meta"`)) && !bytes.Contains(raw, []byte(`"turn_context"`)) && !bytes.Contains(raw, []byte(`"token_count"`)) {
			return
		}
		var line codexLine
		// A line still being written does not parse yet.
		if json.Unmarshal(raw, &line) != nil {
			return
		}
		payload := line.Payload
		switch {
		case line.Type == "session_meta" || line.Type == "turn_context":
			if opened.IsZero() {
				opened, fork = line.Timestamp, payload.ForkedFrom != ""
			}
			if payload.Cwd != "" {
				folder = payload.Cwd
			}
			if payload.Model != "" {
				model = payload.Model
			}
		case line.Type == "event_msg" && payload.Type == "token_count" && payload.Info != nil:
			total := payload.Info.Total.tokens()
			// A fork goes on from the total of the session it came from: that of
			// the lines it copied or, without them, what its first request
			// added to.
			switch {
			case !fork:
			case line.Timestamp.Sub(opened) < copying:
				before, known = total, true
			case !known:
				before, known = total.Since(payload.Info.Last.tokens()), true
			}
			if !line.Timestamp.Before(since) {
				entries = append(entries, usage.Entry{Agent: usage.Codex, Model: model, Folder: folder, Tokens: total.Since(before)})
			}
			before = total
		}
	})
	return entries, err
}
