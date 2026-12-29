import { act, cleanup, fireEvent, renderHook, screen, waitFor } from "@testing-library/react"
import type { ReactElement } from "react"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import {
  closeConfirm,
  openConfirm,
  type ConfirmBody,
  type ConfirmRequest,
} from "../actions/confirmRequest"
import type { Entity } from "../actions/entity"
import { useActions } from "../actions/useActions"
import { ConnectionContext } from "../connection"
import type { RebasePreview } from "../generated/rebaseprogress"
import { expectViEditor, findLargeEditor, viConnection } from "../ui/expandable-text/testing"
import { Modal } from "../ui/modal/Modal"
import { renderThemed } from "../ui/render"
import { CoarsePointerContext, WideContext } from "../useWide"
import { ConfirmHost } from "./ConfirmHost"
import { MAIN_HEADING_ATTR } from "./focusMainHeading"

const { isMac, showToast } = vi.hoisted(() => ({ isMac: vi.fn(() => true), showToast: vi.fn() }))
vi.mock("../platform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../platform")>()),
  isMac,
}))
vi.mock("../ui/toaster", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../ui/toaster")>()),
  showToast,
}))

let anchor: HTMLButtonElement
beforeEach(() => {
  anchor = document.createElement("button")
  anchor.textContent = "⋯"
  document.body.append(anchor)
})
afterEach(() => {
  act(() => closeConfirm())
  cleanup()
  anchor.remove()
  document.body.replaceChildren()
  isMac.mockReturnValue(true)
  showToast.mockReset()
})

const body: ConfirmBody = { lines: ["Its session is deleted."] }

function request(over: Partial<ConfirmRequest> = {}): ConfirmRequest {
  return {
    actionId: "remove",
    entityName: "gx bugs",
    group: "danger",
    danger: true,
    confirmLabel: "Remove",
    dismissLabel: "Cancel",
    title: "Remove gx bugs",
    body,
    surface: { mode: "anchor", anchor },
    onConfirm: vi.fn(),
    ...over,
  }
}

function open(over: Partial<ConfirmRequest> = {}, host: ReactElement = <ConfirmHost />) {
  const req = request(over)
  renderThemed(host)
  act(() => openConfirm(req))
  return req
}

const cancel = () => screen.getByRole("button", { name: /^Cancel/ })
const confirm = (name: RegExp | string) => screen.getByRole("button", { name })

test("opens as a popover from a button and as a modal from a chord", () => {
  open()
  expect(screen.getByRole("alertdialog")).toBeTruthy()
  expect(screen.queryByRole("dialog")).toBeNull()
  act(() => closeConfirm())
  act(() => openConfirm(request({ surface: { mode: "modal" } })))
  expect(screen.getByRole("dialog").getAttribute("aria-modal")).toBe("true")
  expect(screen.queryByRole("alertdialog")).toBeNull()
})

test("the modal carries the request's mock part, and no other modal does", () => {
  const modalPart = () =>
    document.querySelector('[data-part="confirm-modal"]')?.getAttribute("data-mock-part")
  open({ surface: { mode: "modal" }, mockPart: "remove-dialog" })
  expect(modalPart()).toBe("remove-dialog")
  act(() => closeConfirm())
  act(() => openConfirm(request({ surface: { mode: "modal" } })))
  expect(modalPart()).toBeNull()
})

test.each(["anchor", "modal"] as const)(
  "%s: title, body, Cancel and the action's own label",
  (mode) => {
    open({ surface: mode === "anchor" ? { mode, anchor } : { mode } })
    expect(screen.getByText("Remove gx bugs")).toBeTruthy()
    expect(screen.getByText("Its session is deleted.")).toBeTruthy()
    expect(cancel()).toBeTruthy()
    expect(confirm(/^Remove/)).toBeTruthy()
    expect(screen.queryByRole("button", { name: /^(OK|Yes|Keep)/ })).toBeNull()
  },
)

test.each([
  ["danger", "paused"],
  ["lifecycle", "running"],
  ["edit", "running"],
] as const)("a %s action's confirm button is tone %s", (group, tone) => {
  open({ group, danger: group === "danger", confirmLabel: "Hold" })
  expect(confirm(/^Hold/).getAttribute("data-tone")).toBe(tone)
})

