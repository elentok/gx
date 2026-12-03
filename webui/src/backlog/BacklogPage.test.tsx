import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { MemoryRouter } from "react-router"
import { afterEach, describe, expect, test, vi } from "vitest"
import {
  BLOCKED_LOGINS,
  claudeDefaults,
  codexDefaults,
  loginConnection,
  OPEN_LOGINS,
} from "../claude/claudeTestKit"
import type { BacklogList } from "../generated/server"
import { renderThemed } from "../ui/render"
import type { PostStartDesign } from "./backlog"
import { BacklogPage } from "./BacklogPage"

afterEach(cleanup)

const list = async (): Promise<BacklogList> => ({
  projects: [
    {
      project: "gx",
      workspaces: [],
      epics: [
        {
          address: "gx:ideas",
          name: "ideas",
          open: 2,
          unfinished: { map: "gx:ideas-map" },
        } as BacklogList["projects"][number]["epics"][number],
        { address: "gx:later", name: "later", open: 1 },
      ],
    },
  ],
})

async function renderBacklog(login: Parameters<typeof loginConnection>[0], read = claudeDefaults) {
  const conn = loginConnection(login)
  const start = vi.fn<PostStartDesign>(async () => ({}))
  renderThemed(
    <conn.wrapper>
      <MemoryRouter>
        <BacklogPage fetchList={list} start={start} fetchDefaults={read} />
      </MemoryRouter>
    </conn.wrapper>,
  )
  await screen.findByRole("region", { name: "gx" })
  await act(async () => {})
  return { conn, start }
}

const buttons = (name: string) => screen.getAllByRole("button", { name }) as HTMLButtonElement[]
const disabled = (name: string) => buttons(name).map((b) => b.disabled)

const openDialog = async () => {
  fireEvent.click(buttons("Start Design")[0])
  const dialog = screen.getByRole("dialog")
  await act(async () => {})
  return {
    dialog: within(dialog),
    start: () => within(dialog).getByRole("button", { name: "Start" }) as HTMLButtonElement,
    submit: () => act(async () => void fireEvent.submit(dialog.querySelector("form")!)),
  }
}

describe("the Claude login and the backlog starts", () => {
  test.each(BLOCKED_LOGINS)(
    "%s disables Start Design, with one reason and fix per project",
    async (login, title, fix) => {
      await renderBacklog(login)
      expect(disabled("Start Design")).toEqual([true, true])
      expect(screen.getAllByText(title)).toHaveLength(1)
      expect(buttons(fix)).toHaveLength(1)
      expect(disabled("Finish move")).toEqual([false])
    },
  )

  test.each(OPEN_LOGINS)("a %s login leaves Start Design enabled", async (login) => {
    await renderBacklog(login)
    expect(disabled("Start Design")).toEqual([false, false])
    const { start } = await openDialog()
    expect(start().disabled).toBe(false)
  })

  test("a Codex project leaves Start Design and the dialog enabled", async () => {
    await renderBacklog("logged-out", codexDefaults)
    expect(disabled("Start Design")).toEqual([false, false])
    const { start } = await openDialog()
    expect(start().disabled).toBe(false)
    expect(screen.queryByText("Claude is logged out")).toBeNull()
  })

  test.each(BLOCKED_LOGINS)(
    "%s while the dialog is open disables it and submit starts nothing",
    async (login, title, fix) => {
      const { conn, start } = await renderBacklog("logged-in")
      const open = await openDialog()
      conn.set(login)
      await act(async () => {})
      expect(open.start().disabled).toBe(true)
      expect(open.dialog.getByText(title)).toBeTruthy()
      expect(open.dialog.getByRole("button", { name: fix })).toBeTruthy()
      await open.submit()
      expect(start).not.toHaveBeenCalled()
    },
  )
})
