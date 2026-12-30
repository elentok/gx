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
import { RESYNC_EVENT } from "../connection"
import { renderThemed } from "../ui/render"
import { system } from "../ui/theme"
import type { FetchDevBuild, PostDevBuildStart } from "./api"
import { NewVersionStrip, useBuildChanged } from "./NewVersionStrip"
import {
  build,
  buildStarted,
  deferred,
  fakeConnection,
  noBlockers,
  noBuild,
  openCard,
  pending,
  report,
  started,
} from "./restart.testutil"
import { RestartDialog } from "./RestartDialog"
import { RESTART_TIMEOUT_MS } from "./RestartPhases"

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
      fetchBlockers={noBlockers}
      restart={() => Promise.resolve(started)}
      reload={reload}
      liveInstance={i}
      onClose={vi.fn()}
    />
  )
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
      fetchBlockers={noBlockers}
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
    [
      "a rejected request",
      () => Promise.reject(new Error("boom")),
      "The restart check failed: boom.",
    ],
    [
      "an unreadable binary",
      () => Promise.resolve(report({ status: "unreadable", error: "no such file" })),
      "no such file",
    ],
    [
      "a binary too old",
      () =>
        Promise.resolve(
          report({
            status: "too_old",
            error: "unknown command",
            hint: "that binary has no restart check",
          }),
        ),
      "unknown command that binary has no restart check.",
    ],
    [
      "a bad config",
      () => Promise.resolve(report({ config: { ok: false, error: "bad toml" } })),
      "bad toml",
    ],
  ])("shows the cause of %s and checks again on click", async (_n, failed, text) => {
    const check = vi
      .fn<() => Promise<RestartCheckReport>>()
      .mockImplementationOnce(failed)
      .mockResolvedValue(report())
    const { findByRole, getByRole, queryByRole } = open(report(), { check })
    const again = await findByRole("button", { name: "Check again" })
    expect(getByRole("alert").textContent).toBe(text)
    expect(getByRole("dialog").textContent).not.toContain("gx server restart")
    const restart = () => getByRole("button", { name: "Restart" }) as HTMLButtonElement
    expect(restart().disabled).toBe(true)

    fireEvent.click(again)
    await waitFor(() => expect(restart().disabled).toBe(false))
    expect(check).toHaveBeenCalledTimes(2)
    expect(queryByRole("alert")).toBeNull()
    expect(queryByRole("button", { name: "Check again" })).toBeNull()
  })

  it.each([
    ["a good report", report()],
    [
      "a failed dry run",
      report({ projects: [{ name: "p", ok: false, error: "boom", files: [], pending: 1 }] }),
    ],
  ])("shows no Check again button for %s", async (_n, good) => {
    const { findByText, queryByRole } = open(good)
    await findByText("Next version: v2")
    expect(queryByRole("button", { name: "Check again" })).toBeNull()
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
    expect(getByRole("status").getAttribute("data-tone")).toBe("running")
    fireEvent.click(getByRole("button", { name: "Reload" }))
    expect(reload).toHaveBeenCalledOnce()
  })
})
