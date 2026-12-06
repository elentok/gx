# Sidebar one-line row height (gx:sidebar-project-name/05)

Question: C2 is a one-line sidebar row 36px high at desktop width? C3 is it 40px at phone width (menu button 40px)?

## Answer

- C2 holds: the row frame is 36px at 1280x800. The sidebar is 280px wide.
- C3 holds: the row frame is 40px at 390x844. The sidebar is 344px wide.
- The height comes from the "More actions" menu button, not from the row's link. The link is 34px at both widths.

## Measurements

Scenario `mixed`, fixture built from branch `sidebar-project-name-design` at 796ee556a. Browser: `playwright-cli` session `sidebar-project-name-design`, viewport set with `resize`. Measured with `playwright-cli eval` and `getBoundingClientRect()` (width, height in CSS px).

| Element | Selector | Desktop 1280x800 | Phone 390x844 |
| --- | --- | --- | --- |
| Sidebar | `[aria-label="Sidebar"]` | 280 x 800 | 344 x 844 |
| Row frame (RowFrame) | `[data-gx-action="sidebar-row"]` | 279 x **36** | 343 x **40** |
| Row link | `a` inside the frame | 210 x 34 | 270 x 34 |
| Menu button | `button[aria-label="More actions"]` | 36 x 36 | 40 x 40 |
| Menu slot (MenuSlot box) | button's grandparent | 36 x 36 | 40 x 40 |

- The frame is 1px narrower than the sidebar (279 vs 280, 343 vs 344). This is consistent with a 1px sidebar border; not investigated.
- Only one row exists in `mixed`: epic `mixed-epic`, status "Not started". The scenario has no chat row, no draft row, no chat-draft row and no nested agent row, so none was measured. A row of those kinds needs another scenario (`drafts` has Design and chat drafts).
- On the phone viewport the sidebar is an off-canvas drawer (x = -344 until opened). The numbers above were taken after opening it with the "Menu" toggle (x = 0). Before opening, the layout heights were identical (frame 40, link 34, button 40).
- The "More actions" button has `opacity: 0` until hover or focus (always on for `hover: none`), but it still takes layout space, so the frame height does not change on hover.

## CSS source

- `webui/src/ui/menu/MoreActionsButton.tsx`: `useMoreActionsSize()` returns `useWide() ? "36px" : "40px"`. `MoreActionsButton` sets `w` and `h` to that size. On a phone it adds a `_before` pseudo-element with `inset: -2px` (44px hit area, no layout effect).
- `webui/src/shell/SidebarRows.tsx`:
  - `rowStyle.minH` is `34px` (the link). An agent (nested) row's link sets `minH="36px"`.
  - `RowFrame` is a flex row with `alignItems="center"` and no height of its own, so it is as tall as its tallest child.
  - Children of an epic row: chevron cell (20px wide), link (34px min), `MenuSlot` holding the `ItemMenu` trigger. The trigger is the 36px (wide) or 40px (phone) button, so it sets the frame height: 36px or 40px. The link, centred, is 34px.
  - `IconSlot` is 26px wide with a 26px icon, so it does not set the height.
  - The `Section` toggle (On hold, Other) is `minH="36px"` and is not a row.
- Consequence: if the menu button size changes, the row height follows. If the button is removed from the row, the height drops to the link's 34px (or the larger of the other children).

## How to reproduce

`gx brief web-build`, then `go run ./testutil/gxfixture mixed` (background), `go run ./testutil/gxfixture open mixed`, `playwright-cli -s=<session> resize 1280 800` (or `390 844`, then click the "Menu" button to open the drawer), then:

```
playwright-cli --raw -s=<session> eval "() => { const r = e => e && e.getBoundingClientRect().height; const f = document.querySelector('[data-gx-action=\"sidebar-row\"]'); return [r(document.querySelector('[aria-label=\"Sidebar\"]')), r(f), r(f.querySelector('a')), r(f.querySelector('button[aria-label=\"More actions\"]'))] }"
```

Fixture stopped at the end with `go run ./testutil/gxfixture stop mixed`.
