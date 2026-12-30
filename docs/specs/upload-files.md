# Upload files

## Problem Statement

gx lets me add images to a prompt, and nothing else. When the agent needs a log, a PDF or a zip
from my phone or laptop, I have no way to hand it over in gx's web UI.

## Solution

I can add any file in the three places that take images today: the chat box of a running agent or
Design (Next prompt included), the new-agent draft and the New Design draft. A **Prompt file** shows
as a chip with its name and size. The agent, Claude or Codex, gets the file's path and reads it. The
four image types (PNG, JPEG, GIF, WebP) work as they do today.

## User Stories

1. As a person writing a prompt, I want to add any file with the paperclip, paste or drop, so that
   the agent can use it.
2. As a person writing a prompt, I want each file as a chip with its name and size, which I can
   remove and undo, so that I know what I am about to send.
3. As a person adding files, I want to see a file that is uploading, failed, cut off, too large or
   one too many, so that I know why I cannot send it.
4. As a person sending a prompt, I want Claude or Codex to get each file's path and read it without a
   question, so that the turn does not stop.
5. As a person reading a chat, I want the files of a sent message as chips, so that I see what I
   sent.
6. As a person reading a chat, I want to open a sent or queued file and step through the others, so
   that I can read a long name and its size.
7. As a person with a Next prompt, I want its files to wait with it, so that they go out with the
   text.
8. As a person drafting a new agent, I want to add files to the draft, so that the new chat starts
   with them.
9. As a person drafting a New Design, I want to add files to the draft, so that the Design gets them
   without them ever entering git.
10. As a person whose Design is promoted to an Initiative, I want its files to come along,
    including into each new map of the Initiative, so that nothing is lost.
11. As a person who forks a session or promotes a chat to a Design, I want the files the brief names
    to go into the new Design, so that it can read them after the source session is removed.
12. As a person picking from Draft history, I want an entry's files back, so that I do not upload
    them again.

## Implementation Decisions

### One attachment list

Images and files are one list of attachments. Files reuse the image store, routes, ids, id lists and
sent markers. Delete routes, draft records, the Next prompt, Draft history and sent markers hold
image and file ids in the same list. An id is looked up among saved images and saved files. Wherever
an id list reaches the web, a file id comes with its name and size. The implementer picks the wire
field names.

Every reader of an id list treats the two kinds as its own rule says. A reader that only knows
images must never drop a file without a word, type a file's path as an image, or draw a file as a
thumbnail.

### Where files live

- A session, a chat draft, a Design draft, the chat draft's copy made at Start and a Draft history
  entry keep files as `files/<id>/<name>` beside their `images` folder.
- A New Design's map keeps them in `.attached-files/<id>/<name>`. gx makes sure the ticket store's
  `.gitignore` holds `.attached-files/` before it copies a file there. When it cannot, Start fails
  as it does for a failed copy.
- The map's initial prompt lists them under `Files:`, after the `Images:` block, one absolute path
  per line.
- A copy of the ticket store on another machine has the Design and not its files.
- Removing a session or a draft removes its files with it.

### Upload and limits

- The three upload routes (session, chat draft, Design draft) take an optional `name` query
  parameter. Without it they accept only the four image types. With it the bytes decide: one of the
  four types is saved as an image, anything else as a file. HEIC, SVG and BMP are files.
- A file has the 20 MB limit of an image. Images and files share one limit of 10 for each prompt and
  each draft. An empty file is accepted.
- File bytes are never served to the browser. The serve routes stay images only, so a file id there
  is a 404. There is no preview and no download.
- The web security doc's Prompt images section gets the name rules below.

### The saved name

