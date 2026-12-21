import { execFileSync } from "node:child_process"
import { createHash } from "node:crypto"
import { existsSync, readFileSync, statSync, writeFileSync } from "node:fs"
import { join, resolve } from "node:path"
import type { Page } from "@playwright/test"
import { dismissToasts, expect, test } from "./fixture"

// The names are the constants of testutil/gxfixture/spec/epicdiff.go, documented in CATALOG.md.
const EPIC = "demo:widgets-impl"
const ARCHIVED = "demo:widgets-old-impl"
const LONG_FILE = "src/long/long.go"
const BIG_FILE = "src/gen/big.go"

const go = (page: Page, hash: string) => page.evaluate((h) => (location.hash = h), hash)
const baseRef = (page: Page) => page.getByRole("textbox", { name: "Base ref" })
const tipRef = (page: Page) => page.getByRole("textbox", { name: "Tip ref" })
const treeFiles = (page: Page) => page.getByTestId("tree-file")

/** Opens the epic page at `address` and follows its View diff link. */
async function openDiff(page: Page, hash: string) {
  await go(page, hash)
  await page.getByRole("link", { name: "View diff" }).click()
  await expect(page.getByTestId("diff-header")).toBeVisible()
}

/** Opens the ref inputs through the edit link unless they are already open. */
async function editRefs(page: Page) {
  if (!(await baseRef(page).isVisible()))
    await page.getByRole("button", { name: "Edit refs" }).click()
  await expect(baseRef(page)).toBeVisible()
}

const chipOf = (page: Page) => page.getByTestId("range-chip")