test.each(["anchor", "modal"] as const)(
  "%s: Cancel has focus; Enter on it runs nothing",
  (mode) => {
    const req = open({ surface: mode === "anchor" ? { mode, anchor } : { mode } })
    expect(document.activeElement).toBe(cancel())
    fireEvent.click(cancel())
    expect(screen.queryByText("Remove gx bugs")).toBeNull()
    expect(req.onConfirm).not.toHaveBeenCalled()
  },
)

test("Esc cancels and focus returns to the anchor", async () => {
  const req = open()
  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })
  await waitFor(() => expect(screen.queryByText("Remove gx bugs")).toBeNull())
  await waitFor(() => expect(document.activeElement).toBe(anchor))
  expect(req.onConfirm).not.toHaveBeenCalled()
})

test("Escape on a confirm over a dialog closes only the confirm, and nothing while it writes", async () => {
  const closeDialog = vi.fn()
  renderThemed(
    <>
      <Modal label="Steps" onClose={closeDialog}>
        steps
      </Modal>
      <ConfirmHost />
    </>,
  )
  const pressEscape = () =>
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })

  act(() => openConfirm(request({ onConfirm: vi.fn(() => new Promise<undefined>(() => {})) })))
  fireEvent.click(confirm(/^Remove/))
  pressEscape()
  expect(closeDialog).not.toHaveBeenCalled()
  expect(screen.getByRole("alertdialog")).toBeTruthy()
  expect((cancel() as HTMLButtonElement).disabled).toBe(true)

  act(() => closeConfirm())
  act(() => openConfirm(request()))
  pressEscape()
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  expect(closeDialog).not.toHaveBeenCalled()

  pressEscape()
  expect(closeDialog).toHaveBeenCalledTimes(1)
})

test("with the anchor gone, focus goes to the page's ⋯ button", async () => {
  const pageMenu = document.createElement("button")
  pageMenu.setAttribute("aria-label", "More actions")
  document.body.append(pageMenu)
  open()
  anchor.remove()
  fireEvent.click(cancel())
  await waitFor(() => expect(document.activeElement).toBe(pageMenu))
})

function pageHeading() {
  const h1 = document.createElement("h1")
  h1.setAttribute(MAIN_HEADING_ATTR, "")
  h1.tabIndex = -1
  return h1
}

// The router commits the new page in a transition, so the old heading outlives the old URL.
test.each([100, 3000])(
  "after an action that removed the open page, focus goes to a new heading that appears %ims later",
  async (delay) => {
    vi.useFakeTimers()
    const old = pageHeading()
    document.body.append(old)
    const req = open({
      removesOpenPage: true,
      onConfirm: vi.fn(() => {
        window.history.pushState({}, "", "/somewhere-else")
        return undefined
      }),
    })
    try {
      fireEvent.click(confirm(/^Remove/))
      expect(req.onConfirm).toHaveBeenCalledTimes(1)
      await act(() => vi.advanceTimersByTimeAsync(delay))
      expect(document.activeElement).not.toBe(old)
      const next = pageHeading()
      old.replaceWith(next)
      await act(() => vi.advanceTimersByTimeAsync(100))
      expect(document.activeElement).toBe(next)
    } finally {
      vi.useRealTimers()
      window.history.pushState({}, "", "/")
    }
  },
)

describe.each(["anchor", "modal"] as const)("keys in %s mode", (mode) => {
  const surface = () => (mode === "anchor" ? { mode, anchor } : { mode })
  test("y confirms and the buttons show their keys", () => {
    const req = open({ surface: surface() })
    expect(confirm("Remove y")).toBeTruthy()
    expect(confirm("Cancel n")).toBeTruthy()
    fireEvent.keyDown(window, { key: "y" })
    expect(req.onConfirm).toHaveBeenCalledTimes(1)
    expect(screen.queryByText("Remove gx bugs")).toBeNull()
  })
  test("n cancels", () => {
    const req = open({ surface: surface() })
    fireEvent.keyDown(window, { key: "n" })
    expect(req.onConfirm).not.toHaveBeenCalled()
    expect(screen.queryByText("Remove gx bugs")).toBeNull()
  })

  const openOnTouch = () =>
    open(
      { surface: surface() },
      <CoarsePointerContext.Provider value={true}>
        <ConfirmHost />
      </CoarsePointerContext.Provider>,
    )

  test("a touch pointer hides the key hints and y still confirms", () => {
    const req = openOnTouch()
    expect(confirm("Remove")).toBeTruthy()
    expect(confirm("Cancel")).toBeTruthy()
    fireEvent.keyDown(window, { key: "y" })
    expect(req.onConfirm).toHaveBeenCalledTimes(1)
    expect(screen.queryByText("Remove gx bugs")).toBeNull()
  })

  test("a touch pointer keeps n cancelling", () => {
    const req = openOnTouch()
    expect(confirm("Cancel")).toBeTruthy()
    fireEvent.keyDown(window, { key: "n" })
    expect(req.onConfirm).not.toHaveBeenCalled()
    expect(screen.queryByText("Remove gx bugs")).toBeNull()
  })
})

