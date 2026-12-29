import { EditorView } from "@codemirror/view"
import { getCM, Vim } from "@replit/codemirror-vim"
import { ChakraProvider } from "@chakra-ui/react"
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { useState } from "react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { renderThemed } from "../render"
import { system } from "../theme"
import { AppToaster } from "../toaster"
import { ProseEditor } from "./ProseEditor"

afterEach(cleanup)

type Options = Partial<Parameters<typeof ProseEditor>[0]>

function Host({ options }: { options: Options }) {
  const [value, setValue] = useState("")
  return (
    <ProseEditor
      label="Notes"
      placeholder="Type here"
      name="notes"
      viMode={false}
      {...options}
      value={value}
      onChange={setValue}
    />
  )
}

function mount(options: Options = {}) {
  const r = renderThemed(<Host options={options} />)
  return (next: Options) =>
    r.rerender(
      <ChakraProvider value={system}>
        <Host options={next} />
        <AppToaster />
      </ChakraProvider>,
    )
}

/** The lazy vi editor, once it has mounted. */
async function viView() {
  const view = await waitFor(() => {
    const found = EditorView.findFromDOM(screen.getByRole("textbox", { name: "Notes" }))
    if (!found) throw new Error("waiting for the vi editor")
    return found
  })
  return view
}

// Ctrl: CodeMirror reads Mod as Ctrl outside a Mac.
const cmdEnter = () =>
  fireEvent.keyDown(screen.getByRole("textbox"), { key: "Enter", ctrlKey: true })

test("with vi mode off it is a text box with the caller's label, placeholder and name", () => {
  mount()
  const box = screen.getByRole("textbox", { name: "Notes" })
  expect(box.tagName).toBe("TEXTAREA")
  expect(box.getAttribute("placeholder")).toBe("Type here")
  expect(box.getAttribute("name")).toBe("notes")
})

test("switching to vi mode and back keeps the text", async () => {
  const set = mount()
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "kept text" } })
  set({ viMode: true })
  const view = await viView()
  expect(view.state.doc.toString()).toBe("kept text")
  set({ viMode: false })
  expect(screen.getByRole<HTMLTextAreaElement>("textbox").value).toBe("kept text")
})

test("ZZ in normal mode runs the close action", async () => {
  const onClose = vi.fn()
  mount({ viMode: true, onClose })
  const view = await viView()
  for (const key of ["<Esc>", "Z", "Z"]) act(() => void Vim.handleKey(getCM(view)!, key, "user"))
  expect(onClose).toHaveBeenCalledOnce()
})

describe.each([false, true])("vi mode %s", (viMode) => {
  const ready = async () => {
    if (viMode) await viView()
  }

  test("Cmd+Enter submits", async () => {
    const onSubmit = vi.fn()
    mount({ viMode, onSubmit })
    await ready()
    cmdEnter()
    expect(onSubmit).toHaveBeenCalledOnce()
  })

  test("a key the key hook takes does not also submit", async () => {
    const onSubmit = vi.fn()
    const onKeyDown = vi.fn(() => true)
    mount({ viMode, onSubmit, onKeyDown })
    await ready()
    cmdEnter()
    expect(onKeyDown).toHaveBeenCalled()
    expect(onSubmit).not.toHaveBeenCalled()
  })

  test("with no submit action Cmd+Enter does nothing", async () => {
    mount({ viMode })
    await ready()
    cmdEnter()
    const box = screen.getByRole("textbox", { name: "Notes" })
    expect(
      viMode ? (await viView()).state.doc.toString() : (box as HTMLTextAreaElement).value,
    ).toBe("")
  })
})
