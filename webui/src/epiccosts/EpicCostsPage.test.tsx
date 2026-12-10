import { screen } from "@testing-library/react"
import { renderThemed } from "../ui/render"
import { expect, test } from "vitest"
import { EpicCostsPage } from "./EpicCostsPage"

test("shows the design and slice parts, and a dash for an unmeasured part", async () => {
  renderThemed(
    <EpicCostsPage
      address="gx:feat"
      fetchCosts={async () => ({
        kind: "ok",
        detail: {
          address: "gx:feat",
          total_cost: 12,
          total_agent_time: 95,
          partial: true,
          design: {
            address: "gx:feat",
            agent_time: 60,
            cost: 2,
            partial: true,
            steps: [
              { key: "chart", label: "Charting" },
              { key: "spec", label: "Spec", cost: 2, seconds: 60, tokens: 100 },
            ],
          },
          slices: [
            {
              address: "gx:feat-impl",
              agent_time: 35,
              cost: 10,
              merged: true,
              steps: [
                {
                  key: "implementation",
                  label: "Implementation",
                  tickets: 2,
                  cost: 8,
                  seconds: 30,
                  tokens: 5,
                  models: [
                    { model: "claude-opus-4-8", cost: 6 },
                    { model: "claude-haiku-4-5-20251001", cost: 2 },
                  ],
                },
              ],
            },
          ],
        },
      })}
    />,
  )
  expect(await screen.findByText("Charting")).toBeTruthy()
  expect(screen.getByText("Implementation")).toBeTruthy()
  expect(screen.getAllByText("$2.00").length).toBeGreaterThan(0)
  expect(screen.getByText(/not measured yet/)).toBeTruthy()
  expect(screen.getByText("opus-4-8 75% · haiku-4-5 25%")).toBeTruthy()
})
