import { ChakraProvider } from "@chakra-ui/react"
import {
  cleanup,
  fireEvent,
  render as renderUi,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import { MemoryRouter } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection } from "../connection"
import type { InterruptSession, NextPromptCall } from "../design/open"
import type { PostPrompt } from "../design/prompt"
import type { SessionInfo } from "../generated/server"
import { typeInLargeEditor } from "../ui/expandable-text/testing"
import { renderThemed } from "../ui/render"
import { system } from "../ui/theme"
import { toaster } from "../ui/toaster"
import { WideContext } from "../useWide"
import type { HistoryCalls } from "../history/useSessionHistory"
import { AgentComposer } from "./AgentComposer"

afterEach(() => {
  cleanup()
  localStorage.clear()
})

const session = (state = "idle"): SessionInfo => ({
  id: "s-a",
  project: "gx",
  dir: "/x",
  harness: "claude",
  ticket: "gx:a/01",
  status: { state } as SessionInfo["status"],
  status_changed_at: new Date().toISOString(),
  run_started_at: new Date().toISOString(),
  unread: {},
  actionable: {},
  auto_advance: true,
  auto_queue: false,
  cost_orange_limit: 5,
  cost_red_limit: 15,
})

function render(
  over: {
    s?: SessionInfo
    connected?: boolean
    post?: PostPrompt
    reason?: string
    wide?: boolean
    historyCalls?: HistoryCalls
    nextCall?: NextPromptCall
    onSent?: (text: string, images: string[], queued?: boolean) => void
    insetActions?: boolean
  } = {},
) {
  return renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter>
        <WideContext.Provider value={over.wide ?? true}>
          <AgentComposer
            session={over.s ?? session()}
            connected={over.connected ?? true}
            post={over.post}
            reason={over.reason}
            historyCalls={over.historyCalls}
            nextCall={over.nextCall}
            onSent={over.onSent}
            insetActions={over.insetActions}
          />
        </WideContext.Provider>
      </MemoryRouter>
    </ConnectionContext.Provider>,
  )
}

const connState = { connected: true }
const conn = { getState: () => connState, subscribe: () => () => {} } as unknown as Connection

const box = () => screen.getByRole("textbox", { name: "Message" })
const send = () => screen.getByRole("button", { name: "Send" })

test("the Composer form is the shared composer card", () => {
  render()
  const form = screen.getByRole("form", { name: "Composer" })
  expect(form.hasAttribute("data-composer-card")).toBe(true)
})

test("the card has a 16px radius; the note area has 12px side padding", () => {
  render({ reason: "Why it is off" })
  const form = screen.getByRole("form", { name: "Composer" })
  expect(form.getAttribute("data-card-radius")).toBe("16")
  expect(form.querySelector("[data-note-area]")?.getAttribute("data-pad-x")).toBe("12")
})

test("the box is open with Send beside it and none of the design parts", () => {
  render({ reason: "Why it is off" })
  expect(box()).toBeTruthy()
  expect(box().getAttribute("autocomplete")).toBe("off")
  expect(box().getAttribute("name")).toBe("chat-message")
  expect(send()).toBeTruthy()
  expect(screen.getByText("Why it is off")).toBeTruthy()
  for (const name of [/Auto/, /Continue/, /Stop/, /Note/]) {
    expect(screen.queryByRole("button", { name })).toBeNull()
  }
})

test("the footer shows the model, plus the badge once there is a count", () => {
  const { unmount } = render({ s: { ...session(), model: "claude-opus-4-7", effort: "high" } })
  expect(screen.getByTestId("header-model").textContent).toBe("Opus 4.7")
  expect(screen.queryByRole("button", { name: "Context" })).toBeNull()
  unmount()
  render({
    s: { ...session(), context_tokens: 70_000, context_level: "green", context_ceiling: 200_000 },
  })
  expect(screen.getByRole("button", { name: "Context" }).textContent).toBe("70K")
})

test("Send is off while empty and on once there is text", () => {
  render()
  expect((send() as HTMLButtonElement).disabled).toBe(true)
  fireEvent.change(box(), { target: { value: "hi" } })
  expect((send() as HTMLButtonElement).disabled).toBe(false)
})

test("Send is off when not connected, but the box stays editable", () => {
  render({ connected: false })
  fireEvent.change(box(), { target: { value: "hi" } })
  expect((box() as HTMLTextAreaElement).value).toBe("hi")
  expect((box() as HTMLTextAreaElement).disabled).toBe(false)
  expect((send() as HTMLButtonElement).disabled).toBe(true)
})

test("a Working session swaps Send for Interrupt, posting the state token after a confirm; the box stays editable", async () => {
  const interrupt = vi.fn(async () => ({ ok: true })) as unknown as InterruptSession
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter>
        <WideContext.Provider value={true}>
          <AgentComposer session={session("working")} connected interrupt={interrupt} />
        </WideContext.Provider>
      </MemoryRouter>
    </ConnectionContext.Provider>,
  )
  fireEvent.change(box(), { target: { value: "hi" } })
  expect((box() as HTMLTextAreaElement).value).toBe("hi")
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull()
  expect(screen.getByRole("button", { name: "Send next" })).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Stop" }))
  const confirm = await screen.findByRole("alertdialog", { name: "Stop the agent?" })
  expect(interrupt).not.toHaveBeenCalled()
  fireEvent.click(within(confirm).getByRole("button", { name: "Stop" }))
  await waitFor(() => expect(interrupt).toHaveBeenCalled())
  const body = (interrupt as unknown as { mock: { calls: { id: string; state: string }[][] } }).mock
    .calls[0][0]
  expect(body.id).toBe("s-a")
  expect(body.state).toMatch(/^s-a:working:\d+$/)
})

