// Package spawnguard holds the repo-wide guard that lets the number of process
// spawns in each test file only shrink.
package spawnguard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/repofiles"
)

// selfFile is this guard's own test file; its samples contain spawns.
const selfFile = "spawnguard/spawnguard_test.go"

// spawnMethods and spawnFuncs name the spawn helpers that wrap exec.Command.
// Selector calls are matched by method name only: without type checking the
// receiver type is unknown, so an unrelated method with the same name counts.
var (
	// Gx and TryGx: fixturetest (*Running); cli: gxfixture's fixture;
	// MustGitExported: testutil's git helper called from other packages.
	spawnMethods = map[string]bool{"Gx": true, "TryGx": true, "cli": true, "MustGitExported": true}
	// Bare calls inside the helper packages themselves.
	spawnFuncs = map[string]bool{"mustGit": true, "mustRun": true, "MustGitExported": true, "runGx": true}
)

// seed maps a test file to the number of process spawns it may hold. A file
// below its seed passes without an edit; a file above it fails. A file not
// listed has a seed of 0. Keep the map sorted, one entry per line.
var seed = map[string]int{
	"agentrunner/imports_test.go":                                  1,
	"backgroundtask/process_test.go":                               1,
	"backgroundtask/stop_test.go":                                  1,
	"check/check_test.go":                                          1,
	"check/checklock/lock_test.go":                                 2,
	"claudedoctor/doctor_test.go":                                  1,
	"claudedoctor/ptylive_test.go":                                 1,
	"cleanupscan/merged_test.go":                                   12,
	"cleanupscan/worktrees_test.go":                                3,
	"cmd/agent/designs_test.go":                                    2,
	"cmd/brief/brief_against_test.go":                              1,
	"cmd/brief/brief_base_node_test.go":                            3,
	"cmd/brief/brief_base_sweep_test.go":                           3,
	"cmd/brief/brief_base_test.go":                                 5,
	"cmd/brief/brief_cleancache_test.go":                           1,
	"cmd/brief/brief_conflicts_test.go":                            2,
	"cmd/brief/sortfailure_test.go":                                1,
	"cmd/check/check_defaults_test.go":                             2,
	"cmd/check/check_record_test.go":                               1,
	"cmd/check/check_test.go":                                      6,
	"cmd/claude/claude_statusline_test.go":                         1,
	"cmd/cmdtest/fixtures_test.go":                                 1,
	"cmd/evolve/evolve_inputs_test.go":                             1,
	"cmd/gitops/bump_test.go":                                      5,
	"cmd/gitops/cleanup_scan_test.go":                              18,
	"cmd/gitops/merge_test.go":                                     14,
	"cmd/gitops/push_test.go":                                      2,
	"cmd/gitops/stashify_test.go":                                  3,
	"cmd/initiatives/initiatives_test.go":                          1,
	"cmd/project/project_editconfig_test.go":                       4,
	"cmd/project/project_onboard_test.go":                          1,
	"cmd/serverctl/server_start_test.go":                           1,
	"cmd/serverctl/server_test.go":                                 2,
	"cmd/skills/agents_test.go":                                    9,
	"cmd/ticketref/ticketref_test.go":                              1,
	"cmd/tickets/tickets_finish_guard_test.go":                     5,
	"cmd/tickets/tickets_show_test.go":                             1,
	"cmd/ticketsdraft/again_test.go":                               1,
	"cmd/ticketsdraft/slicenames_test.go":                          2,
	"cmd/ticketsflow/epic_name_test.go":                            1,
	"cmd/ticketsflow/tickets_follow_up_test.go":                    1,
	"cmd/ticketsmigrate/tickets_migrate_backfill_test.go":          1,
	"cmd/ticketsmigrate/tickets_migrate_cancelled_test.go":         4,
	"cmd/ticketsmigrate/tickets_migrate_creation_test.go":          6,
	"cmd/ticketsmigrate/tickets_migrate_totals_test.go":            2,
	"cmd/ticketspublish/checks_test.go":                            1,
	"cmd/ticketspublish/split_test.go":                             1,
	"deliverguard/deliverguard_test.go":                            1,
	"git/branch_test.go":                                           8,
	"git/commit_test.go":                                           3,
	"git/configenv_test.go":                                        1,
	"git/history/amend_test.go":                                    3,
	"git/history/cherry_pick_test.go":                              17,
	"git/history/merge_test.go":                                    14,
	"git/history/prrange_test.go":                                  16,
	"git/history/reflog_test.go":                                   2,
	"git/history/reword_test.go":                                   4,
	"git/history/squash_test.go":                                   2,
	"git/log_entries_test.go":                                      2,
	"git/log_test.go":                                              10,
	"git/pr/pr_test.go":                                            4,
	"git/pr/read_test.go":                                          1,
	"git/rangediff/blob_test.go":                                   2,
	"git/rangediff/commits_test.go":                                18,
	"git/rangediff/rangediff_test.go":                              12,
	"git/rangediff/snapshot_test.go":                               14,
	"git/refquery_test.go":                                         9,
	"git/refread_test.go":                                          6,
	"git/remote_test.go":                                           17,
	"git/stage/commit_diff_test.go":                                43,
	"git/stage/delta_test.go":                                      6,
	"git/stage/stage_test.go":                                      17,
	"git/status_test.go":                                           9,
	"git/tag_test.go":                                              13,
	"git/worktree_test.go":                                         2,
	"harness/claudepid_test.go":                                    1,
	"harness/codex_test.go":                                        2,
	"harness/codexwatch_test.go":                                   1,
	"migratefail/migratefail_test.go":                              1,
	"migrations/epicrange_test.go":                                 4,
	"nativerunner/builtfakes_test.go":                              1,
	"nativerunner/holder/holder_test.go":                           2,
	"nativerunner/holder/holderwatch_test.go":                      1,
	"nativerunner/holder/proccap_test.go":                          2,
	"nativerunner/ptycodex/support_test.go":                        1,
	"nativerunner/stop_test.go":                                    1,
	"playwrightguard/budget_guard_test.go":                         1,
	"proccap/proccap_test.go":                                      1,
	"procwatch/procwatch_test.go":                                  2,
	"projectlock/projectlock_test.go":                              1,
	"ralphloop/commitless_test.go":                                 1,
	"ralphloop/conflict_resolution_production_test.go":             9,
	"ralphloop/deps/deps_test.go":                                  3,
	"ralphloop/finish_detached_head_test.go":                       2,
	"ralphloop/merge/cherrypick_core_test.go":                      4,
	"ralphloop/merge/merge_test.go":                                12,
	"ralphloop/merge/merged_address_test.go":                       2,
	"ralphloop/merge/reflog_test.go":                               14,
	"ralphloop/prepare_deps_test.go":                               1,
	"ralphloop/stackedtest/stacked_test.go":                        1,
	"ralphloop/ticketops/store_commit_test.go":                     1,
	"scripts/compare_implement_tickets_test.go":                    1,
	"scripts/count_verify_catches_test.go":                         1,
	"scripts/proc_cap_test.go":                                     5,
	"scripts/scratch_server_test.go":                               3,
	"scripts/soak_test.go":                                         2,
	"scripts/sync_vendored_skills_test.go":                         2,
	"scripts/test_sh_test.go":                                      1,
	"scripts/timing_test.go":                                       2,
	"scripts/watch_changes_test.go":                                1,
	"scripts/webtypes_check_test.go":                               1,
	"selfbuild/selfbuild_test.go":                                  1,
	"server/archive/design_test.go":                                1,
	"server/chatdrafts/hook_test.go":                               2,
	"server/claudelogin/signinlimits_test.go":                      1,
	"server/cleanup/write_test.go":                                 1,
	"server/devbuild/leftover_test.go":                             1,
	"server/devvite/pnpm_internal_test.go":                         1,
	"server/diff/diff_test.go":                                     25,
	"server/diff/worktree_test.go":                                 8,
	"server/diff/worktree_ticket_test.go":                          8,
	"server/health/stormwatch_test.go":                             2,
	"server/judges/history_test.go":                                6,
	"server/lifecycle/helpers_test.go":                             1,
	"server/merge/dirtyland_test.go":                               2,
	"server/merge/ensure_worktree_test.go":                         1,
	"server/merge/epicmerge_repo_test.go":                          1,
	"server/merge/mergeerror_test.go":                              1,
	"server/merge/mergeflows/epicmerge_test.go":                    1,
	"server/merge/mergeflows/merge_finish_test.go":                 1,
	"server/merge/mergerecover_test.go":                            7,
	"server/prflow/conflict_test.go":                               2,
	"server/prflow/foreigncommit_test.go":                          1,
	"server/procgroup/procgroup_test.go":                           3,
	"server/projects/migrate_test.go":                              4,
	"server/recovery/recovery_gates_test.go":                       1,
	"server/sched/finish_test.go":                                  1,
	"server/sched/judgetest/judge_test.go":                         1,
	"server/sched/launch_internal_test.go":                         1,
	"server/sched/launchtest/launch_note_lifecycle_test.go":        1,
	"server/sched/launchtest/launch_stop_rollback_test.go":         2,
	"server/sched/launchtest/realgit_launch_test.go":               1,
	"server/sched/launchtest/waitinglabel_test.go":                 1,
	"server/sched/loginflows/login_conflict_start_test.go":         1,
	"server/sched/rootrefs_test.go":                                2,
	"server/servertest/ptyrunner_test.go":                          1,
	"server/sessions/askflows/helpers_test.go":                     1,
	"server/sessions/askflows/unreadable_test.go":                  1,
	"server/sessions/convflows/claude_start_refusal_flows_test.go": 1,
	"server/sessions/convflows/claude_start_refusal_test.go":       2,
	"server/sessions/holdercleanup_test.go":                        2,
	"server/sessions/prompt/rename_test.go":                        1,
	"server/sessions/sessions_test.go":                             3,
	"server/settingsapi/write_api_test.go":                         1,
	"server/ticketops/ask_keep_worktree_test.go":                   2,
	"server/ticketops/store_commit_test.go":                        1,
	"server/ticketops/ticketwrites_test.go":                        2,
	"server/ticketwrite/relaunch_test.go":                          1,
	"skills/codex_discovery_test.go":                               1,
	"syshealth/darwin_proc_test.go":                                1,
	"syshealth/pidalive_test.go":                                   1,
	"syshealth/process_test.go":                                    1,
	"testutil/agentfake/codex/codex_test.go":                       3,
	"testutil/agentfake/codex/codexhooks_test.go":                  1,
	"testutil/agentfake/tuiclaude/tui_descendants_test.go":         2,
	"testutil/agentfake/tuiclaude/tui_loginturns_test.go":          1,
	"testutil/agentfake/worker_test.go":                            1,
	"testutil/claudefake/claudefake_test.go":                       1,
	"testutil/ghfake/ghfake_test.go":                               4,
	"testutil/gxfixture/bgprogress_test.go":                        3,
	"testutil/gxfixture/cardpages_test.go":                         2,
	"testutil/gxfixture/chatflows/chatquestions_test.go":           3,
	"testutil/gxfixture/costflows/costpopover_test.go":             1,
	"testutil/gxfixture/costflows/costrestart_test.go":             1,
	"testutil/gxfixture/deadrun_test.go":                           4,
	"testutil/gxfixture/deadsessions_test.go":                      8,
	"testutil/gxfixture/designflows/backlog_test.go":               4,
	"testutil/gxfixture/designflows/claimcards_test.go":            2,
	"testutil/gxfixture/designflows/codeareas_test.go":             3,
	"testutil/gxfixture/designflows/codexscenarios_test.go":        1,
	"testutil/gxfixture/designflows/commandsscenarios_test.go":     5,
	"testutil/gxfixture/designflows/design_test.go":                13,
	"testutil/gxfixture/designflows/forkhooks_test.go":             2,
	"testutil/gxfixture/designflows/forkscenarios_test.go":         1,
	"testutil/gxfixture/designflows/keepworktree_test.go":          8,
	"testutil/gxfixture/designflows/launchdeliver_test.go":         2,
	"testutil/gxfixture/designflows/launchstate_test.go":           3,
	"testutil/gxfixture/designflows/projectnames_test.go":          4,
	"testutil/gxfixture/designflows/projectnamesjudge_test.go":     3,
	"testutil/gxfixture/designflows/promotescenarios_test.go":      4,
	"testutil/gxfixture/designflows/questionscenarios_test.go":     1,
	"testutil/gxfixture/designflows/ready_test.go":                 16,
	"testutil/gxfixture/designflows/reviewbundle_test.go":          1,
	"testutil/gxfixture/designflows/stallscenarios_test.go":        2,
	"testutil/gxfixture/designflows/united_test.go":                2,
	"testutil/gxfixture/designflows/workspaces_test.go":            7,
	"testutil/gxfixture/disk_test.go":                              1,
	"testutil/gxfixture/drafts_test.go":                            2,
	"testutil/gxfixture/env_test.go":                               3,
	"testutil/gxfixture/envflows/controls_headless_test.go":        5,
	"testutil/gxfixture/envflows/controls_test.go":                 2,
	"testutil/gxfixture/envflows/envvars_test.go":                  1,
	"testutil/gxfixture/envflows/launches_test.go":                 4,
	"testutil/gxfixture/fixturetest/stop_test.go":                  1,
	"testutil/gxfixture/fixturetest/tmpdir_test.go":                1,
	"testutil/gxfixture/health_test.go":                            1,
	"testutil/gxfixture/herdrremoval_test.go":                      6,
	"testutil/gxfixture/initiativeflows/initiative_test.go":        2,
	"testutil/gxfixture/limitsflows/cachegate_test.go":             4,
	"testutil/gxfixture/limitsflows/disk_test.go":                  4,
	"testutil/gxfixture/limitsflows/limitburn_test.go":             2,
	"testutil/gxfixture/limitsflows/limits_test.go":                2,
	"testutil/gxfixture/limitsflows/limitstimed_test.go":           5,
	"testutil/gxfixture/limitsflows/migrate_test.go":               4,
	"testutil/gxfixture/limitsflows/restart_test.go":               3,
	"testutil/gxfixture/limitsflows/spend_test.go":                 3,
	"testutil/gxfixture/limitsflows/spendlimit_refused_test.go":    3,
	"testutil/gxfixture/limitsflows/spendlimit_test.go":            1,
	"testutil/gxfixture/limitsflows/spendpage_test.go":             2,
	"testutil/gxfixture/limitsflows/spendpagecodex_test.go":        1,
	"testutil/gxfixture/limitsflows/statspage_test.go":             3,
	"testutil/gxfixture/loginflows/claudelogin_test.go":            1,
	"testutil/gxfixture/loginflows/signin_test.go":                 1,
	"testutil/gxfixture/main_test.go":                              3,
	"testutil/gxfixture/modelswitch_test.go":                       11,
	"testutil/gxfixture/prflows/prflow_test.go":                    3,
	"testutil/gxfixture/settings_test.go":                          1,
	"testutil/gxfixture/spec/slicepages/slicepages_test.go":        2,
	"testutil/gxfixture/subagents_test.go":                         2,
	"testutil/gxfixture/ticketwriters_test.go":                     2,
	"testutil/gxfixture/tuiflows/tui_test.go":                      9,
	"testutil/gxfixture/webflows/answered_test.go":                 2,
	"testutil/gxfixture/webflows/bulkactions_test.go":              5,
	"testutil/gxfixture/webflows/cardscenario_test.go":             4,
	"testutil/gxfixture/webflows/chat_test.go":                     1,
	"testutil/gxfixture/webflows/chatserver_test.go":               1,
	"testutil/gxfixture/webflows/chattickets_test.go":              1,
	"testutil/gxfixture/webflows/contextwindow_test.go":            1,
	"testutil/gxfixture/webflows/defaultharness_test.go":           1,
	"testutil/gxfixture/webflows/deliverscenarios_test.go":         2,
	"testutil/gxfixture/webflows/devbuild_test.go":                 2,
	"testutil/gxfixture/webflows/epicdiff_test.go":                 9,
	"testutil/gxfixture/webflows/epicwaiting_test.go":              5,
	"testutil/gxfixture/webflows/hostfiles_test.go":                5,
	"testutil/gxfixture/webflows/imagesscenarios_test.go":          3,
	"testutil/gxfixture/webflows/initiative_test.go":               1,
	"testutil/gxfixture/webflows/interruptedscenarios_test.go":     2,
	"testutil/gxfixture/webflows/judgerun_test.go":                 2,
	"testutil/gxfixture/webflows/judgescenario_test.go":            2,
	"testutil/gxfixture/webflows/judgeshapes_test.go":              4,
	"testutil/gxfixture/webflows/judgesource_test.go":              3,
	"testutil/gxfixture/webflows/judgeupgrade_test.go":             6,
	"testutil/gxfixture/webflows/judgeusage_test.go":               2,
	"testutil/gxfixture/webflows/mapscenarios_test.go":             1,
	"testutil/gxfixture/webflows/noticesscenarios_test.go":         1,
	"testutil/gxfixture/webflows/oneoffsageout_test.go":            2,
	"testutil/gxfixture/webflows/oneoffsscenario_test.go":          2,
	"testutil/gxfixture/webflows/questionscenarios_test.go":        6,
	"testutil/gxfixture/webflows/rest_test.go":                     1,
	"testutil/gxfixture/webflows/retrolinks_test.go":               5,
	"testutil/gxfixture/webflows/schedules_test.go":                2,
	"testutil/gxfixture/webflows/splitdesign_test.go":              1,
	"testutil/gxfixture/webflows/twoslice_test.go":                 1,
	"testutil/gxfixture/webflows/worktreediff_test.go":             1,
	"testutil/gxfixture/webperfflows/webperf_test.go":              1,
	"testutil/readfake/readfake_test.go":                           2,
	"testutil/repo_maintenance_test.go":                            1,
	"testutil/vitefake/vitefake_test.go":                           2,
	"testutil/vtterm/vtterm_test.go":                               1,
	"tickets/epicname/slicenames_test.go":                          1,
	"tickets/ticketgit/trunk_cache_test.go":                        13,
	"tickets/ticketgit/trunk_test.go":                              11,
	"ui/amend/amend_test.go":                                       2,
	"ui/bump/bump_test.go":                                         1,
	"ui/commit/e2e_test.go":                                        7,
	"ui/commit/image_diff_test.go":                                 4,
	"ui/commit/model_keys_test.go":                                 1,
	"ui/commit/trunk_test.go":                                      1,
	"ui/commitops/commitops_test.go":                               2,
	"ui/log/e2e_test.go":                                           6,
	"ui/log/model_rows_test.go":                                    4,
	"ui/log/trunk_test.go":                                         1,
	"ui/stash/stash_test.go":                                       1,
	"ui/stashlist/list_panel_test.go":                              1,
	"ui/stashlist/model_mouse_test.go":                             1,
	"ui/status/actions_test.go":                                    6,
	"ui/status/ai_keys_test.go":                                    2,
	"ui/status/image_diff_test.go":                                 2,
	"ui/status/model_diffpane_test.go":                             30,
	"ui/status/model_filetree_test.go":                             8,
	"ui/status/model_layout_test.go":                               2,
	"ui/status/model_nav_test.go":                                  4,
	"ui/status/model_search_yank_test.go":                          9,
	"ui/status/model_staging_test.go":                              10,
	"ui/status/statusflows/e2e_test.go":                            11,
	"ui/status/trunk_test.go":                                      4,
	"ui/tickets/start_session_test.go":                             3,
	"ui/worktrees/trunk_test.go":                                   1,
}

