## Problem Statement

Claude logs the person out, and gx says nothing useful about it. Agents start to fail. A loop ticket pauses as `zero-commit`, or gx merges the commits the agent made before it stopped. A chat shows a failure only for some errors, and its text tells the person to run a command in a terminal. The person finds out by connecting to the gx computer over ssh and running Claude there.

Logging in again is also hard. A login over ssh does not reach the agents when the macOS login keychain is locked. The person has to unlock the keychain and run `claude auth login` by hand.

The login also has an end date, and nothing in gx warns the person before it comes.

The web UI shows app-wide notices in three different ways today: a thin strip, two custom boxed rows and two persistent toasts.

## Solution

gx detects a logged-out Claude login, and a locked keychain, for every Claude agent. It confirms an agent's login error with a small test request before it stops work. It tells the person with one strip on every page and one notification.

While Claude cannot start new work, gx starts no new Claude tickets, blocks the buttons that start fresh Claude sessions, and keeps stopped queue agents waiting with their work. When the login works again, gx carries those agents on by itself.

From 10 days before the login ends, an amber strip and a daily notification ask the person to log in again.

The person logs in from the web UI, on any device. gx shows Claude's sign-in link and takes back the code that Claude's page shows. No ssh is needed. A locked keychain is the one case that needs the gx Mac itself, where the person unlocks it in Keychain Access.

Every app-wide notice moves to one shared strip with a tone, an icon, a title, a detail line and buttons.

Terms follow the glossary. A **Claude login** is the subscription sign-in every Claude agent uses. A **Login hold** is a queue agent that waits in place for it. A **Web login** signs a device in to gx and is unrelated.

## User Stories

### Detection

1. As a person using the web UI, I want a strip on every page when Claude is logged out, so that I learn it without connecting to the gx computer.
2. As a person, I want gx to notice a login error from every Claude agent (chats, designs, triage and fix agents, queue tickets, one-offs, merge-conflict agents, recovery agents and headless runs), so that no kind of agent fails unnoticed.
3. As a person, I want gx to confirm an agent's login error with a test request before it declares a logout, so that one bad error does not stop my work.
4. As a person, I want gx to notice a logged-out Claude before any agent fails, so that I can log in before work piles up.
5. As a person, I want a network failure to declare no logout, so that a bad connection does not stop the queue with a wrong cause.
6. As a person, I want a 401 that arrives while Claude says it is logged in to stay unclear for 15 minutes, so that a short outage of Anthropic's token server does not declare a logout.
7. As a person, I want a blocked request (a 403 from the network edge) to count as no logout, so that logging in again is not asked for when it cannot help.
8. As a person, I want gx to notice by itself that the login works again, so that I do not have to tell it.
9. As a person, I want a gx restart to keep the logged-out or locked state, so that work stays held and I get no second notification.
10. As a person with a Mac, I want a locked keychain to show as its own problem with its own fix, so that I do not try to log in when that cannot work.
11. As a person, I want to press "Check again" after I unlock the keychain and see the result, so that I know whether work can restart.
12. As a person, I want an agent that cannot save its renewed login to be treated like a login error, so that its ticket is not finished or merged by mistake.
13. As a person who uses Claude with an API key, Bedrock or no `claude` at all, I want no new Claude login features, so that nothing warns me about a login I do not have.
14. As a person who runs gx on Linux, I want logout detection, the queue hold, the early warning and web login, so that I get the same help without the keychain parts.

### Queue

15. As a person, I want gx to start no new Claude ticket during a logout or a locked keychain, with the reason on each waiting ticket, so that no ticket starts only to fail.
16. As a person, I want Codex tickets, chats and designs to keep working during a Claude logout, so that unrelated work goes on.
17. As a person, I want a queue agent stopped by the login to wait in place without being finished, merged or paused, so that its work is safe.
18. As a person, I want a finish report that the agent sent before the error to count, so that finished work lands.
19. As a person, I want gx to carry stopped queue agents on after the login works again, on both the PTY and the headless runner, so that I press nothing.
20. As a person, I want a ticket whose agent keeps failing while the test request succeeds to pause with a Retry button, so that it does not retry forever.
21. As a person, I want a long-waiting agent to free its queue slot, so that other work can use it.
22. As a person, I want the Agents tab, ticket cards and ticket pages to name why an agent waits, so that I do not mistake it for a stuck agent.
23. As a person, I want no new buttons on a waiting ticket or agent, so that the strip is the one place to act.
24. As a person, I want gx to wait before it starts an agent in the middle of a ticket, so that merge conflicts, recovery and handoffs do not start only to fail.
25. As a person, I want my own Retry on a queue ticket to stay allowed, so that I stay in control.
26. As a person, I want a Login hold to survive a gx restart, so that a restart loses no work.

### Chats and designs

27. As a person, I want the buttons that start fresh Claude work disabled during a logout or locked keychain, with the reason and a fix button beside them, so that I do not start a session that cannot work.
28. As a person or an agent using the CLI, I want the server to refuse those starts with the same reason, so that no path around the buttons exists.
29. As a person, I want my draft kept when a start is blocked, so that I lose no text or images.
30. As a person, I want Restore, my open chat's message box and every Codex session to keep working, so that only impossible work is blocked.
31. As a person, I want a stopped chat or design to say why it stopped and to enable Retry once Retry can work, so that I know my next step.
32. As a person, I want a design's due auto-advance to wait for the login and then send itself, so that an unattended design carries on.

### Early warning

33. As a person, I want an amber strip from 10 days before my login ends, with a safe date, so that I can log in before agents stop.
34. As a person, I want the strip to say how many days are left, then "today", then "may have ended", so that the urgency is clear.
35. As a person, I want to hide the warning for a day, except at the end, so that it does not nag me but I cannot miss it.
36. As a person, I want work to keep running after the date passes while agents still work, so that a date alone stops nothing.
37. As a person, I want a new login to remove the warning, so that gx shows only the new end date.

### Web login

38. As a person, I want to log in from a dialog with two numbered steps, on my phone or any computer, so that I need no ssh.
39. As a person, I want a code that Claude cannot read to show Claude's message and keep the same link, so that I can paste again. A code that Claude's server refuses ends the sign-in as failed (story 41).
40. As a person, I want to see the account and plan after a successful login, so that I know I used the right account.
41. As a person, I want a failed or expired sign-in to say why and offer "Start again", so that I am never stuck.
42. As a person, I want one open sign-in that survives reloads and shows on all my devices until I cancel it or 15 minutes pass, so that I can switch devices in the middle.
43. As a person, I want Cancel to keep my current login, so that trying is safe.
44. As a person, I want a sign-in to open no browser on the gx Mac, so that nothing happens on a screen I am not watching.
45. As a person, I want the sign-in link and code never written to logs, events, tickets or disk, so that my login stays safe.
46. As a person with a locked keychain, I want the dialog to tell me how to unlock it and offer "Check again" instead of a link, so that I do not enter a code that cannot be saved.
47. As a person, I want a gx restart to end an open sign-in and say so, so that I do not wait on a dead one.
48. As a person, I want a Claude login row in Settings that shows the state and lets me log in at any time, so that I can switch accounts or fix a logout gx missed.

### Notifications

