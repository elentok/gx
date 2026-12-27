# Presentations: create and view

## Problem Statement

A Person wants slides about something they are working on: a chat, a piece of code, or a topic
outside any repo. Today the Agent can only write a one-off HTML file. Each file looks different, it
is hard to find again, and gx web does not know about it.

## Solution

The Person asks an Agent for a presentation in any chat, with Claude or Codex, and gets a link to
it. The presentation is saved as data: slides built from seven fixed components. gx decides how
they look, so every presentation shares one style.

gx web gets a Presentations page with a text filter, and a read-only view of one presentation with
slide buttons, keys and full screen. The Person asks for a change in a chat and sees it after a
reload.

This also tests the Initiative's assumption A1: a small set of components is enough for good,
consistent slides.

## User Stories

1. As a Person, I want to ask for a presentation in any chat and get a link to it, so that I do not
   have to learn a tool.
2. As a Person, I want the Agent to ask only about what is missing and to show me an outline before
   it writes, and to skip both when I say "just make it", so that I steer the content with little
   effort.
3. As a Person, I want the Agent to follow good slide rules, so that the slides are short, clear and
   consistent.
4. As an Agent, I want saving to refuse a broken presentation and tell me what and where, and to
   warn me about crowded slides, so that the Person never gets a broken result.
5. As an Agent, I want a diagram that cannot be drawn to be refused on save, so that I fix it before
   the Person sees it.
6. As a Person, I want a presentation to show my images, so that I can show real screens.
7. As a Person, I want to ask for a change in the same chat or a new one and see it after a reload,
   without another chat's change being lost, so that I can improve a presentation.
8. As a Person, I want each presentation to belong to a project, or to `scratch`, so that I know
   where it came from.
9. As a Person using Codex, I want a Codex chat to create and change presentations like a Claude
   chat, so that my choice of harness does not matter.
10. As a Person, I want every version saved while the gx server runs kept in git history, so that I
    can get an earlier one back.
11. As a Person, I want a push remote setting for presentations in web Settings, so that I can back
    them up.
12. As a Person, I want a Presentations page in the sidebar with a card for each presentation, so
    that I can find one by looking.
13. As a Person, I want a text filter over titles, projects and slide text, so that I can find one
    by what it says.
14. As a Person, I want clear empty, no match and load failure states, so that I know what to do
    next.
15. As a Person, I want to load more cards when I have many presentations, so that I can reach the
    old ones.
16. As a Person, I want to view a slide in one fixed look, so that all presentations look the same.
17. As a Person, I want gx to fit the text to the slide, so that nothing is cut off and a short
    slide does not look empty.
18. As a Person, I want to move between slides with buttons and with h, l, left and right, and to
    stay on my slide after a reload, so that I can present and review.
19. As a Person, I want full screen, also on an iPhone, so that I can present the slides.
20. As a Person on a phone, I want to swipe between slides, so that I can read a presentation
    without keys.
21. As a Person, I want a clear note when a presentation or a part of it cannot be shown, so that I
    can ask an Agent to fix it.

## Slices

- `presentations-create-and-view-impl-1`: Save presentations (stories 4, 5, 8 to 11).
- `presentations-create-and-view-impl-2`: Find and view presentations (stories 1 to 3, 6, 7, 12 to 21).

## Implementation Decisions

### Docs repo

- The path is `<data dir>/docs`, beside the default ticket store. It has no setting.
- Layout: `<project folder>/<presentation>/slides.json` and `<project folder>/<presentation>/images/`.
- The server makes it a git repo on start and runs a second store commit loop on it. Only the server
  commits. The ticket store's commit debounce setting covers both loops.
- A new setting `docs-store.push-remote`, empty by default, applies with no restart. When set, gx
  pushes `HEAD` to it after each commit. A failed push is only logged. gx never pulls.
- Web Settings shows it under System, in a new section "Docs store", group "Git sync", with the label
  "Push remote" and the description "A git remote the docs repo is pushed to after each commit.
  Empty means no push."
- `slides.json` is written atomically, so a crash never leaves half a file. Writes of one
  presentation run one at a time, under a lock kept in gx's lock folder, outside the docs repo.

### Slide format

One presentation is one JSON file. The shape, from the design prototype's sample:

```json
{
  "version": 1,
  "title": "How gx builds an epic",
  "slides": [
    { "id": "s7k2qd", "layout": "opening", "title": "How gx builds an epic",
      "subtitle": "From one idea to merged code" },
    { "id": "m4x9ab", "layout": "content", "title": "When an Agent has a question",
      "columns": [
        [{ "id": "p1c8ze", "type": "list", "items": ["The ticket **pauses**", "Run `gx check`"] }],
        [{ "id": "w3n5rt", "type": "diagram", "source": "flowchart TD\n  A --> B" }]
      ] }
  ]
}
```

