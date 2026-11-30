import { act, fireEvent } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import {
  EventDevBuildChanged,
  type DevBuildStatus,
  type RestartCheckReport,
  type RestartResult,
} from "../generated/server"
import { build, deferred, openCard, report } from "./restart.testutil"
import type { RestartDialog } from "./RestartDialog"

afterEach(() => vi.useRealTimers())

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
    ["is rejected", undefined, "The restart check failed: boom."],
    ["reports a failure", report({ status: "failed", error: "no binary" }), "no binary"],
    ["reports a bad config", report({ config: { ok: false, error: "bad toml" } }), "bad toml"],
  ])("keeps Restart off and Build on when the second check %s", async (_n, answer, text) => {
    const ui = await openChecking()
    await ui.resolve(0, report())
    await ui.finish()
    await (answer ? ui.resolve(1, answer) : ui.reject(1))
    expect(ui.getByRole("alert").textContent).toBe(text)
    expect(ui.button("Restart").disabled).toBe(true)
    expect(ui.buildButton().disabled).toBe(false)
    expect(ui.button("Check again").disabled).toBe(false)
  })

  it("runs one check for two clicks on Check again, in the rechecking view", async () => {
    const ui = await openChecking()
    await ui.resolve(0, report({ status: "unreadable", error: "no binary" }))
    const again = ui.button("Check again")
    // One batch, so the button is still there for the second click.
    await act(async () => {
      again.click()
      again.click()
    })
    expect(ui.check).toHaveBeenCalledTimes(2)
    ui.getByText("Next version: ...")
    expect(ui.queryByRole("alert")).toBeNull()
    expect(ui.button("Restart").disabled).toBe(true)

    await ui.resolve(1, after)
    ui.getByText("Next version: v3")
    expect(ui.button("Restart").disabled).toBe(false)
  })

  it("clears a refusal notice on Check again", async () => {
    const failed: RestartResult = {
      ...refusal,
      report: report({ config: { ok: false, error: "bad toml" } }),
    }
    const ui = await openChecking(undefined, { restart: () => Promise.resolve(failed) })
    await ui.resolve(0, report())
    await act(async () => void fireEvent.click(ui.button("Restart")))
    ui.getByText("the values changed")
    await act(async () => void fireEvent.click(ui.button("Check again")))
    await ui.resolve(1, after)
    ui.getByText("Next version: v3")
    expect(ui.queryByText("the values changed")).toBeNull()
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
