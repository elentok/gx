import { ChakraProvider } from "@chakra-ui/react"
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import canned from "../canned-detail.json"
import type { PermissionCard as Card, TicketDetail } from "../generated/server"
import { ConnectionContext } from "../connection"
import { expectViEditor, typeInLargeEditor, viConnection } from "../ui/expandable-text/testing"
import { renderThemed } from "../ui/render"
import { system } from "../ui/theme"
import { PermissionCard } from "./PermissionCard"
import type { DecisionBody, PostDecision } from "./permission"

afterEach(cleanup)

const EXPAND = "Open the note in a large editor"

const base = canned as TicketDetail
const card: Card = {
  request_id: "req-1",
  tool: "Bash",
  description: "Run a command",
  input: "rm -rf build",
}
const withCard = (permission?: Card): TicketDetail => ({ ...base, permission })
const ok: PostDecision = async () => ({})

test("renders the tool, description and input with only Allow once and Deny", () => {
  renderThemed(<PermissionCard detail={withCard(card)} post={ok} />)
  expect(screen.getByText("Bash")).toBeTruthy()
  expect(screen.getByText("Run a command")).toBeTruthy()
  expect(screen.getByLabelText("Tool input").textContent).toBe("rm -rf build")
  const buttons = screen.getAllByRole("button").map((b) => b.textContent)
  expect(buttons).toEqual(["", "Allow once", "Deny"])
})

test("the deny note has an expand button; its editor shares the text and pending disables both", async () => {
  let release: () => void = () => {}
  const post = vi.fn<(b: DecisionBody) => ReturnType<PostDecision>>(
    () => new Promise((r) => (release = () => r({}))),
  )
  renderThemed(<PermissionCard detail={withCard(card)} post={post} />)
  const area = screen.getByLabelText("Note for Deny (optional)")
  expect(area.getAttribute("autocomplete")).toBe("off")
  expect(area.getAttribute("name")).toBe("permission-deny-note")
  fireEvent.click(screen.getByRole("button", { name: EXPAND }))
  await typeInLargeEditor("Note for Deny", "from editor")
  expect((screen.getByLabelText("Note for Deny (optional)") as HTMLTextAreaElement).value).toBe(
    "from editor",
  )
  fireEvent.click(screen.getByRole("button", { name: "Deny" }))
  await waitFor(() => expect(post).toHaveBeenCalled())
  expect(post).toHaveBeenCalledWith({
    address: "gx:demo/12",
    decision: "deny",
    request_id: "req-1",
    text: "from editor",
  })
  expect((screen.getByLabelText("Note for Deny (optional)") as HTMLTextAreaElement).disabled).toBe(
    true,
  )
  expect((screen.getAllByRole("button", { name: EXPAND })[0] as HTMLButtonElement).disabled).toBe(
    true,
  )
  release()
})

test("with vi mode on the deny note is an editor, not a textarea", async () => {
  renderThemed(
    <ConnectionContext.Provider value={viConnection()}>
      <PermissionCard detail={withCard(card)} post={ok} />
    </ConnectionContext.Provider>,
  )
  await expectViEditor("Note for Deny (optional)")
})

test("renders nothing without a pending prompt", () => {
  const { container } = renderThemed(<PermissionCard detail={withCard()} post={ok} />)
  expect(container.textContent).toBe("")
})

test("Allow posts the request id and drops the note", async () => {
  const post = vi.fn<(b: DecisionBody) => ReturnType<PostDecision>>(ok)
  const onDone = vi.fn()
  renderThemed(<PermissionCard detail={withCard(card)} post={post} onDone={onDone} />)
  fireEvent.change(screen.getByLabelText("Note for Deny (optional)"), {
    target: { value: "careful" },
  })
  fireEvent.click(screen.getByRole("button", { name: "Allow once" }))
  await waitFor(() => expect(onDone).toHaveBeenCalled())
  expect(post).toHaveBeenCalledWith({
    address: "gx:demo/12",
    decision: "allow",
    request_id: "req-1",
  })
})

