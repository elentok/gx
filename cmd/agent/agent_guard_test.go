package agent

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
)

func TestGuardBashCommand_PipedBriefIsRefusedWithTheLogPathHint(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		"gx brief go-test -timeout 60s ./brief 2>&1 | tail -20",
		"gx brief -C webui vitest | head -5",
		"gx check | cut -c1-200",
		"gx check 2>&1 | tail",
		"gx check &>/dev/stdout | head",
		"cd x && gx check | tail",
	} {
		got := guardBashCommand(command)
		if !strings.Contains(got, "log path") || !strings.Contains(got, "no extra pipe") {
			t.Errorf("guardBashCommand(%q) = %q, want the piped-brief message", command, got)
		}
	}
	for _, command := range []string{
		"gx brief go-test -timeout 60s ./brief",
		"gx check",
		"rg foo . | head",
		"gx check; ls | head",
		"gx brief go-test ./x && rg foo . | head",
		"gx check || rg foo . | head",
		`git commit -m "do not pipe gx brief | tail"`,
	} {
		if got := guardBashCommand(command); got != "" {
			t.Errorf("guardBashCommand(%q) = %q, want it allowed", command, got)
		}
	}
}

func TestGuardBashCommand_ConfigFileReadIsRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		command string
		blocked bool
	}{
		{`sed -n 30,90p ~/.config/gx/config.json`, true},
		{`cat "$HOME/.config/gx/config.json" | jq .`, true},
		{`jq . < ~/.config/gx/config.json`, true},
		{`jq . <~/.config/gx/config.json`, true},
		{`cat "${HOME}"/.config/gx/config.json`, true},
		{`head -5 /Users/someone/.config/gx/config.json`, true},
		{`/bin/cat /home/someone/.config/gx/config.json`, true},
		{`ls && tail '/home/someone/.config/gx/config.json'`, true},
		{`cd x; X=1 sudo rg token ~/.config/gx/config.json`, true},
		{`grep -n -e token ~/.config/gx/config.json`, true},
		{`echo x | diff - ~/.config/gx/config.json`, true},
		{`echo $(cat ~/.config/gx/config.json)`, true},
		{`echo "token: $(jq -r .a ~/.config/gx/config.json)"`, true},
		{"x=`cat ~/.config/gx/config.json`", true},
		{`sed -i s/a/b/ ~/.config/gx/config.json`, true},
		{`cat "$HOME"'/.config/gx/config.json'`, true},
		{`"cat" ~/.config/gx/config.json`, true},

		{`ls -l ~/.config/gx/config.json`, false},
		{`stat ~/.config/gx/config.json`, false},
		{`test -f ~/.config/gx/config.json`, false},
		{`gx config edit`, false},
		{`rg '~/.config/gx/config.json' docs`, false},
		{`grep -rn "$HOME/.config/gx/config.json" .`, false},
		{`git commit -m "never cat ~/.config/gx/config.json"`, false},
		{`echo 'run $(cat ~/.config/gx/config.json)'`, false},
		{"git commit -F - <<'EOF'\ncat ~/.config/gx/config.json\nEOF", false},
		{`cat webui/tsconfig.json`, false},
		{`cat webui/.playwright/cli.config.json`, false},
		{`cat testdata/.config/gx/config.json`, false},
		{`cat /tmp/home/.config/gx/config.json`, false},
		{`cat /private/var/folders/x/T/1/.config/gx/config.json`, false},
		{`cat a.json > ~/.config/gx/config.json`, false},
	} {
		for _, editTool := range []string{"the Edit or Write tool", "apply_patch"} {
			got := guardBashReason(tc.command, editTool)
			if !tc.blocked {
				if got != "" {
					t.Errorf("guardBashReason(%q) = %q, want it allowed", tc.command, got)
				}
				continue
			}
			for _, want := range []string{"secrets", "gx config show", "gx config get <key>", "gx agent model <tier>"} {
				if !strings.Contains(got, want) {
					t.Errorf("guardBashReason(%q) = %q, want it to hold %q", tc.command, got, want)
				}
			}
			if strings.Contains(got, editTool) {
				t.Errorf("guardBashReason(%q) = %q, want no edit hint", tc.command, got)
			}
		}
	}
}