49. As a person, I want one notification when Claude is logged out, so that I hear about it away from the web UI.
50. As a person, I want one notification when the keychain is locked, so that I know a visit to the Mac is needed.
51. As a person, I want a warning notification when the strip first appears and one every 24 hours after, so that I do not forget.
52. As a person, I want a notification when the login works again after a logout or lock, so that I know work restarted.
53. As a person in a rest period, I want these notifications delayed and not dropped, so that I still learn of a problem that is still there.
54. As a person, I want a "Claude login" notification kind that I can turn off per channel, so that I choose where I hear it.
55. As a person, I want a tap on the notification to open the Claude login place in Settings, so that I can act at once.
56. As a person, I want no alert for each stopped session after a confirmed logout, and one "Claude login error" alert when the logout is not confirmed, so that I get neither noise nor silence.

### Shared strip

57. As a person, I want every app-wide notice in one style, stacked in a fixed order, so that I can read them at a glance.
58. As a person, I want the moved notices to keep their texts and buttons, so that nothing I rely on disappears.
59. As a person, I want to close the node and skills notices as I could close their toasts, so that they do not take space for good.
60. As a person on a phone, I want notice buttons to wrap under the text, so that nothing is cut off.

## Implementation Decisions

### One Claude login state in the server

- The server owns one Claude login module. It holds the state, runs the checks, runs the sign-in, and tells the scheduler, the session starts, the notifier and the web snapshot.
- The login state is one of: not applicable, logged in, unclear, logged out, keychain locked. Logged out and locked are the two **blocking** states. The early warning is derived from the logged-in state and the end date.
- All checks run with the same environment, home and Claude config folder as gx's agents. gx never reads the stored tokens.
- The state, its cause, the time an unclear period began, which notifications were sent and when are saved in gx's state folder. At server start gx loads the saved state, holds work by it, and checks again.
- Detection runs with no browser open.

### When gx applies

- With no `claude` on the server's PATH, or an `authMethod` other than `claude.ai` or `none`, the state is not applicable. gx runs no further checks and shows no strip, hold, notification or Settings "Claude" group.
- A `claude` on the PATH that never logged in reports `none`, so it counts as logged out and gets the strip, the notification and the blocked starts. This holds also for a person who runs only Codex.
- Before the first successful status read, Settings shows no group. A later failed read keeps the last state.
- macOS and Linux get detection, the queue hold, the early warning and web login. The keychain check and the locked state exist on macOS only.

### Checks

- A **check** runs the keychain check (macOS), then `claude auth status --json`.
- Checks run at server start, every 5 minutes, right after an agent shows a login error, and every 30 seconds while the state is blocking.
- The keychain check runs `security show-keychain-info` on the login keychain under the server's home. Exit 36 or 152 is locked. Exit 0 is unlocked. Any other code is logged and changes nothing.
- A locked result gives the locked state, whatever `auth status` says. gx still reads `auth status`, only to apply the "when gx applies" rule.
- `loginExpiresAt` comes from `auth status`.
- Every keychain check updates the shared login state, including the one before a sign-in starts.

### The test request

- The test request is a small Claude call: print mode, the `haiku` model, no session persistence, no tools, no setting sources, strict MCP config, the system prompt "Reply ok", and the prompt "Reply ok". It asks for verbose stream-json output, so the final assistant line carries the error name.
- Every trigger of the test request runs a full check first, or uses the check that raised it. A locked result gives the locked state and skips the test request.
- A test result never moves the locked state to logged out unless the keychain check of the same pass said unlocked. gx drops a result when a later check found the keychain locked.
- One test request runs at a time. A second trigger joins the running one. gx stops a test request after 3 minutes and treats it as unclear.
- The result is **success**, **login error** or **unclear**. A login error is a final error of `authentication_failed`, a status 401, or `oauth_refresh_store_refused`. A status 403 or `network_edge_blocked` is never a login error. Every other failure is unclear. gx ignores the `api_retry` lines.
- gx reads `auth status` after a failed test request, and classifies a 401 by that later read.
- Triggers: an agent shows a login error; `auth status` changes from logged out to logged in; `loginExpiresAt` changes; `auth status` says logged out while gx has declared nothing; a web sign-in succeeds; "Check again".

### Declaring and ending

- A login error with no status, or with `auth status` saying logged out, declares the logout at once.
- A 401 with `auth status` saying logged in gives the **unclear** state. It has no strip, hold on new tickets or notification. gx tests every 5 minutes. The first such failure at or after 15 minutes from the start declares the logout. A success ends the unclear state. An unclear result in between changes neither the state nor the start time.
- A save error (`oauth_refresh_store_refused`) from an agent makes gx run the keychain check at once. A locked keychain gives the locked state. Otherwise the test request, retry and pause rules apply. A save error from the test request has no status, so it declares the logout at once.
- A success ends the logged-out state. While the state is blocking, the keychain is unlocked and `auth status` says logged in, gx tests every 5 minutes until a success or a new state.
- An unlock found by a routine check follows the same result rules as "Check again" below.
- A trigger that got an unclear result is tried again at the next check.
- "Check again" runs the keychain check, then `auth status`, then the test request. Still locked gives "Still locked." A logged-out result switches to the logged-out state. Success clears the state. An unclear test result keeps the current state and shows "Could not check the login. gx tries again."

### What counts as an agent's login error

- gx reads the session transcript, plus the stream-json output of headless runs (`is_error` and the assistant error). It does not read the terminal screen.
- Only the error that ends the session's own latest turn counts. A subagent's error alone does not.
- One error line starts at most one check, one alert and one hold step. An old error line that stays last in a transcript starts nothing again.
- This replaces today's chat check, which misses errors with no status.

### The queue hold

- A blocking state holds claiming of Claude tickets in the same place as the rate-limit hold. It is not a person's queue pause, has no Resume button, and lifts by itself.
- The login reason ranks after "harness missing" and before the rate-limit and usage-limit reasons. It also holds an answered ticket that needs a new agent.
- The explain verdict and the web line are "waiting for Claude login" or "waiting: the keychain on the gx Mac is locked".
- Codex tickets keep running. Automatic recovery on Claude is held. A manual Retry stays allowed.

### Login hold

- Every Claude agent the queue starts can be held, including one-offs, merge-conflict agents and recovery agents, on both runners.
- The hold comes before the finish checks, as the rate-limit hold does. The ticket is not paused, finished or merged. A finish report sent before the error still counts.
- A locked keychain does not stop a running agent. An agent is held only when it shows a login error.
- A held agent gets no stall nudge and none of the stalled, zero-commit or pane pauses. The hold has no time limit.
- When a blocking state ends, or a test request succeeds in the unclear state, gx sends `continue` at once. A held agent whose process died is resumed with `claude --resume`. The headless runner gains resume, which it ignores today. A failed resume starts a fresh agent on the same branch.
- When a test request succeeds and an agent ends its turn with a login error (without a blocking state ending first, or after that first `continue`), gx sends `continue` after 1, 2 and 4 minutes. If the third one also ends in a login error, gx pauses the ticket as `blocked-pane`. The immediate `continue` is not one of the three. The count resets after a turn that ends without a login error, and when a blocking state is declared.
- The pause text is gx's own: "Claude login error: the agent still fails after 3 tries. Retry to start it again." followed by the error name and status. It never copies Claude's message, which names a terminal command.
- A test request with no clear answer keeps the agent held.
- A held run frees its slot by the rule for a run that waits for an answer (`waiting-slot-grace`, within `max-released-agents`). It takes the slot back at once when it continues, even over the limit.
- During a blocking state gx starts no agent inside a running ticket: merge conflict, recovery, context handoff, crash retry, resume or answered restart. The ticket shows the login line, frees its slot by the same rule, and gx starts the agent when the login works.
- A restart of gx keeps holds: it reattaches live agents and sends `continue` if the login came back meanwhile.

### Display of held work

