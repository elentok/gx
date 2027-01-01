import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { setBionicReading } from "../../bionicReading"
import { FileLinkProvider } from "../../files/FileLinkContext"
import { stubResolver } from "../../files/stubResolver.testutil"
import { renderThemed as render } from "../render"
import { Question } from "./Question"
import type { QuestionCard } from "./round"

afterEach(cleanup)

const options = (extra: Partial<QuestionCard> = {}): QuestionCard => ({
  label: "1",
  title: "Pick",
  kind: "options",
  options: [
    { id: "a", label: "Alpha" },
    { id: "b", label: "Beta" },
    { id: "other", label: "Other", text: true },
  ],
  ...extra,
})

const show = (card: QuestionCard, props: Partial<Parameters<typeof Question>[0]> = {}) => {
  const onChange = vi.fn()
  render(<Question card={card} answer={{}} onChange={onChange} onPicked={vi.fn()} {...props} />)
  return onChange
}

describe("pictures of what a removal takes away", () => {
  const pictures = [
    { label: "Mock", src: "mock.png", w: 400, h: 200, marks: [] },
    { label: "Build", src: "build.png", w: 400, h: 200, marks: [] },
  ]

  const stubWidth = (wide: boolean) =>
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: query === "(min-width: 640px)" && wide,
      addEventListener: () => {},
      removeEventListener: () => {},
    }))

  const shown = () => screen.queryAllByRole("img").map((i) => i.getAttribute("alt"))

  afterEach(() => vi.unstubAllGlobals())

  test.each([
    { width: "desktop", wide: true, images: ["Mock", "Build"], view: "Side by side" },
    { width: "phone", wide: false, images: ["Mock"], view: "Blink" },
  ])("on a $width they start in $view, with the answers", ({ wide, images, view }) => {
    stubWidth(wide)
    show(options({ pictures }))
    expect(shown()).toEqual(images)
    expect(screen.getByRole("button", { name: view }).getAttribute("aria-pressed")).toBe("true")
    expect(screen.getByRole("button", { name: /Alpha/ })).toBeTruthy()
  })

  test("a card without pictures has no picture area", () => {
    show(options())
    expect(screen.queryByRole("button", { name: "Mark changes" })).toBeNull()
  })
})

test("a card's links show as new-tab links", () => {
  show({
    label: "1",
    title: "Pick a variant?",
    kind: "yes-no",
    links: [{ label: "Open the mock", url: "https://claude.ai/artifact/abc" }],
  })
  const link = screen.getByRole("link", { name: /Open the mock/ })
  expect(link.getAttribute("href")).toBe("https://claude.ai/artifact/abc")
  expect(link.getAttribute("target")).toBe("_blank")
})

test("multi-select toggles options and answers with the chosen option ids", () => {
  const onChange = show(options({ kind: "multi-select" }), {
    answer: { choices: ["a"] },
  })
  expect(screen.getByRole("button", { name: "Alpha" }).getAttribute("aria-pressed")).toBe("true")
  fireEvent.click(screen.getByRole("button", { name: "Beta" }))
  expect(onChange).toHaveBeenLastCalledWith({
    choices: ["a", "b"],
    huh: false,
  })
  fireEvent.click(screen.getByRole("button", { name: "Alpha" }))
  expect(onChange).toHaveBeenLastCalledWith({ choices: [], huh: false })
})

test("multi-select's Other row answers with the id other and asks for its text", () => {
  const onChange = show(options({ kind: "multi-select" }))
  fireEvent.click(screen.getByRole("button", { name: "Other" }))
  expect(onChange).toHaveBeenLastCalledWith({ choices: ["other"], huh: false })
  cleanup()
  show(options({ kind: "multi-select" }), { answer: { choices: ["other"] } })
  expect(screen.getByRole("textbox", { name: "Answer to question 1" })).toBeTruthy()
})

test("the note field shows only when the card takes notes", () => {
  show(options())
  expect(screen.getByRole("button", { name: /Note on question 1/ })).toBeTruthy()
  cleanup()
  show(options(), { mode: "plain" })
  expect(screen.queryByRole("button", { name: /Note on question 1/ })).toBeNull()
  cleanup()
  show(options(), { mode: "notes" })
  expect(screen.getByRole("button", { name: /Note on question 1/ })).toBeTruthy()
})

