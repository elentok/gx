# Restore closed chats

## Problem Statement

A Person who removes a chat cannot get it back in gx. The conversation file stays on disk for as long as the harness keeps it, but gx has no list of removed chats, no way to search them and no way to start the chat again. A stopped chat can be restored only while its folder still exists, and finding it by what was said in it is not possible.

## Solution

The web UI has a **Closed chats** page. It lists every chat the Person stopped or removed, filters it by name and message text, shows a chat's transcript read-only, and restores it as a gx chat that continues the same conversation. When the chat's folder is gone, the Person picks where it continues.

A **Closed chat** is a plain chat (Claude or Codex) that was removed or stopped. "Stopped" means every exited chat.

## User Stories

1. As a Person, I want to open Closed chats from the sidebar's Epics menu and see every chat I stopped or removed, newest first, so that I can find one I closed.
2. As a Person, I want each row to show the title, project, harness, and whether and when it was removed or stopped, so that I can tell chats apart.
3. As a Person, I want chats closed before this feature to be listed too, with their conversation title, so that I can get back work I already closed.
4. As a Person, I want to type part of a chat's title and see only matching chats, so that I find a chat whose name I remember.
5. As a Person, I want the same search box to match message text and show the matching line with the word highlighted, so that I find a chat by what we talked about.
6. As a Person, I want a chat whose conversation file is gone to show greyed with the reason, so that I know it existed and why it cannot come back.
7. As a Person, I want to open a closed chat and read its whole transcript without starting it, so that I can check it is the right one or just read the answer.
8. As a Person, I want a chat that moved through several conversations to be one row with one transcript, so that I do not have to piece it together.
9. As a Person, I want Restore to bring back the same conversation as a running gx chat with its name, project, model, effort, tier, linked worktree and Initiative, so that I carry on where I stopped.
10. As a Person, I want Restore on a chat that is already back, or that is only stopped, to open that one chat instead of making a second, so that one conversation never runs twice.
11. As a Person, I want to pick the project root, a worktree or a new worktree when the chat's folder is gone, so that deleting a worktree does not lose the chat.
12. As a Person, I want the same folder picker when I restore a stopped chat from its own page, so that the two Restore buttons behave alike.
13. As a Person, I want a Restore that cannot work to say why where I clicked, so that I know what to do next.
14. As a Person, I want to restore an archived Codex chat without doing anything extra, so that Codex's own archiving does not block me.
15. As a Person, I want images I pasted into a removed chat to show in its transcript and after Restore, so that the conversation is complete.
16. As a Person, I want the Remove dialogs to say I can restore chats later from Closed chats, so that I remove without worry.

## Implementation Decisions

### Which chats are closed chats

- A plain chat is a session with no flow, ticket or fix target. A chat that ever got a ticket or a flow leaves the list with all its conversations.
- One row is one chat. A chat keeps one **chat identity** for its whole life: the id of its first conversation, carried to later conversations and to the sessions that restore it. It is not the session's short id. A session without a stored identity uses its current conversation id.
- The list is the exited plain sessions plus the removed plain chats. A chat with a live session is not listed, and no live session ever shows as a closed chat.
- A conversation belongs to one chat: the one that used it last. This happens when `/resume` in one chat opens another chat's conversation. A conversation that a session holds belongs to that session's chat. A row, its search and its transcript hold only the chat's own conversations, and a chat with none left is not listed.
- For a stopped chat, name, project and settings come from its session. For a removed chat, they come from its conversation records.

### What is recorded at close

- When a plain chat exits, and again when it is removed, gx writes to its conversation records: chat identity, project, current name and whether it was given by hand, close time, model, effort, tier, the hand-switched mark, the linked worktree, whether gx made the folder, and an explicit plain-chat mark. A rename and an automatic title update therefore reach the record.
- The close time is the exit time, or the removal time for a chat that is removed while running. Removing a stopped chat keeps the exit time.
- When a chat moves to another conversation, gx writes the chat identity to that conversation's record at once.
- Every later write of a record keeps these fields.
- A failed record write never blocks Stop or Remove. It is logged.
- The conversations of a chat are kept in the order the chat last used them. The last one is the one it was on at close.