test("Esc opens the confirm in this composer, from the message box", async () => {
  render({ s: session("working") })
  box().focus()
  fireEvent.keyDown(box(), { key: "Escape" })
  expect(await screen.findByRole("alertdialog", { name: "Stop the agent?" })).toBeTruthy()
})

test("a refused send shows its reason inline only, no toast, and keeps the draft", async () => {
  const toast = vi.spyOn(toaster, "create")
  const post = vi.fn(async () => ({
    refused: true,
    message: "text may not start with !",
  })) as unknown as PostPrompt
  render({ post })
  fireEvent.change(box(), { target: { value: "!ls" } })
  fireEvent.click(send())
  expect(await screen.findByText("text may not start with !")).toBeTruthy()
  expect(toast).not.toHaveBeenCalled()
  expect((box() as HTMLTextAreaElement).value).toBe("!ls")
  toast.mockRestore()
})

test("a refused send shows Retry that resends the edited draft", async () => {
  const post = vi
    .fn()
    .mockResolvedValueOnce({ refused: true, message: "the agent refused" })
    .mockResolvedValue({ refused: false }) as unknown as PostPrompt
  render({ post })
  fireEvent.change(box(), { target: { value: "first" } })
  fireEvent.click(send())
  const line = await screen.findByRole("alert")
  fireEvent.change(box(), { target: { value: "second" } })
  fireEvent.click(within(line).getByRole("button", { name: "Retry" }))
  await waitFor(() => expect(post).toHaveBeenCalledTimes(2))
  expect((post as unknown as ReturnType<typeof vi.fn>).mock.calls[1][0]).toMatchObject({
    text: "second",
  })
})

const HINT = "Codex skills start with $. Type $gx-... instead."
const codex = (): SessionInfo => ({ ...session(), harness: "codex" })

test("the $ hint shows for a Codex /gx- draft, not for Claude or other drafts", () => {
  render({ s: codex() })
  fireEvent.change(box(), { target: { value: "/gx-design x" } })
  expect(screen.getByText(HINT)).toBeTruthy()
  fireEvent.change(box(), { target: { value: "/clear" } })
  expect(screen.queryByText(HINT)).toBeNull()
  fireEvent.change(box(), { target: { value: "$gx-design x" } })
  expect(screen.queryByText(HINT)).toBeNull()
  cleanup()
  render()
  fireEvent.change(box(), { target: { value: "/gx-design x" } })
  expect(screen.queryByText(HINT)).toBeNull()
})

test("the $ hint yields to a refusal line", async () => {
  const post = vi.fn(async () => ({
    refused: true,
    message: "text may not start with !",
  })) as unknown as PostPrompt
  render({ s: codex(), post })
  fireEvent.change(box(), { target: { value: "/gx-design x" } })
  fireEvent.click(send())
  expect(await screen.findByText("text may not start with !")).toBeTruthy()
  expect(screen.queryByText(HINT)).toBeNull()
})

test("Send is off while a send is pending, then clears the box", async () => {
  let release: (v: { refused: false }) => void = () => {}
  const post = vi.fn(
    () => new Promise<{ refused: false }>((r) => (release = r)),
  ) as unknown as PostPrompt
  render({ post })
  fireEvent.change(box(), { target: { value: "hi" } })
  fireEvent.click(send())
  await waitFor(() => expect((send() as HTMLButtonElement).disabled).toBe(true))
  expect(post).toHaveBeenCalledWith(expect.objectContaining({ id: "s-a", text: "hi" }))
  release({ refused: false })
  await waitFor(() => expect((box() as HTMLTextAreaElement).value).toBe(""))
})

const ok = { refused: false } as Awaited<ReturnType<PostPrompt>>
const cmdEnter = (el: HTMLElement, mod: "metaKey" | "ctrlKey" = "metaKey") =>
  fireEvent.keyDown(el, { key: "Enter", [mod]: true })

test("the placeholder is neutral (iOS reads names as contact fields) and the card has the mock's 1px border", () => {
  render()
  const field = box() as HTMLTextAreaElement
  expect(field.placeholder).toBe("Message")
  for (const text of [field.placeholder, field.name, "Message"]) expect(text).not.toMatch(/name/i)
  expect(getComputedStyle(screen.getByRole("form", { name: "Composer" })).borderTopWidth).toBe(
    "1px",
  )
})

test("Cmd or Ctrl+Enter sends like the Send button", async () => {
  for (const mod of ["metaKey", "ctrlKey"] as const) {
    const post = vi.fn<PostPrompt>(async () => ok)
    render({ post })
    fireEvent.change(box(), { target: { value: "hello" } })
    cmdEnter(box(), mod)
    await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
    expect(post).toHaveBeenCalledWith({ id: "s-a", text: "hello" })
    await waitFor(() => expect((box() as HTMLTextAreaElement).value).toBe(""))
    cleanup()
    localStorage.clear()
  }
})

test("the key does nothing while Send is disabled", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  cmdEnter(box())
  fireEvent.change(box(), { target: { value: "  " } })
  cmdEnter(box())
  cleanup()
  const offline = vi.fn<PostPrompt>(async () => ok)
  render({ post: offline, connected: false })
  fireEvent.change(box(), { target: { value: "hello" } })
  cmdEnter(box())
  await new Promise((r) => setTimeout(r, 20))
  expect(post).not.toHaveBeenCalled()
  expect(offline).not.toHaveBeenCalled()
})

test("the key in the large editor sends on a wide screen and does nothing on a narrow one", async () => {
  for (const wide of [true, false]) {
    const post = vi.fn<PostPrompt>(async () => ok)
    render({ post, wide })
    fireEvent.change(box(), { target: { value: "hello" } })
    fireEvent.click(screen.getByLabelText("Open the note in a large editor"))
    const editor = await screen.findByRole("textbox", { name: /text$/ })
    fireEvent.keyDown(editor, { key: "Enter", ctrlKey: true })
    if (wide) await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
    else {
      await new Promise((r) => setTimeout(r, 20))
      expect(post).not.toHaveBeenCalled()
      expect(screen.getByRole("dialog")).toBeTruthy()
    }
    cleanup()
    localStorage.clear()
  }
})

