# Sandboxes

Sandboxes are small Linux virtual machines for agents to work in, apart from your files and your
home network. [Workers](workers.md) are agents that build backlog items in them. Setup makes them ready with one press, and
`qbs sandboxes setup` does the same.

- **It needs** Windows 10 or 11 with Windows Hypervisor Platform switched on, or Linux with KVM.
  Setup says what is missing and how to switch it on.
- **It downloads** what runs them, Debian, and Claude, Codex and OpenCode from their makers.
  That is about 0.9 GB and takes a few minutes, once. Nobody is signed in to anything. A second sandbox then starts in seconds.
- **It takes** about 2 GB of disk, and about as much for each sandbox. Setup shows what everything
  takes now.
- **Each sandbox gets** 4 GB of memory, up to 8 while it runs, and at most 32 GB of disk. You can
  change that. qbs starts none that the computer has no memory left for.
- **Remove** ends every sandbox and deletes all of it, `~/.qbs/sandboxes`. The
  [Forgejo that comes with qbs](forgejo.md) runs in one too: it stops, and keeps what is saved in it.

[docs/adr/0005-sandboxes.md](adr/0005-sandboxes.md) has the reasons.
