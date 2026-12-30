package apiclient

import (
	"context"
	"net/url"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server/wire/ops"
)

// designs holds the Design methods of Sessions. Sessions embeds it, so callers
// still reach them as c.Sessions.OpenDesign and so on.
type designs struct {
	t *transport
}

// OpenDesign returns the Design's live session or starts one. A refusal is a
// result (Refused set), not an error.
func (s *designs) OpenDesign(ctx context.Context, req wire.DesignOpenRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/designs/open", req, &res)
	return res, err
}

// DeleteDesign deletes an uncharted design's epic. A refusal is a result
// (Refused set), not an error.
func (s *designs) DeleteDesign(ctx context.Context, req wire.DesignDeleteRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/designs/delete", req, &res)
	return res, err
}

// PromoteDesign turns an uncharted design into an Initiative. A refusal is a
// result (Refused set), not an error.
func (s *designs) PromoteDesign(ctx context.Context, req ops.DesignPromoteRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/designs/promote", req, &res)
	return res, err
}

// RetryPromoteDesign finishes a promote that deleted its Design and created no
// Initiative. A refusal is a result (Refused set), not an error.
func (s *designs) RetryPromoteDesign(ctx context.Context, req ops.DesignRetryPromoteRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/designs/promote-retry", req, &res)
	return res, err
}

// DesignWorktree returns a map's design worktree, made and rebased if needed,
// or the trunk checkout after Branch. A refusal is a result (Refused set), not
// an error.
func (s *designs) DesignWorktree(ctx context.Context, req wire.DesignWorktreeRequest) (wire.DesignWorktreeResult, error) {
	var res wire.DesignWorktreeResult
	err := s.t.post(ctx, "/v1/designs/worktree", req, &res)
	return res, err
}

// DesignDrafts lists the New Design drafts, most recently edited first.
func (s *designs) DesignDrafts(ctx context.Context) ([]ops.DesignDraftItem, error) {
	var items []ops.DesignDraftItem
	err := s.t.get(ctx, "/v1/designs/drafts", &items)
	return items, err
}

// DesignDraft reads one draft. A gone draft is a refused result, not an error.
func (s *designs) DesignDraft(ctx context.Context, id string) (ops.DesignDraftSaveResult, error) {
	var res ops.DesignDraftSaveResult
	err := s.t.get(ctx, "/v1/designs/drafts/read?id="+url.QueryEscape(id), &res)
	return res, err
}

// DesignDraftSlugTaken asks whether Start would refuse slug in project as already used.
func (s *designs) DesignDraftSlugTaken(ctx context.Context, project, slug string) (ops.DesignDraftSlugTaken, error) {
	var res ops.DesignDraftSlugTaken
	q := url.Values{"project": {project}, "slug": {slug}}
	err := s.t.get(ctx, "/v1/designs/drafts/slug-taken?"+q.Encode(), &res)
	return res, err
}

// SaveDesignDraft saves a draft's text fields against req.Revision. A stale
// revision or a gone draft is a refused result, not an error.
func (s *designs) SaveDesignDraft(ctx context.Context, req ops.DesignDraftSaveRequest) (ops.DesignDraftSaveResult, error) {
	var res ops.DesignDraftSaveResult
	err := s.t.post(ctx, "/v1/designs/drafts/save", req, &res)
	return res, err
}

// CreateDesignDraft creates a draft with a project, slug and idea. A refusal
// is a result (Refused set), not an error.
func (s *designs) CreateDesignDraft(ctx context.Context, req ops.DesignDraftCreateRequest) (ops.DesignDraftSaveResult, error) {
	var res ops.DesignDraftSaveResult
	err := s.t.post(ctx, "/v1/designs/drafts/create", req, &res)
	return res, err
}

// CreateChatDraft saves a chat draft. A refusal is a result (Refused set), not
// an error.
func (s *designs) CreateChatDraft(ctx context.Context, req ops.ChatDraftCreateRequest) (ops.ChatDraftResult, error) {
	var res ops.ChatDraftResult
	err := s.t.post(ctx, "/v1/agents/drafts/create", req, &res)
	return res, err
}

// DeleteChatDraft deletes a chat draft after the server saved its history
// entry. A gone draft is a refused result, not an error.
func (s *designs) DeleteChatDraft(ctx context.Context, req ops.ChatDraftReadRequest) (ops.ChatDraftResult, error) {
	var res ops.ChatDraftResult
	err := s.t.post(ctx, "/v1/agents/drafts/delete", req, &res)
	return res, err
}

