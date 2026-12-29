# Working with sessions

Opening files, picking a session back up, starting a new one, renaming
folders, deleting.


`e` hands the file under the tree cursor to your own editor — in a replay, in
the split, in the tree, or from an open diff. Without a tree beside it, `e` in a
replay opens whatever file the current step touched.

It opens **at the line that changed**, taken from the first hunk of the most
recent change up to where the replay has reached, so you land on the work rather
than on line 1. A new file has no hunks to read a line from, so that one opens
at the top.

The editor is whatever you already use: `$VISUAL`, then `$EDITOR`, then the
first of `nvim`, `vim`, `vi` or `nano` found on your PATH (`notepad` on
Windows).

**`e` takes the terminal and hands it back when you quit**, the way `$EDITOR`
behaves in `git commit` or `crontab -e`. Verbose comes back on the same step,
with the same tree row selected.

**`E` opens it beside verbose instead** — a tmux pane where there is one,
otherwise a new terminal tab. Useful when you want the diff still on screen,
but it is the explicit choice rather than the default: a new pane is created
each time, so opening four files leaves four panes, and verbose cannot tell
when you have finished with them.

Playback stops either way, so a replay is not several minutes further on when
you return.

**No editor is required to run verbose.** None of this is reached unless you
press `e`, and nothing is added to the build. Anything your editor brings — an
LSP, Copilot, your own bindings — comes with it, which is the point: verbose has
no business growing an editor of its own.

Two things it will not do. A file the session touched that has since been
deleted is **not** opened, because an editor given a missing path silently
creates an empty buffer that reads as lost work; the tree grafts those files
back in and marks them `(gone)`, so the path on screen is not proof of a file on
disk. And only vi-family editors are told which line to open — an editor that
does not understand `+41` treats it as a second filename and opens a blank
buffer called `+41`, so verbose would rather lose the jump than do that.

## Picking a session back up

