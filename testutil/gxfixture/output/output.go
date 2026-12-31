// Package output is the JSON gxfixture prints. It is apart from spec to keep
// spec under its size limit.
package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/server/wire"
)

// Filer is a seeded session a flow can act as: its id (the GX_AGENT_SESSION
// value) and the directory it runs in.
type Filer struct {
	Session string `json:"session"`
	Cwd     string `json:"cwd"`
}

// SubagentsOutput names the parent session and its Agent tool_use ids, by the
// name the shape gives them (running, finished, missing, ...).
type SubagentsOutput struct {
	SessionID string            `json:"session_id"`
	Calls     map[string]string `json:"calls"`
	// ParentPath is the parent's transcript or rollout, which a flow appends to.
	ParentPath string `json:"parent_path"`
}

// Output is the JSON gxfixture prints once the server answers.
type Output struct {
	// SeededAt is the one clock reading every seeded timestamp is relative to.
	SeededAt time.Time `json:"seeded_at"`
	// WebURL is the plain URL: it signs nobody in. Cookie is the web login's
	// cookie value under CookieName, from the setup the fixture finished; it is
	// empty in the web-setup and web-login scenarios, where the page starts signed out.
	// Password is the web password, empty while the setup is pending.
	WebURL string `json:"web_url"`
	// Pages maps a page name to its full URL, for every scenario: "home", then
	// "draft_1".. (Design drafts), "chat_draft_1".. and "session_1.." (agent sessions,
	// by id), plus "design_<address>" per Design session (its Design page) and
	// "session_<name>" per session with a set name (see BuildPages). `--env` exports
	// each as GXF_PAGE_<NAME>.
	Pages      map[string]string `json:"pages"`
	CookieName string            `json:"cookie_name"`
	Cookie     string            `json:"cookie"`
	Password   string            `json:"password,omitempty"`
	// TOTPSecret and TOTPStep (the last step used) are left out when the server
	// runs with server.web.totp=false.
	TOTPSecret string `json:"totp_secret,omitempty"`
	TOTPStep   int64  `json:"totp_step,omitempty"`
	StateDir   string `json:"state_dir"`
	Socket     string `json:"socket"`
	HoldFile   string `json:"hold_file"`
	// Env is what a CLI verb needs to reach this server and no other.
	Env []string `json:"env"`
	// Gx is the gx binary the server runs.
	Gx string `json:"gx"`
	// DiskDir holds the fake disk's control files: free and clean.
	DiskDir string `json:"disk_dir"`
	// HealthDir holds the fake CPU and memory control file: system.
	HealthDir string `json:"health_dir"`
	// GateDir holds the cache-gate scenarios' fake go (bin/go) and its control files; empty elsewhere.
	// The launch-held scenario also uses it: bin/npm waits while npm-hold exists, and npm-started marks the wait.
	GateDir string `json:"gate_dir,omitempty"`
	// ForkHookDir is the server's GX_FORK_HOOK_DIR: create save-fail or start-fail in it to arm that
	// draft failure, remove the file to disarm; empty unless the scenario sets ForkHooks.
	ForkHookDir string `json:"fork_hook_dir,omitempty"`
	// ConfigFile is the global config file; edit it and run `gx server reload-config` to change a setting live.
	ConfigFile string `json:"config_file"`
	// ChatCapture is the file the chat-capture scenario's endpoint appends every Slack and
	// Telegram post to, one JSON line each; empty elsewhere.
	ChatCapture string `json:"chat_capture,omitempty"`
	// PushServiceURL, PushControl and PushCapture belong to the fake push service of a
	// PushService scenario: its base URL, the file whose content picks the answer, and the
	// file it appends one JSON line per request to; empty elsewhere.
	PushServiceURL string `json:"push_service_url,omitempty"`
	PushControl    string `json:"push_control,omitempty"`
	PushCapture    string `json:"push_capture,omitempty"`
	// RestartDir holds the fake restart binary's control files; empty outside the restart scenarios.
	RestartDir string `json:"restart_dir,omitempty"`
	// MigrateDir holds the migrate scenarios' control files and server script (see migrate.go); empty elsewhere.
	MigrateDir string `json:"migrate_dir,omitempty"`
	// JudgeHook is the file of hooked judges (`<address> fail|hold|refuse` lines) of the judge scenario's run shape; empty elsewhere.
	JudgeHook string `json:"judge_hook,omitempty"`
	// JudgeRatios is the median ratio of each harness (claude, codex) in the batch shape's history; empty elsewhere.
	JudgeRatios map[string]float64 `json:"judge_ratios,omitempty"`
	// LogFile holds only what the server process prints, such as a crash trace.
	// Warnings (such as "disk cleanup command failed") go to the server log:
	// read it with `gxfixture gx <pid> server logs`.
	LogFile string `json:"log_file"`
	// AgentTranscript is the held fake agent's transcript path in the spend
	// scenario; the directory may not exist yet.
	AgentTranscript string `json:"agent_transcript,omitempty"`
	// CheckWaitingFile is the live check-lock waiting state of the check-lock
	// scenario; removing it ends the wait. Empty elsewhere.
	CheckWaitingFile string `json:"check_waiting_file,omitempty"`
	// RateLimitReleaseFile is the file whose creation ends the rate-limit hold of a
	// RateLimitFromUsage scenario; the hold lasts until then. Empty elsewhere.
	RateLimitReleaseFile string `json:"ratelimit_release_file,omitempty"`
	// LateFinishScanHoldFile is the file whose presence stops the server's late-finish
	// rescan, so a flow's answer meets the late finish first. Empty elsewhere.
	LateFinishScanHoldFile string `json:"late_finish_scan_hold_file,omitempty"`
	// Transcripts are the limit-burn live shape's Claude transcript paths, keyed
	// queue, one_off, design and other, plus the sessions that set SessionSpec.Key;
	// the directories may not exist yet.
	Transcripts map[string]string `json:"transcripts,omitempty"`
	// Filers are the sessions that set SessionSpec.Key, by key: a flow runs a
	// command as that agent with GX_AGENT_SESSION=Session in Cwd.
	Filers map[string]Filer `json:"filers,omitempty"`
	// TaskFiles are the bg-progress scenario's task output files a flow grows, by name.
	TaskFiles map[string]string `json:"task_files,omitempty"`
	// Subagents is the subagents scenario's session id and call ids; the paths a flow
	// writes to (the subagent files and their meta.json) are in TaskFiles.
	Subagents *SubagentsOutput `json:"subagents,omitempty"`
	// CodexSessionsDir holds the held Codex worker's rollout in the limit-burn
	// scenario; empty elsewhere.
	CodexSessionsDir string `json:"codex_sessions_dir,omitempty"`
	// DevControlFile is the fake pnpm's control file (package vitefake) in the
	// dev-mode and dev-build scenarios: rewrite it to move the fake, e.g.
	// {"vite":"crash"}. Empty elsewhere.
	DevControlFile string `json:"dev_control_file,omitempty"`
	// DevBuildDir holds the dev-build scenario's checkouts, fakes and their control
	// files (package devbuildseed); empty elsewhere.
	DevBuildDir string `json:"dev_build_dir,omitempty"`
	// MockURL is the base URL serving --mock-dir; empty without the flag.
	MockURL string `json:"mock_url,omitempty"`
	// BrowserSession names this worktree's playwright-cli session (`-s=<name>`): the
	// worktree directory is unique per sibling session and stable across calls, so
	// concurrent sessions never share a browser.
	BrowserSession string `json:"browser_session,omitempty"`
	// Worktree is the directory the fixture was started from, so an agent can tell
	// its own fixture from a sibling worktree's.
	Worktree string `json:"worktree,omitempty"`
	// PID is the fixture's own process id; `gxfixture stop <pid>` ends it.
	PID int `json:"pid"`
	// Repo is the demo repo (`<root>/repo`); Worktree is the checkout, not this.
	Repo string `json:"repo,omitempty"`
	// OutsideTreePID is the root of the process tree an OutsideTree scenario
	// started outside gx; empty elsewhere.
	OutsideTreePID int `json:"outside_tree_pid,omitempty"`
	// GHState is the fake gh's state file and Origin the bare origin of the pr-flow
	// scenarios; edit the file to change CI mid-run. Empty elsewhere.
	GHState string `json:"gh_state,omitempty"`
	Origin  string `json:"origin,omitempty"`
	// FeatureWorktree is demo's `feature` worktree, in scenarios that make one.
	FeatureWorktree string `json:"feature_worktree,omitempty"`
	// HostFiles is the host-files scenario's paths; nil elsewhere.
	HostFiles *HostFilesOutput `json:"host_files,omitempty"`
	// WorktreeDiff is the worktree-diff scenario's targets; nil elsewhere.
	WorktreeDiff *WorktreeDiffOutput `json:"worktree_diff,omitempty"`
	// ModelFakes is the model-switch scenario's fake files; nil elsewhere.
	ModelFakes *ModelFakesOutput `json:"model_fakes,omitempty"`
	// EnvVars is the env-vars scenario's launch log and folders; nil elsewhere.
	EnvVars *EnvVarsOutput `json:"env_vars,omitempty"`
	// LimitsTimed is the limits-timed scenario's fake files; nil elsewhere.
	LimitsTimed *LimitsTimedOutput `json:"limits_timed,omitempty"`
	// ClaudeLogin is the claude-login scenario's fake login files; nil elsewhere.
	ClaudeLogin *ClaudeLoginOutput `json:"claude_login,omitempty"`
	// AppNoticesDir holds the `build` file of the app-notices new-version shape;
	// empty elsewhere.
	AppNoticesDir string `json:"app_notices_dir,omitempty"`
}

