# Current web conversation layouts and actions

Inventory for `gx:unified-composer/01`, based on checkout `3f8450c0a`. **Fixture** means observed in the running app at 390 × 844 and 1280 × 844 unless a narrower check is named. **iPhone** means visible in the supplied screenshots. **Source** means read in the application or its first-party flow catalog. The scope is the web conversation area, starting with the prompt and including any status or controls that change what a person can do there.

## Side-by-side comparison

| Surface | Editor and surrounding layout | Actions and session data | Evidence |
| --- | --- | --- | --- |
| Chat on Agents | Message stays open. Desktop places the working card at the log tail and the controls below the editor. Phone puts the working card at the top of the composer, Interrupt in the card and image, History and Send in a row inside the editor box. | Add image, optional sent History, Send. Working adds Interrupt and, where supported, Send next. The model and available cost/context readings sit under the text. Model effort also appears on wide screens when supplied. | Fixture, iPhone, [AgentComposer](../../webui/src/agents/AgentComposer.tsx), [AgentChat](../../webui/src/agents/AgentChat.tsx) |
| Design page | The editor starts collapsed behind Note. The card is at the log tail. Desktop uses a steps side column. Tablet/phone open the steps from the header. Composer actions stay in their separate row. | Add image, optional sent History, Note, Auto when configured, and the state-dependent Send, Continue, Send answers or Interrupt and Send next. The usage line stays visible with Note closed. On the tested Working Design at 390 px, both right-side actions shared the row with the left icons. | Fixture, [Composer](../../webui/src/design/Composer.tsx), [ChatLog](../../webui/src/design/ChatLog.tsx), [SteppedPage](../../webui/src/stepped/SteppedPage.tsx) |
| Chat draft | Page-sized Brief with attachment strip and Chat settings inside its bordered card. Title, Rename, History, save status and menu above Project / Source folder or worktree selection. | Attach, Remove draft and Start chat in the bottom row. Launch settings choose harness, model and effort. The `chat-draft` flow checks that a settings change also changes command completion. There is no running session usage yet. | Fixture, iPhone, [ChatDraftPage](../../webui/src/design/ChatDraftPage.tsx), [ChatDraftSettings](../../webui/src/design/ChatDraftSettings.tsx), [flow 209](../../webui/e2e/CATALOG.md) |
| Design draft | Page-sized Prompt with a plain page textarea or Vi editor. Title/Rename, History, save status and menu above Project / Epic slug. Images sit beneath the prompt and the Design settings picker is outside the editor, above the footer. | Attach, Remove draft and Start design. Design launch resolves project default or override and uses the strongest tier by default. Prompt and slug are required. There is no running session usage yet. | Fixture, [DraftPage](../../webui/src/design/DraftPage.tsx), [DraftFooter](../../webui/src/design/DraftFooter.tsx) |
| Agents view of a gx-driven session | Queue, Design and Triage start with a Composer off card telling the person gx is driving. The page can still show activity. The dedicated Design page has its own footer for the same session. | Turn on opens a confirmation and unlocks this session selection. Switching sessions resets the unlock. A standard Fix chat uses the ordinary composer. History depends on `offers_history`, and was absent on the fixture Fix chat. | Fixture for Design lock and Fix chat, source for Queue/Triage, [SessionView](../../webui/src/agents/SessionView.tsx), [LockedComposer](../../webui/src/agents/LockedComposer.tsx) |
| New chat sheet | Direct launch from the Agents empty state, sidebar New chat or command palette. Project, worktree choice, optional Title and First prompt, harness and tier in the sheet. Its unsent values are kept locally until creation or discard. | First prompt supports command completion. Launch goes straight to the session. The form has a separate New chat draft route through the sidebar menu. | Source, [NewSessionForm](../../webui/src/agents/NewSessionForm.tsx), [SidebarFooter](../../webui/src/shell/SidebarFooter.tsx), [CommandPalette](../../webui/src/shell/CommandPalette.tsx) |

The two draft footers had 40 px attach, remove and start controls in both viewport checks. Phone Chat and Design session actions were 44 px high. History moved from a labeled control at desktop width to an icon on phone. All four settled layouts fit the measured page width. These measurements describe the fixture with Chromium and a mouse pointer. [Viewport breakpoints](../../webui/src/useWide.ts)

