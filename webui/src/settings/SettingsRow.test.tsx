import { EditorView } from "@codemirror/view"
import { getCM, Vim } from "@replit/codemirror-vim"
import { act, fireEvent, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { SettingsEntry, SettingsWriteResult } from "../generated/server"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { renderThemed } from "../ui/render"
import { expectViEditor, findLargeEditor, viConnection } from "../ui/expandable-text/testing"
import { setViMode } from "../vimode"
import { WideContext } from "../useWide"
import { deferred } from "../restart/restart.testutil"
import { DevFrontendRow } from "./DevFrontendRow"
import { SettingsRow } from "./SettingsRow"

const entry = (over: Partial<SettingsEntry>): SettingsEntry => ({
  key: "execution-queue.max-agents",
  path: ["execution-queue", "max-agents"],
  type: "number",
  section: "Execution queue",
  category: "Ralph loop",
  group: "Agent limits",
  description: "Live agents.",
  set: false,
  ...over,
})

const setup = (e: SettingsEntry, result: SettingsWriteResult = {}, pendingRestart = false) => {
  const onWrite = vi.fn(async () => result)
  const view = renderThemed(
    <SettingsRow entry={e} pendingRestart={pendingRestart} onWrite={onWrite} />,
  )
  return { ...view, onWrite }
}

const flush = () => act(async () => {})

describe("SettingsRow", () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it("a bool switch sends a set change at once", async () => {
    const { getByRole, onWrite } = setup(entry({ type: "bool", default: false }))
    fireEvent.click(getByRole("switch"))
    await flush()
    expect(onWrite).toHaveBeenCalledWith([{ key: "execution-queue.max-agents", value: true }])
  })

  it("a number saves the draft as a number; Save is disabled until it differs", async () => {
    const { getByRole, onWrite } = setup(entry({ set: true, value: 6, default: 4 }))
    const save = getByRole("button", { name: "Save" }) as HTMLButtonElement
    expect(save.disabled).toBe(true)
    fireEvent.change(getByRole("textbox"), { target: { value: "8" } })
    expect(save.disabled).toBe(false)
    fireEvent.click(save)
    await flush()
    expect(onWrite).toHaveBeenCalledWith([{ key: "execution-queue.max-agents", value: 8 }])
  })

  it("Cancel restores the saved value", () => {
    const { getByRole } = setup(entry({ type: "string", set: true, value: "a" }))
    const input = getByRole("textbox") as HTMLInputElement
    fireEvent.change(input, { target: { value: "b" } })
    fireEvent.click(getByRole("button", { name: "Cancel" }))
    expect(input.value).toBe("a")
  })

  it("Enter saves the draft and Escape restores the saved value", async () => {
    const { getByRole, onWrite } = setup(entry({ type: "string", set: true, value: "a" }))
    const input = getByRole("textbox") as HTMLInputElement
    fireEvent.change(input, { target: { value: "b" } })
    fireEvent.keyDown(input, { key: "Escape" })
    expect(input.value).toBe("a")
    fireEvent.change(input, { target: { value: "c" } })
    fireEvent.keyDown(input, { key: "Enter" })
    await flush()
    expect(onWrite).toHaveBeenCalledTimes(1)
    expect(onWrite).toHaveBeenCalledWith([{ key: "execution-queue.max-agents", value: "c" }])
  })

  it("shows a unit hint beside duration and size fields", () => {
    expect(setup(entry({ type: "duration" })).getByText("e.g. 30s, 5m, 2h")).toBeTruthy()
    expect(setup(entry({ type: "size" })).getByText("e.g. 50G")).toBeTruthy()
  })

  it("shows the allowed range beside a number with a maximum only", () => {
    expect(setup(entry({ min: 1, max: 98 })).getByText("1 to 98")).toBeTruthy()
    const plain = setup(entry({ min: 1 }))
    expect(within(plain.container).queryByText(/1 to|at most/)).toBeNull()
  })

  it("an enum segment click sends that option", async () => {
    const { getByRole, onWrite } = setup(entry({ type: "enum", enum: ["a", "b"], default: "a" }))
    fireEvent.click(getByRole("button", { name: "b" }))
    await flush()
    expect(onWrite).toHaveBeenCalledWith([{ key: "execution-queue.max-agents", value: "b" }])
  })

  it("shows the dot and Reset link only for a key in the file; Reset sends a remove", async () => {
    const unset = setup(entry({ default: 4 }))
    expect(unset.queryByTitle("Changed from default")).toBeNull()
    expect(unset.queryByText(/Reset to default/)).toBeNull()
    unset.unmount()
    const { getByText, getByTitle, onWrite } = setup(entry({ set: true, value: 6, default: 4 }))
    expect(getByTitle("Changed from default")).toBeTruthy()
    fireEvent.click(getByText("Reset to default (4)"))
    await flush()
    expect(onWrite).toHaveBeenCalledWith([{ key: "execution-queue.max-agents", remove: true }])
  })

  it("shows Saved, then removes it after about two seconds", async () => {
    const { getByRole, queryByText } = setup(entry({ type: "bool" }))
    fireEvent.click(getByRole("switch"))
    await flush()
    expect(queryByText("Saved")).toBeTruthy()
    await act(async () => {
      vi.advanceTimersByTime(2100)
    })
    expect(queryByText("Saved")).toBeNull()
  })

  it("a refused save keeps the draft, marks the field and shows the reason", async () => {
    const { getByRole, getByText, queryByText } = setup(entry({ set: true, value: 6 }), {
      refused: true,
      keys: ["execution-queue.max-agents"],
      reason: "must be at least 1",
    })
    const input = getByRole("textbox") as HTMLInputElement
    fireEvent.change(input, { target: { value: "0" } })
    fireEvent.click(getByRole("button", { name: "Save" }))
    await flush()
    expect(input.value).toBe("0")
    expect(input.getAttribute("aria-invalid")).toBe("true")
    expect(getByText("Not saved: must be at least 1")).toBeTruthy()
    expect(queryByText("Saved")).toBeNull()
  })

  it("a draft typed while a write is pending stays", async () => {
    const write = deferred<SettingsWriteResult>()
    const { getByRole } = renderThemed(
      <SettingsRow
        entry={entry({ type: "string", set: true, value: "a" })}
        pendingRestart={false}
        onWrite={() => write.promise}
      />,
    )
    const input = getByRole("textbox") as HTMLInputElement
    fireEvent.change(input, { target: { value: "b" } })
    fireEvent.click(getByRole("button", { name: "Save" }))
    fireEvent.change(input, { target: { value: "c" } })
    await act(async () => write.resolve({}))
    expect(input.value).toBe("c")
  })

  describe("default harness row", () => {
    const harness = (over: Partial<SettingsEntry> = {}) =>
      entry({
        key: "agents.default-harness",
        path: ["agents", "default-harness"],
        type: "enum",
        enum: ["claude", "codex"],
        default: "claude",
        value: "claude",
        ...over,
      })

    it("shows the server's switch notice after the write", async () => {
      const notice = "Codex is now the default. 2 waiting and 1 running agents keep Claude."
      const { getByRole, getByText, onWrite } = setup(harness(), { notices: [notice] })
      fireEvent.click(getByRole("button", { name: "codex" }))
      await flush()
      expect(onWrite).toHaveBeenCalledWith([{ key: "agents.default-harness", value: "codex" }])
      expect(getByText(notice)).toBeTruthy()
    })

    it("a PATH refusal shows Not saved and keeps the previous value", async () => {
      const { getByRole, getByText, queryByText } = setup(harness(), {
        refused: true,
        keys: ["agents.default-harness"],
        reason: "codex is not on PATH",
      })
      fireEvent.click(getByRole("button", { name: "codex" }))
      await flush()
      expect(getByText("Not saved: codex is not on PATH")).toBeTruthy()
      expect(queryByText("Saved")).toBeNull()
      expect(getByRole("button", { name: "claude" }).getAttribute("aria-pressed")).toBe("true")
    })

    it("a project's override row writes agents.default-harness", async () => {
      const view = renderThemed(
        <SettingsRow
          entry={harness({ global_key: "agents.default-harness", global_value: "claude" })}
          pendingRestart={false}
          onWrite={vi.fn(async () => ({}))}
          project="gx"
        />,
      )
      expect(view.getByText("Override for gx")).toBeTruthy()
    })
  })

  it("does not mark a field that a multi-key refusal does not name", async () => {
    const { getByRole, queryByText } = setup(entry({}), {
      refused: true,
      keys: ["other.key"],
      reason: "bad",
    })
    fireEvent.change(getByRole("textbox"), { target: { value: "3" } })
    fireEvent.click(getByRole("button", { name: "Save" }))
    await flush()
    expect(queryByText(/Not saved/)).toBeNull()
  })

  it("marks a startup-only key Needs restart, and Restart needed to apply once pending", () => {
    const idle = setup(entry({ restart: true }))
    expect(idle.getByText("Needs restart")).toBeTruthy()
    idle.unmount()
    expect(
      setup(entry({ restart: true }), {}, true).getByText("Restart needed to apply"),
    ).toBeTruthy()
  })

  it("says Restart needed to apply after a save the server reports as pending", async () => {
    const { getByRole, getByText } = setup(entry({ restart: true, type: "string" }), {
      restart_needed: ["execution-queue.max-agents"],
    })
    fireEvent.change(getByRole("textbox"), { target: { value: "x" } })
    fireEvent.click(getByRole("button", { name: "Save" }))
    await flush()
    expect(getByText("Restart needed to apply")).toBeTruthy()
  })

  describe("lists", () => {
    const listEntry = (over: Partial<SettingsEntry>) =>
      entry({
        key: "agents.claude-args",
        type: "string-list",
        set: true,
        value: ["A=1", "B=2"],
        ...over,
      })

    it("add and remove send the whole list", async () => {
      const { getByRole, onWrite } = setup(listEntry({}))
      fireEvent.change(getByRole("textbox"), { target: { value: "C=3" } })
      fireEvent.click(getByRole("button", { name: "Add" }))
      await flush()
      expect(onWrite).toHaveBeenLastCalledWith([
        { key: "agents.claude-args", value: ["A=1", "B=2", "C=3"] },
      ])
      fireEvent.click(getByRole("button", { name: "Remove A=1" }))
      await flush()
      expect(onWrite).toHaveBeenLastCalledWith([{ key: "agents.claude-args", value: ["B=2"] }])
    })

    it("a number list refuses abc before the write and accepts 90", async () => {
      const { getByRole, getByText, onWrite } = setup(
        listEntry({ key: "budget.notification-thresholds", type: "number-list", value: [50] }),
      )
      fireEvent.change(getByRole("textbox"), { target: { value: "abc" } })
      fireEvent.click(getByRole("button", { name: "Add" }))
      await flush()
      expect(getByText('"abc" is not a number')).toBeTruthy()
      expect(onWrite).not.toHaveBeenCalled()
      fireEvent.change(getByRole("textbox"), { target: { value: "90" } })
      fireEvent.click(getByRole("button", { name: "Add" }))
      await flush()
      expect(onWrite).toHaveBeenCalledWith([
        { key: "budget.notification-thresholds", value: [50, 90] },
      ])
    })

    it("an empty set list shows as empty and removing the last tag sends []", async () => {
      const { getByRole, onWrite } = setup(listEntry({ value: ["x"] }))
      fireEvent.click(getByRole("button", { name: "Remove x" }))
      await flush()
      expect(onWrite).toHaveBeenCalledWith([{ key: "agents.claude-args", value: [] }])
    })

    it("an empty set list is an empty tag list with its dot and a Reset", () => {
      const { getByText, getByTitle, getByRole } = setup(listEntry({ value: [], default: ["a"] }))
      expect(getByText("Empty list")).toBeTruthy()
      expect(getByTitle("Changed from default")).toBeTruthy()
      expect(getByRole("button", { name: /Reset to default/ })).toBeTruthy()
    })
  })

  describe("secrets", () => {
    const secret = (set: boolean) =>
      entry({ key: "notifications.telegram.bot-token", type: "secret", set })

    it("shows Set or Not set", () => {
      expect(setup(secret(true)).getByText("Set")).toBeTruthy()
      expect(setup(secret(false)).getByText("Not set")).toBeTruthy()
    })

    it("Replace sends the new value and the token never reaches the DOM", async () => {
      const { getByRole, getByLabelText, onWrite, container } = setup(secret(true))
      fireEvent.click(getByRole("button", { name: "Replace" }))
      fireEvent.change(getByLabelText(/New/), { target: { value: "tok-123" } })
      fireEvent.click(getByRole("button", { name: "Save" }))
      await flush()
      expect(onWrite).toHaveBeenCalledWith([
        { key: "notifications.telegram.bot-token", value: "tok-123" },
      ])
      expect(container.innerHTML).not.toContain("tok-123")
    })

    it("Clear sends a remove", async () => {
      const { getByRole, onWrite } = setup(secret(true))
      fireEvent.click(getByRole("button", { name: "Clear" }))
      await flush()
      expect(onWrite).toHaveBeenCalledWith([
        { key: "notifications.telegram.bot-token", remove: true },
      ])
    })

    it("a chat id string row shows in full", () => {
      const { getByRole } = setup(
        entry({
          key: "notifications.telegram.chat-id",
          type: "string",
          set: true,
          value: "-1001234567890",
        }),
      )
      expect((getByRole("textbox") as HTMLInputElement).value).toBe("-1001234567890")
    })
  })

  describe("server.web.dev-frontend", () => {
    const REASON = "Off: gx has no Dev checkout. Set the Dev checkout path below."
    const devRow = entry({ key: "server.web.dev-frontend", type: "bool", default: false })
    const withDev = (has_checkout: boolean) => {
      const state = {
        snapshot: { dev: { state: "off", has_checkout } },
      } as unknown as ConnectionState
      const conn = { getState: () => state, subscribe: () => () => {} } as unknown as Connection
      const onWrite = vi.fn(async () => ({}) as SettingsWriteResult)
      const view = renderThemed(
        <ConnectionContext.Provider value={conn}>
          <DevFrontendRow entry={devRow} pendingRestart={false} onWrite={onWrite} />
        </ConnectionContext.Provider>,
      )
      return { ...view, onWrite }
    }

    it("is a disabled switch with the reason line while there is no Dev checkout", () => {
      const v = withDev(false)
      expect((v.getByRole("switch") as HTMLButtonElement).disabled).toBe(true)
      expect(v.getByText(REASON)).toBeTruthy()
    })

    it("is an enabled switch without the reason line with a Dev checkout, and a toggle writes with no dialog", async () => {
      const v = withDev(true)
      expect((v.getByRole("switch") as HTMLButtonElement).disabled).toBe(false)
      expect(v.queryByText(REASON)).toBeNull()
      fireEvent.click(v.getByRole("switch"))
      await flush()
      expect(v.queryByRole("dialog")).toBeNull()
      expect(v.onWrite).toHaveBeenCalledWith([{ key: "server.web.dev-frontend", value: true }])
    })
  })

  describe("risky keys", () => {
    const risky = (over: Partial<SettingsEntry>) =>
      entry({
        risky: true,
        risky_off_only: over.key === "server.web.totp" || over.key === "server.web.strict-tls",
        confirm_text: "This is risky.",
        ...over,
      })
    const cases: [
      string,
      Partial<SettingsEntry>,
      (v: ReturnType<typeof setup>) => void,
      unknown,
    ][] = [
      [
        "server.web.listen",
        { type: "string", default: "a" },
        (v) => fireEvent.change(v.getByRole("textbox"), { target: { value: "b" } }),
        "b",
      ],
      [
        "ticket-store.path",
        { type: "string", default: "a" },
        (v) => fireEvent.change(v.getByRole("textbox"), { target: { value: "b" } }),
        "b",
      ],
      [
        "test.risky-bool",
        { type: "bool", default: false },
        (v) => fireEvent.click(v.getByRole("switch")),
        true,
      ],
      [
        "server.web.totp",
        { type: "bool", default: true, set: true, value: true },
        (v) => fireEvent.click(v.getByRole("switch")),
        false,
      ],
      [
        "server.web.strict-tls",
        { type: "bool", default: true, set: true, value: true },
        (v) => fireEvent.click(v.getByRole("switch")),
        false,
      ],
      [
        "server.web.allowed-hosts",
        { type: "string-list", default: [] },
        (v) => {
          fireEvent.change(v.getByRole("textbox"), { target: { value: "h" } })
          fireEvent.click(v.getByRole("button", { name: "Add" }))
        },
        ["h"],
      ],
    ]

    it.each(cases)(
      "%s asks before writing; Cancel writes nothing, Change it writes",
      async (key, over, act1, value) => {
        const v = setup(risky({ key, ...over }))
        act1(v)
        if (over.type === "string") fireEvent.click(v.getByRole("button", { name: "Save" }))
        await flush()
        expect(v.getByRole("dialog")).toBeTruthy()
        expect(v.onWrite).not.toHaveBeenCalled()
        fireEvent.click(within(v.getByRole("dialog")).getByRole("button", { name: "Cancel" }))
        await flush()
        expect(v.queryByRole("dialog")).toBeNull()
        expect(v.onWrite).not.toHaveBeenCalled()

        act1(v)
        if (over.type === "string") fireEvent.click(v.getByRole("button", { name: "Save" }))
        await flush()
        fireEvent.click(v.getByRole("button", { name: "Change it" }))
        await flush()
        expect(v.onWrite).toHaveBeenCalledWith([{ key, value }])
        expect(v.queryByRole("dialog")).toBeNull()
      },
    )

    it("a risky row carries a Careful chip and a plain row does not", () => {
      const v = setup(risky({ key: "server.web.listen", type: "string", default: "a" }))
      expect(v.getByText("Careful")).toBeTruthy()
      v.unmount()
      const plain = setup(entry({ key: "server.log-retention", type: "string", default: "a" }))
      expect(plain.queryByText("Careful")).toBeNull()
    })

    it("turning the one-time code on needs no dialog", async () => {
      const v = setup(
        risky({ key: "server.web.totp", type: "bool", default: true, set: true, value: false }),
      )
      fireEvent.click(v.getByRole("switch"))
      await flush()
      expect(v.queryByRole("dialog")).toBeNull()
      expect(v.onWrite).toHaveBeenCalledWith([{ key: "server.web.totp", value: true }])
    })

    it("turning strict HTTPS on needs no dialog", async () => {
      const v = setup(
        risky({
          key: "server.web.strict-tls",
          type: "bool",
          default: true,
          set: true,
          value: false,
        }),
      )
      fireEvent.click(v.getByRole("switch"))
      await flush()
      expect(v.queryByRole("dialog")).toBeNull()
      expect(v.onWrite).toHaveBeenCalledWith([{ key: "server.web.strict-tls", value: true }])
    })

    it("shows the entry's confirm text, including that old ticket data is not moved", async () => {
      const text = "Your existing tickets are not moved."
      const v = setup(risky({ key: "ticket-store.path", type: "string", confirm_text: text }))
      fireEvent.change(v.getByRole("textbox"), { target: { value: "/new" } })
      fireEvent.click(v.getByRole("button", { name: "Save" }))
      await flush()
      expect(v.getByRole("dialog").textContent).toContain("not moved")
    })
  })

  describe("in a project", () => {
    const inProject = (e: SettingsEntry) => {
      const onWrite = vi.fn(async () => ({}) as SettingsWriteResult)
      const view = renderThemed(
        <SettingsRow entry={e} pendingRestart={false} onWrite={onWrite} project="gx" />,
      )
      return { ...view, onWrite }
    }
    const inherits = (v: { container: HTMLElement }) =>
      v.container.querySelector("[data-mock-part^=inherits-global]")?.textContent

    it("starts directory additions with an empty list and saves new directories", async () => {
      const view = inProject(
        entry({
          key: "agents.writable-directories",
          type: "string-list",
          override: "add",
          default: [],
          global_key: "agents.writable-directories",
          global_value: ["~/Library/pnpm"],
        }),
      )
      fireEvent.click(view.getByRole("button", { name: "Add directories for gx" }))
      await flush()
      expect(view.onWrite).toHaveBeenLastCalledWith([
        { key: "agents.writable-directories", value: [] },
      ])
      view.unmount()
      const editing = inProject(
        entry({
          key: "agents.writable-directories",
          type: "string-list",
          override: "add",
          set: true,
          value: [],
          default: [],
          global_key: "agents.writable-directories",
          global_value: ["~/Library/pnpm"],
        }),
      )
      fireEvent.change(editing.getByRole("textbox"), { target: { value: "/project/cache" } })
      fireEvent.click(editing.getByRole("button", { name: "Add" }))
      await flush()
      expect(editing.onWrite).toHaveBeenLastCalledWith([
        { key: "agents.writable-directories", value: ["/project/cache"] },
      ])
    })

    const per = (over: Partial<SettingsEntry>) =>
      entry({
        key: "execution-queue.max-agents-per-epic",
        global_key: "execution-queue.max-agents-per-epic",
        global_value: 3,
        ...over,
      })
    const cap = (over: Partial<SettingsEntry>) =>
      entry({
        key: "project.max-agents",
        path: ["project", "max-agents"],
        label: "Max live agents for this project",
        override: "cap",
        global_key: "execution-queue.max-agents",
        global_value: 6,
        ...over,
      })
    const evolve = (over: Partial<SettingsEntry>) =>
      entry({
        key: "project.evolve",
        path: ["project", "evolve"],
        label: "Evolve for this project",
        override: "follows-global",
        type: "bool",
        global_key: "evolve",
        global_value: true,
        ...over,
      })

    it("the project rows read the registry's labels", () => {
      expect(inProject(cap({})).getByText("Max live agents for this project")).toBeTruthy()
      expect(inProject(evolve({})).getByText("Evolve for this project")).toBeTruthy()
    })

    // "gx mock save" refuses a page where two rendered parts share a name, and every row has these.
    it("names a row's repeated mock parts after its setting key", () => {
      const v = inProject(cap({ set: true, value: 2, restart: true }))
      const names = [...v.container.querySelectorAll("[data-mock-part]")].map((e) =>
        e.getAttribute("data-mock-part"),
      )
      expect(names).toEqual(
        expect.arrayContaining([
          "title-row-project.max-agents",
          "restart-badge-project.max-agents",
          "reset-link-project.max-agents",
        ]),
      )
    })

    it("the reset link stays on the title row, which never wraps, so a long label wraps instead", () => {
      const v = inProject(cap({ set: true, value: 2 }))
      const row = v.container.querySelector("[data-mock-part^=title-row]") as HTMLElement
      const link = v.getByRole("button", { name: "Remove cap" })
      expect(row.contains(link)).toBe(true)
      expect(getComputedStyle(row).flexWrap).not.toBe("wrap")
      expect(getComputedStyle(link).flexShrink).toBe("0")
    })

    // A row of chips that cannot wrap widens the whole card past a phone screen.
    it("the chips wrap beside the label, apart from the reset link", () => {
      const v = inProject(cap({ set: true, value: 2, risky: true, restart: true }))
      const group = v.getByText("Max live agents for this project", { selector: "p" })
        .parentElement as HTMLElement
      expect(group.contains(v.getByText("Needs restart"))).toBe(true)
      expect(group.contains(v.getByRole("button", { name: "Remove cap" }))).toBe(false)
      expect(getComputedStyle(group).flexWrap).toBe("wrap")
    })

    it("an unset key shows the global value; Override writes that value", async () => {
      const v = inProject(per({}))
      expect(inherits(v)).toBe("Uses the global value 3")
      expect(v.queryByText("Overridden")).toBeNull()
      fireEvent.click(v.getByRole("button", { name: "Override for gx" }))
      await flush()
      expect(v.onWrite).toHaveBeenCalledWith([
        { key: "execution-queue.max-agents-per-epic", value: 3 },
      ])
    })

    it("a set key shows the control, the Overridden chip and a link that removes it", async () => {
      const v = inProject(per({ set: true, value: 2 }))
      expect(v.getByText("Overridden")).toBeTruthy()
      expect(v.getByRole("textbox")).toBeTruthy()
      fireEvent.click(v.getByRole("button", { name: "Use global value (3)" }))
      await flush()
      expect(v.onWrite).toHaveBeenCalledWith([
        { key: "execution-queue.max-agents-per-epic", remove: true },
      ])
    })

    it("the cap row says there is no cap, sets one and removes it", async () => {
      const absent = inProject(cap({}))
      expect(inherits(absent)).toBe("No per-project cap (the global cap of 6 still applies)")
      fireEvent.click(absent.getByRole("button", { name: "Set a cap for gx" }))
      await flush()
      expect(absent.onWrite).toHaveBeenCalledWith([{ key: "project.max-agents", value: 6 }])

      const set = inProject(cap({ set: true, value: 2 }))
      expect(set.getByText("Overridden")).toBeTruthy()
      expect(set.queryByText(/Use global value/)).toBeNull()
      fireEvent.click(set.getByRole("button", { name: "Remove cap" }))
      await flush()
      expect(set.onWrite).toHaveBeenCalledWith([{ key: "project.max-agents", remove: true }])
    })

    it("the evolve switch follows global when absent, writes false on Override and removes the key otherwise", async () => {
      const absent = inProject(evolve({}))
      expect(inherits(absent)).toBe("Follows global mode (on)")
      fireEvent.click(absent.getByRole("button", { name: "Override for gx" }))
      await flush()
      expect(absent.onWrite).toHaveBeenCalledWith([{ key: "project.evolve", value: false }])

      const off = inProject(evolve({ set: true, value: false }))
      expect(off.getByRole("switch").getAttribute("aria-checked")).toBe("false")
      fireEvent.click(off.getByRole("switch"))
      await flush()
      expect(off.onWrite).toHaveBeenCalledWith([{ key: "project.evolve", remove: true }])
    })

    it("the evolve row's Use global value link removes the key", async () => {
      const global = inProject(evolve({ set: true, value: false }))
      fireEvent.click(global.getByRole("button", { name: "Use global value (on)" }))
      await flush()
      expect(global.onWrite).toHaveBeenCalledWith([{ key: "project.evolve", remove: true }])
    })
  })

  it("a plain description still prints one paragraph", () => {
    const view = setup(entry({ description: "Live agents." }))
    expect(view.queryAllByRole("listitem")).toHaveLength(0)
    expect(view.getByText("Live agents.")).toBeTruthy()
  })
})