func TestGuardBashReason_PushNeedsRemoteAndBranch(t *testing.T) {
	t.Parallel()
	if got := guardBashReason("git push", "the Edit or Write tool"); !strings.Contains(got, "git push origin") {
		t.Errorf("bare git push reason = %q, want it to hold `git push origin`", got)
	}
	if got := guardBashReason("git push origin research/x", "the Edit or Write tool"); got != "" {
		t.Errorf("git push origin research/x reason = %q, want it allowed", got)
	}
}

func TestGuardBashCommand_PnpmE2EScriptIsRefused(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		"pnpm e2e",
		"pnpm run e2e",
		`pnpm run e2e -- disk.e2e.ts -g "76"`,
		"pnpm -C webui e2e",
		"pnpm --dir webui run e2e",
		"pnpm --dir=webui -s run e2e",
		"pnpm --filter webui run -s e2e",
		"cd webui && pnpm e2e",
		"cd webui; pnpm run e2e",
		"cd webui\npnpm run e2e",
		"(cd webui && CI=1 timeout 600 pnpm e2e)",
		"pnpm e2e|cat",
	} {
		for _, editTool := range []string{"the Edit or Write tool", "apply_patch"} {
			got := guardBashReason(command, editTool)
			for _, want := range []string{"every flow", "gx brief -C <web dir> playwright <file> <flow numbers>", "--all"} {
				if !strings.Contains(got, want) {
					t.Errorf("guardBashReason(%q) = %q, want it to hold %q", command, got, want)
				}
			}
			if strings.Contains(got, editTool) {
				t.Errorf("guardBashReason(%q) = %q, want no edit hint", command, got)
			}
		}
	}
	for _, command := range []string{
		"pnpm run test",
		"pnpm -s test e2e",
		"pnpm run e2e:report",
		"pnpm exec vitest e2e",
		"pnpm run\ne2e",
		"pnpm install && ls e2e",
		"make web-e2e",
		"gx brief -C webui playwright disk.e2e.ts 76",
		"rg 'pnpm e2e' .",
		"rg -n pnpm e2e",
		`git commit -m "refuse pnpm run e2e"`,
		"git commit -m \"subj\n\npnpm e2e is refused\"",
		"gx tickets section 1/2 Notes - <<'EOF'\npnpm run e2e\nEOF",
	} {
		if got := guardBashCommand(command); got != "" {
			t.Errorf("guardBashCommand(%q) = %q, want it allowed", command, got)
		}
	}
}