## Other conversation entry points

- Sidebar, jump palette, ticket Open agent and Fix-agent actions route to the Agents session view. A Fix chat started by the migration notice was an idle Chat with an active composer and no History. Design sessions can also be reached from their design page, or opened in Agents from a session link. Existing sessions may offer promotion or fork actions in their header menus. The fork opens a persisted draft before launch. [JumpPalette](../../webui/src/shell/JumpPalette.tsx), [TicketPage](../../webui/src/ticket/TicketPage.tsx), [SessionView](../../webui/src/agents/SessionView.tsx), [fork flows](../../webui/e2e/CATALOG.md)
- Backlog Start Design opens a selection sheet and then a Chat that prints a Start this Design? card. The resulting Design opens on its own route. A Design with no live session can start, resume or restore from its session controls. The Design Writing view and Slices view switch away from the chat where available. A completed Design can retain footer model/usage with its composer removed. [BacklogPage](../../webui/src/backlog/BacklogPage.tsx), [SteppedPage](../../webui/src/stepped/SteppedPage.tsx), [ChatLog](../../webui/src/design/ChatLog.tsx)
- The Screen dialog or screen-only view is another input surface. It offers a key bar and Type when allowed. Queue agents need a separate confirmation before screen typing. A no-chat harness uses the Screen path. Subagent pages expose a log and activity with back links to their parent, without the parent’s message editor. Ticket question forms and their answers have their own page controls. [ScreenModal](../../webui/src/design/ScreenModal.tsx), [NoChatNotice](../../webui/src/design/NoChatNotice.tsx), [SubagentView](../../webui/src/agents/SubagentView.tsx), [TicketPage](../../webui/src/ticket/TicketPage.tsx)

## Working, waiting, blocked and errors

| State | Current behavior | Evidence |
| --- | --- | --- |
| Idle or waiting for a Design step | Chat shows the message editor and Send. Empty unsent content leaves Send disabled. The dedicated Design can show Continue when the next step is available and the composer has no pending note or round. A Claude account gate can disable starting that continuation. | Fixture for idle, source for Continue, [AgentComposer](../../webui/src/agents/AgentComposer.tsx), [Composer](../../webui/src/design/Composer.tsx) |
| Working and command details | Idle loses the active Working header. On a live turn the header can show a generic status, a Design step or a current call label. Task rows show elapsed times and running/ended statuses. A command row can reveal details, including command text and available output. A subagent row links to the child conversation. A separate transcript tool-call disclosure expands recent calls. Disclosure cycles Running + summary, Expanded and One line. Long rows and output scroll inside a capped card. | Fixture plus iPhone, [WorkingCard](../../webui/src/design/WorkingCard.tsx), [WorkingRow](../../webui/src/design/WorkingRow.tsx), [flows 208/219](../../webui/e2e/CATALOG.md) |
| Next prompt | Send next queues one prompt until Idle and clears the editable draft after acceptance. Additional submissions join the same turn. The amber strip shows pending text and images. Edit returns the prompt and images to the editor, Cancel removes the queue entry, and Send now appears for a held entry once the session is promptable. Design adds an Auto-advance warning while the queue waits. Interruption and exit can leave an entry held. This queue is distinct from a Queue agent owned by gx. | Fixture for Send next, Edit, Cancel presence and restored text, source for tail states, [NextPromptStrip](../../webui/src/design/NextPromptStrip.tsx), [flow 265](../../webui/e2e/CATALOG.md) |
| Questions and approvals | Chat switches to Questions, with a count and a Chat tab. The editor is hidden while the sheet is active. Pick options, navigate questions, optionally add Other/Note or inspect a preview, then Submit. The tested preview also offered Chat about this, Answer on screen and Dismiss. A readable Claude permission can render as a question sheet. Queue permissions restrict choices to Approve/Deny. Codex and unreadable Claude **permission dialogs** can fall back to a Blocked notice with Show screen. Design rounds retain their composer footer for round notes and Send answers, with a review or send-anyway popover for unanswered questions. | Fixture for option preview and hidden editor, source for approvals and Design rounds, [AgentChat](../../webui/src/agents/AgentChat.tsx), [QuestionSheet](../../webui/src/design/QuestionSheet.tsx), [Composer](../../webui/src/design/Composer.tsx), [flows 157/158/223](../../webui/e2e/CATALOG.md) |
| Send, start and session failures | Chat can put a send refusal in red inside the editor and preserve draft text on refusal. A stopped/delivery card can offer Retry or Take over, or Copy, Show screen, Dismiss, Resend and Restart depending on delivery certainty. “May not have been sent” omits Resend. Session failures use a recovery banner with state-specific actions, including Restore on supported sessions. Draft start failures retain the draft and report the reason. Uploads and failed images have their own statuses and can block sending or starting. Empty draft removal is immediate. A nonempty draft asks before removing. | Source and catalog, [AgentComposer](../../webui/src/agents/AgentComposer.tsx), [BlockingCard](../../webui/src/design/BlockingCard.tsx), [DeliveryCard](../../webui/src/design/DeliveryCard.tsx), [FailureBanner](../../webui/src/design/FailureBanner.tsx), [flows 26/209/212](../../webui/e2e/CATALOG.md) |

