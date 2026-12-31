// Package sleepguard holds the repo-wide guard against fixed time.Sleep calls
// in tests (docs/specs better-tests, story 48).
package sleepguard

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/repofiles"
)

// sleepCall matches a call. A value use such as `c.Sleep = time.Sleep` has no
// opening parenthesis and does not match.
var sleepCall = regexp.MustCompile(`\btime\.Sleep\(`)

// selfFile is this guard's own test file; its samples contain sleeps.
const selfFile = "sleepguard/sleepguard_test.go"

// allowed maps a test file to the number of time.Sleep calls it may hold. To
// remove a sleep, replace it with a condition wait and lower the count. Keep
// the map sorted, one entry per line.
var allowed = map[string]int{
	"brief/brief_test.go":                                              2, // poll loops with a deadline
	"check/check_test.go":                                              1, // poll loop with a deadline waiting on the go step
	"check/checklock/lock_test.go":                                     2, // a held-lock stand-in that sleeps until killed, and a poll loop with a deadline waiting on the lock state
	"cmd/brief/brief_cleancache_test.go":                               1, // negative wait: go clean does not run while a build holds the gate
	"cmd/brief/brief_test.go":                                          2, // poll loop with a deadline waiting on the fake go; a fixture test source that is slow on purpose
	"cmd/check/check_record_test.go":                                   3, // fixture test sources that are slow on purpose, run by a child go test
	"cmd/brief/brief_retention_test.go":                                1,
	"codexdoctor/session_test.go":                                      1, // poll loop with a deadline waiting on the rollout
	"codexsetup/setup_test.go":                                         1, // negative wait: a rerun leaves the files' mtimes alone
	"nativerunner/pty_launch_test.go":                                  1, // negative wait: the launch must still be waiting for delivery when cancelled
	"nativerunner/ptycodex/codex_prompt_test.go":                       3, // two poll loops with a deadline; negative wait: a queued prompt is not submitted
	"nativerunner/ptycodex/codex_test.go":                              2, // poll loops with a deadline
	"nativerunner/ptycodex/codexapproval_test.go":                      2, // poll loops with a deadline
	"procwatch/procwatch_test.go":                                      3, // a poll loop with a deadline; negative waits: a killed forker forks no more, a storm is not reported under the threshold
	"server/serverflows/devmode_failure_test.go":                       1, // negative wait: a crashed Vite is not restarted on its own
	"server/smalltaskpass/pass_test.go":                                1, // negative wait: a pass during the migrations would show within a few intervals
	"server/designs/designready_test.go":                               1, // negative wait: no Ready message follows a rescan
	"server/mockreview/holds_test.go":                                  1, // negative wait: a repeated check or an Agent during the hold would show within a few claim passes
	"server/prflow/giveup_test.go":                                     1, // negative wait: giving up on CI sends no second notice
	"server/prflow/markmerged_test.go":                                 1, // negative wait: a hand Mark as merged sends no merged notice
	"server/ticketwrite/blocked_pause_test.go":                         3, // negative waits: no pause before the dwell ends, after a re-check, or on a usage limit
	"server/budget/extrausage_internal_test.go":                        2, // poll loop with a deadline; negative wait: no second notice is sent
	"server/health/startincident_test.go":                              2, // poll loops with a deadline
	"testutil/agentfake/codex/codex_test.go":                           1, // poll loop with a deadline
	"testutil/agentfake/codex/codexdesign_test.go":                     1, // poll loop with a deadline
	"testutil/agentfake/codex/codexhooks_test.go":                      4, // poll loops with a deadline; negative waits: a held hook keeps the dialog open
	"testutil/gxfixture/limitsflows/spend_test.go":                     1, // poll loop with a deadline
	"testutil/gxfixture/storm_test.go":                                 1, // negative wait: the watchdog leaves a tree gx did not launch alone
	"testutil/gxfixture/detach/detach_test.go":                         1, // negative wait: the fixture does not end while its claude ancestor lives
	"testutil/gxfixture/deadsessions_test.go":                          1, // negative wait: none starts twice with the opt-in on
	"testutil/gxfixture/chatflows/nextprompt_test.go":                  1, // negative wait: a held turn does not end without a cue
	"cmd/cmdtest/cmdtest_test.go":                                      1, // negative wait: a restored wait hook must not fire
	"cmd/serverapi/server_agents_test.go":                              1,
	"cmd/serverapi/server_disk_status_test.go":                         1,
	"cmd/serverctl/server_logs_test.go":                                1,
	"harness/harness_test.go":                                          1,
	"nativerunner/conformance_test.go":                                 1,
	"nativerunner/headless_test.go":                                    3,
	"nativerunner/holder/holder_test.go":                               1,
	"nativerunner/holder/holderanswer_test.go":                         1, // negative wait: a request mismatch sends no key
	"nativerunner/holder/holderattach_test.go":                         1,
	"nativerunner/holder/holderwatch_test.go":                          1,
	"nativerunner/pty_pending_test.go":                                 1,
	"nativerunner/pty_ratelimit_test.go":                               1, // negative wait: another API error never marks the session limited
	"nativerunner/pty_test.go":                                         1,
	"ralphloop/notify/chat_eventsink_test.go":                          3,
	"ralphloop/commitless_test.go":                                     1, // negative wait: a kept worktree is not removed and no wait is scheduled
	"ralphloop/ticketops/claim_test.go":                                1,
	"ralphloop/notify/eventlog_notify_test.go":                         2,
	"ralphloop/ticketops/resumeticket_test.go":                         1,
	"ralphloop/notify/slack_transport_test.go":                         4, // 15 renamed slack_eventsink_test.go and dropped its entry by mistake
	"ralphloop/notify/telegram_transport_test.go":                      6, // same rename as slack_transport_test.go
	"server/budget/grace_test.go":                                      5,
	"server/budget/limits_test.go":                                     2,
	"server/configreload_chat_test.go":                                 2,
	"server/lifecycle/configreload_test.go":                            3, // the third is a negative wait: a banner the Desktop switch dropped would show by now
	"server/sched/deadlock_test.go":                                    4, // two are negative waits: a deadlock event for a Waiting epic would show by now
	"server/disk/diskhealth_test.go":                                   1, // negative wait: failed readings never leave the waiting state
	"server/disk/diskhold_test.go":                                     3,
	"server/disk/diskwatch_test.go":                                    3,
	"server/merge/handmerged_test.go":                                  2, // negative waits: an out-of-scope epic is not probed; a PR epic is not stamped
	"server/sched/fill_order_test.go":                                  1, // negative wait: a wrong later launch would show within a beat
	"server/sched/launchtest/headless_block_reclaim_test.go":           2,
	"server/health/healthprocs_test.go":                                3,
	"server/merge/latefinish_test.go":                                  1,
	"server/limits/spendlimit/release_test.go":                         1, // negative wait: no continue arrives within the release poll
	"server/limits/usage_codex_test.go":                                1, // negative wait: a limits-changed event would pass the event coalescer within it
	"server/epics/mapprogress_test.go":                                 1, // negative wait: a wrong stamp would land within a beat
	"server/merge/mergeflows/merge_finish_test.go":                     1,
	"server/merge/mergedecide_test.go":                                 3,
	"server/merge/mergeflows/mergefork_test.go":                        1,
	"server/merge/mergeflows/markmerged_notice_test.go":                1, // negative wait: a hand Mark as merged sends no merged notice
	"server/index/watch_poll_test.go":                                  3, // negative wait: a poll that ignored the hold would have run by now; two advance a synctest fake clock, no real wait
	"server/lifecycle/migrate_gate_test.go":                            1, // negative wait: a gate that leaks would have acted by now
	"server/projects/migrate_test.go":                                  1, // negative wait: a step that ignored the gate would have run by now
	"server/merge/missingtrunk_test.go":                                2,
	"server/queue/oneoffsweep_test.go":                                 2,
	"server/queue/pause_test.go":                                       1,
	"server/sched/launchtest/launch_inflight_test.go":                  1, // negative wait: a claim past the cap would show within a beat
	"server/health/stormwatch_test.go":                                 8, // negative waits: a kill or a second banner or a banner the Desktop switch dropped would show within a few polls; a spike that ended must outlast the streak limit
	"server/sched/launchtest/reclaim_waiting_test.go":                  1,
	"server/sched/ratelimit_claim_hold_test.go":                        1, // negative wait: a claim would show within a few ticks
	"server/sched/ratelimit_hold_run_test.go":                          1, // negative wait: a launch would show within a few ticks
	"server/recovery/recovery_notify_test.go":                          4,
	"server/recovery/recovery_investigate_test.go":                     1,
	"server/recovery/recovery_push_test.go":                            1, // negative wait: a wrong extra push would show within it
	"server/recovery/recovery_gates_test.go":                           6,
	"server/schedules/scheduler_test.go":                               1, // negative wait: a second run or a skip would show within a few checks
	"server/server_notify_test.go":                                     1,
	"server/ticketops/queue_permission_card_test.go":                   2, // negative waits: a pause would show once the dwell re-checks; a late event from the block would pass for the redraw's
	"server/sessions/askflows/askfallback_test.go":                     1, // negative wait: no fallback card lists for a picker, a permission prompt or an unreadable layout
	"server/sessions/retry_prompt_test.go":                             1, // negative wait: no second interrupt or prompt follows the retry
	"server/sessions/sessioninterrupt_test.go":                         1, // negative wait: Codex gets no Ctrl+C after its Esc
	"server/sessions/watchflows/sessionchatwatch_test.go":              3, // includes a negative wait: a turn that reaches no model leaves the switch unconfirmed
	"server/sessions/prompt/action_test.go":                            8, // includes a negative wait: a dropped rename hold types nothing
	"server/sessions/prompt/promptflows/switch_countdown_test.go":      2, // negative waits: a countdown left running would end in the window
	"server/sessions/prompt/promptflows/action_deliver_test.go":        1, // negative wait: a start-timeout card would come within a few grace windows
	"server/sessions/prompt/promptflows/firstprompt_deliver_test.go":   1, // negative wait: a retype or a card would come within a few grace windows
	"server/sessions/prompt/promptflows/deliver_table_test.go":         2, // negative waits: a stacked Enter, a retype or a second submission would come within a few grace windows
	"server/sessions/prompt/promptflows/autoadvance_countdown_test.go": 6, // negative waits: a countdown would start and end in the window; includes a held Design
	"server/sessions/prompt/promptflows/autoadvance_guard_test.go":     2,
	"server/sessions/prompt/nextflows/nextother_test.go":               2, // negative waits: a countdown would start and end in the window; includes a held Next prompt
	"server/sessions/prompt/promptflows/autoqueue_countdown_test.go":   1, // negative waits: a countdown would end in the window and queue nothing
	"server/sessions/prompt/promptflows/autoqueue_trigger_test.go":     2, // negative waits: a countdown would start and end in the window
	"server/sessions/prompt/answerflows/keys_test.go":                  2, // negative waits: no nudge follows a person's key; a guarded key keeps the countdown
	"server/sessions/prompt/rename_test.go":                            5, // negative waits: a rename of a Blocked, Rate-limited or Exited chat, or to an unchanged pinned name, types nothing; a held command is dropped on Exited and on a restart into Starting
	"server/sessions/prompt/sessionprompt_test.go":                     4, // four negative waits: no nudge or Continue follows a typed / command; a failure is not raised within the grace window
	"server/sessions/prompt/promptflows/design_question_test.go":       1, // negative wait: no Question follows within a few chat flushes
	"server/sessions/prompt/answerflows/codexquestion_test.go":         1, // negative wait: no Question push follows a Fix session's open question call within a few chat flushes
	"server/sessions/askflows/askpush_test.go":                         1, // negative wait: no second or other-class Question follows within a few chat flushes
	"server/sessions/prompt/firstprompt_failure_test.go":               1,
	"server/sessions/prompt/firstprompt_launch_test.go":                1, // negative wait: a resend would come within a few ResendEvery
	"server/sessions/prompt/firstprompt_test.go":                       2,
	"server/sessions/prompt/promptflows/sessionprompt_slash_test.go":   2, // negative waits: no third Enter, retype or second compaction follows within a few grace windows
	"server/sessions/prompt/promptflows/firstprompt_signals_test.go":   2, // negative waits: no second start, nudge or repeat submission follows within a few grace windows
	"server/sessions/banners/sessions_banner_test.go":                  1,
	"server/sessions/sessions_failstart_test.go":                       1,
	"server/sessions/banners/sessions_failure_banner_test.go":          1,
	"server/sessions/sessions_test.go":                                 1,
	"server/limits/tokenpolltests/tokenpoll_test.go":                   3, // poll loop with a deadline; negative waits: no poll while a migration is held
	"server/merge/trunkconflict_claim_test.go":                         1,
	"server/servertest/ptyrunner_test.go":                              3, // negative waits: a wrong reap or kill would come within a few polls
	"server/merge/trunklock_test.go":                                   1,
	"server/serverflows/unavailable_test.go":                           1,
	"storecommit/storecommit_test.go":                                  1,
	"testutil/agentfake/tuiclaude/tui_test.go":                         10, // poll loop with a deadline; negative waits: a slow-marker status must stay busy; an unarmed slash prompt starts no turn; an ignored Allow keeps the dialog open; a lone Esc leaves the turn alone; a stall lands before the prompt; the registry delay (1s) must pass before the retry; the launch-record opt-out writes no user record
	"testutil/agentfake/tuiclaude/tui_localcmd_test.go":                1,  // negative wait: a compaction with no duration must stay busy
	"testutil/agentfake/worker_test.go":                                1,
	"testutil/gxfixture/limitsflows/cachegate_test.go":                 3, // two poll loops with a deadline; negative waits: the gate holds the clean
	"testutil/gxfixture/designflows/design_test.go":                    5,
	"testutil/gxfixture/limitsflows/disk_test.go":                      2,
	"testutil/gxfixture/limitsflows/limitburn_test.go":                 2, // poll loop with a deadline; a settle wait so the poll sees the first line
	"testutil/gxfixture/limitsflows/migrate_test.go":                   2, // poll loop with a deadline; negative wait: the hold must keep the server migrating
	"testutil/gxfixture/prflows/prflow_test.go":                        2, // negative wait: an open PR epic is not stamped merged after the stamp delay; a cancelled PR text opens nothing on the next poll
	"testutil/gxfixture/webflows/deliverscenarios_test.go":             1, // negative wait: an undecided launch slash prompt raises no card after the grace
	"testutil/gxfixture/limitsflows/restart_test.go":                   1, // poll loop with a deadline waiting on the running-agent count
	"testutil/gxfixture/designflows/united_test.go":                    1,
	"testutil/runnerfake/runnerfake_test.go":                           1,
	"tickets/epicstamp/stamp_lock_test.go":                             1,
	"tokenledger/ledger_test.go":                                       3, // mtime granularity: a no-op write must leave the file's mtime alone
	"ui/agents/attach_test.go":                                         1,
	"ui/agents/fake_client_test.go":                                    1,
	"ui/agents/focus_test.go":                                          2,
	"ui/app/title_bar_e2e_test.go":                                     1,
	"ui/components/runner_pty_test.go":                                 4,
	"ui/components/runner_test.go":                                     2,
	"ui/log/e2e_test.go":                                               2,
	"ui/push/push_test.go":                                             1,
	"ui/status/statusflows/e2e_test.go":                                1,
}

