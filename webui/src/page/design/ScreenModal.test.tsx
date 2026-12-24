import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { useState, type ReactNode } from "react"
import { afterEach, expect, test, vi } from "vitest"
import { renderThemed } from "../../ui/render"
import type { SessionAttachEvent, SessionInfo } from "../../generated/server"
import type { SubscribeOwner, TakeOver } from "../../design/inputOwner"
import { ATTACH_KEYS, type PostInput } from "../../design/keys"
import { tabClientId } from "../../design/inputOwner"
import { ScreenModal } from "./ScreenModal"
import type { FetchScreen } from "../../design/screen"

afterEach(cleanup)

const fetcher = (): FetchScreen =>
  vi.fn(
    async () => ({ kind: "ok", detail: { rows: ["row one"] } }) as Awaited<ReturnType<FetchScreen>>,
  )

type Emit = (ev: SessionAttachEvent) => void

const sessionOf = (id: string, state: string, queue = false) =>
  ({ id, queue, status: { state } }) as SessionInfo

const queueAgent = (state = "blocked") => sessionOf("queue-a", state, true)

type SetSession = (s: SessionInfo) => void

// Holds the session in state, so a test can change it while the modal stays open.
function Live(props: {
  initial: SessionInfo | null
  bind: (set: SetSession) => void
  render: (session: SessionInfo | null) => ReactNode
}) {
  const [session, set] = useState(props.initial)
  props.bind(set)
  return props.render(session)
}

function open(opts: { session?: SessionInfo | null; poster?: PostInput; hintMs?: number } = {}) {
  const f = fetcher()
  const poster = opts.poster ?? vi.fn<PostInput>(async () => ({}))
  let emit: Emit = () => {}
  const unsubscribe = vi.fn()
  const subscribe = vi.fn<SubscribeOwner>((_t, _c, onEvent) => {
    emit = onEvent
    return unsubscribe
  })
  const takeOver = vi.fn<TakeOver>(async () => ({}))
  const initial = opts.session === undefined ? sessionOf("s-a", "blocked") : opts.session
  let setSession: SetSession = () => {}
  renderThemed(
    <Live
      initial={initial}
      bind={(set) => (setSession = set)}
      render={(session) => (
        <ScreenModal
          target="s-a"
          fetcher={f}
          session={session ?? undefined}
          poster={poster}
          subscribe={subscribe}
          takeOver={takeOver}
          blockedHintMs={opts.hintMs}
          onClose={() => {}}
        />
      )}
    />,
  )
  return {
    f,
    poster,
    takeOver,
    subscribe,
    unsubscribe,
    emit: (ev: SessionAttachEvent) => act(() => emit(ev)),
    update: (session: SessionInfo) => act(() => setSession(session)),
  }
}

const keyBar = () => screen.queryByRole("group", { name: "Keys" })
const enableButton = () => screen.queryByRole("button", { name: "Enable typing" })
const confirmDialog = () => screen.queryByRole("dialog", { name: "Enable typing for Queue agent" })

function enableTyping() {
  fireEvent.click(screen.getByRole("button", { name: "Enable typing" }))
  fireEvent.click(within(confirmDialog()!).getByRole("button", { name: "Enable typing" }))
}

test("a Blocked Queue agent gets the key bar and Type field only after the confirm", async () => {
  const { poster, subscribe, takeOver, emit } = open({ session: queueAgent() })
  expect(keyBar()).toBeNull()
  expect(subscribe).not.toHaveBeenCalled()

  fireEvent.click(enableButton()!)
  expect(keyBar()).toBeNull()
  fireEvent.click(within(confirmDialog()!).getByRole("button", { name: "Cancel" }))
  expect(confirmDialog()).toBeNull()
  expect(keyBar()).toBeNull()

  enableTyping()
  expect(enableButton()).toBeNull()
  expect(screen.getByLabelText("Text to type")).toBeTruthy()
  expect(subscribe).toHaveBeenCalledWith("queue-a", tabClientId(), expect.any(Function), true)
  fireEvent.click(screen.getByRole("button", { name: "Enter" }))
  await waitFor(() =>
    expect(poster).toHaveBeenCalledWith({
      id: "queue-a",
      client: tabClientId(),
      key: ATTACH_KEYS.enter,
      enable_typing: true,
    }),
  )
  emit({ type: "owner" })
  fireEvent.click(screen.getByRole("button", { name: "Take over" }))
  expect(takeOver).toHaveBeenCalledWith("queue-a", tabClientId(), true)
})

