import { act, fireEvent } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import {
  ReasonRestartBlocked,
  RestartBlockerKindAgentStarting,
  RestartBlockerKindMerge,
  RestartBlockerKindMockCheck,
  type RestartBlocker,
} from "../generated/ops"
import type { FetchRestartBlockers, PostRestart } from "./api"
import { openCard, report, started } from "./restart.testutil"
import type { RestartDialog } from "./RestartDialog"
import { BLOCKERS_POLL_MS } from "./useRestartBlockers"

afterEach(() => vi.useRealTimers())

const mock: RestartBlocker = { kind: RestartBlockerKindMockCheck, label: "gx:epic/33" }
const answer = (...blockers: RestartBlocker[]) => Promise.resolve({ blockers })

/** Opens the dialog on a fake poll timer and waits for its first reads. */
async function open(
  fetchBlockers: FetchRestartBlockers,
  props: Partial<Parameters<typeof RestartDialog>[0]> = {},
) {
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] })
  const ui = openCard({ fetchBlockers, ...props })
  await act(async () => {})
  const poll = () => act(async () => void vi.advanceTimersByTime(BLOCKERS_POLL_MS))
  const button = (name = "Restart") => ui.getByRole("button", { name }) as HTMLButtonElement
  const note = () => ui.queryByText(/^Restart is off while/)?.parentElement
  return { ...ui, poll, button, note }
}

describe("RestartDialog blockers", () => {
  it("lists the work and turns Restart on once it is done", async () => {
    const fetchBlockers = vi.fn<FetchRestartBlockers>(() =>
      answer(
        mock,
        { kind: RestartBlockerKindMerge, label: "gx:epic" },
        { kind: RestartBlockerKindAgentStarting, label: "gx:epic/34" },
      ),
    )
    const { button, note, poll } = await open(fetchBlockers)
    expect(button().disabled).toBe(true)
    expect([...note()!.children].map((c) => c.textContent)).toEqual([
      "Restart is off while this work is running, because the server would wait for it to finish:",
      "• Mock check: gx:epic/33",
      "• Merge: gx:epic",
      "• Agent starting: gx:epic/34",
      "The button turns on by itself when the work is done.",
    ])
    fetchBlockers.mockImplementation(() => answer())
    await poll()
    expect(note()).toBeUndefined()
    expect(button().disabled).toBe(false)
  })

  it("keeps Restart anyway off too", async () => {
    const failed = report({
      projects: [{ name: "p", ok: false, error: "boom", files: [], pending: 1 }],
    })
    const { button } = await open(() => answer(mock), { check: () => Promise.resolve(failed) })
    expect(button("Restart anyway").disabled).toBe(true)
  })

  it("turns Restart on when a later read fails", async () => {
    const fetchBlockers = vi.fn<FetchRestartBlockers>(() => answer(mock))
    const { button, note, poll } = await open(fetchBlockers)
    fetchBlockers.mockImplementation(() => Promise.reject(new Error("boom")))
    await poll()
    expect(note()).toBeUndefined()
    expect(button().disabled).toBe(false)
  })

  it("shows the fresh list, not the message, after a blocked refusal", async () => {
    const fetchBlockers = vi.fn<FetchRestartBlockers>(() => answer())
    const restart: PostRestart = () => {
      fetchBlockers.mockImplementation(() => answer(mock))
      return Promise.resolve({
        ...started,
        started: false,
        restarting: false,
        refused: true,
        reason: ReasonRestartBlocked,
        message: "restart is off while this work is running: Mock check: gx:epic/33",
      })
    }
    const { button, note, poll, queryByText } = await open(fetchBlockers, { restart })
    await act(async () => void fireEvent.click(button()))
    expect(note()).toBeTruthy()
    expect(queryByText(/^restart is off/)).toBeNull()
    fetchBlockers.mockImplementation(() => answer())
    await poll()
    expect(note()).toBeUndefined()
    expect(queryByText(/^restart is off/)).toBeNull()
    expect(button().disabled).toBe(false)
  })

  it("stops asking once the restart is under way", async () => {
    const fetchBlockers = vi.fn<FetchRestartBlockers>(() => answer())
    const { button, poll } = await open(fetchBlockers)
    await act(async () => void fireEvent.click(button()))
    fetchBlockers.mockClear()
    await poll()
    expect(fetchBlockers).not.toHaveBeenCalled()
  })
})
