import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider, useLocation } from "react-router"
import { afterEach, expect, test } from "vitest"
import type { EpicListRow } from "../generated/server"
import { renderThemed } from "../ui/render"
import { epicRow, jumpHref, Menu, type ListRowData, type ListSection } from "./JumpMenu"

afterEach(cleanup)

const row = (name: string, over: Partial<EpicListRow> = {}): EpicListRow => ({
  address: `demo:${name}`,
  project: "demo",
  name,
  kind: "loop",
  state: "running",
  done: 1,
  total: 4,
  queued: false,
  queueable: false,
  blockers: [],
  addresses: [`demo:${name}`],
  card_kind: "implementation",
  section: "implementing",
  status_words: "Implementing...",
  working: true,
  work_kind: "implementation",
  ring_progress: 25,
  ...over,
})

test("a working Design row draws the purple arc, an Implementation row no override", () => {
  const arc = (r: EpicListRow) => {
    const { container } = renderThemed(<ProgressRingHost row={r} />)
    return container.querySelector("[data-arc]")?.getAttribute("data-arc") ?? null
  }
  expect(arc(row("a", { card_kind: "design", work_kind: "design" }))).toBe("kind.design.fg")
  cleanup()
  expect(arc(row("b"))).toBeNull()
  cleanup()
  expect(arc(row("c", { working: false, work_kind: undefined }))).toBeNull()
})

function ProgressRingHost({ row: r }: { row: EpicListRow }) {
  return <>{epicRow(r, false).lead}</>
}

test("a joined card with a Design question opens the Design page", () => {
  const joined = row("blog", {
    address: "demo:blog",
    addresses: ["demo:blog", "demo:blog-impl"],
    actions: [{ kind: "answer", label: "Answer", target: "demo:blog", link: "#/d/demo:blog" }],
  })
  expect(jumpHref(joined)).toBe("#/d/demo:blog")
  expect(jumpHref(row("loop-epic"))).toBe("#/e/demo:loop-epic")
  expect(jumpHref(row("blog", { card_kind: "design" }))).toBe("#/d/demo:blog")
})

function Where() {
  return <div data-testid="where">{useLocation().pathname}</div>
}

const plain = (key: string, over: Partial<ListRowData> = {}): ListRowData => ({
  key,
  title: key,
  subtitle: `sub ${key}`,
  href: `#/x/${key}`,
  searchText: key,
  ...over,
})

const names = () =>
  screen.queryAllByRole("option").map((o) => within(o).getAllByText(/./)[0].textContent)

function setupMenu(extra: Partial<React.ComponentProps<typeof Menu>> = {}) {
  const sections: ListSection[] = [
    {
      key: "b",
      title: "Second",
      rows: [plain("beta", { current: true, trailing: <span>extra-mark</span> })],
    },
    {
      key: "a",
      title: "First",
      rows: [plain("alpha", { searchText: "alpha hidden-word" }), plain("gamma")],
    },
    { key: "h", title: "Hidden", hiddenUntilSearch: true, rows: [plain("late")] },
  ]
  const router = createMemoryRouter([
    {
      path: "*",
      element: (
        <>
          <Menu
            sections={sections}
            label="Pick"
            placeholder="Filter"
            phone={false}
            onClose={() => {}}
            {...extra}
          />
          <Where />
        </>
      ),
    },
  ])
  renderThemed(<RouterProvider router={router} />)
}

test("an epic row's subtitle is the project alone and its search text is the name, then the project", () => {
  const r = epicRow(row("blog"), false)
  expect(r.subtitle).toBe("demo")
  expect(r.searchText).toBe("blog demo")
})

test("with twoLine a row shows its subtitle and a row with none shows only its title; without it a Menu row renders as before", async () => {
  const sections: ListSection[] = [
    { key: "a", title: "A", rows: [plain("with"), plain("without", { subtitle: "" })] },
  ]
  setupMenu({ sections, twoLine: true })
  await screen.findByRole("dialog", { name: "Pick" })
  const [withSub, without] = screen.getAllByRole("option")
  expect(within(withSub).getByText("sub with")).toBeTruthy()
  expect(
    within(without)
      .getAllByText(/./)
      .map((n) => n.textContent),
  ).toEqual(["without"])
  cleanup()
  setupMenu({ sections })
  await screen.findByRole("dialog", { name: "Pick" })
  expect(within(screen.getAllByRole("option")[0]).getByText("sub with")).toBeTruthy()
})

