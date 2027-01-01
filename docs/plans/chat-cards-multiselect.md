# Chat cards in every gx chat, with multi-select

- [x] Add `type: multi-select` to chat cards: the block parser (`recommended` takes a list of ids), round cards, the web answer sheet and the reply text. `gx tickets ask` refuses the type. Document it in `gx-tracker-questions.md` and `gx-grilling`.
- [ ] Add a short note to the prompt of every gx web chat (Claude and Codex) to ask with chat cards instead of the built-in question tool, and make `gx-follow-up` do the same. Ticket agent prompts stay as they are.