// ClaudeLoginOutput names what steers and records the fake Claude login.
type ClaudeLoginOutput struct {
	// StateDir is the claudefake state directory.
	StateDir string `json:"state_dir"`
	// ClockFile holds how far the login clock runs ahead, as a Go duration.
	ClockFile string `json:"clock_file"`
	// CallsFile logs every fake `claude` and `security` call as JSONL.
	CallsFile string `json:"calls_file"`
	// BinDir is the directory on the fixture PATH that holds `claude`.
	BinDir string `json:"bin_dir"`
}

// LimitsTimedOutput names what a limits-timed flow reads and writes.
type LimitsTimedOutput struct {
	// ControlFile is the reading fakes' readfake.Control; rewrite it by temp
	// file plus rename to change the next reading.
	ControlFile string `json:"control_file"`
	// LaunchLog gets one readfake.Launch JSON line per reading.
	LaunchLog string `json:"launch_log"`
	// PromptLog gets a {"cwd","text"} JSON line per prompt a session receives at
	// idle; RefuseFile makes a rate-limited session refuse again while it
	// exists. Both are set only by the spend-limit refused shape.
	PromptLog  string `json:"prompt_log,omitempty"`
	RefuseFile string `json:"refuse_file,omitempty"`
}

// HostFilesOutput is what the host-files scenario prints for its flows.
type HostFilesOutput struct {
	// Repo is demo's main checkout; SecondWorktree holds the file only the
	// second worktree has (SecondOnly, relative to it).
	Repo           string `json:"repo"`
	SecondWorktree string `json:"second_worktree"`
	SecondOnly     string `json:"second_only"`
	// TempDir holds shot-1.png, owned by the running user.
	TempDir string `json:"temp_dir"`
	// OtherOrigin is the second local origin the mock page loads a script from
	// and tries to fetch.
	OtherOrigin string `json:"other_origin"`
	// Ticket is the address of the ticket whose body holds the two paths.
	Ticket string `json:"ticket"`
}

