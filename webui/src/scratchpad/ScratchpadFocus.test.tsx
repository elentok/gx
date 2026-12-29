import { act, cleanup, fireEvent, render, screen } from "@testing-library/react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { session } from "../agents/agentsTestKit"
import { DraftModelPicker } from "../page/design/DraftModelPicker"
import { closeModelPicker, openModelPicker } from "../shell/modelPickerOpen"
import { useIsTopLayer } from "../ui/modal/layers"
import { renderThemed } from "../ui/render"
import { setScratchpadOpen } from "./openStore"
import { fakeScratchpad, renderShell } from "./Scratchpad.testutil"

afterEach(() => {
  act(() => setScratchpadOpen(false))
  act(() => closeModelPicker())
  cleanup()
  document.body.innerHTML = ""
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  sessionStorage.clear()
})

const NOTE = "a saved note"
const button = () => screen.getByRole("button", { name: "Scratchpad" })
const region = () => screen.queryByRole("region", { name: "Scratchpad" })
const textbox = () => screen.findByRole<HTMLTextAreaElement>("textbox", { name: "Scratchpad" })

function addBody(html: string) {
  const host = document.createElement("div")
  host.innerHTML = html
  document.body.append(host)
  return host.firstElementChild as HTMLElement
}

/** Focuses the header button and clicks it, as a mouse or keyboard press does. */
function openByButton() {
  button().focus()
  fireEvent.click(button())
}

function setup(text = NOTE) {
  const client = fakeScratchpad(text)
  renderShell(client)
  return client
}

/** A read that answers only when the test says so. */
function lateRead() {
  const client = fakeScratchpad(NOTE)
  let arrive = () => {}
  client.read.mockImplementation(
    () =>
      new Promise((resolve) => {
        arrive = () => resolve({ kind: "ok", draft: { text: NOTE, revision: 1 } })
      }),
  )
  renderShell(client)
  return () => act(async () => arrive())
}

function expectCaretAtEnd(field: HTMLTextAreaElement) {
  expect(document.activeElement).toBe(field)
  expect([field.selectionStart, field.selectionEnd]).toEqual([NOTE.length, NOTE.length])
}

// Stands for a dialog or menu over the window.
function Layer() {
  useIsTopLayer()
  return null
}

describe("Escape", () => {
  async function openAndListen() {
    setup()
    openByButton()
    const field = await textbox()
    const onWindow = vi.fn()
    const onDocument = vi.fn()
    window.addEventListener("keydown", onWindow)
    document.addEventListener("keydown", onDocument)
    const press = (key: string) => fireEvent.keyDown(field, { key })
    const done = () => {
      window.removeEventListener("keydown", onWindow)
      document.removeEventListener("keydown", onDocument)
    }
    return { press, onWindow, onDocument, done }
  }

  test("inside never reaches the page and leaves the window open", async () => {
    const { press, onWindow, onDocument, done } = await openAndListen()
    press("Escape")
    expect(onDocument).not.toHaveBeenCalled()
    expect(onWindow).not.toHaveBeenCalled()
    expect(region()).toBeTruthy()
    press("a")
    expect(onDocument).toHaveBeenCalledTimes(1)
    done()
  })

  test("inside reaches a layer over the window", async () => {
    const { press, onWindow, onDocument, done } = await openAndListen()
    render(<Layer />)
    press("Escape")
    expect(onDocument).toHaveBeenCalledTimes(1)
    expect(onWindow).toHaveBeenCalledTimes(1)
    done()
  })

  const pressEscape = async (target: Element) => {
    // The popover starts to watch for Escape after it mounts.
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)))
    fireEvent.keyDown(target, { key: "Escape" })
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)))
  }

  async function openChatPicker() {
    addBody('<button data-model-button="s1">Model</button>')
    act(() =>
      openModelPicker({
        session: { ...session("s1", "gamma"), status: { state: "idle" } },
        fetchModels: async () => null,
      }),
    )
    return screen.findByRole("dialog", { name: /model/i })
  }

  async function openDraftPicker() {
    renderThemed(
      <DraftModelPicker
        settings={{ harness: "claude", model: "", effort: "" }}
        tree={undefined}
        defaults={{ model: "", effort: "" }}
        mode={{ kind: "chat" }}
        onChange={() => {}}
        fetchModels={async () => null}
      />,
    )
    fireEvent.click(screen.getByTestId("draft-model-button"))
    return screen.findAllByRole("dialog")
  }

  describe.each([
    ["the model picker", openChatPicker],
    ["the draft model picker", openDraftPicker],
  ])("with %s open", (_, openPicker) => {
    test("inside leaves it open", async () => {
      setup()
      openByButton()
      const field = await textbox()
      await openPicker()
      await pressEscape(field)
      expect(screen.queryAllByRole("dialog")).not.toEqual([])
    })

    test("on the page closes it", async () => {
      setup()
      openByButton()
      await textbox()
      await openPicker()
      await pressEscape(document.body)
      await vi.waitFor(() => expect(screen.queryAllByRole("dialog")).toEqual([]))
    })
  })
})

