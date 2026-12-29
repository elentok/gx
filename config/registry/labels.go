package registry

// labels names the rows whose key's last segment reads badly on its own, such
// as "enabled" or "model". A row without an entry here is named from its key.
var labels = map[string]string{
	"execution-queue.max-judges":                "Judge limit",
	"execution-queue.judge-starts-per-hour":     "Judge starts per hour",
	"execution-queue.judge-five-hour-stop-mark": "5-hour stop mark (percent)",
	"execution-queue.judge-weekly-stop-mark":    "Weekly stop mark (percent)",
	"execution-queue.judge-spend-stop-mark":     "Spend stop mark (percent)",
	"fix-batch.max-follow-ups":                  "Follow-ups per Fix batch",
	"fix-batch.max-work-tokens":                 "Work tokens per Fix batch",
	"fix-batch.max-epic-tickets":                "Tickets per Ready epic",
	"notifications.telegram.bot-token":          "Telegram bot token",
	"notifications.telegram.chat-id":            "Telegram chat ID",
	"notifications.slack.webhook-url":           "Slack webhook URL",
	"server.watch-config":                       "Reload config on save",
	"server.recently-finished":                  "Recently finished list size",
	"server.web.listen":                         "Listen address",
	"server.web.dev-frontend":                   "Dev mode",
	"server.web.dev-dir":                        "Dev checkout path",
	"server.web.totp":                           "Require one-time code",
	"server.web.strict-tls":                     "Strict HTTPS",
	"server.web.vi-escape":                      "Vi escape sequence",
	"server.web.leader-key-mac":                 "Leader key (Mac)",
	"server.web.leader-key":                     "Leader key (other platforms)",
	"server.web.push-contact-email":             "Push contact email",
	"notification-channels.push.enabled":        "Server-wide Push",
	"cpu-watchdog.enabled":                      "Watch CPU use",
	"cpu-watchdog.threshold-percent":            "CPU threshold (% of one core)",
	"cpu-watchdog.sustain":                      "Sustain time",
	"watchdog.max-tree-processes":               "Max processes per agent",
	"watchdog.hard-max-tree-processes":          "Hard max processes per agent",
	"watchdog.interval":                         "Check interval",
	"watchdog.ulimit-headroom":                  "Process headroom",
	"agents.default-harness":                    "Default harness",
	"agents.restore-sessions-on-start":          "Restore sessions on start",
	"agents.banners.enabled":                    "OS banners",
	"agents.sounds.enabled":                     "Sounds",
	"agents.sounds.done":                        "Done sound",
	"agents.sounds.attention":                   "Attention sound",
	"agents.claude-args":                        "Extra Claude arguments",
	"agents.writable-directories":               "Writable directories",
	"agents.env":                                "Environment variables",
	"agents.codex-pass-env":                     "Codex shell gets all variables",
	"agents.fix-agent-remote-control":           "Remote control for fix agents",
	"agent-runner":                              "Agent runner",
	"runner-wait":                               "Runner wait",
	"skills.ci-fix":                             "CI-fix skills",
	"prompt-notes.pr-text":                      "PR text notes",
	"pr.ci-fix-attempts-per-check":              "CI-fix attempts per check",
	"pr.ci-fix-attempts-per-pr":                 "CI-fix attempts per PR",
	"pr.no-checks-grace":                        "No-checks grace",
	"recovery.enabled":                          "Recovery enabled",
	"recovery.disabled":                         "Disabled recovery steps",
	"recovery.follow-ups":                       "Follow-ups target",
	"recovery.notify-hold":                      "Notify hold",
	"ticket-store.commit-debounce":              "Commit debounce (seconds)",
	"ticket-store.push-remote":                  "Push remote",
	"docs-store.push-remote":                    "Push remote",
}

// agentLabel names an agents.<claude|codex>[.light|.strongest].<model|effort> row.
func agentLabel(path KeyPath) string {
	if len(path) < 3 || path[0] != "agents" || (path[1] != "claude" && path[1] != "codex") {
		return ""
	}
	name := map[string]string{"claude": "Claude", "codex": "Codex"}[path[1]]
	for _, tier := range path[2 : len(path)-1] {
		name += " " + tier
	}
	return name + " " + path[len(path)-1]
}

func labelFor(e Entry) string {
	if e.Label != "" {
		return e.Label
	}
	if l := agentLabel(e.Key); l != "" {
		return l
	}
	return labels[e.Key.String()]
}
