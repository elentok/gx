import { LuFileArchive, LuFileText, LuVideo } from "react-icons/lu"
import { describe, expect, it } from "vitest"
import { fileIcon } from "./FileChips"

describe("fileIcon", () => {
  it("shows the video camera for a video file", () => {
    expect(fileIcon("screen-recording.mov")).toBe(LuVideo)
  })

  it("keeps the archive icon for an archive", () => {
    expect(fileIcon("logs.zip")).toBe(LuFileArchive)
  })

  it("keeps the text icon for a text file", () => {
    expect(fileIcon("server.log")).toBe(LuFileText)
  })
})
