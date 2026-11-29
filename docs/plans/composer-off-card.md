# Composer off card

Design: mock E2 in [composer-off-card-mocks.html](composer-off-card-mocks.html).

## Decisions

- Applies to Queue, Design and Triage agents, as today.
- While locked, a card replaces the message box.
- Top row: lock icon, "Composer off" with "gx is driving" under it, and a "Turn on" button.
- Below a thin divider: model name and context size.
- The attach and "Interrupt" row is hidden while locked.
- "Turn on" still opens the confirm dialog.
- The line "gx is driving this agent, so the composer is off." is removed.

## Tasks

- [x] Show the card instead of the composer while locked (`webui/src/agents/SessionView.tsx`, `AgentComposer.tsx`), keeping the draft
- [x] Update `webui/src/agents/AgentsPage.composer.test.tsx`
- [x] Update `webui/e2e/agents-session.e2e.ts`, `webui/e2e/design.e2e.ts` and `webui/e2e/CATALOG.md` for the "Turn on" button
- [x] Check it in a browser at phone width
