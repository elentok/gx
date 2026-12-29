package registry

import (
	"strings"
	"testing"
)

// liveKeys are the page keys that something outside config/ reads (audited in
// settings-page-impl tickets 22, 23 and 54c). Every other page key must be
// flagged Restart, so the page never says "Saved" for a value the running
// server ignores. A key nothing reads belongs in Exclusions(), not here.
var liveKeys = strings.Fields(`
execution-queue.max-agents execution-queue.max-agents-per-epic
execution-queue.max-one-off-agents execution-queue.waiting-slot-grace
execution-queue.max-released-agents execution-queue.stalled-nudge-delay
execution-queue.max-judges fix-batch.max-follow-ups fix-batch.max-work-tokens fix-batch.max-epic-tickets
execution-queue.judge-starts-per-hour execution-queue.judge-five-hour-stop-mark execution-queue.judge-weekly-stop-mark execution-queue.judge-spend-stop-mark
budget.soft-limit budget.hard-limit budget.long-ticket-turns budget.claude-spend-warn-below
subscription.suppress-extra-usage-warning
notifications.telegram.bot-token notifications.telegram.chat-id notifications.slack.webhook-url
notification-channels.desktop.enabled notification-channels.desktop.kinds
notification-channels.web-toast.enabled notification-channels.web-toast.kinds
notification-channels.telegram.enabled notification-channels.telegram.kinds
notification-channels.slack.enabled notification-channels.slack.kinds
notification-channels.push.enabled notification-channels.push.kinds
server.log-retention server.watch-config server.recently-finished
server.web.allowed-hosts server.web.files.roots server.web.totp server.web.strict-tls server.web.vi-escape server.web.leader-key-mac server.web.leader-key server.web.push-contact-email server.web.dev-frontend server.web.dev-dir
cpu-watchdog.enabled cpu-watchdog.threshold-percent cpu-watchdog.sustain cpu-watchdog.cooldown
watchdog.max-tree-processes watchdog.hard-max-tree-processes watchdog.interval watchdog.ulimit-headroom
disk-space.warn-below disk-space.clean-below disk-space.cleanup-command
mental-health.enabled mental-health.bedtime.enabled mental-health.bedtime.start mental-health.bedtime.end mental-health.bedtime.message
mental-health.break.enabled mental-health.break.work-minutes mental-health.break.break-minutes mental-health.break.message
agents.default-harness agents.writable-directories agents.env agents.codex-pass-env
agents.claude.model agents.claude.effort agents.claude.light.model agents.claude.light.effort
agents.claude.strongest.model agents.claude.strongest.effort
agents.codex.model agents.codex.effort agents.codex.light.model agents.codex.light.effort
agents.codex.strongest.model agents.codex.strongest.effort
agents.codex.app-server-pilot
agents.claude.judge.model agents.claude.judge.effort agents.codex.judge.model agents.codex.judge.effort
agents.restore-sessions-on-start agents.banners.enabled agents.sounds.enabled
agents.sounds.done agents.sounds.attention agents.claude-args agents.fix-agent-remote-control
evolve recovery.enabled recovery.disabled recovery.follow-ups recovery.notify-hold
ticket-store.commit-debounce ticket-store.push-remote docs-store.push-remote
skills.ci-fix prompt-notes.pr-text
pr.ci-fix-attempts-per-check pr.ci-fix-attempts-per-pr pr.no-checks-grace
`)

func TestPageKeysAreLiveOrRestart(t *testing.T) {
	live := map[string]bool{}
	for _, k := range liveKeys {
		live[k] = true
	}
	for _, e := range Default().All() {
		if e.Restart || e.ProjectOnly || live[e.Key.String()] {
			continue
		}
		t.Errorf("%s: page key with no Restart flag and no listed reader outside config/", e.Key)
	}
}