- Chips use the pause mark and color of a rate-limited agent: "Logged out", "Keychain locked", or "Claude login error" (unclear state, or gx retrying after a successful test).
- The ticket card and ticket page line is "waiting for Claude login", "waiting: the keychain on the gx Mac is locked", or "Claude login error".
- Waiting tickets and agents get no new button, no attention badge and no count. The freed slot is not shown. Sending a message to a waiting queue agent is off.

### Session starts

- In a blocking state the server refuses every new Claude session at one place, whoever asks: web, CLI or an agent. The refusal message is the state's title: "Claude is logged out" or "The keychain on the gx Mac is locked". The refusal reasons are `claude-logged-out` and `claude-keychain-locked`.
- Disabled with that title and a button beside them ("Log in to Claude", or "Check again" when locked): New chat start, chat draft Start (forks included), design draft Start, a design's Continue, Start Design on a backlog, Triage start and Continue, Fix agent (ticket and migration), Start cleanup agent, "New session" in the failure box, agent handoff, and the model switch of a Claude chat or design.
- The server also refuses the cleanup agent, though it files a one-off. Other one-offs and Schedules are still accepted and wait in the queue.
- A start whose chosen harness is Codex stays enabled. Drafts stay saved.
- Restore stays allowed, including the restore of live sessions at server start. The message box of an open chat stays enabled.
- The test request, the status read, the sign-in and the slash-command listing are not sessions and are never refused.
- In the unclear state nothing is blocked.
- A due auto-advance waits, the design shows "Auto-advance is waiting for the Claude login.", and gx sends it once the state is no longer blocking.

### Failure box

- Every Claude session outside the queue that ends a turn with a login error shows the failure box (chat, design, triage, fix agent). Its title is also the session's failure label.

| State | Title | Text | Retry | Fix button |
| --- | --- | --- | --- | --- |
| Logged out | Claude is logged out | Log in to Claude, then Retry. | disabled | Log in to Claude |
| Locked | The keychain on the gx Mac is locked | Unlock “login” in Keychain Access on the gx Mac, then Retry. | disabled | Check again |
| Unclear, or no logout declared | Claude login error | Retry to continue. | enabled | none |
| Login works again | Claude login error | Claude login works again. Retry to continue. | enabled | none |

- gx sends nothing to a chat or design by itself, apart from a due auto-advance.
- The old text "Run `claude /login` on this computer" goes away.

### Early warning

- The warning exists while the state is logged in or unclear, `loginExpiresAt` is set, and it is 10 days away or less. The lead time is fixed.
- The **shown date** is `loginExpiresAt` minus 3 days, as a date in the gx computer's time zone. The server computes the date and the day count.
- Before the shown date the title is "Claude login may end in N days", where N is the time left to the shown date rounded up to whole days ("1 day" in the singular). The detail is "Log in again before Dec 26 so agents keep running."
- On the shown date: "Claude login may end today" / "Log in again now so agents keep running."
- After it: "Claude login may have ended" / "Log in again so agents keep running."
- The button is "Log in again". A close button exists only before the shown date. It hides the strip on that browser for one day, never past the start of the shown date. A new end date cancels the hide.
- A blocking state replaces the warning. A new login removes it, and the new end date gets its own.
- A passed date holds no work.

### Web sign-in

- The server runs at most one sign-in, with `claude auth login` on pipes, set up so no browser opens. A probe showed this command prints the link and reads the code (from prototype):

```
BROWSER=/usr/bin/true CLAUDE_CODE_FULL_SIGN_IN_LINK=1 \
  claude --settings '{"env":{"BROWSER":"/usr/bin/true"}}' auth login
```