`c` in a replay or the tree opens the **continue panel**: what the session last
said, and a box to reply in. Type, press enter, and the CLI opens **beside**
verbose — a tmux split where there is one, otherwise a new terminal tab (see
[where "beside" is](#starting-a-new-agent)) — with
that session resumed and your reply already sent. The replay, the tree and your
place in them stay on screen.

An empty reply is a plain resume, which is what `c` has always done. Claude
sessions resume with `claude --resume <id> "<reply>"`; Codex with
`codex resume <id> "<reply>"`; pi with `pi --session <id> "<reply>"`;
Copilot with
`copilot --resume <id> --interactive "<reply>"` (`--prompt` would run the reply
and exit); OpenCode with `opencode --session <id> --prompt "<reply>"`.

The reply is handed to the CLI rather than run inside verbose. Verbose reads
transcripts; running a session in-process would mean carrying a PTY and an ANSI
parser to end up with a worse tmux.

A subagent's own transcript cannot be replied to — open its parent session —
and neither can one that recorded no working directory, since there would be
nowhere to start the CLI. The panel says so rather than failing quietly.

## Starting a new agent

`n` in the sessions list, a timeline or the project view opens the **launch
panel**. It starts on the folder and agent of the session under the cursor;
tab (or ↑/↓) moves between the fields, ←/→ changes one:

- **Folder**: every folder a session has run in that still exists, most
  recently used first, then **+ new folder**. That one adds two fields:
  **Under**, the folders your projects already live in (most recent first)
  and then your home folder, and **Name**, typed. A name starting with `~` or
  an absolute path is taken as it is; `..` is refused. Enter creates the folder
  (or uses it, if it already exists) and starts the agent in it. The panel opens
  on a new folder when the session under the cursor ran in your home folder,
  or when verbose has seen no folders yet, rather than starting in home.
- **Worktree** (only for a folder in a git repository): *off* runs in the
  folder itself; *new worktree* gives the agent a git worktree of its own, so
  two agents in one repository do not edit the same files. Its **Name** is
  optional; left blank it is the agent and the time (`codex-1128-1432`). Claude
  Code makes the worktree itself (`claude --worktree <name>`); for the other
  agents verbose runs `git worktree add` on a new branch `worktree-<name>`.
  Either way it lands in `<repo>/.claude/worktrees/<name>`, and one already
  there is reused. Add `.claude/worktrees/` to the repository's `.gitignore`,
  or the main checkout lists them as untracked.
- **Agent**: claude, codex, opencode, copilot or pi.
- **Mode**: *agent* runs the prompt as typed. *orchestrator* (Claude Code
  only) adds a brief to the system prompt, through
  `--append-system-prompt-file`, telling it to plan the work, hand the pieces
  to subagents, check what they report, have the result reviewed and stop for
  the decisions that are yours. The brief is written to
  `<user cache dir>/verbose/orchestrator.md` on each launch.
- **Prompt**: what it should do. Enter with nothing typed opens the CLI
  empty, which is what `n` did before the panel existed.

Enter starts it beside verbose, the same way `c` does, and it appears in the
list as soon as it writes its first line.

**Where "beside" is**: a tmux split inside tmux; a new tab in the same window
in Windows Terminal; a new tab in iTerm2; a new window in Terminal.app.
Anywhere else verbose hands its own terminal to the CLI and comes back when it
exits. That includes the terminal inside PyCharm or VS Code, even when the
editor was started from iTerm2 and still carries its environment. Windows Terminal re-reads the command line it is given, so verbose
escapes `;` (which would start a second wt command) and quotes (which it would
drop) for it, and resolves npm shims such as `codex.cmd` to their full path.

### From the command line: `verbose start`

The same launch without the panel, for a script or a service with no terminal
of its own (pidash's reporter uses it to start agents from orchestrator.home):

```bash
verbose start -dir ~/src/app "fix the login bug"
verbose start -dir ~/src/app -worktree -agent codex "try the new parser"
verbose start -dir ~/src/app -remote-control -title login-fix "fix the login bug"
verbose start -dir ~/src/app -resume 0b9c6a1e-5d2f-4c8a-9e3b-7f1a2b3c4d5e
```

- `-resume <id>` reopens a session where it left off instead of starting one,
  with its own CLI's spelling (`claude --resume`, `codex resume`,
  `pi --session`, ...): the id as verbose shows it says which agent, so
  `-agent` is ignored. It goes with `-dir`, `-title`, `-remote-control` and
  `-in`; not with a worktree, orchestrator mode or a prompt, which would make
  it something other than what it was. **A Claude Code session that is open
  in a running process is refused**: a second copy would write to the same
  conversation.

- `-agent`, `-mode`, `-worktree` and `-worktree-name` are the panel's fields.
  The folder must already exist; `verbose start` never creates one.
- `-remote-control` (Claude Code only) starts it with `--remote-control
  <title>`, so claude.ai and the Claude app can reach it. It needs a Claude
  login with a subscription; on API billing the session starts without it.
- `-title` names the session; left out, it is the folder and the time (or the
  worktree's name).
- It opens in a **new Windows Terminal tab** on Windows, a **Terminal.app**
  window on a Mac, and a **detached tmux session** anywhere else, whatever
  terminal verbose itself is in; `-in wt|tmux|terminal` picks one. The tmux
  session is named after the title (`tmux attach -t <title>`), runs the agent
  through your login shell so it has your `PATH`, and is checked a moment
  later: an agent that exits at once is reported as a failure.
- Run from inside a Claude Code session, it clears the markers Claude Code puts
  on everything it runs (`CLAUDE_CODE_CHILD_SESSION` and the rest). Otherwise
  the new session takes itself for a child of that one and saves no transcript.
- A folder Claude Code has not been told to trust stops at the trust question,
  which nobody may be there to answer. Trusting a parent folder once (run
  `claude` there and say yes) covers every folder under it, worktrees
  included.

## After renaming or moving a folder

A transcript records the folder it ran in by its full path, so renaming the
folder leaves its sessions pointing at nothing: the CLI cannot be started there,
and the tree has no files to show. Run `verbose relink` in the folder's new
location:

```
$ cd ~/work/new-name
$ verbose relink
Folders that no longer exist, best match first:
  1. /Users/me/work/old-name
     3 sessions · last active 2d ago · 12 of 14 files found here
  2. /Users/me/scratch
     1 session · last active 3w ago · 0 of 2 files found here

Relink which to /Users/me/work/new-name? [1]
```

There is no need to remember the old name. Verbose lists every folder its
sessions ran in that no longer exists, and ranks them by how many of the files
those sessions touched are sitting in the current folder. A renamed folder keeps
its contents, so the right one is normally first. Enter only picks it when at
least half of its files are found; otherwise, choose by number.

```bash
verbose relink old-name        # skip the list: a folder's name or full path
verbose relink -y              # take the best match without asking
verbose relink -list           # what has been relinked
verbose relink -remove <old>   # undo one
```

The list is made from the folder each session *ended* in, so two renames never
appear in it: a name a folder only had part-way through a session, and a parent
of many folders. Name those in full with `-from`:

```bash
# a folder renamed twice during one session: link the middle name as well
cd ~/work/new-name && verbose relink -from ~/work/middle-name

# a renamed home directory: one link covers every folder under it
verbose relink -from /Users/old-me -to /Users/me
```

`-to` is the new location when that is not the current folder. A link for a
folder wins over one for its parent, so a project that also moved keeps its own
link. `-from` refuses a folder that still exists, because its sessions are not
lost.

The transcripts are not changed. The link is kept in
`~/.config/verbose/relinks.json` and applied as verbose reads each session, so
continuing, the tree, diffs and `e` all use the new location. Restart verbose
if it was already open. Claude Code needs no help with this, because
`claude --resume <id>` finds a session from any folder.

## Deleting sessions

Press `d` on a session and confirm with `y` — any other key cancels.

Claude Code transcripts are files, so they are **moved to the Trash** along with any
todo lists belonging to the session, and can be restored from there.

Where "the Trash" is depends on the platform: `~/.Trash` on macOS, the
freedesktop location (`$XDG_DATA_HOME/Trash/files`, or `~/.local/share/Trash/files`)
on Linux. **On Windows it is not the Recycle Bin** — the Recycle Bin needs a
shell API call that verbose does not make, so files land in
`%USERPROFILE%\.local\share\Trash\files` instead. They are recoverable, just
not through the usual restore.

Codex and Copilot sessions **cannot be deleted from verbose**. Each lives in a
database the agent itself holds open, and neither CLI has a delete to hand the
job to — `copilot sessions` offers only `import`. Pressing `d` says so rather
than asking a question whose yes could not be honoured.

OpenCode sessions live as rows in one shared SQLite database, which is unsafe to write
to underneath a running OpenCode. Deletion is handed to `opencode session delete`, so it
needs the `opencode` CLI on your PATH and is **permanent**. The confirmation prompt says
which of the two applies before you commit.

---

[← back to the README](../README.md)
