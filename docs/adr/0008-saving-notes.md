# Saving the notes elsewhere

The [versions of the notes](0004-note-versions.md) are on one disk. So qbs also saves the notes in
Forgejo, whether that is [the one that comes with it](0007-forgejo.md) or the user's own, and on
GitHub if the user wants. The notes are private, so what may leave the computer matters more here
than anything else.

## What is sent is a history of its own

The versions themselves are never sent, since a version that somebody made by mistake stays among
them. For each place, qbs builds another history from them, in the same repository
(`refs/qbs/forgejo` and `refs/qbs/github`), and sends only that. Each time it begins anew at the last
commit that arrived in that place. So nothing that was made for another place, or that did not
arrive, goes along: what the Forgejo on this computer once had says nothing about GitHub.

- It ends with the notes as they are now, except those that are left out.
- **A file that seems to hold a key or a password is left out**, in its present version and in every
  earlier one up to the last that seems to hold one. Once the user has taken the key out, the
  versions from then on go along. A file that was saved before and gets a key is taken out again;
  what was already sent stays in the history there.
- **A file that was deleted, or was kept here, before it was saved in that place** is in none of it, nor
  is the earlier name of a renamed one, also when a later file has its name. A loose note whose folder
  has become a project's is that project's, and a folder among the loose notes whose card does not say
  yes is not among them, however deep it lies.
- Its commits have no message and no name of the user, as those of the versions.

`Copying` in `core/notes/domain/` decides what goes, and `git fast-import` makes it, which takes no more
room than the commits. What arrived is never rewritten. qbs writes down what it is about to send, and when
it does not hear whether that arrived, asks before it goes on.

## What seems to be a key or a password

`core/notes/domain/secrets.go` looks at each new content before it goes into the copy, and at names:

