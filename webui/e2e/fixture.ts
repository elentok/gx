import { execFile, spawn } from "node:child_process"
import { createHmac } from "node:crypto"
import { constants } from "node:fs"
import {
  appendFile,
  mkdir,
  open,
  readdir,
  readFile,
  rename,
  rm,
  stat,
  writeFile,
} from "node:fs/promises"
import { tmpdir } from "node:os"
import { basename, dirname, join } from "node:path"
import { promisify } from "node:util"
import { expect, test as base, type Locator, type Page } from "@playwright/test"
import { MAIN_HEADING_ATTR } from "../src/shell/focusMainHeading"
import { baseCliEnv, cliEnvWith } from "./cliEnv"

const run = promisify(execFile)

// Every document load of the page adds one to this sessionStorage count, which survives a reload
// where a window property would not. A test ends with a failure when it counted more reloads than
// `reloads` allowed (none by default).
export const LOADS = "__gxE2eLoads"
const countedPages = new WeakSet<Page>()

const TOTP_PERIOD_S = 30
const B32 = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"

/** The RFC 6238 six-digit code for `secret` (unpadded base32) at `step`. */
function totpCode(secret: string, step: number): string {
  let bits = ""
  for (const ch of secret.toUpperCase()) bits += B32.indexOf(ch).toString(2).padStart(5, "0")
  const key = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)))
  const msg = Buffer.alloc(8)
  msg.writeBigUInt64BE(BigInt(step))
  const sum = createHmac("sha1", key).update(msg).digest()
  const offset = sum[sum.length - 1] & 0x0f
  return String(sum.readUInt32BE(offset) & 0x7fffffff)
    .slice(-6)
    .padStart(6, "0")
}

interface FixtureOutput {
  web_url: string
  cookie_name: string
  /** Empty in the `web-setup` and `web-login` scenarios, where the page starts signed out. */
  cookie: string
  /** The web password; absent while the setup is pending (`web-setup`). */
  password?: string
  /** Absent when the server runs with `server.web.totp=false`. */
  totp_secret?: string
  /** The last TOTP step the fixture used. */
  totp_step?: number
  env: string[]
  gx: string
  /** The git repo of the fixture's project. */
  repo?: string
  hold_file: string
  disk_dir: string
  health_dir: string
  /** The held fake agent's transcript path; only the `spend` scenario prints it. */
  agent_transcript?: string
  /** The live check-lock waiting state; only the `check-lock` scenario prints it. */
  check_waiting_file?: string
  /** The `mixed` scenario's fake push service: its base URL, the file that picks its answer and the file it logs requests to. */
  push_service_url?: string
  /** The file a chat-capture scenario's fake Slack and Telegram log their posts to, one JSON line each. */
  chat_capture?: string
  push_control?: string
  push_capture?: string
  ratelimit_release_file?: string
  /** The `limit-burn` live shape's four Claude transcript paths, keyed queue, one_off, design and other; the `context-window` scenario's keyed sessions (green, yellow, orange, red, compact). */
  transcripts?: Record<string, string>
  /** The sessions that set a key (the `judge` scenario's `source` shape): the session id and working directory of each, by key. */
  filers?: Record<string, { session: string; cwd: string }>
  /** The `bg-progress` scenario's task output files a flow grows, by name (`growing-output`). */
  task_files?: Record<string, string>
  /** The `subagents` scenario's parent session id and Agent tool_use ids by name. */
  subagents?: {
    session_id: string
    calls: Record<string, string>
    parent_path: string
  }
  /** The held Codex worker's sessions dir; only the `limit-burn` scenario prints it. */
  codex_sessions_dir?: string
  /** Only the restart scenarios have the fake restart binary's control dir. */
  restart_dir?: string
  /** Only the migrate scenarios have the migration control files and the bare-server script. */
  migrate_dir?: string
  /** Only the `judge` scenario's `run` shape has the file of hooked judges. */
  judge_hook?: string
  /** Only the `dev-build` scenario has the fake `make` and `go` and their control files. */
  dev_build_dir?: string
  /** The `dev-mode` scenario's fake pnpm control file. */
  dev_control_file?: string
  /** Only the `host-files` scenario prints its paths. */
  host_files?: HostFiles
  /** Only the `worktree-diff` scenario prints its targets. */
  worktree_diff?: WorktreeDiff
  /** Only the `model-switch` scenario prints its fake files. */
  model_fakes?: ModelFakes
  /** The server's `GX_FORK_HOOK_DIR`; only the scenarios with `ForkHooks` print it. */
  fork_hook_dir?: string
  /** Only the `limits-timed` and `spend-limit` scenarios print their fake files. */
  env_vars?: EnvVars
  limits_timed?: LimitsTimedFiles
  /** Only the scenarios with a fake Claude login print its files. */
  claude_login?: { state_dir: string; clock_file: string; calls_file: string; bin_dir: string }
}

/** The reading fake files of `limits-timed` and `spend-limit` (`testutil/gxfixture/output/output.go`). */
export interface LimitsTimedFiles {
  control_file: string
  launch_log: string
  /** Only the `spend-limit` refused shape. */
  prompt_log?: string
  refuse_file?: string
}

/** The `host-files` scenario's paths (`testutil/gxfixture/spec/hostfiles.go`). */
export interface HostFiles {
  repo: string
  second_worktree: string
  second_only: string
  temp_dir: string
  other_origin: string
  ticket: string
}

/** One place a Worktree diff opens from (`testutil/gxfixture/output/worktreediff.go`). `id` is empty when no chat runs there. */
export interface WorktreeTarget {
  id?: string
  path: string
  address?: string
}

