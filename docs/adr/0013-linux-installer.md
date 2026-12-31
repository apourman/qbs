# The download for Linux is qbs itself

The release page holds `qbs-setup_<version>_linux_<processor>`. It is `qbs`, the same program
as in the archive, which installs itself for the user when it is started under that name, as
on Windows ([ADR 0012](0012-windows-installer.md)). It puts qbs in `~/.local/bin`, its
licences in `~/.local/share/doc/qbs` and an icon in the desktop's menu, and opens. GoReleaser
builds it, and [package.yml](../../.github/workflows/package.yml) installs, updates and removes
what it built on Ubuntu and Fedora.

## Why no package

| | qbs itself | `.deb` and `.rpm` (nfpm) | AppImage |
| --- | --- | --- | --- |
| Installed by | two commands in a terminal | a double click or one command, with the password of an administrator | marking it as a program and opening it; some desktops need FUSE added |
| Where | the user's own folders | the system's, owned by root | wherever the file lies |
| Update from the page | works as it is | cannot: qbs may not write there, and there is no package source to update from | needs code of its own to replace the file |
| Icon in the menu | qbs writes it | the package holds it | needs code of its own, or a helper of the user's |
| Built | by the release as it is | by the release | one more tool, and its runtime's licence to pass on |
| Asks the system for what Git needs | no, qbs says when it is missing ([ADR 0011](0011-git.md)) | yes | no |

A package would keep qbs from updating itself, unless qbs ran the package manager as
administrator or the release kept a signed package source. Both are far more than the
installation is worth.

## What follows

- The name decides: any `qbs-setup*` without arguments installs. `qbs setup` does the same.
- Running it is the yes, so it asks nothing. A browser saves a download without the right to
  run it, and many desktops open no program on a double click, so INSTALL.md gives the two
  commands.
- `qbs uninstall` takes away only what this installed, known by the licences it put there. A
  qbs built or copied by hand is left alone.
- In WSL it is not offered: there `qbs app --icon` puts the icon on Windows.