- the 221 rules of [gitleaks](https://github.com/gitleaks/gitleaks), as a file that
  `tools/build-secret-rules.sh` makes from a release of it. As a library it would bring dozens of
  dependencies, and as a program it would be one more thing to install. The rules need only Go's
  own regular expressions. Unlike gitleaks, qbs leaves no kind of file out, and
  `gitleaks:allow` in a note means nothing;
- what people write beside or below a password, such as `Password: …`, a column of a table, a PIN, or an
  address with one in it, which gitleaks mostly lets through;
- files that programs keep keys in, such as `.env`, `id_ed25519` and `.pem`;
- files in a note folder that is not the project's own: neither with its code, nor in its folder in the
  notes folder, nor where Claude keeps its memories by itself. A link can come with the code and lead to
  the notes of a project that stays here, and Claude's settings can name one folder for the memories of
  all projects. The user's yes or no for one of them counts for all in that folder, a yes
  not for files with a key. Of a kind of notes that ever was in such a folder no earlier version goes, only
  each file as it is on the disk;
- files that it cannot look into, such as an archive or a PDF. Pictures go, and qbs looks through
  the text in them but does not see what they show.

It would rather name a file that holds none than miss one, and no rule finds all. The page names the
file, the line and the kind, and never the key. The user can take the key out, say that there is none,
which counts for just what was found, or keep the file here. A first look at 60 MB takes half a
minute; later ones read only what is new.

## Where it goes

**One private repository on each server**, `qbs-notes` until the user names another, **with a branch
for each project** and one for the notes of none. A branch has the name of the repository of the
versions, so it stays after a rename. One repository means one to look after and to keep private, and
the user can choose one that they have: nothing else in it is touched. A branch can be deleted alone
when a project should no longer be there, and to get versions back is to fetch it as `main`.

- **GitHub is asked before every push** whether the repository is private, and only a clear yes lets
  anything go. So is Forgejo, which must also have no push mirror for it, since that would send the
  notes on to where qbs asks nobody.
- **A Forgejo on this computer gets all projects**, without a question, since nothing leaves the
  computer. That is one at `localhost` or a loopback address.
- **Everywhere else a project goes only after a yes** for that project. That is GitHub, and a Forgejo on
  another computer. The user is asked when they turn it on, and on Home about each project that
  comes later. The card's `save-online` has the answer where there is a card, and a `no` in any
  card of the project counts. A `project.md` beside the code is no card, since it can come with a
  repository that somebody else made. qbs remembers the answer beside the versions too, so that a lost
  card opens nothing. A card that says yes loses its `save-online-asked: false`, so that a later `false`
  counts. After a no on the page, a yes counts only from a card that was written later: one that comes
  back with a drive gets the no. Nor does a yes from before count for a new project at the path, or
  with the name, of one that was deleted or renamed ([ADR 0004](0004-note-versions.md)).
  Of a project without a yes nothing is sent, not its name either.
- **Nothing is overwritten or deleted**, and nothing there changes anything here. When somebody
  changed or deleted a branch or the repository, qbs stops, says so, and waits for a press on
  **Begin again**. That makes what is missing anew, and goes on in a new branch beside a changed one.
- Git runs without the user's hooks, takes no other address for the one that was asked about, and
  follows no redirect. No key is in an argument or on the page.

A choice that changes while notes are sent counts at once for what is still to go.

GitHub is asked only when there is something new for it, after the user turned that on.

## When

Every two minutes while qbs runs, five after a failure, and at once after a change on the page. With
the look for versions each minute, a change is saved within ten minutes. Home says when that fails: at
once for what the user has to settle, and after ten minutes when a server does not answer.

A qbs that is told to stop cuts off what it is sending, since that could take minutes, and waits up to
ten seconds for the rest of the save, such as a copy that it is making. The next save asks whether what
was cut off had arrived.

## Getting them back

[Getting everything back](../getting-back.md) is the guide. A list of the branches is all there is to go by:

- **A branch begins with the project's name,** so that is how its notes find their code, whatever stands
  between the words: `my_app` is `my-app` on a server. Of two branches
  of one project, from two computers, the latest counts. Branches with another kind of name are not qbs's.
  To list them, qbs gets the last commit of each, without files where the server can leave those out: only
  a commit says when it was made.
- **The branch becomes the versions here,** so its history goes on. `qbs-saving.json` names it as what
  arrived there last, and once the user turns saving on, the next commit goes on top. Where this computer
  has versions of that project already, or cannot have the name of one of its files, only the files come, and
  the page says so.
- **A note that is here with something else in it stays,** and the page names it. A project counts as brought
  back only once every step is done, so a second try repeats what failed and overwrites nothing.
- **The branch is not trusted.** Whoever can write to the repository can put anything in it. Git checks what
  it gets, and only what qbs would keep versions of is written, each note inside its own folder and
  through no link. Among the loose notes no project's card or note folder comes back: a card says what
  may go online.
- **Nothing is turned on.** The other computer may still save, and two push mirrors with `git push --mirror`
  delete each other's branches. So the user turns each on once the other computer is out of use.

A project from GitHub is saved in the Forgejo of the new computer with every branch and tag, not only those
that qbs sends by itself. Without them, switching the copy on would be refused, since it would delete the rest.

## What it does not do

- **Files too large for versions** are saved nowhere, and the page lists them with their folder. The
  user is still to choose a second place for them.
- Pictures beside loose notes have no versions, so they are not saved either.
- Claude's settings are not saved. What it remembers about a project is among its notes.
- Turning a project off does not delete what was saved of it. The page links to the branch.

## Where the code is

`BringBackUseCase` in `core/workflows/` runs the steps of `projects/` and `notes/` for one project.
`notes/` has the rules, the copy and the use cases. `projects/data/notes.go` sends, as both servers and
their sign-in are that feature's; `notes/` knows them as `Server`, which `cli/cmd/qbs/` gives it. Where
notes are saved is in `~/.config/qbs/saving.json`, and what was chosen and sent of a project in
`qbs-saving.json` in the folder of its versions, which is not sent.
