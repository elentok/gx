import { sidebar } from "./agentsKit"
import { epicsButton, expect, landed, nav, test } from "./fixture"

const TITLE = "Fix the login redirect loop"

test("282. Restore a removed chat", async ({ page, start }) => {
  await start("closed-chats")

  const openClosedChats = async () => {
    await epicsButton(page).click()
    await page.getByRole("menuitem", nav("Closed chats")).click()
    await landed(page, /#\/closed-chats$/, "Closed chats")
  }
  const list = page.locator('[data-mock-part="list"]')
  const closedRow = list.getByRole("button", { name: new RegExp(`^${TITLE}`) })

  await openClosedChats()
  await page.getByRole("searchbox", nav("Search closed chats")).fill("cookie")
  // The search is done once a chat without the word has left the list.
  await expect(list).not.toContainText("Plan the newsletter archive page")
  await closedRow.click()
  await landed(page, /#\/closed-chats\/[^?]+\?q=cookie$/, TITLE)

  await page.getByRole("button", nav("Restore")).click()
  const dialog = page.getByRole("dialog", nav(`Restore ${TITLE}`))
  await expect(dialog).toContainText("is gone")
  await dialog.getByRole("combobox").fill("login-again")
  await dialog.getByRole("option", { name: /Create worktree “login-again”/ }).click()
  await dialog.getByRole("button", nav("Restore")).click()

  await expect(page).toHaveURL(/#\/agents\/[^/?]+$/)
  const id = page.url().split("/agents/")[1] as string
  // The new folder, and the messages of the conversation the chat was on.
  await expect(page.getByRole("main")).toContainText(".worktrees/login-again")
  await expect(page.getByText("Also write the changelog line.")).toBeVisible()
  await expect(page.getByText("Sign-in no longer loops when the cookie is new")).toBeVisible()
  await expect(sidebar(page).locator(`a[href$="/agents/${id}"]`)).toContainText(TITLE)

  await openClosedChats()
  await expect(list).toContainText("Plan the newsletter archive page")
  await expect(closedRow).toHaveCount(0)
})
