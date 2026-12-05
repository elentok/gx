# Why the chat stops following the newest line

Map ticket `gx:chat-question-tab/01`. Code read at `9b290b8f8` (the `chat-question-tab-design` branch head). All
runs were on that commit's web build, in a fixture server (`bg-progress`, session linked to `design-epic`, so
both the Agents page `#/agents/<id>` and the Design page `#/d/demo:design-epic` show the same session).

## Answer

The cause is in `onScroll` of `webui/src/useFollowScroll.ts`, not in the Working card's size. The hook decides
"the reader left" from a scroll event whose `scrollTop` went down, `scrollHeight` did not shrink and the gap is
at least 80px. A layout clamp produces the same event. When the Working card shrinks (or collapses), the box
grows, the browser clamps `scrollTop` upward, and a new message that lands before the scroll event is delivered
makes the gap larger than 80px. The hook reads that as the reader scrolling up, sets `stuck = false`, and never
pins again (`pin` returns at once while `stuck` is false). The Working card is the trigger, because it is the
only thing that changes the box size every few seconds. It is not special: a question card docking under the
chat, the keyboard or any other change that makes the box grow does the same.

## Event order (WebKit, reproduced)

1. The chat is following: `stuck = true`, `scrollTop = scrollHeight - clientHeight`, `lastTop` equal to
   `scrollTop`.
2. The Working card collapses or its rows go. The box grows (here 191px to 421px). Layout clamps `scrollTop`
   to the new maximum, which is lower. A scroll event is queued.
3. Within a few ms (1 to 4 ms in the probe) a message arrives: `scrollHeight` grows by 300px. No frame has run
   yet, so the `ResizeObserver` has not pinned.
4. The scroll event is delivered before the `ResizeObserver` step of the same frame. In the handler:
   `scrollTop < lastTop`, `scrollHeight >= lastHeight` (it grew, so the "shrinking content" exemption does not
   apply) and `gap = scrollHeight - scrollTop - clientHeight` is 312, over 80. `stuck` becomes `false`.
5. The `ResizeObserver` callback runs `pin`, which returns because `stuck` is false. The chat is now 312px
   above the newest line and stays there while more messages arrive.

Values at the moment it broke (Agents page, WebKit, `card,grow` at 1 ms):
`scrollTop 30175, scrollHeight 30908, clientHeight 421, gap 312, lastTop 30175 (set by the handler), lastHeight
30908 (set by the handler), stuck false`. Design page, same sequence: `scrollTop 21039, scrollHeight 21797,
clientHeight 446, gap 312, stuck false`. Before the event the box was 191px (Agents) or 216px (Design) tall and
the gap was 0.

A second, rarer failure with the same root: the box grows, is clamped (scroll event with gap 0, `stuck` stays
true) and shrinks back to its old size before the next `ResizeObserver` step. The observer compares with the last
size it reported, sees no change, and never fires. Result: `stuck = true`, `scrollTop 3602, scrollHeight 4023,
clientHeight 191`, gap 230, nothing re-pins. Reproduced by clicking the card's collapse button twice, one frame
apart.

## What did and did not break

Real runs, Agents page and Design page (`webui/e2e/CATALOG.md` flow 219 setup: `bg-progress`):

| Change | Chromium | WebKit |
| --- | --- | --- |
| New message, 50 in a row 250 ms apart | follows | not run |
| Working card collapse then expand (400 ms apart) | follows | follows |
| Open and close 4 task rows (card grows and shrinks) | follows | follows |
| Card change, then a 300px message within 1 to 4 ms | follows (0 of 44 pairs) | stops (2 and 3 of 44 pairs, Agents and Design) |
| Card collapse and expand one frame apart | follows | stops (4 of 4 repeats with the first fix candidate; once in a random run) |
| Random mixed card, grow and shrink sequences | follows (0 fails in 80 and in 120) | 1 fail in 80, 1 in 120 |

Chromium did not fail because it scrolls anchored content for us: with `overflow-anchor: none` the clamp still
happens, but its scroll event arrives a frame later, after the `ResizeObserver` pin has moved `lastTop`. WebKit
(Safari, which includes every iPhone browser) has no scroll anchoring and delivers the clamp's scroll
event before the observer. So the bug is mostly a Safari bug. It is also a logic bug the spec allows in any
browser: "run the scroll steps" comes before "run the resize observers" in "update the rendering".

