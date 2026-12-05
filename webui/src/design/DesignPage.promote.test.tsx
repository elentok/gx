import { act, waitFor } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import type { FetchEpicDetail } from "../epic/detail"
import { writePageCache } from "../pageCache"
import { detailOf, render } from "./DesignPage.testutil"

type Answer = Awaited<ReturnType<FetchEpicDetail>>

const design: Answer = { kind: "ok", detail: detailOf() }
const notFound: Answer = { kind: "not-found" }
const initiative = (session?: string): Answer => ({
  kind: "ok",
  detail: detailOf({ kind: "loop", names_initiative: true, promote_session: session }),
})

// The page, with a detail fetch that answers whatever `answer` last said.
async function open(first: Answer | Error) {
  let current = first
  const epic = vi.fn<FetchEpicDetail>(async () => {
    if (current instanceof Error) throw current
    return current
  })
  const router = render([], [], "/d/gx:a", detailOf(), { epic })
  await waitFor(() => expect(epic).toHaveBeenCalled())
  await act(async () => {})
  const answer = async (next: Answer) => {
    current = next
    router.emit("gx:a", "ticket-changed", {})
    await act(async () => {})
  }
  return { router, answer }
}

const at = (router: ReturnType<typeof render>) => [
  router.state.location.pathname,
  router.state.historyAction,
]

describe("Design page after a promote", () => {
  afterEach(() => sessionStorage.clear())

  it("goes to the new session when the promote ends", async () => {
    const { router, answer } = await open(design)
    await answer(initiative("s1"))
    await waitFor(() => expect(at(router)).toEqual(["/agents/s1", "REPLACE"]))
  })

  it("goes to the Initiative when no session started", async () => {
    const { router, answer } = await open(design)
    await answer(initiative())
    await waitFor(() => expect(at(router)).toEqual(["/initiatives/gx:a", "REPLACE"]))
  })

  it("goes to the Initiative on a later visit", async () => {
    const { router } = await open(initiative("s1"))
    await waitFor(() => expect(at(router)).toEqual(["/initiatives/gx:a", "REPLACE"]))
  })

  it("does not count a cached Design detail as an open page", async () => {
    writePageCache("epic", detailOf(), "gx:a")
    const { router } = await open(initiative("s1"))
    await waitFor(() => expect(at(router)).toEqual(["/initiatives/gx:a", "REPLACE"]))
  })

  it("goes to the session after a not-found answer", async () => {
    const { router, answer } = await open(notFound)
    expect(router.state.location.pathname).toBe("/d/gx:a")
    await answer(initiative("s1"))
    await waitFor(() => expect(at(router)).toEqual(["/agents/s1", "REPLACE"]))
  })

  it.each([
    ["not-found", notFound],
    ["failed", new Error("down")],
  ])("stays on a %s detail", async (_, first) => {
    const { router } = await open(first)
    expect(router.state.location.pathname).toBe("/d/gx:a")
  })
})