test("plain Enter adds a newline and does not send", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  fireEvent.change(box(), { target: { value: "hello" } })
  expect(fireEvent.keyDown(box(), { key: "Enter" })).toBe(true)
  await new Promise((r) => setTimeout(r, 20))
  expect(post).not.toHaveBeenCalled()
})

test("the Message field has an expand button and its editor is titled for the session", async () => {
  render()
  fireEvent.click(screen.getByRole("button", { name: "Open the note in a large editor" }))
  const dialog = screen.getByRole("dialog")
  expect(dialog.getAttribute("aria-label")).toBe("Message")
  // The card has the header band, Add image and Send, as on Design.
  expect(within(dialog).getByRole("button", { name: "Add file" })).toBeTruthy()
  expect(within(dialog).getByRole("button", { name: "Send" })).toBeTruthy()
  expect(dialog.querySelector('[data-mock-part="composer"]')).toBeTruthy()
  await typeInLargeEditor(`Message to ${session().id}`, "from editor")
  expect((box() as HTMLTextAreaElement).value).toBe("from editor")
})

test("the narrow layout ignores the key", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post, wide: false })
  fireEvent.change(box(), { target: { value: "hello" } })
  cmdEnter(box())
  await new Promise((r) => setTimeout(r, 20))
  expect(post).not.toHaveBeenCalled()
})

const uploads = vi.hoisted(() => ({ upload: vi.fn() }))
vi.mock("../design/sessionImages", () => ({
  uploadSessionImage: uploads.upload,
  deleteSessionImage: vi.fn(async () => ({})),
  sessionImageUrl: (_s: string, id: string) => `/img/${id}`,
}))

const pngFile = () =>
  new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])], "a.png", {
    type: "image/png",
  })

test("Add image works while the session is busy and Send stays off until the upload is ready", async () => {
  let finish: (saved: { id: string }) => void = () => undefined
  uploads.upload.mockReturnValueOnce(new Promise<{ id: string }>((r) => (finish = r)))
  render({ s: session("running") })
  fireEvent.change(box(), { target: { value: "hi" } })
  fireEvent.change(screen.getByTestId("image-input"), { target: { files: [pngFile()] } })
  await screen.findByLabelText("Uploading")
  expect(screen.getByText("1 uploading")).toBeTruthy()
  expect((send() as HTMLButtonElement).disabled).toBe(true)
  finish({ id: "i1" })
  await screen.findByRole("button", { name: "1 image. Review images" })
})

test("Send stays off while an image failed", async () => {
  uploads.upload.mockRejectedValueOnce(new Error("Upload failed"))
  render()
  fireEvent.change(box(), { target: { value: "hi" } })
  fireEvent.change(screen.getByTestId("image-input"), { target: { files: [pngFile()] } })
  await screen.findByText("1 image failed to upload. Retry or remove it to send.")
  expect((send() as HTMLButtonElement).disabled).toBe(true)
})

async function addImages(...ids: string[]) {
  for (const id of ids) {
    uploads.upload.mockResolvedValueOnce({ id })
    fireEvent.change(screen.getByTestId("image-input"), { target: { files: [pngFile()] } })
  }
  await screen.findByRole("button", { name: reviewName(ids.length) })
}

const reviewName = (n: number) => `${n} ${n === 1 ? "image" : "images"}. Review images`

test("a ready image with no text turns Send on and the post carries the ids in attach order", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  await addImages("i1", "i2")
  expect((send() as HTMLButtonElement).disabled).toBe(false)
  fireEvent.click(send())
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post.mock.calls[0][0]).toMatchObject({ text: "", images: ["i1", "i2"] })
  await waitFor(() => expect(screen.queryByRole("button", { name: /Review images/ })).toBeNull())
})

test("the key sends an images-only message on a wide screen", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  await addImages("i1")
  cmdEnter(box())
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post.mock.calls[0][0].images).toEqual(["i1"])
})

test("a refused send keeps the images and the text", async () => {
  const post = vi.fn(async () => ({ refused: true, message: "nope" })) as unknown as PostPrompt
  render({ post })
  fireEvent.change(box(), { target: { value: "hi" } })
  await addImages("i1")
  fireEvent.click(send())
  await screen.findByText("nope")
  expect(screen.getByRole("button", { name: reviewName(1) })).toBeTruthy()
  expect((box() as HTMLTextAreaElement).value).toBe("hi")
})

test("a text-only post has no images field", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  fireEvent.change(box(), { target: { value: "hi" } })
  fireEvent.click(send())
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect("images" in post.mock.calls[0][0]).toBe(false)
})

const chat = (over: Partial<SessionInfo> = {}): SessionInfo => ({
  ...session(),
  ticket: "",
  offers_history: true,
  ...over,
})

test("no History button when the session does not offer History", () => {
  render({ s: chat({ offers_history: false }) })
  expect(screen.queryByRole("button", { name: "History" })).toBeNull()
})

const entry = {
  id: "e1",
  text: "old msg",
  slug: "",
  project: "gx",
  name: "",
  composer: "chat",
  savedAt: new Date().toISOString(),
  imageCount: 0,
  imagesDropped: false,
  harness: "",
  model: "",
  effort: "",
}
const fakeCalls = () => ({
  list: vi.fn(async () => ({ list: "sent", max: 50, entries: [entry] })),
  pick: vi.fn(async () => ({ text: "old msg", images: ["n1"], notices: ["1 image missing"] })),
})

