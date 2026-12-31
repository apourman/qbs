# Finishing an update, contract 1

How one version of qbs asks another which version it is, and has it finish an update. The
new skills, agents and shared instructions are inside the new program, so an older qbs
replaces itself and then starts the new one to install them. Every later qbs keeps both.

## Which version

```sh
qbs --version
```

prints one line on standard output, `qbs <version>`, and ends with status 0. `<version>` has no
leading `v` and no spaces.

An update starts a downloaded qbs this way before it puts it in place, and again once it is there. It
refuses one that gives another answer. The page asks the program file this way when it changed while qbs ran.

## Finishing

```sh
qbs finish-update
```

It takes no arguments, reads nothing from standard input, and uses the environment that
`qbs sync` would. It updates each part that is installed to the one this qbs ships, goes on
when one fails, and can be run again.

**Standard output** has a line of plain text for each of those parts, in UTF-8. Show them to
the user as they are, and read nothing out of them. A part that was never installed has none.

**Standard error** has a line of plain text before a part is changed, which starts with `updating `
and names it, such as `updating the skills`. It can be shown as what happens now. A part that was
up to date has none. Leave out any other line there.

**The exit status** says how it went:

| Status | Meaning |
| --- | --- |
| 0 | Every installed part is up to date, or its line says what is left to the user. |
| 3 | At least one part failed, and its line says why. |
| Any other | This qbs cannot finish an update. One from before this contract ends with 1, and says on standard error that it does not know the command. |

For any other status, tell the user which commands update the parts that are left.

Do not start it as root for a user who ran `sudo`: it would fill the home folder of root.

## Later versions

A part may be added, removed or named otherwise. The command, its lines, those that
start with `updating `, and the meaning of 0 and 3 stay.