- The project is the folder, so it is not a field. `title` names the presentation.
- `opening`: `title`, optional `subtitle`, no footer. It may appear anywhere.
- `content`: `title` and `columns`. 1 or 2 columns, each with 1 or more components, top to bottom.
- The title component is the slide's `title` field. It is not placed in a column.

| type | fields | limits |
| --- | --- | --- |
| `text` | `text`, optional `lead` (larger first paragraph) | one paragraph each |
| `list` | `items`, optional `ordered` | at least 1 item, no nested lists |
| `cards` | `cards`: `title`, `text` | 1 to 3 cards |
| `table` | `head`, `rows` | 2 to 5 columns, at least 1 row, each row as long as `head` |
| `diagram` | `source` (Mermaid) | |
| `image` | `src`, `alt`, optional `caption` | `alt` is required |

- `**bold**`, `` `code` `` and `[label](https://...)` work in `text`, `lead`, list items, card text
  and table cells. A backslash escapes a marker. Every other string is plain. Any other Markdown
  shows as written.
- Links are `http` or `https` only and open in a new tab.
- Every slide and component has an `id`: 1 to 40 characters of `a-z`, `0-9` and `-`, unique in the
  presentation. gx fills a missing one with 6 random characters. The Agent keeps ids on a change.
  List items, cards and rows have no id.
- `image.src` is the name that `add-image` printed. No web address, `data:` value or path.
- Images are PNG, JPEG, GIF or WebP up to 20 MB, checked by the same rules as Prompt images.

### Checks on save

`create` and `save` run every check before they write anything.

Refused, with what is wrong and where:

- not JSON, an unknown `version`, an unknown field or `type`, a missing or empty required field;
- no slides;
- a broken arrangement or component limit;
- a duplicate or badly formed `id`;
- a link that is not `http` or `https`;
- an image `src` that `add-image` did not name, or whose file is missing, of another type or too
  large;
- a Mermaid diagram that cannot be drawn.

Saved, with a warning:

- a slide with more than 100 words;
- cards or a table in a two-column slide;
- the diagram checker itself failed.

The words of a slide are the space-separated words of the text it shows: title, subtitle, text,
lead, list items, card titles and text, table cells and image captions. Diagram source and `alt` do
not count.

### Diagram check

- gx draws every diagram once inside the gx program, with Pele's global bundle in the pure Go
  JavaScript engine `goja`. No browser, Node or running server is needed.
- The draw options match the view's: natural size, and no automatic change of direction.
- A thrown `PeleError` means the diagram cannot be drawn. The message names the slide, the component
  and Pele's own message.
- Any other failure (a crash, another error, a draw that takes more than 30 seconds) is a fault of
  the checker: the save goes through with a warning.
- The bundle is a copy inside the gx source, of the same Pele version the web uses. A test fails
  when the versions differ.
- A test draws each diagram type Pele supports through the checker.

### Commands

A presentation address is `project:name`. The name follows the name rules of an epic, and also may
not start with a dot. A bare name belongs to the project of the current folder.

| command | what it does |
| --- | --- |
| `gx presentations create <project:name> <file>` | saves a new presentation from a JSON file |
| `gx presentations show <project:name>` | prints the JSON and its revision |
| `gx presentations save <project:name> <file> --base <revision>` | replaces the whole `slides.json` |
| `gx presentations add-image <project:name> <image>` | copies an image in and prints the file name gx picked |
| `gx presentations list` | lists presentations with their titles |

- They read and write the files directly. They work with the server down.
- `create` refuses a name that already has a presentation. An unknown project is refused.
- `save` refuses when the presentation changed after the revision in `--base`, or does not exist. The
  message tells the Agent to read it again. The revision changes with every change of the file.
- `show` prints the file as it is, also when it breaks a rule, so an Agent can repair it.
- `add-image` refuses a presentation that does not exist. The order is: `create`, `add-image`, then
  `save` the slide that uses the file.
- `list` leaves out the presentations of a removed project.
- After each write the command tells a running server, which commits at once. With the server down,
  the writes made meanwhile land in one commit on the next start.
- `create` and `save` print the full page link, built from the server's web address, with the name
  percent-encoded. With the server down or the web UI off, they print the address only.
- A refusal exits non-zero. The output format, message wording and commit messages are the
  implementer's choice.

### Codex access

Every Codex launch by gx that writes gets the docs folder as a writable root, created before the
launch: chats, loop agents and the conflict resolver. The repo's `.git` is not added, because only
the server commits. A session launched before the upgrade needs a restart.

Claude needs no new setting.

### Server reads

