# The Windows window

A small Windows program that shows the page of `qbs app` in one window of its own,
while qbs itself runs beside it or in WSL. Starting it again brings the window to the front;
closing it ends the program, and qbs goes on. It needs WebView2, which Windows 10
and 11 bring, and it is made with [Wails](https://v3.wails.io).

```mermaid
flowchart LR
    I[Icon] -->|folder, or where qbs is in WSL| W[qbs-window.exe]
    W -->|asks for an address| Q[qbs.exe beside it, or qbs in WSL]
    Q -->|its page| W
```

Each release holds it for x86-64 and ARM64, as
`qbs-window_<version>_windows_<amd64|arm64>.exe` (the version without its `v`),
listed in `SHA256SUMS`. It is not signed. [`qbs app --icon`](../../INSTALL.md#the-icon-on-windows)
installs it, for a qbs in WSL or on Windows.

## Use

```text
qbs-window.exe C:\code
qbs-window.exe Ubuntu /home/me/.local/bin/qbs /home/me/code
```

With a folder of projects alone, it shows the `qbs.exe` in its own folder, and needs no WSL.
For a qbs in WSL it takes the distribution, the path of qbs in it, and the folder there.
[contracts/window-start.md](../../contracts/window-start.md) describes both. It starts qbs
when none runs for that folder, as
[contracts/app-address.md](../../contracts/app-address.md) describes. Starts for one
folder share a window; another folder gets its own.

Every start asks qbs again. While the same qbs runs, the window only comes to the
front and leaves the page as it is; after qbs was restarted or updated, it opens the
new one. When qbs or WSL does not start, or qbs says the page will not open here, the
window shows their words instead, and the next start tries again. A start that has
had no answer for 30 seconds is asked anew by the next one, and a page that did not
load is opened again. On a PC without WebView2, the page opens in the usual browser.

The window stays on qbs. A link to another site opens in the usual browser when its
address is `http` or `https`; any other is refused, and a box says why. A link to a file
or a spec opens in the window, with a Back button. Artifact pages open in a plain window
of WebView2's own, as does what you open with Ctrl or "Open link in new window".

WebView2 keeps its files in `%LOCALAPPDATA%\qbs\webview`, which may be deleted while
the window is closed.

## Build

On Linux or in WSL, with Go and no C compiler:

```sh
make window   # writes bin/qbs-window.exe, bin/qbs.exe, and the test bin/window-test.exe
```

The release builds it with the same `tools/build-window.sh`, which takes the
version as its last word. Its notices are in
[THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md); a new version of Wails, or of
anything built in with it, has to be named there.

## Tests

`make test` runs those that need no Windows. The test of the built program opens
real windows, most with a stand-in for `wsl.exe` or for the qbs beside the window, and
some with the real `qbs.exe`. Each has a folder of its own, and settings of its own there.
Run it on Windows, in a folder with the three files; for a moment it takes the keyboard:

```powershell
$env:QBS_WINDOW = "$PWD\qbs-window.exe"; $env:QBS_PROGRAM = "$PWD\qbs.exe"; .\window-test.exe "-test.v"
```

On GitHub's Windows machine they run with WSL switched off.

Whether a click brings the window to the front takes a person: Windows refuses it to
a program that nobody clicked.

Why it is a program of its own, and why Wails, is in
[docs/adr/0002-windows-window.md](../../docs/adr/0002-windows-window.md).
