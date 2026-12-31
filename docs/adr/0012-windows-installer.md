# The installer for Windows is qbs itself

The release page holds `qbs-setup_<version>_windows_<processor>.exe`. It is `qbs.exe`, the
same bytes as in the archive, which installs itself when it is opened under that name. After
one yes it does what `qbs app --icon <folder>` does, so there is one way to install, gets the
window and the `qbs` for Linux from its own release, checked against `SHA256SUMS`, enters itself
in Windows's list of installed apps and opens. GoReleaser builds it, and
[installer.yml](../../.github/workflows/installer.yml) opens, updates and removes what it built
on a Windows machine.

## Why no packer

| | qbs itself | Inno Setup 6 | NSIS 3 |
| --- | --- | --- | --- |
| To download | 14 MB, and 16 MB more while installing | about 15 MB with all inside | about 15 MB with all inside |
| Licence | qbs's own | free, with a licence bought by choice for commercial use | zlib |
| Built | by the release as it is | on a Windows machine, which the release does not have | on Ubuntu, one more tool |
| Installing and removing | qbs's own code | a second way beside qbs's | a script that starts qbs's |
| Unsigned | warned about | warned about | warned about, and often taken for a threat |

The sizes of the packed ones are estimates; none was built. A packer would let the installer
work without the internet. qbs needs it anyway, for its sandboxes and its agents, and whoever
has the file has just downloaded it. Without the window's download the icon opens a browser
window, and without the other the first worker fetches it.

## No terminal

`qbs.exe` is a program for the terminal, so Windows opens one for whatever starts it: the
installer, and the uninstall from the list of installed apps. When that terminal holds no other
program, qbs lets go of it at once and does the work in a second qbs that is started with a
terminal that is never shown. The programs it starts, such as PowerShell, share that one, and
open none of their own. A qbs typed in a terminal shares it and prints there as before.

| Instead | Why not |
| --- | --- |
| The installer built again for the window subsystem (`-H windowsgui`) | It would install itself as `qbs.exe`, which a terminal then does not wait for or show. The installer would have to fetch another `qbs.exe`, and not work without the internet. |
| The same, with that mark changed in the installed copy | qbs would rewrite its own program file, which then differs from the release's. |
| A small starter that holds qbs | A second program to build, about twice the download. |
| `consoleAllocationPolicy` in a manifest | Windows 11 24H2 and newer only, and it needs a tool to make the manifest part of the program. |

The price: a terminal may be seen for a split second before it closes. A program that starts
itself with a hidden window is also something security tools watch for
([MITRE T1564.003](https://attack.mitre.org/techniques/T1564/003/)). Whether it makes Windows
Defender more likely to take the unsigned installer for a threat is not known.

## What follows

- The name decides: any `qbs-setup*.exe` without arguments installs. `qbs setup` does the same.
- The boxes are Windows's own, since someone who opens a file has no terminal, and so is the
  progress box, the one Windows shows while it copies files. It shows how far each of qbs's downloads is, and only that qbs is at work while
  WebView2 is installed or Windows Hypervisor Platform is switched on.
- The installer holds nothing of anyone else's but what `qbs` itself does: no Git, sandbox
  maker, Forgejo, image or agent. WebView2 is downloaded from Microsoft at a yes, checked for
  Microsoft's signature, and not packed, since no terms to pass it on were found.
- Nothing is signed. A certificate would change what Windows says, not how this works: the
  release would sign `qbs.exe`, the window and the installer.
