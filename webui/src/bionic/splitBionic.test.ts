import { describe, expect, it } from "vitest"
import { splitBionic } from "./splitBionic"

const joined = (s: string) =>
  splitBionic(s)
    .map((p) => p.text)
    .join("")

const bolds = (s: string) =>
  splitBionic(s)
    .filter((p) => p.bold)
    .map((p) => p.text)

describe("splitBionic", () => {
  it("returns no pieces for an empty string", () => {
    expect(splitBionic("")).toEqual([])
  })

  it("splits a word into a bold lead and a rest, keeping spaces plain", () => {
    expect(splitBionic("hello world")).toEqual([
      { text: "he", bold: true },
      { text: "llo ", bold: false },
      { text: "wo", bold: true },
      { text: "rld", bold: false },
    ])
  })

  it.each([
    ["a", "a"],
    ["to", "t"],
    ["the", "t"],
    ["four", "fo"],
    ["fives", "fi"],
    ["sixsix", "si"],
    ["sevenxx", "sev"],
    ["abcdefghij", "abcd"],
  ])("bolds the lead of %s as %s", (word, lead) => {
    expect(bolds(word)).toEqual([lead])
  })

  it("keeps an ASCII apostrophe inside one word", () => {
    expect(bolds("don't")).toEqual(["do"])
  })

  it("treats a typographic apostrophe between letters like an ASCII one", () => {
    expect(bolds("don’t")).toEqual(["do"])
  })

  it("ends a word at a hyphen, slash or dot", () => {
    expect(bolds("well-known")).toEqual(["we", "kn"])
    expect(bolds("a/b")).toEqual(["a", "b"])
    expect(bolds("hello.world")).toEqual(["he", "wo"])
  })

  it.each(["v2", "a1b2", "2026", "49cd51984"])("keeps %s plain", (token) => {
    expect(splitBionic(token)).toEqual([{ text: token, bold: false }])
  })

  it("keeps the digit token plain and bolds the other part of v2-beta", () => {
    expect(splitBionic("v2-beta")).toEqual([
      { text: "v2-", bold: false },
      { text: "be", bold: true },
      { text: "ta", bold: false },
    ])
  })

  it("changes Greek and Cyrillic words", () => {
    expect(bolds("καλημέρα")).toEqual(["καλ"])
    expect(bolds("привет")).toEqual(["пр"])
  })

  it("changes Hebrew words and keeps marks with their letter", () => {
    expect(bolds("שלום")).toEqual(["של"])
    expect(bolds("שָׁלוֹם")).toEqual(["שָׁל"])
    expect(joined("שָׁלוֹם")).toBe("שָׁלוֹם")
  })

  it("leaves Arabic, CJK and Thai words plain", () => {
    for (const word of ["مرحبا", "你好世界", "こんにちは", "สวัสดี"]) {
      expect(splitBionic(word)).toEqual([{ text: word, bold: false }])
    }
  })

  it("leaves a word of mixed scripts plain unless all scripts are allowed", () => {
    expect(bolds("helloمرحبا")).toEqual([])
    expect(bolds("helloпривет")).toEqual(["hell"])
  })

  it("never cuts a surrogate pair", () => {
    const word = "𐐨𐐩𐐪𐐫"
    expect(joined(word)).toBe(word)
  })

  it("joins to the input for mixed samples", () => {
    for (const s of [
      "Hello, world! It's v2-beta (49cd51984) a/b 你好 שָׁלוֹם.",
      "  leading and trailing  ",
      "line\nbreak\ttab",
    ]) {
      expect(joined(s)).toBe(s)
    }
  })
})