/** The `worktree-diff` scenario's targets. */
export interface WorktreeDiff {
  chat: WorktreeTarget
  ticket: WorktreeTarget
  ticket_comment: string
  ticket_chat: WorktreeTarget
  /** The Comment target "design:<slug>" of a Design with no worktree, and its one Comment. */
  gone: string
  gone_comment: string
  /** A Queue agent chat whose ticket is gone, and its one Comment. */
  gone_queue_chat: WorktreeTarget
  gone_queue_comment: string
  design: WorktreeTarget
  fix_agent: WorktreeTarget
  clone: WorktreeTarget
  unclaimed: string
  capped: WorktreeTarget
  oversize: WorktreeTarget
  clean: WorktreeTarget
  paused_run: WorktreeTarget
  paused_stacked: WorktreeTarget
  paused_blocker_branch: string
  paused_feature: WorktreeTarget
  feature_branch: string
}

export interface Fixture {
  /** The git repo of the fixture's project, for verbs that need one as their directory. */
  repo: string
  /** Runs a gx CLI verb against this fixture's server and no other. */
  cli(...args: string[]): Promise<string>
  /** Like `cli`, with extra environment variables. */
  cliEnv(extra: Record<string, string>, ...args: string[]): Promise<string>
  /** Like `cli`, with `input` written to the command's stdin. */
  cliInput(input: string, ...args: string[]): Promise<string>
  /** Like `cliEnv`, with `input` written to the command's stdin. */
  cliEnvInput(extra: Record<string, string>, input: string, ...args: string[]): Promise<string>
  /** Like `cliEnvInput`, run in `cwd`: the `source` shape's filers are told apart by session and directory. */
  cliInputIn(
    cwd: string,
    extra: Record<string, string>,
    input: string,
    ...args: string[]
  ): Promise<string>
  /** Answers the open question of a seeded ticket and asks a new one; open pages update at once. */
  replaceQuestion(address: string): Promise<void>
  /** `judge` shape `board`: writes `n` more closed results (older than the board's); open pages update at once. */
  addResults(n: number): Promise<void>
  /** `judge` shape `board`: writes the Ready epic into another project, such as `dotfiles`. */
  addReadyEpic(project: string): Promise<void>
  /** Lets the workers frozen by `start(scenario, { hold: true })` finish. */
  release(): Promise<void>
  /** Ends the fake background task's process (`live-task-gate*`), like a task that finishes. */
  releaseTask(): Promise<void>
  /** Waits until the exit-after-ask fake agent (`answer-queued`, `answer-finished`) has exited. */
  waitAgentGone(): Promise<void>
  /** Sets the free space the server reads from the fake disk, a size string such as `15G`. */
  setDiskFree(size: string): Promise<void>
  /** Sets what the next cleanup does: a size string frees to it, `fail` fails, empty does nothing. Set it before free. */
  setDiskClean(behaviour: string): Promise<void>
  /** Makes the `unknown-skill` scenario's fake agent know every skill from now on. */
  learnSkill(): Promise<void>
  /** Puts every later new chat of the `agents` scenarios on claude's trust dialog. */
  requireTrust(): Promise<void>
  /** Sets the fake CPU and memory the server reads, space-separated pairs such as `cpu=75 mem=85`. */
  setHealth(values: string): Promise<void>
  /** Replaces the fake process table the popover's cause lists read: `proc`, `hidden` and `busy` lines. */
  setProcesses(lines: string): Promise<void>
  /**
   * Writes a control file of the fake restart binary (restart scenarios only): `check.json`, `slow`
   * (seconds), `start` (`up` brings the server back), `old` (present: no restart-check command) or
   * `hold` (present: a check that starts now reads `check.json`, then waits until its `held/<n>`
   * marker is removed). `clearRestartControl` removes one.
   */
  setRestartControl(name: string, value: string): Promise<void>
  clearRestartControl(name: string): Promise<void>
  /** The `n` of each `held/<n>` marker, in number order; release one with `clearRestartControl("held/<n>")`. */
  heldChecks(): Promise<number[]>
  /** Writes a control file of the `dev-build` scenario's fake `make` or `go`. */
  setBuildControl(name: string, value: string): Promise<void>
  clearBuildControl(name: string): Promise<void>
  /** Appends `text`, as is, to `make.out`, which a running fake `make` prints. */
  appendBuildOutput(text: string): Promise<void>
  /** Hides the fake `make` (true) or puts it back (false). Set it only when it changes. */
  setMakeMissing(missing: boolean): Promise<void>
  /** Stops the fixture server mid-flow. Teardown skips a server that is already stopped. */
  stopServer(): Promise<void>
  /**
   * Controls the server of a migrate or `dev-build` scenario: `pid`, `kill` (SIGKILL, waits for exit)
   * or `start`. A migrate scenario starts a bare `gx server` process, as launchd starts one.
   * `dev-build` runs `gx server start`, and also takes `stop` and `restart`. Returns the script's output.
   */
  serverCtl(verb: "pid" | "kill" | "start" | "stop" | "restart"): Promise<string>
  /** Ends the hold of the `migrate-held` scenario: the migration runs once the hold file is gone. */
  releaseMigration(): Promise<void>
  /**
   * Starts a gx CLI verb without waiting for it. `stderr()` is what it printed so far; `done` resolves
   * with its exit code and stdout once it ends, so a test can see a write that waits.
   */
  cliStart(...args: string[]): {
    stderr(): string
    done: Promise<{ code: number | null; stdout: string }>
  }
  /** Writes the migrate scenarios' inject.json (extra test steps), read when the server starts. */
  setInject(steps: Array<{ name: string; fail?: string; notes?: string[] }>): Promise<void>
  /** The parsed `$HOME/.config/gx/config.json`, read fresh on every call. */
  globalConfig(): Promise<ReturnType<typeof JSON.parse>>
  /** The parsed `project.json` of `project` in the fixture's ticket store, read fresh on every call. Tests index into it freely, so it stays JSON.parse's untyped result. */
  projectConfig(project: string): Promise<ReturnType<typeof JSON.parse>>
  /** Writes `content` to `path` under the fixture's ticket store (`<project>/<epic>/issues/x.md`), creating dirs. */
  writeStoreFile(path: string, content: string): Promise<void>
  /** Reads a file under the fixture's ticket store. */
  readStoreFile(path: string): Promise<string>
  /** The uploaded image files in `<DataDir>/sessions/<id>/images`, without the sent markers. */
  sessionImages(id: string): Promise<string[]>
  /** The entries of `<DataDir>/sessions/<id>/files`, one per saved file. */
  sessionFiles(id: string): Promise<string[]>
  /** The state-dir folder of New Design draft `id`, whether or not it exists. */
  draftDir(id: string): string
  /** Merges `patch` into the top-level keys of `project`'s `project.json`. */
  patchProjectConfig(project: string, patch: Record<string, unknown>): Promise<void>
  /** The argv of every fake claude launch, oldest first. A relaunch of a session moves its entry to the end. */
  launches(): Promise<string[][]>
  /** The argv of every fake codex launch of one session, oldest first. */
  codexLaunches(session: string): Promise<string[][]>
  /** Arms (true) or disarms the test hook file `name`: a fork draft failure (`save-fail` or `start-fail`), the failing Initiative create of a promote (`promote-create-fail`), or the `source` shape's `reporter-follow-up` file, which the server reads once. */
  forkHook(
    name: "save-fail" | "start-fail" | "reporter-follow-up" | "promote-create-fail",
    armed: boolean,
    content?: string,
  ): Promise<void>
  /**
   * True when the fake claude's pid file for this conversation (the chat's `conversation_id`) says
   * `idle`. Call it only after the reply is in the chat: the fake sets busy before it appends the
   * reply, so an earlier call can see the `idle` left from before the turn.
   */
  turnEnded(conversation: string): Promise<boolean>
  /** Everything the fake claude of a conversation (the chat's `conversation_id`) read off its terminal, raw; empty before it read any. */
  input(conversation: string): Promise<string>
  /** Sends a control (`agentfake.Control`, JSON field names) to the fake claude of a conversation and waits until it handled it. */
  controlClaude(conversation: string, control: Record<string, unknown>): Promise<void>
  /**
   * A TOTP code for the fixture's secret, in a step later than the last one used for that secret,
   * since the server takes each step once. It waits (up to 30 seconds) only when the steps the
   * server accepts are used up. Every flow that needs a code uses it.
   */
  nextTotpCode(): Promise<string>
  /** The code for the current step, for a secret the server no longer holds, so it is refused without a wait. */
  staleTotpCode(): string
  /** Adopts the secret the setup page showed (spaces allowed), for a fixture that started with setup pending. */
  setTotpSecret(secret: string): void
  /** The web password the fixture's setup used; empty while the setup is pending. */
  readonly password: string
  /** The TOTP secret; empty when the server runs with `server.web.totp=false`. */
  readonly totpSecret: string
  /** The `spend` scenario's held agent transcript; append a usage line (create its directory first) to add spend. Empty elsewhere. */
  readonly agentTranscript: string
  /** Ends the `check-lock` scenario's wait by removing its waiting state. */
  releaseCheckLock(): Promise<void>
  /** The `mixed` scenario's fake push service URL; a subscription endpoint is `<url>/push/<n>`. Empty elsewhere. */
  readonly pushServiceURL: string
  /** Makes the fake push service answer every request with `status` until `pushOk()`. */
  failPush(status?: number): Promise<void>
  /** Makes the fake push service answer 201 again. */
  pushOk(): Promise<void>
  /** The requests the fake push service logged so far (headers and body length, never the body). */
  pushRequests(): Promise<
    Array<{
      path: string
      ttl: string
      urgency?: string
      topic?: string
      authorization: boolean
      body_length: number
    }>
  >
  /** Ends the rate-limit hold of the `rate-limited` scenario; the hold lasts until this runs. */
  releaseRateLimit(): Promise<void>
  /** The `limit-burn` live shape's transcript paths by cost group (queue, one_off, design, other) and the `context-window` scenario's by session key (green, yellow, orange, red, compact); append usage lines to them. Empty elsewhere. */
  readonly transcripts: Record<string, string>
  /** The `judge` scenario's `source` shape: each filer's session id (the `GX_AGENT_SESSION` value) and working directory, by key (`epic`, `retro`, `chat`, `merged`). Empty elsewhere. */
  readonly filers: Record<string, { session: string; cwd: string }>
  /** The `judge` scenario's `run` shape: the file of `<address> <mode>` lines that hooks judges. Empty elsewhere. */
  readonly judgeHook: string
  /** The text of every chat post so far (Slack and Telegram, or one `transport`), oldest first. Empty without a chat-capture scenario. */
  chatPosts(transport?: "slack" | "telegram"): Promise<string[]>
  /** Runs a `gxfixture claude` action on the fake Claude login; `turn` returns once the turn ends. */
  claude(action: string, value: string): Promise<void>
  /** Every run of the fake `claude` and `security`, oldest first. */
  claudeCalls(): Promise<Array<{ program: string; args: string[]; pid: number }>>
  /** The `bg-progress` scenario's task output files by name; append lines to the `growing-output` one, then `\n[exited with code 0]\n` to end its shell. Empty elsewhere. */
  readonly taskFiles: Record<string, string>
  /** The `subagents` scenario's parent session id and Agent call ids by name (`running`, `finished`, `missing`); the subagent files and meta.json are in `taskFiles`. Undefined elsewhere. */
  readonly subagents?: {
    sessionId: string
    calls: Record<string, string>
    parentPath: string
  }
  /** The `limit-burn` scenario's held worker's Codex sessions dir. Empty elsewhere. */
  readonly codexSessionsDir: string
  /** The `dev-build` scenario's checkouts, fakes and their control files. Empty elsewhere. */
  readonly devBuildDir: string
  /** The `dev-mode` scenario's fake pnpm control file; write `{"vite":"crash"}` to take Vite down. Empty elsewhere. */
  readonly devControlFile: string
  /** The `host-files` scenario's repo, worktree and temp paths. Undefined elsewhere. */
  readonly hostFiles?: HostFiles
  /** The `worktree-diff` scenario's targets. Undefined elsewhere. */
  readonly worktreeDiff?: WorktreeDiff
  /** The `model-switch` scenario's fake files (`testutil/gxfixture/spec/output.go`). Undefined elsewhere. */
  readonly modelFakes?: ModelFakes
  /** The reading fake files of `limits-timed` and `spend-limit`. Undefined elsewhere. */
  readonly limitsTimed?: LimitsTimedFiles
  /** The `env-vars` scenario's launch log and folders. Undefined elsewhere. */
  readonly envVars?: EnvVars
}

