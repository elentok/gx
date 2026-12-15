# Cost popover

## Problem Statement

The composer footer of every Claude or Codex session shows a figure such as "≈$8.81" beside the context ring. The person cannot tell how gx reached it. They cannot see what it covers (the whole conversation with its subagents, or one Codex thread), which tokens it charges for, at what prices, or what it leaves out. The context popover shows a few token totals and the same figure, but not the price per token kind, the split by model, or the caveats. The server sends only the total, so the web UI could not explain it even if it wanted to.

A person who compares two sessions, or who sees a surprising cost, has to guess whether cache reads, output, subagents or a pricing fallback explain it.

## Solution

The "≈$" figure in the footer becomes a button. Tapping or clicking it opens a cost popover in every session that shows a cost: Design, chat and Agents sessions, Claude and Codex. The approved layout is "Bars" (mock `01-cost-popover-look.html`).

The popover shows:

- the total in large type, and what it covers ("Conversation, including subagents" for Claude, "This thread only" for Codex, plus "· N models" when a Claude or Codex session used several models);
- one bar and one row per token kind (uncached input, cache reads, cache writes, output) with tokens, dollars, and the price per million when one price applies (see the price rule), adding up to the total;
- for a session with several models, the cost by model, with a bar per model; a model priced with a fallback row says which row;
- for a Claude session with subagents, the split between the main agent and its subagents;
- a footer line that always states the facts that matter ("Estimate at API list prices · prices read <date>", the number of fallback models, and for Codex "child threads not counted"), which opens to the full notes.

The context popover loses its total-tokens block, so the ring explains only the context window.

The server builds all of this from the same pass over the transcript that produces today's total, so the rows can never disagree with the figure.

## User Stories

