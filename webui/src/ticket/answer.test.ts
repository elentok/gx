// @vitest-environment node
import { describe, expect, it } from "vitest"
import { answeredView, hasOpenQuestion, type Sent } from "./answer"

const open = { answered: false, latest: { seq: 3, outcome: "open" } }
const byPerson = { seq: 3, outcome: "open", answer: { how: "answer" } }
const adopted: Sent = { seq: 2, outcome: "adopted" }

describe("answeredView", () => {
  it("is none for a round without an answer", () => {
    expect(answeredView(open, null)).toBe("none")
  })

  it("is none without a latest round, even after an adopted send", () => {
    expect(answeredView({ answered: false }, adopted)).toBe("none")
  })

  it("shows the sent card for a person's queued answer", () => {
    expect(answeredView({ answered: true, latest: byPerson }, null)).toBe("sent-card")
  })

  it("shows the sent card for a person's answer this page sent", () => {
    const sent: Sent = { seq: 3, outcome: "delivered" }
    expect(answeredView({ answered: false, latest: byPerson }, sent)).toBe("sent-card")
  })

  it("shows the sent card for an adopted send of another round", () => {
    expect(answeredView(open, adopted)).toBe("sent-card")
  })

  it("is compact for a round a recovery verb closed", () => {
    const latest = { seq: 3, outcome: "resumed", answer: { how: "resume" } }
    expect(answeredView({ answered: false, latest }, null)).toBe("compact")
  })

  it("is none for a delivered answer after a reload", () => {
    expect(answeredView({ answered: false, latest: byPerson }, null)).toBe("none")
  })
})

describe("hasOpenQuestion", () => {
  it("is true only while the latest round is open", () => {
    expect(hasOpenQuestion(open)).toBe(true)
    expect(hasOpenQuestion({ latest: { outcome: "resumed" } })).toBe(false)
    expect(hasOpenQuestion({})).toBe(false)
  })
})
