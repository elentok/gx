package chat

import (
	"testing"
	"time"

	"github.com/elentok/gx/transcript"
)

func TestFollowersForDropsAnIdleImagesFolder(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	c := &Chat{now: func() time.Time { return now }}
	c.followersFor(transcript.Images{Dir: t.TempDir()})
	now = now.Add(transcript.IdleLimit + time.Second)
	c.followersFor(transcript.Images{Dir: t.TempDir()})
	if got := c.followers.Len(); got != 1 {
		t.Fatalf("followers of %d folders, want only the one just read", got)
	}
}