## Editing, model and usage

- The Chat and Design prompt-box expand control opens a larger editor. It writes to the same draft and restores selection on return. Done closes it. The editor has different controls for touch pointers and Vi mode. Both the idle Chat and Design editor opened at phone width with “Saved as you type” and Done. The two draft pages already allocate page space to their editors. [PromptBox](../../webui/src/ui/expandable-text/PromptBox.tsx), [LargeEditor](../../webui/src/ui/expandable-text/LargeEditor.tsx), [DraftPage](../../webui/src/design/DraftPage.tsx), [ChatDraftPage](../../webui/src/design/ChatDraftPage.tsx)
- Plain Enter inserts a newline in the message boxes. Desktop Cmd/Ctrl+Enter submits an enabled plain Chat or queues it, and submits eligible Design messages or round answers. Design Continue uses its action button. Phone message composers use their explicit send buttons. Chat drafts wire keyboard submit to Start. Design draft accepts form submission from the slug input. Completion can use `/`, Codex `$`, and command-menu selection. In Vi mode the completion menu can consume the first Escape, then Escape returns to NORMAL. Desktop Escape can open Interrupt confirmation when another layer or active input is not using the key. [AgentComposer](../../webui/src/agents/AgentComposer.tsx), [Composer](../../webui/src/design/Composer.tsx), [DraftPage](../../webui/src/design/DraftPage.tsx), [ChatDraftPage](../../webui/src/design/ChatDraftPage.tsx), [InterruptControl](../../webui/src/design/InterruptControl.tsx), [flow 209](../../webui/e2e/CATALOG.md)
- The editor footer lays out the model at left and estimated cost plus the context badge at right when the server reports those readings. Model switching reports its target and progress. The cost and context displays have detail popovers. Locked and completed layouts can show the footer independently. The launch picker on a draft describes the future session instead. [FooterLine](../../webui/src/design/FooterLine.tsx), [ModelName](../../webui/src/design/ModelName.tsx), [ContextBadge](../../webui/src/design/ContextBadge.tsx), [CostPopover](../../webui/src/design/CostPopover.tsx)
- Width and pointer are separate inputs. The page uses visual viewport height, and Design condenses its upper chrome when the on-screen keyboard opens. This probe resized a desktop Chromium context. It did not emulate the iOS keyboard, test safe-area curvature or validate every control’s tap area on a physical phone. [useWide](../../webui/src/useWide.ts), [useFillHeight](../../webui/src/page/useFillHeight.ts), [useKeyboardOpen](../../webui/src/page/useKeyboardOpen.ts), [SteppedPage](../../webui/src/stepped/SteppedPage.tsx)

## Images and viewer entry points