test("with no confirm open, y is not caught by the host", () => {
  renderThemed(<ConfirmHost />)
  const seen = vi.fn((e: KeyboardEvent) => e.defaultPrevented)
  window.addEventListener("keydown", seen)
  fireEvent.keyDown(window, { key: "y" })
  window.removeEventListener("keydown", seen)
  expect(seen).toHaveReturnedWith(false)
})

describe("an input body", () => {
  const input = { lines: ["Starts the ticket again."], input: { label: "Reason", required: true } }
  const field = () => screen.getByRole("textbox", { name: "Reason" })

  test("y and n are typing; the confirm button is off until there is text", () => {
    const req = open({ body: input, confirmLabel: "Start over" })
    expect(confirm(/^Start over/).hasAttribute("disabled")).toBe(true)
    fireEvent.keyDown(field(), { key: "y" })
    fireEvent.keyDown(field(), { key: "n" })
    expect(req.onConfirm).not.toHaveBeenCalled()
    expect(screen.getByText("Starts the ticket again.")).toBeTruthy()
    fireEvent.change(field(), { target: { value: "stale" } })
    expect(confirm(/^Start over/).hasAttribute("disabled")).toBe(false)
  })

  test.each([
    ["Cmd+Enter on Mac", true, { metaKey: true }],
    ["Ctrl+Enter off Mac", false, { ctrlKey: true }],
  ])("%s confirms with the typed text", (_, mac, mods) => {
    isMac.mockReturnValue(mac)
    const req = open({ body: input })
    fireEvent.change(field(), { target: { value: "stale" } })
    fireEvent.keyDown(field(), { key: "Enter", ...mods })
    expect(req.onConfirm).toHaveBeenCalledExactlyOnceWith("stale")
  })

  test("Cmd+Enter with an empty reason does nothing", () => {
    const req = open({ body: input })
    fireEvent.keyDown(field(), { key: "Enter", metaKey: true })
    expect(req.onConfirm).not.toHaveBeenCalled()
  })

  test("the field is a PromptBox named recovery-reason with the body's placeholder", () => {
    open({
      body: {
        ...input,
        input: { ...input.input, name: "recovery-reason", placeholder: "Why start over?" },
      },
    })
    const area = field() as HTMLTextAreaElement
    expect(area.name).toBe("recovery-reason")
    expect(area.placeholder).toBe("Why start over?")
    expect(area.getAttribute("autocomplete")).toBe("off")
    expect(screen.getByLabelText("Open the note in a large editor")).toBeTruthy()
  })

  test("with vi mode on the field is an editor, and y and n typed in it do nothing", async () => {
    const req = request({ body: input })
    renderThemed(
      <ConnectionContext.Provider value={viConnection()}>
        <ConfirmHost />
      </ConnectionContext.Provider>,
    )
    act(() => openConfirm(req))
    await expectViEditor("Reason")
    const editor = field()
    fireEvent.keyDown(editor, { key: "y" })
    fireEvent.keyDown(editor, { key: "n" })
    expect(req.onConfirm).not.toHaveBeenCalled()
    expect(screen.getByRole("alertdialog")).toBeTruthy()
  })

  test("Esc in the large editor leaves the confirm open; Done closes the editor; Esc in the field cancels", async () => {
    const req = open({ body: input })
    fireEvent.click(screen.getByLabelText("Open the note in a large editor"))
    const large = await findLargeEditor(`${req.title} reason`)
    fireEvent.keyDown(large, { key: "Escape" })
    expect(screen.getByRole("alertdialog")).toBeTruthy()
    fireEvent.click(screen.getByRole("button", { name: "Done" }))
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
    expect(screen.getByRole("alertdialog")).toBeTruthy()
    fireEvent.keyDown(field(), { key: "Escape" })
    expect(screen.queryByRole("alertdialog")).toBeNull()
  })

  describe("with vi mode on", () => {
    async function openWithVi() {
      const req = request({ body: input })
      renderThemed(
        <ConnectionContext.Provider value={viConnection()}>
          <ConfirmHost />
        </ConnectionContext.Provider>,
      )
      act(() => openConfirm(req))
      await expectViEditor("Reason")
      return req
    }

    async function openLarge(req: ConfirmRequest) {
      fireEvent.click(screen.getByLabelText("Open the note in a large editor"))
      return findLargeEditor(`${req.title} reason`)
    }

    test("Esc closes the popover and focus returns to its opener", async () => {
      await openWithVi()
      fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })
      await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
      await waitFor(() => expect(document.activeElement).toBe(anchor))
    })

    test("Esc in the large editor keeps the editor and the popover open", async () => {
      const large = await openLarge(await openWithVi())
      fireEvent.keyDown(large, { key: "Escape" })
      expect(screen.getByRole("dialog")).toBeTruthy()
      expect(screen.getByRole("alertdialog")).toBeTruthy()
    })

    test("a backdrop press closes only the editor", async () => {
      await openLarge(await openWithVi())
      const backdrop = screen.getByRole("dialog").parentElement!
      fireEvent.mouseDown(backdrop)
      fireEvent.click(backdrop)
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
      expect(screen.getByRole("alertdialog")).toBeTruthy()
    })
  })
})