// parseSample parses a sample source for the counting tests.
func parseSample(t *testing.T, src string) *ast.File {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "src.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return f
}

// countSpawns counts the spawn calls in a parsed file.
func countSpawns(f *ast.File) int {
	n := 0
	ast.Inspect(f, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fn := call.Fun.(type) {
		case *ast.SelectorExpr:
			if pkg, ok := fn.X.(*ast.Ident); ok && pkg.Name == "exec" && (fn.Sel.Name == "Command" || fn.Sel.Name == "CommandContext") {
				n++
			} else if spawnMethods[fn.Sel.Name] {
				n++
			}
		case *ast.Ident:
			if spawnFuncs[fn.Name] {
				n++
			}
		}
		return true
	})
	return n
}

// compare returns one problem per file whose count is above its seed. A count
// below the seed is not a problem.
func compare(found, seed map[string]int) []string {
	var problems []string
	for path, n := range found {
		if n > seed[path] {
			problems = append(problems, fmt.Sprintf(
				"%s: seed allows %d process spawn(s), found %d. Use a fake or an in-process call instead of a new exec.Command, gx or git call. "+
					"The seed is var seed in spawnguard/spawnguard_test.go; counts may only go down.",
				path, seed[path], n))
		}
	}
	sort.Strings(problems)
	return problems
}