- The link is the line after "If the browser didn't open, visit:". The code goes to stdin. A line that Claude's own parser rejects (for example one with no `#`) leaves the process running and prints Claude's message, which gives the bad-code state with the same link. A well-formed code that Claude's server refuses exits 1, so the link is dead: the dialog shows "Login failed" with Claude's reason and "Start again". "Login successful." with exit 0 is success. Every exit 1 is failure, with Claude's reason.
- After a code is sent, gx first removes Claude's paste prompt (`Paste code here if prompted > `) from the start of a printed line, because a message can follow the prompt on the same line. A line that then starts with `Couldn't log in:` or `Login successful.` keeps the checking state, and the process exit decides the result. Any other line printed while the process lives is the bad-code state.
- Closing stdin does not end the process. Cancel and the 15-minute limit kill it. gx kills it on shutdown and kills a leftover one at start.
- Opening the dialog starts a sign-in when none is open, and shows the open one otherwise. A start request while one is open returns it.
- The dialog's close button only hides it. "Cancel sign-in" ends the sign-in, closes other open dialogs and keeps the current login. The 15 minutes count from the start.
- While a code is being checked, a second code is refused.
- An end result (success, failed, expired) shows to the dialogs that were watching that sign-in. A dialog opened later starts a new one.
- No link within 60 seconds of the start ends the sign-in as failed.
- A gx restart shows "Login failed", "gx restarted. Your login did not change." and "Start again" in an open dialog.
- Before a start gx runs the keychain check. A locked keychain shows the locked dialog with no link. A check that finds the keychain locked during a sign-in stops the sign-in and switches the dialog to locked.
- "Check again" in the locked dialog follows the check rules. A logged-out result switches the dialog to a new sign-in. Success shows the success state. "Still locked." or "Could not check the login. gx tries again." shows under the instruction.
- Success shows the account email and plan from `auth status` and sends the test request at once. The success state shows even if that test is not yet a success, and the strip stays until one is. "Paused tickets start again by themselves." shows only when a Claude ticket was waiting for the login.
- The routes (start, code, cancel, read, "Check again") are web-only behind the web login, with no CLI verb (ADR 0028). Their refusal reasons are `claude-keychain-locked` (a code sent while the keychain is locked), `sign-in-checking` (a second code during a check) and `no-sign-in` (a code or a cancel with no open sign-in).
- The snapshot carries the login state and that a sign-in is open. The link is served only by a web-only route. The link and code are never written to logs, events, tickets or disk, nor to browser storage. gx logs none of the sign-in process output. No extra password step is asked.

### Dialog and Settings

- The dialog and Settings row follow the stored mock of the dialog, including its texts, with one exception. The problem line in the bad-code state and Claude's reason in the failed state show Claude's printed text word for word. The mock's texts in those two places are samples. On a phone the dialog is a bottom sheet.
- Settings has a "Claude" group with one row "Claude login", a state chip, a detail line and one button. On a phone it sits on the Settings home above "Account". On a computer a "Claude login" entry in the sidebar's Account block opens it. The route name is the implementer's choice.
- Chip, in this order of priority: "Keychain locked" (button "Check again"), "Signing in" (button "Continue sign-in"), "Logged out" (button "Log in to Claude"), "May end Dec 26" or after the shown date "May have ended" (button "Log in again"), "Logged in" (button "Log in again"). The unclear state shows by the login's end date, as logged in or ending.

### Notifications

- A new kind "Claude login" (name and channel row), checked on new installs. A new one-time config migration with its own marker adds it to every saved channel kind list. It never runs twice, so a later uncheck stays.
- Title and body are the same on every channel:

| Case | Title | Body |
| --- | --- | --- |
| Logged out | 🔑 Claude is logged out | Claude tickets are paused until you log in. |
| Locked | 🔒 The keychain on the gx Mac is locked | gx starts no new Claude tickets. On the gx Mac, unlock “login” in Keychain Access. |
| Ending (first and daily) | ⏳ Claude login may end in N days | Log in again before Dec 26 so agents keep running. |
| Shown date | ⏳ Claude login may end today | Log in again now so agents keep running. |
| Date passed | ⏳ Claude login may have ended | Log in again so agents keep running. |
| Restored | ✅ Claude login works again | Claude tickets can run again. |

- These are server notices to the global destination. Logout and locked count as "work is stopped". Newer replaces older on phone and desktop. A tap, and a link line on Telegram and Slack, open the Claude login place in Settings and start no sign-in. With no web URL there is no link.
- Logout and locked each send once per episode. A change from logged out to locked sends locked once. A change from locked to logged out sends logged out once. A restart sends nothing again.
- Restored follows the end of a logout or lock, and only if that notification was sent. Warnings alone get none.
- Warnings go out when the strip first appears and every 24 hours until a new login or a blocking state, also after the date passes. Hiding the strip stops none of them. After a restart or a blocking state, gx sends one warning if 24 hours have passed since the last, and otherwise waits. Missed days are not sent.
- During a rest period gx keeps these notifications. The login module listens for the rest end and then sends the current one if its cause still holds. The notifier keeps no queue. The next daily warning comes 24 hours after that send.
- The per-session "Claude login needed" alert waits for the test result. A blocking state drops it. Otherwise it is sent once, as a session alert that reads "Claude login error".

### Shared strip

- One strip component takes a tone, an icon, a title, an optional detail, optional buttons and an optional close button, in the look of the stored strip mock: one row per notice, a 4px left border and background in the tone color. All notices show.
- Order: Offline, the Claude notice (logged out, locked or ending), Migrating tickets, disk, failed migration, Node missing, skills problem, New version.
- Tones: red for logged out, locked, disk held and failed migration. Amber for offline, migrating, disk low, ending, node and skills. Blue for New version.
- Offline, Migrating, disk, failed migration and New version move onto it. The Node missing and skills toasts become strip rows. Only those two and the early warning have a close button. A closed Node missing row returns on reload. A closed skills row returns when its text changes or on reload.
- Moved notices keep today's full text, including command lines. Node missing and failed migration therefore still show a terminal command. This is the one exception to the web-first rule, and gx:follow-ups/1153 covers a web fix.
- The three Claude notices take their texts from the dialog mock, which replaces the placeholders in the strip mock.

### Schema, pauses and docs

- The Login hold adds a run-log event. Its name is the implementer's choice. The change adds a new named no-op migration step and updates the schema snapshot. No new pause kind, ticket field, status or section.
- The notification kind needs the config migration above.
- Glossary: edit **Rest period**. Claude login notifications are the exception to "never sends the held-back events later": gx sends the current one when the rest ends if its cause still holds.
- ADR 0028: add the five web-only sign-in routes, with their refusal reasons as public contract, and the session start refusals `claude-logged-out` and `claude-keychain-locked`.
- ADR 0042: the hold is a new way into the existing `blocked-pane` pause. gx cannot recover on its own because the test request proves the login works and three `continue` tries still failed. The web Retry button ends the pause. The Login hold and the queue hold are not pauses.
- No new TUI screen or TUI work. No new user-facing config key; the config migration adds one marker key.

## Testing Decisions

- A good test drives gx from outside and checks what a person or a CLI sees: pages, command output, ticket status, notifications sent and processes started. It does not assert on internal state.
- **First seam: the `claude` and `security` programs on the server's PATH.** All new login facts come from what these two programs report. The existing fake Claude gains `auth status`, `auth login`, the test request and login-error turns on both runners. A fake `security` answers the keychain check. Server tests and the web fixture share them. This is the highest seam, and it runs the real server, scheduler, runners and notifier.
- **Second seam: the login clock.** The login module owns it. It covers check intervals, the unclear window, the sign-in limits, warning and reminder timing and the Login hold retry delays. The web fixture moves it through a test-only environment file, as it does for the disk and rate-limit release files. It exists because a running fixture has to skip minutes and days.
- The slot grace does not use the login clock. The fixture sets the existing `execution-queue.waiting-slot-grace` short with `--config`.
- Server tests set the platform and every login timing through test-only server options, so both platforms and the 30-second, 5-minute, 15-minute, 24-hour and retry rules run fast on any machine. Tests never reach the real keychain or Claude config.
- The web fixture gains a `claude-login` scenario and an `app-notices` scenario, described in Verification, with control commands that change what the fakes report and move the login clock.
- Modules tested: the login module (state rules, checks, sign-in, warning and notification timing), the scheduler hold and Login hold, session start refusals, the config migration, and the web strip, dialog, Settings row, failure box and disabled buttons.
- Component and text rules go in Vitest. Server rules go in Go tests. New browser flows are limited to the three listed in Verification, and the flow budget rises by that number.
- Prior art: the rate-limit hold tests, the scheduler claim and explain tests, the fake `gh`, the disk fixture controls, the notification kind config migration tests, and the failure banner and disk strip component tests.

## Verification

All checks run against a temporary gx server started with `go run ./testutil/gxfixture <scenario>`. None runs under load.

The new scenario `claude-login` seeds project `demo` with: a queued epic `login-epic` whose ticket 01 runs a fake Claude agent and whose ticket 02 is queued behind a limit of one Claude agent; a Codex epic `codex-epic` with a running and a queued ticket; a Claude chat `login-chat`; a Codex chat; an ended Claude chat; and a Claude design `login-design` with auto-advance on. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Its shapes are `ok`, `logged-out`, `locked`, `ending` (the login ends just under 10 days ahead) and `no-subscription`. It captures notifications and logs every fake `claude` and `security` call with its arguments. Its control command is `gxfixture claude <pid> <action>`:

- `login ok|logged-out`, `keychain locked|unlocked`, `auth-method claude.ai|api-key|missing`
- `api ok|logged-out|refresh-401|edge-403|unreachable|save-refused`, which sets what test requests and agent turns report
- `turn <session or ticket>`, which makes that fake agent run its next turn, and `agent-fail <ticket> on|off`, which fails its turns while test requests succeed
- `die <ticket>`, which kills that agent's process
- `login-ends <days>`
- `sign-in ok|hold-link|hold-code|bad-code|refused-code|fail|no-link`; with `bad-code` the process prints "That doesn't look like the full code. Copy all of it, including the # in the middle." after the paste prompt and keeps waiting, and with `refused-code` it prints "Couldn't log in: That code wasn't accepted. It may be incomplete, expired, already used, or from an earlier sign-in attempt. Sign in again to get a new code." on stderr, waits a moment and exits 1
- `advance <duration>`, which moves the login clock, including check intervals, retry delays, the 15-minute limits, warning timing and the 24-hour reminder

The new scenario `app-notices` has shapes `stacked` (logged out, low disk and a newer web build), `node-missing`, `skills-problem`, `new-version` and `failed-migration` (a blocked migration of project `gx`).

The three new browser flows live in a new file `claude-login.e2e.ts`: **Claude logout and recovery**, **Claude web sign-in** and **Claude locked keychain and early warning**.

Strip on every page and detection by agent kind (stories 1 to 4)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- New flow "Claude logout and recovery" on `claude-login`, shape `ok`: run `api logged-out` and `login logged-out`, then `turn` the agent of `demo:login-epic/01`. Pass: the strip "Claude is logged out" / "Claude tickets are paused until you log in." with "Log in to Claude" shows on the Epics page, an epic page, a ticket page, the Agents page, the design page, Stats and Settings.
- Story 2, Go server tests: a login error from each of a chat, a design, a triage session, a fix agent, a queue ticket, a one-off, a merge-conflict agent, a recovery agent and a headless run starts one test request and, when it fails, gives the logged-out state. A subagent error alone starts none. The same error line read again starts none.
- Story 3: on `claude-login`, shape `ok`, with `api ok` and `agent-fail demo:login-epic/01 on`, `turn` the agent. Pass: one test request in the call log, no strip, and `gx server tickets explain demo:login-epic/02` does not say "waiting for Claude login".
- Story 4: on a fresh `claude-login`, shape `ok`, with no agent turn, run `api logged-out`, `login logged-out`, `advance 5m`. Pass: one test request, the strip shows, and `gx server tickets explain demo:login-epic/02` says "waiting for Claude login".

Which errors declare (stories 5 to 7)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- Go server tests with the fake claude: a test request that reports a connection failure, that hangs past 3 minutes, or that hits a rate limit declares nothing. A 403 and `network_edge_blocked` start no test request. A login error with no status declares at once. A 401 with status logged out declares at once.
- Go server tests for story 6: a 401 with status logged in gives no strip, hold or notification; tests repeat at 5, 10 and 15 minutes; the failure at 15 minutes declares; a success at 10 minutes ends the unclear state; an unreachable result at 10 minutes does not reset the start; a restart keeps the start time.
- Story 6 on `claude-login`, shape `ok`: run `api refresh-401`, `turn demo:login-epic/01`. Pass: the Agents tab chip reads "Claude login error", no strip, and `gx server tickets explain demo:login-epic/02` names no login reason. Run `advance 15m`. Pass: the logged-out strip shows. Run `api ok`, `advance 5m`. Pass: the strip goes and the agent gets `continue`.

Restored login and restart (stories 8 to 9)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- New flow "Claude logout and recovery" on `claude-login`, shape `logged-out`: run `login ok`, `api ok`, `advance 30s`. Pass: one test request, the strip goes, `gx server tickets explain demo:login-epic/02` no longer says "waiting for Claude login", and the captured notifications hold one "Claude login works again".
- Go server tests: a changed `loginExpiresAt` starts a test request; with status logged in and a failing test, gx tests again every 5 minutes; a server restart in the logged-out and locked states keeps the hold from the first claim pass and sends no notification.

Locked keychain (stories 10 to 11)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- New flow "Claude locked keychain and early warning" on `claude-login`, shape `locked`: pass when the strip reads "The keychain on the gx Mac is locked" / "gx starts no new Claude tickets. On the gx Mac, open Keychain Access and choose “Unlock Keychain “login”…”. The keychain may still use an old Mac password." with "Check again", and Settings shows the chip "Keychain locked".
- Press "Check again". Pass: "Still locked." shows. Run `keychain unlocked`, `api unreachable`, press "Check again". Pass: "Could not check the login. gx tries again." shows and the state stays. Run `api ok`, press "Check again". Pass: the strip goes.
- Start `claude-login`, shape `locked`, again with `login logged-out`, `api logged-out`, `keychain unlocked`. Pass: "Check again" switches to the logged-out strip, and one logged-out notification is sent.
- Go server tests: exit 36 and 152 are locked, 0 is unlocked, another code changes nothing; the unlock is noticed within 30 seconds without a press.
- Go server test: an agent login error while the keychain is locked, with the state still logged in, runs no test request, gives the locked state, and sends one locked notification and no logged-out one. A locked check before a sign-in sets the locked state.

Save error, who it applies to and Linux (stories 12 to 14)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- Go server tests for story 12: a queue agent ending with `oauth_refresh_store_refused` is held and neither finished nor merged, and a chat shows the failure box; the keychain check runs first; locked gives the locked state; unlocked with a failing test gives logged out.
- Story 13 on `claude-login`, shape `no-subscription`: with `auth-method api-key`, and again with `auth-method missing`, then `keychain locked` and `advance 5m`, pass when there is no strip, no Settings "Claude" group, no "Claude login" entry in the sidebar, no captured notification and no refused start. A Go test covers: no group before the first status read, and a failed later read keeps the last state.
- Story 14, Go server tests with the platform set to Linux: detection, queue hold, warning and sign-in behave as on macOS, `security` is never called and the locked state never appears.

Queue hold (stories 15 to 16, including 25)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- On `claude-login`, shape `logged-out`: `gx server tickets explain demo:login-epic/02` says "waiting for Claude login", the same line shows on its card and ticket page, and no Claude agent starts. `codex-epic` starts its queued ticket and the Codex chat answers a message. In shape `locked` the line is "waiting: the keychain on the gx Mac is locked".
- Go server tests: the login reason ranks after "harness missing" and before rate-limit and usage-limit reasons; an answered ticket that needs a new agent waits; automatic recovery on Claude is held; a manual Retry starts.

Login hold and carrying on (stories 17 to 19, including 24, 26)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- New flow "Claude logout and recovery" on `claude-login`, shape `ok`: the agent of ticket 01 commits, then run `api logged-out`, `login logged-out` and `turn demo:login-epic/01`. Pass: the ticket stays claimed, its branch is not merged and no pause shows. After `login ok`, `api ok`, `advance 30s`, the agent receives `continue` and the ticket finishes.
- Go server tests on both the PTY and the headless runner: a finish report sent before the error lands; a held agent gets no stall nudge or stall, zero-commit or pane pause; a dead process is resumed with `claude --resume` after login; a failed resume starts a fresh agent on the same branch; a locked keychain holds only an agent that shows an error.
- Story 24, Go server tests: during logged out and locked, a merge conflict, a recovery, a context handoff, a crash retry and an answered restart start no agent, the ticket shows the login line, and the agent starts when the login works.
- Story 26, Go server tests: restart during a hold with a live agent and with a dead one; with the login back before the start, `continue` is sent or the session resumed.

Retries, pause and slot (stories 20 to 21)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- On `claude-login`, shape `ok`: run `agent-fail demo:login-epic/01 on`, `turn demo:login-epic/01`, then `advance 1m`, `advance 2m`, `advance 4m`. Pass: three `continue` messages, then a `blocked-pane` pause whose text starts "Claude login error: the agent still fails after 3 tries." and names no command, with a Retry button on the web that ends it.
- Go server tests: the immediate `continue` after a blocking state is not counted; a clean turn resets the count; a held run frees its slot after `waiting-slot-grace`, at most `max-released-agents` are freed, and it takes its slot back over the limit.

Held display (stories 22 to 23)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- On `claude-login`, shape `ok`, after a failed turn of ticket 01 during `api logged-out`, `login logged-out`: the Agents tab chip reads "Logged out" with the pause mark, the ticket card and ticket page read "waiting for Claude login", there is no new button, no attention badge or count, and the message box of that agent is off. With `keychain locked` instead: chip "Keychain locked", line "waiting: the keychain on the gx Mac is locked". With `api refresh-401`, and with `agent-fail demo:login-epic/01 on` under `api ok`: chip and line "Claude login error". `advance 10m` changes no text.

Blocked starts (stories 27 to 30)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- On `claude-login`, shape `logged-out`: each of these is disabled with the note "Claude is logged out" and a "Log in to Claude" button: New chat start, a chat draft's Start, a design draft's Start, the Continue of `login-design`, "New session" in a failure box, and the model switch on `login-design`. In shape `locked` the note is "The keychain on the gx Mac is locked" and the button "Check again".
- Vitest, with the same two notes and buttons: a forked chat draft's Start, Start Design on a backlog, Triage start and Continue, Fix agent on a paused ticket and on a failed migration, "Start cleanup agent", agent handoff and the model switch of a Claude chat.
- Story 28: on `claude-login`, shape `logged-out`, `gx agents create --project demo --harness claude` exits non-zero and prints "Claude is logged out", and `gx server cleanup-agent --project demo` is refused with the same text. Go server tests: the model switch, `gx agents fix`, an agent handoff and every other session start path are refused with that text, and the status read, test request, sign-in and command listing are not.
- Story 29: type in a chat draft with an image, see Start disabled, reload. Pass: the text and image are still there.
- Story 30: Restore on an ended Claude chat works, the message box of `login-chat` stays enabled, `gx agents create --project demo --harness codex` succeeds, and a Codex draft's Start is enabled. With `api refresh-401`, no start is blocked. A Go test covers restore at server start.

Failure box and auto-advance (stories 31 to 32)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- Vitest for the failure box, one case per row. Logged out: "Claude is logged out" / "Log in to Claude, then Retry.", Retry disabled, "Log in to Claude". Locked: "The keychain on the gx Mac is locked" / "Unlock “login” in Keychain Access on the gx Mac, then Retry.", Retry disabled, "Check again". Unclear or not declared: "Claude login error" / "Retry to continue.", Retry enabled. Login works again: "Claude login error" / "Claude login works again. Retry to continue.", Retry enabled.
- New flow "Claude logout and recovery" on `claude-login`, shape `ok`: run `api logged-out` and `login logged-out`, send a message to `login-chat`, see the logged-out box, run `login ok`, `api ok` and `advance 30s`, see the box "Claude login error" / "Claude login works again. Retry to continue.", press Retry. Pass: the chat answers. No text anywhere says "claude /login", and gx sent the chat nothing before Retry.
- Story 32: start `claude-login`, shape `ok`, with a short `--auto-advance-delay` that still leaves time for the next commands. Run `turn login-design` under `api ok` so its next step becomes due. Before the countdown ends, run `api logged-out`, `login logged-out`, `advance 5m`. The countdown does not follow the login clock. Pass: after the countdown ends, "Auto-advance is waiting for the Claude login." shows and nothing is sent. After `login ok`, `api ok`, `advance 30s`, the step is sent once.

Early warning (stories 33 to 37)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- New flow "Claude locked keychain and early warning" on `claude-login`, shape `ending`: pass when the amber strip reads "Claude login may end in 7 days" / "Log in again before <shown date> so agents keep running." with "Log in again" and a close button. Close it, reload: still hidden. A second browser context still shows it. Move the browser clock 24 hours and run `advance 24h`: it shows again.
- Run `advance` to the shown date: "Claude login may end today" / "Log in again now so agents keep running.", no close button. One day later: "Claude login may have ended" / "Log in again so agents keep running.", no close button, and `gx server tickets explain demo:login-epic/02` names no login reason.
- Run `sign-in ok` and `login-ends 30`, then sign in from the strip. Pass: the strip goes.
- Go tests: no warning at more than 10 days or with no `loginExpiresAt`; day counts round up, "1 day" is singular; "today" follows the gx computer's time zone; a hide ends at the start of the shown date; a new end date cancels a hide; a logout or lock replaces the warning.

Sign-in dialog (stories 38 to 41)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- New flow "Claude web sign-in" on `claude-login`, shape `logged-out`, at 390px and 1280px: "Log in to Claude" opens the dialog with "1. Sign in on Claude's page" (Open sign-in page, Copy link) and "2. Paste the code that page shows" (code field), with "Cancel sign-in" and "Log in". "Log in" is disabled while the field is empty. At 390px it is a bottom sheet.
- With `sign-in bad-code`, a code shows "That doesn't look like the full code. Copy all of it, including the # in the middle.", the link stays the same and the process lives. With `sign-in refused-code`, a code shows "Login failed" with "Couldn't log in: That code wasn't accepted. It may be incomplete, expired, already used, or from an earlier sign-in attempt. Sign in again to get a new code." and "Start again", the process is gone, and "Start again" shows a new link. With `sign-in ok`, the dialog shows "Logged in to Claude", the account, the plan and "Paused tickets start again by themselves.", and one test request is logged. On shape `ok`, where no ticket waits, "Log in again" in Settings and a successful code show success without that last line.
- With `sign-in fail`, "Login failed" shows Claude's reason with "Start again". With `advance 15m`, "Sign-in expired" and "A sign-in stays open for 15 minutes. Your login did not change." show with "Start again", and the process is gone. With `sign-in no-link`, `advance 60s` gives "Login failed". "Start again" opens a new sign-in each time.
- Go test: success with a failing test request shows success while the logged-out state stays.
- Go test: with `refused-code` and its delay between the line and the exit, the sign-in never reports the bad-code state and ends as failed with Claude's reason.

One sign-in (stories 42 to 43, including 47)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- New flow "Claude web sign-in" on `claude-login`, shape `logged-out`: open the dialog, close it, reload, and open it in a second browser context. Pass: the same link, one `auth login` process in the call log, and Settings shows "Signing in" with "Continue sign-in". "Cancel sign-in" in one closes both, kills the process and leaves the login unchanged. Opening again starts a new one.
- Story 47: with a sign-in open, restart the fixture's server. Pass: the dialog shows "Login failed", "gx restarted. Your login did not change." and "Start again", and no old `auth login` process lives. Go tests cover killing on shutdown and a leftover process at start.
- Go tests: a second code during a check is refused; the 15 minutes count from the start.

Safety of the sign-in (stories 44 to 45)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- Go server test: the `auth login` call has `BROWSER=/usr/bin/true`, `CLAUDE_CODE_FULL_SIGN_IN_LINK=1` and the `--settings` value that sets `BROWSER`, and the fake browser opener is never run.
- Go server test: after a bad code, a refused code, a success, a failure and a cancel, neither the link nor the code appears in the server log, the run logs, the events, the snapshot, the ticket store or any file under the state folder. The sign-in routes answer 404 or refuse without the web login, and have no CLI verb.
- Browser check in the flow "Claude web sign-in" on `claude-login`, shape `logged-out`, after a code is sent: `sessionStorage` and `localStorage` hold neither link nor code.

Locked dialog (stories 46 to 46)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- New flow "Claude locked keychain and early warning" on `claude-login`, shape `ok`: run `keychain locked` and, before any `advance`, press "Log in again" on the Settings "Claude login" row. Pass: the dialog shows "The keychain is locked", the instruction to "Unlock Keychain “login”…" in Keychain Access, "Claude cannot save a new login until then. The keychain may still use an old Mac password.", "Close" and "Check again", with no link and no `auth login` call. After `keychain unlocked`, `login logged-out` and `api logged-out`, "Check again" shows the link step. In a second run, after `keychain unlocked` with `login ok` and `api ok`, it shows success.
- Run `keychain locked` during an open sign-in and `advance 5m`. Pass: the process dies and the dialog shows the locked state.

Settings row (stories 48 to 48)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- On `claude-login`: the "Claude" group row "Claude login" shows, by state: "Logged in" with the account and plan and "Log in again"; "Signing in" with "A sign-in is open." and "Continue sign-in"; "May end <shown date>" and later "May have ended" with "Log in again"; "Logged out" with "Claude tickets are paused." and "Log in to Claude"; "Keychain locked" with the unlock instruction and "Check again". On a phone the group is above "Account" on the Settings home. On a computer the sidebar's Account block has "Claude login".
- From "Logged in", "Log in again" opens a sign-in, and a success shows the new account. Vitest covers the chip priority.

Notifications (stories 49 to 53)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- Go server tests on all five channels, with these exact texts: "Claude is logged out" / "Claude tickets are paused until you log in."; "The keychain on the gx Mac is locked" / "gx starts no new Claude tickets. On the gx Mac, unlock “login” in Keychain Access."; "Claude login may end in N days" / "Log in again before <shown date> so agents keep running."; "Claude login may end today" / "Log in again now so agents keep running."; "Claude login may have ended" / "Log in again so agents keep running."; "Claude login works again" / "Claude tickets can run again."
- Cases: one per logout and per lock however many agents fail; logged out to locked and back each send once; none repeats after a restart; restored only after a sent logout or lock; the first warning, then every 24 hours, also past the date, stopped by a new login or a blocking state; no backlog after 3 days off; a hidden strip stops none.
- Rest period cases: a logout, a lock, a warning and a restore are sent when the rest ends if still true; a problem that ended during the rest sends neither its notice nor a restore; the next warning is 24 hours after the delayed send.
- On `claude-login`, shape `ok`: run `api logged-out`, `login logged-out` and `turn demo:login-epic/01`, and see exactly one captured logout notification. Run `login ok`, `api ok` and `advance 30s`, and see exactly one captured restore.

Kind, tap target and session alerts (stories 54 to 56)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `claude-login` seeds project `demo` with Claude epic `login-epic` (ticket 01 running, ticket 02 queued behind a limit of one Claude agent), a Codex epic `codex-epic`, a Claude chat `login-chat`, a Codex chat, an ended Claude chat and a Claude design `login-design`. In shapes `logged-out` and `locked` no Claude agent runs and both `login-epic` tickets wait. Short commands such as `api ok` or `advance 5m` are actions of `go run ./testutil/gxfixture claude <pid> <action>`.
- Go config tests: a config file with saved kind lists gains "claude-login" in each of Desktop, Web toast, Telegram, Slack and Push once; an uncheck made later survives a restart; a new install has it checked. `gx config get notification-channels.push.kinds` on the fixture lists it.
- Settings, Notifications, on `claude-login`: a "Claude login" row exists for the five channels. With Push unchecked, a logout sends no push.
- Go tests: the web toast, push and desktop notice target the Claude login place in Settings, Telegram and Slack carry that link, no web URL gives no link, and the notices share one tag. In the flow "Claude logout and recovery" on `claude-login`, shape `ok`, with `api logged-out`, `login logged-out` and a `turn` of ticket 01, a tap on the web toast opens that place and starts no sign-in.
- Go tests for story 56: a confirmed logout sends no per-session alert; a login error with a successful or unclear test sends one session alert reading "Claude login error" per error; queue agents send none.

Shared strip (stories 57 to 60)

- Fixture: `go run ./testutil/gxfixture --shape <shape> <scenario>`. `app-notices` shapes are `stacked` (logged out, low disk, newer web build), `node-missing`, `skills-problem`, `new-version` and `failed-migration`.
- On `app-notices`, shape `stacked`, with the browser set offline: rows in the order Offline, Claude is logged out, disk low, New version. Vitest covers the full order Offline, Claude notice, Migrating tickets, disk, failed migration, Node missing, skills problem, New version, and the tones: red for logged out, locked, disk held and failed migration; amber for offline, migrating, disk low, ending, node and skills; blue for New version.
- Existing disk flows (`disk.e2e.ts`, scenario `disk-low`) pass on the new strip: low, held, "Clean now", disabled while cleaning, and the failure line. Existing migration flows (scenarios `migrate-held` and `migrate-broken`) pass: "Migrating tickets", and the failed row with "Retry migration", "Fix agent" and its command line. The existing restart flows pass with "New version, reload" and "Reload".
- On `app-notices`, shapes `node-missing` and `skills-problem`: the row shows today's full text and no toast. Close it. Pass: it stays closed during the visit and returns on reload. Vitest covers a changed skills text reopening the row.
- At 390px on `app-notices`, shapes `stacked` and `failed-migration`: buttons sit under the text and the page does not scroll sideways.

**Mock states**

Dates, day counts, the account, plan, link, code, disk values and error texts in the mocks are sample values. The compared parts are layout, tone, texts and buttons. Mock states of the strip mock marked "replaced" take their Claude texts and buttons from the named state of the dialog mock.

- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `stacked` (Claude row replaced by `strip-logged-out`), width 960, scenario `app-notices` shape `stacked` offline: strip-offline, strip-logged-out, actions-logged-out, strip-disk-low, actions-disk-low, strip-version, actions-version.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `logged-out` (replaced by `strip-logged-out`), width 960, scenario `claude-login` shape `logged-out`: strip-logged-out, actions-logged-out.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `expires-soon` (replaced by `strip-expires`), width 960, scenario `claude-login` shape `ending`: strip-expires, actions-expires.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `keychain-locked` (replaced by `strip-locked`), width 960, scenario `claude-login` shape `locked`: strip-keychain, actions-keychain.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `offline`, width 960, scenario `claude-login` shape `ok` offline: strip-offline.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `migrating`, width 960, scenario `migrate-held`: strip-migrating.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `disk-low`, width 960, scenario `disk-low`: strip-disk-low, actions-disk-low.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `disk-held`, width 960, scenario `disk-low` with the disk set to held: strip-disk-held, actions-disk-held.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `disk-cleaning`, width 960, scenario `disk-low` with a clean running: strip-disk-low, actions-disk-low.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `disk-clean-failed`, width 960, scenario `disk-low` with a failing clean command: strip-disk-low, actions-disk-low.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `failed-migration`, width 960, scenario `app-notices` shape `failed-migration`: strip-migration, actions-migration.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `new-version`, width 960, scenario `app-notices` shape `new-version`: strip-version, actions-version.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `node-missing`, width 960, scenario `app-notices` shape `node-missing`: strip-node, close-node.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `skills-problem`, width 960, scenario `app-notices` shape `skills-problem`: strip-skills, close-skills.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `stacked-phone` (Claude row replaced by `strip-logged-out-phone`), width 390, scenario `app-notices` shape `stacked` offline: strip-offline, strip-logged-out, actions-logged-out, strip-disk-low, actions-disk-low, strip-version, actions-version.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `logged-out-phone` (replaced by `strip-logged-out-phone`), width 390, scenario `claude-login` shape `logged-out`: strip-logged-out, actions-logged-out.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `failed-migration-phone`, width 390, scenario `app-notices` shape `failed-migration`: strip-migration, actions-migration.
- `$(gx tickets root)/logout/mocks/04-shared-app-strip.html`, state `node-missing-phone`, width 390, scenario `app-notices` shape `node-missing`: strip-node, close-node.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-starting`, width 720, scenario `claude-login` shape `logged-out` with `sign-in hold-link`: dialog, head, spinner, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-link`, width 720, scenario `claude-login` shape `logged-out`: dialog, head, step-1, step-2, code, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-checking`, width 720, scenario `claude-login` shape `logged-out` with `sign-in hold-code`: dialog, head, step-1, step-2, code, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-bad-code`, width 720, scenario `claude-login` shape `logged-out` with `sign-in bad-code`: dialog, head, step-1, step-2, code, problem, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-success`, width 720, scenario `claude-login` shape `logged-out` with `sign-in ok`: dialog, head, account, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-failed`, width 720, scenario `claude-login` shape `logged-out` with `sign-in fail`: dialog, head, problem, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-expired`, width 720, scenario `claude-login` shape `logged-out` after `advance 15m`: dialog, head, reason, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-locked`, width 720, scenario `claude-login` shape `ok` with `keychain locked`, then "Log in again" in Settings: dialog, head, instruction, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-starting-phone`, width 390, scenario `claude-login` shape `logged-out` with `sign-in hold-link`: dialog, head, spinner, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-link-phone`, width 390, scenario `claude-login` shape `logged-out`: dialog, head, step-1, step-2, code, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-checking-phone`, width 390, scenario `claude-login` shape `logged-out` with `sign-in hold-code`: dialog, head, step-1, step-2, code, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-bad-code-phone`, width 390, scenario `claude-login` shape `logged-out` with `sign-in bad-code`: dialog, head, step-1, step-2, code, problem, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-success-phone`, width 390, scenario `claude-login` shape `logged-out` with `sign-in ok`: dialog, head, account, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-failed-phone`, width 390, scenario `claude-login` shape `logged-out` with `sign-in fail`: dialog, head, problem, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-expired-phone`, width 390, scenario `claude-login` shape `logged-out` after `advance 15m`: dialog, head, reason, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `dialog-locked-phone`, width 390, scenario `claude-login` shape `ok` with `keychain locked`, then "Log in again" in Settings: dialog, head, instruction, actions.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `settings-ok`, width 560, scenario `claude-login` shape `ok`: claude-group.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `settings-signing-in`, width 560, scenario `claude-login` shape `ok` with an open sign-in: claude-group.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `settings-expiring`, width 560, scenario `claude-login` shape `ending`: claude-group.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `settings-logged-out`, width 560, scenario `claude-login` shape `logged-out`: claude-group.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `settings-locked`, width 560, scenario `claude-login` shape `locked`: claude-group.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `settings-ok-phone`, width 358, scenario `claude-login` shape `ok`: claude-group.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `settings-signing-in-phone`, width 358, scenario `claude-login` shape `ok` with an open sign-in: claude-group.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `settings-expiring-phone`, width 358, scenario `claude-login` shape `ending`: claude-group.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `settings-logged-out-phone`, width 358, scenario `claude-login` shape `logged-out`: claude-group.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `settings-locked-phone`, width 358, scenario `claude-login` shape `locked`: claude-group.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-logged-out`, width 960, scenario `claude-login` shape `logged-out`: strip-logged-out, actions-logged-out.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-expires`, width 960, scenario `claude-login` shape `ending`: strip-expires, actions-expires, close-expires.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-expires-last-day`, width 960, scenario `claude-login` shape `ending` advanced to the shown date: strip-expires, actions-expires.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-date-passed`, width 960, scenario `claude-login` shape `ending` advanced past the shown date: strip-expires, actions-expires.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-locked`, width 960, scenario `claude-login` shape `locked`: strip-keychain, actions-keychain.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-still-locked`, width 960, scenario `claude-login` shape `locked` after "Check again": strip-keychain, actions-keychain.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-logged-out-phone`, width 390, scenario `claude-login` shape `logged-out`: strip-logged-out, actions-logged-out.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-expires-phone`, width 390, scenario `claude-login` shape `ending`: strip-expires, actions-expires, close-expires.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-expires-last-day-phone`, width 390, scenario `claude-login` shape `ending` advanced to the shown date: strip-expires, actions-expires.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-date-passed-phone`, width 390, scenario `claude-login` shape `ending` advanced past the shown date: strip-expires, actions-expires.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-locked-phone`, width 390, scenario `claude-login` shape `locked`: strip-keychain, actions-keychain.
- `$(gx tickets root)/logout/mocks/09-claude-login-dialog-mock.html`, state `strip-still-locked-phone`, width 390, scenario `claude-login` shape `locked` after "Check again": strip-keychain, actions-keychain.

## Out of Scope

- Codex login and its auth errors.
- Anthropic Console API keys and SSO login. Subscription login only.
- gx's own web login (passkeys, TOTP).
- API errors other than login: rate limits, Cloudflare blocks that are not a logout, overload. They stay with gx:ralph-loop-and-recovery/13, which loses only its login part to this spec.
- Unlocking the keychain from the web. gx never asks for, receives or stores the Mac password.
- A long-lived token from `claude setup-token`.
- A web fix for the terminal commands in the Node missing and failed migration notices (gx:follow-ups/1153).

## Self-decided design questions

1. **Does a locked keychain show on a computer with no subscription login?** No. The "when gx applies" rule comes first, so API key users see nothing.
2. **Which keychain does the check read, and what does an unknown exit code do?** The login keychain under the server's home, the form that was probed. An unknown code keeps the current state, so noise neither starts nor ends a hold.
3. **How is the test request read and bounded?** As stream-json, one at a time, stopped after 3 minutes. Only the assistant line names the error for failures with no status, and an offline call can last many minutes.
4. **Which status read classifies a 401?** The one after the test request, because the first read after a rejected refresh can still say logged in.
5. **Which agent errors count?** Only the error that ends the session's own latest turn, once per error line. A subagent failure that matters also ends the turn.
6. **When does gx test again during a logout?** Every 5 minutes while status says logged in, and at the next check after an unclear result. Without this, a pause could never end when the status does not change.
7. **How does the 15-minute unclear clock behave?** It is saved, unclear results do not reset it, and only a 401 failure declares. Network noise cannot hide or invent a logout.
8. **What does a save error from the test request mean with an unlocked keychain?** A logout at once, since it has no status and counts as a login error.
9. **How do `continue` and the three retries combine?** One immediate `continue` when the cause ends, then the three delayed tries. A clean turn or a new blocking state resets the count.
10. **Can other watchers pause a held agent?** No. Stall, zero-commit and pane checks skip it, or the hold would turn into a wrong pause.
11. **Which mid-ticket starts wait?** Merge conflict, recovery, context handoff, crash retry, resume and answered restart. Each is a new Claude process that would fail.
12. **What does the pause text say?** gx's own words and the error name, because Claude's message sends the person to a terminal.
13. **Which Claude starts are refused beyond the listed ones?** Chat and design draft starts, forks and Start Design on a backlog are sessions, so they are. Schedules and other one-offs queue and wait. The cleanup agent is refused as decided, although it files a one-off.
14. **Do utility Claude calls and the restore at server start run during a logout?** Yes. They send no agent work, and gx needs the checks to recover.
15. **Which sessions show the failure box?** Every Claude session outside the queue, with the box title as its label, so one cause looks the same everywhere.
16. **When is the per-session alert sent?** After the test answers, so a confirmed logout can drop it.
17. **What do notifications do on state changes and restarts?** One per episode and per change of cause, one overdue warning at most, and logout and lock count as stopped work.
18. **Which saved kind lists get the new kind?** All five channels, as "added to existing channel lists" with new installs checked.
19. **How long can a hide last?** One day, ending no later than the start of the shown date. A new end date cancels it.
20. **Which Settings chip wins?** Locked, signing in, logged out, ending, logged in. The unclear state adds no chip.
21. **How does the dialog behave across devices and ends?** Opening starts or joins a sign-in, results go to watching dialogs, Cancel closes them all, and no link in 60 seconds is a failure.
22. **What if the keychain locks during a sign-in?** gx stops it and shows the locked dialog, since the code could not be saved.
23. **What if the sign-in succeeds but the test does not?** The dialog shows success and the strip stays until a test succeeds.
24. **When does "Paused tickets start again by themselves." show?** Only when a Claude ticket was waiting.
25. **Where may the sign-in link travel?** Only through a web-only route, never the snapshot or browser storage, and gx logs no sign-in output.
26. **Does the TUI change?** No new TUI work.

## Further Notes

- The probes behind this spec ran on Claude Code 2.1.333 on macOS. No probe ran on Linux.
- Probes showed that a running agent keeps working while the keychain is locked, every new Claude process fails as logged out, and `continue` recovers a stopped agent after a new login or an unlock. A failed subagent's work is lost and the agent starts it again.
- Evidence is on the research branches `research/claude-login-without-browser`, `research/claude-auth-signals`, `research/claude-login-mac-browser` and `research/claude-offline-auth-error`.