test("a picked text row shows its text field", () => {
  show(options(), { answer: { choice: "other" } })
  const box = screen.getByRole("textbox", { name: "Answer to question 1" })
  expect(box.getAttribute("placeholder")).toBe("Your answer")
  expect(screen.getByRole("button", { name: "Other" }).getAttribute("aria-pressed")).toBe("true")
  cleanup()
  show(options(), { answer: { choice: "a" } })
  expect(screen.queryByRole("textbox")).toBeNull()
})

test("a text row's large editor keeps the inline box's name, under the same dialog title", async () => {
  show(options(), { answer: { choice: "other" } })
  fireEvent.click(screen.getByRole("button", { name: "Open the note in a large editor" }))
  const dialog = screen.getByRole("dialog", { name: "Other - Q1" })
  const editor = await within(dialog).findByRole("textbox", { name: "Answer to question 1" })
  expect(dialog.contains(editor)).toBe(true)
})

test("a fresh card has no pressed option and no recommended badge", () => {
  show(options())
  for (const name of ["Alpha", "Beta", "Other"]) {
    expect(screen.getByRole("button", { name }).getAttribute("aria-pressed")).toBe("false")
  }
  expect(screen.queryByText(/recommended/)).toBeNull()
})

test("a recommended option shows its badge", () => {
  show(options({ recommended: "a" }))
  expect(screen.getByText(/recommended/)).toBeTruthy()
})

test("multi-select badges each recommended option and preselects none", () => {
  show(options({ kind: "multi-select", recommended_ids: ["a", "b"] }))
  expect(screen.getAllByText(/recommended/)).toHaveLength(2)
  expect(screen.queryByRole("button", { pressed: true, name: /Alpha|Beta/ })).toBeNull()
})

test("a found path in the title, body and an option label links; clicking it does not select the option", async () => {
  const { resolver } = stubResolver(["a/t.go", "a/b.go", "a/o.go"])
  const onChange = vi.fn()
  render(
    <FileLinkProvider resolver={resolver}>
      <Question
        card={options({
          title: "Check a/t.go",
          body: "See a/b.go",
          options: [{ id: "a", label: "Use a/o.go" }],
        })}
        answer={{}}
        onChange={onChange}
        onPicked={vi.fn()}
      />
    </FileLinkProvider>,
  )
  await act(async () => {})
  const links = screen.getAllByRole("link")
  expect(links.map((l) => l.textContent)).toEqual(["a/t.go", "a/b.go", "a/o.go"])
  fireEvent.click(links[2])
  expect(onChange).not.toHaveBeenCalled()
})

const previews = () =>
  options({
    options: [
      { id: "a", label: "Alpha", description: "first one", preview: "┌ alpha ┐" },
      { id: "b", label: "Beta", description: "second one", preview: "┌ beta ┐" },
      { id: "c", label: "Gamma" },
    ],
  })
const pane = () => screen.getByRole("region", { name: "Option preview" })

test("a preview question lists letter, label and description, with no option id", () => {
  show(previews())
  const alpha = screen.getByRole("button", { name: "Alpha" })
  expect(alpha.textContent).toBe("AAlphafirst one")
})

test.each([
  ["no pick", {}, "┌ alpha ┐"],
  ["a pick", { choice: "b" }, "┌ beta ┐"],
  ["a pick with no preview", { choice: "c" }, "No preview for this option."],
])("the preview pane after %s", (_name, answer, want) => {
  show(previews(), { answer })
  expect(pane().textContent).toBe(want)
})

test("a picked text row on a preview question shows its text box", () => {
  show(
    options({
      options: [
        { id: "a", label: "Alpha", preview: "┌ alpha ┐" },
        { id: "o", label: "Other", text: true },
      ],
    }),
    { answer: { choice: "o" } },
  )
  expect(screen.getByRole("textbox", { name: "Answer to question 1" })).toBeTruthy()
})

test("a question without previews has no preview pane", () => {
  show(options())
  expect(screen.queryByRole("region", { name: "Option preview" })).toBeNull()
})

test("Chat about this shows only when the card offers it, and needs no pick", () => {
  show(previews())
  expect(screen.queryByRole("button", { name: "Chat about this" })).toBeNull()
  cleanup()
  const onChatAbout = vi.fn()
  show(previews(), { onChatAbout })
  fireEvent.click(screen.getByRole("button", { name: "Chat about this" }))
  expect(onChatAbout).toHaveBeenCalled()
})

