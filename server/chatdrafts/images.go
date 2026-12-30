package chatdrafts

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// startedImagesDir is the folder Start copies a draft's images to, under the
// chat-drafts root but outside any draft, so they outlive the draft.
const startedImagesDir = "started-images"

// ImagesDir is the folder a draft's images live in. It and the files folder are
// inside the draft's own folder, so Delete removes them with the draft.
func (s *Store) ImagesDir(id string) string { return filepath.Join(s.dir(id), imagestore.ImagesDir) }

func goneImage() wire.SessionImageResult {
	return imagestore.Refusal(ops.ReasonDraftGone, "draft is gone")
}

// AddImage is AddAttachment for an upload with no name, which has to be an image.
func (s *Store) AddImage(id string, data []byte) (wire.SessionImageResult, error) {
	return s.AddAttachment(id, false, "", data)
}

// AddAttachment stores one image or named file in the draft's folder and lists
// its id on the record. It changes the id list only: the text revision stays, so
// a text save in flight never conflicts with it. A missing draft is a refused
// result.
func (s *Store) AddAttachment(id string, named bool, name string, data []byte) (wire.SessionImageResult, error) {
	if !idPattern.MatchString(id) {
		return goneImage(), nil
	}
	unlock := s.lock(id)
	defer unlock()
	d, err := s.Get(id)
	if errors.Is(err, ErrNotFound) {
		return goneImage(), nil
	}
	if err != nil {
		return wire.SessionImageResult{}, err
	}
	if len(d.Images) >= wire.MaxPromptImages {
		return imagestore.Refusal(wire.ReasonImageTooMany, fmt.Sprintf("a draft holds at most %d attachments", wire.MaxPromptImages)), nil
	}
	res, err := imagestore.SaveAttachment(s.dir(id), named, name, data)
	if res.Refused || err != nil {
		return res, err
	}
	d.Images = append(d.Images, res.ID)
	if err := s.write(d); err != nil {
		_, _, _ = imagestore.RemoveAttachment(s.dir(id), res.ID)
		return wire.SessionImageResult{}, err
	}
	return res, nil
}

// RemoveImage deletes one image or file and drops its id from the record,
// leaving the text revision alone.
func (s *Store) RemoveImage(id, image string) (wire.SessionImageResult, error) {
	if !idPattern.MatchString(id) {
		return goneImage(), nil
	}
	unlock := s.lock(id)
	defer unlock()
	d, err := s.Get(id)
	if errors.Is(err, ErrNotFound) {
		return goneImage(), nil
	}
	if err != nil {
		return wire.SessionImageResult{}, err
	}
	i := slices.Index(d.Images, image)
	if i < 0 {
		return imagestore.Refusal(wire.ReasonImageNotFound, fmt.Sprintf("no image %s in draft %s", image, id)), nil
	}
	name, _, err := imagestore.RemoveAttachment(s.dir(id), image)
	if err != nil {
		return wire.SessionImageResult{}, err
	}
	d.Images = slices.Delete(d.Images, i, i+1)
	if err := s.write(d); err != nil {
		return wire.SessionImageResult{}, err
	}
	return wire.SessionImageResult{ID: image, Name: name}, nil
}

// CopyAttachments copies the draft's images and files to
// <root>/started-images/<id> and returns their absolute paths apart, each in
// the draft's order. A file sits in its own <file id> folder, as two may share
// a name. A listed id with nothing on disk is skipped. The caller holds the
// draft's lock.
func (s *Store) CopyAttachments(d *ops.ChatDraft) (images, files []string, err error) {
	dest := filepath.Join(s.root, startedImagesDir, d.ID)
	for _, id := range d.Images {
		src, isFile, ok := imagestore.FindAttachment(s.dir(d.ID), id)
		if !ok {
			continue
		}
		into, list := dest, &images
		if isFile {
			into, list = filepath.Join(dest, id), &files
		}
		to, err := copyInto(into, src)
		if err != nil {
			return nil, nil, err
		}
		*list = append(*list, to)
	}
	return images, files, nil
}

// copyInto copies src into dir under its own name and returns the copy's path.
func copyInto(dir, src string) (string, error) {
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	to := filepath.Join(dir, filepath.Base(src))
	return to, os.WriteFile(to, b, 0o600)
}

// imageUpload serves POST /v1/agents/drafts/images?id=<draft>[&name=<name>]:
// the body is one attachment's raw bytes, capped like a session image upload.
// Without name it has to be an image.
func (c *ChatDrafts) imageUpload(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, imagestore.MaxBytes+64<<10))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		wire.WriteJSON(w, imagestore.TooLarge())
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	q := r.URL.Query()
	res, err := c.store.AddAttachment(q.Get("id"), q.Has("name"), q.Get("name"), body)
	if err != nil {
		serverError(w, err)
		return
	}
	wire.WriteJSON(w, res)
}

// imageRemove serves POST /v1/agents/drafts/images/delete.
func (c *ChatDrafts) imageRemove(w http.ResponseWriter, r *http.Request) {
	req, ok := decode[wire.DraftImageRequest](w, r)
	if !ok {
		return
	}
	res, err := c.store.RemoveImage(req.ID, req.Image)
	if err != nil {
		serverError(w, err)
		return
	}
	wire.WriteJSON(w, res)
}

// imageServe serves GET /v1/agents/drafts/images?id=<draft>&image=<image>.
// Exists validates the draft id before it names a folder.
func (c *ChatDrafts) imageServe(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !c.store.Exists(id) {
		http.NotFound(w, r)
		return
	}
	imagestore.Serve(w, r, c.store.ImagesDir(id), r.URL.Query().Get("image"))
}

// startedImagesMaxAge is how long a started chat's image copies are kept. The
// chat's prompt names them by path, so they must outlive the draft; nothing
// ties them to the session's removal, so New prunes by age instead.
const startedImagesMaxAge = 30 * 24 * time.Hour

// pruneStartedImages removes the started-images folders last modified more
// than maxAge ago. It is best effort: a folder it cannot remove stays.
func (s *Store) pruneStartedImages(maxAge time.Duration) {
	base := filepath.Join(s.root, startedImagesDir)
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	cutoff := s.now().Add(-maxAge)
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !e.IsDir() || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(base, e.Name()))
	}
}