### Chats recorded before this feature

- A record counts when its kind is session, it has no flow or Design mark, and its name does not start with `fix-`. Each such record is one row.
- Title: for Claude, the transcript's title (custom title, then AI title, then last prompt, then first message). For Codex, the first line of the first message the Person wrote in the rollout. Else the stored name.
- Project: the registered project whose root or worktree holds the record's folder, also when that worktree no longer exists. With no match the chat is treated like one whose project is gone.
- Close time: the conversation file's last change, else the record time.
- Restore uses the row's title as the name, kept as a hand-given name, new-chat defaults for the settings, and the record's Initiative and step.

### The Closed chats page

- The sidebar's Epics menu has **Closed chats** under Archive. The page is the same on desktop and phone: a list, then a transcript page.
- Header: "Closed chats", subtitle "Chats you stopped or removed". One search box with the placeholder "Search titles and messages".
- A row shows title, project, "Claude" or "Codex", and "Removed" or "Stopped" with the time. Rows are ordered newest closed first. All rows are shown.
- A chat with no conversation file is greyed, shows "No conversation saved. It cannot be opened or restored.", and cannot be opened or restored. A compressed or archived Codex conversation counts as a file.
- The list loads when the page opens and on each search. It follows the app's page-cache rule: after a reload it repaints from the saved copy.
- Empty: "No closed chats yet." / "A chat you stop or remove shows here." No match: "No closed chats match." with "Clear search". Loading: "Loading closed chats".
- A failed load of the list, a search or a transcript shows the app's load-error state ("Could not load the closed chats" / "Could not load the chat") with "Retry". The typed query is kept. A server restart is covered by Retry and refetch.

### Search

- One query matches titles and message text as a case-insensitive plain substring. Leading and trailing spaces are ignored.
- Message text is what the Person and the agent wrote. Tool output and subagent pages are not searched. No index is built.
- A row found only by its messages shows the matching line with the word highlighted. A row whose title matches shows no line. The order of rows does not change.
- A greyed row matches by title only.
- The query is in the page address as `q`. While a new search runs, the current rows stay.
- One list or search request lists the harness's conversation folders once, not once per chat. Measured on 2026-12-26 (branch research/restore-chat-03): reading 37 closed Claude chats, 54 MB, took 148 ms with one worker and 68 ms with eight; finding one file by id took 150 to 190 ms. The whole list load is not measured.

### Transcript page

- It shows all conversations of the chat in order, with a "New conversation" line between them. It is read-only: no composer and no question cards. It has "← Closed chats" and "Restore" at the top.
- The whole chat can be read: it opens at the newest message and "Show earlier messages" goes back to the start. The live chat's message cap does not apply.
- Messages and tool calls look as on the chat page. Subagent lines cannot be opened.
- A compressed Codex conversation is shown directly, with no Decode button.
- If a conversation file disappears between list and open: the other conversations still show; with none left the page shows the load error with the back link.
- It has its own address per chat, so a reload stays on it.

### Restore

