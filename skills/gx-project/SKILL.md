---
name: gx-project
description: >-
  Scan a project's repo, choose its check commands, try them safely in the main checkout and save the
  config you approve. Run `/gx-project <project>`. Manual.
disable-model-invocation: true
---

# gx Project

`/gx-project <project>` starts a **Scan chat** (`GLOSSARY.md`): it reads one project's repo and check
config, chooses check commands and tries them, proposes the config and saves it on the Person's
answer.

## Step 1: find the project

The argument names the project. With no argument, match the current checkout against
`gx project worktrees --json`, which lists each project's repo `root` and `worktrees`. With no match,
stop and tell the person to add the project first.

The **main checkout** is the project's `root`. When `root` is a bare repository, it is the worktree
that has the trunk branch checked out.

## Step 2: read

**The current check config**, from the first of these that exists: the `checks` key of
`.gx/config.json`, else the old `.gx/checks.json`, else the `checks` key of the project's
`project.json` (in the folder `gx tickets root` prints when run in the main checkout). A current
config that does not parse stops the scan: show gx's error and do nothing else.

**gx's check status**, from `gx server checks --project <name> --json`: detection, the trunk name and
the save targets. Its `error` field holds gx's parse error. Each kind has its `state`, `default`,
`recommended` and `candidates`.

**The repo:**

- Package scripts in every folder.
- Build files (Makefile, mise, just).
- Tool configs, test files and test helpers.
- Script bodies and header comments.
- CI workflows and `.gitignore`.

## Choose the commands

The kinds are format, lint, typecheck, guards and test. Format is never changed
([Step 3](#step-3-try)).

- Start from the gx default. First work out what the default runs here, for each language and folder.
- Add a command only when you can name the gain. The usual answer is to keep the default.
- A command replaces the whole default of its kind, so it must cover every language the default
  covered.
- Use only tools the repo declares.
- A kind gets a `changed` command when the gain also applies to changed-files runs.
- `{files}` is all changed files of every type, so the command filters them itself.
- When tests start subprocesses or read data files, do not rely on a related-tests runner. Run the
  whole suite if it is fast.
- Call a test runner on the test folder, not bare.

## Step 3: try

In the main checkout, one command at a time, in this order: lint, typecheck, guards, test. Try every
command you propose, both full and changed. Try a changed command with a few tracked files in place
of `{files}`. Do not try a kind left on the default.

**Safety:**

- Never run a format command, not even in check or list mode. Leave format on the default and keep an
  existing format entry.
- Read a script before you run it. Do not run one that uses an account, sends, deploys or writes
  outside the repo (tool caches are fine).
- Install nothing and fix nothing.

**Results.** Record each command's result:

- One command has 10 minutes. A command that hits the limit counts as "ran and failed".
- A missing tool or missing packages count as "never ran".
- Never weaken a command to get a pass.
- When the sandbox refuses a command, ask for approval in the harness's normal way and run the same
  command again. If refused, it counts as "never ran". Use no other way around the refusal.

**Changes to the checkout.** Compare `git status` and `git diff` before and after each command. Put
nothing back. Keep the list of changes for the proposal. In a plain folder with no VCS, say that
changes cannot be listed.

## Step 4: propose and ask

Show a table with one row per kind: full command, changed command, the result of each, and one line of
reason. A kind left on the default says what the default runs. Under the table, list the files the tries
changed.

- A new command that ran and failed stays, marked as failing, with its first error.
- A new command that never ran is left out, with the reason. The Person can add it by typing.
- Say when a command needs packages installed first. Propose no `setup` command.
- A proposal with nothing to add can still be saved, as `{}`.

**With a current config,** show old and new side by side for each change. Keep every setting you have no
reason to change, including `setup`, `limits` and kinds that are off. A current command that you cannot
or will not run is kept and marked as not tried.

**The card** is one printed question round, the last thing in the turn, in the format
[gx-grilling](../gx-grilling/SKILL.md) defines. Before it, run `gx agent actionable "<reason>"` so the
session shows Actionable while it waits. Outside a gx session it does nothing. It is an `options`
question titled **Save this check config?** with the answers "Commit on trunk", "This machine only" and
"Don't save". List the recommended answer first: "Commit on trunk" when it is shown, else "This machine
only".

**Only two rules hide a save answer:**

- A project with no VCS has no "Commit on trunk" (the save targets leave out `repo`).
- When the repo already holds the checks (Step 2 found `.gx/config.json` or `.gx/checks.json`), there is
  no "This machine only": gx would ignore `project.json` and still report success.

Another branch or uncommitted check files hide nothing: gx refuses that commit, and Step 5 handles it.
When both rules apply, say why and print no card.

**Typed edit.** When the Person types a change instead of an answer, apply it, try each new command
(never a format command), and show the proposal and the card again. Step 3's rules still hold. A command
the Person adds that you judge unsafe is kept and marked as not tried.

Save nothing before a save answer.

## Step 5: save

"Commit on trunk" is `repo`, "This machine only" is `project.json`. Write the whole checks value, with
every kept setting, as JSON to a temporary file outside the repo (`mktemp`). A save replaces the whole
value of the `checks` key. Then run:

```
gx server checks-save --project <name> --target <repo|project.json> --checks "$(cat <file>)"
```

After a save, say where it was saved (the commit on trunk, or `project.json`).

**Refused save.** A refusal exits non-zero with `refused (<reason>): <message>`. In the same turn, show
gx's message, run `gx agent actionable "<reason>"`, and end with one card in the same format, titled
**gx refused the save. What now?** Its answers are "Try again", "This machine only" (only when that
target works) and "Don't save". "This machine only" works when the refused target was `repo` and the repo
does not hold the checks.

On "Don't save", end the chat. The save changes nothing.
