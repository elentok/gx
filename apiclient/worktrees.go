package apiclient

import (
	"context"

	"github.com/elentok/gx/server/wire/ops"
)

// AddWorktree makes one worktree and a same-name branch from the project's
// trunk. A refusal is a result (Refused set), not an error.
func (c *Client) AddWorktree(ctx context.Context, req ops.WorktreeAddRequest) (ops.WorktreeAddResult, error) {
	var res ops.WorktreeAddResult
	err := c.post(ctx, "/v1/worktrees/add", req, &res)
	return res, err
}
