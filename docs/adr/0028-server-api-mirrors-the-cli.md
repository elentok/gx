# The server API has one verb route per CLI verb, refusals are results, and state is snapshot + stream

The server's HTTP API (`/v1/...`) is shaped like the CLI: every route has a `gx server …` verb with
`--json`, and the verb is a thin client of the route.

**Verb routes.** One route per verb (`GET /v1/queue`, `POST /v1/queue/add`, `GET /v1/tickets/explain`),
not a generic resource or RPC endpoint. The route table in `server/server.go` is the single list;
a test in `cmd` diffs it against the CLI command tree, so a route without a verb (or the reverse)
fails the build.

**Refusals are results.** A write the server declines because of state or input (unknown ticket,
already queued, bad position) answers `200` with `refused: true`, a stable `reason` and a
`message`. Clients switch on `reason`. HTTP errors are for transport and bugs only: bad JSON is
`400`, a failed persist is `500`.

**Snapshot, then stream.** A client reads `GET /v1/snapshot` (full state plus `seq`), then follows
`GET /v1/events?since=<seq>` (SSE). The server keeps a bounded in-memory window of recent events;
a `since` older than the window answers `410`, which means "take a new snapshot".

## Why

- **One vocabulary.** Agents, scripts and the TUI use the same verbs the human types, so the CLI
  is documentation for the API and the API is testable through the CLI.
- **Parity is checkable.** A fixed route table can be diffed mechanically; a generic endpoint
  cannot.
- **Refusals are expected outcomes.** Mapping them to HTTP errors makes callers tell "the server
  said no" from "the server broke". A result with a reason keeps the two apart.
- **Snapshot + stream** lets the TUI render without polling and recover from any gap with one
  rule.
- Rejected: pushing the full state on every event (large, wasteful) and a persisted event window
  (the ticket markdown is the truth, ADR 0026, so a restart just forces a re-snapshot).

## Consequences

- Adding a route means adding a CLI verb in the same change.
- Refusal `reason` strings are a public contract. Renaming one breaks clients.
- Clients must handle `410` by re-snapshotting, never by retrying the same `since`.

## Amendment

The API gains the verbs `ask`, `answer` and `log`, each with a matching CLI verb. The parity test covers the new routes.

A route is web-only when it exists only on the web mux: the web auth and account routes and the public files a browser needs before login. A route the socket also serves is not web-only, even when the web mux asks it for the web login cookie. Web-only routes are listed in one place in `server`, and a test checks that list against the web mux. A CLI action with the same effect is a separate socket route with its own verb, because a local shell skips the browser's checks (cookie, password, TOTP code).

A browser-only write behind the web login may be web-only.

The push routes (`/v1/web/push/subscribe`, `remove`, `renew`, `test` and the read `state/`) are web-only browser writes behind the web login, with no CLI verb. Their refusal reasons are part of the public contract: `push-no-contact`, `push-bad-subscription`, `push-no-subscription` and `push-not-yours`. The state read is web-only because it answers for the caller's own login.

The subagent watch route (`POST /v1/sessions/subagent-watch`) is also a web-only browser write with no CLI verb. It opens or, with `closed`, ends the watch of one subagent page, keyed by the page's event-stream client id. Its refusal reasons are part of the public contract: `subagent-watch-unknown-client` (the client id has no open event stream) and `unknown-subagent` (the call id is not in the session). An unknown session refuses with `unknown-session`.

The check scan route (`POST /v1/sessions/start-check-scan`) is also a web-only browser write with no CLI verb. It starts a project's check scan chat, or returns the live one. It refuses with `unknown-project`, with `bad-request` when the project has no trunk checkout, and with every refusal of session create.

The cleanup scan write (`POST /v1/cleanup/scan`, "start a scan") is a web-only browser write behind the web login, with no CLI verb. It starts a scan of every project with a repo and answers at once.

The Stats pin write (`POST /v1/stats/pins`) is a web-only browser write behind the web login, with no CLI verb. It pins or unpins one chart. The read, `GET /v1/stats/pins`, is on the socket too, with the verb `gx server stats pins`.

The five Claude login routes are web-only, behind the web login, with no CLI verb: "Check again" (`POST /v1/web/claude-login/check`) and the sign-in's start, code and cancel writes (`POST /v1/web/claude-login/sign-in/{start,code,cancel}`) and read (`GET /v1/web/claude-login/sign-in/`). Only the sign-in routes serve the link. Their refusal reasons are public contract: `claude-keychain-locked` (a code sent while the keychain is locked), `sign-in-checking` (a second code during a check) and `no-sign-in` (a code or a cancel with no open sign-in).

The nudge verb refuses a run that waits for the Claude login, with the public reason `claude-login-wait`. The message is the ticket's verdict line.

While the Claude login blocks, session create refuses a new Claude session, whoever asks: the web, the CLI or an agent. Routes that create through it, such as the fix agent, pass the refusal on. These routes also refuse by the same gate, each before it stops a live session or makes a worktree: the model switch (`server/sessions/sessionswitch.go`), the agent handoff when it continues the session (`server/sessions/sessionhandoff.go`), the chat draft Start (`server/chatdrafts/start.go`), Start Design and a design's Continue (`server/designs/designs.go`), the design draft Start (the same file) and the cleanup agent (`server/server.go`, `StartRefusal`). The gate reads the harness of the start, so a Codex start is not refused. The refusal reasons are part of the public contract: `claude-logged-out` ("Claude is logged out") and `claude-keychain-locked` ("The keychain on the gx Mac is locked").

A route that streams a body to a browser is web-only too: the hosted-file raw route (`GET /v1/files/`) and token route (`GET /v1/files/t/`). Both are in `WebOnlyRoutes` (`server/webwire.go`), which `TestWeb_OnlyRoutesMatchTheMux` checks against the web mux. The same test appends `WebPrefixGetPatterns()` to the served list in `server/web/webroutes_test.go`, so the prefix routes are covered there. The JSON routes under `/v1/hosted-files/` get verbs, and `routeVerbs` in `cmd/server_parity_test.go` maps them: `gx files url`, `gx files resolve` and `gx server files-roots list|add|remove`.
