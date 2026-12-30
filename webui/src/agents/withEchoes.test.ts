import { expect, test } from "vitest"
import { echoMatches, withEchoes } from "./ChatBody"

const msg = (id: string) => ({ id })
const prompt = (text: string, images?: { id: string }[]) => ({ kind: "prompt", text, images })

test("an echo carries its image ids as thumbnails, also with no text", () => {
  const [e] = withEchoes<{ id: string; images?: { id: string }[] }>(
    [],
    [{ text: "", images: ["i1", "i2"] }],
  )
  expect(e.images).toEqual([{ id: "i1" }, { id: "i2" }])
})

test("an echo with a slide carries it and is matched on its words alone", () => {
  const slides = [{ presentation: "gx:epic", number: 3, id: "s3", title: "Three" }]
  const e = { text: "shorter", images: [], slides }
  const [out] = withEchoes<{ id: string; slides?: typeof slides }>([], [e])
  expect(out.slides).toEqual(slides)
  expect(echoMatches([prompt("shorter")], e)).toBe(1)
})

test("the echo match ignores chips and edge whitespace", () => {
  const e = { text: "look", images: ["i1"] }
  expect(echoMatches([prompt("[Image #1] look ", [{ id: "i1" }])], e)).toBe(1)
  expect(echoMatches([prompt("other")], e)).toBe(0)
})

test("an images-only echo matches images-only prompts with the same count, not text-only ones", () => {
  const e = { text: "", images: ["i1", "i2"] }
  expect(echoMatches([prompt("[Image #1][Image #2]", [{ id: "a" }, { id: "b" }])], e)).toBe(1)
  expect(echoMatches([prompt("[Image #1]", [{ id: "a" }])], e)).toBe(0)
  expect(echoMatches([prompt("hello")], e)).toBe(0)
})
const ids = (all: { id: string }[]) => all.map((m) => m.id)

const log = { id: "f1", name: "server.log", size: 49152 }
const sent = (files: { id: string }[], images?: { id: string }[]) => ({
  kind: "prompt",
  text: "",
  files,
  images,
})

test("an echo carries its files with names and sizes", () => {
  const [e] = withEchoes<{ id: string; files?: unknown[] }>(
    [],
    [{ text: "", images: [], files: [log] }],
  )
  expect(e.files).toEqual([log])
})

test("a files-only echo matches only files-only prompts with the same file and image counts", () => {
  const e = { text: "", images: [], files: [log] }
  expect(echoMatches([sent([{ id: "a" }])], e)).toBe(1)
  expect(echoMatches([sent([{ id: "a" }, { id: "b" }])], e)).toBe(0)
  expect(echoMatches([sent([{ id: "a" }], [{ id: "i" }])], e)).toBe(0)
  expect(echoMatches([prompt("")], e)).toBe(0)
})

test("an echo sits after the message that was last when it was sent, so later replies land below it", () => {
  const out = withEchoes(
    [msg("a"), msg("b"), msg("reply")],
    [{ text: "hi", images: [], after: "a" }],
  )
  expect(ids(out)).toEqual(["a", "echo-0", "b", "reply"])
})

test("echoes with one anchor keep their send order", () => {
  const out = withEchoes(
    [msg("a"), msg("b")],
    [
      { text: "one", images: [], after: "a" },
      { text: "two", images: [], after: "a" },
    ],
  )
  expect(ids(out)).toEqual(["a", "echo-0", "echo-1", "b"])
})

test("echoes with different anchors each land at their own place", () => {
  const out = withEchoes(
    [msg("a"), msg("b"), msg("c")],
    [
      { text: "one", images: [], after: "a" },
      { text: "two", images: [], after: "c" },
    ],
  )
  expect(ids(out)).toEqual(["a", "echo-0", "b", "c", "echo-1"])
})

test("an echo sent into an empty chat goes first; one whose anchor is gone goes last", () => {
  const out = withEchoes(
    [msg("a")],
    [
      { text: "first", images: [] },
      { text: "lost", images: [], after: "gone" },
    ],
  )
  expect(ids(out)).toEqual(["echo-0", "a", "echo-1"])
})

test("the echo match ignores whitespace runs inside the text", () => {
  const e = { text: "1. a\n2.  b", images: [] }
  expect(echoMatches([prompt("1. a\n2. b")], e)).toBe(1)
})
