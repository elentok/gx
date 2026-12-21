# Shell rules

`gx agent guard-bash` refuses these calls, and each refusal costs a turn. Follow them from the first
call, in a main session and in every sub-agent.

## Short block

Paste this block, as is, into every sub-agent prompt.

```text
Shell rules (the guard hook refuses these calls):
- Never pipe `gx brief` or `gx check` into `tail`, `head` or `cut`, and never add `2>&1 |`. Run it alone: it already prints the result and the log path. For more, read the log path or use `gx brief log --grep`.
- Never write a file through the shell: no `cat > f <<EOF`, `cat >> f <<EOF`, `sed -i`, `python3 - <<EOF`. Use Edit or Write; write a scratch file or ticket body first, then use it.
- Always give `rg` an explicit path (`rg PATTERN .`), also after a pipe. A bare `rg` reads stdin and hangs.
- Run `gx config show` to see the gx config; never read the config file.
```

## Notes

- One shell command per call: a refused call runs nothing.
- Wording follows the refusals in `cmd/agent/agent_guard.go` (`guardBashReason`). Change both together.