| State | Thumbnail and entry behavior | Removal |
| --- | --- | --- |
| Unsent Chat or Design message | File picker, paste and drop. Scrollable row of thumbnails above the prompt, separate count or upload/error line near the action controls. The live composer does not pass an open-to-view handler for ready thumbnails. | Per-tile Remove, plus Retry when upload state allows it. [ComposerImages](../../webui/src/design/ComposerImages.tsx), [ImageStrip](../../webui/src/design/ImageStrip.tsx) |
| Unsent Chat or Design draft | File picker and paste. Ready draft tiles open the viewer at the selected image. A count line sits under the strip. Phone Chat draft puts this inside the Brief card above settings. | Per-tile Remove and retry are on the strip. The viewer lists ready images and has no Remove. [DraftImages](../../webui/src/design/DraftImages.tsx), [ChatDraftPage](../../webui/src/design/ChatDraftPage.tsx), [DraftPage](../../webui/src/design/DraftPage.tsx) |
| Next prompt | Read-only thumbnail strip beside queued text. Opens no viewer. Edit moves the queued prompt back into editable state. | Queue-level Edit or Cancel. [NextPromptStrip](../../webui/src/design/NextPromptStrip.tsx) |
| Sent images | Message grid opens the shared viewer. The grid can include placeholders and extra-image tiles. Sent History can restore an entry to a composer with images. | The sent image grid and viewer are read-only. Restored editable copies use the composer strip. [ChatCore](../../webui/src/design/ChatCore.tsx), [useSessionHistory](../../webui/src/history/useSessionHistory.tsx) |
| Design map images | Map images open the shared viewer from the map page. The option preview’s full-screen view is a separate control for question previews. | The shared viewer does not remove map images. [MapPage](../../webui/src/map/MapPage.tsx), [QuestionSheet](../../webui/src/design/QuestionSheet.tsx) |

The shared image viewer is a dark modal up to 720 px wide, with a contained preview capped at 380 px high, Prev/Next bounded at each end, a position count and Close/Escape. Its component supplies no image zoom, pan or 100% control. At 390 px the fixture Design draft restored two images through History, exposed two Open image and Remove image controls, opened the first image, advanced to the second with Next, then closed with Escape. [ImageViewer](../../webui/src/design/ImageViewer.tsx)

## Screenshot cross-check and gaps

- `img-1-48eacf45.png` shows a generic Working card and Interrupt, then the phone composer with the expand control, model, estimated cost, a red context count, attach, History and disabled Send next. `img-2-80ed9013.png` shows the same placement, with the transcript tool-call disclosure and a Working · exec card that shows a command, elapsed time and a finished summary. In the fixture, the dedicated Design’s working card had the same disclosure concept while Interrupt sat down in the action row.
- `img-3-02380d65.png` shows the Chat draft’s title/history/menu, project and folder crumb, Brief card, two separate removable thumbnails and “2 of 10 images,” launch settings and separate action row. The measured fixture Chat draft matches the placement. The screenshot records an attached state that the first fixture Chat-draft visit did not seed.
- Browser checks were targeted portions of catalog flows, without page reloads. Observed at both widths were draft shells and controls, idle and active Chat/Design composer placements, locked Design via Agents, the standard Fix composer, expanded editor entry, a Working Design command disclosure, and a preview question with the editor hidden. At 390 px Edit restored a queued Chat prompt. No full catalog run was performed. Approvals, queue-agent unlock, held-queue recovery, delivery errors, failure retries, no-chat harness, model switching and real keyboard/safe area behavior remain source, catalog or screenshot evidence unless explicitly noted above.
- `gxfixture open` failed to launch browser Chromium in this environment with `TargetClosedError2` and `SIGABRT`. Direct Chromium plus the documented fixture-cookie setup produced the browser observations. The repeat is recorded on `gx:follow-ups/1619`. There was no permission-classifier denial and there are no person-run probe commands outstanding.

## Probe commands

Run from the checkout root. Start each fixture as a background tool session and wait for its env file to be populated before signing in. Start the four scenarios only after the first build and stop each after the observations. Cookie setup output is discarded. All mutations touch fixture state.

```sh
probe_dir="${TMPDIR:-/tmp}"
playwright-cli -s=preflight open about:blank
playwright-cli -s=preflight close
go run ./testutil/gxfixture --web-build chat-draft
go run ./testutil/gxfixture open chat-draft --snapshot
go run ./testutil/gxfixture stop chat-draft
umask 077
go run ./testutil/gxfixture --env draft-history > "$probe_dir/gx-composer-draft-history.env"
go run ./testutil/gxfixture --env next-prompt > "$probe_dir/gx-composer-next-prompt.env"
go run ./testutil/gxfixture --env bg-progress > "$probe_dir/gx-composer-bg-progress.env"
go run ./testutil/gxfixture --env option-preview > "$probe_dir/gx-composer-option-preview.env"
```

