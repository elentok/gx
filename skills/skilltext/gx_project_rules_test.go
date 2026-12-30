package skilltext

import (
	"strings"
	"testing"
)

func TestGxProjectRules(t *testing.T) {
	raw := readFile(t, "gx-project/SKILL.md")
	for _, step := range []struct {
		start, end string
		wants      []string
	}{
		{"## Step 1: find the project", "## Step 2: read", []string{
			"The argument names the project",
			"With no argument, match the current checkout against `gx project worktrees --json`",
			"With no match, stop and tell the person to add the project first",
		}},
		{"## Step 2: read", "## Choose the commands", []string{
			"the `checks` key of `.gx/config.json`, else the old `.gx/checks.json`, else the `checks` key of the project's `project.json`",
			"A current config that does not parse stops the scan: show gx's error",
			"`gx server checks --project <name> --json`: detection, the trunk name and the save targets",
			"Package scripts in every folder",
			"Build files (Makefile, mise, just)",
			"Tool configs, test files and test helpers",
			"Script bodies and header comments",
			"CI workflows and `.gitignore`",
		}},
		{"## Choose the commands", "## Step 3: try", []string{
			"Start from the gx default",
			"work out what the default runs here, for each language and folder",
			"Add a command only when you can name the gain. The usual answer is to keep the default",
			"A command replaces the whole default of its kind, so it must cover every language the default covered",
			"Use only tools the repo declares",
			"A kind gets a `changed` command when the gain also applies to changed-files runs",
			"`{files}` is all changed files of every type, so the command filters them itself",
			"When tests start subprocesses or read data files, do not rely on a related-tests runner. Run the whole suite if it is fast",
			"Call a test runner on the test folder, not bare",
		}},
		{"## Step 3: try", "## Step 4: propose and ask", []string{
			"In the main checkout, one command at a time, in this order: lint, typecheck, guards, test",
			"Try every command you propose, both full and changed",
			"a few tracked files in place of `{files}`",
			"Do not try a kind left on the default",
			"Never run a format command, not even in check or list mode",
			"Leave format on the default and keep an existing format entry",
			"Read a script before you run it",
			"Do not run one that uses an account, sends, deploys or writes outside the repo (tool caches are fine)",
			"Install nothing and fix nothing",
			"One command has 10 minutes. A command that hits the limit counts as \"ran and failed\"",
			"A missing tool or missing packages count as \"never ran\"",
			"Never weaken a command to get a pass",
			"ask for approval in the harness's normal way and run the same command again",
			"If refused, it counts as \"never ran\". Use no other way around the refusal",
			"Compare `git status` and `git diff` before and after each command",
			"Put nothing back",
			"Keep the list of changes for the proposal",
			"In a plain folder with no VCS, say that changes cannot be listed",
		}},
		{"## Step 4: propose and ask", "## Step 5: save", []string{
			"a table with one row per kind: full command, changed command, the result of each, and one line of reason",
			"A kind left on the default says what the default runs",
			"list the files the tries changed",
			"A new command that ran and failed stays, marked as failing, with its first error",
			"A new command that never ran is left out, with the reason. The Person can add it by typing",
			"Say when a command needs packages installed first. Propose no `setup` command",
			"A proposal with nothing to add can still be saved, as `{}`",
			"show old and new side by side for each change",
			"Keep every setting you have no reason to change, including `setup`, `limits` and kinds that are off",
			"A current command that you cannot or will not run is kept and marked as not tried",
			"one printed question round, the last thing in the turn",
			"Before it, run `gx agent actionable \"<reason>\"`",
			"**Save this check config?**",
			"\"Commit on trunk\", \"This machine only\" and \"Don't save\"",
			"List the recommended answer first",
			"Only two rules hide a save answer",
			"A project with no VCS has no \"Commit on trunk\"",
			"When the repo already holds the checks (Step 2 found `.gx/config.json` or `.gx/checks.json`), there is no \"This machine only\"",
			"Another branch or uncommitted check files hide nothing",
			"When both rules apply, say why and print no card",
			"apply it, try each new command (never a format command), and show the proposal and the card again",
			"A command the Person adds that you judge unsafe is kept and marked as not tried",
			"Save nothing before a save answer",
		}},
		{"## Step 5: save", "", []string{
			"Write the whole checks value, with every kept setting, as JSON to a temporary file outside the repo",
			"gx server checks-save --project <name> --target <repo|project.json> --checks \"$(cat <file>)\"",
			"\"Commit on trunk\" is `repo`, \"This machine only\" is `project.json`",
			"say where it was saved (the commit on trunk, or `project.json`)",
			"`refused (<reason>): <message>`",
			"show gx's message",
			"**gx refused the save. What now?**",
			"\"Try again\", \"This machine only\" (only when that target works) and \"Don't save\"",
			"On \"Don't save\", end the chat. The save changes nothing",
		}},
	} {
		text := collapseSpace(section(t, raw, step.start, step.end))
		for _, want := range step.wants {
			if !strings.Contains(text, want) {
				t.Errorf("gx-project/SKILL.md %q lacks %q", step.start, want)
			}
		}
	}
}
