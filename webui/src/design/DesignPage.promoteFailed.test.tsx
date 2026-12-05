import { fireEvent, screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"
import { FailureKindEnded, type SessionInfo } from "../generated/server"
import { detailOf, render, roundChat, session, stepsAt } from "./DesignPage.testutil"

const ended = session("a", {
  status: { state: "exited" },
  failure: { kind: FailureKindEnded, label: "Session ended" },
})

// The page with an unfinished promote of `address` in the snapshot.
async function open(sessions: SessionInfo[], address = "gx:a", step = 1) {
  const detail = detailOf({ steps: stepsAt(step), deletable: true })
  const router = render([], sessions, "/d/gx:a", detail, roundChat(null))
  router.setSnapshot({
    sessions,
    unfinished_promotes: [{ address, error: "disk full", copy_path: "/c" }],
  })
  await screen.findByRole("region", { name: "Progress" })
}

const button = (name: string) => screen.queryByRole("button", { name })
const openMenu = async () => {
  fireEvent.click(screen.getByRole("button", { name: "More actions" }))
  await screen.findByRole("menu")
}
const newSessionItem = () => screen.queryByRole("menuitem", { name: /New session/ })
const deleteItem = () => screen.queryByRole("menuitem", { name: /Delete design/ })

describe("Design page with an unfinished promote", () => {
  it("offers no start or delete without a session", async () => {
    await open([])
    expect(button("Start design session")).toBeNull()
    await openMenu()
    expect(deleteItem()).toBeNull()
  })

  it("offers delete for another address's promote", async () => {
    await open([], "gx:other")
    await openMenu()
    expect(deleteItem()).toBeTruthy()
  })

  it("offers no Restore or New session for an ended session", async () => {
    await open([ended])
    await screen.findByText("Session ended")
    expect(button("Restore")).toBeNull()
    expect(button("New session")).toBeNull()
    await openMenu()
    expect(newSessionItem()).toBeNull()
  })

  it("offers no Continue for a resumable session", async () => {
    await open([session("a", { status: { state: "exited" } })], "gx:a", 5)
    expect(button("Continue")).toBeNull()
  })

  it("leaves the controls for another address's promote", async () => {
    await open([ended], "gx:other")
    await screen.findByText("Session ended")
    expect(button("Restore")).toBeTruthy()
    expect(button("New session")).toBeTruthy()
    await openMenu()
    expect(newSessionItem()).toBeTruthy()
  })
})