describe("an async confirm", () => {
  const confirmNow = () => fireEvent.click(confirm(/^Remove/))

  test("keeps the popover open on a refusal and shows it as an alert", async () => {
    const onConfirm = vi.fn(async () => ({ refused: true, message: "The pause moved on." }))
    open({ onConfirm })
    confirmNow()
    expect((await screen.findByRole("alert")).textContent).toBe("The pause moved on.")
    expect(screen.getByRole("alertdialog")).toBeTruthy()
    expect(confirm(/^Remove/).hasAttribute("disabled")).toBe(false)
  })

  test("disables the confirm button while it runs, then closes on success", async () => {
    let finish: () => void = () => {}
    const onConfirm = vi.fn(() => new Promise<object>((r) => (finish = () => r({}))))
    open({ onConfirm })
    confirmNow()
    expect(confirm(/^Remove/).hasAttribute("disabled")).toBe(true)
    expect(screen.getByRole("alertdialog")).toBeTruthy()
    await act(async () => finish())
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  })

  test("a thrown write shows a reach error and stays open", async () => {
    open({ onConfirm: vi.fn(async () => Promise.reject(new Error("net"))) })
    confirmNow()
    expect((await screen.findByRole("alert")).textContent).toBe("Could not reach gx. Try again.")
  })
})

describe("a prepare step", () => {
  test("shows a spinner with the confirm off, then the result", async () => {
    let finish!: (b: ConfirmBody) => void
    const prepare = vi.fn(() => new Promise<ConfirmBody>((r) => (finish = r)))
    const req = open({ prepare })
    expect(screen.getByRole("status")).toBeTruthy()
    expect(confirm(/^Remove/).hasAttribute("disabled")).toBe(true)
    fireEvent.keyDown(window, { key: "y" })
    expect(req.onConfirm).not.toHaveBeenCalled()
    await act(async () => finish({ lines: [], warnings: ["Not merged to trunk."] }))
    expect(screen.getByText("Not merged to trunk.")).toBeTruthy()
    expect(confirm(/^Remove/).hasAttribute("disabled")).toBe(false)
    expect(req.onConfirm).not.toHaveBeenCalled()
  })

  test("a refusal closes the confirm and reports it", async () => {
    const req = open({ prepare: async () => ({ refused: true as const, message: "Not now." }) })
    await waitFor(() => expect(screen.queryByText("Remove gx bugs")).toBeNull())
    expect(showToast).toHaveBeenCalledWith(expect.objectContaining({ title: "Not now." }))
    expect(req.onConfirm).not.toHaveBeenCalled()
  })
})

