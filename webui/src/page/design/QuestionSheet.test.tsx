import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { useState } from "react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { setBionicReading } from "../../bionicReading"
import type { SessionRoundCard } from "../../generated/server"
import { NO_SIDEBAR_SWIPE_ATTR } from "../../shell/useSidebarSwipe"
import { typeInLargeEditor } from "../../ui/expandable-text/testing"
import { renderThemed } from "../../ui/render"
import { Question } from "../../ui/question-sheet/Question"
import { allAnswered, type Answers } from "../../ui/question-sheet/round"
import { QuestionSheet } from "./QuestionSheet"

const vi_state = vi.hoisted(() => ({ on: false }))
vi.mock("../../vimode", () => ({ useViMode: () => vi_state.on, useViEscape: () => "" }))

afterEach(() => {
  cleanup()
  vi_state.on = false
})

test("an options row shows letter, label, muted id and the consequence line", () => {
  renderThemed(
    <Question
      card={card({
        kind: "options",
        options: [
          { id: "alpha", label: "First", consequence: "Ships today" },
          { id: "beta", label: "Second" },
        ],
      })}
      answer={{}}
      onChange={() => {}}
      onPicked={() => {}}
    />,
  )
  const rows = screen.getAllByRole("button", { pressed: false })
  expect(rows[0].textContent).toBe("AFirstalphaShips today")
  expect(rows[1].textContent).toBe("BSecondbeta")
})

test("with the bionic switch on, the sheet's option rows are split", () => {
  setBionicReading(true)
  renderThemed(
    <QuestionSheet
      round={[card({ kind: "options", options: [{ id: "alpha", label: "First one" }] })]}
      answers={{}}
      onAnswers={() => {}}
    />,
  )
  expect(document.querySelector("[data-answer] [data-bionic]")).toBeTruthy()
  setBionicReading(false)
})

test("yes-no buttons read Yes and No with the consequence under them", () => {
  renderThemed(
    <Question
      card={card({ kind: "yes-no", yes: "Go ahead", no: "Stop here" })}
      answer={{}}
      onChange={() => {}}
      onPicked={() => {}}
    />,
  )
  const rows = screen.getAllByRole("button", { pressed: false })
  expect(rows[0].textContent).toBe("YesGo ahead")
  expect(rows[1].textContent).toBe("NoStop here")
})

test("a text answer and a note turn AutoFill off and get distinct names", () => {
  renderThemed(
    <Question
      card={card({ kind: "text" })}
      answer={{ note: "n" }}
      onChange={() => {}}
      onPicked={() => {}}
    />,
  )
  const answer = screen.getByLabelText("Answer to question 1")
  const note = screen.getByLabelText("Note text for question 1")
  expect(answer.getAttribute("autocomplete")).toBe("off")
  expect(note.getAttribute("autocomplete")).toBe("off")
  expect(answer.getAttribute("name")).toBe("question-answer")
  expect(note.getAttribute("name")).toBe("question-note")
})

const card = (over: Partial<SessionRoundCard> = {}): SessionRoundCard => ({
  label: "1",
  title: "Pick",
  body: "",
  kind: "text",
  ...over,
})

test.each([
  [false, 2],
  [true, 5],
])("text answer rows (big=%s)", (big, rows) => {
  renderThemed(
    <Question card={card()} answer={{}} onChange={() => {}} onPicked={() => {}} big={big} />,
  )
  expect(screen.getByLabelText("Answer to question 1")).toHaveProperty("rows", rows)
})

test("a picked text row's box has fixed wording and the option text stays on its button", () => {
  const option = "Tell Claude what to change"
  renderThemed(
    <Question
      card={card({ kind: "options", options: [{ id: "other", label: option, text: true }] })}
      answer={{ choice: "other" }}
      onChange={() => {}}
      onPicked={() => {}}
    />,
  )
  const box = screen.getByRole("textbox", { name: "Answer to question 1" })
  expect(box.getAttribute("placeholder")).toBe("Your answer")
  expect(screen.getByRole("button", { name: option, pressed: true }).textContent).toContain(option)
})