The browser session name is the checkout directory basename. Set up the Chromium session once and load the cookie for each fixture before navigating to it. In the replay below, bracketed scenario names refer to the matching env file above. Open the URLs in the listed order. Run the width and action capture after every listed URL except the bg-progress Agents page, which was read by snapshot before following the Design link.

```sh
browser_session="$(basename "$PWD")"
playwright-cli -s="$browser_session" open about:blank --browser=chromium

# For each scenario before its first URL, reusing the same browser
source "$probe_dir/gx-composer-draft-history.env"  # change the scenario name for subsequent fixtures
playwright-cli -s="$GXF_BROWSER_SESSION" run-code "async page => { await page.context().addCookies([{ name: '${GXF_WEB_COOKIE%%=*}', value: '${GXF_WEB_COOKIE#*=}', url: '$GXF_WEB_URL', secure: true }]) }" >/dev/null

# [draft-history]
playwright-cli -s="$GXF_BROWSER_SESSION" goto "$GXF_PAGE_DRAFT_1"
playwright-cli -s="$GXF_BROWSER_SESSION" goto "$GXF_PAGE_CHAT_DRAFT_1"
playwright-cli -s="$GXF_BROWSER_SESSION" goto "$GXF_PAGE_SESSION_2"
playwright-cli -s="$GXF_BROWSER_SESSION" goto "$GXF_PAGE_SESSION_1"
playwright-cli -s="$GXF_BROWSER_SESSION" goto "$GXF_PAGE_SESSION_4"
playwright-cli -s="$GXF_BROWSER_SESSION" goto "$GXF_WEB_URL#/d/demo:history-design"

# [next-prompt], [bg-progress], and [option-preview], after selecting each scenario env/cookie
playwright-cli -s="$GXF_BROWSER_SESSION" goto "$GXF_PAGE_SESSION_1"

# Width and action capture.
playwright-cli --raw -s="$GXF_BROWSER_SESSION" run-code --filename="$probe_dir/gx-composer-inventory.js"
```

Place this function in `$probe_dir/gx-composer-inventory.js` before the capture command. The capture waits for the responsive sidebar to switch so a single transition frame is excluded.

```js
async page => {
  const exact = name => page.getByRole('button', { name, exact: true }).last();
  if (await exact('Done').isVisible() && await page.getByRole('dialog').last().isVisible()) await exact('Done').click();
  const path = new URL(page.url()).hash;
  const isDraft = /^#\/(?:chat-)?drafts\//.test(path);
  const isDesign = path.startsWith('#/d/');
  const ready = isDraft ? (path.startsWith('#/drafts/') ? 'Start design' : 'Start chat') : null;
  if (ready) await exact(ready).waitFor();
  else await page.getByRole('heading', { level: 1 }).first().waitFor();
  const panels = ['Composer', 'Next prompt', 'Tasks', 'gx stopped', 'Image'];
  const controls = ['Add image', 'History', 'Note', 'Auto', 'Send', 'Send next', 'Continue', 'Interrupt', 'Turn on composer', 'Open the note in a large editor', 'Remove draft', 'Start design', 'Start chat', 'Chat settings', 'Design settings', 'Submit', 'Show screen', 'More actions'];
  const capture = async () => ({
    width: await page.evaluate(() => ({ viewport: innerWidth, scroll: document.documentElement.scrollWidth })),
    title: await page.title(),
    panels: await Promise.all(panels.map(async name => ({ name, visible: await page.getByLabel(name, { exact: true }).first().isVisible() }))),
    controls: (await Promise.all(controls.map(async name => {
      const button = exact(name);
      if (!await button.isVisible()) return null;
      const box = await button.boundingBox();
      return { name, x: Math.round(box.x), y: Math.round(box.y), w: Math.round(box.width), h: Math.round(box.height), disabled: !await button.isEnabled() };
    }))).filter(Boolean),
  });
  await page.setViewportSize({ width: 1280, height: 844 });
  await exact('Hide sidebar').waitFor();
  const desktop = await capture();
  await page.setViewportSize({ width: 390, height: 844 });
  await exact('Show sidebar').waitFor();
  const phone = await capture();
  const actions = [];
  if (await exact('Note').isVisible() && !await page.getByRole('textbox', { name: 'Message', exact: true }).isVisible()) {
    await exact('Note').click();
    actions.push({ note: await page.getByRole('textbox', { name: 'Message', exact: true }).isVisible() });
  }
  if (await exact('Open the note in a large editor').isVisible()) {
    await exact('Open the note in a large editor').click({ timeout: 3000 });
    const editor = page.getByRole('dialog').last();
    await editor.getByRole('textbox').waitFor({ timeout: 3000 });
    actions.push({ expanded: (await editor.ariaSnapshot()).split('\n').slice(0, 12) });
    await editor.getByRole('button', { name: 'Done', exact: true }).click();
  }
  return { isDesign, desktop, phone, actions };
}
```