test("Diff page", async ({ page, start }) => {
  // start() resets the allowed reload count on every call, so each start declares the one reload.
  const opts = { reloads: 1 }
  await page.setViewportSize({ width: 1200, height: 900 })

  const fixture = await start("epic-diff", { ...opts, shape: "merged" })

  // A forced failed first load shows Try again inside its notice, and the button loads the page data.
  let failing = true
  await page.route("**/v1/diff/files*", (route) =>
    failing ? route.fulfill({ status: 500, body: "boom" }) : route.continue(),
  )
  await go(page, `#/e/${EPIC}`)
  await page.getByRole("link", { name: "View diff" }).click()
  const failedNotice = page.getByTestId("notice")
  await expect(failedNotice).toHaveAttribute("data-kind", "failed")
  await expect(treeFiles(page)).toHaveCount(0)
  failing = false
  await failedNotice.getByRole("button", { name: "Try again" }).click()
  await expect(treeFiles(page).first()).toBeVisible()
  await expect(failedNotice).toHaveCount(0)
  await page.unroute("**/v1/diff/files*")

  await go(page, `#/e/${EPIC}`)
  await page.getByRole("link", { name: "View diff" }).click()
  await expect(chipOf(page)).toHaveText(/^[0-9a-f]{40}→[0-9a-f]{40}$/)
  await expect(treeFiles(page).first()).toBeVisible()
  await editRefs(page)
  const base = await baseRef(page).inputValue()
  const tip = await tipRef(page).inputValue()
  expect(base).toMatch(/^[0-9a-f]{40}$/)
  expect(tip).toMatch(/^[0-9a-f]{40}$/)
  const allFiles = await treeFiles(page).count()

  // Entry 1: a different base ref and Enter; the tree and the URL follow and the inputs close.
  await baseRef(page).fill(`${tip}~5`)
  await baseRef(page).press("Enter")
  await expect(page).toHaveURL(new RegExp(`${tip}~5`.replace("~", "(?:~|%7E)")))
  await expect(baseRef(page)).toHaveCount(0)
  await expect(treeFiles(page)).not.toHaveCount(allFiles)
  await editRefs(page)
  await baseRef(page).fill(base)
  await baseRef(page).press("Enter")
  await expect(treeFiles(page)).toHaveCount(allFiles)

  // Edit keys: Enter in the tip input applies and closes, Esc and a second click on the edit link
  // close with the chip and URL unchanged, and an unknown ref marks its input invalid.
  const chipText = (await chipOf(page).textContent())!
  const urlBefore = page.url()
  await editRefs(page)
  await tipRef(page).fill(`${tip}~1`)
  await tipRef(page).press("Enter")
  await expect(page).toHaveURL(new RegExp(`${tip}~1`.replace("~", "(?:~|%7E)")))
  await expect(tipRef(page)).toHaveCount(0)
  await editRefs(page)
  await tipRef(page).fill(tip)
  await tipRef(page).press("Enter")
  await expect(tipRef(page)).toHaveCount(0)
  await expect(page).toHaveURL(urlBefore)
  await editRefs(page)
  await baseRef(page).fill("changed-but-escaped")
  await baseRef(page).press("Escape")
  await expect(baseRef(page)).toHaveCount(0)
  await expect(chipOf(page)).toHaveText(chipText)
  await expect(page).toHaveURL(urlBefore)
  await editRefs(page)
  await tipRef(page).fill("changed-but-cancelled")
  await page.getByRole("button", { name: "Edit refs" }).click()
  await expect(tipRef(page)).toHaveCount(0)
  await expect(chipOf(page)).toHaveText(chipText)
  await expect(page).toHaveURL(urlBefore)
  await editRefs(page)
  await baseRef(page).fill("no-such-ref")
  await baseRef(page).press("Enter")
  await expect(page.getByTestId("notice")).toContainText('Unknown ref "no-such-ref"')
  await expect(baseRef(page)).toHaveAttribute("aria-invalid", "true")
  await expect(tipRef(page)).not.toHaveAttribute("aria-invalid", "true")
  await baseRef(page).fill(base)
  await baseRef(page).press("Enter")
  await expect(treeFiles(page)).toHaveCount(allFiles)
  await expect(page.getByTestId("notice")).toHaveCount(0)

  // Entry 12: the commit list is collapsed at load; a ticket narrows the tree and the highlighted row is the only sign, and All commits clears it.
  const disclosure = page.getByTestId("commits-disclosure")
  const toggle = disclosure.getByRole("button", { name: /^\d+ commits?$/ })
  await expect(toggle).toHaveAttribute("aria-expanded", "false")
  await toggle.click()
  await expect(disclosure.getByRole("button", { name: /^All commits/ })).toBeVisible()
  await expect(disclosure.getByRole("button", { name: /^Design/ })).toBeVisible()
  await disclosure.getByRole("button", { name: /^every-commit-stamped/ }).click()
  await expect(disclosure.getByRole("button", { name: /^every-commit-stamped/ })).toHaveAttribute(
    "aria-current",
    "true",
  )
  // Ticket 01's commits touch the logo, the big file, the list, app.tsx and state.ts.
  const narrowed = 5
  await expect(treeFiles(page)).toHaveCount(narrowed)
  await disclosure.getByRole("button", { name: /^All commits/ }).click()
  await expect(treeFiles(page)).toHaveCount(allFiles)
  await expect(page).not.toHaveURL(/commits=/)
  await disclosure.getByRole("button", { name: /^every-commit-stamped/ }).click()
  await expect(treeFiles(page)).toHaveCount(narrowed)

  // Entry 15: no filter at load (the range lists 15 files or fewer); `/` shows it focused with no
  // slash typed, and the filter rebuilds the tree.
  const filter = page.getByTestId("file-filter")
  await expect(filter).toHaveCount(0)
  await page.keyboard.press("/")
  await expect(filter).toBeFocused()
  await expect(filter).toHaveValue("")
  await filter.fill("state")
  await expect(treeFiles(page)).toHaveCount(1)
  await filter.fill("")
  await expect(treeFiles(page)).toHaveCount(narrowed)

  // Entry 16: p and n move and wrap, the counter follows, and a focused filter ignores the keys.
  const area = page.getByTestId("diff-area")
  const first = (await area.getAttribute("data-file"))!
  expect(first).toBeTruthy()
  await filter.focus()
  await page.keyboard.press("n")
  await expect(filter).toHaveValue("n")
  // Stepping would write the file into the URL.
  await expect(page).not.toHaveURL(/file=/)
  await filter.fill("")
  await expect(treeFiles(page)).toHaveCount(narrowed)
  await filter.blur()
  await page.keyboard.press("n")
  await expect(area).not.toHaveAttribute("data-file", first)
  await page.keyboard.press("p")
  await expect(area).toHaveAttribute("data-file", first)
  await page.keyboard.press("p")
  await expect(area).not.toHaveAttribute("data-file", first)
  await page.keyboard.press("n")
  await expect(area).toHaveAttribute("data-file", first)

  // Entry 16: the URL holds the file and the narrowing; the one declared reload shows the same file.
  await page.keyboard.press("n")
  await expect(area).not.toHaveAttribute("data-file", first)
  await expect(page).toHaveURL(/file=/)
  await expect(page).toHaveURL(/commits=/)
  const file = await area.getAttribute("data-file")
  expect(file).toBeTruthy()
  await expect(area).toHaveAttribute("data-view", "unified")
  await page.getByTestId("view-toggle").getByRole("button", { name: "Split" }).click()
  await expect(area).toHaveAttribute("data-view", "split")
  await page.reload()
  await expect(area).toHaveAttribute("data-file", file!)
  await expect(area).toHaveAttribute("data-view", "split")
  await expect(treeFiles(page)).toHaveCount(narrowed)
  await toggle.click()
  await expect(disclosure.getByRole("button", { name: /^every-commit-stamped/ })).toHaveAttribute(
    "aria-current",
    "true",
  )
  await disclosure.getByRole("button", { name: /^All commits/ }).click()
  await expect(treeFiles(page)).toHaveCount(allFiles)

  // Entry 18: unified by default at 1200px and a picked Split survives the reload (checked above), the switch changes it, the diff matches the app surface, 12.5px/19px code in the mono font, accents in the done and deadlocked tones.
  await expect(area).toHaveAttribute("data-view", "split")
  const split = page.getByTestId("view-toggle")
  await split.getByRole("button", { name: "Unified" }).click()
  await expect(area).toHaveAttribute("data-view", "unified")
  await split.getByRole("button", { name: "Split" }).click()
  await expect(area).toHaveAttribute("data-view", "split")
  await treeFiles(page).filter({ hasText: "app.tsx" }).click()
  await expect(area).toHaveAttribute("data-file", "src/web/app.tsx")
  const host = area.locator("pre").first()
  await expect(host).toBeVisible()
  const surface = await page.evaluate(() => {
    const probe = document.createElement("div")
    probe.style.backgroundColor = "var(--chakra-colors-surface)"
    document.body.append(probe)
    const color = getComputedStyle(probe).backgroundColor
    probe.remove()
    return color
  })
  await expect(host).toHaveCSS("background-color", surface)
  const code = area.locator("code").first()
  await expect(code).toHaveCSS("font-size", "12.5px")
  await expect(code).toHaveCSS("line-height", "19px")
  // Tokens read through a probe element, so the comparison uses the browser's resolved values.
  const tokens = await page.evaluate(() => {
    const probe = document.createElement("div")
    probe.style.fontFamily = "var(--chakra-fonts-mono)"
    probe.style.color = "var(--chakra-colors-tone-done-fg)"
    probe.style.borderColor = "var(--chakra-colors-tone-deadlocked-fg)"
    document.body.append(probe)
    const s = getComputedStyle(probe)
    const out = { mono: s.fontFamily, done: s.color, deadlocked: s.borderTopColor }
    probe.remove()
    return out
  })
  await expect(code).toHaveCSS("font-family", tokens.mono)
  // The accents reach the rendered diff: the host resolves them to the done and deadlocked tones.
  const accents = await area
    .locator("diffs-container")
    .first()
    .evaluate((el) => {
      const probe = document.createElement("div")
      el.shadowRoot!.append(probe)
      const read = (name: string) => {
        probe.style.color = `var(${name})`
        return getComputedStyle(probe).color
      }
      const out = {
        add: read("--diffs-addition-color-override"),
        del: read("--diffs-deletion-color-override"),
      }
      probe.remove()
      return out
    })
  expect(accents).toEqual({ add: tokens.done, del: tokens.deadlocked })

  // Entry 21: expand context works un-narrowed (a real blob round trip). The reload hid the filter again.
  await expect(filter).toHaveCount(0)
  await page.keyboard.press("/")
  await expect(filter).toBeFocused()
  await page.getByTestId("file-filter").fill("long")
  await treeFiles(page).filter({ hasText: "long.go" }).click()
  await expect(area).toHaveAttribute("data-file", LONG_FILE)
  await expect(area.getByText("// long 100 changed").first()).toBeVisible()
  await expect(area.getByText("// long 50", { exact: true })).toHaveCount(0)
  await area.locator("[data-expand-button]").first().click()
  await expect(area.getByText("// long 9", { exact: true }).first()).toBeVisible()
  await page.getByTestId("file-filter").fill("")

  // Entry 20: the 5000-line file loads on request in a 70vh box, and scrolling the box reaches the middle.
  await page.getByTestId("file-filter").fill("big")
  await treeFiles(page).filter({ hasText: "big.go" }).click()
  await expect(area).toHaveAttribute("data-file", BIG_FILE)
  await area.getByRole("button", { name: "Load diff" }).click()
  const box = area.locator('[style*="70vh"]')
  await expect(box).toBeVisible()
  const viewport = page.viewportSize()!
  await expect(async () => {
    const h = (await box.boundingBox())!.height
    expect(Math.abs(h - viewport.height * 0.7)).toBeLessThan(2)
  }).toPass()
  await box.evaluate((el) => (el.scrollTop = el.scrollHeight / 2))
  await expect(area.getByText("// generated 25", { exact: false }).first()).toBeVisible()
  await page.getByTestId("file-filter").fill("")

  // Independent scroll: at a short desktop window the page does not scroll, the diff pane does, the tree column stays put, the path line sticks to the pane's top and a file picked low in the tree starts at the top. Whether the loaded big file overflows the pane is read in the run, so all boxes come from one poll.
  await page.setViewportSize({ width: 1200, height: 320 })
  const pane = page.getByTestId("diff-pane")
  const left = page.getByTestId("diff-left")
  const pathLine = page.getByTestId("file-path")
  await expect(pathLine).toHaveText(BIG_FILE)
  await expect(pane).toBeVisible()
  await expect(left).toBeVisible()
  const read = async () => {
    // The earlier click may have scrolled the tree to its row; only the pane's own scroll is under test.
    await left.evaluate((el) => (el.scrollTop = 0))
    await pane.evaluate((el) => (el.scrollTop = 10))
    return page.evaluate(() => {
      const box = (id: string) => document.querySelector(`[data-testid="${id}"]`)!
      const pane = box("diff-pane")
      return {
        docOverflow: document.documentElement.scrollHeight - document.documentElement.clientHeight,
        paneScroll: pane.scrollTop,
        leftScroll: box("diff-left").scrollTop,
        lineTop: box("file-path").getBoundingClientRect().top - pane.getBoundingClientRect().top,
      }
    })
  }
  await expect
    .poll(read)
    .toEqual({ docOverflow: expect.any(Number), paneScroll: 10, leftScroll: 0, lineTop: 0 })
  expect((await read()).docOverflow).toBeLessThanOrEqual(0)
  await treeFiles(page).last().click()
  await expect(area).not.toHaveAttribute("data-file", BIG_FILE)
  await expect(pathLine).toHaveText((await area.getAttribute("data-file"))!)
  await expect.poll(() => pane.evaluate((el) => el.scrollTop)).toBe(0)
  await expect(left).toBeVisible()
  await page.setViewportSize({ width: 1200, height: 900 })

  // Entry 5: a done ticket's page opens the epic's Diff page narrowed to it; the commitless one has no link.
  await go(page, `#/t/${EPIC}/01`)
  await page.getByRole("link", { name: "View diff" }).click()
  await page
    .getByTestId("commits-disclosure")
    .getByRole("button", { name: /^\d+ commits?$/ })
    .click()
  await expect(
    page.getByTestId("commits-disclosure").getByRole("button", { name: /^every-commit-stamped/ }),
  ).toHaveAttribute("aria-current", "true")
  await expect(treeFiles(page)).toHaveCount(narrowed)
  await go(page, `#/t/${EPIC}/04`)
  await expect(page.getByRole("link", { name: /^Epic: / })).toBeVisible()
  await expect(page.getByRole("link", { name: "View diff" })).toHaveCount(0)

  // Entry 4: the archived epic's link opens its stamped range.
  await go(page, `#/archive/${ARCHIVED}`)
  await page.getByRole("link", { name: "View diff" }).click()
  await expect(chipOf(page)).toHaveText(/^[0-9a-f]{40}→[0-9a-f]{40}$/)
  await expect(page.locator('[data-testid="tree-file"][data-path="docs/old.md"]')).toBeVisible()

  // The choice is stored in the browser, so put it back to Unified before the phone step.
  await page.getByTestId("view-toggle").getByRole("button", { name: "Unified" }).click()
  await expect(area).toHaveAttribute("data-view", "unified")

  // Entries 18 and 19: at 390px the page is unified by default, has Files and Diff tabs and no sideways scroll.
  await page.setViewportSize({ width: 390, height: 844 })
  await go(page, `#/e/${EPIC}`)
  await page.getByRole("link", { name: "View diff" }).click()
  await expect(page.getByRole("tab", { name: "Files" })).toHaveAttribute("aria-selected", "true")
  await expect(page.getByRole("tab", { name: "Diff" })).toBeVisible()
  await expect(treeFiles(page).first()).toBeVisible()
  await treeFiles(page).first().click()
  await expect(page.getByRole("tab", { name: "Diff" })).toHaveAttribute("aria-selected", "true")
  await expect(page.getByTestId("diff-area")).toHaveAttribute("data-view", "unified")
  await expect(page.getByTestId("file-card")).toBeVisible()
  const widths = await page.evaluate(() => ({
    scroll: document.documentElement.scrollWidth,
    client: document.documentElement.clientWidth,
  }))
  expect(widths.scroll).toBeLessThanOrEqual(widths.client)
  // The range chip sits on its own row, left-aligned with the title, not centred. In the shell the
  // mascot toggle leads PageHeader's row, so the title column (and the chip) starts after it, not
  // at the header's own left edge.
  const titleBox = await page
    .getByTestId("diff-header")
    .getByRole("heading", { name: "Diff" })
    .boundingBox()
  const chipBox = await chipOf(page).boundingBox()
  expect(Math.abs(chipBox!.x - titleBox!.x)).toBeLessThanOrEqual(1)

  // At a short phone window each tab scrolls on its own and the document never does.
  await page.setViewportSize({ width: 390, height: 300 })
  const scrolls = (id: string) =>
    page.evaluate((testId) => {
      const el = document.querySelector(`[data-testid="${testId}"]`)!
      el.scrollTop = 30
      return {
        own: el.scrollTop,
        doc: document.documentElement.scrollHeight - document.documentElement.clientHeight,
      }
    }, id)
  await page.getByRole("tab", { name: /^Files/ }).click()
  await expect.poll(() => scrolls("diff-left")).toEqual({ own: 30, doc: expect.any(Number) })
  expect((await scrolls("diff-left")).doc).toBeLessThanOrEqual(0)
  await treeFiles(page).filter({ hasText: "long.go" }).click()
  await expect.poll(() => scrolls("diff-pane")).toEqual({ own: 30, doc: expect.any(Number) })
  expect((await scrolls("diff-pane")).doc).toBeLessThanOrEqual(0)
  await page.setViewportSize({ width: 1200, height: 900 })

  // Focus refetch: the repo moves while the page is open and a window focus event updates the tree
  // with no reload. The tip is `main`, so commits on main move the range.
  const projects: { name: string; repo: string }[] = JSON.parse(
    await fixture.cli("project", "list", "--json"),
  )
  const repo = projects.find((p) => p.name === "demo")!.repo
  const git = (...args: string[]) =>
    execFileSync("git", ["-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", ...args])
  const focus = () => page.evaluate(() => window.dispatchEvent(new Event("focus")))
  await openDiff(page, `#/e/${EPIC}`)
  await editRefs(page)
  await tipRef(page).fill("main")
  await tipRef(page).press("Enter")
  await expect(chipOf(page)).toContainText("main")
  await expect(treeFiles(page)).toHaveCount(allFiles)
  await treeFiles(page).filter({ hasText: "state.ts" }).click()
  await expect(area).toHaveAttribute("data-file", "src/web/state.ts")
  writeFileSync(join(repo, "added-on-focus.txt"), "one\n")
  git("add", "added-on-focus.txt")
  git("commit", "-m", "add a file while open")
  await focus()
  await expect(treeFiles(page)).toHaveCount(allFiles + 1)
  await expect(area).toHaveAttribute("data-file", "src/web/state.ts")
  git("checkout", base, "--", "src/web/state.ts")
  git("commit", "-m", "restore state.ts")
  await focus()
  await expect(page.locator('[data-testid="tree-file"][data-path="src/web/state.ts"]')).toHaveCount(
    0,
  )
  await expect(area).toHaveAttribute(
    "data-file",
    (await treeFiles(page).first().getAttribute("data-path"))!,
  )
  // With a ticket narrowing active a focus keeps the narrowed tree and the highlighted row.
  await disclosure.getByRole("button", { name: /^\d+ commits?$/ }).click()
  await disclosure.getByRole("button", { name: /^every-commit-stamped/ }).click()
  await expect(page).toHaveURL(/commits=/)
  // Ticket 01's commits still touch state.ts, so the narrowed tree keeps its five files.
  await expect(treeFiles(page)).toHaveCount(narrowed)
  writeFileSync(join(repo, "added-on-focus-2.txt"), "two\n")
  git("add", "added-on-focus-2.txt")
  git("commit", "-m", "add another file while narrowed")
  await focus()
  await expect(disclosure.getByRole("button", { name: /^every-commit-stamped/ })).toHaveAttribute(
    "aria-current",
    "true",
  )
  await expect(treeFiles(page)).toHaveCount(narrowed)
  await expect(page).toHaveURL(/commits=/)

  // A squashed epic: a done ticket's link shows every file of the epic, narrowed to nothing.
  await start("epic-diff", { ...opts, shape: "squashed" })
  await go(page, `#/t/${EPIC}/01`)
  await page.getByRole("link", { name: "View diff" }).click()
  await expect(treeFiles(page)).toHaveCount(2)
  for (const path of ["src/list.go", "src/store.go"]) {
    await expect(page.locator(`[data-testid="tree-file"][data-path="${path}"]`)).toBeVisible()
  }
  await expect(page.getByTestId("narrow-notice")).toHaveCount(0)

  // An epic stacked on a squashed epic: its link starts at its starting point.
  await start("epic-diff", { ...opts, shape: "stacked" })
  await openDiff(page, "#/e/demo:beta-impl")
  await expect(chipOf(page)).toHaveText(/^[0-9a-f]{40}→beta-impl$/)
  await expect(treeFiles(page)).toHaveCount(1)
  await expect(page.locator('[data-testid="tree-file"][data-path="src/beta.go"]')).toBeVisible()

  // Entry 3: each running epic's link opens its derived refs; the quiet epic has none.
  await start("epic-diff", { ...opts, shape: "running" })
  const refs: Array<[string, string, string]> = [
    ["alpha-impl", "main", "alpha-impl"],
    ["beta-impl", "alpha-impl", "beta-impl"],
    ["gamma-impl", "main", "gamma-impl"],
    ["custom-impl", "release", "custom-impl"],
  ]
  for (const [epic, first, second] of refs) {
    await openDiff(page, `#/e/demo:${epic}`)
    await expect(chipOf(page)).toHaveText(`${first}→${second}`)
  }
  await go(page, "#/e/demo:quiet-impl")
  await expect(page.getByRole("heading", { name: /quiet-impl/ }).first()).toBeVisible()
  await expect(page.getByRole("link", { name: "View diff" })).toHaveCount(0)

  // Entry 9: a merged epic with no stamped range opens the page with empty ref fields.
  await start("epic-diff", { ...opts, shape: "unstamped" })
  await openDiff(page, `#/e/${EPIC}`)
  await expect(baseRef(page)).toHaveValue("")
  await expect(tipRef(page)).toHaveValue("")

  // Entry 6: an empty range has no link.
  await start("epic-diff", { ...opts, shape: "empty" })
  await go(page, `#/e/${EPIC}`)
  await expect(page.getByRole("heading", { name: /widgets-impl/ }).first()).toBeVisible()
  await expect(page.getByRole("link", { name: "View diff" })).toHaveCount(0)

  // Entry 10: a tip SHA that was never committed opens the page with no diff and editable ref fields.
  await start("epic-diff", { ...opts, shape: "missing-sha" })
  await openDiff(page, `#/e/${EPIC}`)
  await expect(page.getByTestId("notice")).toBeVisible()
  await expect(treeFiles(page)).toHaveCount(0)
  await expect(page.getByTestId("notice")).not.toContainText("Reload")
  await editRefs(page)
  await expect(baseRef(page)).toBeEditable()
  await expect(tipRef(page)).toBeEditable()
})