// SetDesignDraftTarget writes a draft's slug and project without a revision.
// A gone draft is a refused result, not an error.
func (s *designs) SetDesignDraftTarget(ctx context.Context, req ops.DesignDraftTargetRequest) (ops.DesignDraftSaveResult, error) {
	var res ops.DesignDraftSaveResult
	err := s.t.post(ctx, "/v1/designs/drafts/target", req, &res)
	return res, err
}

// AddDesignDraftImage saves one image or file, as its raw bytes, on a draft.
// With an empty name the server takes images only. A refusal is a result
// (Refused set), not an error.
func (s *designs) AddDesignDraftImage(ctx context.Context, id, name string, data []byte) (wire.SessionImageResult, error) {
	var res wire.SessionImageResult
	q := url.Values{"id": {id}}
	if name != "" {
		q.Set("name", name)
	}
	err := s.t.postBody(ctx, "/v1/designs/drafts/images?"+q.Encode(), "application/octet-stream", data, &res)
	return res, err
}

// DesignDraftImage reads one image of a draft: its bytes and detected Content-Type.
func (s *designs) DesignDraftImage(ctx context.Context, id, image string) ([]byte, string, error) {
	return s.t.getBytes(ctx, "/v1/designs/drafts/images?id="+url.QueryEscape(id)+"&image="+url.QueryEscape(image))
}

// ChatDraftImage reads one image of a chat draft: its bytes and detected Content-Type.
func (s *designs) ChatDraftImage(ctx context.Context, id, image string) ([]byte, string, error) {
	return s.t.getBytes(ctx, "/v1/agents/drafts/images?id="+url.QueryEscape(id)+"&image="+url.QueryEscape(image))
}

// DesignImages lists the ids and file names in a map epic's images/ folder.
func (s *designs) DesignImages(ctx context.Context, epic string) ([]wire.SessionImageResult, error) {
	var res []wire.SessionImageResult
	err := s.t.get(ctx, "/v1/designs/images?epic="+url.QueryEscape(epic), &res)
	return res, err
}

// DesignImage reads one image of a map epic's images/ folder.
func (s *designs) DesignImage(ctx context.Context, epic, id string) ([]byte, string, error) {
	return s.t.getBytes(ctx, "/v1/designs/images/read?epic="+url.QueryEscape(epic)+"&id="+url.QueryEscape(id))
}

// RemoveDesignDraftImage deletes one image of a draft. A refusal is a result.
func (s *designs) RemoveDesignDraftImage(ctx context.Context, id, image string) (wire.SessionImageResult, error) {
	var res wire.SessionImageResult
	err := s.t.post(ctx, "/v1/designs/drafts/images/delete", wire.DraftImageRequest{ID: id, Image: image}, &res)
	return res, err
}

// DeleteDesignDraftdeletes a draft. A draft already gone is not an error.
func (s *designs) DeleteDesignDraft(ctx context.Context, id string) (ops.DesignDraftSaveResult, error) {
	var res ops.DesignDraftSaveResult
	err := s.t.post(ctx, "/v1/designs/drafts/delete", ops.DesignDraftDeleteRequest{ID: id}, &res)
	return res, err
}

// RemoveDesignDraftIfEmpty deletes a draft only while it is still empty.
func (s *designs) RemoveDesignDraftIfEmpty(ctx context.Context, id string) (ops.DesignDraftSaveResult, error) {
	var res ops.DesignDraftSaveResult
	err := s.t.post(ctx, "/v1/designs/drafts/remove-if-empty", ops.DesignDraftLeaseRequest{ID: id}, &res)
	return res, err
}

// LeaseDesignDraft pings the page lease of a draft; a missing draft is refused draft-gone.
func (s *designs) LeaseDesignDraft(ctx context.Context, id string) (ops.DesignDraftSaveResult, error) {
	var res ops.DesignDraftSaveResult
	err := s.t.post(ctx, "/v1/designs/drafts/lease", ops.DesignDraftLeaseRequest{ID: id}, &res)
	return res, err
}

// DesignLastProject reads the project the New Design form last used ("" on a
// fresh server).
func (s *designs) DesignLastProject(ctx context.Context) (ops.DesignLastProject, error) {
	var res ops.DesignLastProject
	err := s.t.get(ctx, "/v1/designs/drafts/last-project", &res)
	return res, err
}

// SetDesignLastProject records the last-used project; the newest write wins.
func (s *designs) SetDesignLastProject(ctx context.Context, project string) (ops.DesignLastProject, error) {
	var res ops.DesignLastProject
	err := s.t.post(ctx, "/v1/designs/drafts/last-project", ops.DesignLastProject{Project: project}, &res)
	return res, err
}