- The server reads the docs folder on each request. It has no watch, index or event for
  presentations.
- A list read: the matching presentations, newest first by the time of the last change of
  `slides.json`, with a limit, a search text and the total of matches. Each row has the address, the
  project, the title, the slide count, the time and the first slide. It loads 50 by default.
- A detail read: one presentation by address.
- An image route takes the address and the file name and serves only a file that gx named, inside
  that presentation's `images` folder. It is web-only, as other routes that stream a file to the
  browser are. The check of the existing hosted-files route does not change.
- A route that the write commands call, which commits the docs repo.
- Each JSON route has a `gx server` verb with `--json`, as every server route does:
  `gx server presentations list`, `show` and `changed`.
- An address whose project is unknown or removed, or whose presentation does not exist, is "not
  found". No part of a request becomes a path without passing the project and name rules.

### Presentations page

- "Presentations" is in the sidebar's Epics menu, under One-offs. The route is `#/presentations`.
- The header says "Presentations" and "N presentations" ("1 presentation"), where N is the number of
  matches, by the same rule as One-offs: the last answer stays while the next one loads, and there is
  no count before the first answer.
- A grid of cards. Each card has the first slide, the title, and "project · N slides · time". The
  time reads like "2h ago", "yesterday", "3d ago", "2w ago". A link inside a card's slide is drawn as
  plain text, because the card is the link.
- The newest change is first. It shows 50, then "Show 50 more".
- The filter box is "Filter presentations". It matches the title, the project name and the words on
  the slides (the same words the 100-word warning counts), without regard to case. It is kept in the
  URL.
- No presentations: "No presentations yet." and "Ask an Agent in any chat to make one."
- No match: "No presentations match." with "Clear filter".
- Load failure: "Could not load the presentations" with "Retry". Loading uses the app's spinner,
  "Loading presentations".
- A presentation whose file cannot be read has a card with the folder name, "This presentation
  cannot be shown" in place of the slide, and "project · time". The filter matches its folder name
  and project. One bad file never fails the list.
- The page is cached like other list pages.

### View

- The route is `#/presentations/<project>:<name>`, with the slide number in the query.
- The header has the title, a "Presentations" link, the project and "changed" plus the time.
- Under the slide: previous, "3 / 11", next, full screen. Tooltips: "Previous slide (left or h)",
  "Next slide (right or l)", "Full screen", "Exit full screen".
- Outside full screen the slide keeps its 16:9 shape, and the slide and its buttons fit the window.
- The slide number is in the URL, so a reload stays on the slide and shows a change. Changing slides
  replaces the history entry. A number past the end opens the last slide. A missing or bad number
  opens the first.
- "This presentation does not exist." with "Back to Presentations" for an address that is not found.
- Load failure: "Could not load the presentation" with "Retry".
- The view marks the slide it shows as `slide-<number>` for mock comparison.

### Keys, Escape and focus

- h and left go back, l and right go forward. They stop at the first and last slide. They are
  ignored while typing in a text box, with a modifier key held, when another part of the page already
  used the key, or while a dialog, menu or the command palette is open.
- Escape on the list page clears the filter when the filter box has focus. With a dialog or menu
  open, Escape closes only that.
- Escape on the view does nothing outside full screen. In full screen it leaves full screen; with a
  dialog open over the overlay, it closes the dialog first. In the browser's own full screen the
  browser takes Escape and leaves full screen.
- "Clear filter" moves focus to the filter box.
- Opening the view moves no focus, and the keys work at once.
- When the focused slide arrow becomes disabled, focus moves to the other arrow.
- Entering full screen puts focus on "Exit full screen". Leaving puts it back on "Full screen".
- Previous is off on the first slide and next on the last. The "1 / 11" counter beside them says
  why.

### Full screen and phone

- Full screen is an overlay that fills the window, over the app. Where the browser has full screen
  for the page, gx also asks for it, so dialogs still show over the overlay. An iPhone gets the
  overlay only.
- Leaving full screen by the button, Escape, the browser's own exit or a page change closes both.
- A reload does not restore full screen.
- The buttons sit at the bottom, over the slide, and hide after 3 seconds without pointer movement.
  Pointer movement or a tap shows them. Keys that change slides do not. They stay visible while one
  of them has visible keyboard focus.
- On a touch screen a horizontal swipe changes the slide: left for next, right for previous. The
  slide surface stops the sidebar swipe.

### Slide look

In pixels on a 1280x720 canvas that is scaled to its box:

- Colors are gx's dark theme values. There is no light version and no setting.
- Fonts: Saira Condensed for titles, Saira for the rest, also inside diagrams. The font loads before
  text is measured or a diagram is drawn.