const LABEL = "PR text notes"

const notes = (value: string, over: Partial<SettingsEntry> = {}) =>
  entry({
    key: "prompt-notes.pr-text",
    path: ["prompt-notes", "pr-text"],
    type: "text",
    label: LABEL,
    set: value !== "",
    value,
    ...over,
  })

describe("notes row", () => {
  afterEach(() => setViMode(false))

  const open = (value: string, result: SettingsWriteResult = {}) => {
    const view = setup(notes(value), result)
    const edit = () => view.getByRole("button", { name: `Edit ${LABEL}` })
    fireEvent.click(edit())
    const box = () => view.getByRole("textbox", { name: LABEL }) as HTMLTextAreaElement
    const button = (name: string) => view.getByRole("button", { name }) as HTMLButtonElement
    const type = (text: string) => fireEvent.change(box(), { target: { value: text } })
    return { ...view, edit, box, button, type }
  }
  const preview = (v: { container: HTMLElement }) =>
    v.container.querySelector("[data-mock-part=notes-preview]")?.textContent

  it.each([
    ["1\n2\n3\n4\n5", "1\n2\n3…"],
    ["1\n2\n3", "1\n2\n3"],
    ["", "No notes"],
  ])("a closed row shows the start of %j", (value, shown) => {
    expect(preview(setup(notes(value)))).toBe(shown)
  })

  it("Enter writes nothing and the box keeps a linked label and a fixed name", async () => {
    const v = open("a")
    v.type("b")
    fireEvent.keyDown(v.box(), { key: "Enter" })
    await flush()
    expect(v.onWrite).not.toHaveBeenCalled()
    expect(v.box().name).toBe("setting-notes")
    expect(v.box().labels?.[0].textContent).toBe(LABEL)
  })

  it.each([{ metaKey: true }, { ctrlKey: true }])(
    "%j+Enter saves the whole text, closes and focuses Edit",
    async (mod) => {
      const v = open("a")
      v.type("  b\n\nc\n")
      fireEvent.keyDown(v.box(), { key: "Enter", ...mod })
      await flush()
      expect(v.onWrite).toHaveBeenCalledWith([{ key: "prompt-notes.pr-text", value: "  b\n\nc\n" }])
      expect(v.queryByRole("textbox")).toBeNull()
      expect(document.activeElement).toBe(v.edit())
    },
  )

  it("Save is disabled until the text differs and while a save is pending", async () => {
    const write = deferred<SettingsWriteResult>()
    const view = renderThemed(
      <SettingsRow entry={notes("a")} pendingRestart={false} onWrite={() => write.promise} />,
    )
    fireEvent.click(view.getByRole("button", { name: `Edit ${LABEL}` }))
    const save = view.getByRole("button", { name: "Save" }) as HTMLButtonElement
    expect(save.disabled).toBe(true)
    fireEvent.change(view.getByRole("textbox"), { target: { value: "b" } })
    expect(save.disabled).toBe(false)
    fireEvent.click(save)
    expect(save.disabled).toBe(true)
    await act(async () => write.resolve({}))
    expect(document.activeElement).toBe(view.getByRole("button", { name: `Edit ${LABEL}` }))
  })

  it("Cancel drops the draft and focuses Edit", () => {
    const v = open("a")
    v.type("b")
    fireEvent.click(v.button("Cancel"))
    expect(v.queryByRole("textbox")).toBeNull()
    expect(document.activeElement).toBe(v.edit())
    fireEvent.click(v.edit())
    expect(v.box().value).toBe("a")
  })

  it("a refused save keeps the draft and shows the reason", async () => {
    const v = open("a", { refused: true, reason: "too long" })
    v.type("b")
    fireEvent.click(v.button("Save"))
    await flush()
    expect(v.box().value).toBe("b")
    expect(v.getByText("Not saved: too long")).toBeTruthy()
  })

  it("Escape with vi mode off cancels the row", () => {
    const v = open("a")
    v.type("b")
    fireEvent.keyDown(v.box(), { key: "Escape" })
    expect(v.queryByRole("textbox")).toBeNull()
    expect(preview(v)).toBe("a")
  })

  it("on a phone the buttons are 44px tall and the focused box scrolls into view", () => {
    const scroll = vi.fn()
    const view = renderThemed(
      <WideContext.Provider value={false}>
        <SettingsRow entry={notes("a")} pendingRestart={false} onWrite={vi.fn()} />
      </WideContext.Provider>,
    )
    fireEvent.click(view.getByRole("button", { name: `Edit ${LABEL}` }))
    const box = view.getByRole("textbox")
    box.scrollIntoView = scroll
    fireEvent.focus(box)
    expect(scroll).toHaveBeenCalledWith({ block: "nearest" })
    for (const name of ["Save", "Cancel"]) {
      expect(getComputedStyle(view.getByRole("button", { name })).height).toBe("44px")
    }
  })

  describe("in a project", () => {
    const inProject = (over: Partial<SettingsEntry>) => {
      const onWrite = vi.fn(async () => ({}) as SettingsWriteResult)
      const e = notes("", {
        global_key: "prompt-notes.pr-text",
        global_value: "first\nsecond",
        ...over,
      })
      const view = renderThemed(
        <SettingsRow entry={e} pendingRestart={false} onWrite={onWrite} project="gx" />,
      )
      return { ...view, onWrite }
    }

    it("shows only the first global line and Override writes the global value", async () => {
      const v = inProject({})
      expect(v.container.querySelector("[data-mock-part^=inherits-global]")?.textContent).toBe(
        "Uses the global value first…",
      )
      fireEvent.click(v.getByRole("button", { name: "Override for gx" }))
      await flush()
      expect(v.onWrite).toHaveBeenCalledWith([
        { key: "prompt-notes.pr-text", value: "first\nsecond" },
      ])
    })

    it("an empty override shows as empty and Use global value removes the key", async () => {
      const v = inProject({ set: true, value: "" })
      expect(preview(v)).toBe("No notes")
      fireEvent.click(v.getByRole("button", { name: "Use global value" }))
      await flush()
      expect(v.onWrite).toHaveBeenCalledWith([{ key: "prompt-notes.pr-text", remove: true }])
    })
  })

  describe("in vi mode", () => {
    const openVi = async () => {
      const view = renderThemed(
        <ConnectionContext.Provider value={viConnection()}>
          <SettingsRow entry={notes("a")} pendingRestart={false} onWrite={vi.fn()} />
        </ConnectionContext.Provider>,
      )
      fireEvent.click(view.getByRole("button", { name: `Edit ${LABEL}` }))
      await expectViEditor(LABEL)
      return view
    }
    const vim = (box: HTMLElement) => {
      const editor = EditorView.findFromDOM(box)!
      return (key: string) => act(() => void Vim.handleKey(getCM(editor)!, key, "user"))
    }
    const pressEscape = (box: HTMLElement) => fireEvent.keyDown(box, { key: "Escape" })

    it("Escape leaves INSERT first and cancels the row from NORMAL", async () => {
      const view = await openVi()
      const box = view.getByRole("textbox", { name: LABEL })
      vim(box)("i")
      pressEscape(box)
      expect(view.getByRole("textbox", { name: LABEL })).toBe(box)
      pressEscape(box)
      expect(view.queryByRole("textbox")).toBeNull()
    })

    it("Escape closes only the large editor, once it is in NORMAL", async () => {
      const view = await openVi()
      fireEvent.click(view.getByRole("button", { name: "Open the note in a large editor" }))
      const large = await findLargeEditor(LABEL)
      vim(large)("i")
      pressEscape(large)
      expect(view.getByRole("dialog")).toBeTruthy()
      pressEscape(large)
      expect(view.queryByRole("dialog")).toBeNull()
      expect(view.getByRole("textbox", { name: LABEL })).toBeTruthy()
    })
  })
})