/** The `env-vars` scenario: the log every fake agent launch appends to, the fakes, and an empty GOCACHE folder. */
export interface EnvVars {
  launch_log: string
  claude_bin: string
  codex_bin: string
  path_without_agents: string
  gocache_dir: string
}

/** The `model-switch` scenario's fake files: the config the fakes read, and a launch log dir per harness. */
export interface ModelFakes {
  fake_config: string
  query_log: string
  claude_dir: string
  codex_dir: string
}

/** The value after `--name` in an argv, or undefined. */
export const flag = (args: string[], name: string) => {
  const at = args.indexOf(`--${name}`)
  return at < 0 ? undefined : args[at + 1]
}

// A rename keeps the server from reading a half-written control file.
async function writeControl(dir: string, name: string, value: string): Promise<void> {
  const tmp = join(dir, `${name}.e2e-tmp`)
  await writeFile(tmp, `${value}\n`)
  await rename(tmp, join(dir, name))
}

/** Runs `bin` with `input` on stdin and returns its stdout; a non-zero exit rejects. */
function runWithInput(
  bin: string,
  args: string[],
  env: NodeJS.ProcessEnv,
  input: string,
  cwd = tmpdir(),
): Promise<string> {
  return new Promise((resolve, reject) => {
    const proc = spawn(bin, args, { env, cwd, stdio: ["pipe", "pipe", "pipe"] })
    let stdout = ""
    let stderr = ""
    proc.stdout.on("data", (chunk: Buffer) => (stdout += chunk))
    proc.stderr.on("data", (chunk: Buffer) => (stderr += chunk))
    proc.once("error", reject)
    proc.once("close", (code) =>
      code === 0
        ? resolve(stdout)
        : reject(new Error(`gx ${args.join(" ")} exited with ${code}: ${stderr}`)),
    )
    proc.stdin.end(input)
  })
}

