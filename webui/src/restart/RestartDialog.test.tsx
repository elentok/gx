import { act, fireEvent, waitFor } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import {
  EventDevBuildChanged,
  EventDevChanged,
  type DevBuildStatus,
  type RestartCheckReport,
  type RestartResult,
} from "../generated/server"
import { ChakraProvider } from "@chakra-ui/react"
import { useState, type ReactElement } from "react"
import { ConnectionContext, RESYNC_EVENT, type Connection } from "../connection"
import { renderThemed } from "../ui/render"
import { system } from "../ui/theme"
import type { FetchDevBuild, PostDevBuildCancel, PostDevBuildStart } from "./api"
import { NewVersionStrip, useBuildChanged } from "./NewVersionStrip"
import { RestartDialog, RESTART_TIMEOUT_MS } from "./RestartDialog"

const report = (over: Partial<RestartCheckReport> = {}): RestartCheckReport => ({
  status: "ok",
  binary: "/bin/gx",
  running_version: "v1",
  new_version: "v2",
  config: { ok: true },
  projects: [],
  agents: 0,
  instance: "i1",
  restart_log: "/state/restart.log",
  ...over,
})

const build = (over: Partial<DevBuildStatus> = {}): DevBuildStatus => ({
  state: "idle",
  checkout: "/dev/checkout",
  ...over,
})

const noBuild = () => Promise.resolve(build({ checkout: undefined }))
const buildStarted = () => Promise.resolve({ refused: false })

// Set by Live on each render, so a test can change the live instance from outside React.
let setInstance: (i: string) => void = () => {}
function Live({ reload }: { reload: () => void }) {
  const [i, set] = useState("i1")
  setInstance = set
  return (
    <RestartDialog
      fetchBuild={noBuild}
      startBuild={buildStarted}
      check={() => Promise.resolve(report())}
      restart={() => Promise.resolve(started)}
      reload={reload}
      liveInstance={i}
      onClose={vi.fn()}
    />
  )
}

const started: RestartResult = {
  started: true,
  refused: false,
  restarting: true,
  restart_log: "/state/restart.log",
}

afterEach(() => vi.useRealTimers())

// rerender keeps the root, so the theme provider has to be repeated.
const themed = (ui: ReactElement) => <ChakraProvider value={system}>{ui}</ChakraProvider>

function open(
  r: RestartCheckReport | Promise<RestartCheckReport>,
  extra: Partial<Parameters<typeof RestartDialog>[0]> = {},
) {
  const check = vi.fn(() => Promise.resolve(r))
  const restart = vi.fn(() => Promise.resolve(started))
  const ui = renderThemed(
    <RestartDialog
      check={check}
      restart={restart}
      fetchBuild={noBuild}
      startBuild={buildStarted}
      reload={vi.fn()}
      onClose={vi.fn()}
      {...extra}
    />,
  )
  return { ...ui, check, restart }
}

/** A connection a test drives: its snapshot's Dev checkout, events and stream count. */
function fakeConnection(checkout?: string) {
  let state = {
    streams: 1,
    snapshot: { dev: { state: "off", has_checkout: !!checkout, checkout } },
  }
  const subscribers = new Set<() => void>()
  const listeners = new Set<Parameters<Connection["onEvent"]>[0]>()
  const conn = {
    getState: () => state,
    subscribe: (l: () => void) => {
      subscribers.add(l)
      return () => subscribers.delete(l)
    },
    onEvent: (l: Parameters<Connection["onEvent"]>[0]) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
  } as unknown as Connection
  return {
    conn,
    emit: (type: string) =>
      act(async () => {
        for (const l of listeners) l(undefined, type, {})
      }),
    reopenStream: () =>
      act(async () => {
        state = { ...state, streams: state.streams + 1 }
        for (const l of subscribers) l()
      }),
  }
}

function openCard(
  props: Partial<Parameters<typeof RestartDialog>[0]> = {},
  connection = fakeConnection(),
) {
  const ui = renderThemed(
    <ConnectionContext.Provider value={connection.conn}>
      <RestartDialog
        check={() => Promise.resolve(report())}
        restart={() => Promise.resolve(started)}
        fetchBuild={() => Promise.resolve(build())}
        startBuild={buildStarted}
        reload={vi.fn()}
        onClose={vi.fn()}
        {...props}
      />
    </ConnectionContext.Provider>,
  )
  const buildButton = () => ui.getByRole("button", { name: "Build" }) as HTMLButtonElement
  return { ...ui, ...connection, buildButton }
}

const pending = <T,>() => new Promise<T>(() => {})

function deferred<T>() {
  let resolve!: (v: T) => void
  let reject!: (e: Error) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}

