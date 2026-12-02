import { fireEvent } from "@testing-library/react"
import { LuWifiOff } from "react-icons/lu"
import { describe, expect, it, vi } from "vitest"
import { renderThemed } from "../render"
import { Strip, STRIP_TONES } from "./Strip"

const base = { tone: "waiting", icon: <LuWifiOff />, title: "Offline" } as const

describe("Strip", () => {
  it.each(STRIP_TONES)("carries tone %s on the status row", (tone) => {
    const { getByRole } = renderThemed(<Strip {...base} tone={tone} />)
    expect(getByRole("status").getAttribute("data-tone")).toBe(tone)
  })

  it("shows the title and the detail", () => {
    const { getByRole } = renderThemed(<Strip {...base} detail={<code>gx migrate</code>} />)
    expect(getByRole("status").textContent).toContain("Offline")
    expect(getByRole("status").querySelector("code")?.textContent).toBe("gx migrate")
  })

  it("shows a problem as an alert, and none without one", () => {
    const quiet = renderThemed(<Strip {...base} />)
    expect(quiet.queryByRole("alert")).toBeNull()
    quiet.unmount()
    const { getByRole } = renderThemed(<Strip {...base} problem="failed: exit 1" />)
    expect(getByRole("alert").textContent).toBe("failed: exit 1")
  })

  it("renders the buttons", () => {
    const { getByRole } = renderThemed(
      <Strip {...base} actions={<button type="button">Retry</button>} />,
    )
    expect(getByRole("button", { name: "Retry" })).toBeTruthy()
  })

  it("has no close button without onClose", () => {
    const { queryByRole } = renderThemed(<Strip {...base} />)
    expect(queryByRole("button", { name: "Close" })).toBeNull()
  })

  it("calls onClose from the close button", () => {
    const onClose = vi.fn()
    const { getByRole } = renderThemed(<Strip {...base} onClose={onClose} />)
    fireEvent.click(getByRole("button", { name: "Close" }))
    expect(onClose).toHaveBeenCalledOnce()
  })

  it("marks the row, buttons and close button with the mock part name", () => {
    const { getByRole } = renderThemed(
      <Strip
        {...base}
        part="node"
        actions={<button type="button">Retry</button>}
        onClose={() => {}}
      />,
    )
    expect(getByRole("status").getAttribute("data-mock-part")).toBe("strip-node")
    expect(
      getByRole("button", { name: "Retry" }).parentElement?.getAttribute("data-mock-part"),
    ).toBe("actions-node")
    expect(getByRole("button", { name: "Close" }).getAttribute("data-mock-part")).toBe("close-node")
  })
})