function restartDir(out: FixtureOutput): string {
  if (!out.restart_dir) throw new Error("this scenario has no fake restart binary")
  return out.restart_dir
}

function migrateDir(out: FixtureOutput): string {
  if (!out.migrate_dir) throw new Error("this scenario has no migration control files")
  return out.migrate_dir
}

function devBuildDir(out: FixtureOutput): string {
  if (!out.dev_build_dir) throw new Error("this scenario has no fake Dev build")
  return out.dev_build_dir
}

/** Starts a fresh fixture server for `scenario` and signs the page in. */
async function startFixture(
  scenario: string,
  page: Page,
  hold: boolean,
  autoAdvanceDelay?: string,
  config: Record<string, string> = {},
  stallThreshold?: string,
  fakecodex = true,
  shape?: string,
  commandListAge?: string,
  evidenceDir?: string,
): Promise<{ fixture: Fixture; stop: () => Promise<void> }> {
  const proc = spawn(
    process.env.GX_E2E_GXFIXTURE!,
    [
      "--gx",
      // The scenarios that read the real process table, or a process start time (the Claude sign-in
      // record), need the cgo build (see global-setup.ts).
      /-(storm|burst)$|^claude-login$/.test(scenario)
        ? process.env.GX_E2E_GX_CGO!
        : process.env.GX_E2E_GX!,
      "--fakeclaude",
      process.env.GX_E2E_FAKECLAUDE!,
      ...(fakecodex ? ["--fakecodex", process.env.GX_E2E_FAKECODEX!] : ["--hide-codex"]),
      ...(hold ? ["--hold"] : []),
      ...(autoAdvanceDelay ? ["--auto-advance-delay", autoAdvanceDelay] : []),
      ...(stallThreshold ? ["--stall-threshold", stallThreshold] : []),
      ...(commandListAge ? ["--command-list-age", commandListAge] : []),
      ...(shape ? ["--shape", shape] : []),
      ...(evidenceDir ? ["--evidence-dir", evidenceDir] : []),
      ...Object.entries(config).flatMap(([key, value]) => ["--config", `${key}=${value}`]),
      scenario,
    ],
    { stdio: ["ignore", "pipe", "pipe"] },
  )
  // The runner still sees every line; the tail also goes into the error of a fixture that never starts,
  // since the reason is on stderr and not tied to the failing test otherwise.
  const stderrTail: string[] = []
  let partial = ""
  const keep = (line: string) => {
    stderrTail.push(line)
    if (stderrTail.length > 40) stderrTail.shift()
  }
  proc.stderr!.on("data", (chunk: Buffer) => {
    process.stderr.write(chunk)
    const lines = (partial + chunk).split("\n")
    partial = lines.pop()!
    lines.forEach(keep)
  })
  proc.stderr!.on("end", () => {
    if (partial) keep(partial)
    partial = ""
  })
  const exited = new Promise<void>((resolve) => proc.once("exit", () => resolve()))
  let stopping: Promise<void> | undefined
  const stop = () => {
    stopping ??= (async () => {
      if (proc.exitCode === null && proc.signalCode === null) proc.kill("SIGTERM")
      await exited
    })()
    return stopping
  }
  const out = await new Promise<FixtureOutput>((resolve, reject) => {
    let buf = ""
    proc.stdout!.on("data", (chunk: Buffer) => {
      buf += chunk
      const line = buf.split("\n")[0]
      if (buf.includes("\n")) resolve(JSON.parse(line))
    })
    // "close" fires after stderr has ended, so the tail is complete.
    proc.once("close", (code) =>
      reject(
        new Error(
          `gxfixture exited with ${code} before it printed its output\n${stderrTail.join("\n")}`,
        ),
      ),
    )
  })
  const env = baseCliEnv(
    process.env,
    Object.fromEntries(
      out.env.map((kv) => [kv.slice(0, kv.indexOf("=")), kv.slice(kv.indexOf("=") + 1)]),
    ),
  )
  let totpSecret = out.totp_secret ?? ""
  // The server refuses a step at or below the last one it accepted for a secret, and a secret it
  // has not accepted yet starts at 0.
  const lastSteps = new Map<string, number>([[totpSecret, out.totp_step ?? 0]])
  const fixture: Fixture = {
    repo: out.repo!,
    password: out.password ?? "",
    totpSecret: out.totp_secret ?? "",
    agentTranscript: out.agent_transcript ?? "",
    releaseCheckLock: () => rm(out.check_waiting_file ?? "", { force: true }),
    pushServiceURL: out.push_service_url ?? "",
    failPush: (status = 500) => writeFile(out.push_control ?? "", String(status)),
    pushOk: () => rm(out.push_control ?? "", { force: true }),
    pushRequests: async () =>
      (await readFile(out.push_capture ?? "", "utf8"))
        .split("\n")
        .filter(Boolean)
        .map((line) => JSON.parse(line)),
    releaseRateLimit: () => writeFile(out.ratelimit_release_file ?? "", ""),
    transcripts: out.transcripts ?? {},
    filers: out.filers ?? {},
    judgeHook: out.judge_hook ?? "",
    chatPosts: async (transport) =>
      out.chat_capture
        ? (await readFile(out.chat_capture, "utf8").catch(() => ""))
            .split("\n")
            .filter(Boolean)
            .map((line) => JSON.parse(line) as { transport: string; text: string })
            .filter((post) => !transport || post.transport === transport)
            .map((post) => post.text)
        : [],
    async claude(action, value) {
      await run(process.env.GX_E2E_GXFIXTURE!, ["claude", String(proc.pid), action, value], {
        timeout: 90_000,
      })
    },
    claudeCalls: async () =>
      (await readFile(out.claude_login?.calls_file ?? "", "utf8").catch(() => ""))
        .split("\n")
        .filter(Boolean)
        .map((line) => JSON.parse(line) as { program: string; args: string[]; pid: number }),
    taskFiles: out.task_files ?? {},
    subagents: out.subagents && {
      sessionId: out.subagents.session_id,
      calls: out.subagents.calls,
      parentPath: out.subagents.parent_path,
    },
    codexSessionsDir: out.codex_sessions_dir ?? "",
    devBuildDir: out.dev_build_dir ?? "",
    devControlFile: out.dev_control_file ?? "",
    hostFiles: out.host_files,
    worktreeDiff: out.worktree_diff,
    modelFakes: out.model_fakes,
    envVars: out.env_vars,
    limitsTimed: out.limits_timed,
    async cli(...args) {
      // A CLI call that blocks would otherwise eat the whole test timeout with no hint of which call hung.
      try {
        const { stdout } = await run(out.gx, args, {
          env,
          cwd: tmpdir(),
          timeout: 30_000,
          killSignal: "SIGQUIT",
        })
        return stdout
      } catch (e) {
        const err = e as { killed?: boolean; stderr?: string }
        if (err.killed)
          throw new Error(`gx ${args.join(" ")} hung for 30s; stderr:\n${err.stderr ?? ""}`)
        throw e
      }
    },
    async cliEnv(extra, ...args) {
      const { stdout } = await run(out.gx, args, { env: cliEnvWith(env, extra), cwd: tmpdir() })
      return stdout
    },
    cliInput: (input, ...args) => runWithInput(out.gx, args, env, input),
    cliEnvInput: (extra, input, ...args) =>
      runWithInput(out.gx, args, cliEnvWith(env, extra), input),
    cliInputIn: (cwd, extra, input, ...args) =>
      runWithInput(out.gx, args, cliEnvWith(env, extra), input, cwd),
    async replaceQuestion(address) {
      // By pid, and from this process's directory: the command refuses another worktree's fixture.
      await run(process.env.GX_E2E_GXFIXTURE!, ["replace-question", String(proc.pid), address], {
        timeout: 30_000,
      })
    },
    async addResults(n) {
      await run(process.env.GX_E2E_GXFIXTURE!, ["add-results", String(proc.pid), String(n)], {
        timeout: 30_000,
      })
    },
    async addReadyEpic(project) {
      await run(process.env.GX_E2E_GXFIXTURE!, ["add-ready-epic", String(proc.pid), project], {
        timeout: 30_000,
      })
    },
    async release() {
      await rm(out.hold_file, { force: true })
    },
    // Mirrors tuiclaude.TaskReleasePath.
    async releaseTask() {
      await rm(`${out.hold_file}.task`, { force: true })
    },
    async waitAgentGone() {
      await expect
        .poll(
          () =>
            stat(`${out.hold_file}.exited`).then(
              () => true,
              () => false,
            ),
          { timeout: 90_000 },
        )
        .toBe(true)
    },
    setDiskFree: (size) => writeControl(out.disk_dir, "free", size),
    setDiskClean: (behaviour) => writeControl(out.disk_dir, "clean", behaviour),
    learnSkill: () => writeControl(out.disk_dir, "skill-known", ""),
    requireTrust: () => writeControl(out.disk_dir, "trust", ""),
    setHealth: (values) => writeControl(out.health_dir, "system", values),
    setProcesses: (lines) => writeControl(out.health_dir, "processes", lines),
    setRestartControl: (name, value) => writeControl(restartDir(out), name, value),
    clearRestartControl: (name) => rm(join(restartDir(out), name), { force: true }),
    async heldChecks() {
      const names = await readdir(join(restartDir(out), "held")).catch(
        (e: NodeJS.ErrnoException) => {
          if (e.code === "ENOENT") return [] as string[]
          throw e
        },
      )
      return names.map(Number).sort((a, b) => a - b)
    },
    setBuildControl: (name, value) => writeControl(devBuildDir(out), name, value),
    clearBuildControl: (name) => rm(join(devBuildDir(out), name), { force: true }),
    appendBuildOutput: (text) => appendFile(join(devBuildDir(out), "make.out"), text),
    setMakeMissing(missing) {
      const make = join(devBuildDir(out), "bin", "make")
      const gone = `${make}.gone`
      return missing ? rename(make, gone) : rename(gone, make)
    },
    stopServer: stop,
    async serverCtl(verb) {
      const dir = out.dev_build_dir ?? migrateDir(out)
      const { stdout } = await run(join(dir, "server"), [verb])
      return stdout.trim()
    },
    releaseMigration: () => rm(join(migrateDir(out), "hold"), { force: true }),
    cliStart(...args) {
      const proc = spawn(out.gx, args, { env, cwd: tmpdir(), stdio: ["ignore", "pipe", "pipe"] })
      let stdout = ""
      let stderr = ""
      proc.stdout.on("data", (chunk: Buffer) => (stdout += chunk))
      proc.stderr.on("data", (chunk: Buffer) => (stderr += chunk))
      const done = new Promise<{ code: number | null; stdout: string }>((resolve) =>
        proc.once("close", (code) => resolve({ code, stdout })),
      )
      return { stderr: () => stderr, done }
    },
    setInject: (steps) => writeControl(migrateDir(out), "inject.json", JSON.stringify(steps)),
    async globalConfig() {
      return JSON.parse(await readFile(join(env.HOME!, ".config", "gx", "config.json"), "utf8"))
    },
    async projectConfig(project) {
      return JSON.parse(
        await readFile(join(env.XDG_DATA_HOME!, "gx", "tickets", project, "project.json"), "utf8"),
      )
    },
    async writeStoreFile(path, content) {
      const file = join(env.XDG_DATA_HOME!, "gx", "tickets", path)
      await mkdir(dirname(file), { recursive: true })
      await writeFile(file, content)
    },
    readStoreFile: (path) => readFile(join(env.XDG_DATA_HOME!, "gx", "tickets", path), "utf8"),
    async sessionImages(id) {
      const names = await readdir(join(env.XDG_DATA_HOME!, "gx", "sessions", id, "images")).catch(
        () => [] as string[],
      )
      return names.filter((n) => !n.startsWith("."))
    },
    sessionFiles: (id) =>
      readdir(join(env.XDG_DATA_HOME!, "gx", "sessions", id, "files")).catch(() => [] as string[]),
    async patchProjectConfig(project, patch) {
      const path = join(env.XDG_DATA_HOME!, "gx", "tickets", project, "project.json")
      const next = { ...JSON.parse(await readFile(path, "utf8")), ...patch }
      await writeFile(path, JSON.stringify(next, null, 2))
    },
    draftDir: (id) => join(env.XDG_STATE_HOME!, "gx", "design-drafts", id),
    async launches() {
      const dir = join(env.HOME!, ".claude", "agentfake")
      const files = (await readdir(dir).catch(() => [] as string[])).filter((n) =>
        n.endsWith(".args"),
      )
      const stamped = await Promise.all(
        files.map(async (n) => ({ n, at: (await stat(join(dir, n))).mtimeMs })),
      )
      const ordered = stamped.sort((a, b) => a.at - b.at)
      return Promise.all(
        ordered.map(async ({ n }) => JSON.parse(await readFile(join(dir, n), "utf8")) as string[]),
      )
    },
    async codexLaunches(session) {
      const log = join(env.HOME!, ".codex", "agentfake", `${session}.launches`)
      const text = await readFile(log, "utf8").catch(() => "")
      return text
        .split("\n")
        .filter(Boolean)
        .map((line) => JSON.parse(line) as string[])
    },
    async forkHook(name, armed, content = "") {
      const file = join(out.fork_hook_dir!, name)
      if (armed) await writeFile(file, content)
      else await rm(file, { force: true })
    },
    async turnEnded(conversation) {
      const dir = join(env.HOME!, ".claude", "sessions")
      for (const name of await readdir(dir).catch(() => [] as string[])) {
        try {
          const pid = JSON.parse(await readFile(join(dir, name), "utf8"))
          if (pid.sessionId === conversation) return pid.status === "idle"
        } catch {
          // A file the fake is rewriting, or not a pid file: skip it.
        }
      }
      return false
    },
    async input(conversation) {
      return readFile(join(env.HOME!, ".claude", "agentfake", `${conversation}.in`), "utf8").catch(
        () => "",
      )
    },
    async controlClaude(conversation, control) {
      const dir = join(env.HOME!, ".claude", "agentfake")
      const ack = join(dir, `${conversation}.ack`)
      const handled = (await stat(ack).catch(() => ({ size: 0 }))).size
      // A blocking open of a FIFO nobody reads never returns; O_NONBLOCK fails with ENXIO instead, so the test can say which session is dead.
      const fifo = await open(
        join(dir, `${conversation}.ctl`),
        constants.O_WRONLY | constants.O_NONBLOCK,
      ).catch((e) => {
        throw new Error(`no agentfake is reading ${conversation}.ctl: ${(e as Error).message}`)
      })
      await fifo.write(`${JSON.stringify({ type: "agentfake_control", ...control })}\n`)
      await fifo.close()
      // The fake exits without an ack.
      if (control.action === "exit") return
      // A key sent before the fake handled the control would beat it.
      await expect
        .poll(async () => (await stat(ack).catch(() => ({ size: 0 }))).size)
        .toBeGreaterThan(handled)
    },
    async nextTotpCode() {
      if (!totpSecret) throw new Error("this fixture runs without TOTP")
      const deadline = Date.now() + (TOTP_PERIOD_S + 1) * 1000
      for (;;) {
        const current = Math.floor(Date.now() / 1000 / TOTP_PERIOD_S)
        const step = Math.max(current, (lastSteps.get(totpSecret) ?? 0) + 1)
        // The server accepts one step ahead of its clock.
        if (step <= current + 1) {
          lastSteps.set(totpSecret, step)
          return totpCode(totpSecret, step)
        }
        if (Date.now() > deadline) throw new Error("no new TOTP step began in time")
        await new Promise((resolve) => setTimeout(resolve, 250))
      }
    },
    staleTotpCode() {
      return totpCode(totpSecret, Math.floor(Date.now() / 1000 / TOTP_PERIOD_S))
    },
    setTotpSecret(secret) {
      totpSecret = secret.replace(/\s/g, "")
    },
  }
  // The cookie is `__Host-`: set with the URL (secure, no domain), never a domain.
  // The web-setup and web-login scenarios start signed out, with no cookie.
  if (out.cookie) {
    await page
      .context()
      .addCookies([{ name: out.cookie_name, value: out.cookie, url: out.web_url, secure: true }])
  }
  // One script per page: a flow that starts several fixtures would otherwise count each reload once per start.
  if (!countedPages.has(page)) {
    countedPages.add(page)
    await page.addInitScript((key) => {
      try {
        const n = sessionStorage.getItem(key)
        if (n !== null) sessionStorage.setItem(key, String(Number(n) + 1))
      } catch {
        // Storage off: the count stays unset and the test fails at the end.
      }
    }, LOADS)
  }
  await page.goto(out.web_url)
  await page.evaluate((key) => sessionStorage.setItem(key, "0"), LOADS)
  return { fixture, stop }
}