// The names are the constants of testutil/gxfixture/spec/worktreediff.go, documented in CATALOG.md.
const WT_MODIFIED = "src/mod.txt"
const WT_RENAMED = "src/renamed.txt"
const WT_DELETED = "src/gone.txt"
const WT_NEW = "notes/new.txt"
const WT_IGNORED = "debug.log"
const WT_PNG = "shot.png"

const openWorktree = (page: Page, target: string) =>
  go(page, `#/diff?project=demo&worktree=${target}`)
const treeFile = (page: Page, path: string) =>
  page.locator(`[data-testid="tree-file"][data-path="${path}"]`)
const git = (dir: string, ...args: string[]) => execFileSync("git", ["-C", dir, ...args]).toString()
const hasNoSidewaysScroll = (page: Page) =>
  page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)

/** What a read of the worktree must leave alone: its status, its index file and the lock beside it. */
function worktreeState(dir: string) {
  const index = resolve(dir, git(dir, "rev-parse", "--git-path", "index").trim())
  return {
    status: git(dir, "status", "--porcelain"),
    mtime: statSync(index).mtimeMs,
    sha: createHash("sha256").update(readFileSync(index)).digest("hex"),
    locked: existsSync(`${index}.lock`),
  }
}

test("Worktree diff targets", async ({ page, start }) => {
  await page.setViewportSize({ width: 1200, height: 900 })
  const fixture = await start("worktree-diff", { reloads: 1 })
  const wt = fixture.worktreeDiff!
  const chip = chipOf(page)
  const disclosure = page.getByTestId("commits-disclosure")
  const uncommitted = disclosure.getByRole("button", { name: /Uncommitted changes/ })

  await test.step("a chat: the chip, the tree, story 42 and a read-only worktree", async () => {
    const before = worktreeState(wt.chat.path)
    await openWorktree(page, `chat:${wt.chat.id}`)
    await expect(chip).toHaveText(
      new RegExp(`^Worktree · (?!${wt.chat.id} )\\S.* since main@[0-9a-f]{7}$`),
    )
    await expect(baseRef(page)).toHaveCount(0)
    await expect(tipRef(page)).toHaveCount(0)
    await expect(page.getByRole("button", { name: "Edit refs" })).toHaveCount(0)
    for (const path of ["src/added.txt", WT_MODIFIED, WT_RENAMED, WT_DELETED, WT_NEW, WT_PNG])
      await expect(treeFile(page, path)).toBeVisible()
    await expect(treeFile(page, WT_IGNORED)).toHaveCount(0)
    await expect(treeFile(page, WT_NEW).getByTestId("file-dot")).toHaveAttribute(
      "data-tone",
      "done",
    )
    await expect(treeFile(page, WT_DELETED).getByTestId("file-dot")).toHaveAttribute(
      "data-tone",
      "waiting",
    )

    // Story 42: a renamed path line, a deleted row's dot (above) and an image body.
    await treeFile(page, WT_RENAMED).click()
    await expect(page.getByTestId("file-path")).toHaveText("src/old.txt → src/renamed.txt")
    await treeFile(page, WT_PNG).click()
    await expect(page.getByTestId("diff-area")).toHaveAttribute("data-file", WT_PNG)
    await expect(page.getByTestId("image-after")).toBeVisible()

    await disclosure.getByRole("button", { name: /^\d+ commits?$/ }).click()
    await expect(disclosure.getByRole("button").last()).toHaveText(/Uncommitted changes$/)
    await uncommitted.click()
    await expect(page).toHaveURL(/commits=uncommitted/)
    await expect(treeFiles(page)).toHaveCount(5)
    await expect(treeFile(page, "src/added.txt")).toHaveCount(0)

    await page.reload()
    await expect(chip).toHaveText(new RegExp(`^Worktree · (?!${wt.chat.id} )\\S.* since main@`))
    await expect(treeFiles(page)).toHaveCount(5)

    // Reading the worktree leaves its status and index alone.
    expect(worktreeState(wt.chat.path)).toEqual(before)
  })

  await test.step("a Design and a claimed ticket", async () => {
    await openWorktree(page, `design:${wt.design.address!.slice("demo:".length)}`)
    await expect(chip).toContainText("Worktree · wtd since main@")
    await expect(baseRef(page)).toHaveCount(0)
    await expect(treeFile(page, WT_MODIFIED)).toBeVisible()
    await expect(treeFile(page, "work/wtd.txt")).toBeVisible()

    await openWorktree(page, `ticket:${wt.ticket.address}`)
    await expect(chip).toHaveText(
      new RegExp(`^Worktree · ${wt.ticket.address} since wtd-claimed-impl@[0-9a-f]{7}$`),
    )
    await expect(baseRef(page)).toHaveCount(0)
    await expect(page.getByRole("button", { name: "Edit refs" })).toHaveCount(0)
    await expect(treeFile(page, "work/wtd-claimed-impl.txt")).toBeVisible()
    await expect(treeFile(page, WT_MODIFIED)).toBeVisible()
    await disclosure.getByRole("button", { name: /^\d+ commits?$/ }).click()
    await expect(disclosure.getByRole("button").last()).toHaveText(/Uncommitted changes$/)
    await uncommitted.click()
    await expect(treeFiles(page)).toHaveCount(1)
    await expect(treeFile(page, WT_MODIFIED)).toBeVisible()
  })

  await test.step("390 px: the claimed ticket fits", async () => {
    await page.setViewportSize({ width: 390, height: 844 })
    await openWorktree(page, `ticket:${wt.ticket.address}`)
    await expect(page.getByRole("tab", { name: "Files" })).toHaveAttribute("aria-selected", "true")
    await expect(page.getByRole("tab", { name: "Diff" })).toBeVisible()
    await expect(chip).toBeVisible()
    await expect(disclosure).toBeVisible()
    await expect(treeFiles(page).first()).toBeVisible()
    await expect.poll(() => hasNoSidewaysScroll(page)).toBe(true)
    const box = await chip.boundingBox()
    expect(box!.x + box!.width).toBeLessThanOrEqual(390)
  })

  await test.step("the Show diff action opens each agent's worktree", async () => {
    await page.setViewportSize({ width: 1200, height: 900 })
    const showDiff = async (id: string) => {
      await go(page, `#/agents/${id}`)
      const trigger = page
        .locator("header")
        .getByRole("button", { name: "More actions", exact: true })
      const menu = page.getByRole("menu", { name: "More actions" })
      // Toasts cover this menu. Closing one can close it, and a click on an open menu's trigger does too.
      await expect(async () => {
        await dismissToasts(page)
        if (!(await menu.isVisible())) await trigger.click({ timeout: 1_000 })
        await menu.getByRole("menuitem", { name: "Show diff" }).click({ timeout: 1_000 })
      }).toPass({ timeout: 20_000 })
      await expect(chip).toBeVisible()
    }

    await showDiff(wt.ticket.id!)
    await expect(chip).toHaveText(
      new RegExp(`^Worktree · ${wt.ticket.address} since wtd-claimed-impl@[0-9a-f]{7}$`),
    )
    await expect(treeFile(page, "work/wtd-claimed-impl.txt")).toBeVisible()

    await showDiff(wt.fix_agent.id!)
    await expect(chip).toHaveText(
      new RegExp(`^Worktree · (?!${wt.fix_agent.id} )\\S.* since main@[0-9a-f]{7}$`),
    )
    await expect(treeFile(page, WT_MODIFIED)).toBeVisible()
  })

  const area = page.getByTestId("diff-area")
  const hints = page.getByTestId("diff-hints")
  const box = page.getByTestId("comment-box")
  const field = box.locator("textarea")
  const cards = area.getByTestId("comment-card")
  const focus = () => page.evaluate(() => window.dispatchEvent(new Event("focus")))
  const chatComments = async () =>
    (
      JSON.parse(
        await fixture.cli(
          "server",
          "diff-comments",
          `chat:${wt.chat.id}`,
          "--project",
          "demo",
          "--json",
        ),
      ) as { targets: { key: string; comments: { text: string }[] }[] }
    ).targets

  await test.step("a chat worktree gets a Comment", async () => {
    await openWorktree(page, `chat:${wt.chat.id}`)
    await treeFile(page, WT_MODIFIED).click()
    await expect(area).toHaveAttribute("data-file", WT_MODIFIED)
    await expect.poll(() => cursorCell(page)).not.toBeNull()
    await page.keyboard.press("c")
    await expect(field).toBeFocused()
    await page.keyboard.type("Why was this edited?")
    await page.keyboard.press("Control+Enter")
    await expect(box).toHaveCount(0)
    await expect(cards.filter({ hasText: "Why was this edited?" })).toBeVisible()
  })

  await test.step("a focus refetch keeps the cursor, the range and an unsaved draft", async () => {
    await page.keyboard.press("j")
    await page.keyboard.press("v")
    await page.keyboard.press("j")
    await expect(hints).toContainText("end range")
    const cursorText = (await cursorCell(page))!
    await page.keyboard.press("c")
    await expect(field).toBeFocused()
    await page.keyboard.type("Unsaved over the refetch")
    await focus()
    await expect(field).toHaveValue("Unsaved over the refetch")
    await expect(area).toHaveAttribute("data-file", WT_MODIFIED)
    await cursorVisible(page, cursorText)
    await expect(cards.filter({ hasText: "Why was this edited?" })).toBeVisible()
    await page.keyboard.press("Escape")
    await expect(box).toHaveCount(0)
    await expect(hints).toContainText("end range")
  })

  await test.step("story 46: a new commit and a refetch keep the Comment under the same key", async () => {
    const before = await chatComments()
    const key = before.find((t) => t.comments.some((c) => c.text === "Why was this edited?"))!.key
    writeFileSync(join(wt.chat.path, "after-comment.txt"), "later\n")
    git(wt.chat.path, "add", "after-comment.txt")
    git(
      wt.chat.path,
      "-c",
      "user.name=t",
      "-c",
      "user.email=t@t",
      "commit",
      "-m",
      "commit after the Comment",
    )
    await focus()
    await expect(treeFile(page, "after-comment.txt")).toBeVisible()
    await expect(cards.filter({ hasText: "Why was this edited?" })).toBeVisible()
    const after = await chatComments()
    expect(after.find((t) => t.key === key)?.comments.map((c) => c.text)).toContain(
      "Why was this edited?",
    )
  })

  const items = page.getByTestId("comment-list-item")
  const ticketText = "Explain this commit's purpose."
  const readClipboard = () => page.evaluate(() => navigator.clipboard.readText())

  await test.step("a claimed ticket's page and its Queue agent chat list the ticket's own Comments", async () => {
    await openWorktree(page, `ticket:${wt.ticket.address}`)
    await expect(treeFiles(page).first()).toBeVisible()
    await page.keyboard.press("C")
    await expect(page.getByTestId("comment-list")).toBeFocused()
    await expect(items).toHaveCount(1)
    await expect(items).toContainText(ticketText)
    await expect(items).toContainText("New 1")

    // Story 33: the chat's diff is the same worktree, so it lists the same Comments, not the chat's own.
    await openWorktree(page, `chat:${wt.ticket_chat.id}`)
    await expect(treeFiles(page).first()).toBeVisible()
    await page.keyboard.press("C")
    await expect(items).toHaveCount(1)
    await expect(items).toContainText(ticketText)
    await expect(page.getByText("Say what was added.")).toHaveCount(0)
  })

  await test.step("a target with no worktree: the notice, a read-only list, y and Copy prompt", async () => {
    await page.context().grantPermissions(["clipboard-read", "clipboard-write"])
    await openWorktree(page, wt.gone)
    await expect(page.getByTestId("notice")).toBeVisible()
    const list = page.getByTestId("comment-list")
    await expect(items).toHaveCount(1)
    await expect(items).toContainText("New 1")
    await expect(items).toContainText("gone.md")
    await expect(items).toContainText("The worktree is gone; keep this note.")
    // Read-only: no quoted lines, no buttons, no links and no listbox roles.
    await expect(items).toHaveText("New 1gone.mdThe worktree is gone; keep this note.")
    await expect(list.getByRole("button")).toHaveCount(0)
    await expect(list.getByRole("link")).toHaveCount(0)
    await expect(list.getByRole("option")).toHaveCount(0)
    await expect(page.getByRole("list", { name: "Comments" })).toHaveCount(1)

    // Enter, [ and ] do nothing: the URL and the list stay as they are.
    const url = page.url()
    for (const key of ["Enter", "[", "]"]) await page.keyboard.press(key)
    await expect(page).toHaveURL(url)
    await expect(items).toHaveCount(1)
    await expect(page.getByTestId("notice")).toBeVisible()

    // Built from the Fix prompt rules in the spec: the Target line is the label saved with the target.
    const expected = [
      "Fix the review comments below. Each comment gives a file, a line range, the quoted lines and the Person's text. Change only what a comment asks for. When done, run the project's checks and list the comments you did not fix, with a reason.",
      "Target: wtd-gone",
      [
        "## 1. docs/gone.md, new side, lines 1-1",
        "```",
        "gone",
        "```",
        "The worktree is gone; keep this note.",
      ].join("\n"),
    ].join("\n\n")
    await page.evaluate(() => navigator.clipboard.writeText("nothing yet"))
    await page.keyboard.press("y")
    await expect.poll(readClipboard).toBe(expected)
    await page.evaluate(() => navigator.clipboard.writeText("nothing yet"))
    await page.getByTestId("copy-prompt").click()
    await expect.poll(readClipboard).toBe(expected)
  })

  await test.step("a Queue agent chat whose ticket is gone: the notice and no list", async () => {
    await openWorktree(page, `chat:${wt.gone_queue_chat.id}`)
    await expect(page.getByTestId("notice")).toBeVisible()
    await expect(page.getByTestId("comment-list")).toHaveCount(0)

    const url = page.url()
    for (const key of ["Enter", "[", "]"]) await page.keyboard.press(key)
    await expect(page).toHaveURL(url)
    await expect(page.getByTestId("comment-list")).toHaveCount(0)
    await expect(page.getByTestId("notice")).toBeVisible()
  })

  await test.step("390 px: Comments tab, Enter jumps, Esc stays, Copy prompt row, wrapped hints", async () => {
    await page.setViewportSize({ width: 390, height: 844 })
    await openWorktree(page, `ticket:${wt.ticket.address}`)
    const tabs = page.getByRole("tab")
    await expect(tabs).toHaveText([/^Files\b/, "Diff", "Comments 1"])
    await expect(treeFiles(page).first()).toBeVisible()

    // Copy prompt has a row of its own, under the title row.
    const row = page.getByTestId("copy-prompt-row")
    await expect(row.getByTestId("copy-prompt")).toBeVisible()
    const rowBox = (await row.boundingBox())!
    const toggleBox = (await page.getByRole("button", { name: "Wrap" }).first().boundingBox())!
    expect(rowBox.y).toBeGreaterThanOrEqual(toggleBox.y + toggleBox.height - 1)
    expect(rowBox.x + rowBox.width).toBeLessThanOrEqual(390)

    await page.keyboard.press("C")
    await expect(page.getByRole("tab", { name: "Comments" })).toHaveAttribute(
      "aria-selected",
      "true",
    )
    await expect(items).toContainText(ticketText)
    await expect(page.getByTestId("comment-list")).toBeFocused()
    // Enter does nothing until the Comment is matched to the diff.
    await expect(items).toHaveAttribute("data-match", "matched")
    await page.keyboard.press("Enter")
    await expect(page.getByRole("tab", { name: "Diff" })).toHaveAttribute("aria-selected", "true")
    await expect(area).toHaveAttribute("data-file", "work/wtd-claimed-impl.txt")
    await expect.poll(() => cursorCell(page)).not.toBeNull()
    const jumped = await cursorCell(page)

    // Esc leaves Comments with no jump: the cursor and file stay.
    await page.keyboard.press("C")
    await expect(page.getByRole("tab", { name: "Comments" })).toHaveAttribute(
      "aria-selected",
      "true",
    )
    await expect(page.getByTestId("comment-list")).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(page.getByRole("tab", { name: "Diff" })).toHaveAttribute("aria-selected", "true")
    await expect(area).toHaveAttribute("data-file", "work/wtd-claimed-impl.txt")
    await cursorIs(page, jumped!)

    // The hint bar wraps to two lines and nothing scrolls sideways.
    await expect(hints).toBeVisible()
    const hintBox = (await hints.boundingBox())!
    const lineHeight = await hints.evaluate((el) => parseFloat(getComputedStyle(el).lineHeight))
    expect(hintBox.height).toBeGreaterThan(lineHeight * 1.5)
    expect(hintBox.height).toBeLessThan(lineHeight * 2.5)
    await expect.poll(() => hasNoSidewaysScroll(page)).toBe(true)

    // The notice view is a plain column: no tabs and no hint bar.
    await openWorktree(page, wt.gone)
    await expect(page.getByTestId("notice")).toBeVisible()
    await expect(items).toHaveCount(1)
    await expect(page.getByRole("tab")).toHaveCount(0)
    await expect(hints).toHaveCount(0)
    await expect.poll(() => hasNoSidewaysScroll(page)).toBe(true)
  })

  await test.step("the stored Comments of the gone target are still listed by diff-comments", async () => {
    const out = JSON.parse(
      await fixture.cli("server", "diff-comments", wt.gone, "--project", "demo", "--json"),
    ) as { targets: { comments: { id: string; text: string }[] }[] }
    const stored = out.targets.flatMap((t) => t.comments)
    expect(stored.map((c) => c.id)).toEqual([wt.gone_comment])
    expect(stored[0].text).toBe("The worktree is gone; keep this note.")
  })
})