func countRepo(t *testing.T) map[string]int {
	t.Helper()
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
		f, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		if err != nil {
			continue // not valid Go (for example a testdata sample)
		}
		if n := countSpawns(f); n > 0 {
			found[path] = n
		}
	}
	return found
}

func TestNoNewSpawns(t *testing.T) {
	for _, p := range compare(countRepo(t), seed) {
		t.Error(p)
	}
}

func TestCountSpawns(t *testing.T) {
	cases := []struct {
		name, body string
		want       int
	}{
		{"exec.Command", `exec.Command("git", "status")`, 1},
		{"exec.CommandContext", `exec.CommandContext(ctx, "git")`, 1},
		{"fixture Gx", `r.Gx(t, "tickets", "show")`, 1},
		{"fixture TryGx", `r.TryGx(t, "x")`, 1},
		{"git helper", `testutil.MustGitExported(t, dir, "init")`, 1},
		{"bare helpers", `mustGit(t, dir); runGx(gx, env, "", nil)`, 2},
		{"value use", `f := exec.Command`, 0},
		{"unrelated call", `fmt.Println("x")`, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := "package p\nfunc f() {\n" + c.body + "\n}\n"
			if got := countSpawns(parseSample(t, src)); got != c.want {
				t.Fatalf("countSpawns = %d, want %d", got, c.want)
			}
		})
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		name         string
		found, seed  map[string]int
		wantContains string // empty means no problem
	}{
		{"equal", map[string]int{"a_test.go": 2}, map[string]int{"a_test.go": 2}, ""},
		{"above", map[string]int{"a_test.go": 3}, map[string]int{"a_test.go": 2}, "a_test.go: seed allows 2 process spawn(s), found 3"},
		{"below", map[string]int{"a_test.go": 1}, map[string]int{"a_test.go": 2}, ""},
		{"gone", map[string]int{}, map[string]int{"a_test.go": 2}, ""},
		{"not seeded", map[string]int{"b_test.go": 1}, map[string]int{}, "b_test.go: seed allows 0 process spawn(s), found 1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(compare(c.found, c.seed), "\n")
			if c.wantContains == "" {
				if got != "" {
					t.Fatalf("unexpected problems: %s", got)
				}
				return
			}
			if !strings.Contains(got, c.wantContains) {
				t.Fatalf("problems %q do not contain %q", got, c.wantContains)
			}
		})
	}
}