describe("RestartDialog second check", () => {
  const before = report({
    new_version: "v1",
    agents: 2,
    projects: [{ name: "p", ok: false, error: "dry run boom", files: [], pending: 0 }],
  })
  const after = report({ new_version: "v3" })

  const done = (ago: number, over: Partial<DevBuildStatus> = {}) =>
    build({ state: "done", build_id: "b1", duration_ms: 72_000, ended_ago_ms: ago, ...over })

  /** Opens the dialog on a fake monotonic clock, with checks the test answers by hand. */
  async function openChecking(
    first: Promise<DevBuildStatus> = Promise.resolve(build()),
    props: Partial<Parameters<typeof RestartDialog>[0]> = {},
  ) {
    vi.useFakeTimers({ toFake: ["performance"] })
    const checks: ReturnType<typeof deferred<RestartCheckReport>>[] = []
    const check = vi.fn(() => {
      const d = deferred<RestartCheckReport>()
      checks.push(d)
      return d.promise
    })
    let status = first
    const ui = openCard({ check, fetchBuild: () => status, ...props })
    await act(async () => {})
    const advance = (ms: number) => vi.advanceTimersByTime(ms)
    const answer = (next: DevBuildStatus) => {
      status = Promise.resolve(next)
      return ui.emit(EventDevBuildChanged)
    }
    /** A good build that ended just now, well after the first check started. */
    const finish = (over: Partial<DevBuildStatus> = {}) => {
      advance(5_000)
      return answer(done(1_000, over))
    }
    const resolve = (n: number, r: RestartCheckReport) => act(async () => checks[n].resolve(r))
    const reject = (n: number) => act(async () => checks[n].reject(new Error("boom")))
    const button = (name: string) => ui.getByRole("button", { name }) as HTMLButtonElement
    return { ...ui, check, advance, answer, finish, resolve, reject, button }
  }

  it("runs the check once more after a good build and shows the new version", async () => {
    const ui = await openChecking()
    await ui.resolve(0, before)
    await ui.finish()
    expect(ui.check).toHaveBeenCalledTimes(2)
    ui.getByText("Running version: v1")
    ui.getByText("Next version: ...")
    ui.getByText(/2 agents are running/)
    expect(ui.queryByText("Versions match")).toBeNull()
    expect(ui.queryByRole("alert")).toBeNull()
    expect(ui.queryByText("Checking...")).toBeNull()
    ui.getByText("Build done in 1:12.")
    ui.getByText("Checking the new version...")
    expect(ui.button("Restart").disabled).toBe(true)
    expect(ui.buildButton().disabled).toBe(true)

    // The same build, read again.
    await ui.finish()
    expect(ui.check).toHaveBeenCalledTimes(2)

    await ui.resolve(1, after)
    ui.getByText("Next version: v3")
    expect(ui.queryByText("Checking the new version...")).toBeNull()
    expect(ui.button("Restart").disabled).toBe(false)
    expect(ui.buildButton().disabled).toBe(false)

    await ui.finish({ build_id: "b2" })
    expect(ui.check).toHaveBeenCalledTimes(3)
  })

  it("runs none for a build that ended before the check started", async () => {
    const ui = await openChecking()
    await ui.resolve(0, report())
    ui.advance(5_000)
    await ui.answer(done(60_000))
    ui.getByText("Build done in 1:12.")
    expect(ui.check).toHaveBeenCalledOnce()
    expect(ui.button("Restart").disabled).toBe(false)
  })

  it("runs it for a build that ended between the check start and the first read", async () => {
    const read = deferred<DevBuildStatus>()
    const ui = await openChecking(read.promise)
    ui.advance(3_000)
    await act(async () => read.resolve(done(1_000)))
    expect(ui.check).toHaveBeenCalledTimes(2)
    // The first check is still out.
    ui.getByText("Next version: ...")
    expect(ui.queryByText("Checking...")).toBeNull()
    expect(ui.queryByText(/Running version/)).toBeNull()
    expect(ui.button("Restart").disabled).toBe(true)
  })

  it.each([
    ["answer", "older first"],
    ["answer", "older last"],
    ["rejection", "older first"],
    ["rejection", "older last"],
  ])("drops the older check's %s, %s", async (kind, order) => {
    const ui = await openChecking()
    await ui.finish()
    const older = () => (kind === "answer" ? ui.resolve(0, before) : ui.reject(0))
    if (order === "older first") {
      await older()
      ui.getByText("Next version: ...")
      expect(ui.queryByRole("alert")).toBeNull()
      expect(ui.button("Restart").disabled).toBe(true)
      await ui.resolve(1, after)
    } else {
      await ui.resolve(1, after)
      await older()
    }
    ui.getByText("Next version: v3")
    expect(ui.queryByRole("alert")).toBeNull()
    expect(ui.button("Restart").disabled).toBe(false)
  })

  it.each([
    ["is rejected", undefined, "The restart check failed: boom. Run `gx server restart` instead."],
    [
      "reports a failure",
      report({ status: "failed", error: "no binary" }),
      "no binary Run `gx server restart` instead.",
    ],
    [
      "reports a bad config",
      report({ config: { ok: false, error: "bad toml" } }),
      "bad toml Run `gx server restart` instead.",
    ],
  ])("keeps Restart off and Build on when the second check %s", async (_n, answer, text) => {
    const ui = await openChecking()
    await ui.resolve(0, report())
    await ui.finish()
    await (answer ? ui.resolve(1, answer) : ui.reject(1))
    expect(ui.getByRole("alert").textContent).toBe(text)
    expect(ui.button("Restart").disabled).toBe(true)
    expect(ui.buildButton().disabled).toBe(false)
  })

  it("clears an old check error with a later good check", async () => {
    const ui = await openChecking()
    await ui.reject(0)
    await ui.finish()
    expect(ui.queryByRole("alert")).toBeNull()
    await ui.resolve(1, after)
    ui.getByText("Next version: v3")
    expect(ui.queryByRole("alert")).toBeNull()
    expect(ui.button("Restart").disabled).toBe(false)
  })

  const refusal: RestartResult = {
    started: false,
    refused: true,
    restarting: false,
    restart_log: "",
    message: "the values changed",
    report: report({ new_version: "stale" }),
  }

  it.each(["before", "after"])(
    "drops a refusal of an older request that arrives %s the new answer",
    async (when) => {
      const sent = deferred<RestartResult>()
      const ui = await openChecking(undefined, { restart: () => sent.promise })
      await ui.resolve(0, report())
      fireEvent.click(ui.button("Restart"))
      await ui.finish()
      if (when === "after") await ui.resolve(1, after)
      await act(async () => sent.resolve(refusal))
      expect(ui.queryByRole("alert")).toBeNull()
      if (when === "before") {
        ui.getByText("Next version: ...")
        await ui.resolve(1, after)
      }
      ui.getByText("Next version: v3")
      expect(ui.queryByRole("alert")).toBeNull()
    },
  )

  it("hides an old refusal notice once the check runs again", async () => {
    const ui = await openChecking(undefined, { restart: () => Promise.resolve(refusal) })
    await ui.resolve(0, report())
    await act(async () => void fireEvent.click(ui.button("Restart")))
    ui.getByText("the values changed")
    await ui.finish()
    expect(ui.queryByText("the values changed")).toBeNull()
    await ui.resolve(1, after)
    expect(ui.queryByText("the values changed")).toBeNull()
  })

  it("starts no check in the Restarting view", async () => {
    const ui = await openChecking()
    await ui.resolve(0, report())
    await act(async () => void fireEvent.click(ui.button("Restart")))
    await ui.finish()
    ui.getByText(/Restarting/)
    expect(ui.queryByText("Dev build")).toBeNull()
    expect(ui.check).toHaveBeenCalledOnce()
  })
})

