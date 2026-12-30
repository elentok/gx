Part of the [gx README](../README.md). See also the [git TUI](tui.md) and [CLI](cli.md) docs.

## Configuration

Optional config file at `~/.config/gx/config.json` (run `gx config edit` to open it).

| Key                        | Type                            | Default   | Description                                                                                                                                                                                  |
| -------------------------- | ------------------------------- | --------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `use-nerdfont-icons`       | boolean                         | `true`    | Enable Nerd Font pill-shaped badges and icons throughout the UI.                                                                                                                             |
| `image-diffs`              | boolean                         | `true`    | Render inline image diffs (via the kitty graphics protocol) in the status diff panel on supported terminals.                                                                                 |
| `stage-diff-context-lines` | integer (0–20)                  | `1`       | Number of context lines shown around each diff hunk in the staging view.                                                                                                                     |
| `input-modal-bottom`       | integer \| `"N%"` \| `"center"` | `"5%"`    | Vertical position of text-input overlays. An integer is a fixed line count from the bottom; a percentage string (e.g. `"10%"`) is relative to screen height; `"center"` centers the overlay. |
| `name-aliases`             | object                          | `{}`      | Map of exact worktree full-names to display aliases, applied before the normal dash-segment compression.                                                                                     |
| `execution-queue.max-agents-per-epic` | integer (≥1) | `2` | Maximum agents that may run concurrently within one epic. A project's `project.json` can override it. |
| `execution-queue.max-one-off-agents` | integer (≥1) | `3` | Maximum agents that may run concurrently across one project's one-off tickets. A project's `project.json` can override it. |
| `execution-queue.max-judges` | integer (≥1) | `2` | Maximum Judge agents that may run concurrently across all projects. Global only. |
| `execution-queue.judge-starts-per-hour` | integer (≥1) | `6` | Maximum Judge starts in any 60 minutes across all projects. Global only. |
| `execution-queue.judge-five-hour-stop-mark` | integer (1–98) | `70` | When the 5-hour usage window is at or above this percent, no new Judge starts. Global only. |
| `execution-queue.judge-weekly-stop-mark` | integer (1–98) | `80` | When the weekly usage window is at or above this percent, no new Judge starts. Global only. |
| `agents.<claude\|codex>.judge.model` | string | `""` | Model of the Judge agent. Empty uses the agent's worker model (`agents.<claude\|codex>.model`). A project's `project.json` can override it. |
| `agents.<claude\|codex>.judge.effort` | string | `"medium"` | Effort of the Judge agent. Empty passes no effort flag. A project's `project.json` can override it. |
| `agents.codex.app-server-pilot` | boolean | `false` | Use a private Codex App Server for new plain web Codex chats. Also available in Settings under Agents → Agents → Sessions. Restoring an exited pilot chat continues its history using the regular Codex terminal launch. |
| `fix-batch.max-follow-ups` | integer (≥1) | `4` | Maximum follow-ups in one Fix batch. A project's `project.json` can override it. |
| `fix-batch.max-work-tokens` | integer (≥1) | `77000` | Maximum estimated real-work tokens in one Fix batch. A project's `project.json` can override it. |
| `fix-batch.max-epic-tickets` | integer (≥1) | `40` | Maximum tickets made from follow-ups in one Ready epic. A project's `project.json` can override it. |
| `execution-queue.retry-storm-launches` | integer (≥1) | `3` | Consecutive failed launches of one ticket before it is paused as `retry-exhausted`. |
| `execution-queue.spin-cycles` | integer (≥1) | `3` | Pause/re-claim cycles of one ticket within `spin-window` before it is quarantined as `spinning`. |
| `execution-queue.spin-window` | duration string | `"5m"` | Window for counting `spin-cycles` (Go duration, e.g. `"90s"`). Unparsable or non-positive values keep the default. |
| `execution-queue.waiting-slot-grace` | duration string | `"10m"` | How long a waiting agent counts toward the slot caps before it releases its slot and stays alive. Unparsable or non-positive values keep the default. |
| `execution-queue.max-released-agents` | integer (≥0) | `5` | Maximum waiting agents that hold a released slot at once, across projects. The next waiting agent keeps its slot. `0` disables release. |
| `agent-runner` | `"auto"` \| `"pty"` \| `"headless"` | `"auto"` | How gx hosts agents. `auto` picks the PTY runner (the default) when `claude` is on PATH. A stored `herdr` is read as `auto`, with a warning. Read when the server starts. |
| `runner-wait` | duration string | `"5s"` | N, the wait the agent runners bound their guards by (busy guard, `/` idle-after-N, Interrupt). Go duration, e.g. `"10s"`; unparsable or non-positive values keep the default. Read when the server starts. |
| `budget.soft-limit`        | dollars (float)                 | `20`      | Estimated API-equivalent-cost soft limit. Set to `0` to disable.                                                                                                                             |
| `budget.hard-limit`        | dollars (float)                 | `30`      | Estimated API-equivalent-cost hard limit. Set to `0` to disable. Bumped up to `soft-limit` on load if it's set at or below a nonzero `soft-limit`.                                          |
| `budget.notification-thresholds` | array of dollars (float)  | `[5, 10, 15]` | Estimated API-equivalent-cost thresholds at which a notification fires. Sorted and deduped on load.                                                                                    |
| `budget.cost-orange-limit` | dollars (float)                | `5`       | The header cost turns orange above this amount. Zero, a negative number or a non-number falls back to `5`. If it is at or above `cost-red-limit`, both fall back to `5` and `15`. |
| `budget.cost-red-limit`    | dollars (float)                 | `15`      | The header cost turns red above this amount. Zero, a negative number or a non-number falls back to `15`. If `cost-orange-limit` is at or above it, both fall back to `5` and `15`. |
| `disk-space.warn-below`    | size string                     | `"20G"`   | Free space below which gx warns. Sizes are decimal (`G` is 10^9 bytes); `GiB` is binary. `"0"` turns the warning off. Raised to `clean-below` if it is non-zero and lower.                   |
| `disk-space.clean-below`   | size string                     | `"10G"`   | Free space below which gx runs the cleanup command. `"0"` turns cleaning off.                                                                                                                |
| `disk-space.cleanup-command` | array of strings (argv)       | `["go", "clean", "-cache"]` | The cleanup command, not a shell string. `[]` turns cleanup off. A project's `project.json` can replace it (`[]` turns it off for that project). |
| `server.web.listen`        | string | `"127.0.0.1:7422"` | The web UI address. `""` turns the web UI off. Needs a restart. |
| `server.web.allowed-hosts` | array of strings | `[]` | Host names the web listener accepts besides IP literals and `localhost` (e.g. a MagicDNS name). Any other Host gets a 403. Reloads without a restart. |
| `server.web.files.roots` | array of strings | `[]` | Extra folders the web UI may show files from, besides project repos, worktrees, the tickets store and temp folders. Edit with `gx server files-roots add\|remove`. |
| `server.web.totp`          | boolean | `true` | Whether web login asks for an authenticator code besides the password. Reloads without a restart. |
| `server.web.strict-tls`    | boolean | `true` | Whether the web listener only accepts HTTPS connections that use post-quantum key exchange. Reloads without a restart. |
| `server.web.cookie-rotation` | boolean | `true` | Whether web login cookie values are swapped. `false` turns off rotation only: the 30-day idle limit and the sign-out on a replaced value stay. Reloads without a restart. |
| `agents.default-harness` | `"claude"` \| `"codex"` | `"claude"` | The harness new sessions use. The server will not start when its program is not on PATH (under `agent-runner` `auto` or `pty`). A project's `project.json` can override it. Reloads without a restart. |
| `log.important-refs`       | array                           | see below | Rules for highlighting important refs in the log view. Refs matching a rule get a bright colored badge and are sorted to the front; all others get a dim surface badge.                      |
| `log.hide-refs`            | array of strings                | `[]`      | Regular expressions matched against full ref names. Matching refs are hidden from the log view entirely. Takes priority over `important-refs`.                                               |