- Content slide: padding 56 top, 72 sides, 32 bottom. Title 56px on top, content under it, then a
  footer with the presentation title on the left and "2 / 11" on the right, 18px.
- Opening slide: title 104px, subtitle 34px, left aligned, centered vertically, no footer.
- Text 30px, lead 38px in the full text color. List 30px with blue square bullets, or blue numbers.
- Cards: raised boxes side by side, equal widths, radius 12, title 36px, text 26px.
- Table: 28px, header 22px, first column stronger, thin lines between rows.
- Diagram: centered, fills its box, never more than twice its natural size. Its background is the
  slide color.
- Image: fits its box without cropping, thin border, radius 12, optional caption 22px.
- Two columns: gap 56, both start at the top. With an image or diagram in one column, the widths are
  5 to 6 and it takes the wider one. With none or both, they are equal.
- Too much content: gx lowers the size of the content in small steps until it all fits. There is no
  lower limit, so nothing is cut off.
- Long titles: a content slide's title keeps its size unless it alone takes more than a third of the
  slide height. Then gx lowers it until it takes a third at most. An opening slide lowers its title
  and subtitle together until both fit, 56px from the top and bottom and 72px from the sides.
- Little content: on a content slide with no diagram or image, where every column fills less than
  65% of its height, gx raises the content size in small steps, up to 1.4 times, until a column
  passes 65%.
- The sizes are worked out on the canvas, so a slide looks the same in a card, in the view and in
  full screen.
- Slide components take JSON and draw it. They use no router, store or server call, so a later
  one-file export can reuse them. They add no slide library.

### Parts that cannot be shown

The view reads more loosely than the save checks, so a hand-edited file still shows what it can.

- A missing image shows "This image is missing" in its place.
- An unknown component, or one whose own fields are broken, shows "gx cannot show this part".
- A diagram that cannot be drawn shows "This diagram cannot be drawn".
- The title and the other parts are drawn as usual. Unknown fields are ignored, and a component over
  its limit is drawn as it is.
- A link that is not `http` or `https` is drawn as plain text.
- The whole presentation cannot be shown when the file is not JSON, has an unknown `version`, has no
  slides, or has a slide with a broken arrangement (unknown layout, no title, not 1 or 2 columns).
  The view then says "This presentation cannot be shown", the reason, and "Back to Presentations".
- The reason is one sentence for the first problem found: "The file is not valid JSON.", "The file
  has a version gx does not know.", "The file has no slides.", "Slide 3 has no title.", "Slide 3 has
  an unknown layout." or "Slide 3 needs 1 or 2 columns.", with the number of that slide.

### gx-presentation skill

- A new skill `gx-presentation` in gx's skill bundle, so Claude and Codex get it. A model may invoke
  it.
- It applies when the Person asks for a presentation, slides or a slide deck. It does not when they
  ask for a .pptx or standalone HTML file, or name another slide skill. When it applies, the Agent
  loads no second slide skill.
- Questions: only about what is missing or unclear, such as the topic, the audience or the talk
  length. None when nothing is missing. Usually one round, a second only for a new gap.
- Outline: one line per slide with its title and what is on it, inside the OK card. The Agent waits.
  After requested changes it shows it again.
- Questions and the OK are question cards. The skill holds its own short rules and a copy of the card
  format. It does not load `gx-grilling`.
- "Just make it", or words that mean the same, skips questions and outline. The Agent says what it
  picked.
- When nobody can answer in the chat, the Agent follows that session's rules for questions.
- Project: the one the Person names, else the project of the chat's folder. Outside any project, or
  not about a repo: `scratch`. A used name: pick another.
- It writes the slides, saves them, fixes every error and warning, and replies with the page link, the
  title, the number of slides and any warning left. It sends the page link, not a file link. It does
  not look at the drawn slides.
- A change request is applied directly, with no new outline, and the Agent asks only when it is
  unclear. In a new chat it takes the address from a pasted link, or finds it with
  `gx presentations list`, and asks when more than one fits.
- Good slide rules: those under "Instructions for the Agent" in the good-slides research (branch
  `research/presentations-good-slides`), without rule 18 (check the drawn slide) and rule 20 (time a
  full run), which the Agent cannot do. Plus: a diagram with many steps gets its own one-column
  slide; `lead` is only an opening line above other content; pictures are generated only on request;
  no notes file is written unless asked. The draft to start from is the prototype skill on branch
  `prototype/presentations-agent-slides`.

## Self-decided design questions

- **Which failure state does the view have?** "Could not load the presentation" with "Retry". It
  matches the list page.
- **What does a slide number past the end do?** Opens the last slide. The Person lands near where
  they were after slides were removed.
- **Can a crash leave half a file?** No, saves are atomic. It prevents data loss.
- **What happens to a removed project's presentations?** Hidden, and the view link shows "This
  presentation does not exist." Tickets behave the same way.
