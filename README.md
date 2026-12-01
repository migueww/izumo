<p align="center"><img src="docs/icon.svg" width="112" alt=""></p>

<h1 align="center">izumo</h1>

**One folder per task, one git worktree per repo.** For people (and agents) who work
across many repos at once, and whose tasks grow mid-way: you start in two services,
find out a third needs a change, and finish in a fifth.

![A task starts in billing-service and web-front and takes in infra; ls, with two other tasks under way, shows a summary, the task that needs you first, each repo's stage and the dev servers running from it, and the task that shipped folded at the end; stop takes a server down; done sends the shipped task home, keeps this one until web-front ships, then asks before stopping the last server and sees it off](docs/demo.svg)

```
root/                     ← your clones: fetch only, nobody works here
├── .izumo
├── billing-service/
├── web-front/
└── tasks/
    └── rollout-flag/     ← one task: everything it touches, nothing else
        ├── TASK.md       ← goal, status, decisions (what git can't tell)
        ├── rollout-flag.code-workspace
        ├── billing-service/   (worktree, branch rollout-flag)
        └── web-front/         (worktree, branch rollout-flag)
```

When every repo of the task has reached production, `izumo done` archives `TASK.md`
and removes the worktrees and branches. It refuses if any work would be lost.

## Install

**Claude Code:** the plugin puts `izumo` on Claude's PATH and adds the skill that teaches
it. Run this in a session:

```
/plugin install izumo --marketplace migueww/izumo
```

On Claude Code older than 2.1.275, run `/plugin marketplace add migueww/izumo`, then
`/plugin install izumo@izumo`. Updates from third-party marketplaces are off by
default: turn them on in `/plugin` → Marketplaces, or run
`/plugin marketplace update izumo`.

**Your own terminal** (also what other agents use): download the binary for your system
from the [latest release](https://github.com/migueww/izumo/releases/latest), rename it to
`izumo` (`izumo.exe` on Windows) and put it on your PATH. Or, with Go:

```sh
go install github.com/migueww/izumo/cmd/izumo@latest
```

Needs git ≥ 2.29, and bash, which reads `.izumo` (on Windows, Git for Windows' bash).
Optional: [`gh`](https://cli.github.com), for PR state and squash-merge detection.

The plugin's `bin/izumo` is a small script that downloads the release binary on first
use, checks it against the release's checksums and keeps it in `~/.cache/izumo`. With a
logged-in `gh` it also checks the binary's build attestation, the proof that this repo's
release workflow built it; `gh attestation verify <file> --repo migueww/izumo` does the
same for a binary you downloaded by hand.

**Windows with Smart App Control on** blocks the binary, which isn't signed yet. Until it
is, use the bash version from the [`bash` branch](https://github.com/migueww/izumo/tree/bash),
which gets bug fixes:

```sh
curl -fsSL https://raw.githubusercontent.com/migueww/izumo/bash/bin/izumo -o ~/.local/bin/izumo
```

## Use

```sh
cd ~/code && touch .izumo                     # mark the multi-repo root once

izumo new rollout-flag billing-service web-front
cd tasks/rollout-flag/web-front
izumo add infra                               # the task grew; task inferred from cwd
izumo                                         # same as izumo ls: every task, repo, branch and stage
izumo done --dry-run && izumo done            # remove what has shipped
```

| Command | Does |
|---|---|
| `new <task> [repo...] [--branch B] [--base BRANCH]` | Creates `tasks/<task>/` with a worktree per repo, `TASK.md`, `AGENTS.md`, `CLAUDE.md` and a VS Code workspace. Uses `B` if it already exists locally or on origin, else creates it from the base. `--base` can be another task's pushed branch, to stack on it; repos without it start from their default branch and say so. On a terminal it says what gathered, on stderr: stdout is only the path. |
| `add <repo...> [--task T] [--ref]` | Adds repos to a task. `--ref` adds one the task only reads (the back end whose payload the front needs): detached on the task's base, no branch, no `post_add`, and `done` doesn't wait for it. Adding it again without `--ref` turns it into one the task works on. On a terminal it says what joined, on stderr. |
| `drop <repo...> [--task T] [--stop\|--no-stop]` | Takes repos out of a task: removes the worktree and the local branch. Refuses if work would be lost. |
| `adopt <worktree...> [--task T]` | Moves worktrees you made by hand, or a repo from another task, into a task. Creates the task if needed, on the first worktree's branch. |
| `mv <task> <new-name>` | Renames a task. Branches keep their names, since they may have PRs open. |
| `base <branch> [--task T]` | Changes the branch a task is based on: repos added later start from it, and stages compare against it. Existing worktrees aren't rebased. |
| `ls [task...] [--json] [--fetch]` | Stage per repo: `empty` (no commits yet), `wip` (commits only here), `pushed` (no PR yet), `pr` (open, with review decision, CI and conflicts with its base: `approved`, `changes-requested`, `ci:failing`, `conflict`...), `base` (merged, not shipped), `prod`, or `ref` for a repo only read (with `3-behind` when its base moved on). Plus modified and untracked files, unpushed commits, the ports its dev servers listen on and for how long (`serving:3000 (2h)`, the port a link to it where the terminal shows links), what the task's agent is doing, and `[ready: izumo done]` when `done` would take the task. Reads the last fetch unless you pass `--fetch`. On a terminal it fits the screen: a vermilion bar as the repos gather, a summary line, the tasks that need you first (changes requested, failing CI, a conflict, unpushed commits, a branch pushed over a day ago with no PR, shown as `no-pr (2d)`, an agent waiting), `empty` and `ref` repos with nothing to show folded into one line, servers up for over two days in red, goals cut at the width, PRs as `#123` links, and the tasks `done` would take folded at the end under `⛩ ready to go home`, one line each, then `⛩ waiting for prod`: the repos whose base has commits prod doesn't yet, and how long the oldest has waited; piped, every task keeps its rows and whole goal. Plain `izumo` runs it. |
| `done [task...] [--dry-run] [--stop\|--no-stop]` | Fetches, then removes tasks whose repos are all in `prod` or `empty` (at least one in `prod`). No args: sweeps all tasks. On a terminal it sees each one off (`⛩ <task> went home`), and a sweep skips the tasks still in progress and ends with a count. |
| `rm <task...> [--dry-run] [--discard] [--stop\|--no-stop]` | Removes a task even if it never shipped: a review, an abandoned idea. `--discard` removes it even when that loses uncommitted changes, unpushed commits or unknown files; `--dry-run --discard` lists exactly what would be lost. |
| `pull [repo...]` | Fetches the root's clones (pruning deleted branches) and fast-forwards the ones on a clean branch, so code you or an agent reads there is current, and moves the tasks' `--ref` repos to their base's tip. Clones with local commits or changes are only fetched, a ref someone edited stays put, and it says why. On a terminal, a bar while it fetches and each result in the color of what it means. |
| `stop [repo...] [--task T] [--dry-run]` | Stops the dev servers running from a task, or from some of its repos, and keeps the task: to free a port or the machine while the task waits. |
| `run [--task T] [--] <command...>` | Runs a command in each repo the task works on (not its refs), in order, with the hook variables set (`izumo run -- pnpm test`). Fails if it failed in any repo. |

Neither `done`, `rm` nor `drop` removes anything that has uncommitted changes, unpushed commits or
files it didn't create, unless you say `rm --discard`. "Unpushed" means the commit is on no remote branch and is
neither the head of a merged PR nor behind it (a commit added to the PR on GitHub after your
last push leaves your branch behind, and loses nothing). A merged PR is in `prod` when its
merge commit is, or when the same change is, as when a release branch cherry-picks it.
Without `gh`, squash-merged work whose remote branch was deleted looks unpushed, and izumo
keeps it. On Windows it also keeps a task whose folder
a program has open (an editor, a terminal), since Windows would stop the removal halfway.
If a removal stops halfway anyway, `ls` flags the task and running the same command
again finishes it. Files git ignores (`.env`, `node_modules`) go with the worktree:
keep anything you need elsewhere, or copy it out in `pre_remove`.

A dev server left running from the task (`pnpm dev` on :3000) is no reason to keep it.
`izumo stop` takes the task's servers down any time; when removing,
`done`, `rm` and `drop` name the servers listening on a port from the worktrees they
remove and ask before stopping them; `--stop` or `--no-stop` answers ahead, and without
a terminal (an agent) one of them is required. izumo finds a server by its folder, or by
the worktree's path in its command line, as when it runs from `node_modules`.

## Configure

`.izumo` is sourced as bash, so trust it the way you trust a Makefile.

```sh
BASE=develop        # branch new work starts from (default: origin's default branch)
PROD=main           # branch that means "shipped" (default: BASE)
                    # a repo without BASE or PROD on origin uses its default branch instead
BASES="fork=hml-acme"   # repo=branch, for repos off that flow; a task's --base still wins
PRODS="fork=main-acme"
PREFIX=feat/        # prefix for branches izumo names (default: none)
TASK_TEMPLATE=.izumo-task.md   # TASK.md template, relative to the root; {{task}} is the
                               # task name and the first section is the goal ls shows

post_add() {        # runs inside each new worktree; TASK REPO SRC WT BRANCH are set
  cp "$SRC/.env" . 2>/dev/null || true
  if [ -f pnpm-lock.yaml ]; then pnpm install; fi
}

pre_remove() {      # runs inside each worktree before done, rm or drop removes it;
  docker compose -p "$TASK-$REPO" down -v 2>/dev/null || true
}                   # failing, or leaving changes behind, keeps the task
```

Running two tasks' services at once? Use `$TASK` in `post_add` to set
`COMPOSE_PROJECT_NAME` or pick ports, and tear them down in `pre_remove`.

### A task's own containers and databases

A container or a database you set up by hand for a task has no tie to it, and stays behind
after `done`. Give it one when you create it, a label or a name, and `pre_remove` finds it:

```sh
# creating them, for task $TASK and repo $REPO (in post_add, with izumo run, or by hand)
docker run -d --label izumo.task="$TASK" --label izumo.repo="$REPO" redis:7
docker exec postgres createdb -U postgres "${REPO//-/_}_${TASK//-/_}"   # web_front_rollout_flag

pre_remove() {
  ids=$(docker ps -aq --filter label=izumo.task="$TASK" --filter label=izumo.repo="$REPO")
  [ -z "$ids" ] || docker rm -f -v $ids
  docker exec postgres psql -U postgres -qc "DROP DATABASE IF EXISTS \"${REPO//-/_}_${TASK//-/_}\"" 2>/dev/null || true
}
```

`pre_remove` runs once per worktree, so filter by the repo as well as the task: `drop <repo>`
takes one repo out of a task that goes on, and a filter on the task alone would take the
other repos' containers with it. A `docker rm` that fails keeps the task, so nothing stays
behind unnoticed; the database drop never fails the hook, since a database already gone is
fine. `postgres` here is the name of your shared Postgres container.

## With agents

The task folder is the context: start your agent in `tasks/<task>/` and it sees only
the repos that matter. `AGENTS.md` and `CLAUDE.md` point it to `TASK.md`, so a new
session picks up where the last one stopped. Agents read state with `izumo ls --json`.
izumo asks only on a terminal (before stopping dev servers, which a flag answers), so
agents can run every command.

Does it make a difference? [izumo-bench](https://github.com/migueww/izumo-bench) asked
Claude Code eight questions about ten tasks across twelve repos, 120 runs in all: with
izumo, with nothing, and with a well-written `CLAUDE.md` instead. With izumo the agent
answered in half the time of either, spent 35% less than with nothing and 8% less than
with the `CLAUDE.md`, and got 37 of its 40 runs fully right, against 19 and 29. The
fixture, the harness and every run are in that repo.

Keep `TASK.md` to what git can't tell: goal, status / next step, decisions, open items.
Repos, branches and PRs come from `ls`. `TASK.md` lives only on your machine, so move
decisions others need into the PR description.

The Claude Code plugin ships the skill in [`skills/izumo`](skills/izumo/SKILL.md). Other
agents that read `SKILL.md` can copy that folder into their own skills directory.

Running several agents? The plugin's hooks record what the agent in each task is doing
in `tasks/<task>/.agent`, and `ls` shows it: `working` after you send a prompt,
`waiting` when it asks for a permission or an answer, `done` when its turn ends. The
file goes away when the session ends, and a session started at the root takes its state along as
it moves from task to task. The hooks fire only on those events, never per
tool call, so they cost nothing noticeable. A permission you just approved still
shows `waiting` until the turn ends. A session that died mid-turn never sends its end, so
`working` for over six hours shows as `stale`.

## With a task tracker

A card in ClickUp, Linear, Jira or GitHub Projects is one piece of work, whatever repos it
takes. So is an izumo task. izumo doesn't talk to any tracker, and doesn't need to:

- **Name the task after the card**, and keep the card's link in `TASK.md`. A
  `TASK_TEMPLATE` with a section for it does that for every task:

  ```markdown
  # {{task}}

  ## Goal

  ## Card

  ## Status / next step
  ```

- **`izumo ls --json` is the state the card follows.** For each repo it gives the PR with its
  review and CI, whether the work reached the base branch (`base`) and production (`prod`),
  and what still exists only on your machine. Whatever moves the card, a script or an agent
  with the tracker's tools, reads it there instead of asking GitHub repo by repo.
- **Each keeps its own part.** The card has what was asked and what was decided, the PRs
  have the code, and `TASK.md` keeps only what the next session needs.
- **Hooks for the rest.** `post_add` runs in each new worktree and `pre_remove` before one
  goes away, if your tracker needs to hear about either.

With an agent that has the tracker's tools, "update the card of task X" is enough: the
skill points it at the link in `TASK.md` and the state in `ls --json`.

## Not doing

izumo doesn't run or orchestrate agents, clone your repos, open PRs, talk to your task
tracker, start servers,
assign ports or rebase branches. Your other tools do that.

## Why "izumo"

Every year, in the tenth month of the old calendar, the gods of Japan leave their
shrines and travel to the Grand Shrine of Izumo. There they meet to decide the
*en-musubi*, the ties that will bind people and fates in the year ahead. When the
gathering ends, each god goes home. A task works the same way: the repos come together
in one place to settle how they connect, then return to their own clones.

## Contributing

izumo grows from real use. Found a bug or need something it doesn't do? Open an issue, or
read [CONTRIBUTING.md](CONTRIBUTING.md) and send a pull request.

## License

MIT
