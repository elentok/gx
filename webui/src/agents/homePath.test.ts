import { expect, test } from "vitest"
import { tildePath } from "./homePath"

test("replaces the home prefix at a path boundary", () => {
  expect(tildePath("/home/me/dev/gx", "/home/me")).toBe("~/dev/gx")
  expect(tildePath("/home/me", "/home/me")).toBe("~")
  expect(tildePath("/home/me/", "/home/me/")).toBe("~/")
})

test("leaves other paths alone", () => {
  expect(tildePath("/home/media/x", "/home/me")).toBe("/home/media/x")
  expect(tildePath("/srv/x", "/home/me")).toBe("/srv/x")
})

test("shows the full path when home is unknown", () => {
  expect(tildePath("/home/me/x", undefined)).toBe("/home/me/x")
  expect(tildePath("/home/me/x", "")).toBe("/home/me/x")
  expect(tildePath("/home/me/x", "/")).toBe("/home/me/x")
})