- Restore starts the harness on the chat's last conversation that still has a file, sends no prompt, puts the chat in the active Workspace and opens it.
- This is one rule in the server's resume of a plain chat, so the list, the sidebar and the CLI all follow it. With no conversation file left, Restore is refused. The restore at server start is unchanged.
- A removed chat becomes a new session with the same chat identity, the recorded settings, and the record's Initiative and step. The linked worktree is set only when its folder exists. A hand-given name is kept. An automatic name that another session holds becomes the next free one.
- A stopped chat is restored in its own session, exactly as the sidebar's Restore does.
- A chat that already has a session is opened; an exited one is restored first. The same holds for a session that holds the conversation Restore would continue, even under another chat identity. The server handles two Restores of one chat at once (two tabs, a double click) so that only one session ever results.
- Restore is refused when the project is not registered, and in every case the sidebar's Restore already refuses (unknown harness, harness cannot resume, harness not installed, stale web state), and when no conversation file is left.
- On a chat whose project is gone, the transcript page shows Restore disabled with "Cannot restore: the project “<project>” is no longer in gx."
- On a chat with no matched project, the text is "Cannot restore: this chat belongs to no project in gx."
- Other refusals and launch failures show their error where Restore was clicked (button or folder dialog). It stays until the next try or until the Person leaves. Restore can be tried again, except that the stopped chat's own page hides Restore after a refusal that no retry can fix.
- The button is disabled while its request is in flight.
- A server restart during a Restore leaves either the closed row or a stopped session. Restore again works and makes no second session.

### Folder gone

- When a plain chat's folder is gone, the web shows the dialog "Restore <title>": "Its folder <path> is gone. Pick where the chat continues.", the Worktree picker of New chat (project root, worktrees, "Create worktree" from main; main or master preselected), "Cancel" and "Restore".
- The dialog opens from the transcript page's Restore and from the stopped chat's own Restore. A list row has no Restore button.
- It opens only when the folder is gone. Cancel changes nothing.
- The chosen folder becomes the chat's folder on the session and the record. "Create worktree" refuses what New chat refuses, and the worktree is made only after every other refusal has passed. A new worktree is marked as made by gx; a picked one is not.
- Restore in the dialog is disabled while the folders load and while the request is in flight. If the folders cannot be loaded, the dialog shows the error New chat shows.
- Design and ticket sessions keep the "dir is gone" refusal. The server's restore at start moves nothing to another folder. The TUI and `gx agents resume` keep refusing with "dir is gone".

### Continuing from another folder

- Every reader of a plain chat's conversation finds it by conversation id when the folder's expected path does not hold it: token counting, the first-prompt proof, context occupancy, limit samples, turn errors and the stats of `gx agent`. One shared lookup per harness does this.
- A Codex plain chat counts as resumable when a rollout with its id exists, plain or compressed, active or archived, whatever folder it was written from. The queue's check for tickets is unchanged.
- The harness's trust dialog for a new folder is answered by the Person on the chat page.

### Archived Codex chats

- Restore from the list, the sidebar or the CLI runs `codex unarchive <id>` only when the rollout is in the archive folder. A compressed rollout stays compressed until Codex unpacks it on resume.
- If unarchive fails, Restore is refused with Codex's error.
- If unarchive works and the launch fails, the rollout stays unarchived and a retry works.
- Restore at server start never unarchives.

### Pasted images

- Remove keeps deleting gx's image copies; gx keeps no extra copy.
- In a closed chat's transcript, and in a chat restored after Remove, an image with no gx copy is shown from the conversation file. Other chats are unchanged.

### Escape and focus

- On the list: the search box has focus when the page opens on desktop, not on a phone. Escape in the box clears the query. Escape elsewhere does nothing.
- On the transcript: Escape returns to the list with the query kept.
- In the folder dialog: Escape closes the picker's open list first, then the dialog. Closing returns focus to the button that opened it.
- The Restore button is off in two cases only: the project is gone (the text beside it says so) or a request is running (it shows progress). Both are visible on a phone with the keyboard open.

### Remove dialog words

- Removing one plain chat: "Remove <name>? You can restore it later from Closed chats." For a running one: "Stop and remove <name>? You can restore it later from Closed chats."
- Bulk Remove of only plain chats: "You can restore them later from Closed chats."
- Bulk Remove of plain chats and other agents: "You can restore the chats later from Closed chats. The agents are deleted."
- A single session that is not a plain chat keeps "Its agent is deleted." A bulk selection with no plain chat keeps "Their chats and agents are deleted." The drafts line is unchanged.

