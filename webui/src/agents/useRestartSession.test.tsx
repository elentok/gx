import { renderHook } from "@testing-library/react"
import type { ReactNode } from "react"
import { MemoryRouter, useLocation } from "react-router"
import { expect, test, vi } from "vitest"
import type { SessionInfo } from "../generated/server"
import type { CreateSession } from "./newSession"
import { useRestartSession } from "./useRestartSession"

const crashed = {
  id: "s-1",
  project: "p",
  dir: "/work/p",
  harness: "codex",
  name: "Upload retry",
} as SessionInfo

const setup = (create: CreateSession) =>
  renderHook(() => ({ restart: useRestartSession(create), at: useLocation().pathname }), {
    wrapper: ({ children }: { children: ReactNode }) => <MemoryRouter>{children}</MemoryRouter>,
  })

test("Restart creates a session in the same dir with the same harness and name, then opens it", async () => {
  const create = vi.fn<CreateSession>(async () => ({ session: { id: "s-2" } as SessionInfo }))
  const { result } = setup(create)
  await result.current.restart(crashed)
  expect(create).toHaveBeenCalledWith({
    project: "p",
    dir: "/work/p",
    harness: "codex",
    name: "Upload retry",
  })
  await vi.waitFor(() => expect(result.current.at).toBe("/agents/s-2"))
})

test("a refused Restart stays on the page", async () => {
  const create = vi.fn<CreateSession>(async () => ({ refused: true, message: "no" }))
  const { result } = setup(create)
  await result.current.restart(crashed)
  expect(result.current.at).toBe("/")
})
