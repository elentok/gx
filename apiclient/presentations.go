package apiclient

import (
	"context"
	"fmt"
	"net/http"
)

// Presentations calls the presentation routes.
type Presentations struct{ t *transport }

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