### Server and CLI

- The web page reads the list, a search and a transcript from the server, and Restore goes through the server, with the same web sign-in and state checks as other session requests.
- Every request has a CLI verb (ADR 0028). No new command: `gx agents list`, `gx agents chat` and `gx agents resume` reach closed chats. Flag names are the implementer's choice.
- Field, route and request names are the implementer's choice.
- The glossary's Restore entry is updated to cover restoring a removed chat (a new session of the same chat).

## Testing Decisions

- Test behaviour through the server's requests with the existing server test rig and fake harnesses: list, search, transcript, Restore, refusals, two Restores at once, old records, record write at exit and Remove, and a failing record write.
- Harness readers: Go tests on the lookup by id and on the Codex resumable check (plain, compressed, archived, other folder). The fake Codex gets an `unarchive` verb that moves the rollout and can be told to fail.
- Web: vitest for the list, the transcript page, the folder dialog, the disabled states, Restore errors, Escape and focus, and the dialog words. Prior art: the One-offs page tests, the New chat form tests and the action and bulk-action tests that assert the Remove words.
- Fixture: a `closed-chats` scenario: the `mixed` content plus six removed or stopped chats with conversation files. Its Stopped chats are moved, after they exit, into a Workspace that is not active, so the sidebar matches `mixed`. It holds a fake Claude and a fake Codex that can resume. Rows in order: "Fix the login redirect loop" (Removed, Claude, folder gone); "Why is the disk strip flickering?" (Stopped, Codex; with the first, the only two whose messages hold "cookie"); "Plan the newsletter archive page" (Removed, Claude, folder exists); "gx-1" (Removed, no conversation file, greyed); "Rename the theme tokens" (Removed, project `old-site` not registered); "Try the new fish prompt" (Stopped, Codex, folder gone). No chat matches "zebra". The list's build ticket copies the scenario from the prototype branch, and tickets that check these screens are blocked by it.

## New e2e flows

New e2e flows: 1

- **Restore a removed chat.** Scenario `closed-chats`. Open Closed chats from the Epics menu, search a word said in a chat, open its transcript, Restore, pick a worktree in the folder dialog, see the running chat with its old messages and in the sidebar, then see that the list no longer holds it. Vitest and Go tests cannot cover it: it needs the real server relaunching a fake agent from another folder and a journey over several pages.

## Verification

Each entry runs on a fixture server with the `closed-chats` scenario unless it says otherwise.

### List and rows (stories 1 to 3, 6)

- Open the sidebar's Epics menu and click "Closed chats": the page shows the header and six rows, newest first, each with title, project, harness and "Removed" or "Stopped" with a time.
- The greyed row shows "No conversation saved. It cannot be opened or restored." and a click does nothing.
- `gx agents list` with the closed-chats flag prints the same rows and exits 0.
- A Go server test with a Claude and a Codex record that have no closed-chat fields (kind session) lists each with its transcript title and project, and leaves out one named `fix-x` and one with a flow.
- A Go server test where a second chat moves to a closed chat's conversation: that conversation is no longer in the closed chat's transcript, and a chat with no other conversation is not listed.
- On the `mixed` scenario the page shows "No closed chats yet."
- See Mock states `menu-entry`, `list`, `list-phone`, `empty`, `loading`.

### Search (stories 4, 5)

- Type part of a title: only that row stays. Type "cookie": two rows show the matching line with the word highlighted. Type "zebra": "No closed chats match." with "Clear search", which brings all rows back.
- Reload: the query and results are still there. Press Escape in the box: the query clears.
- See Mock states `contents-match`, `contents-match-phone`, `no-match`.

### Transcript (stories 7, 8, 15)

