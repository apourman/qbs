# The Windows window

A small Windows program that shows the page of `qbs app` in one window of its own,
while qbs itself runs in WSL. Starting it again brings the window to the front;
closing it ends the program, and qbs goes on. It needs WebView2, which Windows 10
and 11 bring, and it is made with [Wails](https://v3.wails.io).

```mermaid
flowchart LR
    I[Icon] -->|distribution, path of qbs, folder| W[qbs-window.exe]
    W -->|asks for an address| Q[qbs in WSL]
    Q -->|its page| W
```

No release has it yet, and nothing installs it. Links to other sites open in a bare
window.

## Use

```text
qbs-window.exe Ubuntu /home/me/.local/bin/qbs /home/me/code
```

It takes the WSL distribution, the path of qbs in it, and the folder of projects. It
starts qbs when none runs for that folder, as
[contracts/app-address.md](../contracts/app-address.md) describes. Starts for one
folder share a window; another folder gets its own.

Every start asks qbs again. While the same qbs runs, the window only comes to the
front and leaves the page as it is; after qbs was restarted or updated, it opens the
new one. When qbs or WSL does not start, or qbs says the page will not open here, the
window shows their words instead, and the next start tries again. On a PC without
WebView2, the page opens in the usual browser.

WebView2 keeps its files in `%LOCALAPPDATA%\qbs\webview`, which may be deleted while
the window is closed.

## Build

On Linux or in WSL, with Go and no C compiler:

```sh
make window   # writes bin/qbs-window.exe, and its test bin/window-test.exe
```

## Tests

`make test` runs those that need no Windows. The test of the built program opens
real windows, with a stand-in for `wsl.exe`. Run it on Windows, in a folder with
both files; for a moment it takes the keyboard:

```powershell
$env:QBS_WINDOW = "$PWD\qbs-window.exe"; .\window-test.exe "-test.v"
```

Whether a click brings the window to the front takes a person: Windows refuses it to
a program that nobody clicked.

Why it is a program of its own, and why Wails, is in
[docs/adr/0002-windows-window.md](../docs/adr/0002-windows-window.md).
