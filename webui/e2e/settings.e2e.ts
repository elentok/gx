import { chromium, type Browser, type Page } from "@playwright/test"
import { epicsButton, expect, menuButton, nav, renderedText, test, type Fixture } from "./fixture"

/** The ids `gx server web-logins` prints, one per line, the id first. */
const loginIds = async (fixture: Fixture) =>
  (await fixture.cli("server", "web-logins"))
    .split("\n")
    .filter(Boolean)
    .map((line) => line.split(/\s+/)[0])

/** Account is a collapsed sidebar category: expand it before clicking its entries. */
async function openAccountCategory(page: Page) {
  const category = page.getByRole("button", { name: /^Account/ })
  if ((await category.getAttribute("aria-expanded")) !== "true") await category.click()
  await expect(category).toHaveAttribute("aria-expanded", "true")
}

const loginRows = (page: Page) => page.locator('a[href^="#/settings/logins/"]')

async function openWebLogins(page: Page) {
  await menuButton(page).click()
  await page.getByRole("menuitem", nav("More settings...")).click()
  await expect(page).toHaveURL(/#\/settings\/s\//)
  await openAccountCategory(page)
  await page.getByRole("link", { name: /^Web logins/ }).click()
  await expect(page.getByRole("heading", { name: "Web logins" })).toBeVisible()
}

/** Opens the login page in a fresh browser context and submits the password and the next code. */
async function signInElsewhere(browser: Browser, url: string, password: string, code: string) {
  const context = await browser.newContext({ ignoreHTTPSErrors: true })
  const other = await context.newPage()
  await other.goto(url)
  await other.getByLabel("Password").fill(password)
  await other.getByLabel(/Code from your authenticator app/).fill(code)
  await other.getByRole("button", { name: "Sign in" }).click()
  return other
}

const signedInPage = (other: Page) =>
  expect(other.getByRole("heading", { name: "Sign in" })).toHaveCount(0)

/** The Setup code a CLI reset prints. */
const printedSetupCode = (out: string) => {
  const code = out.match(/setup code: (\S+)/)?.[1]
  if (!code) throw new Error(`the CLI printed no setup code:\n${out}`)
  return code
}

// 105 (Settings and web logins) moved to SettingsPage.test.tsx. 108, 109 and 112 moved to
// server/webauth/web_account_test.go and web_totp_test.go.

// Only here: signing out another device reaches that device's open page with no reload.
// Then this device signs out, and a CLI revoke signs out a third browser (old flows 107 and 111).
// Last, the CLI `server web-reset --yes` moves an open signed-in page to the setup flow with no reload
// (old flow 110).
test("106. Sign out another device (+107, +110, +111)", async ({ page, start }) => {
  const fixture = await start("web-logins")
  const before = await loginIds(fixture)
  expect(before).toHaveLength(4)

  const browser = await chromium.launch()
  const second = await browser.newContext({ ignoreHTTPSErrors: true })
  try {
    const other = await second.newPage()
    await other.goto(page.url())
    await other.evaluate(() => ((window as unknown as Record<string, unknown>).__second = true))
    await other.getByLabel("Password").fill(fixture.password)
    await other.getByLabel(/Code from your authenticator app/).fill(await fixture.nextTotpCode())
    await other.getByRole("button", { name: "Sign in" }).click()
    await expect(other.getByRole("heading", { name: "Sign in" })).toHaveCount(0)

    const [id] = (await loginIds(fixture)).filter((i) => !before.includes(i))
    expect(id, "the second browser has a web login").toBeTruthy()

    await openWebLogins(page)
    await expect(loginRows(page)).toHaveCount(5)
    await expect(
      page.locator(`a[href$="/${id}"]`),
      "a UI sign-in is named from the user agent",
    ).toContainText(/Chrome on (Mac|Linux|Windows)/)
    await page.locator(`a[href$="/${id}"]`).click()
    await page.getByRole("button", { name: "Sign out this device" }).click()
    await page.getByRole("button", { name: "Sign out", exact: true }).click()

    await expect(other.getByRole("heading", { name: "Sign in" })).toBeVisible()
    expect(
      await other.evaluate(() => (window as unknown as Record<string, unknown>).__second),
      "the second page was not reloaded",
    ).toBe(true)
    expect(await loginIds(fixture)).not.toContain(id)

    // Sign out of this device (old flow 107).
    await menuButton(page).click()
    await page.getByRole("menuitem", nav("More settings...")).click()
    await openAccountCategory(page)
    await page.getByRole("button", { name: "Sign out of this device" }).click()
    await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible()
    expect(await loginIds(fixture)).toHaveLength(3)

    // CLI revoke (old flow 111): sign in again in a third browser and revoke that login from the CLI.
    const third = await signInElsewhere(
      browser,
      page.url(),
      fixture.password,
      await fixture.nextTotpCode(),
    )
    await signedInPage(third)
    const [thirdId] = (await loginIds(fixture)).filter((i) => !before.includes(i))
    expect(thirdId, "the third sign-in has a web login").toBeTruthy()

    await fixture.cli("server", "web-revoke", thirdId)
    await expect(third.getByRole("heading", { name: "Sign in" })).toBeVisible()
    expect(await loginIds(fixture)).not.toContain(thirdId)
  } finally {
    await browser.close()
  }

  // Web reset (old flow 110): it needs a signed-in open page, so this device signs in again.
  await page.getByLabel("Password").fill(fixture.password)
  await page.getByLabel(/Code from your authenticator app/).fill(await fixture.nextTotpCode())
  await page.getByRole("button", { name: "Sign in" }).click()
  await signedInPage(page)

  const code = printedSetupCode(await fixture.cli("server", "web-reset", "--yes"))
  await expect(page.getByText("step 1 of 3")).toBeVisible()

  const password = "a fresh passphrase 123"
  await page.getByLabel("Setup code").fill(code)
  await page.getByRole("button", { name: "Continue" }).click()
  await page.locator('[data-mock-part="password"] input').fill(password)
  await page.locator('[data-mock-part="password-again"] input').fill(password)
  await page.getByRole("button", { name: "Continue" }).click()
  fixture.setTotpSecret(await renderedText(page.locator('[data-mock-part="totp-key"] code')))
  await page.getByLabel("Enter the code it shows").fill(await fixture.nextTotpCode())
  await page.getByRole("button", { name: "Finish setup" }).click()
  await expect(
    epicsButton(page)
      .or(page.getByRole("heading", { name: "Epics" }))
      .first(),
  ).toBeVisible()
})