- Type "cookie" and open "Why is the disk strip flickering?" (Stopped, Codex): the transcript shows with "← Closed chats" and "Restore", no composer. Press Escape: the list returns with "cookie" still in the box.
- A Go server test with two conversations in one chat returns both in order with one break, and more than 300 messages in full. After one file is deleted the other still returns; with both deleted the request fails.
- In a Go server test, remove a chat that has a pasted image: the transcript and the restored chat serve the image.
- See Mock states `transcript`, `transcript-phone`.

### Restore (stories 9, 10, 13)

- Open "Plan the newsletter archive page" (Removed, folder exists) and click "Restore": it opens running with its name and old messages, in the active Workspace, and leaves the list.
- Start a chat, stop it, open Closed chats and Restore it: the same chat opens; the sidebar holds one row for it.
- `gx agents resume` on a removed chat restores it and exits 0; a second call opens the same session.
- A Go server test sends two Restores of one chat at once: one session exists afterwards. It also restores a chat closed with a set model, effort, tier, linked worktree, Initiative and step and reads them back.
- A Go server test restores a removed chat whose conversation a second session holds: that session opens and no new one is made.
- A Go server test restores a stopped chat whose newest conversation has no file: the one before it resumes. With no file left, Restore is refused.
- Vitest: a refused Restore on the transcript page, in the folder dialog and on the stopped chat's page shows the error there; it stays, and a second try works.
- Open "Rename the theme tokens" (Removed, project `old-site`): Restore is disabled with "Cannot restore: the project “old-site” is no longer in gx."
- See Mock states `project-gone`.

### Folder gone (stories 11, 12)

- Open "Fix the login redirect loop" (Removed, folder gone) and click "Restore": the dialog shows the old path, with main preselected. Cancel: nothing changes. Restore again, choose "Create worktree": the chat opens in the new worktree and answers a new prompt.
- Open "Try the new fish prompt" (Stopped, Codex, folder gone) in Closed chats and click "Restore": the same dialog opens. A vitest test covers the same dialog from the stopped chat page's Restore.
- `gx agents resume` on "Try the new fish prompt" exits non-zero with "dir is gone".
- A Go server test: a refused "Create worktree" (existing branch) leaves no worktree; after a Restore into another folder, token counting and context occupancy still read the conversation, for Claude and Codex.
- See Mock states `folder-gone-picker`, `folder-gone-picker-phone`, `stopped-chat-restore`.

### Archived Codex (story 14)

- Go server tests with the fake Codex: an archived rollout is unarchived and resumed; a compressed one resumes without being unpacked by gx; a failing unarchive refuses with Codex's error; a restore at server start runs no unarchive.

### Remove words (story 16)

- Vitest: the single and bulk Remove dialogs show the words for a running plain chat, a stopped one, plain chats only, a mix, and agents only.
- See Mock states `remove-dialog`, `remove-running-chat-phone`.

### Record writes

- Go server tests: exit and Remove each write the record; a later record write keeps the fields; with a record write that fails, Stop and Remove still succeed and the failure is logged.

### New scenarios and flows

- New scenario `closed-chats`: the `mixed` content, a fake Claude and a fake Codex that can resume, and six chats with conversation files, newest first: "Fix the login redirect loop" (Removed, Claude, folder gone, messages hold "cookie"); "Why is the disk strip flickering?" (Stopped, Codex, messages hold "cookie"); "Plan the newsletter archive page" (Removed, Claude, folder exists); "gx-1" (Removed, no conversation file); "Rename the theme tokens" (Removed, project `old-site` not registered); "Try the new fish prompt" (Stopped, Codex, folder gone). The two Stopped chats sit in a Workspace that is not active. The list's build ticket copies it from the prototype branch.
- New flow "Restore a removed chat" on `closed-chats`: open Closed chats from the Epics menu, type "cookie", open "Fix the login redirect loop", click "Restore", choose "Create worktree" in the dialog and confirm. The running chat shows its old messages and is in the sidebar. Open Closed chats again: that chat is not listed.

