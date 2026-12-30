# The Forgejo that comes with qbs

Forgejo is a code server: it keeps your projects with their whole history and shows them on pages
of its own. qbs can run one for you on this computer. In Setup choose **In the Forgejo that comes
with qbs** and press **Start it**. That makes [sandboxes](sandboxes.md) ready if they are not,
downloads about 80 MB more, and makes your account.

- **Only you, on this computer, can reach it.** Setup has a button that opens it, and shows the name
  and password it asks for. You can change the password there or in Forgejo.
- **It starts and stops with qbs**, and is at the same address each time.
- **It takes** about 0.3 GB of memory, 1 GB at most, and the disk space of what is saved in it. Setup
  shows both.
- **Your notes are saved in it** by themselves, [as docs/notes.md says](notes.md#saving-them-elsewhere).
- **If this computer breaks, what is in it is gone.** A copy on GitHub is the way to have a second one.
- **You have a Forgejo already?** Choose **On my own server** and connect it. qbs then turns its own
  off and starts no second one. On Windows, a new project's later pushes to yours use the token
  that you gave qbs, with no SSH key.
- **Turn off** stops it and keeps everything. To delete it for good, turn it off and delete
  `~/.qbs/forgejo`. That deletes every project that is saved nowhere else.

[docs/adr/0007-forgejo.md](adr/0007-forgejo.md) has the reasons.
