import { act, fireEvent } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import { EventDevBuildChanged, type DevBuildStatus } from "../generated/server"
import type { PostDevBuildCancel, PostDevBuildStart } from "./api"
import { build, buildStarted, openCard, pending, report } from "./restart.testutil"
import type { RestartDialog } from "./RestartDialog"

afterEach(() => vi.useRealTimers())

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
        if (v < top) fireEvent.wheel(box(), { deltaY: -100 })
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

  it("takes new lines again when a size change leaves the output at the very bottom", async () => {
    let top = 0
    const observers: [Element, () => void][] = []
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(private cb: () => void) {}
        observe(el: Element) {
          observers.push([el, this.cb])
        }
        unobserve() {}
        disconnect() {}
      },
    )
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
      fireEvent.wheel(box(), { deltaY: -100 })
      top = 0
      fireEvent.scroll(box())
      await ui.answer(withOutput({ output: ["two", "three"] }))
      expect(box().textContent).toBe("one\ntwo")
      top = 820
      act(() => {
        for (const [el, cb] of observers) if (el === box()) cb()
      })
      expect(box().textContent).toBe("two\nthree")
    } finally {
      vi.restoreAllMocks()
      vi.unstubAllGlobals()
    }
  })

  it.each(["the build ends", "the dialog closes"])("stops the timer when %s", async (how) => {
    const { answer, unmount } = await openRunning(running(0))
    // The other timer is the blockers poll, which lasts as long as the dialog.
    expect(vi.getTimerCount()).toBe(2)
    if (how === "the build ends") await answer(build({ state: "done" }))
    else unmount()
    expect(vi.getTimerCount()).toBe(how === "the build ends" ? 1 : 0)
  })
})
