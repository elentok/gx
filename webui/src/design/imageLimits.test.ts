import { describe, expect, it } from "vitest"
import {
  MAX_IMAGE_BYTES,
  MSG_MAX_IMAGES,
  MSG_TOO_LARGE,
  checkImages,
  type ImageCheck,
} from "./imageLimits"

const PNG = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]
const JPEG = [0xff, 0xd8, 0xff, 0xe0]
const GIF = [0x47, 0x49, 0x46, 0x38, 0x39, 0x61]
const WEBP = [0x52, 0x49, 0x46, 0x46, 0, 0, 0, 0, 0x57, 0x45, 0x42, 0x50]
const HEIC = [0, 0, 0, 0x18, 0x66, 0x74, 0x79, 0x70, 0x68, 0x65, 0x69, 0x63]

const file = (bytes: number[] | string, name = "x.bin") =>
  new File([typeof bytes === "string" ? bytes : new Uint8Array(bytes)], name)

const uploads = (r: ImageCheck) => r.checked.flatMap((c) => (c.upload ? [c.upload] : []))
const refusals = (r: ImageCheck) => r.checked.filter((c) => c.refused)

describe("checkImages", () => {
  it.each([
    ["PNG", PNG],
    ["JPEG", JPEG],
    ["GIF", GIF],
    ["WebP", WEBP],
  ])("accepts %s bytes", async (_, bytes) => {
    const r = await checkImages([file(bytes)], 0)
    expect(uploads(r)).toHaveLength(1)
    expect(r.error).toBe("")
  })

  it("decides by bytes: a PNG named a.txt is an image, a renamed text file is a file", async () => {
    const image = file(PNG, "a.txt")
    const text = file("hello world, not an image", "a.png")
    const r = await checkImages([image, text], 0)
    expect(uploads(r)).toEqual([image, text])
    expect(r.checked.map((c) => c.info?.name)).toEqual([undefined, "a.png"])
  })

  it.each([
    ["an SVG", file('<svg xmlns="http://www.w3.org/2000/svg"/>', "a.svg")],
    ["HEIC bytes", file(HEIC, "a.heic")],
  ])("accepts %s as a file", async (_, f) => {
    const r = await checkImages([f], 0)
    expect(uploads(r)).toEqual([f])
    expect(r.error).toBe("")
  })

  it("refuses a file over 20 MB", async () => {
    const bytes = new Uint8Array(MAX_IMAGE_BYTES + 1)
    bytes.set(PNG)
    const r = await checkImages([new File([bytes], "big.png")], 0)
    expect(uploads(r)).toHaveLength(0)
    expect(r.error).toBe(MSG_TOO_LARGE)
  })

  it("marks a too large file that is not an image, and leaves the line to its chip", async () => {
    const r = await checkImages([new File([new Uint8Array(MAX_IMAGE_BYTES + 1)], "big.mov")], 0)
    expect(r.checked).toEqual([
      { refused: MSG_TOO_LARGE, info: { name: "big.mov", size: MAX_IMAGE_BYTES + 1 } },
    ])
    expect(r.error).toBe("")
  })

  it("adds the first 10 and refuses the 11th", async () => {
    const r = await checkImages(
      Array.from({ length: 11 }, () => file(PNG)),
      0,
    )
    expect(uploads(r)).toHaveLength(10)
    expect(refusals(r)).toEqual([])
    expect(r.error).toBe(MSG_MAX_IMAGES)
  })

  it("counts images already in the draft", async () => {
    const r = await checkImages([file(PNG), file(PNG)], 9)
    expect(uploads(r)).toHaveLength(1)
    expect(r.error).toBe(MSG_MAX_IMAGES)
  })
})
