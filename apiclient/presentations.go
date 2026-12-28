package apiclient

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/elentok/gx/server/wire/presentationlist"
)

// Presentations calls the presentation routes.
type Presentations struct{ t *transport }

// List returns the presentations q selects.
func (s *Presentations) List(ctx context.Context, q presentationlist.ListQuery) (presentationlist.PresentationList, error) {
	var l presentationlist.PresentationList
	err := s.t.get(ctx, "/v1/presentations?"+q.Values().Encode(), &l)
	return l, err
}

// Show returns the presentation at address, "<project>:<name>".
func (s *Presentations) Show(ctx context.Context, address string) (presentationlist.Presentation, error) {
	var p presentationlist.Presentation
	err := s.t.get(ctx, "/v1/presentations/show?"+url.Values{"address": {address}}.Encode(), &p)
	return p, err
}

// Changed tells the server that a direct write changed the docs folder. It
// returns once the server has committed.
func (s *Presentations) Changed(ctx context.Context) error {
	const path = "/v1/presentations/changed"
	t := s.t
	if err := t.checkWrite(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://gx"+path, nil)
	if err != nil {
		return err
	}
	t.setOrigin(req)
	resp, err := t.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("server returned %s for %s", resp.Status, path)
	}
	return nil
}
