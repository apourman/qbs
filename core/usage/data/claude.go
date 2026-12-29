package data

import (
	"bytes"
	"encoding/json"
	"time"

	usage "github.com/apourman/qbs/core/usage/domain"
)

// claudeLine is what is taken out of a line of a Claude Code log.
type claudeLine struct {
	Type      string
	Timestamp time.Time
	Cwd       string
	Message   struct {
		ID    string
		Model string
		Usage struct {
			Input      int64 `json:"input_tokens"`
			Output     int64 `json:"output_tokens"`
			CacheRead  int64 `json:"cache_read_input_tokens"`
			CacheWrite int64 `json:"cache_creation_input_tokens"`
		}
	}
}

func claudeEntries(path string, since time.Time) ([]usage.Entry, error) {
	var entries []usage.Entry
	err := eachLine(path, func(raw []byte) {
		if !bytes.Contains(raw, []byte(`"assistant"`)) || !bytes.Contains(raw, []byte(`"usage"`)) {
			return
		}
		var line claudeLine
		// A line still being written does not parse yet.
		if json.Unmarshal(raw, &line) != nil || line.Type != "assistant" || line.Timestamp.Before(since) {
			return
		}
		used := line.Message.Usage
		entries = append(entries, usage.Entry{
			ID: line.Message.ID, Agent: usage.Claude, Model: line.Message.Model, Folder: line.Cwd,
			Tokens: usage.Tokens{Input: used.Input, Output: used.Output, CacheRead: used.CacheRead, CacheWrite: used.CacheWrite},
		})
	})
	return entries, err
}
