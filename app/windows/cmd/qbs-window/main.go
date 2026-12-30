//go:build windows

// qbs-window shows the page of the qbs beside it, or of one that runs in WSL, in one window of
// its own:
//
//	qbs-window.exe <folder>
//	qbs-window.exe <distribution> <path of qbs> <folder>
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	linksdata "github.com/apourman/qbs/app/windows/links/data"
	linkspresentation "github.com/apourman/qbs/app/windows/links/presentation"
	linksusecases "github.com/apourman/qbs/app/windows/links/usecases"
	"github.com/apourman/qbs/app/windows/page/data"
	"github.com/apourman/qbs/app/windows/page/domain"
	"github.com/apourman/qbs/app/windows/page/presentation"
	"github.com/apourman/qbs/app/windows/page/usecases"
)

func main() {
	var place domain.Place // without its words, the window says what it needs
	switch words := os.Args[1:]; len(words) {
	case 1:
		self, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		place = domain.Place{Beside: true, Program: filepath.Join(filepath.Dir(self), "qbs.exe"), Folder: words[0]}
	case 3:
		place = domain.Place{Distribution: words[0], Program: words[1], Folder: words[2]}
	}
	oneWindow := presentation.NewOneWindow(place)
	if !oneWindow.Claim() {
		return
	}
	local, err := os.UserCacheDir()
	if err != nil {
		log.Fatal(err)
	}
	links := linkspresentation.NewLinks(linksusecases.NewOpenLinkUseCase(linksdata.Browser{}))
	app := application.New(links.Options(application.Options{Name: "qbs", Windows: oneWindow.Options(filepath.Join(local, "qbs", "webview"))}))
	openPage := usecases.NewOpenPageUseCase(data.Programs{})
	if presentation.InBrowser(app, openPage, place) {
		return // this PC has no WebView2 to show it in
	}
	links.Watch(presentation.NewWindow(app, openPage, oneWindow.Later()).Show(place))
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