func TestGuardBashCommand_RmOnVariablePath(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		command string
		blocked bool
	}{
		{`rm $S/*.png`, true},
		{`rm ${S}/a.png`, true},
		{`rm "$S/a.png"`, true},
		{`rm "${S}/a.png"`, true},
		{`rm "$S"/*.png`, true},
		{`rm -rf -- $OUT_DIR/x`, true},
		{`rm -f a.png $S/b.png`, true},
		{`cd x; rm $S/a`, true},
		{`cd x && rm $S/a`, true},
		{`ls | rm $S/a`, true},
		{"cd x\nrm $S/a", true},
		{"rm -f a \\\n  $S/b", true},
		{`rm -f 2>&1 $S/a`, true},
		{`(rm $S/a)`, true},
		{`if true; then rm $S/a; fi`, true},
		{`X=1 sudo rm $S/a`, true},
		{"# don't keep these\nrm $S/a", true},
		{"cat <<'EOF'\nit's text\nEOF\nrm $S/a", true},

		{`rm "${S:?}"/*.png`, false},
		{`rm -rf "${S:?scratch dir is unset}/a"`, false},
		{`rm ${S:?}/a`, false},
		{`rm '$S/a'`, false},
		{`rm \$S/a`, false},
		{`rm /tmp/x/a.png build/$NAME`, false},
		{`rm "$FILE"`, false},
		{`ls $S/a && rm a.png`, false},
		{`rm a.png; ls $S/a`, false},
		{`rg 'rm $S/' .`, false},
		{`rg -e rm $S/a`, false},
		{`git commit -m "refuse x; rm $S/a"`, false},
		{`echo done # rm $S/a`, false},
		{"gx tickets section 1/2 Notes - <<'EOF'\nrm $S/a\nEOF", false},
	} {
		t.Run(tc.command, func(t *testing.T) {
			t.Parallel()
			for _, editTool := range []string{"the Edit or Write tool", "apply_patch"} {
				got := guardBashReason(tc.command, editTool)
				if !tc.blocked {
					if got != "" {
						t.Errorf("guardBashReason(%q) = %q, want it allowed", tc.command, got)
					}
					continue
				}
				if !strings.Contains(got, `"${VAR:?}"`) {
					t.Errorf("guardBashReason(%q) = %q, want the ${VAR:?} suggestion", tc.command, got)
				}
				if strings.Contains(got, editTool) {
					t.Errorf("guardBashReason(%q) = %q, want no edit hint", tc.command, got)
				}
			}
		})
	}
}

func TestGuardBashCommand_KillByNameIsRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		command string
		blocked bool
	}{
		{`killall x`, true},
		{`sudo killall x`, true},
		{`pkill x`, true},
		{`pkill claude`, true},
		{`pkill -f "claude setup-token"`, true},
		{`pkill -HUP x`, true},
		{`pkill -STOP x`, true},
		{`pkill -PIPE x`, true},
		{`pkill -9 x`, true},
		{`pkill -KILL x`, true},
		{`nohup killall x`, true},
		{`exec pkill x`, true},
		{`timeout 5 pkill x`, true},
		{`/usr/bin/pkill -f x`, true},
		{`cd a && pkill x`, true},
		{`echo "$(pkill -f x)"`, true},
		{"echo `killall x`", true},

		{`pkill -P 123`, false},
		{`pkill -KILL -P "$pid"`, false},
		{`pkill -fP123 x`, false},
		{`pkill -P$$`, false},
		{`pkill -fP"$pid" x`, false},
		{`pkill --parent 5`, false},
		{`pkill --parent=5 x`, false},
		{`kill 123`, false},
		{`pgrep -f x`, false},
		{`rg 'pkill -f' .`, false},
		{`git commit -m "no killall"`, false},
		{"gx tickets section 1/2 Notes - <<'EOF'\npkill x\nEOF", false},
		{`echo done # pkill x`, false},
		{`man killall`, false},
		{`which pkill`, false},
		{`command -v pkill`, false},
	} {
		t.Run(tc.command, func(t *testing.T) {
			t.Parallel()
			for _, editTool := range []string{"the Edit or Write tool", "apply_patch"} {
				got := guardBashReason(tc.command, editTool)
				if !tc.blocked {
					if got != "" {
						t.Errorf("guardBashReason(%q) = %q, want it allowed", tc.command, got)
					}
					continue
				}
				if !strings.Contains(got, "PID") || !strings.Contains(got, "pkill -P") {
					t.Errorf("guardBashReason(%q) = %q, want the saved PID and pkill -P advice", tc.command, got)
				}
				if strings.Contains(got, editTool) {
					t.Errorf("guardBashReason(%q) = %q, want no edit hint", tc.command, got)
				}
			}
		})
	}
}