test("a bulk request lists every row and counts them on the button", () => {
  const req = open({
    group: "lifecycle",
    danger: false,
    confirmLabel: "Stop 3",
    title: "Stop 3 sessions",
    body: { lines: [], rows: ["one", "two", "three"] },
  })
  expect(screen.getAllByRole("listitem").map((li) => li.textContent)).toEqual([
    "one",
    "two",
    "three",
  ])
  expect(screen.getAllByRole("alertdialog")).toHaveLength(1)
  fireEvent.click(confirm(/^Stop 3/))
  expect(req.onConfirm).toHaveBeenCalledTimes(1)
})

describe("the rebase confirm", () => {
  const tickets = [
    { id: "01", title: "first", running: true },
    { id: "02", title: "second" },
  ]
  const idle = tickets.map(({ id, title }) => ({ id, title }))

  /** Each preview read answers the next entry; writes are recorded. */
  function server(...previews: RebasePreview[]) {
    const writes: unknown[] = []
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url.includes("rebase-preview"))
          return Response.json({ rebase_preview: previews.shift() })
        writes.push({ url, body: JSON.parse(init?.body as string) })
        return Response.json({})
      }),
    )
    return writes
  }
  afterEach(() => vi.unstubAllGlobals())

  async function choose(over: Partial<Entity> = {}) {
    const epic: Entity = {
      kind: "epic",
      key: "p:epic-a",
      name: "epic-a",
      rebaseOffer: {},
      ...over,
    }
    const hook = renderHook(() => useActions(epic, { surface: { mode: "anchor", anchor } }))
    renderThemed(<ConfirmHost />)
    act(() => hook.result.current.get("rebase")!.run())
    await waitFor(() => expect(screen.queryByRole("status")).toBeNull())
  }
  const text = () => screen.getByRole("alertdialog").textContent
  const rows = () => screen.queryAllByRole("listitem").map((li) => li.textContent)

  test.each([false, true])("lists a running epic's tickets (remote branch %s)", async (remote) => {
    server({ tickets, remote_branch: remote })
    await choose()
    expect(screen.getByText("Rebase epic-a on main?")).toBeTruthy()
    expect(text()).toContain("gx stops 1 agent and saves its unfinished edits")
    expect(text()).toContain("the feature branch and 2 ticket branches on main")
    expect(text()).toContain("the epic runs again by itself")
    expect(rows()).toEqual(["01 first (running)", "02 second"])
    expect(text()?.includes("--force-with-lease")).toBe(remote)
  })

  test.each([false, true])("says an idle epic has no agents (remote branch %s)", async (remote) => {
    server({ tickets: idle, remote_branch: remote })
    await choose()
    expect(text()).toContain(
      "No agents are running. gx rebases the feature branch and 2 ticket branches on main.",
    )
    expect(rows()).toEqual([])
    expect(text()?.includes("--force-with-lease")).toBe(remote)
    expect(text()).not.toContain("gx stops")
  })

  test("counts and names an agent that has no moving branch", async () => {
    server({ tickets: idle, agents: [{ id: "09", title: "fix ci" }] })
    await choose()
    expect(text()).toContain("gx stops 1 agent and saves its unfinished edits")
    expect(text()).toContain("2 ticket branches on main")
    expect(text()).not.toContain("No agents are running")
    expect(rows()).toEqual(["01 first", "02 second", "09 fix ci (running)"])
  })

  test("names the open PR in the force-push warning", async () => {
    server({ remote_branch: true, pr_url: "https://x/pr/7" })
    await choose()
    expect(text()).toContain("https://x/pr/7")
  })

  test("Cancel writes nothing, and confirm starts the rebase once", async () => {
    const writes = server({ tickets }, { tickets })
    await choose()
    fireEvent.keyDown(window, { key: "n" })
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
    expect(writes).toEqual([])

    cleanup()
    await choose()
    fireEvent.keyDown(window, { key: "y" })
    fireEvent.keyDown(window, { key: "y" })
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
    expect(writes).toEqual([{ url: "/v1/epics/rebase", body: { address: "p:epic-a", state: "" } }])
  })

  test("reads the remote branch again at each confirm", async () => {
    server({ remote_branch: false }, { remote_branch: true })
    await choose()
    expect(text()).not.toContain("--force-with-lease")
    fireEvent.keyDown(window, { key: "n" })
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())

    cleanup()
    await choose()
    expect(text()).toContain("--force-with-lease")
  })
})

