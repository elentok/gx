import { EditorView } from "@codemirror/view"
import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { clearCommandListCache } from "../commands/useCommandList"
import { expectViEditor } from "../ui/expandable-text/testing"
import { brief, fakeDrafts, mount, stubBriefLayout } from "./ChatDraftPage.testutil"

// CodeMirror reads the platform once, when it loads, so a Mac needs its own file.
vi.hoisted(() => {
  Object.defineProperty(navigator, "platform", { configurable: true, value: "MacIntel" })
})

let layout: ReturnType<typeof stubBriefLayout> | undefined

afterEach(() => {
  cleanup()
  layout?.restore()
  clearCommandListCache()
})

test("on a Mac, Cmd+Enter with the vi editor's menu open starts the chat once", async () => {
  layout = stubBriefLayout()
  const fake = fakeDrafts({ brief: "", folder: "source", dir: "/r/gx" })
  await mount(fake, true, undefined, true, {
    fetchCommands: async () => ({
      entries: [
        { name: "review", aliases: [], arg_hint: "", description: "(test)", source: "project" },
      ],
      degraded: false,
    }),
  })
  await expectViEditor("Brief")
  await act(async () => {
    EditorView.findFromDOM(brief())!.dispatch({
      changes: { from: 0, insert: "/" },
      selection: { anchor: 1 },
    })
  })
  expect(screen.getByRole("listbox", { name: "Commands" })).toBeTruthy()
  await act(async () => void fireEvent.keyDown(brief(), { key: "Enter", metaKey: true }))
  expect(fake.start).toHaveBeenCalledTimes(1)
})