- The person sees and the agent gets the original name, spaces and non-English letters included.
- gx takes only the base name. It replaces `/`, `\`, control characters and every character that the
  prompt typing step strips. It drops leading dots, trims spaces at both ends and cuts a long name
  to 200 bytes while keeping the extension. An empty result becomes `file`.
- The saved name is one that the typing step leaves unchanged. A character that it strips only next
  to a space or at an end is covered, so the typed path is always the path on disk.
- Each file has its own `<id>` folder, so two files with the same name live together.
- Only a regular file that gx saved counts. No part of a request becomes a path.

### What the agent gets

The prompt text, an empty line, then:

```
Attached files:
/absolute/path/one
/absolute/path/two
```

- No `@`, no quotes and no path paste before the text, so there is no image chip wait for a file.
  Images are pasted before the text as they are today.
- A prompt with only files is the block alone.
- The first prompt, a later prompt, a Next prompt, a Round answer and a resend from a delivery card
  use the same block. gx adds it when it types the prompt. Drafts, the held Next prompt, delivery
  cards and Draft history keep the clean text. The block does not count against the prompt's text
  limit.
- Every delivery card of a first prompt (send failed, still starting, draft would not clear) carries
  the ids of the session's first attachments, images and files, so Retry and a resend send them.
- A file is marked sent when gx types the text that holds its path. A sent file cannot be deleted.
- A Queue agent takes plain text only, so it refuses a file as it refuses an image.

### Launch grant

Claude sessions get the session's `files` folder in `additionalDirectories`, at every launch of the
session, and gx creates the folder before the launch. This covers the Read tool in `manual`,
`acceptEdits`, `plan` and `dontAsk`. It does not cover shell commands. In `acceptEdits` it also lets
the agent edit these copies. Codex needs nothing and gets no writable root. The map's folder gets no
grant. A session launched before the upgrade has no grant and gets none; `auto` needs none.

### Finding files again in the chat

- One shared parser, used by the Claude and the Codex chat readers, reads a trailing
  `Attached files:` block of a person's message, a slash command's arguments included. Every line
  must be a path of the form `<this session's files folder>/<id>/<name>`, or the text stays as it
  is. A Claude command with no arguments reads back as `/name Attached files:`, so the header can
  also follow the command name on its line.
- It removes the block from the text and gives a name and a size for each chip. A file that is gone
  keeps its chip with the name and no size.
- Claude wraps a long prompt in `<pasted_content>` tags. When the parser finds the block inside
  them, it also removes the tags.
- The optimistic copy of a sent message shows file chips, not thumbnails, and is replaced by the
  transcript's message once. A files-only prompt matches by its file count.
- The CLI chat listing ends a message that has files with `[1 file]` or `[N files]`, after the image
  mark.

### Composer

The stored mock shows the look. The chat box, the chat draft page and the New Design draft page share
one composer.

- The attach button is named "Add file". It stays beside the image badge and opens a picker for any
  file. The image viewer keeps its words, and its add button opens the same picker.
- The picker has no type filter. On an iPhone a camera photo from the library arrives as a JPEG, so it
  is an image. A HEIC file that reaches gx as it is stays a file.
- Paste and drop add files. The browser decides image or file from the first bytes.
- File chips sit between the text and the bottom row, in the order added. The list scrolls after
  about three rows. A long name is cut in the middle, so its end stays visible. The full name is in
  the chip's title and in the remove button's name ("Remove <name>").
- A chip in the prompt box opens nothing.
- Chip states: "uploading…", "failed, retry", "too large" and "cut off". Pressing a "failed, retry"
  chip uploads it again. "cut off" and "too large" chips offer only remove.
- A failed or uploading file keeps Send and Start off, as an image does. A "too large" chip does
  not.
- A "cut off" chip has the look of a failed chip. It counts in the failed line and keeps Send and
  Start off, as a cut off image does.
- A file over 20 MB also gives the line "Too large, max 20 MB" under the chips. A refused file does
  not count in the failed line. One line shows at a time, so the failed and uploading lines win over
  it, and the chip still says "too large".
- A file over the count limit gets no chip, only the line "Max 10 files". The line says "files" for
  images too.
- Remove gives the 5 second Undo of an image, with the words "File removed". After a remove, focus
  goes to the next chip's remove button, else the previous one, else "Add file". Undo returns focus
  to the restored chip's remove button.