### `log.important-refs`

Each rule is an object with:

- `patterns` — list of regular expressions matched against the full ref name
- `color` — badge color: a named Catppuccin color (`blue`, `green`, `yellow`, `orange`, `mauve`, `teal`, `red`, `surface`) or a hex value (`#rrggbb`)

Rules are evaluated in order — the first match wins. The rule order also controls sort priority: refs matching earlier rules appear first in the badge list.

Default:

```json
[
  {
    "patterns": ["^main$", "^master$", "^origin/main$", "^origin/master$"],
    "color": "yellow"
  },
  { "patterns": ["^v\\d"], "color": "blue" }
]
```

Example config:

```json
{
  "$schema": "https://raw.githubusercontent.com/elentok/gx/main/docs/config-schema.json",
  "use-nerdfont-icons": true,
  "stage-diff-context-lines": 3,
  "execution-queue": {
    "max-agents-per-epic": 2
  },
  "budget": {
    "soft-limit": 20,
    "hard-limit": 30,
    "notification-thresholds": [5, 10, 15]
  },
  "log": {
    "important-refs": [
      {
        "patterns": ["^main$", "^master$", "^origin/main$", "^origin/master$"],
        "color": "yellow"
      },
      { "patterns": ["^v\\d"], "color": "blue" },
      { "patterns": ["prod", "staging"], "color": "#fab387" }
    ],
    "hide-refs": ["^origin/HEAD$"]
  }
}
```

A project's `project.json` (in the ticket store) has its own schema. gx writes it into every
project.json it creates or rewrites:

```json
{
  "$schema": "https://raw.githubusercontent.com/elentok/gx/main/docs/project-schema.json"
}
```
