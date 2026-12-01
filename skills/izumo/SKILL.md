---
name: izumo
description: Work on multi-repo tasks with the izumo CLI, one folder per task with one git worktree per repo. Use when the current directory, or a parent, has a .izumo file and the user starts, resumes, extends, checks or finishes a piece of work, asks about pull requests, CI, what shipped or what is running, or wants a task's app running ("start task X in A and B", "this also needs repo C", "how are my tasks?", "clean up what shipped", "get it running so I can check it").
---

# izumo

Installed as the Claude Code plugin, `izumo` is already on your Bash PATH. Otherwise it
must be on PATH; if it is missing, point the user to https://github.com/migueww/izumo#install.

## Rules

- **Never edit the source clones** at the root. All work happens in `tasks/<task>/<repo>`.
- **A repo the task only reads** (the back end whose payload the front needs, another
  service's contract): `izumo add <repo> --ref` from inside the task folder. It lands in
  the task, detached on the task's base, without a branch; never edit it. Run `izumo pull
  <repo>` before reading it again later, so you don't read stale code. If the task turns
  out to change it, `izumo add <repo>` (no `--ref`) turns it into a worktree on the task's
  branch. Outside a task, read the root clone after `izumo pull <repo>`; if that says the
  clone is on some other branch, tell the user what you read may not be the base branch.
- **Starting work:** `izumo new <task> <repos...>`, with `--branch` when the user or the
  team convention names the branch. Write the user's request into the first section of
  `TASK.md` (the goal; the root's template may name its sections in another language)
  right away. `new` and `add` print the base's latest commits and the repo's open PRs on
  stderr: before writing code, read them, and if the work already landed or is under way
  in a PR, stop and tell the user.
- **Session started at the root?** Then the task's worktrees are outside the session's
  folders, and an app that ties pull requests to sessions (the Claude desktop app: its PR
  bar, Auto-fix) can't match the task's PRs to it. After `izumo new`, `add` or `adopt`, and
  when you pick a task up again in a new session, add each worktree (`<path>/<repo>`, with
  `path` from `izumo ls <task> --json`) to the session's folders, if your client lets you
  (`request_directory` in the desktop app). The grant doesn't survive a restart.
- **Existing worktree made by hand?** `izumo adopt <path> --task <task>` moves it into a
  task (creating the task if needed) instead of starting over.
- **Scope grows:** `izumo add <repo>` from inside the task folder, then add one line under
  Decisions saying why the repo joined.
- **Scope shrinks:** `izumo drop <repo>` from inside the task folder, never `git worktree
  remove` or hand edits to the workspace file. Add one line under Decisions saying why the
  repo left. A repo that belongs to another task moves with `izumo adopt
  tasks/<from>/<repo> --task <to>`.
- **Renaming a task or changing its base:** `izumo mv <task> <new-name>`, `izumo base
  <branch>`. Never rename task folders or edit `.task` by hand: git tracks the worktree
  paths.
- **TASK.md holds only what git can't tell:** goal, status / next step, decisions, open
  items. Never list repos, branches or PRs there; `izumo ls <task> --json` has them.
- **Before ending a session**, update "Status / next step" with the next thing a person
  does ("test a handover in hml", "decide the template item"), never PR or merge state:
  that changes after your session ends, and `izumo ls` always has it right.
- **Same command in every repo** (tests, lint, `git status`): `izumo run -- <command>` from
  inside the task folder, instead of a loop. It fails if any repo failed and names them.
- **State:** `izumo ls <task> --json`. Add `--fetch` when freshness matters (after a
  merge or promotion). The `agent` field comes from this plugin's hooks; don't write
  `.agent` yourself; `stale: true` is a `working` session that most likely died. `conflict: true` means the open PR can't merge into its base. A repo
  in `prod` often has an empty `pr`: once its commits are in prod, izumo doesn't ask
  GitHub, so don't report its PR as missing.
- **Removing:** only when the user asks. Name the task: `izumo done <task> --dry-run` (or
  `rm <task> --dry-run`) first, show the result, then run it for real. Bare `izumo done`
  sweeps every task; use it only when the user asks to clean up everything that shipped. Never work around a refusal
  by committing, pushing or deleting files on your own; report what blocked it. Use `rm
  --discard` only when the user said to throw that work away; run it with `--dry-run`
  first and show what would be lost. A
  removal that stopped halfway finishes by running the same command again.
- **Dev servers:** before starting one (`pnpm dev`, `npm start`...), check `izumo ls <task>
  --json`: if the repo already has one in `servers`, use its port instead of starting
  another. When you no longer need a server you started, `izumo stop <repo>` from inside
  the task folder; don't stop servers you didn't start unless the user asks. When a
  removal's dry run says it would also stop servers (`and stop node on :3000 ...`), ask the
  user before the real run, then pass `--stop`, or `--no-stop` if they want them left
  running. Without either flag the removal refuses, since you have no terminal.
- `TASK.md` is local. When opening a PR, carry the decisions reviewers need into its
  description. A task with PRs in several repos: link each PR to the others in its
  description ("Part of: web-front#42"), so a reviewer sees the whole change; their URLs
  are in `izumo ls <task> --json`.
- **Task trackers:** when `TASK.md` links a card (ClickUp, Linear, Jira...) and you have that
  tracker's tools, report progress there from `izumo ls <task> --json` (PR opened, merged
  into the base, in prod), never from memory of what you did.