test("no History button on a ticket agent", () => {
  render({})
  expect(screen.queryByRole("button", { name: "History" })).toBeNull()
})

const openHistory = async () => {
  fireEvent.click(screen.getByRole("button", { name: "Composer menu" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "History" }))
}

test("the menu button sits in the header band and only a session with History has one", () => {
  render({ s: chat() })
  const band = document.querySelector("[data-composer-band]")!
  expect(within(band as HTMLElement).getByRole("button", { name: "Composer menu" })).toBeTruthy()
  expect(
    within(band as HTMLElement).getByRole("button", { name: "Open the note in a large editor" }),
  ).toBeTruthy()
  cleanup()
  render({ s: chat({ offers_history: false }) })
  expect(screen.queryByRole("button", { name: "Composer menu" })).toBeNull()
})

test("the band comes before the text box in the card", () => {
  render({ s: chat() })
  const band = document.querySelector("[data-composer-band]")!
  expect(band.compareDocumentPosition(box()) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test.each([false, true])(
  "with wide %s Send and Send next are filled 44px squares, Interrupt is a pill",
  (wide) => {
    const part = (name: string) => screen.getByRole("button", { name })
    render({ s: chat(), wide })
    expect(getComputedStyle(part("Add file")).height).toBe("44px")
    expect(getComputedStyle(part("Add file")).width).toBe("32px")
    expect(getComputedStyle(part("Send")).height).toBe("44px")
    expect(getComputedStyle(part("Send")).width).toBe("44px")
    expect(getComputedStyle(part("Send")).borderRadius).toBe("var(--chakra-radii-box)")
    expect(part("Send").getAttribute("data-send-slot")).toBe("square")
    expect(part("Send").getAttribute("data-emphasis")).toBe("main")
    cleanup()
    render({ s: chat({ status: { state: "working" } as SessionInfo["status"] }), wide })
    // Stop sits in the working card, the mock's 32px outlined pill.
    expect(getComputedStyle(part("Stop")).height).toBe("32px")
    expect(getComputedStyle(part("Send next")).height).toBe("44px")
    expect(getComputedStyle(part("Send next")).borderRadius).toBe("var(--chakra-radii-box)")
    expect(part("Stop").getAttribute("data-send-slot")).toBe("pill")
    expect(part("Send next").getAttribute("data-send-slot")).toBe("square")
    expect(getComputedStyle(part("Send next")).width).toBe("44px")
    expect(part("Send next").textContent).toBe("")
  },
)

test("the key hint sits beside Send on a wide screen, names the platform key and is absent on a phone", () => {
  vi.spyOn(navigator, "platform", "get").mockReturnValue("MacIntel")
  render({ s: chat() })
  expect(document.querySelector("[data-send-hint]")?.textContent).toContain("⌘")
  cleanup()
  vi.spyOn(navigator, "platform", "get").mockReturnValue("Win32")
  render({ s: chat() })
  expect(document.querySelector("[data-send-hint]")?.textContent).toContain("Ctrl")
  cleanup()
  render({ s: chat(), wide: false })
  expect(document.querySelector("[data-send-hint]")).toBeNull()
})

test("the bottom row has 14px above and 10px on the sides and below", () => {
  render({ s: chat() })
  const row = document.querySelector<HTMLElement>("[data-composer-row]")!
  const style = getComputedStyle(row)
  expect([style.paddingTop, style.paddingLeft, style.paddingRight, style.paddingBottom]).toEqual([
    "14px",
    "10px",
    "10px",
    "10px",
  ])
})

test("a pick sends the unsent content, fills text and images, shows notices, focuses the box", async () => {
  const c = fakeCalls()
  render({ s: chat(), historyCalls: c as unknown as HistoryCalls })
  fireEvent.change(box(), { target: { value: "unsent" } })
  await openHistory()
  fireEvent.click(await screen.findByText("old msg"))
  await screen.findByText("1 image missing")
  expect(c.list).toHaveBeenCalledWith({ list: "sent" })
  expect(c.pick).toHaveBeenCalledWith({
    session_id: "s-a",
    entry_id: "e1",
    text: "unsent",
    images: [],
  })
  await waitFor(() => expect((box() as HTMLTextAreaElement).value).toBe("old msg"))
  await waitFor(() =>
    expect(JSON.parse(localStorage.getItem("gx.draft.images.s-a") ?? "[]")[0].id).toBe("n1"),
  )
  await waitFor(() => expect(localStorage.getItem("gx.draft.composer.s-a")).toContain("old msg"))
  await waitFor(() => expect(screen.queryByRole("option")).toBeNull())
  await waitFor(() => expect(document.activeElement).toBe(box()))
})

test("a picked entry shows its file chips below the missing-files notice", async () => {
  const c = {
    list: fakeCalls().list,
    pick: vi.fn(async () => ({
      text: "old msg",
      images: ["f1"],
      files: [{ id: "f1", name: "server.log", size: 49152 }],
      notices: ["2 files missing"],
    })),
  }
  render({ s: chat(), historyCalls: c as unknown as HistoryCalls })
  await openHistory()
  fireEvent.click(await screen.findByText("old msg"))
  const notice = await screen.findByText("2 files missing")
  const chip = await screen.findByTitle("server.log")
  expect(notice.compareDocumentPosition(chip) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test("with an upload in flight the popup shows Saving… and restores nothing until it ends", async () => {
  let finish: (saved: { id: string }) => void = () => undefined
  uploads.upload.mockReturnValueOnce(new Promise<{ id: string }>((r) => (finish = r)))
  const c = fakeCalls()
  render({ s: chat(), historyCalls: c as unknown as HistoryCalls })
  fireEvent.change(screen.getByTestId("image-input"), { target: { files: [pngFile()] } })
  await screen.findByLabelText("Uploading")
  await openHistory()
  fireEvent.click(await screen.findByText("Saving…"))
  expect(c.pick).not.toHaveBeenCalled()
  finish({ id: "up1" })
  fireEvent.click(await screen.findByText("old msg"))
  await waitFor(() => expect(c.pick).toHaveBeenCalledTimes(1))
})

test("a pick notice clears on the next edit and the Codex hint shows again", async () => {
  const c = fakeCalls()
  c.pick.mockResolvedValueOnce({
    text: "/gx-design x",
    images: ["n1"],
    notices: ["1 image missing"],
  })
  render({ s: chat({ harness: "codex" }), historyCalls: c as unknown as HistoryCalls })
  await openHistory()
  fireEvent.click(await screen.findByText("old msg"))
  await screen.findByText("1 image missing")
  expect(screen.queryByText(HINT)).toBeNull()
  fireEvent.change(box(), { target: { value: "/gx-design xy" } })
  await waitFor(() => expect(screen.queryByText("1 image missing")).toBeNull())
  expect(screen.getByText(HINT)).toBeTruthy()
})

const working = (over: Partial<SessionInfo> = {}) => ({ ...session("working"), ...over })
const nextButton = () => screen.queryByRole("button", { name: "Send next" })

test("a Working turn enables the box with Interrupt and Send next; Idle shows plain Send", () => {
  render({ s: working() })
  expect((box() as HTMLTextAreaElement).disabled).toBe(false)
  expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy()
  expect(nextButton()).toBeTruthy()
  cleanup()
  render({ s: session("idle") })
  expect(send()).toBeTruthy()
  expect(nextButton()).toBeNull()
})

test("Send next posts the flag and no last message; a plain Send keeps the last message", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter>
        <WideContext.Provider value={true}>
          <AgentComposer session={working()} lastMessage="m1" connected post={post} />
        </WideContext.Provider>
      </MemoryRouter>
    </ConnectionContext.Provider>,
  )
  fireEvent.change(box(), { target: { value: "later" } })
  fireEvent.click(nextButton()!)
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  const body = post.mock.calls[0][0]
  expect(body).toMatchObject({ id: "s-a", text: "later", send_next: true })
  expect(body.last_message).toBeUndefined()
  await waitFor(() => expect((box() as HTMLTextAreaElement).value).toBe(""))
  cleanup()
  const plain = vi.fn<PostPrompt>(async () => ok)
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter>
        <WideContext.Provider value={true}>
          <AgentComposer session={session("idle")} lastMessage="m1" connected post={plain} />
        </WideContext.Provider>
      </MemoryRouter>
    </ConnectionContext.Provider>,
  )
  fireEvent.change(box(), { target: { value: "now" } })
  fireEvent.click(send())
  await waitFor(() => expect(plain).toHaveBeenCalledTimes(1))
  expect(plain.mock.calls[0][0]).toMatchObject({ last_message: "m1" })
  expect(plain.mock.calls[0][0].send_next).toBeUndefined()
})

test("Send next reports the send as queued, so the chat log adds no sent bubble; a plain Send does not", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  const onSent = vi.fn<(text: string, images: string[], queued?: boolean) => void>()
  const view = render({ s: working(), post, onSent })
  fireEvent.change(box(), { target: { value: "later" } })
  fireEvent.click(nextButton()!)
  await waitFor(() => expect(onSent).toHaveBeenCalledTimes(1))
  expect(onSent.mock.calls[0][2]).toBe(true)
  view.unmount()
  onSent.mockClear()
  render({ s: session("idle"), post, onSent })
  fireEvent.change(box(), { target: { value: "now" } })
  fireEvent.click(send())
  await waitFor(() => expect(onSent).toHaveBeenCalledTimes(1))
  expect(onSent.mock.calls[0][2]).toBeFalsy()
})

test("Cmd+Enter in the box while Working sends next", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ s: working(), post })
  fireEvent.change(box(), { target: { value: "key" } })
  cmdEnter(box())
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post.mock.calls[0][0]).toMatchObject({ text: "key", send_next: true })
})

