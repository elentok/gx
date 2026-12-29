import { act, fireEvent } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { SettingsEntry, SettingsWriteResult } from "../generated/server"
import { renderThemed } from "../ui/render"
import { deferred } from "../restart/restart.testutil"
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

const inProject = (e: SettingsEntry) => {
  const onWrite = vi.fn(async () => ({}) as SettingsWriteResult)
  const view = renderThemed(
    <SettingsRow entry={e} pendingRestart={false} onWrite={onWrite} project="gx" />,
  )
  return { ...view, onWrite }
}

const inherits = (v: { container: HTMLElement }) =>
  v.container.querySelector("[data-mock-part^=inherits-global]")?.textContent

const flush = () => act(async () => {})

const rowParts = (root: HTMLElement) =>
  [...root.querySelectorAll('[data-mock-part="env-editor"] > button[data-mock-part]')].map((r) =>
    r.getAttribute("data-mock-part"),
  )

describe("env editors", () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  describe("in a project", () => {
    // Stored text keeps its ${...} references as typed.
    const ref = (n: string) => `$\{${n}}`
    const homePath = `${ref("HOME")}/bin:${ref("PATH")}`
    const dbUrl = ref("DB")
    const envEntry = (over: Partial<SettingsEntry> = {}) =>
      entry({
        key: "agents.env",
        type: "env-list",
        override: "add",
        default: [],
        global_key: "agents.env",
        global_value: ["HTTPS_PROXY=http://p", "NODE_OPTIONS=--a", `PATH=${homePath}`],
        set: true,
        value: [`DATABASE_URL=${dbUrl}`, "NODE_OPTIONS=--b"],
        ...over,
      })
    const envRows = (root: HTMLElement) =>
      [...root.querySelectorAll('[data-mock-part="env-editor"] > button')].map((r) => r.textContent)

    it("merges the global and project env lists with a chip per row", () => {
      const view = inProject(envEntry())
      expect(envRows(view.container)).toEqual([
        "HTTPS_PROXYhttp://pGlobal›",
        "NODE_OPTIONS--bOverrides›",
        `PATH${homePath}Global›`,
        `DATABASE_URL${dbUrl}Project›`,
        "+ Add variable",
      ])
    })

    it("with no project list shows the global rows, no Added chip, no link and no start button", () => {
      const view = inProject(envEntry({ set: false, value: undefined }))
      expect(envRows(view.container)).toHaveLength(4)
      expect(inherits(view)).toBeUndefined()
      expect(view.queryByText("Added")).toBeNull()
      expect(view.queryByRole("button", { name: "Remove project variables" })).toBeNull()
      expect(view.queryByRole("button", { name: /Add variables for|Override for/ })).toBeNull()
    })

    it("with no lists at all shows only the add line", () => {
      const view = inProject(envEntry({ set: false, value: undefined, global_value: null }))
      expect(envRows(view.container)).toEqual(["+ Add variable"])
    })

    it("with a project list shows Added and a link that removes the key", async () => {
      const view = inProject(envEntry())
      expect(view.getByText("Added")).toBeTruthy()
      fireEvent.click(view.getByRole("button", { name: "Remove project variables" }))
      await flush()
      expect(view.onWrite).toHaveBeenLastCalledWith([{ key: "agents.env", remove: true }])
    })

    it("prints the five bullets with the project name and the note", () => {
      const view = inProject(envEntry())
      expect(view.getAllByRole("listitem").map((li) => li.textContent)).toEqual([
        "Added to the global variables for agents of gx.",
        "A project value wins on a clash.",
        "Your shell startup files and agent config files can override these values.",
        "In Codex, folders you add to PATH move behind the system folders.",
        "Each row shows the value that applies to this project.",
      ])
      expect(view.getByRole("note").textContent).toBe(
        "Changes reach new agents only. Running agents keep their env.",
      )
    })

    it("opens an Overrides row; Save replaces that entry and Use global drops it", async () => {
      const view = inProject(envEntry())
      const tapRow = (text: string) =>
        fireEvent.click(
          view.getAllByRole("button").find((b) => b.textContent === text) as HTMLElement,
        )
      tapRow("NODE_OPTIONS--bOverrides›")
      expect(view.getByText(/Global value:/).textContent).toContain("--a")
      expect((view.getByPlaceholderText("value") as HTMLInputElement).value).toBe("--b")
      fireEvent.change(view.getByPlaceholderText("value"), { target: { value: "--c" } })
      fireEvent.click(view.getByRole("button", { name: "Save" }))
      await flush()
      expect(view.onWrite).toHaveBeenLastCalledWith([
        { key: "agents.env", value: [`DATABASE_URL=${dbUrl}`, "NODE_OPTIONS=--c"] },
      ])
      tapRow("NODE_OPTIONS--bOverrides›")
      fireEvent.click(view.getByRole("button", { name: "Use global" }))
      await flush()
      expect(view.onWrite).toHaveBeenLastCalledWith([
        { key: "agents.env", value: [`DATABASE_URL=${dbUrl}`] },
      ])
    })

    describe("editing the project list", () => {
      const tapText = (view: { getAllByRole: (r: "button") => HTMLElement[] }, text: string) =>
        fireEvent.click(
          view.getAllByRole("button").find((b) => b.textContent === text) as HTMLElement,
        )
      const type = (
        view: ReturnType<typeof inProject>,
        name: string | undefined,
        value: string,
      ) => {
        if (name !== undefined) {
          fireEvent.change(view.getByPlaceholderText("VARIABLE"), { target: { value: name } })
        }
        fireEvent.change(view.getByPlaceholderText("value"), { target: { value } })
      }
      const save = async (view: ReturnType<typeof inProject>) => {
        fireEvent.click(view.getByRole("button", { name: "Save" }))
        await flush()
      }
      const globalRow = "HTTPS_PROXYhttp://pGlobal›"

      it("refuses a name that holds = and shows the error", async () => {
        const view = inProject(envEntry())
        tapText(view, "+ Add variable")
        type(view, "A=b", "c")
        await save(view)
        expect(view.onWrite).not.toHaveBeenCalled()
        expect(view.getByRole("alert").textContent).toBe(
          "Not saved: the variable name cannot hold =",
        )
      })

      it("a save that lands after another row was opened leaves that row open", async () => {
        const gate = deferred<SettingsWriteResult>()
        const onWrite = vi.fn(() => gate.promise)
        const view = {
          ...renderThemed(
            <SettingsRow
              entry={envEntry()}
              pendingRestart={false}
              onWrite={onWrite}
              project="gx"
            />,
          ),
          onWrite,
        }
        tapText(view, `DATABASE_URL${dbUrl}Project›`)
        type(view, undefined, "x")
        await save(view)
        tapText(view, "NODE_OPTIONS--bOverrides›")
        await act(async () => gate.resolve({}))
        expect((view.getByPlaceholderText("VARIABLE") as HTMLInputElement).value).toBe(
          "NODE_OPTIONS",
        )
      })

      it("saving a changed Global row adds NAME=value to the project list", async () => {
        const view = inProject(envEntry())
        tapText(view, globalRow)
        expect((view.getByPlaceholderText("VARIABLE") as HTMLInputElement).readOnly).toBe(true)
        expect(view.queryByRole("button", { name: "Delete" })).toBeNull()
        type(view, undefined, "http://q")
        await save(view)
        expect(view.onWrite).toHaveBeenLastCalledWith([
          {
            key: "agents.env",
            value: [`DATABASE_URL=${dbUrl}`, "NODE_OPTIONS=--b", "HTTPS_PROXY=http://q"],
          },
        ])
      })

      it("saving a Global row unchanged writes nothing and closes it", async () => {
        const view = inProject(envEntry())
        tapText(view, globalRow)
        await save(view)
        expect(view.onWrite).not.toHaveBeenCalled()
        expect(view.queryByRole("button", { name: "Save" })).toBeNull()
      })

      it("an emptied Global row writes NAME=", async () => {
        const view = inProject(envEntry())
        tapText(view, globalRow)
        type(view, undefined, "")
        await save(view)
        expect(view.onWrite).toHaveBeenLastCalledWith([
          {
            key: "agents.env",
            value: [`DATABASE_URL=${dbUrl}`, "NODE_OPTIONS=--b", "HTTPS_PROXY="],
          },
        ])
      })

      it("Delete on a Project row removes that entry", async () => {
        const view = inProject(envEntry())
        tapText(view, `DATABASE_URL${dbUrl}Project›`)
        fireEvent.click(view.getByRole("button", { name: "Delete" }))
        await flush()
        expect(view.onWrite).toHaveBeenLastCalledWith([
          { key: "agents.env", value: ["NODE_OPTIONS=--b"] },
        ])
      })

      it("deleting the only entry sends an empty list", async () => {
        const view = inProject(envEntry({ value: ["DATABASE_URL=x"] }))
        tapText(view, "DATABASE_URLxProject›")
        fireEvent.click(view.getByRole("button", { name: "Delete" }))
        await flush()
        expect(view.onWrite).toHaveBeenLastCalledWith([{ key: "agents.env", value: [] }])
      })

      it("+ Add variable with a global name appends an entry, also with the global value", async () => {
        const view = inProject(envEntry({ set: false, value: undefined }))
        tapText(view, "+ Add variable")
        type(view, "HTTPS_PROXY", "http://p")
        await save(view)
        expect(view.onWrite).toHaveBeenLastCalledWith([
          { key: "agents.env", value: ["HTTPS_PROXY=http://p"] },
        ])
      })

      it("a refused add keeps the editor and the typed text and shows Not saved", async () => {
        const onWrite = vi.fn(async () => ({
          refused: true,
          keys: ["agents.env"],
          reason: "NODE_OPTIONS is already set",
        }))
        const view = renderThemed(
          <SettingsRow entry={envEntry()} pendingRestart={false} onWrite={onWrite} project="gx" />,
        )
        tapText(view, "+ Add variable")
        fireEvent.change(view.getByPlaceholderText("VARIABLE"), {
          target: { value: "NODE_OPTIONS" },
        })
        fireEvent.change(view.getByPlaceholderText("value"), { target: { value: "--z" } })
        fireEvent.click(view.getByRole("button", { name: "Save" }))
        await flush()
        expect(view.getAllByRole("alert").map((a) => a.textContent)).toEqual([
          "Not saved: NODE_OPTIONS is already set",
        ])
        expect((view.getByPlaceholderText("VARIABLE") as HTMLInputElement).value).toBe(
          "NODE_OPTIONS",
        )
        expect((view.getByPlaceholderText("value") as HTMLInputElement).value).toBe("--z")
      })
    })

    it("numbers the later rows of one state, so no part name repeats", () => {
      const view = inProject(
        envEntry({
          global_value: ["A=1", "B=2", "C=3", "D=4"],
          global_skip_reasons: ["", "", "why", "why"],
          value: ["E=5", "F=6"],
          skip_reasons: ["why", "why"],
        }),
      )
      expect(rowParts(view.container)).toEqual([
        "inherited",
        "inherited-2",
        "skipped-global",
        "skipped-global-2",
        "skipped-project",
        "skipped-project-2",
      ])
    })

    describe("skipped entries", () => {
      const skippedEnv = (over: Partial<SettingsEntry>) =>
        inProject(envEntry({ global_skip_reasons: undefined, skip_reasons: undefined, ...over }))
      const spec = () =>
        skippedEnv({
          global_value: ["NODE_OPTIONS=x", "DEBUG"],
          global_skip_reasons: ["", "global-reason"],
          value: ["NODE_OPTIONS=a", "NODE_OPTIONS=b", "DEBUG=1"],
          skip_reasons: ["", "dup-reason", ""],
        })
      const tapText = (view: { getAllByRole: (r: "button") => HTMLElement[] }, text: string) =>
        fireEvent.click(
          view.getAllByRole("button").find((b) => b.textContent === text) as HTMLElement,
        )

      it("orders the spec example: global list, applied project-only, then skipped project", () => {
        const view = spec()
        expect(envRows(view.container).slice(0, 4)).toEqual([
          "NODE_OPTIONSaOverrides›",
          "DEBUGSkipped at launch: global-reasonGlobalSkipped›",
          "DEBUG1Project›",
          "NODE_OPTIONSbSkipped at launch: dup-reasonProjectSkipped›",
        ])
      })

      it("shows a skipped global and project pair with struck text", () => {
        const view = skippedEnv({
          global_value: ["HOME=/tmp"],
          global_skip_reasons: ["g-why"],
          value: ["GX_AGENT=mine"],
          skip_reasons: ["p-why"],
        })
        expect(envRows(view.container).slice(0, 2)).toEqual([
          "HOME/tmpSkipped at launch: g-whyGlobalSkipped›",
          "GX_AGENTmineSkipped at launch: p-whyProjectSkipped›",
        ])
        expect(view.getAllByText("Skipped")).toHaveLength(2)
        expect(getComputedStyle(view.getByText("GX_AGENT")).textDecoration).toMatch(/line-through/)
      })

      it("a valid project entry over a skipped global one is a Project row below the globals", () => {
        const view = skippedEnv({
          global_value: ["HOME=/tmp", "A=1"],
          global_skip_reasons: ["why", ""],
          value: ["HOME=/h"],
          skip_reasons: undefined,
        })
        expect(envRows(view.container).slice(0, 3)).toEqual([
          "HOME/tmpSkipped at launch: whyGlobalSkipped›",
          "A1Global›",
          "HOME/hProject›",
        ])
      })

      it("opens a skipped row with no skip line; Delete removes only that entry", async () => {
        const view = spec()
        tapText(view, "NODE_OPTIONSbSkipped at launch: dup-reasonProjectSkipped›")
        // Only the other skipped row (the global DEBUG) keeps its line.
        expect(view.getAllByText(/Skipped at launch/)).toHaveLength(1)
        expect(view.queryByText(/dup-reason/)).toBeNull()
        expect(view.queryByRole("button", { name: "Use global" })).toBeNull()
        expect(view.queryByText(/Global value:/)).toBeNull()
        fireEvent.click(view.getByRole("button", { name: "Delete" }))
        await flush()
        expect(view.onWrite).toHaveBeenLastCalledWith([
          { key: "agents.env", value: ["NODE_OPTIONS=a", "DEBUG=1"] },
        ])
      })

      it("Use global on an Overrides row removes only the applied entry", async () => {
        const view = spec()
        tapText(view, "NODE_OPTIONSaOverrides›")
        fireEvent.click(view.getByRole("button", { name: "Use global" }))
        await flush()
        expect(view.onWrite).toHaveBeenLastCalledWith([
          { key: "agents.env", value: ["NODE_OPTIONS=b", "DEBUG=1"] },
        ])
      })

      it("a skipped project entry with no = opens with its text as the name and saves NAME=", async () => {
        const view = skippedEnv({ global_value: [], value: ["DEBUG"], skip_reasons: ["why"] })
        tapText(view, "DEBUGSkipped at launch: whyProjectSkipped›")
        expect((view.getByPlaceholderText("VARIABLE") as HTMLInputElement).value).toBe("DEBUG")
        expect((view.getByPlaceholderText("value") as HTMLInputElement).value).toBe("")
        fireEvent.click(view.getByRole("button", { name: "Save" }))
        await flush()
        expect(view.onWrite).toHaveBeenLastCalledWith([{ key: "agents.env", value: ["DEBUG="] }])
      })
    })
  })

  describe("env variables", () => {
    const placeholder = ["$", "{NAME}"].join("")
    const bullets = [
      "- Set on every agent gx starts.",
      "- They win over the server's own env.",
      `- \`${placeholder}\` expands to a variable set earlier.`,
      "- Your shell startup files and agent config files can override these values.",
      "- In Codex, folders you add to `PATH` move behind the system folders.",
      "- Tap a row to edit it.",
    ].join("\n")
    const env = (value: string[], result: SettingsWriteResult = {}) =>
      setup(
        entry({
          key: "agents.env",
          path: ["agents", "env"],
          type: "env-list",
          description: bullets,
          set: value.length > 0,
          value,
          default: [],
        }),
        result,
      )
    // The row's accessible name leaves out the aria-hidden chevron, so match its text instead.
    const tap = (view: Pick<ReturnType<typeof env>, "getAllByRole">, text: string) => {
      const row = view.getAllByRole("button").find((b) => b.textContent === text)
      fireEvent.click(row as HTMLElement)
    }
    const boxes = (view: ReturnType<typeof env>) => ({
      key: view.getByPlaceholderText("VARIABLE") as HTMLInputElement,
      value: view.getByPlaceholderText("value") as HTMLInputElement,
    })
    const refusal = { refused: true, keys: ["agents.env"], reason: "GX_AGENT is reserved" }

    const rowsOf = (root: HTMLElement) =>
      [...root.querySelectorAll('[data-mock-part="env-editor"] button')].map((r) => r.textContent)

    it("shows one row per entry, split at the first =, then the add line", () => {
      const view = env(["A=1", "B=x=y", "C="])
      expect(rowsOf(view.container)).toEqual(["A1›", "Bx=y›", "C›", "+ Add variable"])
      expect(view.queryByRole("textbox")).toBeNull()
      expect(view.queryByTestId("list-tags")).toBeNull()
    })

    it("with no entries shows only the add line", () => {
      const view = env([])
      expect(rowsOf(view.container)).toEqual(["+ Add variable"])
    })

    it("prints the six bullets as list items and the note above the list", () => {
      const view = env(["A=1"])
      const items = view.getAllByRole("listitem").map((li) => li.textContent)
      expect(items).toEqual([
        "Set on every agent gx starts.",
        "They win over the server's own env.",
        `${placeholder} expands to a variable set earlier.`,
        "Your shell startup files and agent config files can override these values.",
        "In Codex, folders you add to PATH move behind the system folders.",
        "Tap a row to edit it.",
      ])
      expect(view.getByText(placeholder).tagName).toBe("CODE")
      const note = view.getByRole("note")
      expect(note.textContent).toBe("Changes reach new agents only. Running agents keep their env.")
      const row = view.container.querySelector('[data-mock-part="env-editor"] button') as Element
      expect(note.compareDocumentPosition(row) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    })

    it("opens a row split at the first =, and a no-= entry fills only the name", () => {
      const view = env(["A=b=c", "LONE"])
      tap(view, "Ab=c›")
      expect(boxes(view).key.value).toBe("A")
      expect(boxes(view).value.value).toBe("b=c")
      tap(view, "LONE›")
      expect(boxes(view).key.value).toBe("LONE")
      expect(boxes(view).value.value).toBe("")
      expect(view.getAllByPlaceholderText("VARIABLE")).toHaveLength(1)
    })

    it("Save sends the whole list with the row replaced, as typed", async () => {
      const view = env(["A=1", "B=2"])
      tap(view, "A1›")
      fireEvent.change(boxes(view).value, { target: { value: " x " } })
      fireEvent.click(view.getByRole("button", { name: "Save" }))
      await flush()
      expect(view.onWrite).toHaveBeenCalledWith([{ key: "agents.env", value: ["A= x ", "B=2"] }])
      expect(view.queryByPlaceholderText("VARIABLE")).toBeNull()
    })

    it("Add appends, with no Delete", async () => {
      const view = env(["A=1"])
      tap(view, "+ Add variable")
      expect(view.queryByRole("button", { name: "Delete" })).toBeNull()
      fireEvent.change(boxes(view).key, { target: { value: "N" } })
      fireEvent.keyDown(boxes(view).key, { key: "Enter" })
      await flush()
      expect(view.onWrite).toHaveBeenCalledWith([{ key: "agents.env", value: ["A=1", "N="] }])
    })

    it("Delete sends the list without the row, [] for the last one", async () => {
      const view = env(["A=1"])
      tap(view, "A1›")
      fireEvent.click(view.getByRole("button", { name: "Delete" }))
      await flush()
      expect(view.onWrite).toHaveBeenCalledWith([{ key: "agents.env", value: [] }])
    })

    it("Cancel and Escape write nothing", async () => {
      const view = env(["A=1"])
      tap(view, "A1›")
      fireEvent.click(view.getByRole("button", { name: "Cancel" }))
      tap(view, "A1›")
      fireEvent.keyDown(boxes(view).key, { key: "Escape" })
      await flush()
      expect(view.onWrite).not.toHaveBeenCalled()
      expect(view.queryByPlaceholderText("VARIABLE")).toBeNull()
    })

    it("stays open while the write is pending", async () => {
      const gate = deferred<SettingsWriteResult>()
      const onWrite = vi.fn(() => gate.promise)
      const view = renderThemed(
        <SettingsRow
          entry={entry({ key: "agents.env", type: "env-list", set: true, value: ["A=1"] })}
          pendingRestart={false}
          onWrite={onWrite}
        />,
      )
      tap(view, "A1›")
      fireEvent.click(view.getByRole("button", { name: "Save" }))
      await flush()
      expect(view.getByPlaceholderText("VARIABLE")).toBeTruthy()
      await act(async () => gate.resolve({}))
      expect(view.queryByPlaceholderText("VARIABLE")).toBeNull()
    })

    it("a refusal keeps the row open with one alert and a marked name; Cancel clears it", async () => {
      const view = env(["A=1"], refusal)
      tap(view, "A1›")
      fireEvent.click(view.getByRole("button", { name: "Save" }))
      await flush()
      expect(view.getAllByRole("alert")).toHaveLength(1)
      expect(view.getByRole("alert").textContent).toBe("Not saved: GX_AGENT is reserved")
      expect(boxes(view).key.getAttribute("aria-invalid")).toBe("true")
      fireEvent.click(view.getByRole("button", { name: "Cancel" }))
      expect(view.queryByRole("alert")).toBeNull()
    })

    it("a = in the name is refused by the editor and nothing is sent", async () => {
      const view = env(["A=1"])
      tap(view, "A1›")
      fireEvent.change(boxes(view).key, { target: { value: "A=B" } })
      fireEvent.click(view.getByRole("button", { name: "Save" }))
      await flush()
      expect(view.onWrite).not.toHaveBeenCalled()
      expect(view.getByRole("alert").textContent).toMatch(/^Not saved:/)
      expect(boxes(view).key.getAttribute("aria-invalid")).toBe("true")
    })

    it("the reset link reads none and removes the list", async () => {
      const view = env(["A=1"])
      fireEvent.click(view.getByRole("button", { name: "Reset to default (none)" }))
      await flush()
      expect(view.onWrite).toHaveBeenCalledWith([{ key: "agents.env", remove: true }])
    })

    describe("skipped entries", () => {
      const skipped = (value: string[], skip_reasons: string[], result: SettingsWriteResult = {}) =>
        setup(
          entry({
            key: "agents.env",
            type: "env-list",
            set: true,
            value,
            default: [],
            skip_reasons,
          }),
          result,
        )

      it("marks a refused entry with the chip, struck text and the server's reason", () => {
        const view = skipped(["A=1", "B=2"], ["", "made-up reason"])
        const rows = view.container.querySelectorAll('[data-mock-part="env-editor"] button')
        expect(rows[0].textContent).toBe("A1›")
        expect(rows[1].textContent).toBe("B2Skipped at launch: made-up reasonSkipped›")
        expect(view.getAllByText("Skipped")).toHaveLength(1)
        expect(
          view.getByText("2").style.textDecoration ||
            getComputedStyle(view.getByText("2")).textDecoration,
        ).toMatch(/line-through/)
        expect(view.container.querySelector('[data-mock-part="skipped-refused"]')).toBeTruthy()
      })

      it("shows a no-= entry as its name only", () => {
        const view = skipped(["A=1", "DEBUG"], ["", "no equals sign"])
        const row = view.container.querySelector(
          '[data-mock-part="skipped-no-equals"]',
        ) as HTMLElement
        expect(row.textContent).toBe("DEBUGSkipped at launch: no equals signSkipped›")
      })

      it("numbers the later rows of one state, so no part name repeats", () => {
        const view = skipped(["A=1", "B=2", "C", "D"], ["why", "why", "why", "why"])
        expect(rowParts(view.container)).toEqual([
          "skipped-refused",
          "skipped-refused-2",
          "skipped-no-equals",
          "skipped-no-equals-2",
        ])
      })

      it("marks only the reported entry of a repeated name", () => {
        const view = skipped(["A=1", "A=1"], ["", "repeat"])
        expect(view.getAllByText(/Skipped at launch/)).toHaveLength(1)
        expect(view.container.querySelectorAll('[data-mock-part="skipped-refused"]')).toHaveLength(
          1,
        )
      })

      it("opens a skipped row as the plain editor, and Save on a no-= entry stores NAME=", async () => {
        const view = skipped(["A=1", "DEBUG"], ["", "no equals sign"])
        tap(view, "DEBUGSkipped at launch: no equals signSkipped›")
        expect(boxes(view).key.value).toBe("DEBUG")
        expect(boxes(view).value.value).toBe("")
        expect(view.queryByText("Skipped")).toBeNull()
        expect(view.queryByText(/Skipped at launch/)).toBeNull()
        fireEvent.click(view.getByRole("button", { name: "Save" }))
        await flush()
        expect(view.onWrite).toHaveBeenCalledWith([{ key: "agents.env", value: ["A=1", "DEBUG="] }])
      })

      it("keeps a skipped row open when the change is refused", async () => {
        const view = skipped(["HOME=/tmp"], ["made-up reason"], refusal)
        tap(view, "HOME/tmpSkipped at launch: made-up reasonSkipped›")
        fireEvent.change(boxes(view).value, { target: { value: "/x" } })
        fireEvent.click(view.getByRole("button", { name: "Save" }))
        await flush()
        expect(view.getByRole("alert").textContent).toBe("Not saved: GX_AGENT is reserved")
        expect(view.getByPlaceholderText("VARIABLE")).toBeTruthy()
      })
    })
  })
})