**Mock states**

The mock is `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, saved from the `closed-chats` fixture data (`06-closed-chats-mock.html` beside it is the earlier save). Its stored page addresses hold prototype-only parameters except `q`, so each state is reached by clicks on `#/closed-chats` as below.

- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `menu-entry`, 1280, `mixed`; parts sidebar, nav-buttons, row-demo-mixed-epic, tray, page, card, menu; open `#/epics`, click the sidebar footer's Epics button.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `list`, 1280, `closed-chats`; parts sidebar, nav-buttons, row-demo-mixed-epic, tray, search, list, row-1, row-2, row-3, row-greyed, row-5, row-6; open `#/closed-chats`.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `list-phone`, 390, `closed-chats`; parts search, list, row-1, row-2, row-3, row-greyed, row-5, row-6; open `#/closed-chats`.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `contents-match`, 1280, `closed-chats`; parts sidebar, nav-buttons, row-demo-mixed-epic, tray, search, list, row-1, row-2; open `#/closed-chats?q=cookie`.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `contents-match-phone`, 390, `closed-chats`; parts search, list, row-1, row-2; open `#/closed-chats?q=cookie`.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `transcript`, 1280, `closed-chats`; parts sidebar, nav-buttons, row-demo-mixed-epic, tray, back, restore, transcript; open `#/closed-chats`, click row 1.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `transcript-phone`, 390, `closed-chats`; parts back, restore, transcript; open `#/closed-chats`, tap row 1.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `project-gone`, 1280, `closed-chats`; parts sidebar, nav-buttons, row-demo-mixed-epic, tray, back, restore, refusal, transcript; open `#/closed-chats`, click row 5.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `folder-gone-picker`, 1280, `closed-chats`; parts sidebar, nav-buttons, row-demo-mixed-epic, tray, back, restore, transcript, folder-picker; open `#/closed-chats`, click row 1, then Restore.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `folder-gone-picker-phone`, 390, `closed-chats`; parts back, restore, transcript, folder-picker; open `#/closed-chats`, tap row 1, then Restore.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `stopped-chat-restore`, 1280, `closed-chats`; parts tray, folder-picker (sidebar, nav-buttons and row-demo-mixed-epic are left out: the sidebar shows the Stopped chats' Workspace and Back is enabled); switch to the `closed chats` Workspace, open "Try the new fish prompt" from the sidebar, press Restore in its banner. The page behind the dialog is a stand-in; today's stopped-chat page does not change.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `remove-dialog`, 1280, `closed-chats`; parts remove-dialog, sidebar, nav-buttons, row-demo-mixed-epic, tray, search, list, row-1, row-2, row-3, row-greyed, row-5, row-6; script, not clicks: start a chat `fix-login` with New chat, open `#/closed-chats`, click the chat's sidebar row, wait for its message box, click the page heading, press Meta+E then X, go Back. The keys open the approved centred dialog (the sidebar menu opens a popover with the same words). The new chat's sidebar row is not in the mock.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `remove-running-chat-phone`, 390, `closed-chats`; parts remove-dialog, search, list, row-1, row-2, row-3, row-greyed, row-5, row-6; the same script as the desktop remove line, with "Show sidebar" tapped before the chat's row.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `empty`, 1280, `mixed`; parts sidebar, nav-buttons, row-demo-mixed-epic, tray, search; open `#/closed-chats`.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `no-match`, 1280, `closed-chats`; parts sidebar, nav-buttons, row-demo-mixed-epic, tray, search; open `#/closed-chats?q=zebra`.
- `$(gx tickets root)/restore-chat/mocks/06-closed-chats-mock-2.html`, `loading`, 1280, `mixed`; parts sidebar, nav-buttons, row-demo-mixed-epic, tray, search; open `#/closed-chats` while the check holds the list request.

## Out of Scope