describe("on a phone", () => {
  const rects = { anchor: { top: 100, bottom: 130 }, card: 200 }
  const inputBody = { lines: ["Again."], input: { label: "Reason", required: true } }

  beforeEach(() => {
    rects.anchor = { top: 100, bottom: 130 }
    rects.card = 200
    vi.stubGlobal("visualViewport", {
      offsetTop: 0,
      height: 800,
      addEventListener() {},
      removeEventListener() {},
    })
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (
      this: HTMLElement,
    ) {
      if (this === anchor)
        return { ...rects.anchor, left: 300, right: 340, width: 40, height: 30 } as DOMRect
      return {
        top: 0,
        bottom: rects.card,
        left: 0,
        right: 0,
        width: 0,
        height: rects.card,
      } as DOMRect
    })
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  function openPhone(over: Partial<ConfirmRequest> = {}, wide = false) {
    const req = request(over)
    renderThemed(
      <WideContext.Provider value={wide}>
        <ConfirmHost />
      </WideContext.Provider>,
    )
    act(() => openConfirm(req))
    return req
  }
  const placement = () =>
    document.querySelector('[data-part="confirm-popover"]')?.getAttribute("data-side")

  test("a fitting confirm is a popover below a top anchor and above a bottom one", () => {
    openPhone()
    expect(screen.getByRole("alertdialog")).toBeTruthy()
    expect(placement()).toBe("below")
    act(() => closeConfirm())
    rects.anchor = { top: 700, bottom: 730 }
    act(() => openConfirm(request()))
    expect(placement()).toBe("above")
  })

  test("a confirm taller than both sides is the bottom sheet, with Cancel focused", () => {
    rects.card = 700
    openPhone()
    expect(screen.getByRole("dialog", { name: "Remove gx bugs" })).toBeTruthy()
    expect(screen.queryByRole("alertdialog")).toBeNull()
    expect(screen.getByTestId("grab-handle")).toBeTruthy()
    expect(document.activeElement).toBe(cancel())
  })

  test("the choice is kept when the body grows after the first full render", () => {
    openPhone({ body: inputBody })
    rects.card = 700
    fireEvent.change(screen.getByRole("textbox", { name: "Reason" }), { target: { value: "x" } })
    expect(screen.getByRole("alertdialog")).toBeTruthy()
  })

  test("a prepare step's spinner does not decide; the first full body does", async () => {
    rects.card = 60
    let finish!: (b: ConfirmBody) => void
    openPhone({ prepare: () => new Promise((r) => (finish = r)) })
    expect(screen.getByRole("alertdialog")).toBeTruthy()
    rects.card = 700
    await act(async () => finish({ lines: ["Long."] }))
    expect(screen.getByRole("dialog")).toBeTruthy()
  })

  test("the sheet keeps the keys: the reason field types, Cmd+Enter confirms", () => {
    rects.card = 700
    const req = openPhone({ body: inputBody })
    const field = screen.getByRole("textbox", { name: "Reason" })
    fireEvent.keyDown(field, { key: "y" })
    fireEvent.keyDown(field, { key: "n" })
    expect(req.onConfirm).not.toHaveBeenCalled()
    expect(confirm(/^Remove/).hasAttribute("disabled")).toBe(true)
    fireEvent.change(field, { target: { value: "why" } })
    fireEvent.keyDown(field, { key: "Enter", metaKey: true })
    expect(req.onConfirm).toHaveBeenCalledExactlyOnceWith("why")
  })

  test("Esc and n close the sheet, y confirms", () => {
    rects.card = 700
    const req = openPhone()
    fireEvent.keyDown(document.activeElement ?? window, { key: "Escape" })
    expect(screen.queryByRole("dialog")).toBeNull()
    act(() => openConfirm(request()))
    fireEvent.keyDown(window, { key: "n" })
    expect(screen.queryByRole("dialog")).toBeNull()
    expect(req.onConfirm).not.toHaveBeenCalled()
    act(() => openConfirm(request()))
    fireEvent.keyDown(window, { key: "y" })
    expect(screen.queryByRole("dialog")).toBeNull()
  })

  test("a wide screen never uses the sheet", () => {
    rects.card = 700
    openPhone({}, true)
    expect(screen.getByRole("alertdialog")).toBeTruthy()
  })
})