test("the confirm is asked again each time the screen opens", () => {
  open({ session: queueAgent() })
  enableTyping()
  cleanup()
  open({ session: queueAgent() })
  expect(enableButton()).toBeTruthy()
  expect(keyBar()).toBeNull()
})

test("the controls go when the agent leaves Blocked, and a new block asks again", () => {
  const { update, unsubscribe } = open({ session: queueAgent() })
  enableTyping()
  update(queueAgent("working"))
  expect(keyBar()).toBeNull()
  expect(enableButton()).toBeNull()
  expect(unsubscribe).toHaveBeenCalled()

  update(queueAgent())
  expect(enableButton()).toBeTruthy()
  expect(keyBar()).toBeNull()
})

test("the confirm closes when the agent leaves Blocked while it is open", () => {
  const { update } = open({ session: queueAgent() })
  fireEvent.click(enableButton()!)
  update(queueAgent("working"))
  expect(confirmDialog()).toBeNull()
})

test("a Queue agent that is not Blocked is offered no typing", () => {
  open({ session: queueAgent("working") })
  expect(enableButton()).toBeNull()
  expect(keyBar()).toBeNull()
})

test.each([
  ["self", { type: "owner", self: true }, "Input: this client", false],
  ["another client", { type: "owner" }, "Input: another client", true],
  ["gx", { type: "owner", gx: true }, "Input: gx", true],
])("the indicator shows %s as owner; Take over only for non-owners", (_n, ev, text, canTake) => {
  const { emit } = open()
  emit(ev)
  expect(screen.getByText(text)).toBeTruthy()
  const button = screen.queryByRole<HTMLButtonElement>("button", { name: "Take over" })
  expect(!!button).toBe(canTake)
  expect(button?.disabled ?? false).toBe(false)
  expect(screen.queryByText(/Take over when it is done/)).toBeNull()
})

test("while gx types, Take over is disabled with a visible reason", () => {
  const { emit, takeOver } = open()
  emit({ type: "owner", gx: true, held: true })
  expect(screen.getByText("Input: gx is typing")).toBeTruthy()
  const button = screen.getByRole<HTMLButtonElement>("button", { name: "Take over" })
  expect(button.disabled).toBe(true)
  expect(screen.getByText("gx is typing. Take over when it is done.")).toBeTruthy()
  fireEvent.click(button)
  expect(takeOver).not.toHaveBeenCalled()

  emit({ type: "blocked" })
  expect(screen.getByText("Your key was not sent: gx is typing.")).toBeTruthy()

  emit({ type: "owner", gx: true })
  expect(button.disabled).toBe(false)
  expect(screen.queryByText(/Take over when it is done/)).toBeNull()
})

test("with three clients the owner sees no Take over, a non-owner sees one", () => {
  const { emit } = open()
  emit({ type: "owner", self: true })
  expect(screen.queryByRole("button", { name: "Take over" })).toBeNull()
  cleanup()
  const other = open()
  other.emit({ type: "owner" })
  expect(screen.getAllByRole("button", { name: "Take over" })).toHaveLength(1)
})

test("Take over calls the route and clears a blocked-key hint", async () => {
  const { emit, takeOver } = open()
  emit({ type: "owner" })
  emit({ type: "blocked" })
  expect(screen.getByText(/Your key was not sent/)).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Take over" }))
  expect(takeOver).toHaveBeenCalledWith("s-a", expect.any(String), undefined)
  expect(screen.queryByText(/Your key was not sent/)).toBeNull()
})

test("the blocked-key hint goes away after the timeout", async () => {
  const { emit } = open({ hintMs: 20 })
  emit({ type: "owner" })
  emit({ type: "blocked" })
  expect(screen.getByText(/Your key was not sent/)).toBeTruthy()
  await waitFor(() => expect(screen.queryByText(/Your key was not sent/)).toBeNull())
})

test.each([
  ["Esc", "esc"],
  ["Enter", "enter"],
  ["Tab", "tab"],
  ["Up", "up"],
  ["Down", "down"],
  ["Left", "left"],
  ["Right", "right"],
  ["Ctrl+C", "ctrl+c"],
])(
  "the %s button sends %s through attach input with the tab's client id and refetches",
  async (name, key) => {
    const { f, poster } = open()
    await waitFor(() => expect(f).toHaveBeenCalledTimes(1))
    fireEvent.click(screen.getByRole("button", { name }))
    await waitFor(() =>
      expect(poster).toHaveBeenCalledWith({
        id: "s-a",
        client: tabClientId(),
        key: ATTACH_KEYS[key],
      }),
    )
    await waitFor(() => expect(f).toHaveBeenCalledTimes(2))
  },
)