1. As a person looking at a session's composer, I want the "≈$" figure to open a popover, so that I can see how gx reached the number.
2. As a person on a phone, I want to tap the figure and get a popover that fits the screen, so that the explanation works without a mouse.
3. As a keyboard user, I want to reach the figure with Tab and open it with Enter or Space, so that the popover does not need a pointer.
4. As a person, I want the figure to look like a button (dotted underline, a hover colour), so that I know it opens something.
5. As a person, I want the same popover in Design, chat draft, chat log and Agents session composers, Claude and Codex alike, so that cost reads the same everywhere.
6. As a person, I want no popover and no figure when gx cannot price the session (other harnesses, a Codex thread with no priced request), so that I am never shown an empty explanation.
7. As a person, I want the total at the top in large type, so that I see the number I clicked on first.
8. As a person, I want a line under the total that says what the number covers, so that I know whether subagents are in it.
9. As a person on a Claude session, I want it to say "Conversation, including subagents", so that I know subagent cost is already in the total.
10. As a person on a Codex session, I want it to say "This thread only", so that I know the scope.
11. As a person whose Claude or Codex session used several models, I want "· N models" next to the scope, so that I know to look at the by-model part.
12. As a person, I want one bar split by dollars into uncached input, cache reads, cache writes and output, so that I see at a glance which kind drives the cost.
13. As a person, I want a row per kind with its tokens, so that I can see how many tokens each kind charged.
14. As a person on a one-model session, I want each row to show the price per million tokens, so that I can check the dollars by hand.
15. As a person on a session with several models, I want the rows to show tokens and dollars only, so that no single price is shown that would be wrong for some of the tokens.
16. As a person, I want the dollars of the four rows to add up to the total, so that nothing is hidden (to within a few cents of display rounding, at most half a cent per row).
17. As a person whose Claude session mixed one-hour and five-minute cache writes, I want a line under the rows saying how many tokens were one-hour writes at a higher price, so that I understand why the cache writes row has no single price.
18. As a person whose requests mixed the long-prompt price (a prompt over the model's threshold) with the normal price, I want a line saying how many requests were priced at the long-prompt rate, so that a higher dollar figure is explained.
19. As a person on Codex, I want a line saying how many reasoning tokens the output includes, so that I do not think they are billed on top.
20. As a person, I want a row that has no tokens to be left out, so that the popover shows only what applies.
21. As a person whose session used several models, I want a "By model" part with each model's dollars and a thin bar of its share, so that I see which model cost the most.
22. As a person, I want the biggest model first, so that the list reads from the main cost down.
23. As a person on a Claude session with subagents, I want each model tagged "main" or "subagent", so that I know who used it.
24. As a person whose main agent and a subagent used the same model, I want that model's row tagged with both roles, so that the split is not misleading.
25. As a person on a Claude session with subagents, I want a "Main agent and subagents" part with a two-colour bar and the dollars of each, so that I see how much the subagents cost.
26. As a person on a Claude session with no subagents, I want no main-versus-subagent part, so that I am not shown a split with one side empty.
27. As a person whose session used a model gx has no price row for, I want that model's row to say "Priced as <row>" in the waiting tone, so that I know its dollars are a guess from a neighbour.
28. As a person, I want the footer line to count the fallback models ("· N fallback") in the waiting tone, so that the guess is visible even with the notes closed.
29. As a person, I want the footer line to say "Estimate at API list prices" and the date the prices were read, so that I know how old the prices are and what kind of number this is.
30. As a person on Codex, I want the footer line to say child threads are not counted, so that I do not think the figure covers work done in child threads.
31. As a person, I want the footer line to open to the full notes (estimate at API list prices, a subscription is not billed this way, each fallback sentence, child threads for Codex, the date prices were read), so that the details are one tap away without cluttering the popover.
32. As a person, I want the notes closed each time the popover opens, so that the popover stays short.
33. As a person on a 360px screen, I want the popover to fill the width minus 1rem, sit over the composer and scroll inside the available height, so that nothing is clipped.
34. As a person, I want the context popover to show only the context window (the split, first and peak request, remaining room, capacity, compactions), so that each popover answers one question.
35. As a person, I want the model names in the popover to read the same as the model name in the footer line, so that one model has one name.
36. As a person, I want the numbers in the popover to match the figure in the footer exactly, so that I never see two different totals.
37. As a person, I want the popover to update when a new request is recorded while it is open or the next time I open it, so that it does not show a stale cost.

## Implementation Decisions

### Scope and where it appears

- The "≈$" figure, today a plain span, becomes a popover trigger button. Every composer that shows the footer line gets it, because they all render the same footer line component. No composer-specific code.
- The figure appears exactly when the server sends an estimated cost, as today. The cost breakdown described below is sent together with it, so the popover never opens without data. There is no "no breakdown" rendering path.
- The popover follows the context popover in surface, border, radius, shadow, text size and placement (above the footer, aligned to the end), at 22rem wide (`maxW` the viewport minus 2rem), scrolling inside the available height. It is built on the same popover component as the context popover, lazily mounted and unmounted on close. It uses theme tokens only (the web README forbids raw colours); the four kind colours are the chart tokens used by the mock (blue for uncached input, cyan for cache reads, amber for cache writes, purple for output) and the main-agent and subagent colours are two chart tokens.
- The trigger carries the accessible name "Cost details". It must not carry the `data-tone` attribute the context badge uses: an existing end-to-end flow finds the badge in the footer by that attribute.
- The old "Estimated chat cost" tooltip text goes away with the span. Tests that look for it are updated to the button.

### Popover content, top to bottom

- **Head.** "Estimated cost", then the total in large monospace type. Under it the scope: "Conversation, including subagents" (Claude) or "This thread only" (Codex), plus "· N models" when a Claude or Codex session used more than one model (Codex has no role tags).
- **Token-kind bar and rows.** One bar split by dollars, then one row per kind in this order: uncached input, cache reads, cache writes, output. A row has a colour dot, the label, "tokens · $/M" (when a single price applies, see the price rule) or "tokens" only, and the dollars at the right, to the cent. A kind with no tokens has no row and no bar segment. Codex keeps the same four labels (its cached input is "Cache reads"; its cache writes are "Cache writes").
- **Price rule.** A row shows a price per million only when the session used exactly one model and every token of that kind was priced at one price. On a session with several models no row shows a price, even a kind that only one model used. A row whose tokens were priced at more than one price (one-hour cache writes next to five-minute ones, or some requests at a long-prompt rate) shows tokens and dollars only, and the sub-line below explains the mix. This settles the open point of the ticket: the price per million on a one-model Claude session is shown only when it is the true price of every token in the row, never "the 5-minute price only" beside dollars that include the one-hour price.
- **Sub-lines under the rows.** The one-hour and long-prompt lines are shown only when the row mixes prices (so the row has no price per million and the line explains why). When every token of the row had the one higher price (all writes one-hour, or every request at the long-prompt rate), the row shows that price and no line. Each line is shown only when it applies:
  - Claude, one-hour writes: the number of one-hour write tokens and that they cost more ("Cache writes include 80K one-hour writes at a higher price.").
  - Claude or Codex, long-prompt requests: the number of requests priced at the long-prompt rate and that this rate is higher.
  - Codex, reasoning: "Output includes 31K reasoning tokens." The reasoning count comes from the thread's reported total, since reasoning is a subset of output and costs no extra.
- **By model.** Only when the session used more than one model. One row per model: name, the role tag, the dollars, and a thin bar of the model's share of the total. Sorted by dollars, biggest first, ties by name. The role tag ("· main", "· subagent", or both when the same model ran in both) appears only on a Claude session that has subagents. A model priced with a fallback row has a second line "Priced as <row>" in the waiting tone. A model that has no tokens is not listed.
- **Main agent and subagents.** Only on a Claude session with at least one subagent transcript: a two-colour bar, with "Main $x" and "Subagents $y" under it. The two add up to the total, up to display rounding.
- **Footer line (a disclosure button, closed on every open).** One line: "Estimate at API list prices · prices read <date>". When models were priced by fallback it adds "· N fallback" in the waiting tone. On Codex it adds "· child threads not counted". The line may wrap to two lines (on the 22rem popover and on a 360px phone); it is never truncated, because it carries facts the person needs. This settles the ticket's open point for Codex: the footer line states it, as well as the scope line "This thread only" in the head.
- **Opened notes.** The estimate is at API list prices and a subscription is not billed this way; one sentence per fallback model naming the model and the row used; for Codex, "Child threads are not counted."; and "Prices read <date>." (Each Claude session's date is the Claude table's, each Codex session's the Codex table's.)
- Wording in the mock is a sample, not final. The implementer writes the exact copy, keeping the facts above.

### Context popover change

- The "total tokens" block (total tokens, the cost, the scope, token totals by kind, reasoning, main versus subagent tokens, the note on repeated input) is removed from the context popover. The ring's popover keeps its head, split bar, first and peak request, remaining room, reported capacity, compactions, stale note and first-request note. Its split bar and the three cache figures still come from the latest request and are unchanged.

### Server: the cost breakdown

The cost breakdown is a new part of the session usage the server already sends with each session. The implementer picks every name, field and JSON key; this block fixes only what it holds.

- **Single pass.** The breakdown, the existing total and the existing per-file figures come from the same reduction over the transcript, one reply (Claude) or one request (Codex) at a time. The price arithmetic exists once: the per-reply cost function becomes the sum of the per-kind dollars it now also returns, so the total, the kind rows and the model rows cannot drift apart. Token counts in the breakdown are counted in that same pass; they are not taken from the separate cumulative totals.
- **Per kind.** Tokens and dollars for uncached input, cache reads, cache writes and output. For Claude, the cache-write dollars include both the five-minute and the one-hour price, and the breakdown also reports the one-hour write tokens. For Codex the cache-write dollars use the existing 1.25 factor on the input price.
- **Price per kind.** The breakdown carries a price per million for a kind only under the price rule above. The server decides this, so the web does no arithmetic and never guesses.
- **Long-prompt requests.** The number of replies or requests priced at the long-prompt rate.
- **Per model.** For each model: its name as the transcript gives it, its dollars, its tokens, and for Claude the role (main, subagent, or both). When the model was priced by a fallback row, the row used, as a model name the web's model-name helper can format. The fallback test is "the price table has no row for this model's own version", for Claude per `lookupPrice` and for Codex per `codexPriceFor`; today both silently fall back.
- **Main versus subagents (Claude).** The dollars of the main transcript and of all subagent transcripts. The existing main and subagent token fields on the wire are replaced by these dollars.
- **Prices read.** The date each price table was read, sent per session with the breakdown. A table that has no date today gets one, held in the code beside the table and stated in its comment.
- **Dead wire fields.** After the move, nothing in the web reads the total-tokens, main-tokens, subagent-tokens and per-kind totals fields (the cost breakdown carries its own tokens). They are removed from the wire, the usage clone and the generated types, so no consumer is left with two sources. Context fields (the latest-request input, cache read and cache write tokens, first and peak request, compactions, capacity, stale flag) stay.
- **Scope.** The existing scope field stays and says "conversation" or "thread"; the popover derives the head line and the Codex child-thread notes from it.
- **Clone.** The server caches each session's usage and hands out deep copies; the breakdown's slices and pointers are deep-copied too (an existing test fills every field by reflection, so a missed field fails it).
- **Existing numbers stay.** The estimated total for any transcript is unchanged by this work. Only an added breakdown is new.

### Prices read date

- The Codex table's comment already says "read 2026-12-02". It becomes a value the server can send.
- The Claude table has no date. Its rows were added in one commit on 2026-12-02 and have not changed since (history of the price table), so the Claude read date is **2026-12-02**, the same as Codex. The implementer records it with the table as a value and does not re-read the pricing page. A later change to a price row must change the date in the same commit.

### Fallback detail

- A Claude model whose id has no tier word, or whose tier has no row for its version, is a fallback model; so is a Codex model with no exact row. A reply with no model name at all is listed as "Unknown model", priced by the same fallback. The web shows that label for an empty name itself and does not pass it through `modelName` (which would print "Claude CLI default").
- The server leaves zero-token models out of the per-model list. That list is "the models a session used" everywhere: the price rule, "· N models", the "By model" condition and the fallback count. Only models with tokens are listed and counted. A zero-token model (Claude Code writes `<synthetic>` replies with zero usage) is neither listed nor counted as a fallback model.
- "N fallback" counts models, not replies.

### Rounding

- Dollars in rows are shown to the cent, like the total. Each row is rounded on its own, so the shown rows can differ from the shown total by a few cents (at most half a cent per row: up to 2 cents for four kind rows, N/2 cents for N model rows, 1 cent for the main and subagent amounts). The server's figures are exact: the rows add up to the total up to float error. The popover does not adjust any figure to hide the display rounding.

### Gallery

- The web gallery already has cases for the context popover. The cost popover gets cases for the three mock states (one-model Claude, Claude with subagents and a fallback, Codex), and the context popover's cases lose the total-tokens block. The gallery registry test's rules for helper files apply to any new helper file.

### Sample texts

The mock holds no `data-mock-sample` element, so there are no program-printed sample texts. Model names, token counts and dollar amounts in the mock are made-up sample data and are not final.

## Testing Decisions

A good test checks what a person or the server's client sees (rendered text, wire values), not how the code arrives at it. The invariants to test are the sums: kind rows add up to the total, model rows add up to the total, main plus subagents equals the total, and the total equals the figure that existed before.

Seams (one per layer, the existing ones):

1. **The server's usage read for a conversation** (the `ConversationUsage` read of a transcript on disk, in the livereads package). It turns a real Claude transcript with subagent files, or a Codex rollout, into the session usage. Every pricing rule (single price, one-hour writes, long-prompt requests, fallback detection, role tags, main versus subagent dollars, dates) is tested here by writing small transcripts, as the existing usage tests do. Reason: it is the highest point that holds all the rules, and it is the contract the web depends on. Existing per-price unit tests for the per-reply cost stay as they are and prove the total did not change.
2. **The footer line rendered with a session fixture** (the existing `FooterLine` render test). It renders the popover from a session carrying the usage, opens it by clicking the figure and asserts text and absence: rows, by-model and main-versus-subagent parts present or absent, fallback wording, the disclosure, and the context popover without the old block. Reason: every composer renders the footer line, so one component test covers all of them, and it already has the helpers for sessions and wide or narrow screens.
3. **One browser flow** against a new fixture scenario, for what only a browser shows: the popover opens from a real composer, fits at 1280px and at 360px without clipping, and stays out of the context popover's way. Reason: layout and the real server round trip. It is one new flow on the new `cost-popover` scenario, listed in `webui/e2e/CATALOG.md` (flow 202's scenario does not seed these sessions).

