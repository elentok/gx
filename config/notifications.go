package config

import (
	"fmt"

	"github.com/elentok/gx/notifykind"
)

// NotificationsConfig holds settings for external notification integrations.
type NotificationsConfig struct {
	Telegram TelegramConfig `json:"telegram"`
	Slack    SlackConfig    `json:"slack"`
}

// TelegramConfig holds Telegram bot credentials for sending notifications.
// An empty BotToken is the "off" state.
type TelegramConfig struct {
	BotToken string `json:"bot-token" secret:"true"`
	ChatID   string `json:"chat-id" secret:"true"`
}

// SlackConfig holds a Slack workflow webhook URL for sending notifications —
// a webhook that accepts a single {"text": "..."} body. An empty WebhookURL
// is the "off" state.
type SlackConfig struct {
	WebhookURL string `json:"webhook-url" secret:"true"`
}

// ChannelConfig is one channel's switch and checked kind ids. Kinds is a list
// of notifykind ids; an empty list means no kind. The file saves it as an object
// of id to true or false (see notifykind.Checked).
type ChannelConfig struct {
	Enabled bool     `json:"enabled"`
	Kinds   []string `json:"kinds"`
}

// NotificationChannelsConfig holds the five channels. It is a top-level block
// so a project's notifications override never replaces it.
type NotificationChannelsConfig struct {
	Desktop  ChannelConfig `json:"desktop"`
	WebToast ChannelConfig `json:"web-toast"`
	Telegram ChannelConfig `json:"telegram"`
	Slack    ChannelConfig `json:"slack"`
	Push     ChannelConfig `json:"push"`
}

// savedKinds is a kinds value as written: an object or the older list, which
// notifykind.Checked reads.
type savedKinds []byte

func (k *savedKinds) UnmarshalJSON(data []byte) error {
	*k = append((*k)[:0], data...)
	return nil
}

// rawChannel is one channel as written in the file.
type rawChannel struct {
	Enabled *bool      `json:"enabled"`
	Kinds   savedKinds `json:"kinds"`
}

type rawChannels struct {
	Desktop  *rawChannel `json:"desktop"`
	WebToast *rawChannel `json:"web-toast"`
	Telegram *rawChannel `json:"telegram"`
	Slack    *rawChannel `json:"slack"`
	Push     *rawChannel `json:"push"`
}

// DefaultNotificationChannelsConfig has every channel on with the default
// kind list (every kind except Long ticket).
func DefaultNotificationChannelsConfig() NotificationChannelsConfig {
	ch := func() ChannelConfig {
		return ChannelConfig{Enabled: true, Kinds: notifykind.DefaultIDs()}
	}
	return NotificationChannelsConfig{Desktop: ch(), WebToast: ch(), Telegram: ch(), Slack: ch(), Push: ch()}
}

// apply merges the file's block over c. An id outside the catalog is skipped
// with a warning, so a file from a newer gx still loads.
func (raw *rawChannels) apply(c *NotificationChannelsConfig) (warnings []string, err error) {
	if raw == nil {
		return nil, nil
	}
	for _, p := range []struct {
		name string
		raw  *rawChannel
		dst  *ChannelConfig
	}{
		{"desktop", raw.Desktop, &c.Desktop},
		{"web-toast", raw.WebToast, &c.WebToast},
		{"telegram", raw.Telegram, &c.Telegram},
		{"slack", raw.Slack, &c.Slack},
		{"push", raw.Push, &c.Push},
	} {
		if p.raw == nil {
			continue
		}
		if p.raw.Enabled != nil {
			p.dst.Enabled = *p.raw.Enabled
		}
		if p.raw.Kinds != nil {
			ids, unknown, err := notifykind.Checked(p.raw.Kinds)
			if err != nil {
				return nil, fmt.Errorf("notification-channels.%s.kinds: %w", p.name, err)
			}
			for _, id := range unknown {
				warnings = append(warnings, fmt.Sprintf("notification-channels.%s.kinds: skipped %q, not a notification kind", p.name, id))
			}
			if ids != nil {
				p.dst.Kinds = ids
			}
		}
	}
	return warnings, nil
}

// DefaultNotificationsConfig returns the notifications defaults.
func DefaultNotificationsConfig() NotificationsConfig {
	return NotificationsConfig{
		Telegram: TelegramConfig{
			BotToken: "",
			ChatID:   "",
		},
		Slack: SlackConfig{
			WebhookURL: "",
		},
	}
}
