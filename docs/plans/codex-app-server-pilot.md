# Pilot Codex App Server for live chat

Test whether App Server makes gx's web chat controls more reliable while preserving Screen and session recovery.

- [x] Add a default-off opt-in under Settings → Agents → Agents → Sessions. The config key is `agents.codex.app-server-pilot` in `~/.config/gx/config.json`. It applies to new plain web Codex chats.
- [x] Have the holder start one private App Server per pilot chat and run the Codex terminal UI against it. Keep the existing first prompt and Screen. Record the selected backend and the thread ID with the gx session.
- [x] Use App Server events for the active turn ID. Make web Interrupt target the turn shown when the person clicked. If the turn ended or changed, refresh the chat.
- [x] Restore an exited pilot chat with the regular terminal launch and its saved Codex conversation ID. Keep the pilot backend when gx rejoins a live holder. Codex 0.174.0 remote resume raised a hook review dialog even when both processes carried gx's existing hook flags.
- [ ] Record how the current PTY chat handles a prompt, a question, an interrupt as a turn ends, and a gx restart. Use the same cases to compare the pilot.
- [x] Run two pilot chats at once on Codex 0.174.0. Check stale interrupts, questions answered in Screen, gx restart while App Server is alive, and App Server loss during a turn. Verify saved history resumes and the sandbox and reviewer match the current chat.
- [ ] Send follow-up prompts and question replies through the API after gx can reconcile a dropped acknowledgment without sending twice. Keep terminal input available through Screen.
- [ ] Compare missed or duplicate inputs, stale replies, interrupt results, restart recovery, and launch and idle overhead. Expand to more web chats if control and recovery improve. Evaluate queue agents after the chat pilot.

## Pilot checks so far

Codex 0.174.0 with the real gx holder and a mock model accepted the first prompt, reported the same thread ID through the SessionStart hook and Unix socket, and displayed a question in Screen. The TUI answered the question, and the App Server observer received the resolution. The effective policy was on-request approval, automatic review, and workspace-write sandboxing. An interrupt for the active turn produced an interrupted completion. Holder Stop removed the private socket.

On the same Codex version, an independent RPC client could reconnect and read just the current turn. An interrupt naming the wrong turn returned a refusal and left the active turn running. In a two-holder test, the first server refused the second chat's thread ID, and interrupting the first chat left the second turn running.

After a forced App Server exit, the holder recorded the loss and exited. Launching a regular holder on the saved Codex thread showed the original prompt and accepted a follow-up with the same sandbox and approval policy.

An isolated gx server created a pilot chat through the web API, then restarted while the turn was active. The holder, terminal UI and turn IDs stayed the same. Web Interrupt refused a stale request and interrupted the active turn after refreshing its state. The rollout confirmed that gx kept automatic review, workspace-write, network access and the configured extra writable directory even when the temporary Codex user config chose a different policy.