/**
 * `start(scenario)` boots a fixture server and opens the page on it. Every test
 * gets its own server, stopped when the test ends.
 */
export const test = base.extend<{
  start: (
    scenario: string,
    opts?: {
      hold?: boolean
      autoAdvanceDelay?: string
      stallThreshold?: string
      config?: Record<string, string>
      fakecodex?: boolean
      shape?: string
      /** How long the server serves a command list from its cache. */
      commandListAge?: string
      /** How many page reloads the flow expects (a restart reloads the tab once); more fail the test. */
      reloads?: number
    },
  ) => Promise<Fixture>
}>({
  start: async ({ page }, use, testInfo) => {
    const stops: Array<() => Promise<void>> = []
    // gxfixture copies its server log and store here when it stops; a failed test keeps them.
    const evidence: string[] = []
    let allowedReloads = 0
    await use(async (scenario, opts) => {
      allowedReloads = opts?.reloads ?? 0
      const evidenceDir = testInfo.outputPath(`fixture-${evidence.length + 1}`)
      evidence.push(evidenceDir)
      const { fixture, stop } = await startFixture(
        scenario,
        page,
        opts?.hold ?? false,
        opts?.autoAdvanceDelay,
        opts?.config,
        opts?.stallThreshold,
        opts?.fakecodex,
        opts?.shape,
        opts?.commandListAge,
        evidenceDir,
      )
      stops.push(stop)
      return fixture
    })
    // A start that failed leaves the page on about:blank, where sessionStorage throws and hides the real error.
    const started = stops.length > 0 && page.url() !== "about:blank"
    const loads = started
      ? await page.evaluate((key) => sessionStorage.getItem(key), LOADS)
      : undefined
    await Promise.all(stops.map((stop) => stop()))
    // testInfo.status does not show a failure of the checks below yet, so they set this themselves.
    let failed = testInfo.status !== testInfo.expectedStatus
    try {
      // A flow that already failed may have left the page mid-navigation: its count would be a second, misleading error.
      if (!started || failed) return
      expect(loads, "no reload count: the page left its origin").not.toBeNull()
      expect(
        Number(loads),
        `the page was reloaded more than the ${allowedReloads} allowed during the flow`,
      ).toBeLessThanOrEqual(allowedReloads)
    } catch (err) {
      failed = true
      throw err
    } finally {
      if (failed) {
        for (const dir of evidence) {
          const path = join(dir, "server.out")
          if (await stat(path).catch(() => null)) {
            await testInfo.attach(`${basename(dir)}-server.out`, { path })
          }
        }
      } else {
        await Promise.all(evidence.map((dir) => rm(dir, { recursive: true, force: true })))
      }
    }
  },
})

