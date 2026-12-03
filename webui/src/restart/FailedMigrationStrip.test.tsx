import { ChakraProvider } from "@chakra-ui/react"
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { MemoryRouter, useLocation } from "react-router"
import { BLOCKED_LOGINS, OPEN_LOGINS } from "../claude/claudeTestKit"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { FixAgent } from "../epic/fixAgent"
import type { MigrationFailure, RetryMigrationResult, SessionInfo } from "../generated/server"
import { DetailPage } from "../page/DetailPage"
import { AppShell } from "../shell/AppShell"
import { renderThemed } from "../ui/render"
import { system } from "../ui/theme"
import { toaster } from "../ui/toaster"
import { FailedMigrationStrip } from "./FailedMigrationStrip"

afterEach(() => {
  cleanup()
  toaster.remove()
  vi.unstubAllGlobals()
})

const fail = (project: string, error: string): MigrationFailure => ({
  project,
  error,
  retry_command: "gx tickets migrate",
})

function setup(
  failures: MigrationFailure[],
  ui: (fix?: FixAgent) => React.ReactNode,
  fixAgent?: FixAgent,
  login?: string,
) {
  let state = {
    snapshot: {
      migration_failures: failures,
      seq: 1,
      claude_login: login ? { state: login } : undefined,
    },
    connected: true,
    refresh: () => {},
  } as unknown as ConnectionState
  const subs = new Set<() => void>()
  const conn = {
    getState: () => state,
    subscribe: (fn: () => void) => {
      subs.add(fn)
      return () => subs.delete(fn)
    },
    refresh: () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  const { rerender } = renderThemed(
    <ConnectionContext.Provider value={conn}>{ui(fixAgent)}</ConnectionContext.Provider>,
  )
  return {
    rerender: (node: React.ReactNode) =>
      rerender(
        <ChakraProvider value={system}>
          <ConnectionContext.Provider value={conn}>{node}</ConnectionContext.Provider>
        </ChakraProvider>,
      ),
    set: (next: MigrationFailure[]) =>
      act(() => {
        state = {
          ...state,
          snapshot: { ...state.snapshot!, migration_failures: next },
        } as ConnectionState
        for (const fn of subs) fn()
      }),
  }
}

test("two failures render two rows with name, error and retry command", () => {
  setup([fail("gx", "bad schema"), fail("web", "disk full")], (f) => (
    <FailedMigrationStrip fixAgent={f} />
  ))
  expect(screen.getByText("gx: Migration blocked")).toBeTruthy()
  expect(screen.getByText("bad schema")).toBeTruthy()
  expect(screen.getByText("web: Migration blocked")).toBeTruthy()
  expect(screen.getByText("disk full")).toBeTruthy()
  expect(screen.getAllByText("gx tickets migrate")).toHaveLength(2)
  expect(screen.getAllByRole("button", { name: "Fix agent" })).toHaveLength(2)
  expect(screen.getAllByRole("button", { name: "Retry migration" })).toHaveLength(2)
})

test("a failure is a paused strip with the error as its second paragraph and no close button", () => {
  setup([fail("gx", "bad schema")], (f) => <FailedMigrationStrip fixAgent={f} />)
  const row = screen.getByRole("status")
  expect(row.getAttribute("data-tone")).toBe("paused")
  expect(row.getAttribute("data-mock-part")).toBe("strip-migration")
  expect(row.querySelectorAll("p")[1]?.textContent).toBe("bad schema")
  expect(row.querySelector("code")?.textContent).toBe("gx tickets migrate")
  const retry = screen.getByRole("button", { name: "Retry migration" })
  expect(retry.closest("[data-mock-part]")?.getAttribute("data-mock-part")).toBe(
    "actions-migration",
  )
  expect(retry.getAttribute("data-emphasis")).toBe("secondary")
  expect(retry.getAttribute("data-tone")).toBe("paused")
  const fix = screen.getByRole("button", { name: "Fix agent" })
  expect(fix.getAttribute("data-emphasis")).toBe("main")
  expect(fix.getAttribute("data-tone")).toBe("paused")
  expect(screen.queryByRole("button", { name: "Close" })).toBeNull()
})

test("Retry migration posts the project of its row", async () => {
  const calls: unknown[] = []
  setup([fail("gx", "bad schema"), fail("web", "disk full")], () => (
    <FailedMigrationStrip
      retry={async (body) => {
        calls.push(body)
        return { started: true }
      }}
    />
  ))
  fireEvent.click(screen.getAllByRole("button", { name: "Retry migration" })[1])
  await waitFor(() => expect(calls).toEqual([{ project: "web" }]))
})

test("Retry migration is busy while the call runs and refuses a second click", async () => {
  let release: (r: RetryMigrationResult) => void = () => {}
  let n = 0
  setup([fail("gx", "bad schema")], () => (
    <FailedMigrationStrip
      retry={() => {
        n++
        return new Promise<RetryMigrationResult>((r) => (release = r))
      }}
    />
  ))
  const btn = screen.getByRole("button", { name: "Retry migration" })
  fireEvent.click(btn)
  await waitFor(() => expect((btn as HTMLButtonElement).disabled).toBe(true))
  fireEvent.click(btn)
  expect(n).toBe(1)
  await act(async () => release({ started: true }))
  await waitFor(() => expect((btn as HTMLButtonElement).disabled).toBe(false))
})

test("a retry refusal shows its message", async () => {
  setup([fail("gx", "bad schema")], () => (
    <FailedMigrationStrip
      retry={async () => ({
        started: false,
        refused: true,
        reason: "migrating",
        message: "project gx is migrating",
      })}
    />
  ))
  fireEvent.click(screen.getByRole("button", { name: "Retry migration" }))
  expect(await screen.findByText("project gx is migrating")).toBeTruthy()
})

const Where = () => <p data-testid="where">{useLocation().pathname}</p>
const inRouter = (f?: FixAgent) => (
  <MemoryRouter>
    <FailedMigrationStrip fixAgent={f} />
    <Where />
  </MemoryRouter>
)

test("Fix agent opens the dialog; Start posts the project, closes it and opens the agent's page", async () => {
  const calls: unknown[] = []
  setup([fail("gx", "bad schema")], inRouter, async (body) => {
    calls.push(body)
    return { remote_control: false, session: { id: "fix-gx" } as SessionInfo }
  })
  fireEvent.click(screen.getByRole("button", { name: "Fix agent" }))
  fireEvent.click(await screen.findByRole("button", { name: "Start gx agent" }))
  await waitFor(() => expect(screen.getByTestId("where").textContent).toBe("/agents/fix-gx"))
  expect(calls).toEqual([{ project: "gx" }])
  expect(screen.queryByRole("dialog")).toBeNull()
})

async function gatedStrip(login: string | undefined, harness = "claude") {
  vi.stubGlobal("fetch", async () => Response.json({ default: harness, projects: [] }))
  setup([fail("gx", "bad schema")], inRouter, undefined, login)
  await act(async () => {})
}
const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement

test.each(BLOCKED_LOGINS)(
  "%s disables Fix agent, with the reason and its fix, and keeps Retry migration",
  async (login, title, fix) => {
    await gatedStrip(login)
    expect(button("Fix agent").disabled).toBe(true)
    expect(screen.getByText(title)).toBeTruthy()
    expect(button(fix)).toBeTruthy()
    expect(button("Retry migration").disabled).toBe(false)
  },
)

test.each(OPEN_LOGINS)("a %s login leaves Fix agent enabled", async (login) => {
  await gatedStrip(login)
  expect(button("Fix agent").disabled).toBe(false)
})

test("a Codex project keeps Fix agent enabled while Claude is logged out", async () => {
  await gatedStrip("logged-out", "codex")
  await waitFor(() => expect(button("Fix agent").disabled).toBe(false))
  expect(screen.queryByText("Claude is logged out")).toBeNull()
})

test("a name-taken refusal keeps the dialog open with the reason", async () => {
  setup([fail("gx", "bad schema")], inRouter, async () => ({
    remote_control: false,
    refused: true,
    reason: "name-taken",
    message: "an agent is already fixing gx",
  }))
  fireEvent.click(screen.getByRole("button", { name: "Fix agent" }))
  fireEvent.click(await screen.findByRole("button", { name: "Start gx agent" }))
  expect(await screen.findByText("an agent is already fixing gx")).toBeTruthy()
  expect(screen.getByRole("dialog")).toBeTruthy()
  expect(screen.getByTestId("where").textContent).toBe("/")
})

test("a row disappears when the snapshot drops it", () => {
  const { set } = setup([fail("gx", "bad schema"), fail("web", "disk full")], () => (
    <FailedMigrationStrip />
  ))
  set([fail("web", "disk full")])
  expect(screen.queryByText("gx: Migration blocked")).toBeNull()
  expect(screen.getByText("web: Migration blocked")).toBeTruthy()
  set([])
  expect(screen.queryByText("web: Migration blocked")).toBeNull()
})

test("the page shell shows the strip on two different pages", () => {
  const page = (active: "epics" | "agents") => (
    <MemoryRouter>
      <AppShell fetchEpicList={async () => ({ epics: [], follow_ups: [] })}>
        <DetailPage title={{ kind: "Epics" }}>
          <p>{active} body</p>
        </DetailPage>
      </AppShell>
    </MemoryRouter>
  )
  const { rerender } = setup([fail("gx", "bad schema")], () => page("epics"))
  expect(screen.getByText("gx: Migration blocked")).toBeTruthy()
  rerender(page("agents"))
  expect(screen.getByText("epics body".replace("epics", "agents"))).toBeTruthy()
  expect(screen.getByText("gx: Migration blocked")).toBeTruthy()
})
