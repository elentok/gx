import { cleanup, screen } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import { setBionicReading } from "../bionicReading"
import type { DetailRound } from "../generated/server"
import { renderThemed } from "../ui/render"
import { QuestionBody } from "./QuestionBody"

afterEach(() => {
  cleanup()
  setBionicReading(false)
})

const latest: DetailRound = {
  seq: 1,
  by: "agent",
  summary: "Pick one",
  outcome: "",
  kind: "options",
  options: [{ id: "a", label: "First choice" }],
}

test("a round with pictures shows them on the answer page", () => {
  const side = (label: string) => ({ label, src: `/${label}.png`, w: 10, h: 20, marks: [] })
  const { container } = renderThemed(
    <QuestionBody
      latest={{ ...latest, pictures: [side("Mock"), side("Build")] }}
      answer={{}}
      onChange={() => {}}
      footer={null}
    />,
  )
  expect(container.querySelector('[data-mock-part="question-pictures"]')).toBeTruthy()
})

test("with the bionic switch on, the answer page's option rows are split", () => {
  setBionicReading(true)
  renderThemed(<QuestionBody latest={latest} answer={{}} onChange={() => {}} footer={null} />)
  expect(
    screen.getAllByRole("button", { pressed: false })[0].querySelector("[data-bionic]"),
  ).toBeTruthy()
})