/** Changes this browser's vi-mode setting as another tab would; the open page follows at once. */
export const flipViMode = (page: Page, on: boolean) =>
  page.evaluate(
    (value) => {
      localStorage.setItem("gx.vi-mode", value)
      window.dispatchEvent(new StorageEvent("storage", { key: "gx.vi-mode" }))
    },
    on ? "on" : "off",
  )

/** A touch device: `test.use(touch)` in a describe block makes `(pointer: coarse)` match. */
export const touch = { hasTouch: true, isMobile: true } as const

/** Drags one finger from `from` to `to` through CDP touch events, which work in a context without `hasTouch`. */
export async function swipe(page: Page, from: [number, number], to: [number, number]) {
  const cdp = await page.context().newCDPSession(page)
  await cdp.send("Emulation.setTouchEmulationEnabled", { enabled: true })
  const at = (x: number, y: number) => [{ x, y }]
  await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: at(...from) })
  for (let i = 1; i <= 5; i++) {
    const x = from[0] + ((to[0] - from[0]) * i) / 5
    const y = from[1] + ((to[1] - from[1]) * i) / 5
    await cdp.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: at(x, y) })
  }
  await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] })
  await cdp.detach()
}

/**
 * The rendered text (`innerText`: line breaks kept, hidden text left out) of the one element `loc` matches.
 * It retries until exactly one element matches, so an element that detaches mid-read is waited for again.
 * It throws at the timeout when `loc` matches none or several, and never returns "" for a missing element.
 */