- **What does a card show for an unreadable file?** The folder name and "This presentation cannot be
  shown", so it does not vanish.
- **Where does focus go after full screen, and do page keys work in the filter?** Back to the full
  screen button; keys are ignored while typing. This is normal keyboard behaviour.
- **Does a link in a chat open inside the app?** No, it opens as any full link does. It is left out.
- **Which server verbs come with the routes?** `gx server presentations list`, `show` and `changed`.
  The project rule is that every server route has a verb, and a test enforces it.
- **Where is the push remote in Settings?** A "Docs store" section with a "Git sync" group and the
  label "Push remote", the same shape as the ticket store's.
- **How is full screen built?** One overlay everywhere, plus the browser's full screen on the whole
  page where it exists. It is less code than two paths, and dialogs stay visible.
- **How long before the full screen buttons hide, and what shows them?** 3 seconds; pointer movement
  or a tap, not slide keys, so keys do not flash buttons during a talk.
- **Is there a smallest text size?** No. A limit would cut content off.
- **What counts as a word, and what does the filter search?** The text a slide shows, without
  diagram source and `alt`. One rule serves both.
- **Which `image.src` is valid?** Only a name that `add-image` gave. The image route serves no other,
  so another name would show as missing.
- **May a presentation name start with a dot?** No. A name like `.git` would hide the files from git.
- **When is a name used?** When its folder holds a `slides.json`.
- **How long may a diagram check take?** 30 seconds, then it counts as a checker fault, so a save
  never hangs.
- **How does gx tell a diagram mistake from a checker fault?** A thrown `PeleError` is a mistake;
  anything else is a fault. A probe showed `PeleError` for an unknown type, an empty source and
  syntax errors.
- **How strict is the view with a hand-edited file?** It draws what it can and marks the rest. Only a
  file with no usable slide list is refused whole.
- **Do changing slides add history entries?** No, so Back leaves the view in one step.
- **Which test tooling is new?** Four fixture scenarios. `presentations` seeds the sample
  presentations, including one with a broken diagram. `presentations-damaged` adds an unreadable
  file. `presentations-tour` seeds two short presentations, one with a missing image and one with an
  unknown component. `presentations-many` seeds more than 50.
- **How many new e2e flows?** One, listed under New e2e flows.

## Testing Decisions

A good test checks what a Person or Agent can see: command output and exit codes, route answers,
files and commits, and what a page shows. It does not check internal calls.

Seams, all existing:

- **The `gx presentations` commands, run in process on a temp data folder.** The highest seam for
  every save rule, warning, revision and image rule. Prior art: the tests of `gx initiatives`.
- **The server's HTTP routes on a test server.** For reads, filtering, the image route, "not found"
  and the commit after a write. Prior art: the One-offs list tests and the store commit loop tests.
- **The web pages with injected fetchers, in vitest.** For page states, filter, keys, URL, focus and
  parts that cannot be shown. The slide components are tested with JSON in. Prior art: the One-offs
  page tests and the route tests.
- **One Playwright flow.** For what needs a real layout and a real browser.

The diagram checker is tested through `create` and `save`, plus one table test over every diagram
type. The Codex writable root is tested where the launch roots are tested today. The skill is tested
by the bundle tests; no test runs a real Agent. Every test keeps the docs folder inside its temp data
folder.

## New e2e flows

New e2e flows: 1

- **Presentation journey.** Scenario `presentations` (new). Open the Presentations page from the
  sidebar menu, filter, open a presentation, move with the keys, reload and stay on the slide, check
  that a full slide shrinks to fit and a short one grows, enter full screen, see the buttons hide,
  and leave with Escape. Vitest cannot cover it: fitting text needs real layout and fonts, and full
  screen needs a real browser.

## Verification

### Chat to link (stories 1 to 3)

Surfaces: the installed `gx-presentation` skill and the `gx presentations` commands. No real Agent
run.

- Run `gx skills install` with a temporary home. `gx-presentation` is present for both Claude and
  Codex, with no setting that stops a model from invoking it.
- Read the installed skill. It holds: the trigger and non-trigger cases; no second slide skill;
  questions only for missing facts; the outline with an OK card; "just make it"; its own card format;
  the project rule with `scratch`; save, fix errors and warnings, reply with the page link; direct
  changes and `gx presentations list`; and the good slide rules, with the many-step diagram, `lead`,
  generated picture and notes file rules.
- On a temporary gx server with web on, `gx presentations create scratch:hello <file>` with a valid
  one-slide file exits 0 and prints a link ending in `#/presentations/scratch:hello`. Opening it shows
  the slide.
- No new flow.

### Save checks (stories 4 to 5)

