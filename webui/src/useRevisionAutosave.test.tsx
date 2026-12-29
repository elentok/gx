import { act, renderHook } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { type DocOutcome, useRevisionAutosave } from "./useRevisionAutosave"

type Doc = { revision: number; text: string }

const ok = (revision: number, text = ""): DocOutcome<Doc> => ({
  kind: "ok",
  draft: { revision, text },
})

function mount() {
  const save = vi.fn(async (_value: string, _saved: string, revision: number) => ok(revision + 1))
  const read = vi.fn(async () => ({ ...ok(7, "theirs"), value: "theirs" }))
  const view = renderHook(() =>
    useRevisionAutosave<string, Doc>({
      initial: { value: "a", revision: 1 },
      save,
      read,
      same: (a, b) => a === b,
    }),
  )
  const edit = (text: string) => act(() => view.result.current.edit(() => text))
  return { ...view, save, read, edit }
}

const wait = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)))

describe("useRevisionAutosave", () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it("saves 800 ms after an edit, with the current revision", async () => {
    const { save, edit, result } = mount()

    edit("b")
    await wait(799)
    expect(save).not.toHaveBeenCalled()
    await wait(1)
    expect(save).toHaveBeenLastCalledWith("b", "a", 1)
    expect(result.current.status).toBe("saved")

    edit("c")
    await wait(800)
    expect(save).toHaveBeenLastCalledWith("c", "b", 2)
  })

  it("saves nothing for an unchanged value", async () => {
    const { save, edit } = mount()

    edit("b")
    await wait(800)
    edit("b")
    await wait(800)

    expect(save).toHaveBeenCalledTimes(1)
  })

  it("retries a failed save every 5 s until one works", async () => {
    const { save, edit, result } = mount()
    save.mockRejectedValueOnce(new Error("offline")).mockRejectedValueOnce(new Error("offline"))

    edit("b")
    await wait(800)
    expect(result.current.status).toBe("unsaved")
    await wait(4999)
    expect(save).toHaveBeenCalledTimes(1)
    await wait(1)
    expect(save).toHaveBeenCalledTimes(2)
    await wait(5000)
    expect(save).toHaveBeenCalledTimes(3)
    expect(result.current.status).toBe("saved")
    await wait(5000)
    expect(save).toHaveBeenCalledTimes(3)
  })

  it("raises the banner on a stale revision and saves nothing more", async () => {
    const { save, edit, result, unmount } = mount()
    save.mockResolvedValueOnce({ kind: "conflict" })

    edit("b")
    await wait(800)
    expect(result.current.banner).toBe(true)

    edit("c")
    await wait(5000)
    await act(async () => void window.dispatchEvent(new Event("pagehide")))
    await act(async () => unmount())
    expect(save).toHaveBeenCalledTimes(1)
  })

  it("saves over the server's revision on Keep mine", async () => {
    const { save, edit, result } = mount()
    save.mockResolvedValueOnce({ kind: "conflict" })
    edit("mine")
    await wait(800)

    await act(() => result.current.bannerActions.keepMine())

    expect(save).toHaveBeenLastCalledWith("mine", "a", 7)
    expect(result.current.banner).toBe(false)
    expect(result.current.value).toBe("mine")
  })

  it("takes the server's value on Load theirs, with status restored", async () => {
    const { save, edit, result } = mount()
    save.mockResolvedValueOnce({ kind: "conflict" })
    edit("mine")
    await wait(800)

    await act(() => result.current.bannerActions.loadTheirs())

    expect(result.current.value).toBe("theirs")
    expect(result.current.status).toBe("restored")
    expect(result.current.banner).toBe(false)
    await wait(5000)
    expect(save).toHaveBeenCalledTimes(1)
  })

  it.each([
    ["pagehide", () => void window.dispatchEvent(new Event("pagehide"))],
    ["unmount", (unmount: () => void) => unmount()],
  ])("flushes an unsent edit on %s", async (_name, leave) => {
    const { save, edit, unmount } = mount()

    edit("b")
    await act(async () => leave(unmount))

    expect(save).toHaveBeenCalledWith("b", "a", 1)
  })
})
