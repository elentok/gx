package apiclient

import (
	"context"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
)

// linkStars holds the link star methods of Sessions, which embeds it.
type linkStars struct {
	t *transport
}

// StarLink stars a link of a chat's list. A refusal is a result (Refused set),
// not an error.
func (s *linkStars) StarLink(ctx context.Context, req chatlink.StarRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/sessions/star-link", req, &res)
	return res, err
}

// UnstarLink removes a link's star; with none it succeeds.
func (s *linkStars) UnstarLink(ctx context.Context, req chatlink.StarRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/sessions/unstar-link", req, &res)
	return res, err
}
