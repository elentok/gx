# Stale Follow-ups page: refusal of a row action (ticket gx:follow-up-priority/04)

Question: can a stale Follow-ups page send a write for a follow-up whose Judge already started, does
the web hand it to the server, and how does the refusal read? (Spec claim C18.)

## Answer

Yes. The page sends the write, the server route answers HTTP 200 with a refusal body, and the page
shows the refusal message as red inline text next to the button. No toast, no reload, no row change.

## What was run

Fixture `judge --shape run` (built from this worktree at e29d4fe28, `gx brief web-build` first), driven
with `playwright-cli`.

1. Set `judge-hook` to `demo:follow-ups/1004 fail`, filed follow-up 1004 (`judge: ready`). Its Judge failed
   ("launch failed: ... claude exited (code 1)"). The page shows the row under Failed with a Retry button.
2. Opened `#/follow-ups?item=demo%3Afollow-ups%2F1004`. Made the page stale: a `page.route` aborted every
   `GET /v1/follow-ups...` and event request. Without that, the page refreshes itself, so the stale window
   is short in real use. Writes (POST) were left untouched.
3. Started the Judge from another path: set the hook to `hold`, ran `gx server judges retry demo:follow-ups/1004`.
   New Judge `demo:one-offs/05` was `running` (claimed). The stale page still showed Failed and Retry.
4. Pressed Retry on the stale page.

## Observations

- The request reaches the server: `POST https://127.0.0.1:<port>/v1/follow-ups/retry`, body
  `{"address":"demo:follow-ups/1004"}`. The web does no client-side check.
- Server answer: HTTP 200, body
  `{"refused":true,"reason":"status_refused","message":"demo:one-offs/05 has not failed: it is claimed"}`.
  The refusal is a 200 with `refused: true`, not an HTTP error.
- Page: `<p role="alert">` right after the Retry button, text exactly
  `demo:one-offs/05 has not failed: it is claimed`. It is the server's `message` unchanged
  (`refusalText` = `message || reason || "The request was refused."`). `useWrite({ toastRefusal: false })`
  turns the toast off for this button, so the inline alert is the only sign. The button stays enabled and
  the row stays in Failed. A second press gives the same text.
- The alert names the new Judge's address and its status word ("claimed"), not the follow-up. It does not say
  that a Judge is running or that the page is out of date.

## Code that produces it

- `webui/src/followups/FollowUpsPage.tsx`: `RetryFollowUp` (lines ~247-271) posts via `postRetryFollowUp`
  and renders `refusalText(refusal)` in `<Text role="alert">`.
- `server/judges/routes.go`: `POST /v1/follow-ups/retry` (`Web: wire.WebWrite`) calls `RetryFollowUp`.
- `server/judges/retry.go`: `RetryFollowUp` swaps the follow-up's `CurrentJudge` in, then `retryable`
  refuses with `fmt.Sprintf("%s has not failed: it is %s", address, tk.Status)` and `retryRefusal` wraps it as
  `Refused`, `Reason: repair.ReasonStatusRefused`.
- The routes comment says "A failed judge has no pause round to go stale, so the web sends no state." So Retry
  sends no state token; staleness is caught only by this status check.

## Caveats

- There is no priority toggle in this tree yet (the mark change in C18 is new work). The existing row action
  Retry was used as the stand-in, as the ticket allowed. Reopen was not run: it sits on result rows, not on
  rows with a Judge.
- Stale state was forced by aborting the page's GET refreshes. A page that is live would drop the Retry button
  within moments of the new Judge starting.
- A mark-change route will refuse with its own message. Only the display path (200 + `refused` + `message` ->
  inline `role="alert"` text, no toast, if the new handler copies `RetryFollowUp`) is confirmed here.