test("a menu keeps the caller's section order, hides hiddenUntilSearch sections and shows current and trailing marks", async () => {
  setupMenu()
  await screen.findByRole("dialog", { name: "Pick" })
  expect(screen.getAllByRole("group").map((g) => g.getAttribute("aria-label"))).toEqual([
    "Second",
    "First",
  ])
  expect(names()).toEqual(["betacurrent", "alpha", "gamma"])
  const beta = screen.getAllByRole("option")[0]
  expect(beta.hasAttribute("aria-current")).toBe(true)
  expect(within(beta).getByText("extra-mark")).toBeTruthy()
})

test("a row with danger colors its title and a hint shows before the trailing slot", async () => {
  const sections: ListSection[] = [
    {
      key: "a",
      title: "Actions",
      rows: [
        plain("Remove", { danger: true, hint: "x", trailing: <span>tail</span> }),
        plain("Rename", { hint: "r" }),
        plain("Stop"),
      ],
    },
  ]
  renderThemed(
    <RouterProvider
      router={createMemoryRouter([
        {
          path: "*",
          element: (
            <Menu
              sections={sections}
              label="Pick"
              placeholder="Filter"
              phone={false}
              onClose={() => {}}
            />
          ),
        },
      ])}
    />,
  )
  const [remove, rename, stop] = await screen.findAllByRole("option")
  expect(within(remove).getByText("Remove").getAttribute("data-danger")).toBe("true")
  expect(within(rename).getByText("Rename").hasAttribute("data-danger")).toBe(false)
  expect(within(remove).getByText("x").nextElementSibling?.textContent).toBe("tail")
  expect(within(rename).getByText("r")).toBeTruthy()
  expect(within(stop).queryByText(/^[a-z]$/)).toBeNull()
})

test("typing searches the caller's search text, reveals hidden sections, and Enter opens the cursor row's link", async () => {
  setupMenu()
  const input = await screen.findByRole("combobox", { name: "Pick" })
  fireEvent.change(input, { target: { value: "late" } })
  expect(names()).toEqual(["late"])
  fireEvent.change(input, { target: { value: "hidden-word" } })
  expect(names()).toEqual(["alpha"])
  fireEvent.keyDown(input, { key: "Enter" })
  await waitFor(() => expect(screen.getByTestId("where").textContent).toBe("/x/alpha"))
})

test("typing matches fuzzily and case-insensitively, best match first, and an empty filter keeps the caller's order", async () => {
  const sections: ListSection[] = [
    {
      key: "s",
      title: "S",
      rows: [
        plain("x", { title: "New design", searchText: "New design" }),
        plain("a-b-c"),
        plain("abc"),
      ],
    },
  ]
  const router = createMemoryRouter([
    {
      path: "*",
      element: (
        <Menu
          sections={sections}
          label="Pick"
          placeholder="Filter"
          phone={false}
          onClose={() => {}}
        />
      ),
    },
  ])
  renderThemed(<RouterProvider router={router} />)
  const input = await screen.findByRole("combobox", { name: "Pick" })
  expect(names()).toEqual(["New design", "a-b-c", "abc"])
  fireEvent.change(input, { target: { value: "nd" } })
  expect(names()).toEqual(["New design"])
  fireEvent.change(input, { target: { value: "NEWDES" } })
  expect(names()).toEqual(["New design"])
  fireEvent.change(input, { target: { value: "abc" } })
  expect(names()).toEqual(["abc", "a-b-c"])
  fireEvent.change(input, { target: { value: "" } })
  expect(names()).toEqual(["New design", "a-b-c", "abc"])
})

test("the phone sheet has a shadow only in the two-line form", async () => {
  setupMenu({ phone: true, twoLine: true })
  expect(getComputedStyle(await screen.findByRole("dialog")).boxShadow).not.toBe("")
  cleanup()
  setupMenu({ phone: true })
  expect(getComputedStyle(await screen.findByRole("dialog")).boxShadow).toBe("")
})

test("on a phone the menu has a close button", async () => {
  let closed = 0
  setupMenu({ phone: true, onClose: () => closed++ })
  fireEvent.click(await screen.findByRole("button", { name: "Close" }))
  expect(closed).toBe(1)
})