describe("opening", () => {
  test("by button puts the caret at the end of the text", async () => {
    setup()
    openByButton()
    expectCaretAtEnd(await textbox())
  })

  test("by the direct key puts the caret at the end of the text", async () => {
    setup()
    vi.spyOn(navigator, "platform", "get").mockReturnValue("Linux x86_64")
    fireEvent.keyDown(window, { key: "o", ctrlKey: true })
    expectCaretAtEnd(await textbox())
  })

  test("by Leader n puts the caret at the end of the text", async () => {
    vi.spyOn(navigator, "platform", "get").mockReturnValue("Linux x86_64")
    renderShell(fakeScratchpad(NOTE), "desktop", { leader_key: "ctrl+e" })
    fireEvent.keyDown(window, { key: "e", code: "KeyE", ctrlKey: true })
    fireEvent.keyDown(window, { key: "n", code: "KeyN" })
    expectCaretAtEnd(await textbox())
  })

  test("waits on the window until the text arrives", async () => {
    const arrive = lateRead()
    openByButton()
    expect(document.activeElement).toBe(region())
    await arrive()
    expectCaretAtEnd(await textbox())
  })

  test("leaves focus alone when the person moved it while loading", async () => {
    const arrive = lateRead()
    openByButton()
    const elsewhere = addBody("<input />")
    elsewhere.focus()
    await arrive()
    await textbox()
    expect(document.activeElement).toBe(elsewhere)
  })

  test("on a touch device focuses the window, not the text", async () => {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: query === "(pointer: coarse)" || query.startsWith("(min-width"),
      addEventListener: () => {},
      removeEventListener: () => {},
    }))
    setup()
    openByButton()
    await textbox()
    expect(document.activeElement).toBe(region())
  })

  test("after a reload takes no focus", async () => {
    sessionStorage.setItem("gx.scratchpad.open", "1")
    setup()
    await textbox()
    expect(document.activeElement).toBe(document.body)
  })
})

describe("closing", () => {
  const close = () => fireEvent.click(screen.getByRole("button", { name: "Close Scratchpad" }))

  async function openFrom(opener: HTMLElement) {
    setup()
    opener.focus()
    act(() => setScratchpadOpen(true))
    ;(await textbox()).focus()
  }

  test("from inside returns focus to the opener", async () => {
    const opener = addBody("<button>before</button>")
    await openFrom(opener)
    close()
    expect(region()).toBeNull()
    expect(document.activeElement).toBe(opener)
  })

  test("from inside goes to the main heading when the opener is gone", async () => {
    const heading = addBody('<h1 data-main-heading tabindex="-1">Page</h1>')
    const opener = addBody("<button>before</button>")
    await openFrom(opener)
    opener.remove()
    close()
    expect(document.activeElement).toBe(heading)
  })

  test("from inside goes to the main heading when nothing had focus", async () => {
    const heading = addBody('<h1 data-main-heading tabindex="-1">Page</h1>')
    await openFrom(document.body)
    close()
    expect(document.activeElement).toBe(heading)
  })

  test("with focus on the page moves nothing", async () => {
    addBody('<h1 data-main-heading tabindex="-1">Page</h1>')
    await openFrom(addBody("<button>before</button>"))
    const elsewhere = addBody("<input />")
    elsewhere.focus()
    act(() => setScratchpadOpen(false))
    expect(document.activeElement).toBe(elsewhere)
  })

  test("after the palette opened it returns to what had focus before the palette", async () => {
    vi.spyOn(navigator, "platform", "get").mockReturnValue("Linux x86_64")
    setup()
    const opener = addBody("<button>before</button>")
    opener.focus()
    fireEvent.keyDown(window, { key: "p", ctrlKey: true })
    const search = screen.getByRole("combobox")
    fireEvent.change(search, { target: { value: "Scratchpad" } })
    fireEvent.keyDown(search, { key: "Enter" })
    expectCaretAtEnd(await textbox())
    close()
    expect(document.activeElement).toBe(opener)
  })
})