Prior art:

- Server: the existing tests of the conversation usage read, which write transcripts and check the sent figures and the clone.
- Web: the existing footer line and Agents composer tests that open the context popover and the old cost tooltip. The tests that look for the old tooltip and the old total-tokens block are rewritten, not deleted: their intent (cost shown, details shown) moves to the new popover.
- Browser: the context-window flow for the badge and popover.

## Verification

Each entry lists the surfaces, the flows to run, the checks, and the new flows or scenarios to write. The new scenario is `cost-popover` (a fixture scenario, new). It seeds, through transcripts and a rollout: a one-model Claude session with only five-minute cache writes and no subagent; a Claude session with a main transcript on one model and two subagent transcripts on two other models, with one-hour cache writes and one model that has no price row; and a Codex session with reasoning tokens. The scenario's model names are fixture text and are not asserted as the product's real wording.

Cost popover opens and fits (stories 1 to 6)
- Surfaces: the web composer footer on the Agents session page and the Design page, and the chat draft and chat log composers (covered by the `FooterLine` render test, seam 2, since every composer renders it); `gx agents list --json`.
- Flows to run: the context-window flow (catalog flow 202), to prove the badge, its popover and its locator did not change.
- CLI and server checks: `gx agents list --json` on the `cost-popover` scenario shows `usage.estimated_cost` and the cost breakdown for the Claude and Codex sessions; the scenario also seeds a session of a harness that is neither Claude nor Codex and a Codex thread with no priced request, and `gx agents list --json` shows no `estimated_cost` and no breakdown for both.
- New flows or scenarios to write: scenario `cost-popover`. A flow that opens the figure by click and by keyboard (Tab, Enter) on each of the three sessions and sees the dialog "Cost details"; checks that the figure is a button named "Cost details" with the dotted underline; with no figure on the two unpriced sessions. The `FooterLine` render test renders the figure on the chat draft and chat log composers too.