function KindHarness({ kind, seen }: { kind: string; seen: Answers[] }) {
  const [answers, setAnswers] = useState<Answers>({})
  return (
    <QuestionSheet
      round={[card({ label: "2", title: "Pick one", kind })]}
      answers={answers}
      onAnswers={(u) =>
        setAnswers((a) => {
          const next = u(a)
          seen.push(next)
          return next
        })
      }
    />
  )
}

test("the text answer's large editor is titled with the question and its text reaches onAnswers; choice questions have no answer field", async () => {
  const seen: Answers[] = []
  renderThemed(<KindHarness kind="text" seen={seen} />)
  fireEvent.click(screen.getByLabelText("Open the note in a large editor"))
  expect(screen.getByRole("dialog").getAttribute("aria-label")).toBe("Answer to Q2 - Pick one")
  await typeInLargeEditor("Answer to Q2 - Pick one", "yes please")
  expect(seen.at(-1)?.["2"]?.text).toBe("yes please")
  cleanup()
  renderThemed(<KindHarness kind="yes-no" seen={seen} />)
  expect(screen.queryByLabelText("Answer to question 2")).toBeNull()
})

test.each([false, true])("note opens five rows tall (big=%s)", (big) => {
  renderThemed(
    <Question card={card()} answer={{}} onChange={() => {}} onPicked={() => {}} big={big} />,
  )
  fireEvent.click(screen.getByLabelText("Note on question 1"))
  expect(screen.getByLabelText("Note text for question 1")).toHaveProperty("rows", 5)
})

function NoteHarness({ seen }: { seen: Answers[] }) {
  const [answers, setAnswers] = useState<Answers>({})
  return (
    <QuestionSheet
      round={[card({ label: "2", title: "Pick one" })]}
      answers={answers}
      onAnswers={(u) =>
        setAnswers((a) => {
          const next = u(a)
          seen.push(next)
          return next
        })
      }
    />
  )
}

test("the question note's large editor is titled with the question and its text reaches onAnswers", async () => {
  const seen: Answers[] = []
  renderThemed(<NoteHarness seen={seen} />)
  fireEvent.click(screen.getByLabelText("Note on question 2"))
  // The text answer has its own expand button above the note's.
  fireEvent.click(screen.getAllByLabelText("Open the note in a large editor")[1])
  expect(screen.getByRole("dialog").getAttribute("aria-label")).toBe("Note on Q2 - Pick one")
  await typeInLargeEditor("Note on Q2 - Pick one", "hello")
  expect(seen.at(-1)?.["2"]?.note).toBe("hello")
})

test("vi on: Esc in the note's large editor closes neither the editor nor the sheet", async () => {
  vi_state.on = true
  renderThemed(<NoteHarness seen={[]} />)
  fireEvent.click(screen.getByLabelText("Note on question 2"))
  fireEvent.click(screen.getAllByLabelText("Open the note in a large editor")[1])
  const editor = await screen.findByRole("textbox", { name: "Note on Q2 - Pick one text" })
  fireEvent.keyDown(editor, { key: "Escape" })
  expect(screen.getByRole("dialog")).toBeTruthy()
  expect(screen.getByRole("group", { name: "Questions" })).toBeTruthy()
})

function HuhHarness({ kind }: { kind: string }) {
  const [answers, setAnswers] = useState<Answers>({})
  return (
    <>
      <QuestionSheet round={[card({ kind })]} answers={answers} onAnswers={(u) => setAnswers(u)} />
      <output>{JSON.stringify(answers["1"])}</output>
    </>
  )
}

test.each(["text", "yes-no"])(
  "Huh? on a %s question marks it huh, and a pick replaces the mark",
  (kind) => {
    renderThemed(<HuhHarness kind={kind} />)
    fireEvent.click(screen.getByText("Huh?"))
    expect(screen.getByText("1 of 1 answered")).toBeTruthy()
    expect(JSON.parse(screen.getByRole("status").textContent ?? "")).toMatchObject({ huh: true })
    if (kind === "yes-no") {
      fireEvent.click(screen.getByText("Yes"))
      const a = JSON.parse(screen.getByRole("status").textContent ?? "")
      expect(a.choice).toBe("yes")
      expect(a.huh).toBeFalsy()
    }
  },
)

