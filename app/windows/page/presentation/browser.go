//go:build windows

package presentation

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"

	"github.com/apourman/qbs/app/windows/page/domain"
	"github.com/apourman/qbs/app/windows/page/usecases"
)

// InBrowser opens the page in the usual browser on a PC without WebView2, where Wails would
// end the program without a word as it opens its window, and reports that it did so. What
// there is to say instead of a page is said in a box.
func InBrowser(app *application.App, openPage OpenPage, place domain.Place) bool {
	if version, _ := app.Env.Info().PlatformInfo["WebView2"].(string); version != "" {
		return false
	}
	page := openPage.Execute(usecases.OpenPageInput{Place: place})
	if page.Address != "" {
		if err := app.Browser.OpenURL(page.Address); err != nil {
			page.Says = "Windows could not open qbs in your browser: " + err.Error()
		}
	}
	if page.Says != "" {
		_, _ = windows.MessageBox(0, windows.StringToUTF16Ptr(page.Says), windows.StringToUTF16Ptr(title), windows.MB_ICONINFORMATION)
	}
	return true
}