Head, scope and rows (stories 7 to 16, 20, 35, 36)
- Surfaces: the cost popover on the three seeded sessions; `gx agents list --json`.
- Flows to run: none from the catalog covers it; the new flow below runs.
- CLI and server checks: for each seeded session, `gx agents list --json` gives a total equal to the sum of the kind dollars and the sum of the model dollars, exact up to float error (1e-9); a seam 1 test covers the wire for a Codex thread with two models (two model entries, no role), for an empty model name (an entry with an empty name and its fallback row), and for a `<synthetic>` zero-token line (no entry for it, and a one-model Claude transcript with that line still carries a price per kind and one model); the main and subagent dollars add up to the total, exact up to float error (1e-9); a seam 1 test of a session whose cache writes are all one-hour gives a price per kind; the one-model Claude session's rows carry a price per million and the multi-model session's rows carry none; a kind with zero tokens is absent.
- Render test checks (seam 2, the `FooterLine` render test): a Codex session with two models shows "· 2 models" and "By model" with no "main" or "subagent" tags; an empty model name shows "Unknown model", not "Claude CLI default"; kind dollars whose rounded sum is one cent off the rounded total (three rows of $0.006 shown as $0.01 each, a total of $0.018 shown as $0.02) show each row and the total at its own rounded value, with no adjustment; a row whose tokens all had one higher price (all one-hour writes) shows its price and no sub-line.
- New flows or scenarios to write: in the new flow, read the popover text on the one-model Claude session ("Conversation, including subagents", four rows with "$/M", dollars) and on the Codex session ("This thread only"); check the total in the popover equals the figure in the footer. Mock states: `claude-one-model`, `codex`.