Surfaces: `gx presentations create` and `save` on a temporary data folder with the server down.

- Each of these exits non-zero, names the problem and place, and writes nothing: not JSON; `version`
  2; an unknown field; an unknown `type`; an empty title; no slides; 3 columns; 4 cards; a 6-column
  table; a row shorter than `head`; a duplicate `id`; an `ftp:` link; an image `src` with no file; the
  diagram source `flowchart TD` followed by the line `A -->`.
- The broken diagram message holds the slide, the component and the line of the mistake.
- A slide of 101 words, and a table in a two-column slide, each save with exit 0 and a warning.
- A valid file with no ids saves, and `gx presentations show` prints an id on every slide and
  component.
- A valid flowchart, sequence and state diagram each save.
- A Go test covers: a checker fault saves with a warning; the two Pele versions match; each Pele
  diagram type draws.

### Images (story 6)

Surfaces: `gx presentations add-image` and `save`, the image route, the view.

- On a temporary gx server, `create demo:pics <file>`, then `add-image demo:pics <png>` prints a file
  name. `save` with that name in `src` and the `--base` from `show` exits 0, and the view shows the
  image.
- `add-image` with a text file, or a file over 20 MB, exits non-zero. `add-image` on a presentation
  that does not exist exits non-zero.
- `save` with a `src` that `add-image` did not give exits non-zero.
- A request to the image route with `..` in the file name answers 404.
- No new flow.

### Changes, projects and history (stories 7 to 8, 10)

Surfaces: `gx presentations show`, `save`, `create` and `list`, the view, the docs repo at
`<data dir>/docs`.

- On a temporary gx server, create `demo:change`, then `show` it. `save` a new title with that
  `--base` exits 0. A second `save` with the same old `--base` exits non-zero, says it changed, and
  leaves the first save in place.
- Reload the view. It shows the new title.
- `git -C <data dir>/docs log --oneline` has one commit for the create and one for the save.
- Stop the server, `save` once more, start the server. The change is committed.
- `create demo:change` again exits non-zero. `create nosuchproject:x` exits non-zero.
- `create scratch:note` exits 0. `list` shows both presentations with their titles.
- Remove the `demo` project. `list` and the Presentations page leave out `demo:change`, and its view
  says "This presentation does not exist." Add the project again. It is back.
- No new flow.

### Codex (story 9)

Surfaces: the writable roots of a Codex launch, and the `gx presentations` commands.

- A Go test checks that a Codex chat launch and a Codex loop launch each list `<data dir>/docs` as a
  writable root, that the folder exists, and that `<data dir>/docs/.git` is not listed.
- The same test covers a conflict resolver launch. The read-only Judge does not get the folder.
- A Claude launch gets no new argument.
- No new flow. No real Agent run.

### Push remote (story 11)

Surfaces: web Settings, `gx server settings-set`, the docs repo.

- On a temporary gx server, Settings shows System, "Docs store", "Git sync", "Push remote", empty.
- Make a bare git repo. `gx server settings-set --set docs-store.push-remote=<path of the bare repo>`
  exits 0 with no restart. `gx presentations create scratch:push <file>`, then the bare repo's log
  shows the commit.
- With a remote that does not exist, `create` still exits 0 and the commit is made locally.
- Run flow "200. Settings page, global journey".
- Compare the Mock states `settings-docs-store`.
- No new flow.

### Presentations page (stories 12 to 15)

Surfaces: the sidebar Epics menu, the page `#/presentations`, `gx server presentations list`.

- With scenario `presentations` (new): the menu has "Presentations" under One-offs. The page shows
  cards newest first, each with its first slide, title and "project · N slides · time". The header
  count matches the cards.
- Type a word that is only in one slide's text, then a project name, then an upper case title. Each
  finds the right cards. The URL holds the text and a reload keeps it. Escape in the box clears it.
- A text with no match shows "No presentations match." and "Clear filter", which clears it and puts
  focus in the box.
- With scenario `ready`: "No presentations yet." and "Ask an Agent in any chat to make one."
- With the list request blocked in the browser: "Could not load the presentations" and "Retry", which
  loads the list once the block is removed.
- Create 51 presentations with `gx presentations create`. 50 cards show, then "Show 50 more" shows the
  rest.
- Write `not json` into one `slides.json`. Its card shows the folder name and "This presentation
  cannot be shown", and the other cards are unchanged.
- `gx server presentations list --json` returns the same rows and total.
- Compare the Mock states `list`, `list-phone`, `filtered`, `no-match`, `none-yet`, `load-failed`,
  `loading`, `show-more`, `card-unreadable` and `menu`.
- Run the new flow "Presentation journey".

### Slide look and fit (stories 16 to 17)

