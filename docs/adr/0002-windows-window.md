# A Windows window of its own

The page of `qbs app` can open in a window borrowed from Chrome or Edge. Clicking the icon again opens a second window, because only the
program that owns a window may bring it to the front. So qbs has a second
program, `app/windows/`, that shows the page in one window and brings it to the front
at every click. qbs itself stays one program, in Windows beside the window or in WSL, and
the page stays a plain web page that does not know which window shows it.

## Why a second program

For a qbs in WSL, a window needs a program on Windows. Beside a qbs on Windows it stays
a second one: that qbs runs on after its window is closed, and one window serves both. It
is a Go module of its own, so what it needs never enters qbs's `go.mod`, and `go install`
of qbs is unchanged. It imports nothing from qbs. The two agree on how qbs starts the window,
[contracts/window-start.md](../../contracts/window-start.md), and on one line of JSON
that qbs answers with, [contracts/app-address.md](../../contracts/app-address.md), and
need not have the same version.

## Why Wails

Wails v3 shows a page in WebView2, which Windows brings, and builds on Ubuntu with
plain `go build` and no C compiler, so one release machine is enough. Electron
would bring a browser of its own. PowerShell driving a browser window would still
leave that window to the browser.

Wails v3 is young. `app/windows/go.mod` therefore names one exact version, and little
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

## Which qbs it shows

- **The one beside it, or one in WSL.** Started with a folder alone, the window starts the
  `qbs.exe` in its own folder. Started with a distribution, a path and a folder, it goes
  through `wsl.exe`, so an icon that an older qbs made in WSL opens that qbs as before.
- **Beside, not named.** Nothing that starts the window says where qbs is. The two belong in one
  folder and come from one release, so a path would only be one more thing that can go stale.
- **Both can be there at once.** Each has its own settings, its own projects and its own
  windows. On Windows, qbs usually takes port 4319 and not 4318: WSL passes the port of a qbs
  in it on to Windows only while no program there has it, and a browser would otherwise come
  to the wrong qbs, which refuses it.

## How links leave it

- **A script hands them over.** Left alone, WebView2 opens a link to another site in a
  bare window, where the user is not signed in. qbs's page knows nothing of the
  window, so the window runs a script before each page's own, which passes on such a
  link. The program opens it in the usual browser, if it is `http` or `https`.
- **Only qbs's page is heard.** An artifact page comes from the same address, but in a
  sandbox, which gives it an origin of its own. The script asks the program by a request,
  and WebView2 itself writes which page asks, so a page cannot claim to be qbs's.
- **Wails answers no page.** Any page in the window could otherwise have it open an
  address or read the clipboard. The window's own address takes links and nothing else,
  and Wails is given no page's messages.

## How it gets to Windows from WSL

- **qbs puts it there.** `qbs app --icon` in WSL downloads the window of its own version,
  so the user runs one command and needs no installer. `qbs update` later replaces an older
  one and leaves the icon as it is. A file that WSL writes is not marked as downloaded, as a
  browser would mark it, so Windows does not ask before it starts.
- **Checked like an update.** `qbs update` and the icon share the download and the
  check against `SHA256SUMS`. A file that fails it changes nothing, not even the icon.
- **The browser window is the way out.** Any other failure, such as being offline, leaves
  an icon that starts qbs, which opens a browser window, and the command says why. That
  holds although an older window is installed: someone may run the command because that one
  no longer works.
- **An open window makes way.** Windows lets a program that runs be renamed, but not
  replaced, unless its file has a second name. So the old one gets one, and then the new one
  takes its place in one step: at no moment is there none. The file under the second name is
  deleted once it no longer runs. qbs replaces itself on Windows in the same way (Backlog 219).

## How there is one window

- **One per folder.** Starts for the same distribution and folder share a window, and so do
  starts for the same folder in Windows, however its letters and slashes are written.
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
  and its web view, and qbs goes on. In WSL, a `wsl.exe` stays with a qbs that the
  window started, because WSL may stop a distribution that nothing in Windows uses.
