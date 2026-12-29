# A Windows window of its own

On Windows, `qbs app` runs in WSL and its page opens in a window borrowed from
Chrome or Edge. Clicking the icon again opens a second window, because only the
program that owns a window may bring it to the front. So qbs has a second
program, `window/`, that shows the page in one window and brings it to the front
at every click. qbs itself stays one program in WSL, and the page stays a plain
web page that does not know which window shows it.

## Why a second program

A window needs a program on Windows, and qbs runs in Linux. It is a Go module of
its own, so what it needs never enters qbs's `go.mod`, and `go install` of qbs is
unchanged. It imports nothing from qbs. The two agree on one line of JSON,
[contracts/app-address.md](../../contracts/app-address.md), and need not have the
same version.

## Why Wails

Wails v3 shows a page in WebView2, which Windows brings, and builds on Ubuntu with
plain `go build` and no C compiler, so one release machine is enough. Electron
would bring a browser of its own. PowerShell driving a browser window would still
leave that window to the browser.

Wails v3 is young. `window/go.mod` therefore names one exact version, and little
depends on it: another shell could take its place without a change to the page or
the contract. Three things reach into Wails itself, for what it has no option for, and
a new version that breaks one fails a test. It turns off the browser's own keys, find
on the page included, so `page/presentation/keys.go` turns them on again. It says that
a page's load ended but not whether it succeeded, so `page/presentation/wails.go`
asks the web view. And it lets the window go anywhere, so
`links/presentation/links.go` keeps it on qbs.

## Why only on Windows

On Linux, Wails needs WebKitGTK and a C compiler, and the browser window there
works well enough.

## How links leave it

- **A script hands them over.** Left alone, WebView2 opens a link to another site in a
  bare window, where the user is not signed in. qbs's page knows nothing of the
  window, so the window runs a script before each page's own, which passes on such a
  link. The program opens it in the usual browser, if it is `http` or `https`.
- **Only qbs's page is heard.** An artifact page comes from the same address, but in a
  sandbox, which gives it an origin of its own. The script stops there, and it alone
  knows the word that the program wants before a link.
- **Wails does not answer pages.** Any page in the window could otherwise have it open
  an address or read the clipboard.

## How there is one window

- **One per folder.** Starts for the same distribution and folder share a window.
  The icon names one folder, so a user has one.
- **The clicked program raises it.** Windows gives the right to come forward to the
  program that was clicked, not to the one that runs. Handing that right over
  worked in two of four real clicks. So the second start raises the window itself,
  looks whether it stays in front, and tries again for a moment when it does not.
- **Every start asks qbs again.** A browser's pass is good for one run of qbs, so
  a later start hands its path of qbs to the open window, which asks for a new
  address and opens it unless the window already shows that run's page.
- **WebView2 is looked for first.** Without it, Wails 3.2.0 ends the program
  without a word as it opens a window, so the program opens the page in the usual
  browser instead.
- **Nothing else runs.** There is no tray icon. Closing the window ends the program
  and its web view, and qbs goes on in WSL. A `wsl.exe` stays with a qbs that the
  window started, because WSL may stop a distribution that nothing in Windows uses.