- A TUI list of closed chats, and changes to `gx claude history`.
- Closed Design sessions.
- Claude conversations started from a shell, outside gx.

### Left out

- Left out (extra): keeping gx's own copy of transcripts after the harness deletes them.
- Left out (extra): a way to delete a closed chat for good from the list.
- Left out (extra): opening a search result does not jump to the matching message.
- Left out (extra): opening a subagent's page from a closed chat's transcript.
- Left out (extra): Restore does not bring back a removed chat's star.
- Left out (extra): Diff page comments written for a removed chat do not come back.
- Left out (extra): Restore of a removed chat does not bring back added directories or remote control.
- Left out (extra): no special focus rule when the transcript opens or when the Person returns to the list.
- Left out (rare case): old chats take their title from the transcript, so a long list of them may load slowly; the whole list load is not measured.
- Left out: chats removed before 2026-12-19 have no record, so they cannot be listed.
- Left out: a Codex chat recorded before this feature may show one extra greyed row for gx's placeholder record.

## Further Notes

- Claude deletes conversation files after 30 days by default, so older rows turn grey.
- On 2026-12-27 there were 61 plain-chat records since 2026-12-19 (59 Claude, 2 Codex), and 53 records named `gx-1`, so titles from transcripts matter.
- `gx:design-chat-history` is a separate Design.

## Self-decided design questions

- **Which chat owns a conversation two chats used?** The one that used it last. Each conversation shows once, and it never runs twice.
- **A newest conversation with no file?** Every Person's Restore uses the last one with a file. One rule in the server covers the list, the sidebar and the CLI.
- **Initiative chats?** Restore carries the Initiative and step. Without them a restored chat loses its link.
- **Title of an old Codex chat?** The first line of the Person's first message, so both harnesses get a readable title.
- **Where do list rows come from?** Exited plain sessions plus records of removed chats. Stopped chats keep their session as the truth; no second copy to keep in step.
- **When are name and settings recorded?** At exit and at Remove, not on each rename. Two write points cover every way of closing with less code.
- **How are conversations ordered?** By last use. It restores the conversation the chat was on, also after a `/resume` back to an older one.
- **How is an old chat's project found?** From its folder against registered roots and worktrees. Old records store no project.
- **Which list errors and retries?** The app's load-error state with Retry, query kept. It is the existing pattern.
- **What if a conversation file disappears before open?** Show what is left, else the load error. Losing one file should not hide the others.
- **Where do Restore errors show?** Where Restore was clicked, until the next try. The Person sees them next to their action.
- **Two Restores at once?** The server serializes them per chat. A disabled button cannot stop a second tab.
- **Stale rows?** Loaded on open and search; a stale Restore opens the existing session. No live updates to build.
- **All rows or paging?** All rows. The count is small and search needs them.
- **Old rows during a new search?** They stay. No flashing while typing.
- **Snippet when the title matches?** None, as in the approved mock.
- **Escape and focus?** As under "Escape and focus". They follow the One-offs page and existing dialogs.
- **Does Restore from the CLI or TUI get the folder picker?** No, web only. The request and the mock are about the web UI.
- **Does server start unarchive Codex chats?** No. Only a Person's Restore changes Codex's files.
- **Images from the conversation file in which chats?** Closed transcripts and chats restored after Remove only, so no other chat changes.
- **Fix readers one by one or together?** One lookup by id per harness, used by all plain-chat readers. It fixes the cause once.
- **New CLI commands?** None; the existing `gx agents` verbs are extended, because every route with a socket handler needs a verb (ADR 0028).
- **Bulk Remove words for agents only?** "Their chats and agents are deleted." Nothing about them is restorable.
- **Test tooling?** A `closed-chats` scenario and a fake `codex unarchive`. `mixed` stays as it is, so its flows and the empty state still work.
- **Which new e2e flows?** One, "Restore a removed chat". Everything else is covered by vitest and Go tests.