// Where the cursor shows: Pierre draws it in a shadow root, so it is found by its bar (an inset shadow).
// A saved Comment's gutter bar is a purple inset shadow, the cursor's a blue one: a cell is told apart by the colour.
const CURSOR_TOKEN = "tone-running-fg"
const COMMENT_TOKEN = "kind-design-fg"
const cellsBarred = (page: Page, token: string) =>
  page
    .getByTestId("diff-area")
    .locator("[data-line]")
    .evaluateAll((cells, name) => {
      const probe = document.createElement("i")
      probe.style.color = `var(--chakra-colors-${name})`
      document.body.append(probe)
      const colour = getComputedStyle(probe).color
      probe.remove()
      return cells
        .filter((el) => getComputedStyle(el).boxShadow.includes(colour))
        .map((el) => (el.textContent ?? "").trim())
    }, token)

const cursorCell = async (page: Page) => (await cellsBarred(page, CURSOR_TOKEN))[0] ?? null

/** The texts of the rows with a saved Comment's bar. */
const barred = (page: Page) => cellsBarred(page, COMMENT_TOKEN)

/** The cursor row's box against the pane and the sticky path line, read together in one frame. */
const cursorFrame = (page: Page) =>
  page
    .getByTestId("diff-area")
    .locator("[data-line]")
    .evaluateAll((cells) => {
      const probe = document.createElement("i")
      probe.style.color = "var(--chakra-colors-tone-running-fg)"
      document.body.append(probe)
      const colour = getComputedStyle(probe).color
      probe.remove()
      const c = cells.find((el) => getComputedStyle(el).boxShadow.includes(colour))
      if (!c) return null
      const r = c.getBoundingClientRect()
      const pane = document.querySelector('[data-testid="diff-pane"]')!.getBoundingClientRect()
      const head = document.querySelector('[data-testid="file-path"]')!.getBoundingClientRect()
      return {
        text: (c.textContent ?? "").trim(),
        ok: r.top >= head.bottom - 1 && r.bottom <= pane.bottom + 1,
      }
    })