// ModelFakesOutput names what a model-switch flow reads and writes. The fakes
// keep per-session files named <session id>.launches (every launch's argv) and
// <session id>.release (a held launch waits until it exists) in ClaudeDir and
// CodexDir.
type ModelFakesOutput struct {
	// FakeConfig is the JSON file the fakes read the model lists and per-model
	// behaviours (agentfake.ProbeModel.Behaviour) from; rewrite it to change them.
	FakeConfig string `json:"fake_config"`
	// QueryLog gets one JSON line per model query.
	QueryLog  string `json:"query_log"`
	ClaudeDir string `json:"claude_dir"`
	CodexDir  string `json:"codex_dir"`
}

// BuildPages names the pages of a started fixture. The web routes use the hash.
func BuildPages(webURL string, designDrafts, chatDrafts []string, sessions []wire.SessionInfo) map[string]string {
	pages := map[string]string{"home": webURL}
	add := func(prefix, route string, ids []string) {
		for i, id := range ids {
			pages[prefix+strconv.Itoa(i+1)] = webURL + "#/" + route + "/" + id
		}
	}
	add("draft_", "drafts", designDrafts)
	add("chat_draft_", "chat-drafts", chatDrafts)
	var sessionIDs []string
	for _, si := range sessions {
		sessionIDs = append(sessionIDs, si.ID)
	}
	add("session_", "agents", sessionIDs)

	// The named entries come after the numbered ones, so a name never takes a number.
	// A repeated name is suffixed in the order of sessions.
	addNamed := func(name, url string) {
		key := pageName(name)
		for i := 2; pages[key] != ""; i++ {
			key = pageName(name) + "_" + strconv.Itoa(i)
		}
		pages[key] = url
	}
	designs := map[string]bool{}
	for _, si := range sessions {
		if si.Flow == "design" && !designs[si.FlowKey] {
			designs[si.FlowKey] = true
			addNamed("design_"+si.FlowKey, webURL+"#/d/"+si.FlowKey)
		}
		if si.Name != "" && !si.AutoName {
			addNamed("session_"+si.Name, webURL+"#/agents/"+si.ID)
		}
	}
	return pages
}

var notInPageName = regexp.MustCompile(`[^a-z0-9]`)

// pageName makes name usable in a GXF_PAGE_<NAME> variable.
func pageName(name string) string {
	return notInPageName.ReplaceAllString(strings.ToLower(name), "_")
}

func writeExport(b *strings.Builder, k, v string) {
	fmt.Fprintf(b, "export %s='%s'\n", k, strings.ReplaceAll(v, "'", `'\''`))
}