describe("RestartDialog Dev build card", () => {
  it("shows the snapshot's checkout before the first read, with Build off", () => {
    const { getByText, buildButton } = openCard(
      { fetchBuild: pending },
      fakeConnection("/snap/checkout"),
    )
    expect(getByText("Dev build")).toBeTruthy()
    expect(getByText("/snap/checkout")).toBeTruthy()
    expect(buildButton().disabled).toBe(true)
  })

  it.each([
    ["a checkout", build()],
    ["a running build", build({ state: "running", checkout: undefined })],
  ])("shows the card when the read has %s, whatever the snapshot says", async (_n, status) => {
    const { findByText } = openCard({ fetchBuild: () => Promise.resolve(status) })
    await findByText("Dev build")
  })

  it("hides the card when the read has no checkout, though the snapshot has one", async () => {
    const { getByText, queryByText } = openCard(
      { fetchBuild: noBuild },
      fakeConnection("/snap/checkout"),
    )
    expect(getByText("Dev build")).toBeTruthy()
    await waitFor(() => expect(queryByText("Dev build")).toBeNull())
  })

  it("takes the path from the read", async () => {
    const { findByText, queryByText, buildButton } = openCard({}, fakeConnection("/snap/checkout"))
    await findByText("/dev/checkout")
    expect(queryByText("/snap/checkout")).toBeNull()
    expect(buildButton().disabled).toBe(false)
  })

  it("hides the card in the Restarting view", async () => {
    const { findByText, findByRole, queryByText } = openCard()
    await findByText("Dev build")
    fireEvent.click(await findByRole("button", { name: "Restart" }))
    await findByText(/Restarting/)
    expect(queryByText("Dev build")).toBeNull()
  })

  it.each([
    ["is loading", () => pending<RestartCheckReport>(), /Checking/],
    ["failed", () => Promise.reject(new Error("boom")), /restart check failed: boom/],
    [
      "has a bad config",
      () => Promise.resolve(report({ config: { ok: false, error: "bad toml" } })),
      /bad toml/,
    ],
  ])("shows the card with Build on while the check %s", async (_n, check, text) => {
    const { findByText, buildButton } = openCard({ check })
    await findByText(text)
    await findByText("Dev build")
    expect(buildButton().disabled).toBe(false)
  })

  it("shows a failed read's error and keeps Build off until a read succeeds", async () => {
    const fetchBuild = vi
      .fn<FetchDevBuild>()
      .mockRejectedValueOnce(new Error("no route"))
      .mockResolvedValueOnce(build())
      .mockRejectedValueOnce(new Error("gone"))
    const { findByText, queryByText, buildButton, emit } = openCard(
      { fetchBuild },
      fakeConnection("/snap/checkout"),
    )
    expect((await findByText(/no route/)).getAttribute("role")).toBe("alert")
    expect(buildButton().disabled).toBe(true)
    await emit(EventDevBuildChanged)
    expect(queryByText(/no route/)).toBeNull()
    expect(buildButton().disabled).toBe(false)
    await emit(EventDevBuildChanged)
    await findByText(/gone/)
    expect(buildButton().disabled).toBe(true)
  })

  it("posts start once while the request is out", async () => {
    const startBuild = vi.fn<PostDevBuildStart>(pending)
    const { findByText, buildButton } = openCard({ startBuild })
    await findByText("/dev/checkout")
    fireEvent.click(buildButton())
    expect(buildButton().disabled).toBe(true)
    fireEvent.click(buildButton())
    expect(startBuild).toHaveBeenCalledOnce()
  })

  it.each([
    [
      "refused",
      () => Promise.resolve({ refused: true, message: "a Dev build is already running" }),
    ],
    ["failed", () => Promise.reject(new Error("a Dev build is already running"))],
  ])(
    "shows a %s start's message, reads again, and clears it on the next click",
    async (_n, one) => {
      const startBuild = vi.fn<PostDevBuildStart>(pending).mockImplementationOnce(one)
      const fetchBuild = vi.fn(() => Promise.resolve(build()))
      const { findByText, queryByText, buildButton } = openCard({ startBuild, fetchBuild })
      await findByText("/dev/checkout")
      expect(fetchBuild).toHaveBeenCalledOnce()
      fireEvent.click(buildButton())
      const message = await findByText(/already running/)
      expect(message.getAttribute("role")).toBe("alert")
      expect(fetchBuild).toHaveBeenCalledTimes(2)
      await waitFor(() => expect(buildButton().disabled).toBe(false))
      fireEvent.click(buildButton())
      expect(queryByText(/already running/)).toBeNull()
    },
  )

  it("reads on open without a checkout in the snapshot, showing no card meanwhile", () => {
    const fetchBuild = vi.fn<FetchDevBuild>(pending)
    const { queryByText } = openCard({ fetchBuild })
    expect(fetchBuild).toHaveBeenCalledOnce()
    expect(queryByText("Dev build")).toBeNull()
  })

  it.each([EventDevBuildChanged, EventDevChanged, RESYNC_EVENT])(
    "reads again on %s",
    async (type) => {
      const fetchBuild = vi.fn(() => Promise.resolve(build()))
      const { emit } = openCard({ fetchBuild })
      await emit("ticket-nudged")
      expect(fetchBuild).toHaveBeenCalledOnce()
      await emit(type)
      expect(fetchBuild).toHaveBeenCalledTimes(2)
    },
  )

  it("reads again once the event stream reopens", async () => {
    const fetchBuild = vi.fn(() => Promise.resolve(build()))
    const { reopenStream } = openCard({ fetchBuild })
    await reopenStream()
    expect(fetchBuild).toHaveBeenCalledTimes(2)
  })

  it("applies an answer newer than the last one, and never an older one", async () => {
    const reads = [0, 1, 2].map(() => deferred<DevBuildStatus>())
    let n = 0
    const { emit, findByText, getByText, queryByText } = openCard({
      fetchBuild: () => reads[n++]!.promise,
    })
    await emit(EventDevBuildChanged)
    await emit(EventDevBuildChanged)
    // Not the newest one sent, but newer than anything applied.
    await act(async () => reads[1]!.resolve(build({ checkout: "/second" })))
    await findByText("/second")
    await act(async () => reads[0]!.resolve(build({ checkout: "/first" })))
    expect(getByText("/second")).toBeTruthy()
    expect(queryByText("/first")).toBeNull()
    await act(async () => reads[2]!.resolve(build({ checkout: "/third" })))
    await findByText("/third")
  })

  /** Opens on a snapshot with no checkout; `answer` sets the next read and sends `dev-changed`. */
  async function openChanging(first: DevBuildStatus) {
    let status = first
    const ui = openCard({ fetchBuild: () => Promise.resolve(status) })
    await ui.findByText("Dev build")
    const answer = (next: DevBuildStatus) => {
      status = next
      return ui.emit(EventDevChanged)
    }
    return { ...ui, answer }
  }

  const ofBuild = (state: DevBuildStatus["state"]) =>
    build({
      state,
      build_id: "b1",
      duration_ms: 5000,
      output: ["from the first checkout"],
      log_path: "/logs/b1.log",
    })

  it("keeps a running build's card and Cancel build until a read ends it", async () => {
    const ui = await openChanging(ofBuild("running"))
    await ui.answer(ofBuild("running"))
    expect(ui.getByText("/dev/checkout")).toBeTruthy()
    expect(ui.getByText(/Building/)).toBeTruthy()
    const cancel = ui.getByRole("button", { name: "Cancel build" }) as HTMLButtonElement
    expect(cancel.disabled).toBe(false)
    await ui.answer(build({ checkout: undefined }))
    expect(ui.queryByText("Dev build")).toBeNull()
  })

  it("shows a result and its output only under the checkout the read gives it for", async () => {
    const ui = await openChanging(ofBuild("cancelled"))
    const old = [/Build cancelled after/, /from the first checkout/, /Full log/, "/dev/checkout"]
    fireEvent.click(ui.getByRole("button", { name: /Show output/ }))
    for (const text of old) expect(ui.getByText(text)).toBeTruthy()

    await ui.answer(build({ checkout: "/other" }))
    expect(ui.getByText("/other")).toBeTruthy()
    for (const text of old) expect(ui.queryByText(text)).toBeNull()
    expect(ui.queryByRole("button", { name: /(Show|Hide) output/ })).toBeNull()
    expect(ui.buildButton().disabled).toBe(false)

    // Straight back, with the card mounted all along: the opened output must not come back open.
    await ui.answer(ofBuild("cancelled"))
    expect(ui.getByText(/Build cancelled after/)).toBeTruthy()
    expect(ui.getByText("/dev/checkout")).toBeTruthy()
    expect(ui.queryByText(/from the first checkout/)).toBeNull()

    await ui.answer(build({ checkout: undefined }))
    expect(ui.queryByText("Dev build")).toBeNull()
    await ui.answer(ofBuild("cancelled"))
    expect(ui.getByText(/Build cancelled after/)).toBeTruthy()
  })
})