async function cursorIs(page: Page, text: string) {
  await expect.poll(() => cursorCell(page)).toBe(text)
}

async function cursorVisible(page: Page, text: string | RegExp) {
  await expect
    .poll(() => cursorFrame(page))
    .toEqual({ text: typeof text === "string" ? text : expect.stringMatching(text), ok: true })
}

async function pickFile(page: Page, filter: string, path: string) {
  const box = page.getByTestId("file-filter")
  if (!(await box.isVisible())) await page.keyboard.press("/")
  await box.fill(filter)
  await treeFile(page, path).click()
  await expect(page.getByTestId("diff-area")).toHaveAttribute("data-file", path)
  await box.fill("")
  // A focused filter swallows the cursor keys.
  await box.blur()
}

test("Keyboard review", async ({ page, start }) => {
  await page.setViewportSize({ width: 1400, height: 900 })
  const fixture = await start("epic-diff", { reloads: 1, shape: "merged" })
  const area = page.getByTestId("diff-area")
  const hints = page.getByTestId("diff-hints")
  const views = page.getByTestId("view-toggle")
  await openDiff(page, `#/e/${EPIC}`)
  await views.getByRole("button", { name: "Unified" }).click()
  await expect(area).toHaveAttribute("data-view", "unified")

  await test.step("j and k move the cursor, v then j makes a range, Shift+j extends it", async () => {
    await pickFile(page, "long", LONG_FILE)
    await cursorIs(page, "// long 97")
    await page.keyboard.press("j")
    await cursorIs(page, "// long 98")
    await page.keyboard.press("k")
    await cursorIs(page, "// long 97")
    await expect(hints).not.toContainText("end range")
    await page.keyboard.press("v")
    await page.keyboard.press("j")
    await expect(hints).toContainText("end range")
    await cursorIs(page, "// long 98")
    await page.keyboard.press("Shift+j")
    await cursorIs(page, "// long 99")
    await page.keyboard.press("Escape")
    await expect(hints).not.toContainText("end range")
    await cursorIs(page, "// long 99")
  })

  await test.step("o on a gap expands it", async () => {
    await expect(area.getByText("// long 9", { exact: true })).toHaveCount(0)
    for (let i = 0; i < 2; i++) await page.keyboard.press("k")
    await cursorIs(page, "// long 97")
    await page.keyboard.press("o")
    await expect(area.getByText("// long 9", { exact: true }).first()).toBeVisible()
    await cursorIs(page, "// long 97")
    // The opened lines are cursor rows now: k steps up into the gap and j back out of it.
    await page.keyboard.press("k")
    await cursorIs(page, "// long 96")
    await page.keyboard.press("j")
    await cursorIs(page, "// long 97")
  })

  await test.step("o loads the collapsed big file and a far jump keeps the cursor in view", async () => {
    await pickFile(page, "big", BIG_FILE)
    const load = area.getByRole("button", { name: "Load diff" })
    await expect(load).toBeVisible()
    await page.keyboard.press("o")
    await expect(load).toHaveCount(0)
    await cursorIs(page, "// generated 1")
    for (let i = 0; i < 150; i++) await page.keyboard.press("j")
    await cursorVisible(page, "// generated 151")
  })

  await test.step("Shift+j stops a range at 200 rows and shows the hint", async () => {
    await page.keyboard.press("v")
    for (let i = 0; i < 205; i++) await page.keyboard.press("Shift+j")
    await expect(hints).toContainText("Range limit: 200 lines")
    await cursorVisible(page, "// generated 350")
    await page.keyboard.press("Escape")
    await expect(hints).not.toContainText("Range limit")
  })

  const disclosure = page.getByTestId("commits-disclosure")
  const stamped = disclosure.getByRole("button", { name: /^every-commit-stamped/ })

  await test.step("narrowing to a commit keeps the cursor in view", async () => {
    await disclosure.getByRole("button", { name: /^\d+ commits?$/ }).click()
    await stamped.click()
    await expect(stamped).toHaveAttribute("aria-current", "true")
    await expect(area).toHaveAttribute("data-file", BIG_FILE)
    const load = area.getByRole("button", { name: "Load diff" })
    await expect(load).toBeVisible()
    await page.keyboard.press("o")
    await expect(load).toHaveCount(0)
    await cursorVisible(page, /^\/\/ generated \d+$/)
    await disclosure.getByRole("button", { name: /^All commits/ }).click()
    await expect(stamped).not.toHaveAttribute("aria-current", "true")
  })

  await test.step("Split view: j walks the deleted lines, then the added lines", async () => {
    await views.getByRole("button", { name: "Split" }).click()
    await expect(area).toHaveAttribute("data-view", "split")
    await pickFile(page, "claim", "internal/queue/claim.go")
    await cursorIs(page, "// claim 40")
    for (const text of ["// claim 41", "// claim 42", "// claim 43", "// claim 44"]) {
      await page.keyboard.press("j")
      await cursorIs(page, text)
    }
    // A range started on a deleted row stops at the last deleted row; it never crosses to added rows.
    await page.keyboard.press("k")
    await cursorIs(page, "// claim 43")
    await page.keyboard.press("v")
    await page.keyboard.press("j")
    await cursorIs(page, "// claim 44")
    await page.keyboard.press("j")
    await cursorIs(page, "// claim 44")
    await expect(hints).toContainText("end range")
    await page.keyboard.press("Escape")
    await expect(hints).not.toContainText("end range")
    for (const n of [43, 44, 45, 46]) {
      await page.keyboard.press("j")
      await cursorIs(page, `// claim added ${n}`)
    }
    await cursorVisible(page, "// claim added 46")
  })

  await test.step("Wrap off: a jump to the long line leaves the scroll at the left edge", async () => {
    await expect(page.getByTestId("wrap-toggle")).toHaveAttribute("aria-pressed", "false")
    await pickFile(page, "guide", "docs/guide.md")
    await cursorIs(page, "// guide.md 28")
    for (let i = 0; i < 40 && !(await cursorCell(page))?.startsWith("xxxx"); i++)
      await page.keyboard.press("j")
    await cursorVisible(page, /^x{700}$/)
    await expect
      .poll(() =>
        area
          .locator("[data-code], [data-diffs]")
          .evaluateAll((els) =>
            [
              document.querySelector('[data-testid="diff-pane"]')!.scrollLeft,
              ...els.map((el) => el.scrollLeft),
            ].every((x) => x === 0),
          ),
      )
      .toBe(true)
  })

  const CLAIM = "internal/queue/claim.go"
  const box = page.getByTestId("comment-box")
  const field = box.locator("textarea")
  const cards = area.getByTestId("comment-card")
  const copyPrompt = page.getByTestId("copy-prompt")
  const readClipboard = () => page.evaluate(() => navigator.clipboard.readText())
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"])

  /** Moves the cursor with `j` until it is on the row with `text`. */
  async function jumpTo(text: string) {
    for (let i = 0; i < 30 && (await cursorCell(page)) !== text; i++) await page.keyboard.press("j")
    await cursorIs(page, text)
  }

  await test.step("c opens the box, Esc drops the draft, Ctrl+Enter saves a card and a gutter bar", async () => {
    await pickFile(page, "claim", CLAIM)
    await cursorIs(page, "// claim 40")
    await jumpTo("// claim added 46")
    await expect(cards).toHaveCount(2)
    await page.keyboard.press("c")
    await expect(box).toBeVisible()
    await expect(field).toBeFocused()
    await page.keyboard.type("Dropped draft")
    await page.keyboard.press("Escape")
    await expect(box).toHaveCount(0)
    await expect(cards).toHaveCount(2)

    await page.keyboard.press("c")
    await expect(field).toBeFocused()
    await expect(field).toHaveValue("")
    await page.keyboard.type("Guard the last added line.")
    // The row under the cursor stays on screen next to the open box.
    await cursorVisible(page, "// claim added 46")
    await page.keyboard.press("Control+Enter")
    await expect(box).toHaveCount(0)
    await expect(cards).toHaveCount(3)
    await expect(cards.filter({ hasText: "Guard the last added line." })).toContainText(
      "New side, lines 46",
    )
    // The purple bar covers the saved lines: with the cursor away, line 46 still draws a bar.
    for (let i = 0; i < 3; i++) await page.keyboard.press("k")
    await cursorIs(page, "// claim added 43")
    await expect.poll(() => barred(page)).toContain("// claim added 46")
    await cursorVisible(page, "// claim added 43")
  })

  await test.step("A blank text is refused and a text over the cap keeps the draft with the reason", async () => {
    await page.keyboard.press("c")
    await expect(field).toBeFocused()
    await page.keyboard.press("Control+Enter")
    await expect(box).toBeVisible()
    await expect(cards).toHaveCount(3)
    const long = "x".repeat(10_001)
    await field.fill(long)
    await page.keyboard.press("Control+Enter")
    await expect(box).toContainText("The comment text is too long (10,000 characters at most).")
    await expect(field).toHaveValue(long)
    await expect(cards).toHaveCount(3)
    await cursorVisible(page, "// claim added 43")
    await page.keyboard.press("Escape")
    await expect(box).toHaveCount(0)
  })

  const second = await page.context().newPage()
  await test.step("A second page sees a saved Comment without a reload, and a reload keeps it", async () => {
    await second.goto(page.url())
    await expect(second.getByTestId("diff-header")).toBeVisible()
    await expect(second.getByTestId("diff-area")).toHaveAttribute("data-file", CLAIM)
    await expect(second.getByTestId("diff-area").getByTestId("comment-card")).toHaveCount(3)
    await page.keyboard.press("c")
    await expect(field).toBeFocused()
    await page.keyboard.type("Seen by the other page.")
    await page.keyboard.press("Control+Enter")
    await expect(cards).toHaveCount(4)
    await expect(
      second.getByTestId("comment-card").filter({ hasText: "Seen by the other page." }),
    ).toBeVisible()
    await expect(second.getByTestId("comment-card")).toHaveCount(4)

    await page.reload()
    await expect(area).toHaveAttribute("data-file", CLAIM)
    await expect(cards).toHaveCount(4)
    await expect(cards.filter({ hasText: "Seen by the other page." })).toBeVisible()
    await expect(cards.filter({ hasText: "Guard the last added line." })).toBeVisible()
  })
  await second.close()

  await test.step("Copy prompt is disabled with no Comments, and y and a click copy the Fix prompt", async () => {
    await go(page, `#/archive/${ARCHIVED}`)
    await page.getByRole("link", { name: "View diff" }).click()
    await expect(page.getByTestId("diff-header")).toBeVisible()
    await expect(copyPrompt).toBeDisabled()
    await go(page, `#/e/${EPIC}`)
    await page.getByRole("link", { name: "View diff" }).click()
    await expect(copyPrompt).toBeEnabled()
    await expect(area).toHaveAttribute("data-file", /.+/)
    await pickFile(page, "claim", CLAIM)
    await expect(cards).toHaveCount(4)

    // Built from the Fix prompt rules in the spec, never from the page.
    const fixBlock = (
      n: number,
      from: number,
      to: number,
      quoted: string[],
      text: string,
      path = CLAIM,
      ticket?: string,
    ) =>
      [
        `## ${n}. ${path}, new side, lines ${from}-${to}`,
        ...(ticket ? [`Written on ticket ${EPIC}/${ticket}`] : []),
        "```",
        ...quoted,
        "```",
        text,
      ].join("\n")
    const expected = [
      "Fix the review comments below. Each comment gives a file, a line range, the quoted lines and the Person's text. Change only what a comment asks for. When done, run the project's checks and list the comments you did not fix, with a reason.",
      `Target: ${EPIC}`,
      fixBlock(
        1,
        42,
        42,
        ["// claim 42"],
        "Every early return below leaves the mutex locked. Add defer q.mu.Unlock().",
      ),
      fixBlock(2, 43, 43, ["// claim added 43"], "Seen by the other page."),
      fixBlock(
        3,
        44,
        45,
        ["// claim added 44", "// claim added 45"],
        "Wrap ErrUnknown with the id so the log says which ticket was missing.",
      ),
      fixBlock(4, 46, 46, ["// claim added 46"], "Guard the last added line."),
      // The epic list also holds its done, cancelled and open tickets' own Comments.
      fixBlock(
        5,
        31,
        31,
        ["// edited by Finish the cache layer"],
        "Cancelled work: this guard moved elsewhere.",
        "src/server/handler.go",
        "05",
      ),
      fixBlock(
        6,
        31,
        31,
        ["// edited by Wire the cache into routes"],
        "Open again: restart from this line.",
        "src/server/routes.go",
        "06",
      ),
      fixBlock(
        7,
        31,
        31,
        ["// edited by Show the widget list"],
        "Name the list widget in this heading.",
        "src/web/app.tsx",
        "01",
      ),
    ].join("\n\n")

    await page.evaluate(() => navigator.clipboard.writeText("nothing yet"))
    await page.keyboard.press("y")
    await expect.poll(readClipboard).toBe(expected)
    await page.evaluate(() => navigator.clipboard.writeText("nothing yet"))
    await copyPrompt.click()
    await expect.poll(readClipboard).toBe(expected)
  })

  await test.step("A draft on the big file refocuses after a far scroll, and a click on the box padding keeps focus", async () => {
    await pickFile(page, "big", BIG_FILE)
    await page.keyboard.press("o")
    await cursorIs(page, "// generated 1")
    await page.keyboard.press("c")
    await expect(field).toBeFocused()
    await page.keyboard.type("Big file draft")
    // A large file scrolls inside its own virtualized box: the tallest scroller under the area.
    const scrollTo = (end: boolean) =>
      area.evaluate((root, toEnd) => {
        const all = (node: Element): Element[] => [
          node,
          ...[...(node.shadowRoot?.children ?? []), ...node.children].flatMap(all),
        ]
        const scrollers = all(root).filter(
          (el) =>
            el.scrollHeight > el.clientHeight * 3 &&
            /auto|scroll/.test(getComputedStyle(el).overflowY),
        )
        for (const el of scrollers) el.scrollTop = toEnd ? el.scrollHeight : 0
      }, end)
    await scrollTo(true)
    // The real library keeps the box's element in the DOM while its row is far away; it only leaves the view.
    await expect(box).not.toBeInViewport()
    await scrollTo(false)
    await expect(box).toBeInViewport()
    await expect(field).toBeFocused()
    await expect(field).toHaveValue("Big file draft")
    await box.click({ position: { x: 3, y: 3 } })
    await expect(field).toBeFocused()
    await cursorVisible(page, "// generated 1")
    await page.keyboard.press("Escape")
    await expect(box).toHaveCount(0)
  })

  await test.step("A Comment written in a narrowed view carries the commit and shows only there", async () => {
    await disclosure.getByRole("button", { name: /^\d+ commits?$/ }).click()
    await stamped.click()
    await expect(stamped).toHaveAttribute("aria-current", "true")
    await expect(area).toHaveAttribute("data-file", BIG_FILE)
    const load = area.getByRole("button", { name: "Load diff" })
    await expect(load).toBeVisible()
    await page.keyboard.press("o")
    await expect(load).toHaveCount(0)
    await cursorVisible(page, /^\/\/ generated \d+$/)
    await page.keyboard.press("c")
    await expect(field).toBeFocused()
    await page.keyboard.type("Narrowed view comment.")
    await page.keyboard.press("Control+Enter")
    const narrowed = cards.filter({ hasText: "Narrowed view comment." })
    await expect(narrowed).toBeVisible()
    await disclosure.getByRole("button", { name: /^All commits/ }).click()
    await expect(stamped).not.toHaveAttribute("aria-current", "true")
    await expect(area).toHaveAttribute("data-file", BIG_FILE)
    await cursorVisible(page, /^\/\/ generated \d+$/)
    await expect(narrowed).toHaveCount(0)
  })

  await test.step("The Comments tab lists the Comments, j and k move, Enter jumps, C then Esc does not", async () => {
    await pickFile(page, "claim", CLAIM)
    const items = page.getByTestId("comment-list-item")
    const itemOf = (text: string) => items.filter({ hasText: text })
    const current = page.getByTestId("comment-list").locator('[data-current="true"]')
    await page.keyboard.press("C")
    const tab = page.getByRole("tab", { name: /^Comments \d+$/ })
    await expect(tab).toHaveAttribute("aria-selected", "true")
    await expect(page.getByTestId("comment-list")).toBeFocused()
    // The tab count is the list length.
    const count = await items.count()
    await expect(tab).toHaveText(`Comments ${count}`)
    // Each item: side and lines, file name, the first two lines of the text.
    const wrap = itemOf("Wrap ErrUnknown")
    await expect(wrap).toContainText("New 44-45")
    await expect(wrap).toContainText("claim.go")
    await expect(itemOf("Name the list widget")).toContainText("app.tsx")
    // A long text shows its first two lines only: the page seeds none, so the check is the markup rule.
    await expect(current).toHaveCount(1)
    const first = await current.textContent()
    await page.keyboard.press("j")
    await expect.poll(() => current.textContent()).not.toBe(first)
    await page.keyboard.press("k")
    await expect.poll(() => current.textContent()).toBe(first)

    // Enter on a matched item focuses the diff on its lines.
    await wrap.click()
    await expect(area).toHaveAttribute("data-file", CLAIM)
    await expect(area).toBeFocused()
    // The two-line range ends on its last line, with its start as the anchor.
    await cursorIs(page, "// claim added 45")
    await expect(area).toHaveAttribute("data-range-anchor", /.+/)

    // C then Esc: back to the diff, the cursor stays where it was.
    await page.keyboard.press("C")
    await expect(page.getByTestId("comment-list")).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(area).toBeFocused()
    await cursorIs(page, "// claim added 45")
  })

  await test.step("Cancelled and open ticket Comments are absent from the diff, skipped by [ and ], and in the prompt", async () => {
    const items = page.getByTestId("comment-list-item")
    for (const text of ["Cancelled work", "Open again"]) {
      const item = items.filter({ hasText: text })
      await expect(item.getByTestId("comment-list-ticket")).toBeVisible()
      await expect(item.getByTestId("comment-list-absent")).toHaveText("Not in this diff")
    }
    await expect(
      items.filter({ hasText: "Wrap ErrUnknown" }).getByTestId("comment-list-absent"),
    ).toHaveCount(0)
    const absentFiles = ["src/server/handler.go", "src/server/routes.go"]
    // Walk the whole ring both ways: the cursor never lands on an absent Comment's file.
    for (const key of ["]", "["]) {
      for (let i = 0; i < 8; i++) {
        const where = () =>
          area.evaluate((el) => `${el.getAttribute("data-file")}|${el.getAttribute("data-cursor")}`)
        const before = await where()
        await page.keyboard.press(key)
        await expect.poll(where).not.toBe(before)
        expect(absentFiles).not.toContain((await where()).split("|")[0])
      }
    }
    // No card and no gutter bar for them: their files show none. The walk left a narrowing on.
    await page.getByRole("tab", { name: /^Files \d+$/ }).click()
    await disclosure.getByRole("button", { name: /^\d+ commits?$/ }).click()
    await disclosure.getByRole("button", { name: /^All commits/ }).click()
    for (const path of absentFiles) {
      await pickFile(page, path.split("/").pop() ?? path, path)
      await expect(cards).toHaveCount(0)
      expect(await barred(page)).toEqual([])
    }
    // A jump to a Comment no part matches does nothing.
    await expect(area).toHaveAttribute("data-cursor", /.+/)
    await page.keyboard.press("C")
    const here = await area.getAttribute("data-file")
    const cursor = await area.getAttribute("data-cursor")
    await items.filter({ hasText: "Cancelled work" }).click()
    await expect(area).toHaveAttribute("data-file", here ?? "")
    await expect(area).toHaveAttribute("data-cursor", cursor ?? "")
    await page.keyboard.press("Escape")

    // The copied prompt names the ticket each of their blocks was written on.
    await page.evaluate(() => navigator.clipboard.writeText("nothing yet"))
    await page.keyboard.press("y")
    await expect.poll(readClipboard).toContain(`Written on ticket ${EPIC}/05`)
    expect(await readClipboard()).toContain(`Written on ticket ${EPIC}/06`)
  })

  await test.step("A done ticket's Comment narrows the page to that ticket with the cursor on its lines", async () => {
    await page.keyboard.press("C")
    await page.getByTestId("comment-list-item").filter({ hasText: "Name the list widget" }).click()
    await expect(area).toHaveAttribute("data-file", "src/web/app.tsx")
    await expect(page).toHaveURL(/ticket=/)
    await cursorIs(page, "// edited by Show the widget list")
  })

  await test.step("gx server diff-comments prints the new Comments and exits 0", async () => {
    const out = JSON.parse(
      await fixture.cli("server", "diff-comments", `epic:${EPIC}`, "--project", "demo", "--json"),
    ) as { targets: { comments: Record<string, unknown>[] }[] }
    const comments = out.targets.flatMap((t) => t.comments)
    // The epic target lists its own Comments and its done, cancelled and open tickets' ones.
    for (const [text, ticket] of [
      ["Name the list widget in this heading.", "01"],
      ["Cancelled work: this guard moved elsewhere.", "05"],
      ["Open again: restart from this line.", "06"],
    ]) {
      expect(comments.find((c) => c.text === text)).toMatchObject({
        target: `demo\x00ticket:${EPIC}/${ticket}`,
      })
    }
    expect(comments).toContainEqual(
      expect.objectContaining({
        path: CLAIM,
        side: "new",
        startLine: 46,
        endLine: 46,
        quoted: ["// claim added 46"],
        text: "Guard the last added line.",
      }),
    )
    const narrowedComment = comments.find((c) => c.text === "Narrowed view comment.")
    expect(narrowedComment).toMatchObject({ path: BIG_FILE, side: "new" })
    expect(narrowedComment?.commit).toMatch(/^[0-9a-f]{7,40}$/)
  })
})