func TestGuardBashCommand_RipgrepShortHIsRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		command string
		blocked bool
	}{
		{`rg -h '^agent:' files | sort | uniq -c`, true},
		{`rg -h`, true},
		{`rg -nh x`, true},
		{`rg -hn x`, true},
		{`rg "-h" x`, true},
		{`rg '-h' x`, true},
		{`/usr/bin/rg -h x`, true},
		{`X=1 time timeout 5 sudo command rg -h x`, true},
		{`cd x && rg -h x`, true},
		{`echo $(rg -h x)`, true},
		{`echo "$(rg -h x)"`, true},
		{"echo `rg -h x`", true},
		{`fd . | xargs rg -h x`, true},
		{`fd . | xargs -n1 /usr/bin/rg -nh x`, true},
		{`rg -e x -h`, true},

		{`rg -I x .`, false},
		{`rg --no-filename x .`, false},
		{`rg --help`, false},
		{`grep -h x f`, false},
		{`rg x . | du -h`, false},
		{`ls -h`, false},
		{`rg -th x .`, false},
		{`rg -ghooks x .`, false},
		{`rg -e -h f`, false},
		{`rg -g '-h*' x .`, false},
		{`rg --regexp -h f`, false},
		{`rg x -- -h`, false},
		{`git commit -m "rg -h is wrong"`, false},
		{`echo done # rg -h`, false},
		{"gx tickets section 1/2 Notes - <<'EOF'\nrg -h x\nEOF", false},
	} {
		t.Run(tc.command, func(t *testing.T) {
			t.Parallel()
			for _, editTool := range []string{"the Edit or Write tool", "apply_patch"} {
				got := guardBashReason(tc.command, editTool)
				if !tc.blocked {
					if got != "" {
						t.Errorf("guardBashReason(%q) = %q, want it allowed", tc.command, got)
					}
					continue
				}
				for _, want := range []string{"-I", "--no-filename", "rg --help"} {
					if !strings.Contains(got, want) {
						t.Errorf("guardBashReason(%q) = %q, want %q", tc.command, got, want)
					}
				}
				if strings.Contains(got, editTool) {
					t.Errorf("guardBashReason(%q) = %q, want no edit hint", tc.command, got)
				}
			}
		})
	}
}

func TestGuardBashCommand_RipgrepWithoutPathIsRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		command string
		blocked bool
	}{
		{`rg foo`, true},
		{`rg -n foo`, true},
		{`rg --type go -g '!*_test.go' foo`, true},
		{`rg -tgo foo`, true},
		{`rg -e foo`, true},
		{`rg -e foo -e bar`, true},
		{`rg foo 2>/dev/null`, true},
		{`rg foo > out.txt`, true},
		{`rg foo 2>&1`, true},
		{`rg foo | head`, true},
		{`cd x; rg foo`, true},
		{`cd x && rg foo`, true},
		{`false || rg foo`, true},
		{"cd x\nrg foo", true},
		{`/usr/bin/rg foo`, true},
		{`X=1 time timeout 5 sudo command rg foo`, true},
		{`echo $(rg foo)`, true},
		{`echo "$(rg foo)"`, true},
		{"echo `rg foo`", true},
		{`rg --glob '*.go' foo`, true},

		{`rg foo .`, false},
		{`rg foo src`, false},
		{`rg -e foo src`, false},
		{`rg foo "$DIR"`, false},
		{`rg -- foo src`, false},
		{`ls | rg foo`, false},
		{`ls |& rg foo`, false},
		{"ls |\nrg foo", false},
		{`rg foo < file`, false},
		{`rg foo </dev/null`, false},
		{"rg foo <<EOF\nx\nEOF", false},
		{`rg foo <<< "x"`, false},
		{`fd . | xargs rg foo`, false},
		{`rg --files`, false},
		{`rg --type-list`, false},
		{`rg --help`, false},
		{`rg --version`, false},
		{`rg -V`, false},
		{`rg --pcre2-version`, false},
		{`rg --generate man`, false},
		{`rg`, false},
		{`rg -n`, false},
		{`ls | (rg foo)`, false},
		{`ls | while read x; do rg foo; done`, false},
		{`while read x; do rg foo; done < list`, false},
		{`git commit -m "rg foo"`, false},
		{`echo done # rg foo`, false},
		{"gx tickets section 1/2 Notes - <<'EOF'\nrg foo\nEOF", false},
	} {
		t.Run(tc.command, func(t *testing.T) {
			t.Parallel()
			for _, editTool := range []string{"the Edit or Write tool", "apply_patch"} {
				got := guardBashReason(tc.command, editTool)
				if !tc.blocked {
					if got != "" {
						t.Errorf("guardBashReason(%q) = %q, want it allowed", tc.command, got)
					}
					continue
				}
				if !strings.Contains(got, "rg PATTERN .") {
					t.Errorf("guardBashReason(%q) = %q, want %q", tc.command, got, "rg PATTERN .")
				}
				if strings.Contains(got, editTool) {
					t.Errorf("guardBashReason(%q) = %q, want no edit hint", tc.command, got)
				}
			}
		})
	}
}

