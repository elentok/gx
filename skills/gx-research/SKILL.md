---
name: gx-research
description: Investigate a question against high-trust primary sources and capture the findings as a Markdown file in the repo. Use when the user wants a topic researched, docs or API facts gathered, or reading legwork delegated to a background agent.
---

Two readers use this file. **If you were told to follow gx-research as a subagent, you are the researcher: read only [For the researcher](#for-the-researcher), start no subagent and skip [For the caller](#for-the-caller).** Otherwise you are the caller.

## For the caller

Start a **subagent** (Agent tool) to do the research, so you keep working while it reads. Run it on the worker tier: pass the output of `gx agent model worker` as its `model`, or leave out the `model` field when the output is empty. A second word in the output is its `reasoning_effort`; leave that out too when the output is empty (see [Skill conventions](../gx-local-tracker.md#skill-conventions)).

Put these in its brief:

- That it is the researcher and follows [For the researcher](#for-the-researcher) of this skill, and starts no subagent.
- The edit-only rule and the sentence "If the write is refused, do not retry under another name and do not write through the shell. Reply with the whole findings text and the repo-relative path you meant to use."
- When the research is for a map ticket, say so, and do not tell the worker to skip the push.
- The [Denied probe](#denied-probe) rules for the subagent.
- The short block of [gx-shell-rules.md](../gx-shell-rules.md), pasted as is.
- The [Probe commands](#probe-commands) rules, and the earlier findings file (its branch and repo-relative path) when you know one that probed the same thing, so the researcher reads its `Probe commands` section before building a setup. A caller that ran its own commands for the findings records them too.
- Its own worktree path and branch: a directory under the scratchpad named after the research name or ticket id, and `research/<name>` with the same suffix. No two researchers in one session share either. See [Worktree per researcher](#worktree-per-researcher).
- Never `killall`, and never `pkill` without `-P`: a kill by name can end the person's own processes, and `gx agent guard-bash` refuses it. Save the PID of a probe you start and kill only that.

When the researcher's reply holds the findings text and a path instead of a written file, save that reply to the path with a file write (Write), unchanged: no trimming, rewording, summarizing or reordering. Then do what the researcher could not:

- Commit the file. Make a research branch without switching the branch of your own checkout (for example in a temporary worktree).
- Run `gx check` as step 4 below says.
- For a map ticket, follow [Map research](#map-research): branch and push.
- Name the file in your report with a `gx files url <path>` link; never start an HTTP server.

## For the researcher

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.

If the write is refused, do not retry under another name and do not write through the shell. Reply with the whole findings text and the repo-relative path you meant to use. Do not commit, push or link a file that was not written.

1. Investigate the question against **primary sources** (official docs, source code, specs, first-party APIs), not a secondary write-up of them. Follow every claim back to the source that owns it. When the question picks how to get data from a tool, also check the tool's non-interactive interfaces, its documented interfaces and its terms (the provider's terms of service or usage policy that govern that way of getting the data), even when the question names only some candidates, and compare what you find with the named ones. When you find nothing for one of these, say so and name where you looked.
2. Write the findings to a single Markdown file, citing each claim's source.
3. Save it where the repo already keeps such notes; match the existing convention, and if there is none, put it somewhere sensible and say where. Research that resolves a map ticket also follows [Map research](#map-research). Other research pushes nothing. Name the file in your report with a `gx files url <path>` link; never start an HTTP server.
4. Run `gx check` for a commit made by a ticket agent that will report `--iteration-status finished` (the finish guard; exit 3 passes), and for any commit that holds more than docs. A docs-only commit elsewhere skips it. Run it unpiped, and report a FAIL as a failure.
5. A gx tool or command that misbehaves, or two gx data sources that disagree with no cause found, is a finding to file. Third-party tools and bugs of the repo under research are not covered. File it with [gx-follow-up](../gx-follow-up/SKILL.md), target project `gx`, `unattended`; that skill dedupes, so a repeat becomes a "seen again" entry. Write the follow-up's address next to the finding in the findings file, before any commit, and name it in your report. If `gx-follow-up` drops the finding, write the archived address and the reason instead. Do not stop the research to investigate the fault.

## Probe commands

A research run that ran commands or its own scripts to get a fact (a live probe, a measurement, an analysis of local data) leaves the way to rerun them in the findings file. This holds for map research and other research. A run that only read sources needs nothing new. Put these rules in the subagent's brief.

- Add a second-level section headed `Probe commands`.
- Write the exact setup and run commands, in order, in fenced code blocks.
- A script you wrote goes in full, as text in a code block: a command that names a deleted script cannot be rerun. Commit no separate script files.
- Replace scratchpad and temporary paths with a variable defined at the top of the commands.
- The branch is pushed, so remove secrets and personal data, and paste no large raw output into this section.
- Write the section before any cleanup deletes the scripts or the setup.
- A command that was denied and never ran is not listed as run: see [Denied probe](#denied-probe).

## Worktree per researcher

- If `git worktree add` fails with `already exists`, the caller picks a new suffix. It never reuses, or force-removes, a worktree it did not make.
- The researcher, when done and after writing the `Probe commands` section, runs `git worktree remove <path>`. The research branch stays. Uncommitted changes that belong to the findings are committed to the research branch first. Probe leftovers only: say so in the report; never `--force` silently.
- To inspect worktrees, filter `git worktree list --porcelain` to the researcher's own path; never print the whole list.

## Denied probe

A live probe that the research needs can be denied by the permission classifier or by a permission rule. Put these rules in the subagent's brief. A classifier "no verdict" error is not a denial: it keeps its retry-once rule.

**The subagent:**

- Do not retry the probe reworded or narrowed to get past the denial.
- Do not use another source in its place to settle that fact, such as searching the tool's binary.
- Finish the research that does not depend on the fact.
- Write the fact in the findings file as waiting for the Person, never as confirmed or inferred.
- Report to the caller the exact command, what output is needed and which question it answers, and with its command the host, port, profile directory, worktree and build. Never ask the Person yourself.

**The caller** asks the Person to run the command, in the way the current session asks questions:

- A ticket-agent run: `gx tickets ask`.
- A gx-design session: a printed round, as [Asking questions](../gx-design/SKILL.md#asking-questions) says.
- Otherwise: in the chat.

The request shows the exact command, says what output to paste back, and says to remove secrets from the output first. Every decision that rests on the fact waits for the output. For a map ticket, also follow gx-wayfinder's [Denied probe](../gx-wayfinder/SKILL.md#denied-probe).

These rules hold for any probe tool, such as Firefox:

- **One self-contained command set.** It holds every value, with no placeholder: the host (the address the server really binds), the port, the profile or data directory with its `mkdir -p` step, the worktree path, and how to build or start the patched build from that worktree, so the Person never runs the stock server from another checkout. Every later set repeats all of it, not only what changed.
- **Mark what ran.** Say which commands the Agent ran itself and saw work. It calls a command the Agent never ran a guess, a headless mode included.
- **Start what the set needs.** For a running instance, the Agent starts it first, or says it is not running and gives the start command. It never gives a port that does not exist yet.
- **Feasibility first.** Before it asks, the Agent checks the tool with a short-timeout version call. A GUI browser can hang that call: report a hang or a failure as not feasible, and never run a GUI browser without a timeout.
- **A way out.** In round 1 the Person may answer "skip". The fact then stays waiting for the Person, unconfirmed.
- **Batch repeat runs.** Put several runs in one script in a code block, in full ([Probe commands](#probe-commands)), and ask for one paste of the output, not one round per run.

## Map research

These rules apply to research that resolves a [wayfinder](../gx-wayfinder/SKILL.md) map ticket, whether charting fires it or "Work through the map" resolves it. The dispatching agent says in the subagent's brief that the research is for a map ticket, and does not tell the worker to skip the push.

- Commit the findings on a throwaway `research/<name>` branch and push that branch with `git push origin research/<name>`. Never run a bare `git push` or `git push origin`: either can publish `main`. Open no PR: it is never merged.
- With no remote, or when the push fails, keep the local branch. Say in the report and in the ticket's Resolution that it is not pushed, and why.
- In the report and in the ticket's Resolution or context pointer, cite the branch and the repo-relative path, never a temporary worktree path. Also list the findings file's second-level headings, as their texts without the `##` marks (one line or a plain bullet list), so a reader can pick one section. Say there too that the findings file has the `Probe commands` section, when it does. A `##` line inside a ticket section would split the ticket. The one-line context pointer does not list them.
- A reader gets the file with `git show <branch>:<path> > <scratchpad file>` in one call, then opens that file with Read. When `<branch>` does not resolve, use `origin/<branch>`. For one section, find the heading's line in the saved file and Read from there. Do not print the file to the shell and do not check out the branch. This redirect is allowed: it only copies a committed file into the scratchpad, and the edit-only rule above forbids `cat >` and heredocs for changing files.