test("the cards row opts out of the sidebar swipe", () => {
  renderThemed(
    <QuestionSheet
      round={[card({ label: "1", kind: "yes-no" }), card({ label: "2", kind: "yes-no" })]}
      answers={{}}
      onAnswers={() => {}}
    />,
  )
  const row = screen.getByRole("group", { name: "Question 1 of 2" }).parentElement
  expect(row?.hasAttribute(NO_SIDEBAR_SWIPE_ATTR)).toBe(true)
})

const scrollRound = [
  card({ label: "1", kind: "yes-no", title: "A" }),
  card({ label: "2", kind: "yes-no", title: "B" }),
  card({ label: "3", kind: "text", title: "C" }),
]

function ScrollHarness({ focus }: { focus?: { index: number } }) {
  const [answers, setAnswers] = useState<Answers>({})
  return (
    <QuestionSheet
      round={scrollRound}
      answers={answers}
      onAnswers={(u) => setAnswers(u)}
      focus={focus}
    />
  )
}

function Refocus() {
  const [focus, setFocus] = useState<{ index: number }>({ index: 1 })
  return (
    <>
      <button type="button" onClick={() => setFocus({ index: 1 })}>
        refocus
      </button>
      <ScrollHarness focus={focus} />
    </>
  )
}

describe("a move scrolls the body to the top", () => {
  const Harness = ScrollHarness
  const body = () => screen.getByTestId("question-body")
  const scrolled = () => {
    body().scrollTop = 120
  }

  test.each([
    ["a dot", () => fireEvent.click(screen.getByLabelText("Question 3"))],
    ["Next", () => fireEvent.click(screen.getByText("Next →"))],
    ["a pick", () => fireEvent.click(screen.getAllByText("Yes")[0])],
  ])("%s", (_, move) => {
    renderThemed(<Harness />)
    scrolled()
    move()
    expect(body().scrollTop).toBe(0)
  })

  test("Prev", () => {
    renderThemed(<Harness />)
    fireEvent.click(screen.getByText("Next →"))
    scrolled()
    fireEvent.click(screen.getByText("← Prev"))
    expect(body().scrollTop).toBe(0)
  })

  test("a new focus object, even for the same question", () => {
    renderThemed(<Refocus />)
    scrolled()
    fireEvent.click(screen.getByText("refocus"))
    expect(body().scrollTop).toBe(0)
  })

  test("a note toggle or typing on the same question leaves it alone", () => {
    renderThemed(<Harness />)
    fireEvent.click(screen.getByLabelText("Question 3"))
    scrolled()
    fireEvent.click(screen.getByLabelText("Note on question 3"))
    fireEvent.change(screen.getByLabelText("Answer to question 3"), {
      target: { value: "hi" },
    })
    expect(body().scrollTop).toBe(120)
  })
})

function PickHarness({ round }: { round: SessionRoundCard[] }) {
  const [answers, setAnswers] = useState<Answers>({})
  return <QuestionSheet round={round} answers={answers} onAnswers={(u) => setAnswers(u)} />
}

describe("what a pick does", () => {
  const options = [
    { id: "a", label: "Ay" },
    { id: "b", label: "Bee" },
  ]
  const plain = (label: string) => card({ label, kind: "options", options })
  const previewed = (label: string) =>
    card({ label, kind: "options", options: options.map((o) => ({ ...o, preview: o.label })) })
  const slide = (k: number) => screen.getByLabelText(`Question ${k} of 3`)
  const pick = (k: number, name: RegExp) =>
    fireEvent.click(within(slide(k)).getByRole("button", { name, hidden: true }))
  const currentDot = () =>
    screen.getByRole("group", { name: "Questions" }).querySelector("[aria-current=step]")?.ariaLabel

  test("an Option preview card stays on the question, also on one without previews", () => {
    renderThemed(<PickHarness round={[previewed("1"), previewed("2"), plain("3")]} />)
    for (const k of [1, 2, 3]) {
      fireEvent.click(screen.getByRole("button", { name: new RegExp(`^Question ${k}`) }))
      pick(k, /Ay/)
      expect(currentDot()).toBe(`Question ${k}, answered`)
    }
    pick(3, /Bee/)
    expect(within(slide(3)).getByRole("button", { name: /Bee/ }).ariaPressed).toBe("true")
    expect(within(slide(3)).getByRole("button", { name: /Ay/ }).ariaPressed).toBe("false")
  })

  test("a card without previews moves on", () => {
    renderThemed(<PickHarness round={[plain("1"), plain("2"), plain("3")]} />)
    pick(1, /Ay/)
    expect(currentDot()).toBe("Question 2")
  })
})