func TestGuardBashCommand_FullEnvironmentDumpIsRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		command string
		blocked bool
	}{
		{`env`, true},
		{`env -0`, true},
		{`env VAR=x`, true},
		{`env -u HOME`, true},
		{`env FOO="a b" -i`, true},
		{`env FOO=1 printenv`, true},
		{`/usr/bin/env`, true},
		{`printenv`, true},
		{`printenv -0`, true},
		{`export`, true},
		{`export -p`, true},
		{`declare`, true},
		{`declare -p`, true},
		{`declare -x`, true},
		{`set`, true},
		{`env | rg -i claude | sed 's/=.*(TOKEN|KEY).*/=.../'`, true},
		{`printenv | sort`, true},
		{`set|head`, true},
		{`env > f`, true},
		{`env >"f"`, true},
		{`export -p >> f`, true},
		{`declare -x 2>&1`, true},
		{`printenv &>/dev/null`, true},
		{`env # show it all`, true},
		{`cd x; env`, true},
		{`cd x && printenv`, true},
		{`ls || set`, true},
		{`sleep 1 & env`, true},
		{`(env)`, true},
		{`echo $(env)`, true},
		{"echo `env`", true},
		{"cd x\nenv", true},
		{`time env`, true},
		{`timeout 5 printenv`, true},
		{`X=1 set`, true},
		{`if true; then env; fi`, true},
		{"cat <<'EOF'\nit's text\nEOF\nenv", true},
		{`echo it's; env`, true},
		{`echo it's; env # show it all`, true},
		{"true # it's\nenv\ntrue # isn't", true},
		{`echo "a # b"; env`, true},
		{`echo a\ #b; env`, true},
		{`echo ${#var} $# a#b; env`, true},

		{`ls # check the vars (set)`, false},
		{`true # old; env`, false},
		{`ls;# env`, false},
		{`env VAR=x cmd`, false},
		{`env -i VAR=x cmd`, false},
		{`env -u HOME cmd`, false},
		{"env VAR=x \\\n  cmd", false},
		{`env FOO=1 printenv HOME`, false},
		{`printenv NAME`, false},
		{`printenv HOME PATH`, false},
		{`printenv -0 CLAUDE_CODE_MESSAGING_TOKEN`, false},
		{`declare -p NAME`, false},
		{`declare -a arr`, false},
		{`declare x=1`, false},
		{`declare -f fn`, false},
		{`export VAR=x`, false},
		{`export PATH="$PATH:x"`, false},
		{`set -euo pipefail`, false},
		{`set -- a b`, false},
		{`rg env .`, false},
		{`ls env`, false},
		{`command -v env`, false},
		{`git commit -m "set"`, false},
		{`git commit -m "refuse x; env"`, false},
		{"gx tickets section 1/2 Notes - <<'EOF'\nenv\nEOF", false},
		{`cat .env`, false},
	} {
		t.Run(tc.command, func(t *testing.T) {
			t.Parallel()
			for _, editTool := range []string{"the Edit or Write tool", "apply_patch"} {
				got := guardBashReason(tc.command, editTool)
				if !tc.blocked {
					if got != "" {
						t.Errorf("guardBashReason(%q) = %q, want it allowed", tc.command, got)
					}
					continue
				}
				for _, want := range []string{"print secrets", "`printenv NAME`"} {
					if !strings.Contains(got, want) {
						t.Errorf("guardBashReason(%q) = %q, want it to hold %q", tc.command, got, want)
					}
				}
				if strings.Contains(got, editTool) {
					t.Errorf("guardBashReason(%q) = %q, want no edit hint", tc.command, got)
				}
			}
		})
	}
}

