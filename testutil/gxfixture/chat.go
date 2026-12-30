package main

import (
	"context"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/testutil/gxfixture/chatcapture"
)

// chatFlushInterval makes a message show in the capture within about a second.
const chatFlushInterval = "100ms"

// startChatCapture starts the capture endpoint for a ChatCapture scenario and
// points the server at it: the Slack webhook and a fake Telegram bot go in the
// config (through o.configs), the Telegram base URL and the short flush
// interval in the server env. `gx notify` and `gx config test-notifications`
// read the same config, and the CLI env carries the Telegram base URL. The
// returned func stops the endpoint.
func (f *fixture) startChatCapture(o *opts, sc scenario) (func(), error) {
	if !sc.ChatCapture {
		return func() {}, nil
	}
	f.chatCapture = filepath.Join(f.root, "chat-capture.jsonl")
	srv, err := chatcapture.Start(f.chatCapture)
	if err != nil {
		return nil, err
	}
	o.configs = append(slices.Clone(o.configs),
		"notifications.slack.webhook-url="+srv.SlackURL(),
		"notifications.telegram.bot-token=123456:fake-token",
		"notifications.telegram.chat-id=\"424242\"",
	)
	flush := chatFlushInterval
	if sc.ChatFlush != "" {
		flush = sc.ChatFlush
	} else {
		// A seeded Rest period drops the start notice.
		f.awaitStartNotice = sc.Rest == nil
	}
	telegram := "GX_CHAT_TELEGRAM_BASE_URL=" + srv.TelegramBaseURL()
	f.env = append(f.env, "GX_CHAT_FLUSH_INTERVAL="+flush, telegram)
	f.cliEnv = append(f.cliEnv, telegram)
	return func() { _ = srv.Close() }, nil
}

// startNoticeSeen waits until the capture holds the "Server started" notice.
// The server queues it at start-up, so a message sent right after ready would
// share its batch and the capture line would not be that message alone. A
// scenario with a long flush interval skips this: it queues on purpose.
func startNoticeSeen(ctx context.Context, f *fixture) bool {
	return !f.awaitStartNotice || chatcapture.WaitContains(f.chatCapture, "Server started", readyStep, readyLimit, ctx.Done())
}