describe("RestartDialog during a Dev build", () => {
  const running = (ms: number) => build({ state: "running", duration_ms: ms })
  const failedDryRun = report({
    projects: [{ name: "p", ok: false, error: "boom", files: [], pending: 1 }],
  })

  /** Opens the dialog on fake build timers and waits for its first reads. */
  async function openRunning(
    first: DevBuildStatus,
    props: Partial<Parameters<typeof RestartDialog>[0]> = {},
  ) {
    // setTimeout stays real, so React and Testing Library keep working.
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "performance", "Date"] })
    let status = first
    const ui = openCard({ fetchBuild: () => Promise.resolve(status), ...props })
    await act(async () => {})
    const advance = (ms: number) => act(async () => void vi.advanceTimersByTime(ms))
    const answer = (next: DevBuildStatus) => {
      status = next
      return ui.emit(EventDevBuildChanged)
    }
    const button = (name: string) => ui.getByRole("button", { name }) as HTMLButtonElement
    return { ...ui, advance, answer, button }
  }

  it("counts from the read's elapsed time on the monotonic clock only", async () => {
    const { advance, answer, getByText } = await openRunning(running(42_900))
    getByText("Building... 0:42")
    vi.setSystemTime(Date.now() + 3_600_000)
    await advance(2_000)
    getByText("Building... 0:44")
    // A newer read resets the base.
    await answer(running(10_000))
    getByText("Building... 0:10")
    await advance(1_000)
    getByText("Building... 0:11")
  })

  it("keeps counting minutes past 59", async () => {
    const { getByText } = await openRunning(running(3_665_000))
    getByText("Building... 61:05")
  })

  it.each([
    ["Restart", report()],
    ["Restart anyway", failedDryRun],
  ])("keeps %s off and offers Close until the build ends", async (name, r) => {
    const { answer, button, queryByRole, queryByText } = await openRunning(running(0), {
      check: () => Promise.resolve(r),
    })
    expect(button(name).disabled).toBe(true)
    expect(button("Close").disabled).toBe(false)
    expect(queryByRole("button", { name: "Cancel" })).toBeNull()
    await answer(build({ state: "done" }))
    expect(button(name).disabled).toBe(false)
    expect(button("Cancel").disabled).toBe(false)
    expect(queryByRole("button", { name: "Close" })).toBeNull()
    expect(button("Build")).toBeTruthy()
    expect(queryByText(/Building/)).toBeNull()
  })

  it("cancels, and shows no cancelled line until the read says so", async () => {
    const startBuild = vi.fn(buildStarted)
    const cancelBuild = vi.fn<PostDevBuildCancel>(pending).mockImplementationOnce(buildStarted)
    const { answer, button, getByText, queryByText, queryByRole } = await openRunning(running(0), {
      startBuild,
      cancelBuild,
    })
    expect(queryByRole("button", { name: "Build" })).toBeNull()
    await act(async () => void fireEvent.click(button("Cancel build")))
    expect(cancelBuild).toHaveBeenCalledOnce()
    expect(startBuild).not.toHaveBeenCalled()
    await answer(running(2_000))
    getByText("Building... 0:02")
    expect(queryByText(/cancelled/)).toBeNull()
    // The server may still be stopping `make`, so a second click goes through.
    fireEvent.click(button("Cancel build"))
    expect(button("Cancel build").disabled).toBe(true)
    fireEvent.click(button("Cancel build"))
    expect(cancelBuild).toHaveBeenCalledTimes(2)
    await answer(build({ state: "cancelled", duration_ms: 12_000 }))
    getByText("Build cancelled after 0:12.")
    expect(button("Build again").disabled).toBe(false)
  })

  it.each([
    [
      "refused",
      () => Promise.resolve({ refused: true, message: "no Dev build is running" }),
      "no Dev build is running",
    ],
    [
      "failed",
      () => Promise.reject(new Error("server gone")),
      "Could not cancel the build: server gone",
    ],
  ])("shows a %s cancel's message and reads again", async (_n, one, text) => {
    const fetchBuild = vi.fn(() => Promise.resolve(running(0)))
    const { button, getByText } = await openRunning(running(0), { cancelBuild: one, fetchBuild })
    await act(async () => void fireEvent.click(button("Cancel build")))
    expect(getByText(text).getAttribute("role")).toBe("alert")
    expect(fetchBuild).toHaveBeenCalledTimes(2)
    expect(button("Cancel build").disabled).toBe(false)
  })

  it.each([
    ["done", { duration_ms: 12_900, exit_code: 0 }, "Build done in 0:12.", "Build"],
    [
      "failed",
      { duration_ms: 3_665_000, exit_code: 2 },
      "Build failed after 61:05 (exit code 2).",
      "Build again",
    ],
    [
      "failed",
      { duration_ms: 0, reason: "make not found" },
      "Build failed after 0:00 (make not found).",
      "Build again",
    ],
    ["cancelled", { duration_ms: 72_000 }, "Build cancelled after 1:12.", "Build again"],
  ] as const)("says how a %s build ended and offers a new one", async (state, over, line, name) => {
    const startBuild = vi.fn<PostDevBuildStart>(pending)
    const { button, getByText } = await openRunning(build({ state, ...over }), { startBuild })
    getByText(line)
    expect(button("Cancel").disabled).toBe(false)
    expect(button("Restart").disabled).toBe(false)
    fireEvent.click(button(name))
    expect(startBuild).toHaveBeenCalledOnce()
  })

  it("shows no status line while idle", async () => {
    const { queryByText, button } = await openRunning(build())
    expect(button("Build")).toBeTruthy()
    expect(queryByText(/^Build(ing)?( |\.)/)).toBeNull()
  })

  const withOutput = (over: Partial<DevBuildStatus> = {}) =>
    build({
      state: "running",
      build_id: "b1",
      duration_ms: 0,
      output: ["one", "two"],
      log_path: "/home/me/logs/b1.log",
      ...over,
    })
  const outputBox = (ui: { queryByRole: (role: string, o: { name: string }) => Element | null }) =>
    ui.queryByRole("region", { name: "Build output" })
  const toggle = (ui: { queryByRole: (role: string, o: { name: RegExp }) => Element | null }) =>
    ui.queryByRole("button", { name: /(Show|Hide) output/ })

  it.each([
    ["output and a log path", {}, true, true],
    ["output only", { log_path: undefined }, true, false],
    ["a log path only", { output: undefined }, false, true],
  ])("opens the output section with %s", async (_n, over, hasBox, hasPath) => {
    const ui = await openRunning(withOutput({ output: undefined, log_path: undefined }))
    expect(toggle(ui)).toBeNull()
    await ui.answer(withOutput(over))
    expect(toggle(ui)!.textContent).toBe("▸ Show output")
    expect(toggle(ui)!.getAttribute("aria-expanded")).toBe("false")
    expect(outputBox(ui)).toBeNull()
    expect(ui.queryByText(/Full log/)).toBeNull()
    fireEvent.click(toggle(ui)!)
    expect(toggle(ui)!.textContent).toBe("▾ Hide output")
    expect(toggle(ui)!.getAttribute("aria-expanded")).toBe("true")
    expect(outputBox(ui)?.textContent).toBe(hasBox ? "one\ntwo" : undefined)
    expect(ui.queryByText("Full log: /home/me/logs/b1.log") !== null).toBe(hasPath)
    fireEvent.click(toggle(ui)!)
    expect(outputBox(ui)).toBeNull()
    expect(ui.queryByText(/Full log/)).toBeNull()
  })

  it("keeps the section open through the same build and closes it for a new one", async () => {
    const ui = await openRunning(withOutput())
    fireEvent.click(toggle(ui)!)
    await ui.answer(withOutput({ output: ["one", "two", "three"] }))
    expect(outputBox(ui)!.textContent).toBe("one\ntwo\nthree")
    await ui.answer(withOutput({ state: "done", output: ["done"] }))
    expect(outputBox(ui)!.textContent).toBe("done")
    await ui.answer(withOutput({ build_id: "b2" }))
    expect(toggle(ui)!.getAttribute("aria-expanded")).toBe("false")
    expect(outputBox(ui)).toBeNull()
  })

  const failed = (over: Partial<DevBuildStatus> = {}) =>
    withOutput({ state: "failed", exit_code: 2, ...over })

  it.each(["an open dialog sees the build fail", "the dialog opens on a failed build"])(
    "opens the output by itself when %s",
    async (how) => {
      const live = how === "an open dialog sees the build fail"
      const ui = await openRunning(live ? withOutput() : failed())
      if (live) {
        // A section the person closed while the build ran still opens.
        fireEvent.click(toggle(ui)!)
        fireEvent.click(toggle(ui)!)
        await ui.answer(failed())
      }
      expect(toggle(ui)!.textContent).toBe("▾ Hide output")
      expect(outputBox(ui)!.textContent).toBe("one\ntwo")

      fireEvent.click(toggle(ui)!)
      await ui.answer(failed({ output: ["one", "two", "three"] }))
      expect(toggle(ui)!.getAttribute("aria-expanded")).toBe("false")

      await ui.answer(withOutput({ build_id: "b2" }))
      expect(toggle(ui)!.getAttribute("aria-expanded")).toBe("false")
    },
  )

  it.each<[string, Partial<DevBuildStatus>]>([
    ["failed with no output", { state: "failed", output: undefined }],
    ["failed with empty output", { state: "failed", output: [] }],
    ["done", { state: "done" }],
    ["cancelled", { state: "cancelled" }],
  ])("keeps the output closed for a build that is %s", async (_n, over) => {
    const ui = await openRunning(withOutput())
    await ui.answer(withOutput(over))
    expect(toggle(ui)!.getAttribute("aria-expanded")).toBe("false")
    expect(outputBox(ui)).toBeNull()
  })

  it("holds the shown lines while the reader is scrolled up and the window moves", async () => {
    let top = 0
    vi.spyOn(HTMLElement.prototype, "scrollHeight", "get").mockReturnValue(1000)
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(180)
    vi.spyOn(HTMLElement.prototype, "scrollTop", "get").mockImplementation(() => top)
    vi.spyOn(HTMLElement.prototype, "scrollTop", "set").mockImplementation((v: number) => {
      top = v
    })
    try {
      const ui = await openRunning(withOutput())
      fireEvent.click(toggle(ui)!)
      const box = () => outputBox(ui)!
      const lines = (...output: string[]) => ui.answer(withOutput({ output }))
      const scrollTo = (v: number) => {
        top = v
        fireEvent.scroll(box())
      }
      scrollTo(0)
      // The last line may still grow, and new ones may follow it.
      await lines("one", "two more", "three")
      expect(box().textContent).toBe("one\ntwo more\nthree")
      await lines("two more", "three", "four")
      expect(box().textContent).toBe("one\ntwo more\nthree")
      scrollTo(820)
      expect(box().textContent).toBe("two more\nthree\nfour")
      await lines("three", "four", "five")
      expect(box().textContent).toBe("three\nfour\nfive")
    } finally {
      vi.restoreAllMocks()
    }
  })

  it.each(["the build ends", "the dialog closes"])("stops the timer when %s", async (how) => {
    const { answer, unmount } = await openRunning(running(0))
    expect(vi.getTimerCount()).toBe(1)
    if (how === "the build ends") await answer(build({ state: "done" }))
    else unmount()
    expect(vi.getTimerCount()).toBe(0)
  })
})