test("Deny posts the request id and the note", async () => {
  const post = vi.fn<(b: DecisionBody) => ReturnType<PostDecision>>(ok)
  renderThemed(<PermissionCard detail={withCard(card)} post={post} />)
  fireEvent.change(screen.getByLabelText("Note for Deny (optional)"), {
    target: { value: "too risky" },
  })
  fireEvent.click(screen.getByRole("button", { name: "Deny" }))
  await waitFor(() => expect(post).toHaveBeenCalled())
  expect(post).toHaveBeenCalledWith({
    address: "gx:demo/12",
    decision: "deny",
    request_id: "req-1",
    text: "too risky",
  })
})

test.each([
  ["request-changed", "The open request is not req-1"],
  ["not-blocked", "The agent is not waiting on a request"],
  ["agent-gone", "The agent is gone"],
])("a %s refusal shows inline and refetches", async (reason, message) => {
  const post: PostDecision = async () => ({ refused: true, reason, message })
  const onStale = vi.fn()
  const onDone = vi.fn()
  renderThemed(
    <PermissionCard detail={withCard(card)} post={post} onStale={onStale} onDone={onDone} />,
  )
  fireEvent.click(screen.getByRole("button", { name: "Allow once" }))
  await waitFor(() => expect(screen.getByRole("alert").textContent).toBe(message))
  expect(onStale).toHaveBeenCalled()
  expect(onDone).not.toHaveBeenCalled()
})

test("a changed prompt shows the new card and its request id is the one sent", async () => {
  const post = vi.fn<(b: DecisionBody) => ReturnType<PostDecision>>(ok)
  const { rerender } = renderThemed(<PermissionCard detail={withCard(card)} post={post} />)
  fireEvent.change(screen.getByLabelText("Note for Deny (optional)"), { target: { value: "old" } })
  rerender(
    <ChakraProvider value={system}>
      <PermissionCard
        detail={withCard({ ...card, request_id: "req-2", tool: "Write", input: "x" })}
        post={post}
      />
    </ChakraProvider>,
  )
  expect(screen.getByText("Write")).toBeTruthy()
  expect((screen.getByLabelText("Note for Deny (optional)") as HTMLTextAreaElement).value).toBe("")
  fireEvent.click(screen.getByRole("button", { name: "Deny" }))
  await waitFor(() => expect(post).toHaveBeenCalled())
  expect(post.mock.calls[0][0].request_id).toBe("req-2")
})

test("a prompt with no request id and no hint offers only Show screen", () => {
  const onShowScreen = vi.fn()
  const screenOnly: Card = { request_id: "", description: "rg foo" }
  renderThemed(
    <PermissionCard
      detail={{ ...withCard(screenOnly), has_screen: true }}
      post={ok}
      onShowScreen={onShowScreen}
    />,
  )
  expect(screen.getByText("rg foo")).toBeTruthy()
  expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual(["Show screen"])
  expect(screen.queryByLabelText("Note for Deny (optional)")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Show screen" }))
  expect(onShowScreen).toHaveBeenCalled()
})

test.each([
  [true, ["Show screen"]],
  [false, []],
])("a prompt gx cannot approve (has screen %s) offers %j", (has_screen, buttons) => {
  const hinted: Card = {
    request_id: "",
    description: "Plan approval",
    hint: "gx cannot approve this prompt.",
  }
  renderThemed(<PermissionCard detail={{ ...withCard(hinted), has_screen }} post={ok} />)
  expect(screen.getByText("Plan approval")).toBeTruthy()
  expect(screen.getByText("gx cannot approve this prompt.")).toBeTruthy()
  expect(screen.queryAllByRole("button").map((b) => b.textContent)).toEqual(buttons)
  expect(screen.queryByLabelText("Note for Deny (optional)")).toBeNull()
})