test("a Blocked session's Send posts the message to wait for Idle", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ s: session("blocked"), post })
  fireEvent.change(box(), { target: { value: "after the dialog" } })
  fireEvent.click(send()!)
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post.mock.calls[0][0]).toMatchObject({ text: "after the dialog", send_next: true })
})

test.each([
  ["rate-limited", {}],
  ["starting", {}],
  ["exited", {}],
  ["working", { status: { state: "working", background: true } }],
  ["working", { queue: true }],
])("%s offers no Send next (%j)", (state, over) => {
  render({ s: { ...session(state), ...over } as SessionInfo })
  expect(nextButton()).toBeNull()
})

test("a Working Queue agent keeps Interrupt, shows no strip, and Idle shows plain Send", () => {
  const next = { text: "waiting text" }
  render({ s: working({ queue: true, next }) })
  expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy()
  expect(screen.queryByText("waiting text")).toBeNull()
  cleanup()
  render({ s: session("idle") })
  expect(send()).toBeTruthy()
})

test("a held Next prompt on a resuming session shows the notice and no working card", () => {
  const notice = "Resuming. Send now returns when the session is ready."
  render({ s: working({ next: { text: "held text", held: true } }) })
  expect(screen.getByText(notice)).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Stop" })).toBeNull()
  cleanup()
  render({ s: working({ next: { text: "queued text" } }) })
  expect(screen.queryByText(notice)).toBeNull()
})

