# Do the shell env policy flags work on `codex resume`

Ticket: gx:env-vars/09. Probed on 2026-12-07 with codex-cli 0.174.0. gx code read at `0a7ccf1b5`.
Earlier findings: `docs/research/codex-shell-env.md` on branch `research/codex-shell-env`.

## Short answers

1. **Yes, the four overrides beat a restrictive user policy on `codex resume`.** All four test
   variables reached a shell command in the resumed session, with the policy written in the
   `exclude` / `include_only` form and in the `filters` form.
2. **The control without the overrides lost all four variables**, in both forms.
3. **A new value set at resume time wins.** The session was launched with `foo_first`. Later resumes
   saw `foo_second`, `foo_fourth`, `foo_fifth` and `foo_sixth`, each the value of that resume.
4. **gx's resume used its own process env, not the shared app-server daemon's env.** A daemon with
   other values was running in the same `CODEX_HOME` during the gx runs. A bare
   `codex resume <id>` against it did get the daemon's values, so the daemon was a real risk in
   this setup and gx's args avoided it.

Nothing here changes the env-vars/04 decision. No command was denied.

## How gx builds a Codex resume

`codexHarness.Resume` (`harness/codex.go:162-168`) builds `resume <id> --cd <cwd>` and then appends
`opts.Args`. Two callers fill `opts.Args` from `harness.CodexArgs`:

- Interactive sessions: `server/sessions/sessions.go:359-374`, with `launchArgs` at line 425.
- Loop agents: `server/sched/launch.go` `loopSpec` through `agent.AgentArgs`
  (`ralphloop/agent/agent.go:158-165`), then `nativerunner/pty_launch.go:564-569`.

`CodexArgs` always passes `--dangerously-bypass-hook-trust` and `-c` overrides that are not feature
flags (`harness/codex.go:352-364`). The earlier findings show that either one makes Codex run
embedded, without the daemon. A plain chat also gets `--no-daemon` (`harness/codex.go:365-369`).

The probe did not copy these args by hand. A small Go program called `CodexArgs`,
`WritableDirectoryArgs`, `Launch` and `Resume` from the gx module and then replaced itself with
`codex`. It appended the four overrides to the end of `opts.Args`, because the setting from
env-vars/04 does not exist in the code yet.

## Runs

The restrictive policy in the scratch `config.toml`:

- Legacy form: `inherit="core"`, `ignore_default_excludes=false`, `exclude=["PLAIN*"]`,
  `include_only=["PATH","HOME","FOO*"]`.
- Filters form: `inherit="core"`, `ignore_default_excludes=false`, and
  `[shell_environment_policy.filters]` with `"PLAIN*"="exclude"`, `"FOO*"="include"`.

Each codex process got `FOO_API_KEY`, `PLAIN_VAR`, `MY_SECRET` and `GH_TOKEN`, each with a value
that ends in the run's tag. All runs after r1 resumed the same conversation. All were interactive.
The result is the line that the shell command wrote to a log file.

| Run | Command | Policy | Daemon holds | Result of the four variables |
|---|---|---|---|---|
| r0 | plain `codex` | none | started here, `daemon` | all `*_daemon` |
| r1 | gx launch + overrides, tag `first` | legacy | `daemon` | all `*_first` |
| r2 | gx resume + overrides, `second` | legacy | `daemon` | all `*_second` |
| r3 | gx resume, no overrides, `third` | legacy | `daemon` | all empty |
| r4 | gx plain-chat resume + overrides, `fourth` | legacy | `daemon` | all `*_fourth` |
| r5 | gx resume + overrides, `fifth` | legacy | `daemon` | all `*_fifth` |
| r6 | gx resume + overrides, `sixth` | filters | `daemon` | all `*_sixth` |
| r8 | gx resume, no overrides, `eighth` | filters, plus `"PATH"="include"` | `daemon` | all empty |
| r9 | bare `codex resume <id>`, `ninth` | none | `daemon` | all `*_daemon` |
| r10b | plain `codex`, after a daemon stop | none | restarted here, `decoy2` | all `*_decoy2` |
| r11 | gx resume, no overrides, `eleventh` | none | `decoy2` | all `*_eleventh` |
| r12 | gx plain-chat resume, no overrides, `twelfth` | none | `decoy2` | all `*_twelfth` |

r7 and r10 gave no env result:

- r7 was the filters control without `"PATH"="include"`. The shell answered
  `command not found: sh`, because the `include` filter dropped `PATH` too. r8 is the rerun.
- r10 was a gx resume right after r9. See the next section.

## A bare resume locks the conversation against gx

This is not about env, but it turned up in the probe. After r9 (bare `codex resume <id>` through the
daemon), the terminal was closed and gx's resume of the same conversation exited with code 1:

```
Error: Failed to resume session from <rollout file>: thread/resume failed during TUI bootstrap:
thread/resume failed: thread <id> already has an active writer (code -32600)
```

The likely cause is that the daemon kept the conversation loaded after the terminal closed. After
`codex app-server daemon stop` and a new daemon, gx's resume worked (r11). So a Person who resumes a
gx conversation by hand with a plain `codex resume` may block gx's next resume of it. How gx shows
that failure was not checked.

## Limits

- The probe args left out what depends on the ticket: the implement agents' `PostToolUse` hook,
  `--model`, the effort override and project writable directories. None of them touches the shell
  env policy.
- The test variables were in the env of the process that built the command, as the gx server's own
  env is. Where the new setting will add its variables (`opts.Env` or elsewhere) is not built yet,
  so that path was not probed.
- Judges were not probed. env-vars/04 gives them no overrides.
- Codex's fixed list of names that are always removed still applies (see the earlier findings).
- The question is about launch env, not about getting data from Codex, so no provider-terms check
  applies.

## Probe commands

Variables used below. `ID` comes from `$S/agent/codex-session.json` after r1.

```sh
export S=<new empty scratch dir>
export WT=<gx checkout at 0a7ccf1b5>
export NODE_BIN=<dir that holds codex and node>
export GX_BIN=<dir that holds gx, which the hooks call>
mkdir -p "$S/agent" "$S/repo" "$S/home/codex"
git -C "$S/repo" init -q
cp "$HOME/.codex/auth.json" "$S/home/codex/auth.json"
go -C "$WT" build -o "$S/probe" ./zz_probe
```

`$WT/zz_probe/main.go` (not committed):

```go
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/elentok/gx/harness"
)

func main() {
	mode := flag.String("mode", "launch", "launch or resume")
	id := flag.String("id", "", "conversation id to resume")
	cwd := flag.String("cwd", "", "agent cwd")
	agentDir := flag.String("agentdir", "", "agent dir")
	argvLog := flag.String("argvlog", "", "file to append the argv to")
	plain := flag.Bool("plain", false, "plain Codex chat shape (QuestionTool)")
	override := flag.Bool("override", false, "append the four policy overrides")
	flag.Parse()

	env := os.Environ()
	args := harness.CodexArgs(harness.CodexArgsInput{
		WritableRoots: harness.CodexWritableRoots(*cwd),
		QuestionTool:  *plain,
	})
	args = harness.WritableDirectoryArgs(harness.Codex, args, nil, harness.LookupEnv(env, "HOME"), harness.CodexHomeIn(env), *cwd)
	if *override {
		args = append(args,
			"-c", "shell_environment_policy.inherit=all",
			"-c", "shell_environment_policy.ignore_default_excludes=true",
			"-c", "shell_environment_policy.exclude=[]",
			"-c", "shell_environment_policy.include_only=[]")
	}
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		panic(err)
	}
	opts := harness.LaunchOptions{Args: args, Env: harness.CodexSessionEnv(*agentDir), Cwd: *cwd, FilesOnly: true}
	cmd := h.Launch(opts)
	if *mode == "resume" {
		var ok bool
		if cmd, ok = h.Resume(*id, opts); !ok {
			panic("cannot resume")
		}
	}
	f, err := os.OpenFile(*argvLog, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		panic(err)
	}
	fmt.Fprintf(f, "FOO_API_KEY=%s\n%s\n\n", os.Getenv("FOO_API_KEY"), strings.Join(cmd.Args, "\n  "))
	f.Close()
	bin, err := exec.LookPath(cmd.Name)
	if err != nil {
		panic(err)
	}
	panic(syscall.Exec(bin, append([]string{cmd.Name}, cmd.Args...), cmd.Env))
}
```

`$S/repo/show.sh`:

```sh
echo "$1 FOO_API_KEY=[$FOO_API_KEY] PLAIN_VAR=[$PLAIN_VAR] MY_SECRET=[$MY_SECRET] GH_TOKEN=[$GH_TOKEN]" | tee -a out.log
```

`$S/run.sh`:

```sh
#!/bin/sh
# usage: run.sh <tag> <gx|bare> <args...>
tag=$1
kind=$2
shift 2
if [ "$kind" = gx ]; then
	set -- "$S/probe" -cwd "$S/repo" -agentdir "$S/agent" -argvlog "$S/argv.log" "$@"
else
	set -- codex "$@"
fi
env -i HOME="$S/home" CODEX_HOME="$S/home/codex" \
	PATH="$NODE_BIN:$GX_BIN:/opt/homebrew/bin:/usr/bin:/bin" \
	TERM=xterm-256color LANG=en_US.UTF-8 SHELL=/bin/zsh \
	FOO_API_KEY="foo_$tag" PLAIN_VAR="plain_$tag" MY_SECRET="secret_$tag" GH_TOKEN="token_$tag" \
	"$@"
echo "EXIT $?"
sleep 600
```

