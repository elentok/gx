import { expect } from "./fixture"
import type { Fixture } from "./fixture"
import type { Page } from "@playwright/test"

// What the judge flows share. The Problem's first line is the title, and the directive line makes
// the fake judge pick the result.
const body = (tag: string, directive: string) =>
  `---\ncategory: bug\n---\n\n## Source\n\nthe fixture\n\n## Problem\n\n${tag} export misbehaves.\n\njudge: ${directive}\n\n## Suggested fix\n\nGuard it.\n\n## Evidence\n\nSeen in the fixture.\n`

/** Files a follow-up and returns its address. */
export const file = async (fixture: Fixture, project: string, tag: string, directive: string) =>
  (
    await fixture.cliInput(
      body(tag, directive),
      "tickets",
      "follow-up",
      "add",
      `${project}:follow-ups`,
      "--body",
      "-",
    )
  ).trim()

/** Files a follow-up in `demo` as an agent of the `source` shape: its session id and working directory. */
export const fileAs = async (
  fixture: Fixture,
  filer: { session: string; cwd: string },
  tag: string,
  directive: string,
) =>
  (
    await fixture.cliInputIn(
      filer.cwd,
      { GX_AGENT_SESSION: filer.session },
      body(tag, directive),
      "tickets",
      "follow-up",
      "add",
      "demo:follow-ups",
      "--body",
      "-",
    )
  ).trim()

/** The titles of the judge One-offs, newest first. */
export const judges = async (fixture: Fixture) =>
  (
    JSON.parse(await fixture.cli("server", "one-offs", "--type", "judge", "--json")) as {
      one_offs: Array<{ title: string }>
    }
  ).one_offs.map((o) => o.title)

export const openFollowUps = async (page: Page) => {
  // The first click can land while the page still loads, so the click and the heading retry together.
  await expect(async () => {
    await page.getByRole("button", { name: "Follow-ups", exact: true }).click({ timeout: 2_000 })
    await expect(page.getByRole("heading", { name: "Follow-ups", level: 1 })).toBeVisible({
      timeout: 2_000,
    })
  }).toPass({ timeout: 15_000 })
}

export const results = (page: Page) => page.getByRole("region", { name: "Results" })
export const detail = (page: Page) => page.locator('[data-mock-part="detail"]')
