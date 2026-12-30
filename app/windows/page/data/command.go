// Package data reaches the qbs that the window shows, as contracts/app-address.md describes.
package data

import (
	"strings"

	"github.com/apourman/qbs/app/windows/page/domain"
)

// Command is the command line that asks a qbs in WSL for an address. What follows -- goes to a
// login shell as it stands, so the paths are quoted for that shell and not for Windows.
func Command(place domain.Place) string {
	return "wsl.exe -d " + place.Distribution + " --cd ~ --shell-type login -- " + quoted(place.Program) + " app --address " + quoted(place.Folder)
}

// inQuotes puts a quote and a backslash outside the quotes, each behind a backslash. Inside
// them fish, unlike sh, bash and zsh, takes a backslash for more than itself.
var inQuotes = strings.NewReplacer(`'`, `'\''`, `\`, `'\\'`)

func quoted(word string) string { return "'" + inQuotes.Replace(word) + "'" }
