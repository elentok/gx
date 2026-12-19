# gx

[![CI](https://github.com/elentok/gx/actions/workflows/ci.yml/badge.svg)](https://github.com/elentok/gx/actions/workflows/ci.yml)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.png" />
  <source media="(prefers-color-scheme: light)" srcset="docs/logo-light.png" />
  <img src="docs/logo-light.png" alt="gx" width="520" />
</picture>

_gx_ is an agentic software factory for desktop and mobile.

- **Design flow.** An agent takes your idea through a map of decisions, asks you questions, writes a reviewed spec and turns it into small tickets.
- **Question cards.** An agent's questions show as cards with answer buttons, a recommended answer and room for a note.
- **Initiatives and Milestones.** A feature too big for one Design becomes an Initiative: an ordered list of Milestones. Each Milestone ships value and tests one assumption, and a Gate checks it before the next one starts.
- **Slices for reviewable PRs.** A Design's implementation splits into ordered Slices. Each Slice is one PR that reaches trunk on its own and leaves nothing half-built.
- **Autonomous implementation.** The ralph loop gives each ticket its own worktree and branch. It runs code review, spec review and verification before the work lands.
- **Smart-zone aware agents.** gx pauses and compacts a session before its context reaches the smart-zone ceiling.
- **Agent management.** List, prompt, interrupt and resume Claude and Codex sessions.
- **Web UI on desktop and phone.** The web UI is the main interface. A terminal UI is also available.
- **Workspaces and stars.** Group Designs, epics and chats into named workspaces, and star the ones that matter. Stars show on every device.
- **Security.** HTTPS with post-quantum key exchange, a password and an authenticator code, and one login per device. Agents share files as links behind that login.
- **Budget and notifications.** A daily budget caps spend. A push notification, Telegram or Slack tells you when an agent needs you.
- **Resource monitoring.** gx watches CPU, memory and disk space, and warns when disk space runs low.
- **Scheduled prompts.** Run a project prompt on a schedule, with history, overlap rules and run-now.
- **Stats and spend charts.** The Stats page charts throughput, cost and effort, and the Spend page charts spend against the limit.
- **Learning loop.** gx evolve reviews a finished epic. Follow-ups collect bugs and ideas found along the way, and a judge checks each one when it is filed.
- **Built on popular skills.** gx bundles adapted skills from Matt Pocock, Lauren Tan (pstack) and Cursor.
- **Git TUI.** gx is also a git TUI for worktrees, staging, history and stashes.

![The Epics page of the gx web UI, with several epics in a fake project](docs/screenshot-epics.png)

## Install

Hand [SETUP.md](SETUP.md) to your coding agent, or follow it by hand. To use your agent, paste this line:

> Follow SETUP.md in github.com/elentok/gx to install gx.

## First steps in the web UI

1. Open the web UI and log in. You need the setup code, a password of 6 or more characters and a code from your authenticator app.
2. Open the Epics menu in the footer and choose **Projects**.
3. Choose **Add project** and answer the checks dialog.
4. Start work with **+ New**, then **New design**.

A Design ends in tickets. You queue them from the Queue.

## More docs

- [SETUP.md](SETUP.md): install gx with a coding agent
- [Git TUI, git commands and key bindings](docs/tui.md)
- [Agent orchestrator, web UI, skills and Codex](docs/cli.md)
- [Configuration](docs/configuration.md)
- [Web UI security](docs/web-ui-security.md)
- [Changelog](CHANGELOG.md)

## Development

```sh
make test   # run all tests
make run    # run without building
```

Source build steps live in [SETUP.md](SETUP.md).

## Credits

gx bundles skills adapted from these projects. Each copy lives in `skills/` with its upstream, author and MIT license. [skills/gx.md](skills/gx.md) lists every skill.

- [Matt Pocock](https://github.com/mattpocock), from [mattpocock/skills](https://github.com/mattpocock/skills): to-tickets, tdd, implement, research, prototype, wayfinder, to-spec, domain-modeling and grilling. The merge-conflict skill started there too.
- [Lauren Tan](https://github.com/poteto), from `pstack` in [cursor/plugins](https://github.com/cursor/plugins): unslop.
- [Eric Zakariasson](https://github.com/ericzakariasson), from `cursor-team-kit` in [cursor/plugins](https://github.com/cursor/plugins): thermo-nuclear-code-quality-review.
- Anthropic, from `plugins/pr-review-toolkit/agents/` in [anthropics/claude-plugins-official](https://github.com/anthropics/claude-plugins-official) (Apache-2.0): code-reviewer, silent-failure-hunter, type-design-analyzer, comment-analyzer and pr-test-analyzer.
- Anthropic, from `.claude/commands/security-review.md` in [anthropics/claude-code-security-review](https://github.com/anthropics/claude-code-security-review) (MIT): security-review.

## Disclaimer

I wrote the original version of the tool in Typescript a while ago but at some
point I realized I wanted something a bit different and had Claude Code migrate it
to Go with a lot of UI changes (see [convert-to-go.md](./docs/prompts/convert-to-go.md)).
It has since grown into the agent orchestrator this README describes.