describe("the Submit rule", () => {
  const cards = [
    { label: "1", title: "A", kind: "yes-no" },
    {
      label: "2",
      title: "B",
      kind: "options",
      options: [
        { id: "go", label: "Go" },
        { id: "change", label: "Tell Claude what to change", text: true },
      ],
    },
    { label: "3", title: "C", kind: "multi-select", options: [{ id: "x", label: "X" }] },
  ]

  test("a card is answered only when every question is", () => {
    expect(allAnswered(cards, { "1": { choice: "yes" }, "2": { choice: "go" } })).toBe(false)
    expect(
      allAnswered(cards, {
        "1": { choice: "yes" },
        "2": { choice: "go" },
        "3": { choices: ["X"] },
      }),
    ).toBe(true)
    expect(
      allAnswered(cards, { "1": { huh: true }, "2": { choice: "go" }, "3": { choices: [] } }),
    ).toBe(false)
  })

  test("a picked text row stays unanswered while its text is empty", () => {
    const base = { "1": { choice: "yes" }, "3": { choices: ["X"] } }
    expect(allAnswered(cards, { ...base, "2": { choice: "change" } })).toBe(false)
    expect(allAnswered(cards, { ...base, "2": { choice: "change", text: "  " } })).toBe(false)
    expect(allAnswered(cards, { ...base, "2": { choice: "change", text: "shorter" } })).toBe(true)
  })
})

const keyboardRound = [
  card({ label: "1", kind: "yes-no", title: "A" }),
  card({ label: "2", kind: "yes-no", title: "B" }),
]

function KeyboardHarness({ initial = {} }: { initial?: Answers }) {
  const [answers, setAnswers] = useState<Answers>(initial)
  return (
    <>
      <QuestionSheet round={keyboardRound} answers={answers} onAnswers={(u) => setAnswers(u)} />
      <button
        type="button"
        data-send-answers=""
        onClick={() => document.body.setAttribute("data-sent", "1")}
      >
        Send answers
      </button>
    </>
  )
}

function TextHarness() {
  const [answers, setAnswers] = useState<Answers>({})
  return (
    <QuestionSheet
      round={[card({ label: "1", kind: "text", title: "A" })]}
      answers={answers}
      onAnswers={(u) => setAnswers(u)}
      mode="plain"
    />
  )
}

