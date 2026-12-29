# Starting the Windows window

How qbs starts the Windows window, from the icon that `qbs app --icon` makes and from
`qbs app --window`:

```text
qbs-window.exe <distribution> <path of qbs> <folder>
```

| Word | Meaning |
| --- | --- |
| `<distribution>` | The WSL distribution that qbs runs in, as `WSL_DISTRO_NAME` has it. |
| `<path of qbs>` | The program that the window asks for an address, as an absolute path in that distribution. |
| `<folder>` | The folder of projects, as an absolute path there. |

qbs starts it only for paths of letters, numbers, spaces and `/._~@+=:,-`, since the window
hands them to the user's login shell. The window then asks that qbs for its page, as [app-address.md](app-address.md) describes.

An icon and the window it starts can be of different versions, since the window is replaced
only by `qbs app --icon`, which also makes the icon anew, while `qbs app --window` of a newer
qbs starts the window that is there. So these three words keep their order and meaning. A
later window may take more words, but has to work without them.