// Secret is a login secret of the fixture. An Agent's transcript keeps what is
// printed, so it is printed only on request.
type Secret struct {
	JSONKey, ExportName string
	// Value is empty when the fixture does not have this secret.
	Value string
	// exportPrefix goes before Value in the export line.
	exportPrefix string
}

// Secrets is the one list of the secret fields: a new one is added here.
func (o Output) Secrets() []Secret {
	return []Secret{
		{JSONKey: "cookie", ExportName: "GXF_WEB_COOKIE", Value: o.Cookie, exportPrefix: o.CookieName + "="},
		{JSONKey: "password", ExportName: "GXF_WEB_PASSWORD", Value: o.Password},
		{JSONKey: "totp_secret", ExportName: "GXF_WEB_TOTP_SECRET", Value: o.TOTPSecret},
	}
}

// PublicJSON is the output as indented JSON without the secret keys, its keys
// sorted.
func (o Output) PublicJSON() ([]byte, error) {
	// Not json.Marshal: it escapes HTML characters, and so would the values kept here.
	encode := func(w *bytes.Buffer, v any, indent string) error {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", indent)
		return enc.Encode(v)
	}
	var all, public bytes.Buffer
	if err := encode(&all, o, ""); err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(all.Bytes(), &fields); err != nil {
		return nil, err
	}
	for _, s := range o.Secrets() {
		delete(fields, s.JSONKey)
	}
	if err := encode(&public, fields, "  "); err != nil {
		return nil, err
	}
	return public.Bytes(), nil
}

// SecretShellEnv is the export lines of the login secrets the fixture has. It is
// apart from ShellEnv because an Agent's transcript keeps what is printed.
func (o Output) SecretShellEnv() string {
	var b strings.Builder
	for _, s := range o.Secrets() {
		if s.Value != "" {
			writeExport(&b, s.ExportName, s.exportPrefix+s.Value)
		}
	}
	return b.String()
}

// ShellEnv is the output as `export` lines a shell can source: the CLI env, then
// GXF_* variables for the rest, without the login secrets. Values are
// single-quoted.
func (o Output) ShellEnv() string {
	var b strings.Builder
	export := func(k, v string) { writeExport(&b, k, v) }
	for _, kv := range o.Env {
		k, v, _ := strings.Cut(kv, "=")
		export(k, v)
	}
	export("GXF_WEB_URL", o.WebURL)
	for _, name := range slices.Sorted(maps.Keys(o.Pages)) {
		// A page named by a route is a mock state's own address, which no shell can name.
		if !strings.HasPrefix(name, "#") {
			export("GXF_PAGE_"+strings.ToUpper(name), o.Pages[name])
		}
	}
	export("GXF_GX", o.Gx)
	export("GXF_DISK_DIR", o.DiskDir)
	export("GXF_HEALTH_DIR", o.HealthDir)
	export("GXF_HOLD_FILE", o.HoldFile)
	export("GXF_STATE_DIR", o.StateDir)
	export("GXF_SOCKET", o.Socket)
	if o.GateDir != "" {
		export("GXF_GATE_DIR", o.GateDir)
	}
	if o.ConfigFile != "" {
		export("GXF_CONFIG_FILE", o.ConfigFile)
	}
	if o.RestartDir != "" {
		export("GXF_RESTART_DIR", o.RestartDir)
	}
	if o.DevBuildDir != "" {
		export("GXF_DEV_BUILD_DIR", o.DevBuildDir)
	}
	if o.MigrateDir != "" {
		export("GXF_MIGRATE_DIR", o.MigrateDir)
	}
	if o.JudgeHook != "" {
		export("GXF_JUDGE_HOOK", o.JudgeHook)
	}
	if o.LogFile != "" {
		export("GXF_LOG_FILE", o.LogFile)
	}
	if o.AgentTranscript != "" {
		export("GXF_AGENT_TRANSCRIPT", o.AgentTranscript)
	}
	if o.MockURL != "" {
		export("GXF_MOCK_URL", o.MockURL)
	}
	if o.BrowserSession != "" {
		export("GXF_BROWSER_SESSION", o.BrowserSession)
	}
	if o.Worktree != "" {
		export("GXF_WORKTREE", o.Worktree)
	}
	if o.PID != 0 {
		export("GXF_PID", strconv.Itoa(o.PID))
	}
	if o.Repo != "" {
		export("GXF_REPO", o.Repo)
	}
	if o.FeatureWorktree != "" {
		export("GXF_FEATURE_WORKTREE", o.FeatureWorktree)
	}
	if o.AppNoticesDir != "" {
		export("GXF_APP_NOTICES_DIR", o.AppNoticesDir)
	}
	return b.String()
}