export async function renderedText(loc: Locator, timeout = 5_000): Promise<string> {
  let text = ""
  await expect(async () => {
    const texts = await loc.allInnerTexts()
    expect(texts).toHaveLength(1)
    text = texts[0] as string
  }).toPass({ timeout })
  return text
}

/** Matches a role's accessible name exactly. */
export const nav = (name: string) => ({ name, exact: true })

/**
 * Waits until the page at `url` has rendered its main heading. The address changes first, and that
 * render closes an open Chord box. The marker keeps out an `<h1>` in a ticket description.
 */
export async function landed(page: Page, url: RegExp, title: string) {
  await expect(page).toHaveURL(url)
  const main = page.locator(`[${MAIN_HEADING_ATTR}]`)
  await expect(page.getByRole("heading", { level: 1, name: title }).and(main)).toBeVisible()
}

/** The footer's Epics menu button; its name gains " · n need you" while cards need you. */
export const epicsButton = (page: Page) => page.getByRole("button", { name: /^Epics/ })

/** Opens the Epics page from the footer's Epics menu. */
export async function openEpics(page: Page) {
  await epicsButton(page).click()
  await page.getByRole("menuitem", { name: /^Epics/ }).click()
}

/** The button that opens the app menu, and the menu it opens. */
export const menuButton = (page: Page) => page.getByRole("button", nav("Menu"))
export const menu = (page: Page) => page.getByRole("menu", nav("Menu"))