describe("RestartDialog", () => {
  it("disables Restart while checking", () => {
    const { getByRole, getByText } = open(new Promise(() => {}))
    expect(getByText(/Checking/)).toBeTruthy()
    expect((getByRole("button", { name: "Restart" }) as HTMLButtonElement).disabled).toBe(true)
  })

  it("shows versions, agents and the migration line when agents run and steps are pending", async () => {
    const { findByText, getByRole, getByText } = open(
      report({ agents: 2, projects: [{ name: "p", ok: true, files: [], pending: 2 }] }),
    )
    await findByText("Next version: v2")
    expect(getByText("Running version: v1")).toBeTruthy()
    expect(getByText(/2 agents are running. Agents keep running/)).toBeTruthy()
    expect(getByText(/migration runs while the agents work/)).toBeTruthy()
    expect((getByRole("button", { name: "Restart" }) as HTMLButtonElement).disabled).toBe(false)
  })

  it("hides the migration line when no step is pending", async () => {
    const { findByText, queryByText } = open(
      report({ agents: 2, projects: [{ name: "p", ok: true, files: [], pending: 0 }] }),
    )
    await findByText(/2 agents are running/)
    expect(queryByText(/migration runs/)).toBeNull()
  })

  it("hides the migration line when no agent runs", async () => {
    const { findByText, queryByText } = open(
      report({ agents: 0, projects: [{ name: "p", ok: true, files: [], pending: 2 }] }),
    )
    await findByText("Next version: v2")
    expect(queryByText(/migration runs/)).toBeNull()
  })

  it("says when the versions match", async () => {
    const { findByText } = open(report({ new_version: "v1" }))
    await findByText("Versions match")
  })

  it("labels the button Restart anyway when a dry run failed", async () => {
    const { findByRole, getByText } = open(
      report({ projects: [{ name: "p", ok: false, error: "boom", files: [], pending: 1 }] }),
    )
    expect(
      ((await findByRole("button", { name: "Restart anyway" })) as HTMLButtonElement).disabled,
    ).toBe(false)
    expect(getByText("p: boom")).toBeTruthy()
    expect(
      getByText(/project is in Migration block.*retry the migration from the strip/),
    ).toBeTruthy()
  })

  it.each([
    ["unreadable", { status: "unreadable", error: "no such file" }, "no such file"],
    [
      "too old",
      {
        status: "too_old",
        error: "unknown command",
        hint: "that binary has no restart check; use `gx server restart` instead",
      },
      "gx server restart",
    ],
    ["bad config", { config: { ok: false, error: "bad toml" } }, "bad toml"],
  ])("disables Restart and names the error for %s", async (_n, over, text) => {
    const { findByText, getByRole } = open(report(over))
    expect((await findByText(new RegExp(text))).textContent).toContain("gx server restart")
    expect((getByRole("button", { name: "Restart" }) as HTMLButtonElement).disabled).toBe(true)
  })

  it("re-sends the confirmed values and shows Restarting", async () => {
    const { findByRole, restart, findByText } = open(
      report({ projects: [{ name: "p", ok: false, files: [], pending: 1 }] }),
    )
    fireEvent.click(await findByRole("button", { name: "Restart anyway" }))
    await findByText(/Restarting/)
    expect(restart).toHaveBeenCalledWith({
      new_version: "v2",
      config_ok: true,
      failing_projects: ["p"],
    })
  })

  it("shows the new values on a refusal and waits for a new click", async () => {
    const restart = vi
      .fn<() => Promise<RestartResult>>()
      .mockResolvedValueOnce({
        started: false,
        refused: true,
        reason: "changed",
        message: "the check changed",
        report: report({ new_version: "v3" }),
      })
      .mockResolvedValue(started)
    const { findByText, getByRole, getByText, queryByText } = open(report(), { restart })
    await findByText("Next version: v2")
    fireEvent.click(getByRole("button", { name: "Restart" }))
    await findByText("Next version: v3")
    expect(getByText("the check changed")).toBeTruthy()
    expect(queryByText(/Restarting/)).toBeNull()
    fireEvent.click(getByRole("button", { name: "Restart" }))
    await findByText(/Restarting/)
    expect(restart).toHaveBeenLastCalledWith(expect.objectContaining({ new_version: "v3" }))
  })

  it("counts a network error after the click as restarting", async () => {
    const restart = vi.fn(() => Promise.reject(new Error("network")))
    const { findByText, getByRole } = open(report(), { restart })
    await findByText("Next version: v2")
    fireEvent.click(getByRole("button", { name: "Restart" }))
    await findByText(/Restarting/)
  })

  it("says the server did not return after 60 seconds, naming the log and gx server start", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const { findByText, getByRole, queryByText } = open(report())
    await findByText("Next version: v2")
    fireEvent.click(getByRole("button", { name: "Restart" }))
    await findByText(/Restarting/)
    expect(queryByText(/did not return/)).toBeNull()
    // The 60 s timer is set in a passive effect that can run after the text shows up; flush it
    // first, or the advance below finds no timer to fire.
    await act(async () => {})
    await act(async () => {
      vi.advanceTimersByTime(RESTART_TIMEOUT_MS)
    })
    const msg = await findByText(/did not return/)
    expect(msg.textContent).toContain("/state/restart.log")
    expect(msg.textContent).toContain("gx server start")
    expect(msg.textContent).toContain("may have failed to start")
    expect(msg.textContent).not.toContain("migrating")
  })

  it("reloads once when the live instance differs after the click", async () => {
    const reload = vi.fn()
    const { findByText, getByRole } = renderThemed(<Live reload={reload} />)
    await findByText("Next version: v2")
    fireEvent.click(getByRole("button", { name: "Restart" }))
    await findByText(/Restarting/)
    expect(reload).not.toHaveBeenCalled()
    act(() => setInstance("i2"))
    await waitFor(() => expect(reload).toHaveBeenCalledOnce())
  })

  it("does not reload on a different instance before the click", async () => {
    const reload = vi.fn()
    const { findByText } = open(report(), { reload, liveInstance: "other" })
    await findByText("Next version: v2")
    expect(reload).not.toHaveBeenCalled()
  })
})

function Probe({ build, reload }: { build?: string; reload: () => void }) {
  return useBuildChanged(build) ? <NewVersionStrip reload={reload} /> : null
}

describe("NewVersionStrip", () => {
  it("shows only once the build differs from the first one seen, and the button reloads", () => {
    const reload = vi.fn()
    const { queryByText, getByRole, rerender } = renderThemed(<Probe build="v1" reload={reload} />)
    expect(queryByText("New version, reload")).toBeNull()
    rerender(themed(<Probe build="v1" reload={reload} />))
    expect(queryByText("New version, reload")).toBeNull()
    rerender(themed(<Probe build="v2" reload={reload} />))
    expect(queryByText("New version, reload")).toBeTruthy()
    fireEvent.click(getByRole("button", { name: "Reload" }))
    expect(reload).toHaveBeenCalledOnce()
  })
})
