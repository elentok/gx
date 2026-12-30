# Session cookies (Milestone 2 of post-quantum-security)

Source: map tickets 01 to 07 of `gx:post-quantum-security-session-cookies`.

## Problem Statement

Someone can record the Person's web UI traffic and decrypt it later. Today the gx login cookie never changes: its value stays the same until the web login ends, and the server only re-sends the same value. A cookie value taken from a decrypted recording still signs in, from any network that reaches the server. A device that has not been used for weeks also keeps its value valid for up to 90 days.

## Solution

gx rotates the login cookie. On the first request after a web login's cookie value is 24 hours old, the server hands the device a new value. The old value keeps working until the device has sent the new one, plus 5 more minutes, so open tabs, queued requests and a lost response do not sign the device out. After that, a request that carries the replaced value signs that web login out and writes a log line, because only a copy of the value can still be sending it. A device unused for 30 days (down from 90) signs in again.

Rotation is on by default. One config key turns rotation off, if the Person finds that the iPhone or a browser signs out after the change ships. There is no Settings button. The key turns off rotation only: the 30-day limit, the replaced-value rule and the record of retired values stay. The recovery for a signed-out device is to sign in again.

Device binding is out of this Milestone (see Out of Scope). The Person tests with the real app after the change ships.

## User Stories

1. As the Person, I want my web login's cookie to get a new value on the first request after 24 hours, so that a value taken from recorded traffic stops working.
2. As the Person, I want the age of a value stored per web login, so that a restart does not restart the 24 hours.
3. As the Person, I want a new web login's first value to count from the time it was made, so that it rotates 24 hours after sign-in.
4. As the Person with an existing install, I want web logins made before this ships to get a new value on their first request after the upgrade, so that values sent before post-quantum TLS are replaced at once.
5. As the Person, I want the server to save the new value's hash and the previous value's hash to the login file before it sends the new cookie, so that a restart can never lose a value the device holds.
6. As the Person, I want a failed save to skip the swap, so that the device keeps its old value and the server tries again on a later request.
7. As the Person, I want the old value to stay valid until the device first sends the new value, and then for 5 more minutes, so that requests already sent and queued requests in either order do not sign me out.
8. As the Person, I want a request that carries the previous value to get the current value sent back, with no once-a-minute limit, so that a device whose response was lost catches up.
9. As the Person, I want no new value while the device has not yet sent the current one, so that at most two values are valid at once and a lost response does not pile up values.
10. As the Person, I want a swap to wait until the previous value's grace has ended (the device first sent the current value, plus 5 minutes), so that a swap never retires a previous value that still has grace, even when the device first sends the current value a day or more after its swap.
11. As the Person, I want a restart during a grace window to leave the previous value valid until the device sends the new value again (which starts a new 5 minutes), so that nobody is signed out by a restart.
12. As the Person, I want the once-a-minute cookie refresh to stay and to send only the current value, so that the cookie's lifetime keeps moving forward.
13. As the Person, I want the cookie's lifetime to follow the 30-day idle limit, so that the browser drops a value the server would refuse anyway.
14. As the Person, I want a device unused for 30 days to show the sign-in page, so that a copied value of a device that never returns dies sooner.
15. As the Person with an existing install, I want the 30-day limit to apply to web logins made before this ships, counted from their last use, so that old values do not outlive the new limit.
16. As the Person, I want a request that carries a replaced value after its grace to sign that web login out, so that a stolen copy of an old value ends the login.
17. As the Person, I want that sign-out to write a server log line with the web login's name and the IP, and never the cookie value, so that I can see it happened.
18. As the Person, I want the push subscriptions and open event streams of that web login to go with it, so that a signed-out login stops receiving notifications and live data.
19. As the Person, I want the device that sent the replaced value to get a 401 and sign in again, as it would on any refusal, so that recovery is the normal sign-in.
20. As the Person, I want the server to keep the hashes of retired values for 90 days after each swap, so that it can tell a replaced value from one it never saw.
21. As the Person, I want a value the server has never seen to stay a plain refusal that does not sign anything out, so that a random guess cannot end my login.
22. As the Person, I want the replaced-value rule to apply wherever the server reads the login cookie (API requests, page loads and the sign-in state check), so that no path accepts a replaced value after its grace.
23. As the Person, I want each swap to write one info log line with the web login's name and the IP, and never the cookie value, so that I can see rotations in the real app.
24. As the Person, I want a config key, on by default, that turns rotation off, so that I can switch it off if a client signs out after the change.
25. As the Person, I want no Settings page row, button or other UI for that key, so that rotation stays a quiet default.
26. As the Person, I want the key set in `config.json` (opened with `gx config edit`), so that I can change it from the gx machine.
27. As the Person, I want the key to turn off rotation only, so that the 30-day limit, the replaced-value rule and the 90-day record stay in force.
28. As the Person, I want no new value to be made while the key is off, so that a device never sees a swap it cannot handle.
29. As the Person, I want a value that an earlier swap replaced to follow the same rules with the key off, so that turning it off never reopens an old value.
30. As the Person, I want the key documented in the configuration docs, so that I can find it when a device signs out.
31. As the Person, I want the web UI security doc to say a web login ends after 30 days without use, so that the doc matches the behavior.
32. As the Person, I want browser and Home Screen app sessions, push subscriptions, hosted-file tokens and open event streams to keep working through a swap, so that rotation changes only the cookie value.
33. As the Person, I want an event stream that is open during a swap to keep running, so that a swap never cuts a live page.
34. As a maintainer, I want the rotation timings (24 hours, 5 minutes) and the idle limit (30 days) to be fixed values with no setting, so that a typo cannot break sign-in.
35. As a maintainer, I want the rotation and idle rules tested with a fake clock and the real web listener, so that the 24-hour and 30-day rules run in seconds.
36. As a maintainer, I want tests that show the key on and the key off, so that both behaviors stay covered.

