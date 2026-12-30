import { act } from "@testing-library/react"
import { vi } from "vitest"
import type { DevBuildStatus, RestartCheckReport, RestartResult } from "../generated/server"
import { ConnectionContext, type Connection } from "../connection"
import { renderThemed } from "../ui/render"
import { RestartDialog } from "./RestartDialog"

export const report = (over: Partial<RestartCheckReport> = {}): RestartCheckReport => ({
  status: "ok",
  binary: "/bin/gx",
  running_version: "v1",
  new_version: "v2",
  config: { ok: true },
  projects: [],
  agents: 0,
  instance: "i1",
  restart_log: "/state/restart.log",
  ...over,
})

export const build = (over: Partial<DevBuildStatus> = {}): DevBuildStatus => ({
  state: "idle",
  checkout: "/dev/checkout",
  ...over,
})

export const noBuild = () => Promise.resolve(build({ checkout: undefined }))
export const buildStarted = () => Promise.resolve({ refused: false })
export const noBlockers = () => Promise.resolve({ blockers: [] })

export const started: RestartResult = {
  started: true,
  refused: false,
  restarting: true,
  restart_log: "/state/restart.log",
}

/** A connection a test drives: its snapshot's Dev checkout, events and stream count. */
export function fakeConnection(checkout?: string) {
  let state = {
    streams: 1,
    snapshot: { dev: { state: "off", has_checkout: !!checkout, checkout } },
  }
  const subscribers = new Set<() => void>()
  const listeners = new Set<Parameters<Connection["onEvent"]>[0]>()
  const conn = {
    getState: () => state,
    subscribe: (l: () => void) => {
      subscribers.add(l)
      return () => subscribers.delete(l)
    },
    onEvent: (l: Parameters<Connection["onEvent"]>[0]) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
  } as unknown as Connection
  return {
    conn,
    emit: (type: string) =>
      act(async () => {
        for (const l of listeners) l(undefined, type, {})
      }),
    reopenStream: () =>
      act(async () => {
        state = { ...state, streams: state.streams + 1 }
        for (const l of subscribers) l()
      }),
  }
}

/** Opens the dialog with a Dev checkout, on a connection the test drives. */
export function openCard(
  props: Partial<Parameters<typeof RestartDialog>[0]> = {},
  connection = fakeConnection(),
) {
  const ui = renderThemed(
    <ConnectionContext.Provider value={connection.conn}>
      <RestartDialog
        check={() => Promise.resolve(report())}
        fetchBlockers={noBlockers}
        restart={() => Promise.resolve(started)}
        fetchBuild={() => Promise.resolve(build())}
        startBuild={buildStarted}
        reload={vi.fn()}
        onClose={vi.fn()}
        {...props}
      />
    </ConnectionContext.Provider>,
  )
  const buildButton = () => ui.getByRole("button", { name: "Build" }) as HTMLButtonElement
  return { ...ui, ...connection, buildButton }
}

export const pending = <T,>() => new Promise<T>(() => {})

export function deferred<T>() {
  let resolve!: (v: T) => void
  let reject!: (e: Error) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}
