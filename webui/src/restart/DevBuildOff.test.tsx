import { act, fireEvent, waitFor } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"
import { ConnectionContext, type Connection } from "../connection"
import {
  EventDevBuildChanged,
  ReasonDevBuildTargetMismatch,
  ReasonDevBuildTargetUnknown,
  type DevBuildStatus,
  type RestartCheckReport,
} from "../generated/server"
import { renderThemed } from "../ui/render"
import type { PostDevBuildStart } from "./api"
import { RestartDialog } from "./RestartDialog"

const report: RestartCheckReport = {
  status: "ok",
  binary: "/bin/gx",
  running_version: "v1",
  new_version: "v2",
  config: { ok: true },
  projects: [],
  agents: 0,
  instance: "i1",
  restart_log: "/state/restart.log",
}

const build = (over: Partial<DevBuildStatus> = {}): DevBuildStatus => ({
  state: "idle",
  checkout: "/dev/checkout",
  ...over,
})

const mismatch: Partial<DevBuildStatus> = {
  off_code: ReasonDevBuildTargetMismatch,
  off_reason: "Build is off. make install writes to /go/bin/gx, but a restart starts /bin/gx.",
  install_target: "/go/bin/gx",
  restart_binary: "/bin/gx",
}
const mismatchText =
  "Build is off. make install writes to /go/bin/gx, but a restart starts /bin/gx."

const reason =
  "Build is off. gx cannot find where make install writes: go list failed (exit status 1): go: bad go.mod\nline 3"
const unknown: Partial<DevBuildStatus> = {
  off_code: ReasonDevBuildTargetUnknown,
  off_reason: reason,
}

const failed: Partial<DevBuildStatus> = {
  state: "failed",
  build_id: "b1",
  duration_ms: 3_000,
  exit_code: 2,
  output: ["boom"],
}

/** Opens the dialog on `first`; `answer` sets the next read and announces it. */
async function openOn(first: DevBuildStatus, startBuild?: PostDevBuildStart) {
  let status = first
  const listeners = new Set<Parameters<Connection["onEvent"]>[0]>()
  const state = { streams: 1 }
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: (l: Parameters<Connection["onEvent"]>[0]) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
  } as unknown as Connection
  const fetchBuild = vi.fn(() => Promise.resolve(status))
  const ui = renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RestartDialog
        check={() => Promise.resolve(report)}
        fetchBuild={fetchBuild}
        startBuild={startBuild}
        onClose={vi.fn()}
      />
    </ConnectionContext.Provider>,
  )
  await act(async () => {})
  const read = (next: DevBuildStatus) => {
    status = next
  }
  const answer = (next: DevBuildStatus) => {
    read(next)
    return act(async () => {
      for (const l of listeners) l(undefined, EventDevBuildChanged, {})
    })
  }
  const button = (name: string) => ui.getByRole("button", { name }) as HTMLButtonElement
  const alerts = () => ui.queryAllByRole("alert").map((a) => a.textContent)
  return { ...ui, read, answer, button, alerts, fetchBuild }
}

describe("RestartDialog with Build off", () => {
  it("names both paths when the install target differs", async () => {
    const { alerts, button, getByText } = await openOn(build(mismatch))
    expect(alerts()).toEqual([mismatchText])
    expect(getByText("make install").tagName).toBe("CODE")
    expect(button("Build").disabled).toBe(true)
    expect(button("Restart").disabled).toBe(false)
  })

  it("shows the server's reason, with its line breaks, when the target is unknown", async () => {
    const { alerts, button } = await openOn(build(unknown))
    expect(alerts()).toEqual([reason])
    expect(button("Build").disabled).toBe(true)
    expect(button("Restart").disabled).toBe(false)
  })

  it.each([
    // Only a failed result opens its output.
    ["failed", failed, "Build failed after 0:03 (exit code 2).", "Build again", "boom"],
    ["cancelled", { state: "cancelled" }, "Build cancelled after 0:00.", "Build again", undefined],
    ["done", { state: "done" }, "Build done in 0:00.", "Build", undefined],
  ] satisfies [string, Partial<DevBuildStatus>, string, string, string | undefined][])(
    "keeps a %s result below the error",
    async (_n, over, line, name, shown) => {
      const { alerts, button, getByRole, getByText, queryByRole } = await openOn(
        build({ ...over, ...unknown }),
      )
      expect(alerts()).toEqual([reason])
      expect(button(name).disabled).toBe(true)
      const follows = getByRole("alert").compareDocumentPosition(getByText(line))
      expect(follows & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(queryByRole("region", { name: "Build output" })?.textContent).toBe(shown)
    },
  )

  it("shows no off text while a build runs, and keeps Cancel build on", async () => {
    const { queryByText, button } = await openOn(build({ state: "running", ...mismatch }))
    expect(queryByText(/Build is off/)).toBeNull()
    expect(button("Cancel build").disabled).toBe(false)
  })

  it.each([
    ["off", mismatch, [mismatchText]],
    // The target changed back before the re-read: the refusal is stale.
    ["allowed", {}, []],
  ])("drops a target refusal once the re-read says Build is %s", async (_n, over, texts) => {
    let refuse!: () => void
    const startBuild: PostDevBuildStart = () =>
      new Promise((resolve) => {
        refuse = () =>
          resolve({
            refused: true,
            reason: ReasonDevBuildTargetMismatch,
            message: mismatch.off_reason,
          })
      })
    const { read, alerts, button, fetchBuild } = await openOn(build(), startBuild)
    fireEvent.click(button("Build"))
    read(build(over))
    await act(async () => refuse())
    await waitFor(() => expect(alerts()).toEqual(texts))
    expect(fetchBuild).toHaveBeenCalledTimes(2)
  })

  it("keeps a target refusal's message until a re-read succeeds", async () => {
    const startBuild = () =>
      Promise.resolve({
        refused: true,
        reason: ReasonDevBuildTargetUnknown,
        message: reason,
      })
    const { answer, alerts, button, fetchBuild } = await openOn(build(), startBuild)
    fetchBuild.mockImplementationOnce(() => Promise.reject(new Error("gone")))
    await act(async () => void fireEvent.click(button("Build")))
    expect(alerts()).toEqual(["Could not read the Dev build: gone", reason])
    await answer(build(unknown))
    expect(alerts()).toEqual([reason])
  })
})
