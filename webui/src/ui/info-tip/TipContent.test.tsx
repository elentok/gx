import { Tooltip } from "@chakra-ui/react"
import { cleanup, screen } from "@testing-library/react"
import { afterEach, expect, it } from "vitest"
import { renderThemed } from "../render"
import { TipContent } from "./TipContent"

afterEach(cleanup)

it("shows its children with the box radius and the max width", () => {
  renderThemed(
    <Tooltip.Root open>
      <TipContent>Resets Friday</TipContent>
    </Tooltip.Root>,
  )
  const content = screen.getByRole("tooltip")
  expect(content.textContent).toBe("Resets Friday")
  // jsdom cannot compute theme tokens, so read the rules written for the content.
  const rules = [...document.querySelectorAll("style")]
    .flatMap((s) => (s.textContent ?? "").split("\n"))
    .filter((line) => [...content.classList].some((c) => line.includes(`.${c}{`)))
    .join("\n")
  expect(rules).toMatch(/border-radius:var\(--chakra-radii-box\)/)
  expect(rules).toMatch(/max-width:var\(--chakra-sizes-64\)/)
})
