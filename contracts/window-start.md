# Starting the Windows window

How the Windows window is started. It has two forms, told apart by the number of words. In both,
the window asks a qbs for its page, as [app-address.md](app-address.md) describes.

## For the qbs beside the window

From the icon that `qbs app --icon` makes on Windows, and from `qbs app --window` there:

```text
qbs-window.exe <folder>
```

`<folder>` is the folder of projects, as an absolute path in Windows, such as `C:\code`. The qbs
is the `qbs.exe` in the window's own folder. The window starts it as itself, without WSL.

A window from before this form says that it needs three words, so put a window and a qbs of the
same release there.

## For a qbs in WSL

From the icon that `qbs app --icon` makes in WSL, and from `qbs app --window` there:

```text
qbs-window.exe <distribution> <path of qbs> <folder>
```

| Word | Meaning |
| --- | --- |
| `<distribution>` | The WSL distribution that qbs runs in, as `WSL_DISTRO_NAME` has it. |
| `<path of qbs>` | The program that the window asks for an address, as an absolute path in that distribution. |
| `<folder>` | The folder of projects, as an absolute path there. |

## Later versions

An icon and the window it starts can be of different versions, since `qbs update` replaces the
window and leaves the icon as it is, and `qbs app --window` of a newer qbs starts the window
that is there. So the one word and the three words keep their order and meaning. A later window
may take more words, but has to work without them, and cannot have a form of one or three words
that means something else.
