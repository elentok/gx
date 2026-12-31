# Inline pictures in conversations

## Problem Statement

Agents name image files in their replies: screenshots, diagrams, mockups. In the web UI each one is only a file
link. To see it, the Person hovers over the link or opens the file viewer, one file at a time. On a phone there is
no hover at all. Comparing several pictures, or reading a reply together with what it describes, is slow.

## Solution

Every image file an agent's reply names, and gx can find, shows as a picture in the chat, right under the text
that names it. A press opens the full-screen image viewer with zoom and pan, the same one used for attached
images. This works on the Agents page, the Design page, the subagent page and the closed chat page.

An **inline picture** is such a picture. A **reply** is one agent text message in a chat.

## User Stories

1. As a gx user, I want every image file an agent's reply names to show as a picture under the paragraph, list,
   table, heading or blockquote that names it, so that I see it where the agent talks about it.
2. As a gx user, I want a Markdown image with a local path to show as a file link plus a picture, so that it works
   like any other named file.
3. As a gx user, I want several pictures from one block to sit side by side, wrap and all show uncropped, so that
   I can compare them.
4. As a gx user, I want see-through pictures on a white background, so that dark lines stay readable on the dark
   page.
5. As a gx user, I want one picture per file in a reply, so that a file named twice does not repeat.
6. As a gx user, I want a Markdown image from another website to be a link, so that opening a chat loads nothing
   from that website.
7. As a gx user, I want a file that gx cannot find to show nothing extra, and a found file that cannot be shown to
   say so, so that the chat has no broken images.
8. As a gx user, I want to press a picture and see it full screen with zoom and pan, and step through the reply's
   other pictures, so that I can look closely.
9. As a keyboard user, I want each picture to be a labelled button, and focus to return to it when the viewer
   closes, so that I can use pictures without a mouse.
10. As a gx user, I want pictures to load only when I am near them, with a loading box, and not to flicker while
    the chat grows, so that long chats stay light and calm.
11. As a gx user, I want the text I am reading to stay in place when a picture above it loads, and a chat at its
    newest line to stay there, so that pictures never move me.
12. As a gx user, I want a subagent's final report to show its pictures and link its file names, so that the
    screenshots it mentions are as easy to see as in a reply.
13. As a gx user, I want closed chats to show pictures and file links, so that an old conversation reads like an
    open one.
14. As a gx user, I want relative paths in a closed chat to be found in the folder the chat last ran in, so that
    its pictures show.

## Implementation Decisions

### What a reply is

- A reply is an agent text message. Command output, tool call lines, the Person's messages, the subagent page's
  "Prompt from the parent agent" box, and injected or agent-to-agent messages are not replies and get no pictures.
- Question blocks are already taken out of reply text before it reaches the web, so question cards get no
  pictures.
- The subagent's handback report is a reply too (see "Subagent report box").
- Pictures work the same for every harness that has a chat.

### Where pictures are turned on

- The chat message asks the shared Markdown renderer for pictures and for the remote-image rule. Every other user
  of that renderer (tickets, epics, maps, question cards, hover cards, the file viewer, cards at the end of a
  chat) stays as it is.
- Pictures use the existing file lookup and the existing raw file route. There is no new server route.

### What names a file

- A plain path, a path in inline code, a Markdown link, a Markdown image with a local path, and a full gx viewer
  link, written as a link or as a Markdown image. A `:line` suffix does not matter.
- A path inside a fenced or indented code block names nothing. The subagent report box is plain text and skips
  only triple-backtick fences (see "Subagent report box").
- A link or an image with a `//host` address counts as another website, unless it is this gx server's own viewer
  link.
- A Markdown image that uses this gx server's own raw file address (`/v1/files/...`) is not another website. It
  keeps loading as it does today.
- A local Markdown image goes through the same lookup as a path, so relative and `~/` paths work. In the text it
  becomes a file link with the alt text, or the file name when there is none. When the file is not found, the alt
  text stays as plain text, or the path as written when there is no alt text.