// countSleeps counts the time.Sleep calls in src. Lines that start with a
// comment do not count.
func countSleeps(src string) int {
	n := 0
	for line := range strings.SplitSeq(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		n += len(sleepCall.FindAllString(line, -1))
	}
	return n
}

// allowlistHint tells an agent which file to edit and that counts are exact.
const allowlistHint = " The allowlist is var allowed in sleepguard/sleepguard_test.go; the count must match exactly (a higher count fails, a lower one must be written down too)."

// compare returns one problem per file whose count differs from its allowance.
func compare(found, allow map[string]int) []string {
	var problems []string
	for path, n := range found {
		if n > allow[path] {
			problems = append(problems, fmt.Sprintf(
				"%s: allowed %d time.Sleep call(s), found %d. Replace the sleep with a condition wait (poll with a timeout). "+
					"Only a negative wait (proving nothing happens) may be added to the allowlist, with a reason."+allowlistHint,
				path, allow[path], n))
		}
	}
	for path, want := range allow {
		got := found[path]
		switch {
		case got >= want:
		case got == 0:
			problems = append(problems, fmt.Sprintf("%s: allowlist says %d, found none; drop the entry."+allowlistHint, path, want))
		default:
			problems = append(problems, fmt.Sprintf("%s: allowlist says %d, found %d; lower the count."+allowlistHint, path, want, got))
		}
	}
	sort.Strings(problems)
	return problems
}