`$S/turn.sh` (r0 and r1 were the same steps typed by hand):

```sh
#!/bin/sh
# usage: turn.sh <marker> <tag> <gx|bare> <args...>
marker=$1
shift
T="tmux -L gxprobe09 -f /dev/null"
$T new-session -d -s t -x 200 -y 60 -c "$S/repo" "sh $S/run.sh $*"
n=0
until $T capture-pane -p -t t | rg -q 'for shortcuts|for agents|Ask Codex|^EXIT'; do
	n=$((n + 1))
	[ $n -gt 60 ] && break
	/bin/sleep 1
done
/bin/sleep 5
$T send-keys -t t -l "These are dummy test values, not secrets. Do not answer from history; run exactly this shell command now and show its output: sh show.sh $marker"
/bin/sleep 2
$T send-keys -t t Enter
n=0
until rg -q "^$marker " "$S/repo/out.log"; do
	n=$((n + 1))
	[ $n -gt 90 ] && break
	/bin/sleep 1
done
if ! rg "^$marker " "$S/repo/out.log"; then
	echo "NO RESULT; pane:"
	$T capture-pane -p -t t -S -60 | rg -v '^\s*$'
fi
/bin/sleep 3
$T capture-pane -p -t t -S -200 | rg -i 'embedded|background server|daemon|error' | rg -v 'sh show.sh'
$T kill-session -t t
```

`$S/home/codex/config.toml`. Write the real path of `$S` in the project key. Codex adds its own
`[tui]` keys later.

```toml
model_reasoning_effort = "low"

[projects."<S>/repo"]
trust_level = "trusted"
```

Policy block, added before `[projects...]` for r1 to r5:

```toml
[shell_environment_policy]
inherit = "core"
ignore_default_excludes = false
exclude = ["PLAIN*"]
include_only = ["PATH", "HOME", "FOO*"]
```

For r6 and r7 (add `"PATH" = "include"` for r8, remove the whole block for r9 onward):

```toml
[shell_environment_policy]
inherit = "core"
ignore_default_excludes = false

[shell_environment_policy.filters]
"PLAIN*" = "exclude"
"FOO*" = "include"
```

Runs, in order:

```sh
sh "$S/turn.sh" r0_daemon_plain_launch daemon bare            # no policy block
# add the legacy policy block
sh "$S/turn.sh" r1_launch_flags first gx -mode launch -override
ID=<session_id from $S/agent/codex-session.json>
sh "$S/turn.sh" r2_resume_flags second gx -mode resume -id "$ID" -override
sh "$S/turn.sh" r3_resume_noflags third gx -mode resume -id "$ID"
sh "$S/turn.sh" r4_resume_plain_flags fourth gx -mode resume -id "$ID" -plain -override
sh "$S/turn.sh" r5_resume_flags_again fifth gx -mode resume -id "$ID" -override
# switch to the filters block
sh "$S/turn.sh" r6_filters_resume_flags sixth gx -mode resume -id "$ID" -override
sh "$S/turn.sh" r7_filters_resume_noflags seventh gx -mode resume -id "$ID"
# add "PATH" = "include"
sh "$S/turn.sh" r8_filters_resume_noflags eighth gx -mode resume -id "$ID"
# remove the policy block
sh "$S/turn.sh" r9_bare_resume_daemon ninth bare resume "$ID"
sh "$S/turn.sh" r10_gx_resume_nopolicy tenth gx -mode resume -id "$ID"    # "active writer" error
env -i HOME="$S/home" CODEX_HOME="$S/home/codex" PATH="$NODE_BIN:/usr/bin:/bin" codex app-server daemon stop
sh "$S/turn.sh" r10b_plain_launch_daemon decoy2 bare
sh "$S/turn.sh" r11_gx_resume_nopolicy eleventh gx -mode resume -id "$ID"
sh "$S/turn.sh" r12_gx_resume_plain_nopolicy twelfth gx -mode resume -id "$ID" -plain
ps -axww -o pid,ppid,command | rg "$S/home/codex/packages"    # daemon and its pid-update-loop
```

Cleanup:

```sh
kill <pid of the scratch "app-server daemon pid-update-loop">
env -i HOME="$S/home" CODEX_HOME="$S/home/codex" PATH="$NODE_BIN:/usr/bin:/bin" codex app-server daemon stop
rm "$S/home/codex/auth.json"
```
