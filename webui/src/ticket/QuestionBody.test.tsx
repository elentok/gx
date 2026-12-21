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

test("with the bionic switch on, the answer page's option rows are split", () => {
  setBionicReading(true)
  renderThemed(<QuestionBody latest={latest} answer={{}} onChange={() => {}} footer={null} />)
  expect(
    screen.getAllByRole("button", { pressed: false })[0].querySelector("[data-bionic]"),
  ).toBeTruthy()
})