Sub-lines (stories 17 to 19)
- Surfaces: the cost popover on the multi-model Claude session and the Codex session.
- Flows to run: none from the catalog.
- CLI and server checks: `gx agents list --json` shows the one-hour write token count on the multi-model Claude session and the reasoning token count on the Codex session; a session with no one-hour writes and no reasoning shows neither.
- New flows or scenarios to write: the flow reads the one-hour writes line on the multi-model Claude session and the reasoning line on the Codex session, and sees neither on the one-model session. The long-prompt line is covered by the server tests (seam 1) for the wire value and by the `FooterLine` render test (seam 2) for the rendered line; the flow need not seed one.

By model and main versus subagents (stories 21 to 28)
- Surfaces: the cost popover on the multi-model Claude session; `gx agents list --json`.
- Flows to run: none from the catalog.
- CLI and server checks: `gx agents list --json` shows the models biggest first, each with a role, a fallback row on the model with no price row, and main plus subagent dollars equal to the total, exact up to float error (1e-9); the one-model session shows no model list and no main-versus-subagent split.
- New flows or scenarios to write: the flow reads the "By model" rows in order, the role tags, "Priced as <row>" on the fallback model, the "Main" and "Subagents" amounts, and "· 1 fallback" in the footer line. Mock states: `claude-subagents`.