- The large editor shows no chips, as it shows no image badge. Its attach button adds any file.
- The chips keep the tab's usual draft behaviour: after a reload a chip still has its name and size.
- The New agent sheet takes no attachments, as today.

Words: a message that names images says "files" when what it speaks about holds a Prompt file, and
stays as it is for images only. This covers the failed line ("1 file failed to upload. Retry or
remove it to send.", "N files failed to upload. Retry or remove them to send."), the uploading and
failed reasons beside Start on both draft pages, the too-many refusal of a Next prompt join, and the
missing notice. The two confirm dialogs that delete drafts say "prompt, images and files".

### Sent message, Map page and the file page

- A sent message shows its images as today, then its file chips below. The chip of a missing file
  shows the name and no size, with no other mark.
- The Map page shows the initial prompt's image thumbnails as today, then file chips below, sorted by
  name. It hides the `Files:` block from the rendered text, as it hides `Images:`. The map's image
  list route also lists the files, with name and size.
- Pressing a sent chip, a Map page chip or "N files" opens a read-only file page: name, type, size
  and "No preview for this file". It shows "File n of m" and "read only", and steps through the
  files of that one message, map or Next prompt only, never images.
- Arrow keys and the previous and next controls step and stop at the ends. Close and Escape close
  the page and return focus to what opened it. No button on it is ever disabled.

### Next prompt

The strip shows the image badge as today, then an "N files" button ("1 file"). The badge counts
images and the button counts files. The note says "Files open read-only." when the Next prompt holds
a file. Edit puts the files back in the box with their names and sizes. Cancel deletes them as it
deletes images. A slash command is joined or refused by the same rules as today.

### Drafts

- A files-only prompt behaves like an images-only prompt does today: the chat box can send it; a
  draft with only files counts as not empty; a draft page still needs its text to Start; a draft
  with no text keeps the same title it would have with images.
- `gx designs drafts list` keeps counting images only.

### New Design, Promote and Initiatives

- Start, and `gx designs open --image`, sort each source by its bytes: images go to `images/`, other
  files to `.attached-files/`. The "same file name" refusal applies to images only. `--image` gets
  no new refusal.
- Promote to Initiative carries `.attached-files/` in its saved copy and into the Initiative,
  including when an unfinished promote is retried. The saved copy uses the same folder name, so git
  ignores it too.
- A new map of an Initiative gets its own copy of the Initiative's files and lists them under
  `Files:`, as it does with images.

### Session fork and Promote to Design

`gx designs drafts image add` and `gx designs open --image` accept any file. The CLI sends the file's
base name, so the server keeps it. No new command or flag. The fork and promote skills say "every
image or file the brief names", and the brief names each by file name only. The other image commands
(`gx agents image`, and the chat draft's) stay images only.

### Draft history

- An entry copies files with their names and restores them into the page's own `files` folder.
- A repeat save is detected for files as for images.
- Files count against the same 500 MB list cap. When an entry alone is over it, gx keeps none of its
  attachments for it.
- A row shows a paperclip with the count of images and files. A row with no text says "(files only)"
  when it holds a file, else "(images only)". The mark reads "files not kept" and the notice "N files
  missing" when the entry held a file.

## Testing Decisions

A good test drives an upload, a prompt or a chat read from outside and looks at what the person or
the agent gets: the saved path, the typed text, the chips. It does not assert internal field names.

Seams, highest first:

- **Server tests over the web routes with the fake agents.** One seam shows upload, limits, names,
  the typed block for each harness, sent markers, delete, Next prompt, drafts, history, New Design,
  promote and the ignore rule. It already covers images.
- **Chat reader tests on transcript lines** for both harnesses: the block, a non-matching line, a
  missing file, `<pasted_content>` and a slash command. Prior art: the saved image tests.
- **Vitest on the composer, chat entry, Next prompt strip, Map page and history rows** for chips,
  states, words, focus, Escape and the echo. Prior art: the composer and image viewer tests.
- **Skill text tests** for the two skills' new words.
- **Existing Playwright flows, extended.** A file takes the same journey as an image.

A scenario with sent files is new test tooling: `agents-images`, `design-images` and `map-page` get
them.

## New e2e flows

New e2e flows: 0

The send, chat draft, Next prompt, New Design and Map page flows are extended with a file.

## Verification

### Composer attach (story 1)

- Surface: web chat box, chat draft page, New Design draft page.
- Flow: 189. Send images (scenario `agents`), extended: add a text file with "Add file" and paste a
  second file; both show as chips.
- Vitest: a drop adds a file; "Add file" is there with and without images; the picker takes any
  file.

### File chips (story 2)

- Surface: web prompt box on desktop and phone.
- Vitest: chip name, size and middle cut; remove, "File removed", Undo; focus after remove and after
  Undo; the list scrolls; a reload keeps name and size.
- Looks: Mock states `files-only`, `mix`, `long-name`, `desktop`.

### Chip states (story 3)

- Surface: web prompt box; upload routes.
- Vitest: "uploading…", "failed, retry" and its retry, "cut off" with no retry, "too large" with
  Send still on and the line "Too large, max 20 MB" with no failed line, the failed line winning
  when a failed and a too large file are both there, the 11th file with "Max 10 files", the failed
  line for one and several files.
- Go: an upload with `name` over 20 MB is refused; an 11th attachment is refused by both draft
  kinds; an empty file is accepted; an upload without `name` still refuses a non-image.
- Looks: Mock states `uploading`, `upload-failed`, `cut-off`, `too-large`, `too-many`.

### Delivery to the agent (story 4)

- Surface: session prompt, Claude and Codex.
- Flow: 189. Send images (scenario `agents`), extended: send one image and two files, then a
  files-only prompt, on a Claude and on a Codex session; no file path is pasted before the text and
  the turn starts.
- Go: the typed text ends in the `Attached files:` block with paths that exist; a names table (a
  slash, a control character, an invisible character, a leading dot, a long name, an empty name, two
  equal names, non-English letters); a delete of a sent file is refused; a delivery card resend types
  the block again; the Claude launch names the session's `files` folder in `additionalDirectories`
  and the folder exists; the Codex launch has no new writable root; a file id on a serve route is a
  404.
- Go: a slash command with 10 files whose names are 200 bytes, with and without arguments. For
  Claude the holder writes the command name as keys and the rest as one paste, and the fake's
  transcript holds a command record, not `<pasted_content>`. For Codex `$name` and the block go as
  one paste.

### Sent message (story 5)

- Surface: web chat, `gx agents chat`.
- Flow: 189. Send images (scenario `agents`), extended: the sent messages show file chips below the
  images, the text holds no `Attached files:` and no path, also after a reload;
  `gx agents chat <session>` ends the message with `[2 files]`.
- Go: chat reader cases for both harnesses, with a missing file (name, no size), a path outside the
  folder (text unchanged), a long wrapped prompt and a Claude command record whose arguments are
  only the block (the command text and 10 chips).
- Looks: Mock states `mix`, `files-only`, `images-only`, `sent-file-missing`.

### File page (story 6)

- Surface: web chat, Next prompt strip, Map page.
- Flow: 189. Send images (scenario `agents`), extended: press a sent chip, read name, size and "No
  preview for this file", step with the arrow keys, close with Escape, focus is back on the chip.
- Flow: 231. Map page (scenario `map-page`, extended with a file): the file chip shows below the
  thumbnails, press it, the file page opens, close with Escape, focus is back on the chip.
- Vitest: steps stop at the ends and skip images; Close returns focus.
- Looks: Mock state `sent-file-opened`.

### Next prompt files (story 7)

- Surface: web Next prompt.
- Flow: 275. Next prompt (scenario `next-prompt`), extended: queue text with a file, see "1 file" and
  "Files open read-only.", open it, Edit brings the chip back, queue again, the file is sent with the
  text when the agent is free.
- Go: a join keeps both lists in order; a join over 10 is refused with "files"; Cancel deletes the
  file.
- Looks: Mock state `next-prompt`.

### New-agent draft (story 8)

- Surface: web chat draft page.
- Flow: 209. Chat draft page (scenario `chat-draft`), extended: add a file, reload, the chip is
  there, Start, the new chat's first message shows the chip.
- Go: the first prompt carries the block with a path in the new session's `files` folder after the
  draft is gone; a first prompt that fails raises a card holding the image and file ids, and Retry
  types the block.

### New Design (story 9)

- Surface: web New Design draft page, Map page.
- Flow: 26. New Design form (scenario `ready`), extended: add a file beside the images, Start; the
  map ticket lists it under `Files:`; the Map page shows its chip and no `Files:` text.
- Go: the file is in `.attached-files/`; the ticket store's `.gitignore` holds `.attached-files/` and
  git does not list the file; an unwritable `.gitignore` fails Start and keeps the draft.
- Looks: Mock state `map-page`.

### Promote (story 10)

- Surface: `gx designs promote`, which the Design agent runs, the web retry of an unfinished promote,
  and `gx tickets epic add` for an Initiative's map.
- Go: after a promote the Initiative holds the files; a promote that failed and is retried still has
  them; a new map of the Initiative holds copies and lists them under `Files:`; git lists none.

### Fork and Promote to Design (story 11)

- Surface: `gx designs drafts image add`, `gx designs open --image`, the fork and promote skills.
- Go: `gx designs drafts image add <draft> notes.log` exits 0 and the draft lists `notes.log`;
  `gx designs open <slug> --idea x --project <p> --image notes.log` puts it in `.attached-files/`
  and lists it under `Files:`; `gx agents image add <session> notes.log` is still refused.
- Skill text test: both skills say to add every image or file the brief names.

### Draft history (story 12)

- Surface: web Draft history popup on both draft pages and Sent messages.
- Go: save and restore an entry with a file (same name, same bytes); a repeat save adds no row; an
  entry over the cap keeps no attachments; a deleted file gives "1 files missing" when the entry held
  a file.
- Vitest: paperclip and count, "(files only)", "files not kept"; a picked entry shows file chips.
- Looks: Mock states `history-rows`, `history-files-missing`.

### Mock states

**Mock states**

All in `$(gx tickets root)/upload-files/mocks/05-attached-files-missing-states-2.html`. The names and sizes are
made up; a check uses files of its own.

Unless a line says otherwise: scenario `agents-images` (extended with sent files), `#/agents`, open
the chat that holds "the whole set", add two images in the prompt box. "Chat parts" means
`page-header`, `session-header`, `expand-button`, `composer`, `prompt-box`, `file-add`,
`chat-thumbs`, `chat-text` and their `-2` to `-4` forms. "File parts" means `chat-files` to
`chat-files-4` and `file-chips`.

- `mix`, 390px: chat parts and file parts. Attach `server.log` and `design.pdf`.
- `images-only`, 390px: chat parts only. Open a chat with sent images and no sent file (the scenario
  keeps one of its two image chats without files); attach two images and no file.
- `files-only`, 390px: chat parts and file parts. Add no image; attach `server.log`, `design.pdf`
  and `traces.zip`.
- `long-name`, 390px: chat parts and file parts. Attach a file with a 70 character name ending
  `.log`, and `design.pdf`.
- `uploading`, 390px: chat parts and file parts. Attach `server.log`, then hold the upload request
  and attach `traces.zip`.
- `upload-failed`, 390px: chat parts and file parts. Attach `server.log`, then fail the upload
  request of `traces.zip`.
- `cut-off`, 390px: chat parts and file parts. With one image, attach `server.log`, then hold the
  upload request of `traces.zip` and reload the page.
- `sent-file-missing`, 390px: chat parts and `chat-files` to `chat-files-4`. Delete the saved
  `server.log` of a sent message that also holds `design.pdf`; add nothing to the box.
- `history-rows`, 390px: `history-row-0` to `history-row-3`. Open History. Its entries, newest
  first: text with images and files, files only, text with files over the cap, one image only.
- `history-files-missing`, 390px: chat parts and file parts. Send three files, delete two of the
  history entry's saved copies, then restore the entry.
- `too-large`, 390px: chat parts and file parts. Attach `server.log` and a file over 20 MB.
- `too-many`, 390px: chat parts and file parts. With two images, attach eight files and then one
  more.
- `next-prompt`, 390px: chat parts, file parts, `queued-strip`, `next-files`. The fixture holds the
  agent working; queue two images and two files, then add two files to the box.
- `sent-file-opened`, 390px: the parts of `mix` behind the file page. Press the first chip of a sent
  message.
- `map-page`, 390px: `header`, `actions`, `open-design`, `open-buttons`, `map-body`, `thumbnails`,
  `map-files`. Scenario `design-images` (extended with two files), `#/map/demo:design-epic`, no
  clicks.
- `desktop`, 1280px: chat parts, file parts, `sidebar`, `scratch-button`, `nav-buttons`, `tray`, the sidebar rows.
  Attach `server.log` and `design.pdf`.

## Out of Scope

- Previewing or downloading a file in gx.
- New command-line verbs for files.
- Attachments on the New agent sheet and for Queue agents, which take no images today.

### Left out

- Uploading a whole folder (extra). The person can zip it.
- Opening or previewing a sent file inside gx (extra). The person already has the file.
- New command-line verbs for files (extra). `gx agents image add|get|rm` stays for images.
- Hiding files from `gx designs images list` (extra). It reads the Map page's list, so it lists a
  map's files too.
- A sign on another machine that a Design had files (rare case). The Map page hides the `Files:`
  block and has no file to show.
- A file sent with a command that takes no text, such as `/clear` (rare case). gx marks it sent and
  the agent may never read it.
- A `/rename` command sent with a file (rare case). The harness gets the block as typed; gx takes the
  name from the text alone.
- A conversation title taken from a files-only prompt may show the block's header (rare case).
- A Claude slash command sent with an image and files (rare case). The skill may not run, as with an
  image and a long command without files.

## Self-decided design questions

| Question | Choice | Reason |
| --- | --- | --- |
| How does a session fork or Promote to Design give a new Design its files? | `gx designs drafts image add` and `gx designs open --image` accept any file | The map says a fork carries files as it does images. These are the only way a skill attaches one. No new verb |
| Does `--image` get a size limit for files? | No new refusal | It has none today |
| Which count do the Design drafts list and the image badge show? | Images only | Both say "images" |
| When does a message say "files"? | When what it speaks about holds a Prompt file | Follows the Draft history and limit words the map set |
| What does the count limit line say for images only? | "Max 10 files" | Images and files share one limit |
| What do the draft delete dialogs say? | "prompt, images and files" | The bulk dialog speaks about many drafts |
| What is an over-limit file's look? | No chip, only the line | The approved mock shows no extra chip |
| How does a person retry a failed file? | Press its chip | The chip says "failed, retry" and has no other control |
| Where does focus go after a chip is removed? | Next chip, else previous, else "Add file" | Focus never goes into a removed part |
| What does the image viewer's add button pick? | Any file | One picker, less code |
| Do chips show in the large editor? | No | Images show none there |
| Does the CLI chat listing mark files? | `[N files]` | Else a files-only message prints empty |
| What order do Map page files have? | By name | Saved files carry no sequence number |
| When is a file marked sent? | When gx types its path | Images are marked at their paste |
| When are `<pasted_content>` tags removed? | Only with a block found inside them | Other long prompts do not change |
| What happens when the ignore rule cannot be written? | Start fails | A file must never enter git |
| Test seams and e2e flows | Server, chat reader and vitest seams; 0 new flows | A file takes the image journey, which flows cover |

## Further Notes

- A file chip for a missing file shows its name with no size, in the role of a missing image.
- A server restart or a cut connection during an upload behaves as for images: the chip says "cut
  off" and offers no retry.