test("Type pastes the text through attach input with the client id and clears the field", async () => {
  const { f, poster } = open()
  const field = screen.getByLabelText("Text to type") as HTMLInputElement
  fireEvent.change(field, { target: { value: "yes please" } })
  fireEvent.click(screen.getByRole("button", { name: "Type" }))
  await waitFor(() =>
    expect(poster).toHaveBeenCalledWith({
      id: "s-a",
      client: tabClientId(),
      paste: "yes please",
    }),
  )
  await waitFor(() => expect(field.value).toBe(""))
  await waitFor(() => expect(f).toHaveBeenCalledTimes(2))
})

test.each([
  ["7", { key: { code: 55, text: "7" } }],
  ["12", { paste: "12" }],
  ["y", { paste: "y" }],
])("Type sends %s as a key only when it is one digit", async (typed, input) => {
  const { poster } = open()
  const field = screen.getByLabelText("Text to type") as HTMLInputElement
  fireEvent.change(field, { target: { value: typed } })
  fireEvent.click(screen.getByRole("button", { name: "Type" }))
  await waitFor(() => expect(field.value).toBe(""))
  expect(poster).toHaveBeenCalledWith({ id: "s-a", client: tabClientId(), ...input })
})

test.each(["Refresh", "Close", "Type", "Esc"])("the %s button is regular weight", (name) => {
  open()
  expect(screen.getByRole("button", { name }).getAttribute("data-weight")).toBe("regular")
})

const rowsPoster = (rows: string[]) => vi.fn<PostInput>(async () => ({ rows }))
const rowOf = (text: string) => screen.getByText(text) as HTMLElement

test("settled rows show without a second read and the changed row is marked", async () => {
  const { f } = open({ poster: rowsPoster(["row one", "row two"]) })
  await screen.findByText("row one")
  fireEvent.click(screen.getByRole("button", { name: "Enter" }))
  await screen.findByText("row two")
  expect(f).toHaveBeenCalledTimes(1)
  expect(getComputedStyle(rowOf("row two")).fontWeight).toBe("700")
  expect(getComputedStyle(rowOf("row one")).fontWeight).not.toBe("700")
})

test("equal rows say the screen is unchanged, and the mark and the line fade", async () => {
  open({ poster: rowsPoster(["row one"]) })
  await screen.findByText("row one")
  vi.useFakeTimers()
  try {
    fireEvent.click(screen.getByRole("button", { name: "Enter" }))
    await act(async () => {})
    expect(screen.getByRole("status").textContent).toBe("Screen unchanged")
    await act(async () => {
      vi.advanceTimersByTime(5000)
    })
    expect(screen.getByRole("status").textContent).toBe("")
  } finally {
    vi.useRealTimers()
  }
})

test("marks fade", async () => {
  open({ poster: rowsPoster(["row one", "changed"]) })
  await screen.findByText("row one")
  vi.useFakeTimers()
  try {
    fireEvent.click(screen.getByRole("button", { name: "Enter" }))
    await act(async () => {})
    expect(getComputedStyle(rowOf("changed")).fontWeight).toBe("700")
    await act(async () => {
      vi.advanceTimersByTime(5000)
    })
    expect(getComputedStyle(rowOf("changed")).fontWeight).not.toBe("700")
  } finally {
    vi.useRealTimers()
  }
})

test("Refresh does one plain read and sends no key", async () => {
  const { f, poster } = open()
  await screen.findByText("row one")
  fireEvent.click(screen.getByRole("button", { name: "Refresh" }))
  await waitFor(() => expect(f).toHaveBeenCalledTimes(2))
  expect(poster).not.toHaveBeenCalled()
})

test("a refusal shows its message and keeps the text", async () => {
  const poster = vi.fn<PostInput>(async () => ({ refused: true, message: "q-1 is a Queue agent" }))
  open({ poster })
  const field = screen.getByLabelText("Text to type") as HTMLInputElement
  fireEvent.change(field, { target: { value: "hi" } })
  fireEvent.click(screen.getByRole("button", { name: "Type" }))
  expect(await screen.findByText("q-1 is a Queue agent")).toBeTruthy()
  expect(field.value).toBe("hi")
})

test("no key bar or Type field when keys are not allowed", async () => {
  const { f } = open({ session: null })
  await waitFor(() => expect(f).toHaveBeenCalled())
  expect(enableButton()).toBeNull()
  expect(screen.queryByRole("button", { name: "Esc" })).toBeNull()
  expect(screen.queryByLabelText("Text to type")).toBeNull()
  expect(screen.getByRole("button", { name: "Refresh" })).toBeTruthy()
})