test("a Next prompt shows in the strip only, with its images; Edit is its only action", async () => {
  const nextCall = vi.fn<NextPromptCall>(async () => ({}))
  render({ s: working({ next: { text: "the full text", images: ["i1", "i2"] } }), nextCall })
  expect(screen.getByText("Queued")).toBeTruthy()
  expect(screen.queryByText(/Held: the agent stopped/)).toBeNull()
  // The strip sits over the card, not inside it, and the card is one flat fill.
  const strip = document.querySelector("[data-mock-part=queued-strip]")!
  const card = screen.getByRole("form", { name: "Composer" })
  expect(strip).toBeTruthy()
  expect(card.contains(strip)).toBe(false)
  expect(strip.compareDocumentPosition(card) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(getComputedStyle(card).backgroundColor).not.toBe("")
  expect(screen.getByRole("button", { name: /View queued image/ }).textContent).toBe("2")
  expect(screen.queryByRole("button", { name: "Cancel queued message" })).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Edit" }))
  await waitFor(() => expect(nextCall).toHaveBeenCalledWith({ id: "s-a", op: "edit" }))
})

test("Edit puts the Next prompt before the draft, hands back its images and shows the note", async () => {
  const next = { text: "queued", images: ["i1"] }
  const nextCall = vi.fn<NextPromptCall>(async () => ({ next }))
  render({ s: working({ next }), nextCall })
  fireEvent.change(box(), { target: { value: "draft" } })
  fireEvent.click(screen.getByRole("button", { name: "Edit" }))
  await waitFor(() => expect((box() as HTMLTextAreaElement).value).toBe("queued\n\ndraft"))
  expect(nextCall).toHaveBeenCalledWith({ id: "s-a", op: "edit" })
  expect(
    screen.getByText("Edit moved your Next prompt back into the box. It is no longer waiting."),
  ).toBeTruthy()
  expect(JSON.parse(localStorage.getItem("gx.draft.images.s-a") ?? "[]")[0].id).toBe("i1")
  fireEvent.change(box(), { target: { value: "typed" } })
  expect(screen.queryByText(/Edit moved your Next prompt/)).toBeNull()
})

test("a refused Edit or Cancel shows the server's notice and moves nothing", async () => {
  const nextCall = vi.fn<NextPromptCall>(async () => ({
    refused: true,
    reason: "no-next-prompt",
    message: "Nothing is waiting.",
  }))
  render({ s: working({ next: { text: "queued" } }), nextCall })
  fireEvent.change(box(), { target: { value: "draft" } })
  fireEvent.click(screen.getByRole("button", { name: "Edit" }))
  await screen.findByText("Nothing is waiting.")
  expect((box() as HTMLTextAreaElement).value).toBe("draft")
  expect(screen.getByText("Queued")).toBeTruthy()
  expect(nextCall).toHaveBeenCalledWith({ id: "s-a", op: "edit" })
})

test("Edit adds the Next prompt's images after the ones already attached", async () => {
  const next = { text: "queued", images: ["n1"] }
  let edited = false
  const nextCall = vi.fn<NextPromptCall>(async () => {
    edited = true
    return { next }
  })
  localStorage.setItem("gx.draft.images.s-a", JSON.stringify([{ key: "k-a1", id: "a1" }]))
  render({ s: working({ next }), nextCall })
  fireEvent.click(screen.getByRole("button", { name: "Edit" }))
  await waitFor(() => expect(edited).toBe(true))
  await waitFor(() =>
    expect(
      JSON.parse(localStorage.getItem("gx.draft.images.s-a") ?? "[]").map(
        (e: { id: string }) => e.id,
      ),
    ).toEqual(["a1", "n1"]),
  )
  expect((box() as HTMLTextAreaElement).value).toBe("queued")
})

test("a Next prompt with images shows one read-only thumbnail with a count; none shows no thumbnail", () => {
  render({ s: working({ next: { text: "t", images: ["i1", "i2"] } }) })
  const strip = screen.getByRole("group", { name: "Next prompt" })
  expect(within(strip).getByRole("button", { name: /View queued image/ }).textContent).toBe("2")
  expect(within(strip).queryByRole("button", { name: /remove/i })).toBeNull()
  cleanup()
  render({ s: working({ next: { text: "t" } }) })
  const bare = screen.getByRole("group", { name: "Next prompt" })
  expect(within(bare).queryByRole("button", { name: /View queued image/ })).toBeNull()
})

test("an Exited session keeps the strip: held label, Edit and Cancel, no Send now, no waiting text", () => {
  render({ s: { ...session("exited"), next: { text: "t" } } })
  const strip = screen.getByRole("group", { name: "Next prompt" })
  expect(within(strip).getByText(/Held: the agent stopped/)).toBeTruthy()
  expect(within(strip).getByRole("button", { name: "Edit" })).toBeTruthy()
  expect(within(strip).getByRole("button", { name: "Cancel" })).toBeTruthy()
  expect(within(strip).queryByRole("button", { name: "Send now" })).toBeNull()
})

test("the strip shows above the locked card when the composer is off", () => {
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter>
        <AgentComposer
          session={{ ...session("exited"), next: { text: "t", held: true } }}
          connected
          onUnlock={() => {}}
        />
      </MemoryRouter>
    </ConnectionContext.Provider>,
  )
  expect(screen.getByRole("group", { name: "Next prompt" })).toBeTruthy()
  expect(screen.getByText("gx is driving this session. Turn on to type here.")).toBeTruthy()
})

test("the locked composer has a header row with the menu above one lock row", () => {
  const onUnlock = vi.fn()
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter>
        <AgentComposer
          session={{ ...session("idle"), offers_history: true }}
          connected
          onUnlock={onUnlock}
        />
      </MemoryRouter>
    </ConnectionContext.Provider>,
  )
  const lockText = screen.getByText("gx is driving this session. Turn on to type here.")
  expect(screen.queryByRole("textbox", { name: "Message" })).toBeNull()
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull()
  const turnOn = screen.getByRole("button", { name: "Turn on composer" })
  const lockRow = lockText.parentElement?.parentElement
  expect(turnOn.parentElement).toBe(lockRow)
  const menu = screen.getByRole("button", { name: "Composer menu" })
  expect(lockRow?.previousElementSibling?.contains(menu)).toBe(true)
  expect(lockRow?.contains(menu)).toBe(false)
  expect(lockRow?.contains(screen.getByTestId("model-name-button"))).toBe(false)
  fireEvent.click(turnOn)
  expect(onUnlock).toHaveBeenCalledTimes(1)
})

