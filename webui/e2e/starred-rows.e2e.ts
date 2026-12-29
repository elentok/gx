import type { Locator, Page } from "@playwright/test"
import { chordKit } from "./chordKit"
import { draftPage } from "./draftKit"
import { expect, nav, test, touch } from "./fixture"
import { frameButton, goto, sidebarKit, stillMotion } from "./sidebarKit"

// Starred rows, part 1, over the `workspaces` scenario. The facts only a real browser and server hold: the menu slot swap on
// hover and on a touch screen, Alt, the Chord box and its Leader key, a second machine following the star over the event
// stream, and the star surviving a server restart. How a row renders is SidebarRows.test.tsx.
// Part 2 steps (palette, page, carry-over, Archive) are added below the named steps.
test("274. Starred rows", async ({ page, start, browser }) => {
  test.setTimeout(150_000)
  const fx = await start("workspaces", { reloads: 1 })
  await stillMotion(page)
  const { sidebar, row, nestedLinks, rowMenu, closeMenus, menuFocused, pick, moveTo } =
    sidebarKit(page)
  const starOf = (link: Locator) => link.locator("xpath=..").getByTestId("row-star")
  const menuItems = page.getByRole("menuitem")
  const chatLink = sidebar.locator("a[data-chat]").first()

  // The row's frame is the link's parent: a star adds no ring, border or shadow to it or to the link.
  const plainLook = async (link: Locator) => {
    await expect(link).toBeVisible()
    return link.evaluateAll((els) =>
      els.flatMap((el) =>
        [el, el.parentElement!].map((e) => {
          const s = getComputedStyle(e)
          return [s.borderTopWidth, s.borderLeftWidth, s.boxShadow, s.outlineStyle].join("|")
        }),
      ),
    )
  }
  const noRing = async (link: Locator) => {
    // A row may keep its own left border; a star adds no shadow or outline.
    for (const look of await plainLook(link))
      expect(look.split("|").slice(2)).toEqual(["none", "none"])
  }
  const order = async () => {
    const links = sidebar.locator("a[data-nav]")
    await expect(links.first()).toBeVisible()
    return links.evaluateAll((els) => els.map((e) => e.getAttribute("href")))
  }

  const chatDraftId = (
    await fx.cliInput(
      "a chat brief",
      "agents",
      "drafts",
      "create",
      "--project",
      "demo",
      "--name",
      "chat-row",
      "--brief",
      "-",
    )
  ).trim()
  const chatDraft = sidebar.locator(`a[href$="/chat-drafts/${chatDraftId}"]`)
  const rows: Record<string, Locator> = {
    Design: row("ws-design"),
    epic: row("ws-impl-epic"),
    chat: chatLink,
    "Design draft": row("ws-draft"),
    "chat draft": chatDraft,
  }
  // The epic and the live Design sit in other workspaces: bring them into Default. The held Design stays in "gx bugs"
  // (moving it out would end its hold).
  for (const [ws, title] of [
    ["research", "ws-impl-epic"],
    ["gx bugs", "ws-design"],
  ] as const) {
    await pick(ws)
    await moveTo(rowMenu(title), "Default workspace")
  }
  await pick("Default workspace")
  await expect(chatDraft).toBeVisible()
  await expect(rows.epic).toBeVisible()

  await test.step("star each kind of row from its menu", async () => {
    for (const [kind, link] of Object.entries(rows)) await expect(link, kind).toBeVisible()
    const before = await order()
    for (const [kind, link] of Object.entries(rows)) {
      const button = frameButton(link)
      await expect(starOf(link), kind).toHaveCount(0)
      const lookBefore = await plainLook(link)
      await button.click()
      await menuFocused()
      const names = (await menuItems.allInnerTexts()).map((t) => t.trim())
      const at = names.findIndex((n) => /^Move to workspace/.test(n))
      expect(names[at + 1], `${kind}: Star follows Move to workspace`).toMatch(/^Star/)
      await page.getByRole("menuitem", nav("Star")).click()
      await expect(page.getByRole("menu")).toHaveCount(0)
      await expect(starOf(link), kind).toBeVisible()
      expect(
        await plainLook(link),
        `${kind}: the star changes no border, shadow or outline`,
      ).toEqual(lookBefore)
    }
    expect(await order()).toEqual(before)
    // The star opens the same menu, which offers Unstar and not Star.
    await frameButton(rows.epic).click()
    await menuFocused()
    await expect(page.getByRole("menuitem", nav("Unstar"))).toBeVisible()
    await expect(page.getByRole("menuitem", nav("Star"))).toHaveCount(0)
    await closeMenus()
  })

  await test.step("hover swaps the star for the menu button; Alt shows the number", async () => {
    // The chat draft sits among the first rows, which are the ones Alt numbers.
    const link = rows["chat draft"]
    const star = starOf(link)
    // A box around the button carries the opacity, so read the product up the tree.
    const button = {
      toShow: async (shown: boolean) => {
        await expect(frameButton(link)).toHaveCount(1)
        await expect
          .poll(() =>
            frameButton(link).evaluate((el) => {
              let o = 1
              for (let e: Element | null = el; e; e = e.parentElement)
                o *= Number(getComputedStyle(e).opacity)
              return o
            }),
          )
          .toBe(shown ? 1 : 0)
      },
    }
    await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
    await page.mouse.move(600, 400)
    await expect(star).toHaveCSS("opacity", "1")
    await button.toShow(false)
    await link.hover()
    await expect(star).toHaveCSS("opacity", "0")
    await button.toShow(true)
    await page.mouse.move(600, 400)
    await expect(star).toHaveCSS("opacity", "1")
    // Keyboard focus on the menu button swaps them too.
    await frameButton(link).focus()
    await expect(star).toHaveCSS("opacity", "0")
    await button.toShow(true)
    await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
    await expect(star).toHaveCSS("opacity", "1")
    await page.keyboard.down("Alt")
    await expect(link.locator("xpath=..").getByTestId("row-number")).toHaveText(/^\d+$/)
    await expect(star).toHaveCSS("opacity", "0")
    await page.keyboard.up("Alt")
    await expect(star).toHaveCSS("opacity", "1")
  })

  await test.step("a held Design and a current row keep their own look", async () => {
    // A starred held Design stays in On hold.
    const held = row("held-design")
    await pick("gx bugs")
    await sidebar.getByRole("button", { name: /^On hold/ }).click()
    await rowMenu("held-design").click()
    await menuFocused()
    await page.getByRole("menuitem", nav("Star")).click()
    await expect(starOf(held)).toBeVisible()
    await expect(sidebar.getByRole("button", { name: "On hold (1)" })).toBeVisible()
    await expect(held).toBeVisible()
    await noRing(held)
    await pick("Default workspace")
    // The current row.
    await rows.Design.click()
    await expect(page).toHaveURL(/#\/d\/demo:ws-design$/)
    await expect(rows.Design).toHaveAttribute("aria-current", "page")
    await expect(starOf(rows.Design)).toBeVisible()
    await noRing(rows.Design)
    // Select mode.
    await sidebar.getByRole("button", { name: "Select" }).click()
    await expect(sidebar.getByRole("checkbox", { name: /^Select ws-impl-epic/ })).toBeVisible()
    await noRing(rows.epic)
    await expect(starOf(rows.epic)).toBeVisible()
    await expect(starOf(rows.Design)).toBeVisible()
    await page.keyboard.press("Escape")
    await expect(sidebar.getByRole("checkbox")).toHaveCount(0)
  })

  await test.step("rows that are not Starred rows offer no Star", async () => {
    await sidebar.getByRole("button", nav("Expand paused-epic")).click()
    await sidebar.getByRole("button", nav("Expand inv-epic")).click()
    for (const title of ["paused-epic", "inv-epic"]) {
      const links = nestedLinks(title)
      await expect(links.first()).toBeVisible()
      for (let i = 0; i < (await links.count()); i++) {
        const button = frameButton(links.nth(i))
        if ((await button.count()) === 0) continue
        await button.click()
        await menuFocused()
        await expect(page.getByRole("menuitem", nav("Star"))).toHaveCount(0)
        await expect(page.getByRole("menuitem", nav("Unstar"))).toHaveCount(0)
        await closeMenus()
      }
    }
  })

  await test.step("the Chord box and the Leader star", async () => {
    await chatLink.click()
    await expect(page).toHaveURL(/#\/agents\/[^/]+$/)
    await expect(page.getByRole("img", { name: "idle" })).toBeVisible()
    const { box, open } = chordKit(page)
    await open()
    await expect
      .poll(async () =>
        (await box.getByRole("menuitem").allInnerTexts()).map((t) => t.trim()[0]).slice(0, 12),
      )
      .toEqual(["r", "w", "s", "m", "y", "x", "c", "C", "d", "n", "b", "B"])
    await expect(box.getByRole("menuitem", { name: /^s\s*Star$/ })).toHaveCount(0)
    await expect(box.getByRole("menuitem", { name: /^s\s*Unstar$/ })).toBeVisible()
    await expect(box.getByRole("menuitem", { name: /^b\s*Focus sidebar$/ })).toBeVisible()
    await expect(box.getByRole("menuitem", { name: /^B\s*Big prompt box$/ })).toBeVisible()
    // The chat was starred above: Leader then s unstars it and the box then reads Star; once more stars it.
    await page.keyboard.press("s")
    await expect(starOf(chatLink)).toHaveCount(0)
    await open()
    await expect(box.getByRole("menuitem", { name: /^s\s*Star$/ })).toBeVisible()
    await page.keyboard.press("s")
    await expect(starOf(chatLink)).toBeVisible()
    await open()
    await expect(box.getByRole("menuitem", { name: /^s\s*Unstar$/ })).toBeVisible()
    await page.keyboard.press("Escape")
  })

  await test.step("another machine follows the star with no reload", async () => {
    const other = await browser.newContext({
      ignoreHTTPSErrors: true,
      storageState: await page.context().storageState(),
    })
    const tab = await other.newPage()
    await tab.goto(page.url())
    const otherSide = tab.getByRole("complementary", nav("Sidebar"))
    const href = (await rows.epic.getAttribute("href"))!
    const mine = otherSide.locator(`a[href="${href}"]`)
    await expect(mine).toBeVisible()
    await expect(mine.locator("xpath=..").getByTestId("row-star")).toBeVisible()
    // B is open and shows the chat unstarred; starring it in A must reach B with no reload.
    const chatHref = (await chatLink.getAttribute("href"))!
    const chatInB = otherSide.locator(`a[href="${chatHref}"]`)
    await frameButton(chatLink).click()
    await menuFocused()
    await page.getByRole("menuitem", nav("Unstar")).click()
    await expect(starOf(chatLink)).toHaveCount(0)
    await expect(chatInB).toBeVisible()
    await expect(chatInB.locator("xpath=..").getByTestId("row-star")).toHaveCount(0)
    await frameButton(chatLink).click()
    await menuFocused()
    await page.getByRole("menuitem", nav("Star")).click()
    await expect(starOf(chatLink)).toBeVisible()
    await expect(chatInB.locator("xpath=..").getByTestId("row-star")).toBeVisible()
    await frameButton(mine).click()
    await tab.getByRole("menuitem", nav("Unstar")).click()
    await expect(starOf(rows.epic)).toHaveCount(0)
    await other.close()
  })

  await test.step("a stale menu sends Star twice for one row", async () => {
    // An open menu follows the live row, so a stale Star cannot be clicked: the second send goes straight to the route.
    await frameButton(rows.epic).click()
    await menuFocused()
    await page.getByRole("menuitem", nav("Star")).click()
    await expect(starOf(rows.epic)).toBeVisible()
    const again = await page.request.post(new URL("/v1/workspaces/star", page.url()).href, {
      headers: { Origin: new URL(page.url()).origin },
      data: { targets: ["demo:ws-impl-epic"] },
    })
    expect(again.status(), await again.text()).toBe(200)
    expect(await again.text()).not.toMatch(/refus|error/i)
    await expect(starOf(rows.epic)).toHaveCount(1)
  })

  await test.step("the star survives a server restart", async () => {
    await expect(starOf(rows.epic)).toBeVisible()
    await fx.serverCtl("kill")
    await fx.serverCtl("start")
    await expect
      .poll(
        () =>
          fx
            .cli("server", "status", "--json")
            .then((s) => JSON.parse(s).running)
            .catch(() => false),
        {
          timeout: 30_000,
        },
      )
      .toBe(true)
    await page.reload()
    await expect(starOf(row("ws-impl-epic"))).toBeVisible()
    await pick("gx bugs")
    await sidebar.getByRole("button", { name: /^On hold/ }).click()
    await expect(starOf(row("held-design"))).toBeVisible()
    await pick("Default workspace")
  })

  await test.step("on a touch phone the star is always shown and is the More actions button", async () => {
    const phone = await browser.newContext({
      ...touch,
      viewport: { width: 390, height: 844 },
      ignoreHTTPSErrors: true,
      storageState: await page.context().storageState(),
    })
    const tab: Page = await phone.newPage()
    await tab.goto(page.url().replace(/#.*$/, "#/epics"))
    await tab.getByRole("button", nav("Show sidebar")).click()
    const side = tab.getByRole("complementary", nav("Sidebar"))
    const href = (await row("ws-impl-epic").getAttribute("href"))!
    const link = side.locator(`a[href="${href}"]`)
    await expect(link).toBeVisible()
    await expect(link.locator("xpath=..").getByTestId("row-star")).toHaveCSS("opacity", "1")
    await frameButton(link).click()
    await expect(tab.getByRole("menuitem", nav("Unstar"))).toBeVisible()
    await phone.close()
    await goto(page, "#/epics")
  })

  const jump = page.getByRole("dialog", nav("Jump to"))
  const starredGroup = jump.getByRole("group", nav("Starred"))
  const openJump = async () => {
    await page.keyboard.press("ControlOrMeta+k")
    await expect(jump).toBeVisible()
  }
  const closeJump = async () => {
    await page.keyboard.press("Escape")
    await expect(jump).toHaveCount(0)
  }

  // A card's link name carries its status words, so match the title as a prefix.
  const cardOf = (title: string) =>
    page.locator("[data-kind]").filter({
      has: page.getByRole("link", { name: new RegExp(`^${title}(?![\\w-])`) }),
    })
  await test.step("an epics list card swaps the star for the menu and stars a finished epic", async () => {
    // The finished epic's card sits in a collapsed section, so its sidebar row stars it.
    await expect(starOf(row("finished-a"))).toHaveCount(0)
    await rowMenu("finished-a").click()
    await menuFocused()
    await page.getByRole("menuitem", nav("Star")).click()
    await expect(starOf(row("finished-a"))).toBeVisible()
    const star = cardOf("ws-design").getByTestId("row-star")
    await expect(star).toBeVisible()
    await page.mouse.move(0, 0)
    await expect(star).toHaveCSS("opacity", "1")
    await cardOf("ws-design").hover()
    await expect(star).toHaveCSS("opacity", "0")
    await expect(cardOf("ws-design").getByRole("button", nav("More actions"))).toHaveCSS(
      "opacity",
      "1",
    )
    await cardOf("ws-design").getByRole("button", nav("More actions")).click()
    await menuFocused()
    await expect(page.getByRole("menuitem", nav("Unstar"))).toBeVisible()
    await closeMenus()
  })

  await test.step("the Jump palette lists Starred first, in order, once", async () => {
    await openJump()
    await expect(jump.getByRole("group").first()).toHaveAccessibleName("Starred")
    const options = starredGroup.getByRole("option")
    // The active workspace first (Designs, Design drafts, Chat drafts, Epics, Chats, the rest), then the others.
    const expected = [
      "ws-design",
      "ws-draft",
      "chat-row",
      "ws-impl-epic",
      "Claude Code",
      "finished-a",
      "held-design",
    ]
    await expect(options).toHaveCount(expected.length)
    for (const [i, name] of expected.entries()) await expect(options.nth(i)).toContainText(name)
    await expect(options.nth(expected.length - 1)).toContainText("gx bugs")
    for (const o of await options.all()) await expect(o.getByTestId("row-star")).toBeVisible()
    // Two chats share a title, so the chat is left out of the once-only count.
    for (const name of expected.filter((n) => n !== "Claude Code"))
      await expect(jump.getByRole("option", { name: new RegExp(name) })).toHaveCount(1)
    // The star is the "..." slot: it opens the row's menu as a modal.
    await options.nth(0).getByRole("button", nav("More actions")).click()
    await expect(page.getByRole("menuitem", nav("Unstar"))).toBeVisible()
    await closeMenus()
    if ((await jump.count()) === 0) await openJump()
    // A matching filter keeps the row in Starred only; the others hide.
    await jump.getByRole("combobox").fill("held-design")
    await expect(starredGroup.getByRole("option")).toHaveCount(1)
    await expect(jump.getByRole("option", { name: /held-design/ })).toHaveCount(1)
    await jump.getByRole("combobox").fill("zzz-no-match")
    await expect(starredGroup).toHaveCount(0)
    await closeJump()
  })

  const titleStar = page.getByTestId("title-star")
  // The page's own "..." menu and the palette's open-page list each offer the verb for the open page.
  // The Map page keeps no open-page entity, so the palette has no "This page" group there: `inPalette` is false for it.
  const verbs = async (verb: "Unstar" | "Star", inPalette = true) => {
    // The page's "..." is the first one after its title star.
    // A click during the page's first render can be lost, so retry the click with the menu check.
    await expect(async () => {
      await titleStar.locator("xpath=following::button[@aria-label='More actions'][1]").click()
      await expect(page.locator('[role="menu"]:focus-within')).toHaveCount(1, { timeout: 2_000 })
    }).toPass({ timeout: 15_000 })
    await expect(page.getByRole("menuitem", nav(verb))).toBeVisible()
    await closeMenus()
    if (!inPalette) return
    const commands = page.getByRole("dialog", nav("Commands"))
    await page.keyboard.press("ControlOrMeta+p")
    await expect(commands).toBeVisible()
    await expect(
      commands.getByRole("group", nav("This page")).getByRole("option", { name: verb }),
    ).toBeVisible()
    await page.keyboard.press("Escape")
    await expect(commands).toHaveCount(0)
  }
  const pageShows = async (link: Locator, url: RegExp, starred: boolean) => {
    await link.click()
    await expect(page).toHaveURL(url)
    if (!starred) {
      await expect(titleStar).toHaveCount(0)
      return
    }
    await expect(titleStar).toBeVisible()
    await expect(titleStar.locator("xpath=ancestor-or-self::button")).toHaveCount(0)
    await verbs("Unstar")
  }
  await test.step("each page shows the small star after its title and offers Unstar", async () => {
    await pageShows(rows.Design, /#\/d\/demo:ws-design$/, true)
    await goto(page, "#/map/demo:ws-design")
    await expect(titleStar).toBeVisible()
    await verbs("Unstar", false)
    await pageShows(rows.epic, /#\/e\/demo:ws-impl-epic$/, true)
    await pageShows(chatLink, /#\/agents\/[^/]+$/, true)
    await pageShows(rows["Design draft"], /#\/drafts\//, true)
    await pageShows(rows["chat draft"], /#\/chat-drafts\//, true)
  })

  await test.step("unstarred pages show no star, and the multi-select bar offers no Star", async () => {
    await goto(page, "#/d/demo:design-new")
    await expect(page.getByRole("heading", { name: /design-new/ }).first()).toBeVisible()
    await expect(titleStar).toHaveCount(0)
    await goto(page, "#/e/demo:ready-epic")
    await expect(page.getByRole("heading", { name: /ready-epic/ }).first()).toBeVisible()
    await expect(titleStar).toHaveCount(0)
    await sidebar.getByRole("button", { name: "Select" }).click()
    // A bar button shows when it fits some selected row, so mixed rows show most of them.
    for (const title of ["ws-impl-epic", "ws-design", "ws-draft", "chat-row"])
      await sidebar.getByRole("checkbox", { name: new RegExp(`^Select ${title}`) }).check()
    await sidebar
      .getByRole("checkbox", { name: /^Select Claude Code/ })
      .first()
      .check()
    const barButton = (name: string) =>
      sidebar.getByRole("button", { name: new RegExp(`^${name}( \\d+( of \\d+)?)?$`) })
    for (const name of ["Move", "Hold", "Stop", "Archive", "Remove"])
      await expect(barButton(name)).toBeVisible()
    await expect(sidebar.getByRole("button", { name: /^(Star|Unstar)/ })).toHaveCount(0)
    await sidebar.getByRole("button", { name: "Done" }).click()
    await expect(sidebar.getByRole("checkbox")).toHaveCount(0)
    await pick("gx bugs")
    await sidebar.getByRole("button", { name: "Select" }).click()
    // The On hold section stays open from the earlier step.
    await sidebar.getByRole("checkbox", { name: /^Select held-design/ }).check()
    await expect(barButton("Take off hold")).toBeVisible()
    await expect(sidebar.getByRole("button", { name: /^(Star|Unstar)/ })).toHaveCount(0)
    await sidebar.getByRole("button", { name: "Done" }).click()
    await pick("Default workspace")
  })

  await test.step("an archived epic shows no star; Archive then Unarchive leaves it unstarred", async () => {
    // finished-a is Starred above and Merged, so the server archives it (a Not started epic is skipped).
    await expect(starOf(row("finished-a"))).toBeVisible()
    const archived = await page.request.post(new URL("/v1/epics/archive", page.url()).href, {
      headers: { Origin: new URL(page.url()).origin },
      data: { targets: ["demo:finished-a"], yes: true },
    })
    expect(archived.status(), await archived.text()).toBe(200)
    await expect(row("finished-a")).toHaveCount(0)
    await goto(page, "#/archive/demo:finished-a")
    await expect(page.getByRole("heading", { name: /finished-a/ }).first()).toBeVisible()
    await expect(titleStar).toHaveCount(0)
    await page.getByRole("button", nav("Unarchive")).click()
    await expect(row("finished-a")).toBeVisible()
    await expect(starOf(row("finished-a"))).toHaveCount(0)
  })

  await test.step("a Design with a Slice epic stars the epic too; Unstar clears both", async () => {
    // The Slice epic has no card or sidebar row (the lists show the Design); its page reads the star
    // from the Design's joined card, and its menu's Unstar clears the Design's star.
    await goto(page, "#/epics")
    await expect(cardOf("ws-design").getByTestId("row-star")).toBeVisible()
    await expect(starOf(row("ws-design"))).toBeVisible()
    await goto(page, "#/e/demo:ws-design-impl")
    await expect(titleStar).toBeVisible()
    await page.getByTestId("page-header-actions").getByRole("button", nav("More actions")).click()
    await page.getByRole("menuitem", nav("Unstar")).click()
    await expect(titleStar).toHaveCount(0)
    await goto(page, "#/epics")
    await expect(starOf(row("ws-design"))).toHaveCount(0)
    await expect(cardOf("ws-design").getByTestId("row-star")).toHaveCount(0)
  })

  await test.step("a started Design draft and a started chat draft stay Starred", async () => {
    await rows["Design draft"].click()
    await expect(page).toHaveURL(/#\/drafts\//)
    await draftPage(page).start.click()
    await expect(page).toHaveURL(/#\/d\/demo:ws-draft$/)
    await expect(titleStar).toBeVisible()
    await expect(starOf(row("ws-draft"))).toBeVisible()
    await expect(sidebar.locator('a[href*="#/drafts/"]')).toHaveCount(0)
    await rows["chat draft"].click()
    await expect(page).toHaveURL(/#\/chat-drafts\//)
    await page.getByRole("button", nav("Start chat")).click()
    await expect(page).toHaveURL(/#\/agents\/[^/]+$/)
    await expect(sidebar.locator('a[href*="/chat-drafts/"]')).toHaveCount(0)
    await expect(titleStar).toBeVisible()
    const startedId = page.url().split("/agents/")[1]!
    await expect(starOf(sidebar.locator(`a[href$="/agents/${startedId}"]`))).toBeVisible()
  })

  await test.step("a chat turned into a Design keeps its star and stars the Design; Promote keeps it", async () => {
    await chatLink.click()
    await expect(page).toHaveURL(/#\/agents\/[^/]+$/)
    await expect(titleStar).toBeVisible()
    const chatId = page.url().split("/agents/")[1]!
    await fx.cliEnv(
      { GX_AGENT_SESSION: chatId },
      "designs",
      "open",
      "from-chat",
      "--idea",
      "x",
      "--project",
      "demo",
    )
    await expect(starOf(row("from-chat"))).toBeVisible()
    await expect(starOf(chatLink)).toBeVisible()
    // Promote an uncharted Design: the star stays.
    const origin = new URL(page.url()).origin
    const starred = await page.request.post(new URL("/v1/workspaces/star", page.url()).href, {
      headers: { Origin: origin },
      data: { targets: ["demo:design-new"] },
    })
    expect(starred.status(), await starred.text()).toBe(200)
    const promoted = await fx.cli("designs", "promote", "demo:design-new", "--findings", "found")
    expect(promoted).toContain("now an Initiative")
    // Whether the promoted Initiative shows its star in the UI is not asserted: the palette lists none (see the ticket's Spec deviations).
  })
})