func TestGuardBashCommand(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		command string
		blocked bool
	}{
		{"sed -i", `sed -i 's/a/b/' queue.go`, true},
		{"sed -i", `sed -i 's/a/b/' queue.go`, true},
		{"sed -i -E", `sed -i -E 's/a/b/' x_test.go`, true},
		{"sed -Ei", `sed -Ei 's/a/b/' x_test.go`, true},
		{"sed --in-place", `sed --in-place 's/a/b/' x.go`, true},
		{"cat append heredoc", "cat >> a_test.go <<'EOF'\nfunc T() {}\nEOF", true},
		{"cat overwrite heredoc", "cat > a.go <<EOF\npackage a\nEOF", true},
		{"python heredoc", "python3 - <<'PY'\nprint(1)\nPY", true},
		{"empty python stub chained with a read", "python3 - <<'E' 2>/dev/null; true\nE\nsed -n 98,114p read.go", false},
		{"whitespace-only python stub", "python3 - <<'E'\n  \n\nE\ngit status", false},
		{"sed print", `sed -n '1,5p' queue.go`, false},
		{"sed pipe", `echo a | sed 's/a/b/'`, false},
		{"plain redirect", `echo hi > out.txt`, false},
		{"heredoc to stdin", "gx tickets section 1/2 Notes - <<'EOF'\nbody\nEOF", false},
		{"heredoc with stderr merge", "git commit -F - <<'EOF' 2>&1\nmsg\nEOF", false},
		{"heredoc with dev null", "git commit -F - <<'EOF' >/dev/null\nmsg\nEOF", false},
		{"ticket add body with arrows", "gx tickets add e --slug s --body - <<'EOF'\nBlock `>` and a -> b, not >>x\nEOF", false},
		{"redirect after heredoc body", "gx tickets add e --body - <<'EOF'\nbody\nEOF\necho hi > out.txt", true},
		{"heredoc start with redirect", "cat <<'EOF' > a.go\npackage a\nEOF", true},
		{"commit trailer ending in >\"", "gx tickets section 1/2 Notes - <<'EOF'\nbody\nEOF\ngit commit -m \"subj\n\nCo-Authored-By: Claude <noreply@anthropic.com>\"", false},
		{"redirect into quoted path", "cat > \"a.go\" <<'EOF'\npackage a\nEOF", true},
		{"redirect after unbalanced apostrophe", "echo it's > a.go <<EOF\nx\nEOF", true},
		{"redirect between stray and real quotes", "echo it's > a.go; echo 'x' <<EOF\nx\nEOF", true},
		{"heredoc after quoted nil and apostrophe", "echo \"rows = [], <nil>; want a's alone\" && gx tickets section a/1 \"Spec deviations\" - <<'EOF'\nrows <nil>\nEOF", false},
		{"escaped quote then nil then heredoc", "gx tickets section a/1 X --note \"say \\\"x <nil>\" -<<'EOF'\nbody\nEOF", false},
		{"quoted arrow in commit message", "git commit -m \"a > b\" -F - <<'EOF'\nbody\nEOF", false},
		{"redirect after escaped quote argument", "echo \"say \\\"x\" > out.go <<'EOF'\nbody\nEOF", true},
		{"append redirect with heredoc", "cat >> a_test.go <<'EOF'\npackage a\nEOF", true},
		{"git status", `git status`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := guardBashCommand(tc.command)
			if (got != "") != tc.blocked {
				t.Errorf("guardBashCommand(%q) = %q, blocked want %v", tc.command, got, tc.blocked)
			}
			if tc.blocked && !strings.Contains(got, "Edit or Write") {
				t.Errorf("reason %q does not name Edit/Write", got)
			}
		})
	}
}

