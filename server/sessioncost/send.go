package sessioncost

import (
	"fmt"
	"net/url"

	"github.com/elentok/gx/ralphloop/notify"
)

// Notifier tells the person about a warning.
type Notifier interface {
	Notice(notify.ServerNotice)
	// WebURL is the web UI's base URL, "" when there is none.
	WebURL() string
	// Quiet reports that a Rest period drops notices, so warnings wait.
	Quiet() bool
}

// SendHeld is SendUnsent for a caller with nobody to return an error to, such
// as the end of a Rest period.
func (c *Checker) SendHeld() {
	if err := c.SendUnsent(); err != nil {
		c.log.Error("send held session cost warnings", "err", err)
	}
}

// SendUnsent sends every warning that was not sent yet.
func (c *Checker) SendUnsent() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := loadState(c.stateDir)
	if err != nil {
		return err
	}
	return c.send(s)
}

// send marks the unsent warnings sent and saves before it sends, so a failed
// save sends nothing rather than twice. The caller holds mu.
func (c *Checker) send(s state) error {
	if c.notifier == nil || c.notifier.Quiet() {
		return nil
	}
	var unsent []Warning
	for i, w := range s.Warnings {
		if !w.Sent {
			unsent = append(unsent, w)
			s.Warnings[i].Sent = true
		}
	}
	if len(unsent) == 0 {
		return nil
	}
	if err := saveState(c.stateDir, s); err != nil {
		return err
	}
	base := c.notifier.WebURL()
	for _, w := range unsent {
		c.notifier.Notice(warningNotice(w, base))
	}
	return nil
}

func warningNotice(w Warning, base string) notify.ServerNotice {
	// The web UI reads this path: the harness, then the group id of the Spend
	// read. It also keeps one group's notification off another's.
	page := "/stats/spend?jump=" + w.Harness + ":" + url.QueryEscape(w.Group)
	detail := fmt.Sprintf("$%.2f on average over the last %d days, ", w.RecentMean, recentDays)
	if w.BaseMean > 0 {
		detail += fmt.Sprintf("%.1fx the $%.2f of the %d days before.", w.RecentMean/w.BaseMean, w.BaseMean, olderDays)
	} else {
		detail += fmt.Sprintf("after %d days of free sessions.", olderDays)
	}
	notice := notify.ServerNotice{
		Kind: "cost-jump", Emoji: "📈", Title: w.Harness + " " + w.Group + " cost per session jumped",
		Detail: detail, Target: notify.Target{Page: page},
	}
	if base != "" {
		notice.Link = base + "/#" + page
	}
	return notice
}