Targeted interactions used the following commands. The Next prompt check starts on its session page after width capture. The command-detail check starts on the Agents page of the bg-progress session, then follows the visible Design link and runs width capture again on the Design page. The image check starts on the draft-history Design draft at 390 px.

```sh
playwright-cli --raw -s="$browser_session" run-code "async page => { const input = page.getByRole('textbox', { name: 'Message', exact: true }); await input.fill('Fixture inventory prompt'); await page.getByRole('button', { name: 'Send next', exact: true }).click(); const next = page.getByRole('group', { name: 'Next prompt' }); await next.waitFor(); const waiting = await next.ariaSnapshot(); await next.getByRole('button', {name: 'Edit', exact: true}).click(); await next.waitFor({state:'hidden'}); return { waiting, restored: await input.inputValue() }; }"
playwright-cli -s="$browser_session" snapshot
playwright-cli --raw -s="$browser_session" run-code "async page => { await page.getByRole('link',{name:'Open design page →'}).click(); const tasks = page.getByRole('list',{name:'Tasks'}); await tasks.waitFor(); const counts = []; const overflow = []; for (const width of [390,1280]) { await page.setViewportSize({width, height:844}); await page.getByRole('button',{name:width === 390 ? 'Show sidebar' : 'Hide sidebar', exact:true}).waitFor(); const row = tasks.getByRole('button',{name:/running make test/}); await row.click(); overflow.push(await page.evaluate(() => [innerWidth, document.documentElement.scrollWidth])); const details = await tasks.ariaSnapshot(); await row.click(); counts.push({rows:await tasks.getByRole('listitem').count(), detail:details.split('\\n').filter(line=>line.includes('make test'))}); } await page.getByRole('button',{name:'Running + summary, click for Expanded'}).click(); return {counts, overflow, expanded:await tasks.getByRole('listitem').count()}; }"
playwright-cli -s="$browser_session" snapshot
playwright-cli --raw -s="$browser_session" run-code "async page => { await page.getByRole('button',{name:'History',exact:true}).click(); const history = page.getByRole('dialog').last(); await history.getByText('History design draft with two images',{exact:true}).click(); return (await page.locator('body').ariaSnapshot()).split('\\n').filter(line=>/2 of 10|Open image|Remove image|Restore/.test(line)); }"
playwright-cli --raw -s="$browser_session" run-code "async page => { await page.getByRole('button',{name:'Restore',exact:true}).click(); await page.getByText('2 of 10 images',{exact:true}).waitFor(); return (await page.locator('body').ariaSnapshot()).split('\\n').filter(line=>/2 of 10|image|Image/.test(line)).slice(-12); }"
playwright-cli --raw -s="$browser_session" run-code "async page => { await page.getByRole('button',{name:'Open image',exact:true}).first().click(); const viewer = page.getByRole('dialog',{name:'Image',exact:true}); await viewer.getByRole('img',{name:'Image 1 of 2'}).waitFor(); await viewer.getByRole('button',{name:'Next ›',exact:true}).click(); await viewer.getByRole('img',{name:'Image 2 of 2'}).waitFor(); const view = await viewer.ariaSnapshot(); await page.keyboard.press('Escape'); await viewer.waitFor({state:'hidden'}); return view; }"
```

Close the browser and stop fixture processes from the normal worktree environment, outside the shell that sourced the fixture environment.

```sh
playwright-cli -s="$browser_session" close
go run ./testutil/gxfixture stop draft-history
go run ./testutil/gxfixture stop next-prompt
go run ./testutil/gxfixture stop bg-progress
go run ./testutil/gxfixture stop option-preview
```