In the runs above, a new message alone (Chromium only), a card collapse alone and an opened task row never broke
it. Streamed text, a card appearing or disappearing with the session state, and Chromium with the reader input
were not run. A question card docking was not run for lack of a fixture with a live question and a working agent, but the code
path is the same: `CardSheet` sits under `ChatMessages` in the same flex column and changes the box height. A
question card that docks and then leaves is a box shrink then grow, the same shape as the collapse test.

## Other callers

- `webui/src/agents/SubagentPage.tsx`: `topAnchor`, so the Working row is inside the scroller. The box only
  changes with the viewport, so the card cannot trigger it. The same logic flaw is reachable through a viewport
  change (the keyboard) plus a message. Same hook fix covers it.
- `webui/src/restart/DevBuildOutput.tsx`: a fixed 180px box with no card. The box never resizes. The content window
  can shrink and grow (the server sends a moving window), so a clamp plus growth in one frame can reach the same
  state. Same hook fix covers it.
- The Design page (`ChatLog`) uses the same `ChatScroller` and `bottom` card, and failed in the same way.

## Proposed fix

Do not infer the reader's intent from `scrollTop`. Only the reader's own input leaves the chat; every scroll
event only re-arms following.

- `stuck = false` only from input: `wheel` with `deltaY < 0`, a `touchmove` with the finger moving down, `keydown`
  of ArrowUp, PageUp or Home, and a scroll while the scrollbar is held (`pointerdown` on the box itself, ended by
  `pointerup` or `pointercancel`).
- `onScroll` keeps `gap < 80` as the way back to following. It no longer reads `lastHeight`. `lastTop` is only for
  telling a scrollbar drag up from one down.
- In `onScroll`, while `stuck` and the gap is 80px or more, call `pin()`: that gap cannot come from the reader.
- In `onScroll`, while `stuck`, check once on the next animation frame and `pin()` if the gap is then 80px or
  more. That catches the box that grew and shrank back with no observer callback. It is one frame per scroll
  event, no timer loop.
- The listeners attach in the existing `useLayoutEffect`, so callers (`ChatScroller`, `DevBuildOutput`) keep the
  `{ ref, innerRef, onScroll }` API. No change in the callers.

The candidate is on this branch: `webui/src/useFollowScroll.ts`, with its test.

This removes the cause (a layout clamp being read as intent), not a special case for the Working card, and it
leaves the card outside the scroller as the design wants.

Not covered by a real run: scrollbar drag, touch and key input are tested in jsdom only; the wheel path was run
in WebKit (wheel up stops following, a new message does not move the reader, wheel down to the bottom follows
again). A macOS overlay scrollbar may not send `pointerdown` to the box: check it before shipping, and if it does
not, fall back to treating a scroll up with no layout change (`clientHeight` equal and `scrollHeight` not
shrunk since the last event) as the reader.

## How a test proves it

A vitest on the hook is enough, because the failure is in the order of events, which jsdom can replay with mocked
`scrollTop`, `scrollHeight` and `clientHeight`. It does not prove the browser's layout. These tests in
`webui/src/useFollowScroll.test.tsx` fail on the hook at `9b290b8f8` and pass on the candidate (checked: both
clamp tests failed with `expected 570 to be 1300` and `expected 570 to be 1000` on a copy of the old hook):

- `keeps following when the box grows and a message lands before the clamp's scroll event`
- `takes the bottom back when a clamp's scroll event finds the box at its old size`
- `takes the bottom back when the box returns to its old size after a clamp` (fake `requestAnimationFrame`)

The reader-leaves tests (wheel, scrollbar drag, finger, key) pin the new input rule. `ChatLog.test.tsx` and
`RestartDuringBuild.test.tsx` scroll up with a bare scroll event today; they need a `wheel` event first (done on
this branch). No Playwright flow is needed: the real-browser reproduction depends on WebKit's event order, and
the e2e suite runs Chromium, where it does not fail. Rerun the manual probe in WebKit once after the change.

## Probes (for rerunning)

Fixture `go run ./testutil/gxfixture --env bg-progress`; browser `playwright-cli --browser=webkit`. In the page:
find the scroller as `[data-mock-part=card]`'s previous sibling, read the hook's refs through the React fiber
(`memoizedState` list: `ref`, `innerRef`, `stuck`, `lastTop`, `lastHeight`), then run pairs of changes (click the
card's `Collapse Working card` button, append a 300px div to the inner wrapper) with a 0 to 32 ms gap and print
`stuck`, `scrollTop`, `scrollHeight`, `clientHeight` after 250 ms. A pair that ends with `stuck false` or a gap
over 2px is the bug. After the fix: 0 bad of 220 pairs and 0 of 120 random sequences in WebKit.