## Implementation Decisions

### Rotation trigger and value age

- The server gives a web login a new cookie value on the first request through the login gate (`RequireLogin`) after the current value is 24 hours old. The value's age is stored per web login. A new web login's first value counts from its creation. A web login with no stored age (made before this ships) counts as due.
- A swap waits until the device has sent the current value and the previous value's grace has ended (the current value first seen, plus 5 minutes). So at most two values (current and previous) are valid at once, and a swap never retires a previous value that still has grace. A device that first sends the current value 24 hours or more after its swap gets the next swap only after those 5 minutes.
- Public routes and the sign-in state check never carry a swap (they skip the gate's renewal today); they still apply the replaced-value rule below.
- The 24 hours and the 5-minute grace are fixed in code with no setting.

### Grace for the previous value

- After a swap, the previous value stays valid until the device first sends the new value, then for 5 more minutes. This covers requests already sent, and queued requests in either order (WebKit can send the new value on a queued request first).
- If the response with the new value is lost before its headers, the device keeps sending the old value. Each such request is accepted and gets the current value sent back. The swap is not repeated with a third value.
- The "new value seen" time is saved with the next normal write of the login file (at most once a minute). If a restart loses it, the previous value stays valid until the device sends the new value again, which starts a new 5 minutes.
- The rule holds whatever order the two values arrive in, and whether or not the client stores the new value. No part of the design rests on how a client orders its requests or stores a Set-Cookie. Research ticket 02's browser runs (both values seen in either order around a swap) are background only.

### Save first

- The server writes the new value's hash and the previous value's hash to the login file before it sends the new cookie. The write is all-or-nothing (temp file, then rename). If the write fails, nothing is swapped: the device keeps the old value and the server tries again on a later request.

### Refresh

- The once-a-minute refresh stays and sends only the current value. A request that carries the previous value gets the current value sent back every time, with no once-a-minute limit.

### Idle limit

- The idle limit drops from 90 days to 30 days. It applies to every web login, including those made before this ships (counted from their last use). The cookie's lifetime follows the limit. The push-subscription sweep reads the same limit.

### Replaced values

- A request that carries a value the server replaced, after that value's grace, signs that web login out and writes a server log line with the web login's name and the IP. The log line holds no cookie value. The login's push subscriptions go with it. The login's open event streams end. The device gets a 401 and signs in again.
- The sign-out runs the same steps as the revoke route and the CLI, through one helper that `Gate.Revoke` also calls. The helper takes the event name and the reason kind. The removal is saved to the login file (`RevokeLogin`), then one `LogEvent` writes the line with the reason kind "replaced value" (a warn line), then the login's event streams end and its cookie renewal memory is cleared (`DropLogins`). A replaced-value sign-out writes no "web login revoked" line, and a by-hand revoke keeps its own line. If a parallel request already signed the login out (`ErrWebLoginNotFound`), that counts as done and writes no line. If the save fails, the login stays in memory and in the file alike, the request still gets a 401, and the next request with a replaced value tries the sign-out again. The login never comes back after a restart because of a failed save.
- The server keeps the hashes of retired values for 90 days after each swap. A value in that list is "replaced"; a value not in it is "never seen" and stays a plain refusal, which signs nothing out. At one swap a day the list holds about 90 hashes per web login.
- The login store's lookup finds the replaced value and tells the gate; the gate does the sign-out above. The lookup does not drop the login on its own, because that would not end event streams. The gate's `webLoginFor` does this. `RequireLogin` (gated requests and page loads) and the sign-in state read both use it, so these paths apply the rule.
- Inside the grace, the replaced value is accepted (see Grace for the previous value).

### Swap log line

- Each swap writes one info log line with the web login's name and the IP, in the style of the existing web auth log events. It never holds a cookie value or its hash. Its wording is the implementer's choice.

### Rotation config key

- A new boolean key in the `server.web` section of the global config. Rotation is on when the key is absent. The key name, and whether the server reads it at start or on reload, are the implementer's choice.
- With rotation off, the server never swaps a cookie value. The 30-day idle limit, the replaced-value rule and the 90-day record of retired hashes stay. A value that an earlier swap replaced follows the same rules with the key off.
- The key has no Settings page row, button or other UI. It is left off the settings page with an exclusion entry that states the reason, as gx's rule for new config keys allows, and the generated schemas are regenerated.
- The key is documented in the configuration docs table.

### Storage

- The login record holds the current hash, the previous hash, when the current value was made, when the device first sent it, and the retired hashes with their swap times. The field names and the file shape are the implementer's choice. A file written before this ships loads with no age (due) and no retired hashes.

### Docs

- The web UI security doc says a web login ends after 30 days without use, and describes rotation, the grace and the replaced-value sign-out in one short paragraph. The configuration docs table gets a row for the key.

### Unchanged

- Push subscriptions, hosted-file tokens and event streams key on the web login id, not on the cookie value, so a swap leaves them alone. An open event stream checks the cookie once, at its start, so it keeps working after a swap.

## Testing Decisions

A good test checks behavior the Person or a client can see: which cookie values a request is accepted with, what Set-Cookie it gets, whether the web login is still signed in, and what the log shows. It does not check which internal function ran.

Seams, highest first:

- **The real web listener with an HTTP client and a fake clock (Go).** Start the web server with the in-process harness, sign in, move the clock, and send requests with chosen cookie values. This covers the 24-hour swap, the new web login's first value, the grace (before the new value is seen, and 5 minutes after), a lost response, the replaced-value sign-out and its log line, a never-seen value, the swap log line, the key off, and the 30-day limit. Reason: every behavior in the stories is visible on a request and its response, and the harness already starts real listeners. Prior art: `server/webauth` web login tests and the web helpers in `server/servertest/web.go` (`StartWeb`, `SignIn`, `WebDoCookie`).
- **The login store (Go).** A store opened with a fake clock: the swap save order, a failed save that skips the swap, a restart (reopen) inside a grace window, a file written before this ships, retired hashes kept 90 days and dropped after, and the 30-day idle drop. Reason: restart and file-write faults are not reachable through a listener. Prior art: `server/webauth/webauth_store_test.go`.
- **The config load and the registry guard (Go).** The key defaults to rotation on when absent, a config file with the key set off turns rotation off, and the settings guard test passes with the exclusion. Prior art: the config load tests and `config/settingsguard_test.go`.

A test pins the values: 24 hours, a 5-minute grace and a 30-day idle limit.

No client is driven by hand before merge. The Agent does not test Safari or the iOS Home Screen app; the Person tests with the real app after the change ships.

## New e2e flows

New e2e flows: 0

A browser flow would need a way to move the server's clock by 24 hours to show a swap, and the Go tests with a fake clock and the real listener already cover the rule. The change adds no web UI.

## Verification

Cookie rotation, grace and replaced values (stories 1 to 12, 16 to 23, 32, 33, 34)

- Flows to run: none (no web UI change).
- Checks: the Go tests of the "real web listener with a fake clock" seam, run capped: `go test -exec "$PWD/scripts/proc-cap" -count=1 ./server/webauth/...` exits 0. They show: after 24 hours the next gated request answers with a Set-Cookie holding a new value, and a request 23 hours after sign-in sets no new value; a web login made before this ships (no stored age) gets a new value on its first request; the old value is accepted before the new one is seen and for 5 minutes after, and refused with a sign-out after; a request with the old value, before the new one is seen, gets the current value back; no new value is made before the device sends the current one; when the device first sends the current value 24 hours or more after its swap, that request makes no swap, the previous value is still accepted, and the next swap comes only after 5 more minutes (story 10); a failed login-file save leaves the old value in place; a store reopened inside a grace window still accepts the previous value; a store reopened 12 hours after a swap does not make a new swap until 24 hours after it (story 2); a request with the previous value gets the current value back on every request, two in a row inside one minute (story 8); the once-a-minute refresh sends only the current value, never the previous one (story 12); a replaced value after its grace gives 401, removes the web login and its push subscription, closes an open event stream of that web login and writes exactly one log line, with the reason "replaced value", the name and IP and no cookie value, and no "web login revoked" line; a by-hand revoke still writes its own line; with a login-file save that fails, the same request gives 401, the web login stays signed in in memory and in the file, and a store reopened afterwards agrees; the next replaced-value request signs it out once the save works; the replaced-value rule applies on a gated API request and on a page load, not only on the sign-in state route (story 22); a push subscription, a hosted-file token and an event stream that was open before a swap still work after the swap (stories 32, 33); a never-seen value gives 401 and signs nothing out; each swap writes one info log line with the name and IP and no cookie value.
- New flows or scenarios: the Go tests above are new work.

Rotation off (stories 24 to 29, 36)

- Flows to run: none.
- Checks: `go test -exec "$PWD/scripts/proc-cap" -count=1 ./server/webauth/... ./config/...` exits 0. They show: with the key off and the clock 48 hours ahead, a gated request sets no new value; with the key off, a value replaced earlier still signs the web login out after its grace, the 30-day limit still applies, and retired hashes are kept 90 days; with the key absent, rotation is on. The settings guard test (`go test -exec "$PWD/scripts/proc-cap" -count=1 -run TestSettingsGuard ./config`) exits 0 and the Settings page lists no row for the key.
- Docs check: the configuration docs table has a row for the key with its default and what it turns off.
- New flows or scenarios: the Go tests above are new work.

Idle limit and lifetime (stories 13 to 15, 31, 34)

- Flows to run: none.
- Checks: `go test -exec "$PWD/scripts/proc-cap" -count=1 ./server/webauth/...` exits 0 and shows a web login unused for 30 days gets 401 and is dropped, one unused for 29 days still works, a web login made before this ships and last used 31 days ago is dropped, a login Set-Cookie carries a max age of 30 days, and a test pins 24 hours, 5 minutes and 30 days. The web UI security doc says 30 days, not 90.
- New flows or scenarios: the Go tests above are new work.

Retired values (stories 20, 21, 22)

- Flows to run: none.
- Checks: `go test -exec "$PWD/scripts/proc-cap" -count=1 ./server/webauth/...` exits 0 and shows a retired hash is kept 90 days after its swap and refused with a sign-out in that time, then treated as never seen after 90 days (a plain 401, no sign-out); a replaced value on the sign-in state route signs the web login out, as a gated route does.
- New flows or scenarios: the Go tests above are new work.

## Out of Scope

- Device binding: moved to `unplaced` in the Initiative. No method works on Chrome, Firefox, Safari and the iOS Home Screen app, and a per-request signing layer does not fit one PR (ticket 05).
- Hosted-file tokens: not the login cookie; they expire after 1 hour and die on a server restart.
- A by-hand test and a checklist before merge (ticket 06).
- A Settings button, row or other UI for rotation, a "rotate now" button, and any display of rotation events, refused values or retired values in Settings. The server log only.
- A setting for the 24 hours, the 5-minute grace, the 30-day limit or the 90-day record.
- Notifications (push or Telegram) when a replaced value signs a web login out.
- Run time of any by-hand run: not measured, and no story relies on it.

### Left out

Rare cases that are harmless or accepted:

- `logWebLogin` reads only the value just made at sign-in, so it never sees a replaced value.
- The order of a device's request values around a swap over HTTP/2 was never tested. The grace rule tolerates either order.
- If the rotation key is turned off while a grace is open, that grace runs out as normal and no new swap is made.
- Someone who replays a replaced value from a recording that is less than 90 days old can sign the Person's device out. This is accepted: the recovery is the normal sign-in.

## Further Notes

- Existing web logins get a new value on their first request after the upgrade, and web logins unused for 30 to 90 days are signed out then. A device that was last used within 30 days keeps working.
- Home Screen apps on iOS 17.2 to 17.5 may send an outdated cookie after relaunch (open WebKit bug 272325). If a device signs out for that reason, the Person sets the rotation key off; the sign-out still shows as a "replaced value" log line while retired values are kept.
- Client behavior known from research ticket 02: all three tested engines store a Set-Cookie once the headers arrived, even when the page aborts; the Home Screen app's behavior across a phone restart and a suspend is not measured.
- The changelog entry is drafted at release time and should state that the login cookie rotates daily, that the idle limit is 30 days, and how to turn rotation off.