Footer line and notes (stories 29 to 32)
- Surfaces: the cost popover footer line and its opened notes on the three seeded sessions.
- Flows to run: none from the catalog.
- CLI and server checks: `gx agents list --json` shows the prices-read date for the Claude and Codex sessions (both `2026-12-02`).
- New flows or scenarios to write: the flow reads the footer line on each session (API list prices, the date, the fallback count only on the fallback session, "child threads not counted" only on Codex), opens it and reads the notes (subscription sentence, fallback sentence, "Child threads are not counted." on Codex only), then closes and reopens the popover and sees the notes closed.

Narrow screen (story 33)
- Surfaces: the cost popover at 360px on the multi-model Claude session.
- Flows to run: none from the catalog.
- CLI and server checks: none.
- New flows or scenarios to write: the flow, at 360px, opens the popover and checks it is inside the viewport with 0.5rem margin, scrolls inside itself when taller than the screen, and wraps the footer line without truncation. Mock states: `narrow-claude-subagents`.

Context popover (story 34)
- Surfaces: the context popover on a Claude and a Codex session.
- Flows to run: the context-window flow (catalog flow 202).
- CLI and server checks: none.
- New flows or scenarios to write: in the new flow, open the context badge on the one-model Claude session and see the split, first and peak request and remaining room, and none of "total tokens", "Uncached input" or "Main agent". Mock states: `context-popover-after-move`.

Live update (story 37)
- Surfaces: the cost popover while a session works.
- Flows to run: the context-window flow (catalog flow 202) shows the badge grows without a reload; its mechanism (a usage line appended to a keyed transcript) is the one to reuse.
- CLI and server checks: after a usage line is appended to the Claude session's transcript, `gx agents list --json` shows a larger total and the same total in the breakdown.
- New flows or scenarios to write: the flow opens the popover, keeps it open, appends a usage line, and sees the new total in the open popover and in the figure without a reopen.

**Mock states**
- `$(gx tickets root)/cost-popover/mocks/01-cost-popover-look.html`, `claude-one-model`, 720px, scenario `cost-popover` (new, the one-model Claude session), parts `composer`, `cost-figure`, `cost-popover`.
- `$(gx tickets root)/cost-popover/mocks/01-cost-popover-look.html`, `claude-subagents`, 720px, scenario `cost-popover` (new, the multi-model Claude session), parts `composer`, `cost-figure`, `cost-popover`.
- `$(gx tickets root)/cost-popover/mocks/01-cost-popover-look.html`, `codex`, 720px, scenario `cost-popover` (new, the Codex session), parts `composer`, `cost-figure`, `cost-popover`. The mock does not show "child threads not counted" in its footer line; this spec adds it (see Footer line).
- `$(gx tickets root)/cost-popover/mocks/01-cost-popover-look.html`, `narrow-claude-subagents`, 360px, scenario `cost-popover` (new, the multi-model Claude session), parts `composer`, `cost-figure`, `cost-popover`.
- `$(gx tickets root)/cost-popover/mocks/01-cost-popover-look.html`, `context-popover-after-move`, 720px, scenario `cost-popover` (new, the one-model Claude session), parts `composer`, `cost-figure`, `context-popover`.

## Out of Scope

- Changing what the estimate counts: adding Codex child threads, real subscription billing, regional price uplifts. The popover explains today's number.
- Cost displays outside the composer footer: the epic costs page and the Stats Spend charts.
- A live price lookup. Both price tables stay hard-coded API list prices.
- Cost for harnesses gx cannot price today (any harness other than Claude and Codex).
- A per-request or per-turn cost list.
- Keeping the "total tokens" number anywhere. The mock removes it with the block.

## Further Notes

- The charting decisions (map `gx:cost-popover`) and the approved mock (ticket 01, layout B "Bars") are the source for the layout. Rejected layouts A (ledger table) and C (tabs) are not built.
- The Claude price table is also copied in a script that keeps a parity test. The date added here is data about the table, not a price, so the copy needs no change. `ralphloop/metrics/pricing_parity_test.go` compares only `long_prompt_over` and each row's tier, version, price columns and long price, so the date is not part of `PRICES_JSON` and `scripts/authoring-cost.py` stays as it is.
- The popover must never show a number the footer figure does not show: the figure and the breakdown are read from the same cached usage, so they update together.