- A local Markdown image inside a link keeps the link's target, shows its alt text (or the file name), and gets
  its picture under the block.
- A Markdown image from another website becomes a link that opens in a new tab, showing the alt text, or the
  address when there is none. Inside a link it shows its alt text in that link.

### Which files show

- A found file of gx's `image` or `svg` kind: PNG, JPEG, GIF, WebP, AVIF, BMP, ICO and SVG. SVG is always drawn
  as an image element, so its scripts never run. There is no size limit.
- Two names are the same file when the lookup returns the same path. A reply shows one picture per file, under the
  first block that names it. A later reply shows it again.
- A file that is gone or that gx does not serve gets no picture and no box. A file that appears later gets its
  picture when the chat asks again, which happens on a new message.
- A failed lookup (for example while the server restarts) leaves plain text, as file links do. Reopening the page
  recovers.
- A picture shows what is on disk when it loads.

### Placement and sizes

- Pictures sit under the top-level block that names them. A list gets one group after the whole list.
- No frame and no file name. The file link in the text stays and carries the name.
- One picture in a block: at most 480 px wide and 320 px high. Several: at most 200 px high on desktop and 104 px
  on a phone. "Several" counts the image files found for that block. A picture is never wider than the chat,
  never enlarged and never cropped. All pictures show; there is no "+N" tile.
- A tiny or very flat picture, or one that states no size of its own, sits centred in a grey box of at least
  44 by 44 px.
- A see-through picture has a white background in the chat, in the viewer and in the viewer's thumbnail strip.
  Other users of the viewer keep their look.
- Each picture and box carries a mock part name built from its file name, unique on the page, as the approved mock
  names them.

### Loading and failure

- A picture loads only when it is on or near the screen. Its image source is set only after the file has loaded
  off the page, so a saved page never waits on a request that never ends.
- Loading: a raised-surface box with the spinner, 320 by 200 px for one picture. For several, each is 160 px wide
  and as high as the row.
- A found picture that cannot be shown: a dashed box, 44 px high, with an image icon and the text "No preview of
  <file name>". It is not a button and it stays until the page is reopened. When the server answers 404, the file
  link also dims, as on the hover card.
- A chat update does not reload or remount a picture that is already shown.

### Viewer

- The existing image viewer, read-only, with the file name in the top bar.
- It steps through the pictures of one reply, in the order they appear. Pictures that failed are skipped, and the
  position count leaves them out. A picture not yet loaded is included and loads in the viewer.
- A picture that states no size of its own fits the screen.
- The viewer belongs to its reply, as the attached-image viewer belongs to its message: when the message leaves
  the page (a new conversation, the Design page's Questions view, or the message dropping out of the shown
  window), the viewer closes.

### Keyboard, focus and Escape

- Each picture is a button in the normal Tab order, at its place in the reply, labelled like an attached image:
  "Image 2 of 5", counted as in the viewer. Enter, Space and a press open the viewer.
- Closing the viewer, with Close or Escape, returns focus to the pressed picture, on every browser, including ones
  that do not focus a button on click.
- Escape with the viewer or the phone file sheet open closes only that layer. On the closed chat page, Escape with
  a file hover card open closes the card and stays on the page. With nothing open, Escape on the closed chat page
  goes back to the list, as it does without pictures.

### Scroll

- A reader at the newest line stays there.
- gx never writes the scroll position while the reader is scrolling. A picture size change above the reader
  (the loading box appearing, the picture or the failure box replacing it) is applied when the chat is still, and
  the reader's text stays in place.
- The result is the same on browsers with and without scroll anchoring: the shift is corrected exactly once.

### File link hover card

The closed hover card of a file link mounts its content only when it opens. Without this, every named image loads
at once through the hidden card.

### Subagent report box

- The "Result handed back to the parent" box shows the handback report's pictures inside the box, under its text,
  at the same sizes as in a reply. File names in it become file links. The rest of the text stays plain, not
  Markdown.
- Paths are found as in the Person's message text, which skips only triple-backtick fences. One picture per file,
  and the viewer steps through the report's pictures.