test("a locked composer keeps the model name button in the header row", () => {
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter>
        <AgentComposer
          session={{ ...session("idle"), offers_history: true }}
          connected
          onUnlock={vi.fn()}
        />
      </MemoryRouter>
    </ConnectionContext.Provider>,
  )
  const button = screen.getByTestId("model-name-button")
  const turnOn = screen.getByRole("button", { name: "Turn on composer" })
  expect(turnOn.parentElement?.contains(button)).toBe(false)
  expect(screen.getByRole("button", { name: "Composer menu" })).toBeTruthy()
})

test("a held Next prompt shows Send now before Edit and Cancel only while promptable", async () => {
  const nextCall = vi.fn<NextPromptCall>(async () => ({}))
  const held = { text: "held text", held: true }
  render({ s: { ...session("idle"), next: held }, nextCall })
  expect(screen.getByText(/Held: the agent stopped/)).toBeTruthy()
  const names = screen
    .getAllByRole("button")
    .map((b) => b.textContent || b.getAttribute("aria-label"))
    .filter((t) => ["Send now", "Edit", "Cancel"].includes(t ?? ""))
  expect(names).toEqual(["Cancel", "Edit", "Send now"])
  fireEvent.click(screen.getByRole("button", { name: "Send now" }))
  await waitFor(() => expect(nextCall).toHaveBeenCalledWith({ id: "s-a", op: "send-now" }))
  cleanup()
  render({ s: { ...session("exited"), next: held } })
  expect(screen.queryByRole("button", { name: "Send now" })).toBeNull()
  expect(screen.getByRole("button", { name: "Edit" })).toBeTruthy()
  expect(screen.getByRole("button", { name: "Cancel" })).toBeTruthy()
})

test.each(["working", "blocked"])(
  "a held Next prompt on a %s session shows Edit and Cancel and no Send now",
  (state) => {
    render({ s: { ...session(state), next: { text: "held text", held: true } } })
    expect(screen.getByText(/Held: the agent stopped/)).toBeTruthy()
    expect(screen.queryByRole("button", { name: "Send now" })).toBeNull()
    expect(screen.getByRole("button", { name: "Edit" })).toBeTruthy()
    expect(screen.getByRole("button", { name: "Cancel" })).toBeTruthy()
  },
)

test("after Interrupt the box shows plain Send, no Send next or Interrupt, beside the held strip", () => {
  render({ s: { ...session("idle"), next: { text: "held text", held: true } } })
  expect(send()).toBeTruthy()
  expect(nextButton()).toBeNull()
  expect(screen.queryByRole("button", { name: "Stop" })).toBeNull()
})

test("a refused Send now shows the notice and keeps the held strip", async () => {
  const nextCall = vi.fn<NextPromptCall>(async () => ({
    refused: true,
    reason: "session-not-idle",
    message: "The agent is busy.",
  }))
  render({ s: { ...session("idle"), next: { text: "held text", held: true } }, nextCall })
  fireEvent.click(screen.getByRole("button", { name: "Send now" }))
  await screen.findByText("The agent is busy.")
  expect(nextCall).toHaveBeenCalledTimes(1)
  expect(screen.getByText(/Held: the agent stopped/)).toBeTruthy()
  expect(screen.getByRole("button", { name: "Send now" })).toBeTruthy()
})

test("a Send next joining a held Next prompt makes it waiting: waiting label, no Send now", () => {
  const post = vi.fn<PostPrompt>(async () => ({}))
  const held = { text: "held text", held: true }
  const view = render({ s: working({ next: held }), post })
  fireEvent.change(box(), { target: { value: "more" } })
  fireEvent.click(nextButton()!)
  expect(post).toHaveBeenCalledWith(expect.objectContaining({ send_next: true }))
  view.unmount()
  render({ s: working({ next: { text: "held text\n\nmore", parts: ["held text", "more"] } }) })
  expect(screen.getByText("Queued")).toBeTruthy()
  expect(screen.queryByText(/Held: the agent stopped/)).toBeNull()
  expect(screen.queryByRole("button", { name: "Send now" })).toBeNull()
})

const joinedNext = { text: "first\n\nsecond", parts: ["first", "second"], images: ["i1"] }
const refused = (reason: string, message: string) =>
  ({ refused: true, reason, message }) as Awaited<ReturnType<PostPrompt>>

test("a joined Next prompt shows both parts, the blank line divider and the one-turn line", () => {
  render({ s: working({ next: joinedNext }) })
  const strip = screen.getByRole("group", { name: "Next prompt" })
  expect(within(strip).getByText("first")).toBeTruthy()
  expect(within(strip).getByText("second")).toBeTruthy()
  expect(within(strip).getByRole("separator").textContent).toBe("blank line")
  expect(within(strip).getByText("Added to your Next prompt. One turn will run.")).toBeTruthy()
  cleanup()
  render({ s: working({ next: { text: "solo" } }) })
  expect(screen.queryByRole("separator")).toBeNull()
  expect(screen.queryByText(/One turn will run/)).toBeNull()
})

