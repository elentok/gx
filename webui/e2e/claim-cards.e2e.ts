import { expect, nav, test } from "./fixture"

test.describe("241. Claim cards", () => {
  test("one card per wrong claim, the not verified claim in the list, and the accept is sent", async ({
    page,
    start,
  }) => {
    await start("claim-cards", { autoAdvanceDelay: "1h" })
    await page.evaluate(() => (location.hash = "#/d/demo:claim-epic"))

    const questions = page.getByRole("group", nav("Questions"))
    await expect(questions.getByText("Q14 - Accept the fix for C2?")).toBeVisible()
    await expect(questions.getByRole("button", { name: /^Question \d/ })).toHaveCount(1)
    for (const line of [
      "Claim: The server counts the unchecked claim boxes.",
      "Proof it had: server/epics",
      "The checker found: The server counts only the review findings.",
      "Applied fix: The spec now says the skill's detection reads the claim boxes.",
    ]) {
      await expect(questions.getByText(line)).toBeVisible()
    }

    // The not verified claim is information in the round's message, above the cards.
    const view = page.getByRole("group", nav("View"))
    await view.getByRole("button", nav("Chat")).click()
    await expect(page.getByText("Not verified (information, no answer needed)")).toBeVisible()
    await expect(
      page.getByText("C3: A restarted server keeps an open round. Proof: demo:claim-epic/01"),
    ).toBeVisible()

    await view.getByRole("button", { name: /^Questions/ }).click()
    await questions.getByRole("button", { name: "Yes", exact: true }).click()
    await page.getByRole("button", nav("Send answers")).click()
    // The agent got the answer: the chat shows it as the person's message.
    await expect(page.getByText("Q14 - Accept the fix for C2?: Yes").first()).toBeVisible()
  })
})