func TestGuardBashCommand_ReadOnlyScriptHeredocNamesTheWorkingRoute(t *testing.T) {
	t.Parallel()
	command := "python3 - <<'PY'\nprint(open('a.go').read())\nPY"
	for _, editTool := range []string{"the Edit or Write tool", "apply_patch"} {
		got := guardBashReason(command, editTool)
		for _, want := range []string{
			"read-only",
			"Write the script to a scratch file with " + editTool,
			"`python3 <file>`",
			"change files with " + editTool,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("guardBashReason(%q, %q) = %q, want it to hold %q", command, editTool, got, want)
			}
		}
	}
}

func TestAgentGuardBash_CodexHarness(t *testing.T) {
	t.Parallel()
	run := func(stdin string) (string, error) {
		c := newAgentGuardBashCmd()
		var stderr bytes.Buffer
		c.SetArgs([]string{"--harness", "codex"})
		c.SetIn(strings.NewReader(stdin))
		c.SetErr(&stderr)
		err := c.Execute()
		return stderr.String(), err
	}
	stderr, err := run(`{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"sed -i s/a/b/ x.go"}}`)
	var exitErr *cmdbase.ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != guardBashExitCode {
		t.Fatalf("err = %v, want ExitError{%d}", err, guardBashExitCode)
	}
	if !strings.Contains(stderr, "apply_patch") || strings.Contains(stderr, "Edit or Write") {
		t.Errorf("stderr = %q, want apply_patch and not Edit or Write", stderr)
	}
	for name, in := range map[string]string{
		"allowed command": `{"tool_name":"Bash","tool_input":{"command":"git status"}}`,
		"unreadable json": `not json`,
	} {
		if _, err := run(in); err != nil {
			t.Errorf("%s: err = %v, want nil", name, err)
		}
	}
}

func TestAgentGuardQuestion_Blocks(t *testing.T) {
	t.Parallel()
	c := newAgentGuardQuestionCmd()
	var stderr bytes.Buffer
	c.SetIn(strings.NewReader(`{"hook_event_name":"PreToolUse","tool_name":"request_user_input","tool_input":{}}`))
	c.SetErr(&stderr)
	var exitErr *cmdbase.ExitError
	if err := c.Execute(); !errors.As(err, &exitErr) || exitErr.Code != guardBashExitCode {
		t.Fatalf("err = %v, want ExitError{%d}", err, guardBashExitCode)
	}
	if !strings.Contains(stderr.String(), "gx tickets ask") || !strings.Contains(stderr.String(), "request_user_input") {
		t.Errorf("stderr = %q, want the gx tickets ask pointer", stderr.String())
	}
}

func TestAgentGuardBash_ExitCodes(t *testing.T) {
	t.Parallel()
	run := func(stdin string) (string, error) {
		c := newAgentGuardBashCmd()
		var stderr bytes.Buffer
		c.SetIn(strings.NewReader(stdin))
		c.SetErr(&stderr)
		err := c.Execute()
		return stderr.String(), err
	}

	stderr, err := run(`{"tool_input":{"command":"sed -i s/a/b/ x.go"}}`)
	var exitErr *cmdbase.ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != guardBashExitCode {
		t.Fatalf("err = %v, want ExitError{%d}", err, guardBashExitCode)
	}
	if !strings.Contains(stderr, "Edit or Write") {
		t.Errorf("stderr = %q, want a reason naming Edit/Write", stderr)
	}

	for name, in := range map[string]string{
		"allowed command": `{"tool_input":{"command":"git status"}}`,
		"unreadable json": `not json`,
	} {
		if _, err := run(in); err != nil {
			t.Errorf("%s: err = %v, want nil", name, err)
		}
	}
}