test.each([
  ["slash join", "next-prompt-slash", "Server says: a slash line never joins."],
  ["box send", "session-not-idle", "Server says: use Send now, Edit or Cancel."],
  ["image limit", "too-many-images", "Server says: too many images."],
])(
  "a refused %s shows the server's notice, keeps the box and the Next prompt",
  async (_n, reason, message) => {
    const post = vi.fn<PostPrompt>(async () => refused(reason, message))
    render({ s: working({ next: joinedNext }), post })
    await addImages("i2")
    fireEvent.change(box(), { target: { value: "draft" } })
    fireEvent.click(nextButton()!)
    await screen.findByText(message)
    expect((box() as HTMLTextAreaElement).value).toBe("draft")
    expect(screen.getByRole("button", { name: reviewName(1) })).toBeTruthy()
    expect(
      within(screen.getByRole("group", { name: "Next prompt" })).getByText("first"),
    ).toBeTruthy()
  },
)

test("after Edit the box holds the Next prompt's images with its own; the send limit refuses and keeps both", async () => {
  const ids = Array.from({ length: 6 }, (_, i) => `n${i}`)
  const next = { text: "queued", images: ids }
  const nextCall = vi.fn<NextPromptCall>(async () => ({ next }))
  const post = vi.fn<PostPrompt>(async () =>
    refused("too-many-images", "Server says: at most 10 images."),
  )
  render({ s: working({ next }), nextCall, post })
  await addImages("a", "b", "c", "d", "e")
  fireEvent.click(screen.getByRole("button", { name: "Edit" }))
  await screen.findByRole("button", { name: reviewName(11) })
  fireEvent.click(nextButton()!)
  await screen.findByText("Server says: at most 10 images.")
  expect((box() as HTMLTextAreaElement).value).toBe("queued")
  expect(screen.getByRole("button", { name: reviewName(11) })).toBeTruthy()
})

test("the phone Working composer puts its actions below the metadata and Interrupt beside status", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({
    s: working({ next: joinedNext, offers_history: true, model: "claude-opus-4-7" }),
    wide: false,
    insetActions: true,
    reason: "Composer note",
    post,
  })
  const frame = box().closest<HTMLElement>('[data-mock-part="prompt-box"]')!
  const next = within(frame).getByRole<HTMLButtonElement>("button", { name: "Send next" })
  const metadata = within(frame).getByTestId("header-model")
  expect(within(frame).getByText("Composer note")).toBeTruthy()
  expect(metadata.compareDocumentPosition(next) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  for (const name of ["Add file", "Send next"]) {
    const b = within(frame).getByRole("button", { name })
    expect(getComputedStyle(b).height).toBe("44px")
  }
  const composer = screen.getByRole("form", { name: "Composer" })
  // The card sits above the composer, outside its border.
  const status = screen.getByRole("status")
  expect(composer.contains(status)).toBe(false)
  const interrupt = within(
    status.closest<HTMLElement>('[data-mock-part="working-card"]')!,
  ).getByRole("button", { name: "Stop" })
  expect(status.textContent).toBe("Working")
  expect(interrupt.textContent).toBe("Stop")
  expect(getComputedStyle(interrupt).height).toBe("32px")
  expect(composer.contains(screen.getByRole("group", { name: "Next prompt" }))).toBe(false)
  expect(getComputedStyle(screen.getByRole("button", { name: "Edit" })).height).not.toBe("44px")
  expect(next.disabled).toBe(true)
  expect(next.getAttribute("data-emphasis")).toBe("main")
  fireEvent.change(box(), { target: { value: "More work" } })
  expect(next.disabled).toBe(false)
  expect(next.getAttribute("data-tone")).toBe("running")
  fireEvent.click(next)
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(expect.objectContaining({ send_next: true })),
  )
})

test("the mobile toolbar stays in place when Send next becomes Send", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  const composer = (state: string) => (
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter>
        <WideContext.Provider value={false}>
          <AgentComposer
            session={{ ...session(state), offers_history: true }}
            lastMessage="m1"
            connected
            insetActions
            post={post}
          />
        </WideContext.Provider>
      </MemoryRouter>
    </ConnectionContext.Provider>
  )
  const { rerender } = renderUi(composer("working"), {
    wrapper: ({ children }) => <ChakraProvider value={system}>{children}</ChakraProvider>,
  })
  const toolbar = screen.getByTestId("phone-send-row")
  const attach = within(toolbar).getByRole("button", { name: "Add file" })
  const send = within(toolbar).getByRole("button", { name: "Send next" })
  expect(send.getAttribute("data-send-slot")).toBe("square")
  fireEvent.change(box(), { target: { value: "Keep this draft" } })

  rerender(composer("idle"))
  expect(screen.getByTestId("phone-send-row")).toBe(toolbar)
  expect(within(toolbar).getByRole("button", { name: "Add file" })).toBe(attach)
  expect(within(toolbar).getByRole("button", { name: "Send" })).toBe(send)
  expect(send.getAttribute("data-emphasis")).toBe("main")
  expect(screen.queryByRole("button", { name: "Stop" })).toBeNull()
  expect(box()).toHaveProperty("value", "Keep this draft")
  fireEvent.click(send)
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      expect.objectContaining({ text: "Keep this draft", last_message: "m1" }),
    ),
  )
  expect(post.mock.calls[0][0].send_next).toBeUndefined()
})

test("the fallback phone layout keeps the Next prompt strip, then Stop in the card, above the box", () => {
  render({ s: working({ next: joinedNext }), wide: false })
  const composer = screen.getByRole("form", { name: "Composer" })
  const stop = screen.getByRole("button", { name: "Stop" })
  const strip = screen.getByRole("group", { name: "Next prompt" })
  expect(getComputedStyle(screen.getByRole("button", { name: "Send next" })).height).toBe("44px")
  // The card and the strip are outside the box, the strip first.
  expect(composer.contains(stop)).toBe(false)
  expect(composer.contains(strip)).toBe(false)
  expect(strip.compareDocumentPosition(stop) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})
