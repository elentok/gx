import type { Page } from "@playwright/test"
import { epicsButton, expect, renderedText, test, type Fixture } from "./fixture"

const GOOD_PASSWORD = "correct horse battery staple"

/** The Setup code `gx server status` prints while setup is pending. */
async function setupCode(fixture: Fixture): Promise<string> {
  const match = (await fixture.cli("server", "status")).match(/setup code: (\S+)/)
  if (!match) throw new Error("gx server status shows no pending setup code")
  return match[1]
}

const stepText = (page: Page, text: string) => page.getByText(text, { exact: false })
const signedIn = (page: Page) =>
  expect(page.getByRole("heading", { name: "Epics" }).or(epicsButton(page)).first()).toBeVisible()

async function onEpicsWithNothingBehind(page: Page) {
  await expect(page).toHaveURL(/#\/epics$/)
  await expect(page.getByRole("button", { name: "Back", exact: true })).toBeDisabled()
  expect(await page.evaluate(() => navigation.canGoBack)).toBe(false)
}

/** The setup starts with no secret, so the fixture takes the key step 3 shows. */
async function adoptKey(page: Page, fixture: Fixture) {
  fixture.setTotpSecret(await renderedText(page.locator('[data-mock-part="totp-key"] code')))
}

async function passwords(page: Page, password: string, again = password) {
  // The first field's label also holds its hint, so the fields are found by part.
  await page.locator('[data-mock-part="password"] input').fill(password)
  await page.locator('[data-mock-part="password-again"] input').fill(again)
}

// 100 (setup from the QR link) is the code step here; 101 (TOTP off) moved to
// server/webauth/web_totp_test.go and web_account_test.go.
test("99. First-run setup (+100)", async ({ page, start }) => {
  const fixture = await start("web-setup")
  await expect(stepText(page, "step 1 of 3")).toBeVisible()

  await page.getByLabel("Setup code").fill("AAAA-AAAA")
  await page.getByRole("button", { name: "Continue" }).click()
  await expect(page.getByText("That code is wrong or expired.")).toBeVisible()

  // The code step is passed with the `gx server web-url` link (old flow 100). A hash-only
  // navigation on the open page would not re-read the code, so the link opens in a new page.
  const link = (await fixture.cli("server", "web-url"))
    .trim()
    .split(/\s+/)
    .find((w) => w.includes("#/setup"))
  expect(link, "gx server web-url prints the setup link").toBeTruthy()
  const opened = await page.context().newPage()
  await opened.goto(link!)
  await expect(opened.getByLabel("Setup code")).toHaveValue(await setupCode(fixture))
  expect(opened.url()).toMatch(/#\/setup$/)
  await opened.getByRole("button", { name: "Continue" }).click()
  await expect(stepText(opened, "step 2 of 3")).toBeVisible()
  await expect(opened.getByText("At least 6 characters.")).toBeVisible()

  await passwords(opened, "short")
  await opened.getByRole("button", { name: "Continue" }).click()
  await expect(opened.getByText("The password needs at least 6 characters.")).toBeVisible()
  await passwords(opened, GOOD_PASSWORD, `${GOOD_PASSWORD}x`)
  await opened.getByRole("button", { name: "Continue" }).click()
  await expect(opened.getByText("The two passwords don't match.")).toBeVisible()
  await passwords(opened, GOOD_PASSWORD)
  await opened.getByRole("button", { name: "Continue" }).click()

  await expect(stepText(opened, "step 3 of 3")).toBeVisible()
  await expect(opened.getByRole("link", { name: "Add to authenticator app" })).toHaveAttribute(
    "href",
    /^otpauth:\/\/totp\//,
  )
  await expect(opened.getByText("Can't scan? Enter this key:")).toBeVisible()
  await adoptKey(opened, fixture)

  await opened.getByLabel("Enter the code it shows").fill("000000")
  await opened.getByRole("button", { name: "Finish setup" }).click()
  await expect(opened.getByText("Check the clock on your phone")).toBeVisible()
  expect(await fixture.cli("server", "status")).toContain("setup code:")

  await opened.getByLabel("Enter the code it shows").fill(await fixture.nextTotpCode())
  await opened.getByRole("button", { name: "Finish setup" }).click()
  await signedIn(opened)
  // `#/` redirects to the Epics page, so the URL no longer holds `#/setup`.
  await onEpicsWithNothingBehind(opened)
})