/** Opens the app menu, sliding the sidebar open first when the viewport hides it. */
export async function openMenu(page: Page) {
  const show = page.getByRole("button", nav("Show sidebar"))
  // A narrow page first renders the sidebar open, then closes it, so retry until the menu is open.
  await expect(async () => {
    await menuButton(page).or(show).first().waitFor({ timeout: 2_000 })
    if (await show.isVisible()) await show.click({ timeout: 2_000 })
    if (!(await menu(page).isVisible())) await menuButton(page).click({ timeout: 2_000 })
    await expect(menu(page)).toBeVisible({ timeout: 1_000 })
  }).toPass()
}

/** The `gx agents list` rows that mention `slug` (tab-separated, the session id first). */
export const sessionRows = async (fixture: Fixture, slug: string) =>
  (await fixture.cli("agents", "list")).split("\n").filter((l) => l.includes(slug))

/** A section of the Epics page, expanded if it starts collapsed. */
export async function section(page: Page, title: string) {
  const region = page.getByRole("region", { name: new RegExp(`^${title}`) })
  const header = region.getByRole("button", { name: new RegExp(`^${title}`) })
  if ((await header.getAttribute("aria-expanded")) === "false") await header.click()
  return region
}

/** The Epics page card whose title link is `epic`. */
export const card = (page: Page, epic: string) =>
  page.locator("[data-kind]").filter({ has: page.getByRole("link", { name: epic, exact: true }) })

/** Holds every request to `url` until the returned release runs, so a test can see a button while its write is pending. */
export async function holdRoute(page: Page, url: string): Promise<() => void> {
  let release!: () => void
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route(url, async (route) => {
    await gate
    await route.continue()
  })
  return release
}

/** Refuses every `/v1/events` request until the returned release runs, so the page cannot hear the server. */
export async function blockEvents(page: Page): Promise<() => Promise<void>> {
  const pattern = "**/v1/events*"
  await page.route(pattern, (route) => route.abort())
  return () => page.unroute(pattern)
}

/** The toasts on screen. */
export const toasts = (page: Page) =>
  page.getByRole("region", { name: /^Notifications/ }).getByRole("status")

/** Closes every toast on screen, as a user would before clicking a control the toast covers. */
export async function dismissToasts(page: Page) {
  // A toast with action buttons has a Dismiss button in place of the close trigger.
  const close = toasts(page)
    .locator("[data-part='close-trigger']")
    .or(toasts(page).getByRole("button", { name: "Dismiss", exact: true }))
  // A toast can arrive, or leave on its own, while this runs, so the whole block retries.
  await expect(async () => {
    for (const closer of await close.all()) await closer.click({ timeout: 1_000 })
    await expect(toasts(page)).toHaveCount(0, { timeout: 1_000 })
  }).toPass({ timeout: 15_000 })
}

/**
 * Clicks `target` where a toast can cover it. A toast can arrive between the dismiss and the click,
 * so both retry together. The click timeout is short, and a click that timed out did not happen, so
 * a switch is never toggled twice. A click that opens a dialog can still time out on a loaded
 * machine after it took effect, and the dialog's backdrop then covers `target`. Pass that `dialog`
 * so a retry stops once it is open.
 */
export async function clickPastToasts(page: Page, target: Locator, dialog?: Locator) {
  await expect(async () => {
    if (dialog && (await dialog.isVisible())) return
    await dismissToasts(page)
    await target.click({ timeout: 1_000 })
  }).toPass({ timeout: 20_000 })
}

export { expect }