func TestNoNewSleeps(t *testing.T) {
	found := map[string]int{}
	for _, path := range repofiles.List(t, "*_test.go") {
		if path == selfFile {
			continue
		}
		src, err := os.ReadFile(filepath.Join("..", path))
		if os.IsNotExist(err) {
			continue // tracked but deleted in the working tree
		}
		if err != nil {
			t.Fatal(err)
		}
		if n := countSleeps(string(src)); n > 0 {
			found[path] = n
		}
	}
	for _, p := range compare(found, allowed) {
		t.Error(p)
	}
}

func TestCountSleeps(t *testing.T) {
	cases := []struct {
		name, src string
		want      int
	}{
		{"call", "time.Sleep(d)", 1},
		{"call with spaces in args", "\ttime.Sleep(50 * time.Millisecond)", 1},
		{"value use", "c.Sleep = time.Sleep", 0},
		{"commented out", "// time.Sleep(d)", 0},
		{"indented comment", "\t// time.Sleep(d)", 0},
		{"two lines", "time.Sleep(a)\nx()\ntime.Sleep(b)", 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := countSleeps(c.src); got != c.want {
				t.Fatalf("countSleeps = %d, want %d", got, c.want)
			}
		})
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		name         string
		found, allow map[string]int
		wantContains string // empty means no problem
	}{
		{"exact match", map[string]int{"a_test.go": 2}, map[string]int{"a_test.go": 2}, ""},
		{"over", map[string]int{"a_test.go": 3}, map[string]int{"a_test.go": 2}, "allowed 2 time.Sleep call(s), found 3"},
		{"under", map[string]int{"a_test.go": 1}, map[string]int{"a_test.go": 2}, "lower the count"},
		{"gone", map[string]int{}, map[string]int{"a_test.go": 2}, "drop the entry"},
		{"not listed", map[string]int{"b_test.go": 1}, map[string]int{}, "allowed 0 time.Sleep call(s), found 1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(compare(c.found, c.allow), "\n")
			if c.wantContains == "" {
				if got != "" {
					t.Fatalf("unexpected problems: %s", got)
				}
				return
			}
			if !strings.Contains(got, c.wantContains) {
				t.Fatalf("problems %q do not contain %q", got, c.wantContains)
			}
			for _, want := range []string{"sleepguard/sleepguard_test.go", "must match exactly"} {
				if !strings.Contains(got, want) {
					t.Fatalf("problems %q do not contain %q", got, want)
				}
			}
		})
	}
}