Surfaces: the view at `#/presentations/<project>:<name>`, the cards on `#/presentations`.

- With scenario `presentations` (new), step through the 11-slide sample. Each of the seven components
  shows as in the Mock states `slides-desktop` and `slides-phone`, with the footer title and number.
- The sample's slide of about 205 words shows all its text above the footer, with a smaller content
  size and the same title size.
- A short slide with no diagram or image has larger text than a full one. A slide with a diagram and
  little text keeps the normal size.
- A card, the view and full screen show the same line breaks for one slide.
- Save a presentation with an opening title of 200 characters and a content title of 200 characters.
  Both slides show the whole title and all other text, with nothing outside the slide.
- Run the new flow "Presentation journey".

### Moving between slides (story 18)

Surfaces: the view's buttons, the keys, the URL.

- With scenario `presentations` (new): l and right go forward, h and left go back, the buttons do the
  same, and each tooltip names its keys.
- On the first slide previous is disabled, on the last next is. The keys do nothing past the ends.
- Reload stays on the slide. A slide number past the end opens the last slide. Back leaves the view in
  one step.
- With the command palette open, or typing in a text box, the keys change no slide.
- With the request for the presentation blocked in the browser: "Could not load the presentation" and
  "Retry".
- Compare the Mock states `view`, `view-phone`, `first-slide`, `last-slide` and `view-load-failed`.
- Run the new flow "Presentation journey".

### Full screen and phone (stories 19 to 20)

Surfaces: the view's full screen button, Escape, touch.

- With scenario `presentations` (new): full screen fills the window and focus is on "Exit full
  screen". Keys still move. The buttons hide after 3 seconds and pointer movement brings them back.
  Escape leaves, and focus is on "Full screen". The browser Back button also leaves full screen.
- With the browser's full screen made unavailable, the overlay still fills the window.
- At 390 px wide with touch: a swipe left goes forward, a swipe right goes back and does not open the
  sidebar. A tap shows the hidden buttons.
- Compare the Mock states `full-screen`, `full-screen-idle` and `full-screen-phone`.
- Run the new flow "Presentation journey" for full screen. Swipes are covered in vitest.

### Parts and presentations that cannot be shown (story 21)

Surfaces: the view, the image route.

- With scenario `presentations` (new): the seeded broken diagram shows "This diagram cannot be drawn"
  and the rest of its slide is drawn.
- Edit a `slides.json` by hand. Delete an image file: "This image is missing". Set a `type` to
  `video`: "gx cannot show this part". Set `version` to 2: "This presentation cannot be shown", "The
  file has a version gx does not know." and "Back to Presentations". Set a link to `javascript:`: it
  shows as plain text.
- Write `not json` into the file, then empty `slides`, then remove slide 3's title, set its `layout`
  to `grid` and give it 3 columns, one at a time. Each shows its own reason sentence.
- An address that does not exist shows "This presentation does not exist." and "Back to
  Presentations".
- Compare the Mock states `not-found` and `last-slide` (scenario `presentations`), `view-unreadable`
  (scenario `presentations-damaged`), and `missing-image` and `unknown-part` (scenario
  `presentations-tour`).
- No new flow.

### Mock states

`04-slide-look.html` and `07-page-and-view.html` are replaced by `08-slide-look.html` and
`07-page-and-view-v3.html`. Do not compare them. `07-page-and-view-v3.html` looks the same as
`07-page-and-view-v2.html`, with the real page addresses and the scenarios below.

The automatic mock check can only open an address and click. It does not cover `loading`,
`load-failed`, `view-load-failed`, `full-screen-idle`, `slides-desktop` or `slides-phone`. Vitest
covers the first four states, and the two slide states are compared by eye.

The `presentations`, `presentations-damaged`, `presentations-tour` and `presentations-many` scenarios
are new. Each copies its slides, names, projects and ages from
`webui/src/presentations-prototype/data.ts` on branch `prototype/presentations-page-view`, and has the
`demo:ready-epic` sidebar row.

- `presentations`: `gx:epic` (the 11-slide "How gx builds an epic"), `gx:queue`, `pele:release` (slide
  4 has a broken diagram), `scratch:garden`, `dotfiles:onboarding`.
- `presentations-damaged`: the same five, plus `gx:q3-roadmap`, 4 days old, whose slide 3 has no
  title.
- `presentations-tour`: `gx:missing-image` (slide 2 names an image with no file) and `gx:unknown-part`
  (slide 2 has a component of an unknown type).
- `presentations-many`: the five, plus 58 older presentations, 63 in all.

"Open" below means the address `#/presentations`, or `#/presentations/<name>` with the slide number in
the query.

**Mock states**

- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `list`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, filters, list. Reach: open the list.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `view`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, controls. Reach: open `gx:epic` at slide 9.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `list-phone`, 390, `presentations`: header, filters, list. Reach: open the list.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `view-phone`, 390, `presentations`: header, controls. Reach: open `gx:epic` at slide 3.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `first-slide`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, controls. Reach: open `gx:epic` at slide 1.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `last-slide`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, controls. Reach: open `pele:release` at slide 4.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `full-screen`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, full-screen, controls. Reach: open `gx:epic` at slide 6, click "Full screen".
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `full-screen-phone`, 390, `presentations`: full-screen, controls. Reach: open `gx:epic` at slide 6, tap "Full screen".
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `filtered`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, filters, list. Reach: open the list, type "queue". All five samples match.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `no-match`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, filters. Reach: open the list, type "zebra".
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `none-yet`, 1280, `ready`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, filters. Reach: open the list.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `load-failed`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, filters. Reach: block the list request in the browser, open the list.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `not-found`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, missing. Reach: open `gx:nothing`.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `menu`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, filters, list, menu. Reach: open the list, click the Epics menu button at the bottom of the sidebar.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `loading`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, filters, loading. Reach: hold the list request unanswered in the browser, open the list.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `show-more`, 1280, `presentations-many`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, filters, list, show-more. Reach: open the list, scroll to the bottom. The mock draws only the first five cards, so `list` differs in length.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `full-screen-idle`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, full-screen. Reach: open `gx:epic` at slide 6, click "Full screen", wait 3 seconds without moving the pointer.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `view-load-failed`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, load-failed. Reach: block the detail request in the browser, open `gx:epic`.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `card-unreadable`, 1280, `presentations-damaged`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, filters, list, unreadable-card. Reach: open the list.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `view-unreadable`, 1280, `presentations-damaged`: sidebar, nav-buttons, row-demo-ready-epic, tray, unreadable. Reach: open `gx:q3-roadmap`.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `missing-image`, 1280, `presentations-tour`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, missing-image, controls. Reach: open `gx:missing-image` at slide 2.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `unknown-part`, 1280, `presentations-tour`: sidebar, nav-buttons, row-demo-ready-epic, tray, header, unknown-part, controls. Reach: open `gx:unknown-part` at slide 2.
- `$(gx tickets root)/presentations-create-and-view/mocks/07-page-and-view-v3.html`, `settings-docs-store`, 1280, `presentations`: sidebar, nav-buttons, row-demo-ready-epic, tray, settings-nav, scope-picker, search, page, title-row-docs-store.push-remote. Reach: open Settings, expand System, click "Docs store".
- `$(gx tickets root)/presentations-create-and-view/mocks/08-slide-look.html`, `slides-desktop`, 1280, `presentations`: slide-1, slide-2, slide-3, slide-4, slide-5, slide-6, slide-7, slide-8, slide-9, slide-10, slide-11. Reach: open `gx:epic`, press l and compare each slide.
- `$(gx tickets root)/presentations-create-and-view/mocks/08-slide-look.html`, `slides-phone`, 390, `presentations`: slide-1, slide-2, slide-3, slide-4, slide-5, slide-6, slide-7, slide-8, slide-9, slide-10, slide-11. Reach: open `gx:epic`, tap next and compare each slide.

## Out of Scope

- Chat beside the slides and live updates: the Initiative's Change by chat Milestone.
- Editing text, reordering and deleting slides by hand: the Change by hand Milestone.
- Export as one HTML file: the Share Milestone.
- A "New presentation" button: the New presentation button Milestone.
- Animations: the Animations Milestone.
- Charts as a component: they come later.
- Audience targeting: deferred, not placed in a Milestone.

### Left out

- Speaker notes and a presenter view.
- Renaming or deleting a presentation from the Presentations page.
- A choice of themes.
- A project drop-down filter, a copy link button and other slide keys (space, page up and down, f).
- The Agent looking at the drawn slides before it answers, and a "needs you" mark on a chat that waits
  on a presentation question.
- Opening a presentation link from a chat inside the app.
- A `gx server status` warning when the docs repo has no push remote.
- Undo of a change in the web.
- A writable root for a Codex that gx did not launch. It behaves as for ticket writes.
- Alt text for diagrams. Only images need `alt`.
- A screen reader announcement when the slide changes.
- With the server down, several saves of one presentation land in git as one commit.
- Images that no slide uses any more stay in the `images` folder.
- After the docs repo is cloned or restored, the "newest first" order is lost.
- A link inside a diagram (`click`) is not covered by the link rules.

## Further Notes

- Later Milestones build on the format: a new optional field needs no new `version`; a breaking change
  raises it and decides how older files are read.
- The mock has no phone version of the loading, show more, failure and damaged states.
