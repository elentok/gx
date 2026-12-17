package files

import "github.com/elentok/gx/config"

// NewGxDirs is the one place the gx deny list is assembled, so folder
// completion and hosted files cannot disagree on what is secret. Data is
// resolved from env; when it cannot be, it stays empty.
func NewGxDirs(env []string, state, sessions, conversations, configPath, ticketsStore string) GxDirs {
	d := GxDirs{
		State: state, Sessions: sessions, Conversations: conversations,
		ConfigPath: configPath, TicketsStore: ticketsStore,
	}
	if data, err := config.DirsFrom(env).DataDir(); err == nil {
		d.Data = data
	}
	return d
}
