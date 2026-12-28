// Package data reaches the qbs in WSL, as contracts/app-address.md describes.
package data

import (
	"strings"

	"github.com/apourman/qbs/window/page/domain"
)

// Command is the command line that asks for an address. What follows -- goes to a login
// shell as it stands, so the paths are quoted for that shell and not for Windows.
func Command(place domain.Place) string {
	return "wsl.exe -d " + place.Distribution + " --cd ~ --shell-type login -- " + quoted(place.Program) + " app --address " + quoted(place.Folder)
}

func quoted(word string) string { return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'" }