- When the box only repeats the last chat message (Codex, or a subagent with no handback report, and the "Last
  message of the stopped subagent" box), nothing is added to it, because the message already has the pictures and
  links.
- The server tells the page whether the result is a handback report. The page does not guess it.

### Closed chats

- The closed chat page gets file links as open chats do, in agents' replies and in the Person's messages, plus the
  pictures in replies.
- The server sends the folder of the chat's last-used conversation with the closed chat's data. Relative paths
  resolve against it. When that conversation has no folder, or the folder is gone or outside the folders gx serves,
  only absolute paths, `~/` paths and full gx viewer links are found. gx does not fall back to an older
  conversation's folder.

## Testing Decisions

- A good test checks what the Person sees: which pictures, links and boxes are on the page, what the viewer shows,
  and where focus and the text end up. It does not check how blocks are matched to pictures.
- Seam 1, the chat messages component rendered with a stub file resolver. It is the highest web seam shared by all
  four pages, so it covers naming forms, placement, dedupe, remote images, loading and failure, the viewer list,
  labels and focus return. Prior art: the chat link and chat window tests.
- Seam 2, the closed chat page and subagent page component tests, for what only those pages add: the file link
  provider, the folder base and the report box.
- Seam 3, Go server tests of the chat reads: the closed chat data carries the last-used folder, and the subagent
  page marks a handback report. Prior art: the subagent page tests. A server test is the only place these values
  are decided.
- The scroll rules also get unit tests beside the follow-scroll tests.
- One Playwright flow covers what needs a real browser.
- The first build ticket adds the fixture scenario `inline-images`, starting from the prototype branch
  `prototype/inline-images-01`. Its default shape keeps the prototype's four chats unchanged, because the mock
  states show them. A second shape, `cases`, holds everything else.

## New e2e flows

New e2e flows: 1

1. **Inline pictures in a chat.** Scenario `inline-images`: a named picture shows; Tab and Enter open the viewer
   and Escape returns focus to the picture; a picture far above is not requested until it is scrolled near; a
   reader scrolled up keeps the same text in place when a held picture above loads; a reader at the newest line
   stays there. Vitest cannot cover it: jsdom has no layout, scroll position, near-screen loading or real Tab
   order.

## Verification

### Which files and names show (stories 1, 2, 5, 6, 7)

- Surfaces: the Agents page, the Design page and a ticket page of the web UI.
- New scenario to write: `inline-images` shape `cases`, with a ticket whose text names one of the image files, and
  an Agents chat and a Design chat whose replies hold:
  a plain path, an inline-code path, a Markdown link, a full gx viewer link and a `:line` suffix to image files; a
  path in a heading, table, blockquote and list; a local Markdown image (relative, `~/`, missing, inside a link);
  a remote Markdown image with and without alt text; a `//host` link; one file named twice, then again in a later
  reply; a path in a code block; a missing file; a broken image file; a Person message naming an image; a tool call
  naming one.
- Flows: 204 (file links and hover cards), and the new flow "Inline pictures in a chat".
- Check: each naming form shows one picture under its block; the same file shows once per reply and again in the
  later one; local images are file links with pictures, a missing one is its alt text; remote images and `//host`
  links open in a new tab and the browser makes no request to that host; the code block, missing file, Person
  message and tool call add no picture; the broken file shows "No preview of <file name>"; a ticket page that
  names the same image shows no picture.

### Layout and look (stories 3, 4)

- Surfaces: the Agents page at 1280 px and 390 px.
- New scenario to write: `inline-images`, default shape.
- Flows: no catalog flow; the Mock states named here are the check.
- Check the Mock states `several-pictures-1280`, `several-pictures-390`, `odd-shapes-1280`, `odd-shapes-390`,
  `viewer-see-through-1280` and `viewer-see-through-390`.

### Viewer, keyboard and focus (stories 8, 9)

- Surfaces: the Agents page, at 1280 px and 390 px.
- New scenario to write: `inline-images`, default shape and shape `cases` (a reply with a broken image among good
  ones).
- Flows: 267 (viewer zoom), 189 (attached images and their viewer), and the new flow "Inline pictures in a chat".
- Check: Tab reaches each picture, labelled "Image N of M"; Enter and a click open the viewer with the file name
  and "read only"; arrows step through that reply only and skip the broken one; zoom and pan work; Escape and
  Close return focus to the pressed picture.

### Loading and scroll (stories 10, 11)

- Surfaces: the Agents page, at 1280 px and 390 px.
- New scenario to write: `inline-images` shape `cases`, with a long chat that has images far above its newest
  line.
- Flows: the new flow "Inline pictures in a chat".
- Check: an image far off screen is not requested; a held image shows the spinner box; a new message does not
  reload shown pictures; at the newest line the chat stays there as pictures load; scrolled up, the text on screen
  does not move when a picture above loads; nothing moves the scroll position during a scroll.

### Subagent report box (story 12)

- Surfaces: the subagent page of the web UI.
- New scenario to write: `inline-images` shape `cases`, with a Claude subagent whose handback report names an
  image file and has a triple-backtick code block naming another, and a subagent with no handback report whose last
  message names an image.
- Flows: 216 (subagent page).
- Check: the handback box shows the picture under its text and the file name is a link, the rest stays plain, the
  code block adds nothing; the box that repeats the last message has no picture and no link, and the chat message
  with that text has both.

### Closed chats (stories 13, 14)

- Surfaces: the closed chat page of the web UI, also at 390 px with touch input for the file sheet.
- New scenario to write: `inline-images` shape `cases`, with a stopped plain chat whose reply names a relative
  image, an absolute image and, by a full gx viewer link, a third one, and whose Person message names a file; and a
  second chat like it whose folder no longer exists.
- Flows: 282 (restore a removed chat).
- Check: replies show file links and pictures, the Person's message shows a file link and no picture; with the
  folder gone only absolute paths, `~/` paths and full gx viewer links are linked and shown, so the relative path
  stays as written; Escape closes the viewer, the file sheet and a file hover card without leaving the page, and
  with nothing open goes back to Closed chats.

**Mock states**

- `one-picture-1280`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 1280, `inline-images`,
  chat-text, picture-settings-desktop-png,
  open the chat "one picture"
- `one-picture-390`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 390, `inline-images`,
  chat-text, picture-settings-desktop-png,
  open the chat "one picture"
- `several-pictures-1280`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 1280,
  `inline-images`, chat-text, picture-settings-desktop-png, picture-epics-desktop-png, picture-settings-phone-png,
  picture-epics-phone-png, picture-before-png,
  open the chat "several pictures"
- `several-pictures-390`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 390,
  `inline-images`, chat-text, picture-settings-desktop-png, picture-epics-desktop-png, picture-settings-phone-png,
  picture-epics-phone-png, picture-before-png,
  open the chat "several pictures"
- `odd-shapes-1280`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 1280, `inline-images`,
  chat-text, picture-flow-svg, picture-icon-png, picture-timeline-png,
  open the chat "odd shapes"
- `odd-shapes-390`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 390, `inline-images`,
  chat-text, picture-flow-svg, picture-icon-png, picture-timeline-png,
  open the chat "odd shapes"
- `no-picture-1280`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 1280, `inline-images`,
  chat-text, picture-slow-png, picture-broken-png,
  open the chat "no picture"; hold the request for slow.png and fail the one for broken.png
- `no-picture-390`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 390, `inline-images`,
  chat-text, picture-slow-png, picture-broken-png,
  open the chat "no picture"; hold the request for slow.png and fail the one for broken.png
- `viewer-1280`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 1280, `inline-images`,
  viewer, filmstrip,
  open the chat "several pictures" and press the first picture
- `viewer-390`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 390, `inline-images`,
  viewer, filmstrip,
  open the chat "several pictures" and press the first picture
- `viewer-see-through-1280`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 1280,
  `inline-images`, viewer, filmstrip,
  open the chat "odd shapes" and press the diagram
- `viewer-see-through-390`, `$(gx tickets root)/inline-images/mocks/01-inline-picture-look.html`, 390,
  `inline-images`, viewer, filmstrip,
  open the chat "odd shapes" and press the diagram

## Out of Scope

- Inline pictures for an image path the Person types: agents' replies only. It stays a file link.
- Pictures for web links to images on other websites: they stay links.
- Pictures for file paths inside code blocks: code blocks get no file links either. The one rare exception is in
  the subagent report box (see "Left out").
- Any change to the thumbnails of attached images.

### Left out

- Extra: inline pictures outside conversations (ticket and epic text, map pages, question cards).
- Extra: pictures for image files that appear only in tool calls or command output.
- Extra: a saved copy of an image, so that it still shows after its file is deleted or changed.
- Rare case: a full gx viewer link written in a subagent's handback report stays plain text and gets no picture.
- Rare case: a path in a `~~~` fence or an indented block of a subagent's handback report gets a link and a
  picture.
- Rare case: an image written as gx's raw file address is not moved under its block and does not open the viewer.
- Rare case: a picture not yet loaded in the chat that then fails inside the viewer is not removed from the
  viewer's list.
- Rare case: in a closed chat, a relative path written while an older conversation ran in another folder is looked
  up in the last-used folder, so it may not be found or may show a same-named file there.
- Rare case: a raw HTML `<img>` tag in a reply shows nothing.
- Rare case: replies with one picture each all label it "Image 1 of 1"; the file link in the text carries the name.

## Further Notes

- The approved mock has no state for the subagent report box or the closed chat page. Both follow the approved
  picture rules: same placement, sizes, loading box, failure box and viewer.
- gx has one theme, dark.

## Self-decided design questions

| Question | Choice | Reason |
| --- | --- | --- |
| What happens when the file lookup fails? | Plain text; reopening the page recovers. | File links do the same today. |
| What does a picture that fails to load show? | The "No preview of <file name>" box until the page is reopened. | It is the approved box. |
| Does the viewer include failed pictures? | No, it skips them. | There is nothing to view. |
| How does a picture loading above the reader affect scrolling? | No scroll write while the reader scrolls; the change is applied when the chat is still, text kept in place. A reader at the newest line stays there. | It avoids an unverified iOS momentum-scroll behaviour. |
| How are pictures reached without a mouse? | Each is a button labelled like an attached image; closing the viewer returns focus to it. | Accessibility. |
| Do the subagent's prompt box and injected or agent-to-agent messages get pictures? | No. | They are not replies. |
| How do other Markdown pages stay unchanged? | Only the chat message and the report box turn pictures on. | The request is about conversations. |
| Which folder does a closed chat use, and how does the page get it? | The last-used conversation's folder, sent with the closed chat data; the implementer picks the field. | It is where the chat last ran. |
| What if a closed chat's last-used conversation has no folder? | The same as a folder that is gone; no fallback to an older conversation's folder. | An older folder could show the wrong file. |
| What happens to an open viewer when its message leaves the page? | It closes. | The attached-image viewer does the same. |
| What does a local image inside a link do? | Keeps the link's target, shows alt text, picture under the block. | A link cannot hold a second link. |
| What does a local image with no alt text and no file show? | The path as written. | The reply's text must not vanish. |
| What if this gx server's viewer link is written as a Markdown image? | It names a file, like the link form. | It points at a local file. |
| What does a picture with no size of its own do? | The 44 px minimum box in the chat; fits the screen in the viewer. | It must stay pressable and visible. |
| Is a failed file counted in "several"? | Yes. | Picture sizes do not jump when one fails. |
| What does Escape do with a file hover card open on a closed chat? | Closes the card and stays. | The page has its own Escape, which would otherwise leave while the Person only closes a card. |
| How is "one picture per file" counted in the report box? | The report counts as one reply. | It is one message from the subagent. |
| How does the page know the result box holds a report? | The server says so. | Codex and no-handback results look the same to the page. |
| What are the test seams, fixture and e2e flows? | As in Testing Decisions; one new flow. | Only scroll, loading and focus need a real browser. |
