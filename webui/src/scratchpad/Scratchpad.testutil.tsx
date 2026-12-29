import { createMemoryRouter, RouterProvider } from "react-router"
import { vi } from "vitest"
import {
  ConnectionContext,
  type Connection,
  type ConnectionState,
  type EventListener,
} from "../connection"
import type { Scratchpad } from "../generated/ops"
import { AppShell } from "../shell/AppShell"
import { renderThemed } from "../ui/render"
import { CoarsePointerContext, DeviceContext, type Device } from "../useWide"
import type { ScratchpadClient } from "./client"

const listeners = new Set<EventListener>()

/** An event from the server, or the connection's own resync, to every listener. */
export function emit(type: string) {
  for (const l of listeners) l("", type, {})
}

/** A server note in memory; each call is a spy. */
export function fakeScratchpad(text = "") {
  let pad: Scratchpad = { text, revision: 0 }
  return {
    /** Another device saves. */
    elsewhere: (next: string) => {
      pad = { text: next, revision: pad.revision + 1 }
    },
    read: vi.fn<ScratchpadClient["read"]>(async () => ({ kind: "ok", draft: pad })),
    save: vi.fn<ScratchpadClient["save"]>(async (body) => {
      pad = { text: body.text, revision: body.revision + 1 }
      return { kind: "ok", draft: pad }
    }),
  }
}

export function renderShell(
  scratchpad: ScratchpadClient,
  device: Device = "desktop",
  snapshot: object = {},
  /** Forces the primary pointer; unset leaves it to matchMedia. */
  coarse?: boolean,
) {
  const state = {
    snapshot: { needs_you_total: 0, build: "v1.2.3", ...snapshot },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: (l: EventListener) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
  } as unknown as Connection
  const router = createMemoryRouter(
    [
      {
        element: <AppShell scratchpad={scratchpad} />,
        children: [
          { path: "/", element: <p>first page</p> },
          { path: "/other", element: <p>other page</p> },
        ],
      },
    ],
    { initialEntries: ["/"] },
  )
  renderThemed(
    <DeviceContext.Provider value={device}>
      <CoarsePointerContext.Provider value={coarse}>
        <ConnectionContext.Provider value={conn}>
          <RouterProvider router={router} />
        </ConnectionContext.Provider>
      </CoarsePointerContext.Provider>
    </DeviceContext.Provider>,
  )
  return router
}
