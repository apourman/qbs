//go:build windows

// qbs-window shows the page of the qbs that runs in WSL in one window of its own:
//
//	qbs-window.exe <distribution> <path of qbs> <folder>
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	linksdata "github.com/apourman/qbs/window/links/data"
	linkspresentation "github.com/apourman/qbs/window/links/presentation"
	linksusecases "github.com/apourman/qbs/window/links/usecases"
	"github.com/apourman/qbs/window/page/data"
	"github.com/apourman/qbs/window/page/domain"
	"github.com/apourman/qbs/window/page/presentation"
	"github.com/apourman/qbs/window/page/usecases"
)

func main() {
	var place domain.Place // without its three words, the window says what it needs
	if words := os.Args[1:]; len(words) == 3 {
		place = domain.Place{Distribution: words[0], Program: words[1], Folder: words[2]}
	}
	oneWindow := presentation.NewOneWindow(place.ID())
	if !oneWindow.Claim() {
		return
	}
	local, err := os.UserCacheDir()
	if err != nil {
		log.Fatal(err)
	}
	links := linkspresentation.NewLinks(linksusecases.NewOpenLinkUseCase(linksdata.Browser{}))
	app := application.New(links.Options(application.Options{Name: "qbs", Windows: oneWindow.Options(filepath.Join(local, "qbs", "webview"))}))
	links.Watch(presentation.NewWindow(app, usecases.NewOpenPageUseCase(data.WSL{})).Show(place))
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