describe("keyboard", () => {
  const Harness = KeyboardHarness
  const q = (k: number) =>
    document.querySelectorAll<HTMLElement>(`[role=group][aria-label$=" of 2"]`)[k]
  const answer = (k: number, i: number) => q(k).querySelectorAll<HTMLElement>("[data-answer]")[i]
  const key = (k: string, init: KeyboardEventInit = {}) =>
    fireEvent.keyDown(document.activeElement ?? document.body, { key: k, ...init })

  test("n goes to the next question's first answer; p returns to the selected answer", async () => {
    renderThemed(<Harness initial={{ "1": { choice: "no" } }} />)
    answer(0, 0).focus()
    key("n")
    await waitFor(() => expect(document.activeElement).toBe(answer(1, 0)))
    key("p")
    await waitFor(() => expect(document.activeElement).toBe(answer(0, 1)))
  })

  test("p lands on the first answer when none is selected", async () => {
    renderThemed(<Harness />)
    answer(0, 0).focus()
    key("n")
    await waitFor(() => expect(document.activeElement).toBe(answer(1, 0)))
    key("p")
    await waitFor(() => expect(document.activeElement).toBe(answer(0, 0)))
  })

  test.each([
    ["j", "k"],
    ["ArrowDown", "ArrowUp"],
  ])("%s / %s move between answers and stop at the ends", (down, up) => {
    renderThemed(<Harness />)
    answer(0, 0).focus()
    // Yes, No and Huh?.
    key(down)
    key(down)
    expect(document.activeElement).toBe(answer(0, 2))
    key(down)
    expect(document.activeElement).toBe(answer(0, 2))
    key(up)
    expect(document.activeElement).toBe(answer(0, 1))
  })

  test("N opens the note and focuses it; Esc leaves the box so keys work again", async () => {
    renderThemed(<Harness />)
    answer(0, 0).focus()
    key("N")
    const note = await screen.findByLabelText("Note text for question 1")
    await waitFor(() => expect(document.activeElement).toBe(note))
    key("n")
    expect(document.activeElement).toBe(note)
    key("Escape")
    expect(document.activeElement).toBe(answer(0, 0))
    key("N")
    await waitFor(() => expect(document.activeElement).toBe(note))
  })

  test("Esc in a text question's box (no answer button) blurs it and focuses the question's row", () => {
    renderThemed(<TextHarness />)
    const box = document.querySelector<HTMLElement>("textarea")!
    box.focus()
    key("Escape")
    expect(document.activeElement).toBe(screen.getByRole("group", { name: "Question 1 of 1" }))
  })

  test("vi on: N focuses the inline note editor; n, p and Cmd+Enter act in it, not on the sheet", async () => {
    vi_state.on = true
    renderThemed(<Harness />)
    // The note focus lands in a frame after N, and a loaded run can have another focus move win
    // that frame. Pressing N again from an answer is idempotent, so poll the whole action.
    await waitFor(() => {
      const el = document.activeElement as HTMLElement
      if (!el.matches("[data-prompt-box][name=question-note]")) {
        answer(0, 0).focus()
        key("N")
      }
      expect(document.activeElement?.matches("[data-prompt-box][name=question-note]")).toBe(true)
    })
    const note = document.activeElement
    key("n")
    key("p")
    expect(document.activeElement).toBe(note)
    await waitFor(() => {
      if (!document.body.hasAttribute("data-sent")) key("Enter", { metaKey: true })
      expect(document.body.getAttribute("data-sent")).toBe("1")
    })
    document.body.removeAttribute("data-sent")
  })

  test("Cmd+Enter presses Send answers, also from a text box", async () => {
    renderThemed(<Harness />)
    answer(0, 0).focus()
    key("N")
    await waitFor(() => expect(document.activeElement?.tagName).toBe("TEXTAREA"))
    key("Enter", { metaKey: true })
    expect(document.body.getAttribute("data-sent")).toBe("1")
    document.body.removeAttribute("data-sent")
  })
})

test("a claim card shows the four claim lines and the Not verified information, and Yes is an answer", () => {
  const seen: ((all: Answers) => Answers)[] = []
  const body = [
    "- Claim: The server counts the unchecked claim boxes.",
    "- Proof it had: server/epics",
    "- The checker found: The server counts only the review findings.",
    "- Applied fix: The spec now says the skill's detection reads the claim boxes.",
    "",
    "**Not verified** (information, no answer needed)",
    "",
    "- C3: A restarted server keeps an open round. Proof: demo:claim-epic/01",
  ].join("\n")
  renderThemed(
    <QuestionSheet
      round={[card({ label: "Q14", title: "Accept the fix for C2?", kind: "yes-no", body })]}
      answers={{}}
      onAnswers={(u) => seen.push(u)}
    />,
  )
  expect(screen.getAllByRole("group", { name: /^Question / })).toHaveLength(1)
  for (const line of [
    "Claim: The server counts the unchecked claim boxes.",
    "Proof it had: server/epics",
    "The checker found: The server counts only the review findings.",
    "Applied fix: The spec now says the skill's detection reads the claim boxes.",
    "C3: A restarted server keeps an open round. Proof: demo:claim-epic/01",
  ])
    expect(screen.getByText(line)).toBeTruthy()
  expect(screen.getByText("Not verified").parentElement?.textContent).toBe(
    "Not verified (information, no answer needed)",
  )
  fireEvent.click(screen.getByRole("button", { name: /^Yes/ }))
  expect(seen.at(-1)?.({}).Q14.choice).toBe("yes")
})