test("Huh? shows only when the card is a printed round", () => {
  show(options())
  expect(screen.getByRole("button", { name: "Huh?" })).toBeTruthy()
  cleanup()
  show(options(), { mode: "notes" })
  expect(screen.queryByRole("button", { name: "Huh?" })).toBeNull()
})

describe("bionic reading", () => {
  const card = (extra: Partial<QuestionCard> = {}) =>
    options({
      title: "Pick one",
      context: "Context line",
      body: "Body words here",
      options: [
        { id: "a", label: "Alpha word", consequence: "Ships today" },
        { id: "b", label: "Beta" },
      ],
      ...extra,
    })
  const bold = (el: Element) => el.querySelectorAll("[data-bionic]").length
  const withSwitch = (on: boolean, c: QuestionCard, props = {}) => {
    setBionicReading(on)
    return render(
      <Question card={c} answer={{}} onChange={vi.fn()} onPicked={vi.fn()} {...props} />,
    ).container
  }
  afterEach(() => setBionicReading(false))

  test("with the switch on, the body, option labels and descriptions are split; the rest stays plain", async () => {
    const c = withSwitch(true, card({ links: [{ label: "Mock words", url: "https://x.y/z" }] }))
    await waitFor(() => expect(c.querySelector("p [data-bionic]")).toBeTruthy())
    expect(c.querySelector("p [data-bionic]")?.closest("p")?.textContent).toBe("Body words here")
    const alpha = c.querySelector("[data-answer]") as HTMLElement
    // The name comes from the label element; it holds the full label text. (jsdom spaces the spans of a computed name.)
    const label = document.getElementById(alpha.getAttribute("aria-labelledby") as string)
    expect(label?.textContent).toBe("Alpha word")
    expect(alpha.querySelector("[id$=-label] [data-bionic]")).toBeTruthy()
    expect(alpha.querySelector("[id$=-consequence] [data-bionic]")).toBeTruthy()
    expect(bold(screen.getByRole("button", { name: "Huh?" }))).toBe(0)
    expect(bold(screen.getByText("Context line"))).toBe(0)
    expect(bold(screen.getByText(/Pick one/))).toBe(0)
    expect(bold(screen.getByRole("link", { name: /Mock words/ }))).toBe(0)
    expect(bold(screen.getByRole("button", { name: /Note on question/ }))).toBe(0)
  })

  test("textContent is the same on and off, and with it off nothing is split", () => {
    const off = withSwitch(false, card()).textContent
    expect(bold(document.body)).toBe(0)
    cleanup()
    expect(withSwitch(true, card()).textContent).toBe(off)
  })

  test("a yes-no card's Yes and No rows stay plain", () => {
    withSwitch(true, { label: "1", title: "Go?", kind: "yes-no", yes: "Go ahead", no: "Stop here" })
    for (const row of screen.getAllByRole("button", { pressed: false })) expect(bold(row)).toBe(0)
  })

  test("the note line of a free-text card is split", () => {
    withSwitch(true, { label: "1", title: "Say", kind: "text", note: "Some note words" })
    const note = document.querySelector("[data-bionic]")?.parentElement
    expect(note?.textContent).toBe("Some note words")
  })

  test("the preview pane stays plain", () => {
    withSwitch(
      true,
      card({ options: [{ id: "a", label: "Alpha", preview: "Preview words here" }] }),
    )
    expect(bold(screen.getByRole("region", { name: "Option preview" }))).toBe(0)
  })

  test("a found path in a body and an option label stays plain and linked; the rest is split", async () => {
    setBionicReading(true)
    const { resolver } = stubResolver(["a/b.go", "a/o.go"])
    render(
      <FileLinkProvider resolver={resolver}>
        <Question
          card={card({
            body: "See a/b.go now",
            options: [{ id: "a", label: "Use a/o.go and/or more" }],
          })}
          answer={{}}
          onChange={vi.fn()}
          onPicked={vi.fn()}
        />
      </FileLinkProvider>,
    )
    await act(async () => {})
    const links = screen.getAllByRole("link")
    expect(links.map((l) => l.textContent)).toEqual(["a/b.go", "a/o.go"])
    for (const l of links) expect(bold(l)).toBe(0)
    expect(bold(screen.getAllByRole("button")[0])).toBeGreaterThan(0)
  })
})
