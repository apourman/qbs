# Getting everything back

On a new computer, or after something was lost, qbs brings back the projects and notes that have a copy
online. In `qbs app`, connect GitHub in Setup, and your own Forgejo if you have one on another computer.
Then open **Bring one in**, and there **Get everything back**.

- **Look for copies** asks those servers what they have. qbs asks nothing before you press it.
- **Projects with saved notes** are ticked. Your other repositories are listed below them, since qbs
  cannot tell whether they were projects.
- **Your notes were in a repository with another name** than `qbs-notes`? Write that name and look again.
- **Bring back** gets one after the other: the code with all its commits, branches and tags, then the notes with
  the earlier versions that were saved and what Claude remembers. If Setup has your code in a Forgejo, a project
  from GitHub is saved there as well.
- **A project of whose code qbs finds no copy** is not ticked. If you tick it, its notes come back with an
  empty code folder. Look first whether its code is among your other repositories, under another name.
- **A project that is here already** stays as it is, and so does each of your own notes that has
  something else in it than the saved one. The page names those.
- **Large files that Git LFS keeps** come by themselves when Git LFS is on the new computer. Otherwise the page
  says how many are only small text files. To get those, install Git LFS from [git-lfs.com](https://git-lfs.com),
  then run `git lfs install` and `git lfs pull` in the project's folder. For a project from GitHub that is now saved in a Forgejo, the
  page also says which of its large files that one lacks, and what gets them there.
- **Something failed?** The page says what. Press **Bring back** again, now or later, and it goes on from there.

## The other computer

qbs turns nothing on by itself on the new computer. Two that both save on GitHub would undo each
other's work. Once qbs no longer runs on the old one:

- turn on your notes on GitHub in Setup. They go on in the same branches.
- switch on the copy on GitHub on each project's page.

If the old one saves its notes there after that, it stops and says that something else changed them.

## What no copy has

The same page lists, under **Only on this computer**, each project and its notes that would be gone if this
computer broke today. Look there before it does. No copy ever has:

- work that is in no commit, and commits and branches that you did not send;
- large files that the project's page says are not in Forgejo, and in a copy on GitHub that Forgejo makes, all of them;
- files that Git leaves out, such as `.env`;
- notes that qbs [did not save](notes.md#saving-them-elsewhere): with something like a password, too large, or kept
  here by you, and the versions of them;
- chats, workers and their sandboxes;
- what you wrote in Forgejo itself, such as issues;
- your sign-ins, Setup, and what you chose about single files and projects.

The Forgejo that comes with qbs is on this computer, so it counts as no copy.

[docs/adr/0008-saving-notes.md](adr/0008-saving-notes.md#getting-them-back) has the reasons.
